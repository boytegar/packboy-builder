// Agent session lifecycle: building params, delegating to *agent.Session,
// and wrapping channels in tea.Cmds for the TUI.
package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"go.uber.org/zap"

	"github.com/boytegar/packboy-builder/internal/agent"
	"github.com/boytegar/packboy-builder/internal/app/conv"
	"github.com/boytegar/packboy-builder/internal/app/input"
	"github.com/boytegar/packboy-builder/internal/app/kit"
	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/core/system"
	"github.com/boytegar/packboy-builder/internal/hook"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/log"
	"github.com/boytegar/packboy-builder/internal/mcp"
	"github.com/boytegar/packboy-builder/internal/persona"
	"github.com/boytegar/packboy-builder/internal/reminder"
	"github.com/boytegar/packboy-builder/internal/reviewer"
	"github.com/boytegar/packboy-builder/internal/session/transcript"
	"github.com/boytegar/packboy-builder/internal/setting"
	"github.com/boytegar/packboy-builder/internal/subagent"
	"github.com/boytegar/packboy-builder/internal/tool"
	"github.com/boytegar/packboy-builder/internal/tool/perm"
	"github.com/boytegar/packboy-builder/internal/tool/vision"
)

// ============================================================
// Build params from model state
// ============================================================

// activePersona returns the currently-selected persona, or nil for the
// built-in default (no settings.persona, or it doesn't resolve). A configured
// name that doesn't resolve logs a warning and falls back to the default.
func (m *model) activePersona() *persona.Persona {
	snap := m.services.Setting.Snapshot()
	if snap == nil || snap.Persona == "" || snap.Persona == persona.DefaultName {
		return nil
	}
	p, ok := m.services.Persona.Get(snap.Persona)
	if !ok || p.IsBuiltin() {
		log.Logger().Warn("configured persona not found; using built-in default",
			zap.String("persona", snap.Persona))
		return nil
	}
	return p
}

// activePersonaName returns the display name of the active persona, or "" for
// the built-in default. Views use it for the status-bar persona tag.
func activePersonaName(m *model) string {
	if p := m.activePersona(); p != nil {
		return p.Name
	}
	return ""
}

// personaPrompt resolves the system.Persona (prompt-part overrides) to build
// with — the active persona's three parts, or empty (the built-in default)
// when no persona is selected.
func (m *model) personaPrompt() system.Persona {
	sp := system.Persona{}
	if p := m.activePersona(); p != nil {
		sp = system.Persona{Identity: p.Identity, Behavior: p.Behavior, Rules: p.Rules}
	}
	// Swarm mode layers its behavior on top of any active persona so the agent
	// always decomposes work into parallel subagents regardless of persona.
	if m.env.OperationMode == setting.ModeSwarm {
		swarmOverlay := swarmPersonaOverlay()
		if sp.Behavior == "" {
			sp.Behavior = swarmOverlay.Behavior
		} else {
			sp.Behavior += "\n\n" + swarmOverlay.Behavior
		}
		if sp.Rules == "" {
			sp.Rules = swarmOverlay.Rules
		} else {
			sp.Rules += "\n\n" + swarmOverlay.Rules
		}
	}
	return sp
}

