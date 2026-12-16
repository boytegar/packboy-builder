package subagent

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/boytegar/packboy-builder/internal/broker"
	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/log"
	"github.com/boytegar/packboy-builder/internal/tool"
	"go.uber.org/zap"
)

type preparedRun struct {
	req       tool.AgentExecRequest
	cfg       *runConfig
	cwd       string
	writer    tool.WorkspaceWriter
	startedAt time.Time
	hookID    string
	// client is the live LLM client backing the run. Stored so a mid-run model
	// swap (SwapRunModel) can call SetModel/SetProvider without rebuilding the
	// agent or losing the conversation. Set by buildAgent; nil before/after.
	client *llm.Client
	// activity is the tool-call trail included in the parent-visible result.
	// Status lines (model, mode, token usage, spinner text) go only to
	// OnActivity for the UI — they would be noise in the parent's context.
	activity     []string
	inputTokens  int
	outputTokens int
}

// recordActivity adds a tool-call line to the parent-visible result trail and
// also streams it to the UI.
func (r *preparedRun) recordActivity(msg string) {
	r.activity = append(r.activity, msg)
	r.streamActivity(msg)
}

// streamActivity streams a line to the UI's OnActivity callback only — model,
// mode, and usage status that would be noise in the parent's result.
func (r *preparedRun) streamActivity(msg string) {
	if r.req.OnActivity != nil {
		r.req.OnActivity(msg)
	}
}

func (r *preparedRun) recordUsage(resp *core.InferResponse) {
	if r.req.OnActivity == nil || resp == nil {
		return
	}
	r.inputTokens += resp.InputTokens
	r.outputTokens += resp.OutputTokens
	if r.inputTokens > 0 || r.outputTokens > 0 {
		r.streamActivity(formatUsageActivity(r.inputTokens, r.outputTokens))
	}
}

func (e *Executor) prepareRun(ctx context.Context, req tool.AgentExecRequest) (*preparedRun, error) {
	if tool.AgentIDFromContext(ctx) != "" {
		return nil, fmt.Errorf("only the parent may spawn subagents")
	}
	if err := e.validateRequest(req); err != nil {
		return nil, err
	}

	// Check recursion depth limit
	if e.maxRecursionDepth > 0 && e.recursionDepth >= e.maxRecursionDepth {
		return nil, fmt.Errorf("maximum agent recursion depth (%d) exceeded", e.maxRecursionDepth)
	}

	cfg, err := e.prepareRunConfig(ctx, req)
	if err != nil {
		return nil, err
	}

	return &preparedRun{
		req:       req,
		cfg:       cfg,
		cwd:       e.cwd,
		startedAt: time.Now(),
		hookID:    "a" + generateShortID(),
		activity:  make([]string, 0, 16),
	}, nil
}

func (e *Executor) attachRunContext(ctx context.Context, displayName string) context.Context {
	tracker := log.NewAgentTurnTracker(displayName, nil)
	return log.WithAgentTracker(ctx, tracker)
}

func (e *Executor) logRunStart(run *preparedRun) {
	log.Logger().Info("Starting agent execution",
		zap.String("agent", run.cfg.displayName),
		zap.String("description", run.req.Description),
		zap.Int("maxSteps", run.cfg.maxSteps),
	)
}

// stepsLabel renders the step budget for the activity stream: "unlimited"
// when uncapped, otherwise the numeric cap.
func stepsLabel(maxSteps int) string {
	if maxSteps > 0 {
		return fmt.Sprintf("max %d", maxSteps)
	}
	return "unlimited"
}

func (e *Executor) executePreparedRun(ctx context.Context, run *preparedRun) (*core.Result, error) {
	var onToolExec func(string, map[string]any)
	if run.req.OnActivity != nil {
		run.streamActivity(fmt.Sprintf("Model: %s", run.cfg.modelID))
		run.streamActivity(fmt.Sprintf("Mode: %s · steps %s", displayPermissionMode(run.cfg.permMode), stepsLabel(run.cfg.maxSteps)))
		onToolExec = func(name string, params map[string]any) {
			run.recordActivity(formatToolActivity(name, params))
		}
	}
	ag, llmClient, cleanupAgent, err := e.buildAgent(ctx, run, onToolExec, func(ev core.Event) {
		if resp, ok := ev.Response(); ok && ev.Type == core.PostInfer {
			run.recordUsage(resp)
		}
	})
	if err != nil {
		return nil, err
	}
	run.client = llmClient
	defer cleanupAgent()

	// Register the run in the live-run registry so SwapRunModel can hot-swap
	// its model mid-flight. The address matches the broker address below
	// (TaskID for background, hookID for foreground).
	agentAddr := run.req.TaskID
	if agentAddr == "" {
		agentAddr = run.hookID
	}
	e.registerRun(agentAddr, run)
	defer e.unregisterRun(agentAddr)

	if err := e.loadConversation(ag, ctx, run.cfg, run.req); err != nil {
		return nil, err
	}
	if run.req.OnActivity != nil {
		run.streamActivity("Thinking...")
	}

	// Stamp the running worker's own broker address onto the context so its
	// SendMessage calls are attributed to it, not defaulted to "main". A
	// background run uses its task id (and registers it below so main can
	// message it mid-flight); a foreground run has no task id, so it borrows
	// its hook id purely as a sender identity — nothing routes back to a
	// foreground worker, which blocks its spawning turn.
	ctx = tool.WithAgentID(ctx, agentAddr)
	if run.writer != nil {
		ctx = tool.WithWorkspaceWriter(ctx, run.writer)
	}

	// A background subagent registers its task id with the broker for the
	// length of the run. A routed message lands in the subagent's inbox and is
	// read at its next step boundary; a full inbox reports the drop back to the
	// sender rather than silently swallowing it.
	if run.req.TaskID != "" {
		broker.Register(run.req.TaskID, func(m broker.Message) bool {
			select {
			case ag.Inbox() <- core.UserMessage(m.Content, nil):
				return true
			default:
				log.Logger().Warn("subagent inbox full; dropped message",
					zap.String("from", m.From))
				return false
			}
		})
		defer broker.Unregister(run.req.TaskID)
	}

	result, err := ag.ThinkAct(ctx)
	if err != nil {
		if result != nil {
			return result, err
		}
		return nil, err
	}

	return result, nil
}

