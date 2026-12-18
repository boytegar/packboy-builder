// Submit dispatch — what happens when the user presses Enter, plus the
// single SubmitToAgent exit point that every input path funnels through.
// Lives entirely on *model so a reader can follow Enter → agent without
// jumping packages.
package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/boytegar/packboy-builder/internal/app/input"
	"github.com/boytegar/packboy-builder/internal/core"
	"github.com/boytegar/packboy-builder/internal/llm"
	"github.com/boytegar/packboy-builder/internal/log"
	"github.com/boytegar/packboy-builder/internal/skill"
)

// visionAnalysisMsg carries the vision model's image analysis back to the UI
// goroutine. Err != nil means the pre-pass failed and the turn was not
// submitted (images were not sent to the main model).
type visionAnalysisMsg struct {
	Analysis string
	Err      error
}

// visionPrePassTimeout caps the vision pre-pass LLM call. A vision model that
// hangs should not stall the turn indefinitely — the user can retry.
const visionPrePassTimeout = 60 * time.Second

// handleSubmit is the Enter handler. Reads the textarea; if a turn is
// already streaming, queues for later; otherwise runs the submission
// pipeline.
func (m *model) handleSubmit() tea.Cmd {
	return m.submitInput(strings.TrimSpace(m.userInput.FullValue()))
}

func (m *model) submitInput(raw string) tea.Cmd {
	m.userInput.PromptSuggestion.Clear()

	// Model settings can open while a turn is active; other commands retain
	// the normal queue and compaction guards.
	if strings.EqualFold(raw, "/models") {
		m.userInput.Reset()
		result, cmd, _ := m.executeCommand(context.Background(), raw)
		if result != "" {
			m.conv.AddNotice(result)
			return tea.Batch(append(m.CommitMessages(), cmd)...)
		}
		return cmd
	}

	if raw == "" && len(m.userInput.Images.Pending) == 0 {
		return nil
	}

	if m.conv.Stream.Active {
		log.QueueLog("handleSubmit: stream active, enqueue %q", raw)
		return m.enqueueWhileStreaming(raw)
	}

	// A manual /compact computes its summary asynchronously, then applies it
	// in place. Accepting a message in that window would race the compaction
	// (the summary predates the new message, so an in-place replace could drop
	// it). Hold submission until compaction finishes; the textarea keeps the
	// text so the user just presses Enter again.
	if m.conv.Compact.Active {
		m.conv.AddNotice("Compaction in progress — please resubmit in a moment.")
		return nil
	}

	log.QueueLog("handleSubmit: stream idle, normal submit %q", raw)
	m.conv.Compact.ClearResult()
	return m.dispatchSubmission(raw)
}

// enqueueWhileStreaming parks the input in the queue and resets the
// textarea. The queued item is dequeued either by drainInputQueueWhileIdle
// (on stream cancel / edit exit) or by drainTurnQueues (at turn boundary).
func (m *model) enqueueWhileStreaming(raw string) tea.Cmd {
	images := m.userInput.PendingImages()
	if m.userInput.Queue.Enqueue(raw, images) < 0 {
		m.conv.AddNotice("Input queue is full. Please wait for the current turn to complete.")
		return nil
	}
	m.userInput.Reset()
	log.QueueLog("enqueueWhileStreaming: queued %q queueLen=%d", raw, m.userInput.Queue.Len())
	return nil
}