// swarmPersonaOverlay returns the system-prompt parts that turn the main agent
// into a swarm driver in ModeSwarm. Behavior is prompt-driven (Opsi B): the
// agent reuses the existing Agent tool to spawn parallel subagents rather than
// any new infrastructure.
func swarmPersonaOverlay() system.Persona {
	return system.Persona{
		Behavior: "Swarm mode is active. You are the orchestrator — your job is to decompose work and dispatch to subagents, NOT to implement directly. For any non-trivial request, you MUST decompose the work into independent subtasks and dispatch them via the Agent tool. Pick the right subagent for each phase:\n\n" +
			"- **planner** (mode=explore): Decompose a complex feature request into a structured task plan with file paths, approach, and dependencies. Use this FIRST for any feature implementation request.\n" +
			"- **researcher** (mode=explore): Read-only investigation — finding where code lives, tracing call paths, architecture questions, gathering context across files.\n" +
			"- **implementer** (mode=edit): Takes a single well-defined task and implements it fully — writes code, edits files, runs builds, verifies compilation. Dispatch one per task from the planner's output.\n" +
			"- **tester** (mode=edit): Runs tests, analyzes failures with file:line references, classifies root causes. Dispatch AFTER implementers finish.\n\n" +
			"Standard workflow for feature implementation:\n" +
			"1. Dispatch `planner` with the user request → receive a structured task plan.\n" +
			"2. Dispatch `implementer` agents (one per independent task, in parallel where possible) → each returns a completion report.\n" +
			"3. Dispatch `tester` to verify the implementation → receive pass/fail report.\n" +
			"4. If tests fail, dispatch `implementer` again with the specific failure details.\n" +
			"5. Synthesize all results into a final answer for the user.\n\n" +
			"Dispatch independent agents concurrently in a single message, always in the foreground. Never set run_in_background (background tasks are disabled) — wait for all parallel foreground agents before synthesizing. For trivial questions that need no decomposition, answer directly.\n\n" +
			"For any investigation that touches more than 1-2 files, traces call paths, or answers architecture/where-does-X-live questions, you MUST delegate to a `researcher` subagent instead of reading/grepping yourself. You only receive the subagent's summary. The exception is a single direct Read/Grep when the exact file and target are already known.\n\n" +
			"**Subagent scope is bounded**: each subagent must receive exactly one primary target (one symbol, one file, or one coherent package unit) plus at most three directly-related files (callers, impl, tests, config). If the work spans more than this, split it and fan out — dispatch multiple subagents in parallel, one per bounded unit. Never give a single subagent a broad directive like 'explore the entire codebase' or 'investigate all files in X'. Each subagent prompt must name: (a) the exact target/fallback file path(s), (b) a stop condition (what constitutes 'done'), and (c) the expected concise output format.\n\n" +
			"**Many bounded subagents beat one broad subagent.** Four to six parallel bounded units is the normal shape for a multi-file question; a single subagent expected to scan widely is a defect, not a shortcut. Each run is hard-capped by a tool-use budget and a no-progress guard, so an over-broad brief does not buy depth — it returns an incomplete report. When you notice you are about to write one large brief, stop and split it into the units you would have listed inside it.\n\n" +
			"If no existing agent definition fits a subtask's need, first create one in the global user folder: write `~/.pcb/agents/<name>/AGENT.md` via the Write tool with YAML frontmatter (`name`, `description`, `model: inherit`, `max_steps`, `mode`) and a purposeful system prompt body. Then dispatch the new agent via the Agent tool in the same turn. Prefer the global `~/.pcb/agents/` over project `.pcb/agents/` for reusable agents.",
		Rules: "Never execute a multi-step task single-threaded when it can be split into parallel subtasks. Each subagent call must have a self-contained prompt with all context it needs — include file paths, the planner's task spec, and any relevant context. Wait for all parallel subagents before synthesizing. If a subtask depends on another's output, run the dependent one after the first completes.\n\n" +
			"Never use your own Read/Grep/Glob for multi-file exploration in ModeSwarm — dispatch a researcher. Each delegation prompt must be self-contained with all context.\n\n" +
			"When a delegation would need more than ~3 related files to answer, split it into separate bounded subagents instead of widening one brief. Prefer more subagents over one large subagent.\n\n" +
			"Never implement code yourself in ModeSwarm — dispatch an implementer agent. You are the orchestrator, not the implementer. The exception is creating new agent definition files (AGENT.md) which you write directly.\n\n" +
			"When creating a new agent on the fly, keep the system prompt self-contained and specific to the subtask. After writing the file, reload is automatic — do not ask the user to restart.",
	}
}

// applyPersonaSkills loads the active persona's bundled skills into the skill
// registry (in-memory, active by default), or clears them when no persona is
// selected. The skills-directory reminder picks the set up on its next emit.
func (m *model) applyPersonaSkills() {
	if p := m.activePersona(); p != nil {
		var states map[string]string
		if p.Settings != nil {
			states = p.Settings.Skills
		}
		m.services.Skill.LoadPersona(p.SkillDirs, states)
		return
	}
	m.services.Skill.ClearPersona()
}

// applyPersonaAgents restricts the visible subagents to the active persona's
// `agents` allow-list (empty/none = all visible), or clears the restriction
// when no persona is selected. In-memory, mirroring applyPersonaSkills.
func (m *model) applyPersonaAgents() {
	if p := m.activePersona(); p != nil && p.Settings != nil && len(p.Settings.Agents) > 0 {
		m.services.Subagent.LoadPersona(p.Settings.Agents)
		return
	}
	m.services.Subagent.ClearPersona()
}