func formatUsageActivity(inputTokens, outputTokens int) string {
	return fmt.Sprintf("Usage: input=%d output=%d", inputTokens, outputTokens)
}

func (e *Executor) logRunCompletion(run *preparedRun, result *core.Result, success bool) {
	logFields := []zap.Field{
		zap.String("agent", run.cfg.displayName),
		zap.String("stopReason", string(result.StopReason)),
		zap.Int("steps", result.Steps),
		zap.Int("inputTokens", result.InputTokens),
		zap.Int("outputTokens", result.OutputTokens),
	}
	if success {
		log.Logger().Info("Agent completed", logFields...)
		return
	}
	log.Logger().Warn("Agent completed", logFields...)
}

func (e *Executor) buildAgentResult(run *preparedRun, result *core.Result) *AgentResult {
	success, errMsg := interpretStopReason(result, run.cfg.maxSteps)
	e.logRunCompletion(run, result, success)
	return e.finalizeResult(run, result, success, errMsg)
}

// buildUnfinishedAgentResult preserves the partial work of a run that ended
// without completing: the conversation is persisted, the stop hook fires, and
// the partial content travels back to the caller alongside the error. Covers
// both ways a turn can end early — the user cancelled it, or inference failed
// past the retry budget — since either way the steps already taken are worth
// keeping. A nil Result means there is nothing to preserve.
func (e *Executor) buildUnfinishedAgentResult(run *preparedRun, result *core.Result) *AgentResult {
	if result == nil {
		return nil
	}
	if result.StopReason != core.StopCancelled && result.StopReason != core.StopError {
		return nil
	}
	_, errMsg := interpretStopReason(result, run.cfg.maxSteps)
	return e.finalizeResult(run, result, false, errMsg)
}

// finalizeResult persists the session, fires the stop hook, and projects the
// run into an AgentResult, with bounded evidence when the run stopped early.
func (e *Executor) finalizeResult(run *preparedRun, result *core.Result, success bool, errMsg string) *AgentResult {
	agentSessionID, agentTranscriptPath := e.persistSubagentSession(
		run.cfg.displayName,
		run.cfg.modelID,
		run.req.Description,
		result.Messages,
	)
	e.fireSubagentStop(run.req, run.hookID, agentTranscriptPath, result.Content)

	var partialEvidence string
	if !success {
		partialEvidence = collectPartialEvidence(result.Messages)
	}
	return &AgentResult{
		AgentID:         agentSessionID,
		AgentName:       run.cfg.config.Name,
		TranscriptPath:  agentTranscriptPath,
		Model:           run.cfg.modelID,
		Success:         success,
		Content:         result.Content,
		PartialEvidence: partialEvidence,
		Messages:        result.Messages,
		StepCount:       result.Steps,
		ToolUses:        result.ToolUses,
		TokenUsage:      llm.Usage{InputTokens: result.InputTokens, OutputTokens: result.OutputTokens},
		Duration:        time.Since(run.startedAt),
		Activity:        append([]string(nil), run.activity...),
		Error:           errMsg,
	}
}

// collectPartialEvidence needs no inference call, so it works even when the
// provider is unavailable or the tool budget was reached before synthesis.
func collectPartialEvidence(messages []core.Message) string {
	const maxResults, maxExcerptBytes = 3, 800
	var recent []*core.ToolResult
	for i := len(messages) - 1; i >= 0 && len(recent) < maxResults; i-- {
		tr := messages[i].ToolResult
		if tr == nil || tr.IsError || strings.TrimSpace(tr.Content) == "" {
			continue
		}
		// Excerpt local discovery results, not arbitrary command, MCP, or
		// browser outputs that may carry unrelated data.
		switch tr.ToolName {
		case "Read", "MultiRead", "Grep", "Glob", "CodeGraph", "LSP":
			recent = append(recent, tr)
		}
	}
	if len(recent) == 0 {
		return ""
	}

	labels := make(map[string]string, len(recent))
	for _, tr := range recent {
		if tr.ToolCallID != "" {
			labels[tr.ToolCallID] = tr.ToolName
		}
	}
	for _, msg := range messages {
		for _, call := range msg.ToolCalls {
			if _, ok := labels[call.ID]; ok {
				params, _ := core.ParseToolInput(call.Input)
				labels[call.ID] = formatToolActivity(call.Name, params)
			}
		}
	}

	var evidence strings.Builder
	for i := len(recent) - 1; i >= 0; i-- {
		tr := recent[i]
		label := labels[tr.ToolCallID]
		if label == "" {
			label = tr.ToolName
		}
		text := strings.TrimSpace(tr.Content)
		if len(text) > maxExcerptBytes {
			end := maxExcerptBytes
			for end > 0 && !utf8.RuneStart(text[end]) {
				end--
			}
			text = text[:end] + "\n[excerpt truncated]"
		}
		fmt.Fprintf(&evidence, "\n[%s]\n%s\n", label, text)
	}
	return evidence.String()
}