// dispatchSubmission runs the submission pipeline: exit shortcut →
// prompt-hook gate → history → slash command? → otherwise send to
// agent. Shared by the Enter handler and drainInputQueueWhileIdle.
func (m *model) dispatchSubmission(raw string) tea.Cmd {
	if input.IsExitRequest(raw) {
		cmd, _ := m.QuitWithCancel()
		return cmd
	}

	// A human turn resets the auto-continue budget; a copilot-driven continuation
	// (flagged) does not, so MaxContinuations bounds a run of consecutive
	// auto-turns rather than the whole session. Capture the copilot's note now,
	// before the flag resets, so the built message can wear its "⎿ autopilot ·
	// N/M" continuation annotation.
	autopilotNote := ""
	if m.autopilotContinuing {
		// A capped run counts toward its ceiling ("2/5"). An uncapped one has no
		// denominator, and a bare "2" hanging off the mark reads like a truncated
		// fraction — so it says what the number is instead.
		if m.env.AutoPilot.ContinuationsUnlimited() {
			autopilotNote = fmt.Sprintf("step %d", m.autopilotContinuations)
		} else {
			autopilotNote = fmt.Sprintf("%d/%d", m.autopilotContinuations, m.env.AutoPilot.ResolvedMaxContinuations())
		}
		m.autopilotContinuing = false
	} else {
		m.autopilotContinuations = 0
	}

	if blocked, reason := m.checkPromptHook(context.Background(), raw); blocked {
		m.conv.AddNotice("Prompt blocked: " + reason)
		m.userInput.Reset()
		return tea.Batch(m.CommitMessages()...)
	}

	m.userInput.RecordSubmission(m.env.CWD, raw)

	if cmd, handled := m.runSlashCommandIfMatched(raw); handled {
		return cmd
	}

	mentions := input.ExtractSkillMentions(raw)
	var resolvedSkills []*skill.Skill
	var pluginRoot string
	if len(mentions) > 0 {
		var err error
		resolvedSkills, pluginRoot, err = input.ResolveSkillMentions(m.services.Skill, mentions)
		if err != nil {
			m.conv.AddNotice(err.Error())
			return tea.Batch(m.CommitMessages()...)
		}
	}

	msg, ok := m.buildUserMessage(raw)
	if !ok {
		return tea.Batch(m.CommitMessages()...)
	}

	if len(resolvedSkills) > 0 {
		msg.Content = input.BuildSkillMentionsPrompt(m.services.Skill, resolvedSkills, msg.Content)
		if pluginRoot != "" && m.services.Agent != nil {
			m.services.Agent.SetPluginRoot(pluginRoot)
		}
	}
	// Vision pre-pass: when images are present and a VisionModel is configured,
	// route the images to the vision model first. Its text analysis is merged
	// into the prompt as a system-reminder and the images are stripped, so a
	// text-only main model can act on the image content. The turn is deferred:
	// we stash the message, emit an async llm.AnalyzeImages cmd, and resume
	// (append + submit) when the analysis arrives (handleVisionAnalysis).
	if len(msg.Images) > 0 && m.visionModelConfigured() {
		msg.AutopilotNote = autopilotNote
		m.pendingVisionMsg = &msg
		m.userInput.Reset()
		m.conv.AnalyzingImages = true
		return tea.Batch(m.visionPrePassCmd(msg.Images), m.SpinnerTickCmd())
	}
	// Hold the turn (keeping the input) if it carries images the active model
	// can't accept, rather than letting the provider reject the request.
	if m.imagesBlockedForModel(msg.Images) {
		return tea.Batch(m.CommitMessages()...)
	}
	// Auto-invoke matching active skills: enqueue their full instructions as
	// a <system-reminder> so the model can use them without an explicit
	// Skill tool call. Conservative match on name/description keywords.
	msg.AutopilotNote = autopilotNote
	m.conv.Append(msg)
	m.userInput.Reset()
	return m.SubmitToAgent(msg.Content, msg.Images)
}

// runSlashCommandIfMatched returns (cmd, true) if `raw` is a slash command
// the controller handled, or (nil, false) if it should fall through to a
// provider turn.
func (m *model) runSlashCommandIfMatched(raw string) (tea.Cmd, bool) {
	ctrl := input.NewSlashCommandController(m.slashCommandEnv())
	return ctrl.HandleSubmit(raw)
}

// buildUserMessage resolves image references in raw text into a ChatMessage
// ready to append. Returns ok=false if image resolution failed (in which
// case a notice has already been appended to conv).
func (m *model) buildUserMessage(raw string) (core.ChatMessage, bool) {
	content, fileImages, err := input.ProcessImageRefs(m.env.CWD, raw)
	if err != nil {
		m.conv.AddNotice("Image error: " + err.Error())
		return core.ChatMessage{}, false
	}
	displayContent := content
	content, inlineImages := m.userInput.ExtractInlineImages(content)
	allImages := make([]core.Image, 0, len(inlineImages)+len(fileImages))
	allImages = append(allImages, inlineImages...)
	allImages = append(allImages, fileImages...)
	return core.ChatMessage{
		Role:           core.RoleUser,
		Content:        content,
		DisplayContent: displayContent,
		Images:         allImages,
	}, true
}