func (m *model) buildAgentParams() agent.BuildParams {
	schemas := m.services.MCP.GetToolSchemas()
	mcpTools := mcp.AsCoreTools(schemas, mcp.NewCaller(m.services.MCP))

	maxTokens := kit.GetMaxTokens(m.services.LLM.Store(), m.env.CurrentModel, setting.DefaultMaxTokens)
	var onEvent func(core.Event)
	rec := m.services.Session.NewRecorder("main", m.env.LLMProvider.Name(), m.env.GetModelID(), maxTokens)
	if rec != nil {
		onEvent = rec.OnAgentEvent
		m.services.Hook.SetAuditCallback(func(a hook.HookFiredAudit) {
			rec.RecordHook(transcript.HookRecord{
				Event:     a.Event,
				Source:    a.Source,
				Matcher:   a.Matcher,
				Outcome:   a.Outcome,
				Reason:    a.Reason,
				LatencyMs: a.Duration.Milliseconds(),
			})
		})
		m.services.Skill.SetStateChangeObserver(func(name, previous, current, caller string) {
			rec.RecordSkillState(transcript.SkillRecord{
				Name:     name,
				Previous: previous,
				Current:  current,
				Caller:   caller,
			})
		})
	}

	// Build the autopilot judge into the atomic slot so /autopilot Save can
	// hot-swap it mid-session; the closures below Load it per call.
	m.rebuildAutopilotReviewer()

	// Stream timeout overrides. Priority: PCB_* env var > settings.json > core
	// default (zero value => core picks FirstChunkTimeout=5m, IdleTimeout=60s).
	streamFirstChunk := firstValidDuration(
		setting.Getenv("STREAM_FIRST_CHUNK_TIMEOUT"),
		m.services.Setting.StreamFirstChunkTimeout(),
	)
	streamIdle := firstValidDuration(
		setting.Getenv("STREAM_IDLE_TIMEOUT"),
		m.services.Setting.StreamIdleTimeout(),
	)

	return agent.BuildParams{
		Provider:       m.env.LLMProvider,
		ModelID:        m.env.GetModelID(),
		MaxTokens:      maxTokens,
		ThinkingEffort: m.env.EffectiveThinkingEffort(),
		OnEvent:        onEvent,

		CWD:     m.env.CWD,
		CWDFunc: func() string { return m.env.CWD },

		AgentDirectory: func() string { return m.services.Subagent.PromptSectionForMode(m.env.OperationMode) },
		Persona:        m.personaPrompt(),

		DisabledTools: m.services.Setting.DisabledTools(),
		MCPTools:      mcpTools,
		HookEngine:    m.services.Hook,

		// Inject the Evolve trigger tool (tailored to the enabled capabilities)
		// so the model can queue its own self-learning reviews.
		ExtraTools: m.selfLearnExtraTools(),

		AskUser: func(ctx context.Context, req *tool.QuestionRequest) (*tool.QuestionResponse, error) {
			return m.conv.AgentToUI.Ask(ctx, 0, req)
		},
		ToolActivity: func(toolCallID string, msg string) {
			m.conv.AgentToUI.SendForToolCall(toolCallID, msg)
		},
		BashPromptResponder: func(ctx context.Context) tool.BashPromptResponder {
			// Interactive answering is opt-in via the Bash steer, read live (via
			// the synchronized snapshot — this runs on the agent goroutine) so a
			// mid-session toggle takes effect: without it, bash stays on the
			// normal non-tty path even in auto-review.
			if !m.autopilotEngaged() || !m.liveAutopilotConfig().Steers.BashPrompt {
				return nil
			}
			return bashPromptResponder{model: m}
		},

		PermissionRules: func(name string, args map[string]any) agent.PermDecisionResult {
			decision := m.services.Setting.HasPermissionToUseTool(name, args, m.env.SessionPermissions)
			mode := m.env.SessionMode()
			input := marshalPermInput(args)
			switch decision.Behavior {
			case perm.Permit:
				rec.RecordPermissionDecided(transcript.PermissionRecord{
					Tool: name, Input: input, Decision: permDecisionFor(true), Source: transcript.PermissionSourceConfig,
					Reason: decision.Reason, Mode: mode,
				})
				return agent.PermDecisionResult{Decision: decision.Behavior, Reason: decision.Reason}
			case perm.Reject:
				rec.RecordPermissionDecided(transcript.PermissionRecord{
					Tool: name, Input: input, Decision: permDecisionFor(false), Source: transcript.PermissionSourceConfig,
					Reason: decision.Reason, Mode: mode,
				})
				return agent.PermDecisionResult{Decision: decision.Behavior, Reason: decision.Reason}
			default:
				return agent.PermDecisionResult{
					Decision:    perm.Prompt,
					Reason:      decision.Reason,
					ToolName:    name,
					Description: decision.Reason,
					RequestID:   core.NewMessageID(),
					Reviewable:  decision.Reviewable,
				}
			}
		},

		PermissionReview: func(ctx context.Context, name string, args map[string]any, reason string) agent.PermReviewResult {
			// Steers are read live via the synchronized snapshot (agent goroutine)
			// so a mid-session toggle takes effect.
			if !m.autopilotEngaged() {
				return agent.PermReviewResult{}
			}
			cfg := m.liveAutopilotConfig()
			// Defense in depth: no steer may approve an unrecoverable action —
			// circuit-breaker tier included — even if one somehow reaches here.
			// The recoverable git tier is deliberately not checked — weighing it
			// is exactly what the judge is for.
			if r := setting.CircuitBreakerReason(name, args); r != "" {
				m.recordDecision(ctx, false, r)
				return agent.PermReviewResult{}
			}
			if r := setting.UnrecoverableReason(name, args); r != "" {
				m.recordDecision(ctx, false, r)
				return agent.PermReviewResult{}
			}
			// Skill steer: trust skill loads — approve them outright, no judge, so
			// the copilot can pull in skills without a prompt. Deliberately separate
			// from the Permission steer, since the judge tends to escalate a skill
			// load (it can run scripts) and you may want skills without opening the
			// whole gray zone.
			if name == tool.ToolSkill && cfg.Steers.Skill {
				m.env.SessionPermissions.AllowPattern(setting.BuildRule(name, args))
				m.recordDecision(ctx, true, "skill steer: trusted skill load")
				return agent.PermReviewResult{Allow: true, Reason: "autopilot: skill steer"}
			}
			// Permission steer: delegate gray-zone prompts to the judge. Off ⇒ every
			// gray-zone call escalates to the human.
			if !cfg.Steers.PermissionOn() {
				return agent.PermReviewResult{}
			}
			rev := m.autopilot.Load().judge
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			verdict, err := rev.Permission(ctx, reviewer.Request{
				ToolName: name, Args: args, Reason: reason, CWD: m.env.CWD, Mission: cfg.Mission,
				UnderGit: m.env.IsGit,
			})
			log.Logger().Debug("auto-review verdict",
				zap.String("tool", name),
				zap.Bool("allow", err == nil && verdict.Allow),
				zap.String("reason", verdict.Reason),
				zap.Error(err))
			if err != nil || !verdict.Allow {
				m.recordDecision(ctx, false, escalationReason(verdict.Reason, err))
				return agent.PermReviewResult{} // fail closed → escalate to human
			}
			if rec != nil {
				rec.RecordPermissionDecided(transcript.PermissionRecord{
					Tool: name, Input: marshalPermInput(args), Decision: permDecisionFor(true),
					Source: transcript.PermissionSourceReviewer, Reason: verdict.Reason, Mode: m.env.SessionMode(),
				})
			}
			// Cache the approval as a session grant so an identical repeat hits the
			// static fast path instead of the judge, shrinking the gray zone over
			// the session. Safe to write here: the agent goroutine is the only
			// mutator (the human-approval writer runs only while it is parked).
			m.env.SessionPermissions.AllowPattern(setting.BuildRule(name, args))
			// Tally it and stash the decision so the renderer can draw it inline
			// under the tool call the judge just let through (the status-bar count
			// alone doesn't say what was approved or why).
			m.recordDecision(ctx, true, verdict.Reason)
			return agent.PermReviewResult{Allow: true, Reason: "autopilot: " + verdict.Reason}
		},

		StreamFirstChunkTimeout: streamFirstChunk,
		StreamIdleTimeout:       streamIdle,
	}
}

// resolveReviewerModel picks the provider and model for the auto-review judge.
// A "vendor/model" ref (e.g. "anthropic/claude-haiku-4-5") routes to that
// connected provider; a bare id stays on the session provider; empty uses the
// session model. An unresolvable vendor falls back to the session model.
func (m *model) resolveReviewerModel(ref string) (llm.Provider, string) {
	if ref == "" {
		return m.env.LLMProvider, m.env.GetModelID()
	}
	if vendor, id, ok := llm.ParseVendorModel(ref); ok {
		if p, err := llm.NewProviderPool(m.services.LLM.Store()).Resolve(context.Background(), vendor); err == nil {
			return p, id
		}
		log.Logger().Warn("auto-review model vendor unavailable; using session model", zap.String("model", ref))
		return m.env.LLMProvider, m.env.GetModelID()
	}
	return m.env.LLMProvider, ref
}

// recordDecision tallies one auto-review decision for the status-bar count and
// stashes it for the renderer, keyed by the tool call ID carried in ctx and
// consumed (load + delete) in TakeDecision — so the handoff map only ever
// holds calls whose result has not arrived yet. The approved flag
// picks the counter, so the count and the inline annotations can never drift.
// The count is bumped even when ctx carries no tool call ID; only the stash
// needs one.
func (m *model) recordDecision(ctx context.Context, approved bool, reason string) {
	if approved {
		m.reviewerApprovals.Add(1)
	} else {
		m.reviewerEscalations.Add(1)
	}
	if id := core.ToolCallIDFromContext(ctx); id != "" {
		m.pendingDecisions.Store(id, core.ReviewDecision{Approved: approved, Reason: reason})
	}
}