// imagesBlockedForModel reports whether a turn carrying images must be held back
// because the active model is text-only. It adds a user-facing notice when it
// blocks; callers must not send the turn and should preserve the input so the
// user can remove the image or switch to a vision-capable model.
func (m *model) imagesBlockedForModel(images []core.Image) bool {
	if len(images) == 0 || llm.SupportsImages(m.env.LLMProvider, m.env.GetModelID()) {
		return false
	}
	m.conv.AddNotice("The current model doesn't support images — remove the image or switch to a vision-capable model.")
	return true
}

// visionModelConfigured reports whether a vision pre-pass model is set in the
// live settings snapshot. Returns false when the field is empty/inherit (no
// pre-pass) so the normal image gate and text-only strip still apply.
func (m *model) visionModelConfigured() bool {
	if m.services.Setting == nil {
		return false
	}
	ref := strings.TrimSpace(m.services.Setting.Snapshot().VisionModel)
	return ref != "" && ref != "inherit"
}

// visionPrePassCmd emits an async tea.Cmd that calls llm.AnalyzeImages with the
// designated vision model. Modeled on autopilotAsync: the LLM call runs off the
// UI goroutine with a timeout, and the result returns as visionAnalysisMsg.
func (m *model) visionPrePassCmd(images []core.Image) tea.Cmd {
	ref := strings.TrimSpace(m.services.Setting.Snapshot().VisionModel)
	store := m.services.LLM.Store()
	imagesCopy := make([]core.Image, len(images))
	copy(imagesCopy, images)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), visionPrePassTimeout)
		defer cancel()
		analysis, err := llm.AnalyzeImages(ctx, store, ref, imagesCopy)
		log.QueueLog("visionPrePassCmd: AnalyzeImages done analysis_len=%d err=%v", len(analysis), err)
		return visionAnalysisMsg{Analysis: analysis, Err: err}
	}
}

// handleVisionAnalysis resumes a deferred turn after the vision pre-pass
// completes. On success the analysis is enqueued as a reminder (lands on the
// user turn via attachPendingReminders), images are stripped from the message,
// and the message is appended + submitted. On failure a notice is shown and
// the turn is not submitted (images never reach the main model). The stashed
// pending message is cleared either way.
func (m *model) handleVisionAnalysis(msg visionAnalysisMsg) tea.Cmd {
	pending := m.pendingVisionMsg
	m.pendingVisionMsg = nil
	m.conv.AnalyzingImages = false
	if pending == nil {
		log.QueueLog("handleVisionAnalysis: pending is nil, dropping")
		return nil
	}
	if msg.Err != nil {
		log.QueueLog("handleVisionAnalysis: error %v", msg.Err)
		m.conv.AddNotice("Vision analysis failed: " + msg.Err.Error())
		return tea.Batch(m.CommitMessages()...)
	}
	log.QueueLog("handleVisionAnalysis: analysis len=%d preview=%q", len(msg.Analysis), truncate(msg.Analysis, 80))
	if strings.TrimSpace(msg.Analysis) != "" {
		m.services.Reminder.Enqueue("Image analysis (from the vision model):\n" + msg.Analysis)
		log.QueueLog("handleVisionAnalysis: enqueued vision analysis as reminder")
	} else {
		log.QueueLog("handleVisionAnalysis: analysis is empty, NOT enqueued")
	}
	// Strip images — the main model gets the text analysis instead of pixels.
	pending.Images = nil
	m.conv.Append(*pending)
	return m.SubmitToAgent(pending.Content, nil)
}