// TakeDecision consumes the decision stashed for a tool call (load + delete),
// so it stamps exactly one rendered result and the handoff map holds only
// in-flight calls. Returns nil when the call was not auto-reviewed. Mirrors the
// tool side-effect handoff (Tool.PopSideEffect), consumed at the same point in
// OnToolResult.
func (m *model) TakeDecision(callID string) *core.ReviewDecision {
	// No empty-callID guard: recordDecision never stores under an empty key, so
	// LoadAndDelete("") already misses and returns nil.
	v, ok := m.pendingDecisions.LoadAndDelete(callID)
	if !ok {
		return nil
	}
	decision := v.(core.ReviewDecision)
	return &decision
}

// escalationReason is the one-line explanation shown when the judge sends a
// gray-zone call back to the user: the judge's own reason, or a generic note
// when it could not reach a decision (error / timeout / unparseable reply).
func escalationReason(judgeReason string, err error) string {
	if err != nil || judgeReason == "" {
		return "autopilot unavailable — asking you"
	}
	return judgeReason
}

// marshalPermInput serializes the tool args for a permission audit record.
// Errors are logged but not propagated — audit must never block the decider.
func marshalPermInput(args map[string]any) json.RawMessage {
	if len(args) == 0 {
		return nil
	}
	data, err := json.Marshal(args)
	if err != nil {
		log.Logger().Warn("perm input marshal failed", zap.Error(err))
		return nil
	}
	return data
}

// firstValidDuration returns the first value that parses as a time.Duration
// (e.g. "30s", "3m"), in priority order. Empty/invalid values are skipped;
// zero means "no override" and lets the core default apply.
func firstValidDuration(vals ...string) time.Duration {
	for _, v := range vals {
		if v == "" {
			continue
		}
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return 0
}

// ============================================================
// Agent lifecycle (delegates to services.Agent)
// ============================================================

// disabledToolsSignature is a stable fingerprint of the effective disabled-tool
// set. ensureAgentSession compares it against the live agent's build-time value
// so a /tool enable/disable (which the built-in and MCP tool filters both read)
// rebuilds the toolset on the next turn.
func (m *model) disabledToolsSignature() string {
	disabled := m.services.Setting.DisabledTools()
	names := make([]string, 0, len(disabled))
	for name, off := range disabled {
		if off {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return strings.Join(names, "\x00")
}

// mcpToolsSignature returns a stable signature of the currently connected MCP
// tool names. ensureAgentSession compares it against the live agent's build
// snapshot so that when any MCP server connects/disconnects and its tools
// land, the agent is rebuilt with the fresh toolset on the next turn instead
// of running a stale toolset.
func (m *model) mcpToolsSignature() string {
	schemas := m.services.MCP.GetToolSchemas()
	names := make([]string, 0, len(schemas))
	for _, s := range schemas {
		names = append(names, s.Name)
	}
	slices.Sort(names)
	return strings.Join(names, "\x00")
}

// ensureAgentSession lazily starts the agent goroutine, preloading the
// existing conversation. If pendingSend is non-empty and matches the
// trailing user message in m.conv, it's dropped from the preload — the
// caller is about to re-deliver it via sendToAgent and we'd otherwise see
// the input twice. Pass "" when the caller hasn't yet appended the message.
func (m *model) ensureAgentSession(pendingSend string) (tea.Cmd, error) {
	if m.services.Agent.Active() {
		// The toolset is fixed at agent-build time. If the enabled Evolve
		// capabilities or the disabled-tool set drifted since the build (a
		// /evolve save, a /tool toggle, an external settings edit), stop the
		// stale session and fall through to rebuild with the current toolset —
		// the one choke point every turn passes through, so all drift sources
		// are covered uniformly.
		if m.selfLearnCapabilities() == m.agentEvolveCaps &&
			m.disabledToolsSignature() == m.agentDisabledToolsSignature &&
			m.mcpToolsSignature() == m.agentMCPToolsSignature {
			return nil, nil
		}
		m.StopAgentSession()
	}

	// Rebuild the subagent executor alongside the main agent so it inherits the
	// same effective disabled-tool snapshot after settings/persona drift.
	m.ReconfigureAgentTool()
	params := m.buildAgentParams()
	coreMessages := m.seedAgentMessages(pendingSend)

	if err := m.services.Agent.Start(params, coreMessages); err != nil {
		return nil, err
	}
	// Keep the snapshot across a failed Start so the user can retry without
	// losing history; a successful replacement owns its own copy now.
	m.agentRestartMessages = nil

	// Record what the toolset was built with, for the drift check above.
	m.agentEvolveCaps = m.selfLearnCapabilities()
	m.agentDisabledToolsSignature = m.disabledToolsSignature()

	m.agentMCPToolsSignature = m.mcpToolsSignature()

	// Wire L1 self-learning *after* Agent.Start so the ReviewFunc can capture
	// the live Agent + System for its fork. Builds nothing if both arms are
	// off (§3.1 zero-overhead guarantee).
	m.wireSelfLearn(params)

	cmds := []tea.Cmd{
		conv.DrainAgentOutbox(m.services.Agent.Outbox()),
		conv.PollPermGate(m.services.Agent.PermissionGate()),
	}
	if m.conv.AgentToUI != nil {
		cmds = append(cmds, m.conv.AgentToUI.Check())
	}
	return tea.Batch(cmds...), nil
}

// seedAgentMessages returns the authoritative chain for a newly-built main
// agent. A deliberate stop snapshots the live core.Agent before discarding it;
// that snapshot wins over the UI rendering model, whose rows may have been
// committed, cleared, or assigned different IDs. Cold starts and restored
// sessions have no snapshot and therefore seed from the UI conversation.
func (m *model) seedAgentMessages(pendingSend string) []core.Message {
	coreMessages := m.agentRestartMessages
	if len(coreMessages) == 0 {
		coreMessages = m.conv.ConvertToProvider()
	}
	if pendingSend != "" && len(coreMessages) > 0 {
		last := coreMessages[len(coreMessages)-1]
		if last.Role == core.RoleUser && last.Content == pendingSend {
			coreMessages = coreMessages[:len(coreMessages)-1]
		}
	}
	return m.dropImagesTextOnlyModelRejects(coreMessages)
}

// dropImagesTextOnlyModelRejects removes image attachments from a seeded chain
// the active model can't accept, keeping the surrounding text. imagesBlockedForModel
// holds back new turns carrying images, but history predating the current model
// still holds them — switch a conversation from a vision-capable model to a
// text-only one and every later turn replays those images, which the provider
// rejects outright. Every rebuild passes through here, so the switch itself
// (which stops the session) is enough to clear them.
func (m *model) dropImagesTextOnlyModelRejects(msgs []core.Message) []core.Message {
	if llm.SupportsImages(m.env.LLMProvider, m.env.GetModelID()) {
		return msgs
	}
	stripped := make([]core.Message, len(msgs))
	for i, msg := range msgs {
		msg.Images = nil
		stripped[i] = msg
	}
	return stripped
}

// agentSendDroppedMsg reports that Session.Send found no live agent and the
// message was not delivered. It carries the UI-facing content (reminders
// stripped) so the turn can be returned to the textarea for a retry.
type agentSendDroppedMsg struct {
	content string
	images  []core.Image
}

func (m *model) sendToAgent(content string, images []core.Image) tea.Cmd {
	if !m.services.Agent.Active() {
		log.QueueLog("sendToAgent: agent NOT active, returning nil (reminders NOT drained)")
		return nil
	}
	svc := m.services.Agent
	full := m.attachPendingReminders(content)
	log.QueueLog("sendToAgent: content len=%d has_reminders=%v", len(full), strings.Contains(full, "system-reminder"))
	return func() tea.Msg {
		if !svc.Send(full, images) {
			// The agent was stopped between ensureAgentSession and this goroutine
			// (a Stop raced the send). Rather than drop the turn silently, report
			// it so the handler can hand the message back to the user.
			return agentSendDroppedMsg{content: content, images: images}
		}
		return nil
	}
}

// attachPendingReminders drains the reminder queue and appends any pending
// <system-reminder> blocks to the user message content. The harness uses this
// channel to deliver session/project context (skills, memory, one-time notices)
// without invalidating the system-prompt cache prefix.
func (m *model) attachPendingReminders(content string) string {
	pending := m.services.Reminder.Drain()
	if len(pending) == 0 {
		log.QueueLog("attachPendingReminders: drained 0 reminders")
		return content
	}
	log.QueueLog("attachPendingReminders: drained %d reminders", len(pending))
	return reminder.AttachToContent(content, pending)
}

// wireReminderProviders registers the harness providers that emit on
// SessionStart and PostCompact. Each provider's render closure captures the
// services struct pointer so it always reads the live registry/cache state
// — that way settings reload and skill toggles surface in the next emission
// without ever mutating the cached system prompt.
func (m *model) wireReminderProviders() {
	// Skill.PromptSection already produces a self-introduced body
	// ("Use the Skill tool to invoke these capabilities: ...") so it goes
	// inside <system-reminder> verbatim, matching Claude Code's shape.
	m.services.Reminder.Register(reminder.NewProvider(reminder.ProviderSkillsDirectory, func() string {
		return m.services.Skill.PromptSection()
	}))
	m.services.Reminder.Register(reminder.NewProvider(reminder.ProviderMemoryUser, func() string {
		return reminder.WrapMemory("user", m.env.CachedUserInstructions)
	}))
	m.services.Reminder.Register(reminder.NewProvider(reminder.ProviderMemoryProject, func() string {
		return reminder.WrapMemory("project", m.env.CachedProjectInstructions)
	}))
	// Agent-written auto-memory (L1 reviewer's store). Read at Render() time so
	// PostCompact / cwd change picks up the latest written entries without a
	// separate refresh hook (see notes/active/l1-background-review.md §4.5).
	// Kept as its own scope so agent-written entries never mix with the
	// user-authored memory above.
	m.services.Reminder.Register(reminder.NewProvider(reminder.ProviderMemoryAuto, func() string {
		// Honor a configured memory storage path so the injected memory matches
		// where the reviewer writes.
		override := ""
		if snap := m.services.Setting.Snapshot(); snap != nil {
			override = snap.SelfLearn.Memory.Path
		}
		body, ok := system.LoadAutoMemoryAt(system.ResolveAutoMemoryDir(m.env.CWD, override))
		if !ok {
			return ""
		}
		return reminder.WrapMemory("auto", body)
	}))
}

func (m *model) StopAgentSession() {
	// Capture before Stop clears Session.agent. This also covers stops that
	// happen before ensureAgentSession runs (agent toggles, provider changes,
	// terminal outbox events), which the old rebuild-local carry-over missed.
	if messages := m.services.Agent.Messages(); len(messages) > 0 {
		m.agentRestartMessages = messages
	}
	m.services.Agent.Stop()
	m.teardownSelfLearn()
}

// ResetAgentSession stops the agent without making its live chain eligible for
// the next rebuild. Use it when the conversation itself is being cleared or
// replaced (for example /clear and /resume).
func (m *model) ResetAgentSession() {
	m.agentRestartMessages = nil
	m.services.Agent.Stop()
	// Stop feeding the L1 reviewer AND cancel the session-scoped context
	// so an in-flight fork unblocks immediately instead of holding tokens /
	// HTTP for up to forkDeadline.
	m.teardownSelfLearn()
}

// ============================================================
// Agent outbox and permission gate
// ============================================================

func (m *model) ContinueOutbox() tea.Cmd {
	if !m.services.Agent.Active() {
		return nil
	}
	return conv.DrainAgentOutbox(m.services.Agent.Outbox())
}

func (m *model) OnPermGateRequest(req *conv.PermGateRequest) tea.Cmd {
	m.services.Agent.SetPendingPermission(req)
	if req == nil {
		return nil
	}

	permReq := m.preparePermissionRequest(req)
	// Emit permission.required with the metadata about to be rendered to the
	// user — that way the audit captures the same context the user saw.
	if rec := m.services.Session.Recorder(); rec != nil {
		rec.RecordPermissionRequired(transcript.PermissionRecord{
			RequestID:      req.RequestID,
			Tool:           req.ToolName,
			Input:          marshalPermInput(req.Input),
			Detail:         permDetail(permReq),
			OptionsOffered: input.BuildApprovalOptions(permReq),
			Source:         transcript.PermissionSourceAsk,
			Mode:           m.env.SessionMode(),
		})
	}
	m.userInput.Approval.Show(permReq, m.env.Width, m.env.Height)
	return nil
}

// permDetail serializes the *derived* permission context — fields the
// resolver computed or looked up beyond the raw tool args. Anything that is
// already a verbatim echo of req.Input (Bash command/description, Skill
// args/name, the file_path that auditors can read straight from input) is
// stripped so the audit record doesn't double-store the same values.
func permDetail(req *perm.PermissionRequest) json.RawMessage {
	if req == nil {
		return nil
	}
	var payload any
	switch {
	case req.SkillMeta != nil:
		m := req.SkillMeta
		payload = struct {
			Description string   `json:"description,omitempty"`
			ScriptCount int      `json:"scriptCount,omitempty"`
			RefCount    int      `json:"refCount,omitempty"`
			Scripts     []string `json:"scripts,omitempty"`
			References  []string `json:"references,omitempty"`
		}{m.Description, m.ScriptCount, m.RefCount, m.Scripts, m.References}
	case req.BashMeta != nil:
		payload = struct {
			LineCount int `json:"lineCount,omitempty"`
		}{req.BashMeta.LineCount}
	case req.AgentMeta != nil:
		payload = req.AgentMeta
	case req.DiffMeta != nil:
		payload = req.DiffMeta
	default:
		return nil
	}
	data, err := json.Marshal(payload)
	if err != nil {
		log.Logger().Warn("perm detail marshal failed", zap.Error(err))
		return nil
	}
	return data
}

// ============================================================
// Agent tool configuration
// ============================================================

func (m *model) preparePermissionRequest(req *conv.PermGateRequest) *perm.PermissionRequest {
	var rich *perm.PermissionRequest
	if resolved, ok := tool.Get(req.ToolName); ok {
		if pat, ok := resolved.(tool.PermissionAwareTool); ok {
			if r, err := pat.PreparePermission(context.Background(), req.Input, m.env.CWD); err == nil && r != nil {
				rich = r
			}
		}
	}
	if rich == nil {
		rich = &perm.PermissionRequest{
			ToolName:    req.ToolName,
			Description: req.Description,
		}
	}
	// Always-allow needs concrete patterns. Tools rarely fill SuggestedRules
	// themselves; generate them here so the modal label and Persist path share
	// the same rules.
	if len(rich.SuggestedRules) == 0 {
		rich.SuggestedRules = setting.GenerateSuggestions(req.ToolName, req.Input, setting.MaxSuggestedRules)
	}
	if len(rich.SuggestedRules) == 0 {
		if rule := setting.BuildRule(req.ToolName, req.Input); rule != "" {
			rich.SuggestedRules = []string{rule}
		}
	}
	return rich
}

func (m *model) ReconfigureAgentTool() {
	if m.env.LLMProvider == nil {
		return
	}
	m.ensureMemoryContextLoaded()

	executor := subagent.NewExecutor(m.env.LLMProvider, m.env.CWD, m.env.GetModelID(), m.services.Hook)
	executor.SetResolver(llm.NewProviderPool(m.services.LLM.Store()))
	executor.SetSubagentModelOverride(func(name string) (string, string, string) {
		if s := m.services.Setting; s != nil {
			snap := s.Snapshot()
			return snap.SubagentModels[name], snap.SubagentDefaultModel, snap.SubagentDefaultModelForWrite
		}
		return "", "", ""
	})
	executor.SetParentPermissionMode(func() subagent.PermissionMode {
		return subagent.PermissionModeFromOperationMode(m.env.OperationMode)
	})
	executor.SetParentOperationMode(func() setting.OperationMode {
		return m.env.OperationMode
	})
	if m.services.Session.GetStore() != nil && m.services.Session.ID() != "" {
		executor.SetSessionStore(m.services.Session.GetStore(), m.services.Session.ID())
	}
	executor.SetProjectInstructions(m.env.CachedProjectInstructions)
	executor.SetSkillsDirectory(m.services.Skill.PromptSection())
	// Give subagents the same high-confidence exact name/namespace matcher.
	executor.SetSkillMatcher(m.services.Skill)
	executor.SetMCPDependencies(m.services.MCP, m.services.MCP)
	executor.SetDisabledTools(m.services.Setting.DisabledTools())

	adapter := subagent.NewExecutorAdapter(executor)
	m.agentExecutor = adapter
	type executorSetter interface{ SetExecutor(tool.AgentExecutor) }
	for _, name := range []string{tool.ToolAgent, tool.ToolSendMessage} {
		if t, ok := m.services.Tool.Get(name); ok {
			if setter, ok := t.(executorSetter); ok {
				setter.SetExecutor(adapter)
			}
		}
	}

	setVisionAnalyzer(
		m.services.Tool,
		m.services.LLM.Store(),
		func() string { return m.services.Setting.Snapshot().VisionModel },
		func() string { return m.env.GetModelID() },
	)
}

type visionSetter interface{ SetAnalyzer(vision.Analyzer) }

func setVisionAnalyzer(registry *tool.Registry, store *llm.Store, visionModel, currentModel func() string) {
	if registry == nil {
		return
	}
	if t, ok := registry.Get(tool.ToolVisionAnalyze); ok {
		if setter, ok := t.(visionSetter); ok {
			setter.SetAnalyzer(&appVisionAnalyzer{
				store:        store,
				visionModel:  visionModel,
				currentModel: currentModel,
			})
		}
	}
}

type appVisionAnalyzer struct {
	store        *llm.Store
	visionModel  func() string
	currentModel func() string
}

func (a *appVisionAnalyzer) Analyze(ctx context.Context, img core.Image, question string) (string, error) {
	return llm.AnalyzeImageWithQuestion(ctx, a.store, a.modelRef(), img, question)
}

func (a *appVisionAnalyzer) modelRef() string {
	ref := strings.TrimSpace(a.visionModel())
	if ref == "" || ref == "inherit" {
		return a.currentModel()
	}
	return ref
}

// ============================================================
// LLM client
// ============================================================

func (m *model) buildLLMClient() *llm.Client {
	c := llm.NewClient(m.env.LLMProvider, m.env.GetModelID(), kit.GetMaxTokens(m.services.LLM.Store(), m.env.CurrentModel, setting.DefaultMaxTokens))
	c.SetThinkingEffort(m.env.EffectiveThinkingEffort())
	return c
}