// drainInputQueueWhileIdle pops one queued item (if any) and runs it
// through the normal submission pipeline. Called wherever queued input may
// meet an idle agent: from handleStreamCancel, so input queued while a turn
// was streaming runs right after Ctrl+C/Esc; and from routeKeypress when
// leaving queue-edit mode, which releases a drain that drainTurnQueues held
// during the edit.
func (m *model) drainInputQueueWhileIdle() tea.Cmd {
	item, ok := m.userInput.Queue.Dequeue()
	if !ok {
		return nil
	}
	if m.imagesBlockedForModel(item.Images) {
		// Hand the message back instead of dropping it — the notice tells
		// the user to remove the image or switch models.
		m.userInput.ReturnToTextarea(item.Content, item.Images)
		return tea.Batch(m.CommitMessages()...)
	}
	m.conv.Compact.ClearResult()

	// The textarea may hold an unrelated draft (in-progress typing on the
	// cancel path, the restored pre-edit stash on the edit-exit path) —
	// dispatchSubmission resets the textarea after a send, so park the draft
	// and put it back.
	draft := m.userInput.Textarea.Value()
	m.userInput.RestoreImages(item.Images)
	cmd := m.dispatchSubmission(item.Content)
	if draft != "" && m.userInput.Textarea.Value() == "" {
		m.userInput.Textarea.SetValue(draft)
		m.userInput.Textarea.CursorEnd()
	}
	return cmd
}

// SubmitToAgent is the single exit point for "send this content to the
// agent" — user Enter, slash command output, skill button, cron fire,
// hook continuation, hub notification. Ensures the agent session is up,
// pushes content+images onto its inbox, returns the outbox-poll cmd.
// On no-provider or ensureAgentSession failure, posts a notice and
// returns a commit cmd (the agent is not contacted).
func (m *model) SubmitToAgent(content string, images []core.Image) tea.Cmd {
	log.QueueLog("SubmitToAgent: %q images=%d", truncate(content, 60), len(images))
	if m.env.LLMProvider == nil {
		return m.notifyNoProvider()
	}

	startCmd, err := m.ensureAgentSession(content)
	if err != nil {
		m.conv.AddNotice("Failed to start agent: " + err.Error())
		return tea.Batch(m.CommitMessages()...)
	}

	m.env.DetectThinkingKeywords(content)

	// Auto-inject high-confidence skill matches (exact name/namespace) before sending.
	m.enqueueMatchingSkills(content)

	sendCmd := m.sendToAgent(content, images)
	if startCmd != nil {
		return tea.Batch(startCmd, sendCmd)
	}
	return sendCmd
}

// notifyNoProvider posts the standard "no provider connected" notice
// and returns a commit cmd.
func (m *model) notifyNoProvider() tea.Cmd {
	m.conv.AddNotice(input.NoProviderMsg)
	return tea.Batch(m.CommitMessages()...)
}

// handleAgentSendDropped recovers a turn the agent never accepted: the send
// goroutine found the session stopped before it could deliver (see
// agentSendDroppedMsg). The content is returned to the textarea — with its
// images — and the phantom user row is dropped so a resubmit doesn't render the
// text twice. The session is left stopped; the next Enter rebuilds it, which is
// the same path a second manual prompt already takes. Without this the turn
// vanished entirely, showing only a debug-log line.
func (m *model) handleAgentSendDropped(msg agentSendDroppedMsg) tea.Cmd {
	log.QueueLog("handleAgentSendDropped: returning undelivered content to textarea (len=%d images=%d)", len(msg.content), len(msg.images))
	m.conv.DropUncommittedTrailingUser(msg.content)
	m.userInput.ReturnToTextarea(msg.content, msg.images)
	m.conv.AddNotice("The agent stopped before that message was delivered — resubmit to send it.")
	return tea.Batch(m.CommitMessages()...)
}

// HandleSkillInvocation runs the agent against the pending skill
// invocation: consume → append to conv → SubmitToAgent. Plugin root
// (if the skill came from a plugin) is set on the agent so hooks/tools
// fired during the turn see PLUGIN_ROOT pointing at that plugin.
func (m *model) HandleSkillInvocation() tea.Cmd {
	displayMsg, fullMsg, pluginRoot := m.userInput.Skill.ConsumeInvocation()
	if m.env.LLMProvider == nil {
		return m.notifyNoProvider()
	}
	m.conv.Append(core.ChatMessage{Role: core.RoleUser, Content: fullMsg, DisplayContent: displayMsg})
	if pluginRoot != "" {
		m.services.Agent.SetPluginRoot(pluginRoot)
	}
	return m.SubmitToAgent(fullMsg, nil)
}
