package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	glog "github.com/boytegar/packboy-builder/internal/log"
)

// agent is the default Agent implementation.
type agent struct {
	id                string
	system            System
	tools             Tools
	compactFunc       func(ctx context.Context, msgs []Message) (string, error)
	llm               LLM
	cwd               string
	maxSteps          atomic.Int64
	maxToolUses       atomic.Int64
	maxRepeatedCalls  atomic.Int64
	maxOutputRecovery int
	maxTurnRetries    int
	firstChunkTimeout time.Duration
	idleTimeout       time.Duration
	inbox             chan Message
	outbox            chan Event
	onEvent           func(Event)

	// lastTotalInputTokens is InferResponse.TotalInputTokens from the previous
	// inference — the whole prompt the provider billed for, cached prefix
	// included, not the uncached delta InputTokens carries. The name says
	// "last" because the lag is deliberate: the figure is always one step
	// behind the prompt being assembled now.
	//
	// It lives on the agent rather than in ThinkAct so it survives a turn
	// boundary: a turn's first step is exactly where the context accumulated by
	// previous turns lands, and a single-step turn (a plain answer, no tool
	// calls) would otherwise never be checked at all. Deliberately outside the
	// mu block — written and read only on the agent's own goroutine (ThinkAct,
	// ingest).
	lastTotalInputTokens int

	// lastCallSig / repeatCount feed no-progress detection inside a turn: the
	// signature of the last side-effecting tool call and how many times in a row
	// it has recurred. Owned by the agent goroutine only (ThinkAct/execTools).
	lastCallSig string
	repeatCount int

	mu       sync.RWMutex
	messages []Message // conversation history

	closed atomic.Bool // guards outbox writes after close

	// turn captures the in-flight ThinkAct so InterruptCurrentTurn can
	// cancel it and the caller can wait for it to actually return. Stored
	// as a pointer so swap-with-nil acts as an atomic claim — concurrent
	// InterruptCurrentTurn calls become no-ops.
	turn atomic.Pointer[turnHandle]

	// interruptPending latches an interrupt that arrived while Run was
	// between iterations (turn pointer was momentarily nil). The next
	// inner-loop iteration checks the latch and bails back to
	// waitForInput rather than starting a new ThinkAct that the user
	// already asked not to run.
	interruptPending atomic.Bool
}

// turnHandle binds the per-turn cancel function to a done channel so an
// outside caller (Task.InterruptTurn) can both cancel the turn and wait
// for ThinkAct to actually unwind before resuming work that depends on
// the agent goroutine being quiescent (e.g. clearing pendingPermRequest
// without racing an in-flight PermissionFunc write).
type turnHandle struct {
	cancel context.CancelFunc
	done   chan struct{}
}

type agentToolTask struct {
	call ToolCall
	tool Tool
}

type toolTaskOutput struct {
	content string
	err     error
}

func (a *agent) ID() string            { return a.id }
func (a *agent) System() System        { return a.system }
func (a *agent) Tools() Tools          { return a.tools }
func (a *agent) Inbox() chan<- Message { return a.inbox }
func (a *agent) Outbox() <-chan Event  { return a.outbox }
func (a *agent) Messages() []Message   { return a.snapshot() }

// SetMaxSteps adjusts the per-turn step cap at runtime. 0 = unlimited.
// Read at the top of every ThinkAct iteration → next step picks up the new
// value without interrupting the in-flight turn. Safe for concurrent callers.
func (a *agent) SetMaxSteps(maxSteps int) {
	a.maxSteps.Store(int64(maxSteps))
}

// MaxSteps returns the current step cap, or 0 for unlimited.
func (a *agent) MaxSteps() int {
	return int(a.maxSteps.Load())
}

// SetMaxToolUses adjusts the per-turn successful-tool-call budget at runtime.
// 0 = unlimited. Checked after each tool batch, so the turn stops at the next
// batch boundary rather than mid-call.
func (a *agent) SetMaxToolUses(n int) {
	a.maxToolUses.Store(int64(n))
}

// MaxToolUses returns the current tool-use budget, or 0 for unlimited.
func (a *agent) MaxToolUses() int {
	return int(a.maxToolUses.Load())
}

// SetMaxRepeatedCalls adjusts how many consecutive identical tool calls are
// tolerated before the turn aborts as no-progress. 0 = use default (3).
func (a *agent) SetMaxRepeatedCalls(n int) {
	a.maxRepeatedCalls.Store(int64(n))
}

// MaxRepeatedCalls returns the configured repeat tolerance, or 0 for default.
func (a *agent) MaxRepeatedCalls() int {
	return int(a.maxRepeatedCalls.Load())
}

func (a *agent) SetMessages(msgs []Message) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.messages = make([]Message, len(msgs))
	copy(a.messages, msgs)
}

// Append adds a message to the conversation and fires the OnMessage hook.
func (a *agent) Append(ctx context.Context, msg Message) {
	a.ingest(ctx, msg)
}

// Run is the agent's main loop: wait for input → think+act → repeat.
// Outbox is closed when Run returns. Inbox is NOT closed (caller owns it).
//
// Each ThinkAct call runs under a per-turn ctx derived from Run's ctx so
// InterruptCurrentTurn can cancel the in-flight turn without ending the
// loop. Parent-ctx cancellation still ends Run.
func (a *agent) Run(ctx context.Context) error {
	a.emit(ctx, StartEvent(a.id))

	var runErr error
	defer func() {
		// StopEvent must be delivered even on context cancellation,
		// so use emitFinal which bypasses ctx.Done().
		a.emitFinal(StopEvent(a.id, runErr))
		a.closed.Store(true)

		if a.outbox != nil {
			close(a.outbox)
		}
	}()

	for {
		glog.QueueLog("agent.Run: waitForInput blocking...")
		if err := a.waitForInput(ctx); err != nil {
			if err == errStopped {
				return nil
			}
			runErr = err
			return err
		}
		glog.QueueLog("agent.Run: waitForInput received message")

		// A fresh message supersedes a latched interrupt: an Esc that landed
		// while the agent sat idle here had no turn to stop, and keeping the
		// latch made runOneTurn swallow this message.
		a.interruptPending.Store(false)

		for {
			glog.QueueLog("agent.Run: starting ThinkAct")
			result, err, interrupted := a.runOneTurn(ctx)
			if interrupted {
				glog.QueueLog("agent.Run: interrupt latched, resuming wait")
				break
			}

			// A failed turn (StopError) is an agent stop, not a turn boundary:
			// emitting TurnEvent would fire OnTurnEnd on top of OnAgentStop.
			// Cancellation still emits (OnTurnEnd guards StopCancelled).
			if result != nil && result.StopReason != StopError {
				glog.QueueLog("agent.Run: ThinkAct done, emitting TurnEvent")
				a.emit(ctx, TurnEvent(a.id, *result))
			}
			if err != nil {
				glog.QueueLog("agent.Run: ThinkAct error: %v", err)
				if err == errStopped {
					return nil
				}
				// Turn-only interrupt: parent ctx still alive, the turn's
				// ctx was cancelled by InterruptCurrentTurn. Just bail
				// back to waitForInput — provider-side convert layers
				// already strip any orphaned tool_use blocks left in
				// a.messages, and the UI attaches a "previous turn was
				// interrupted" reminder onto the next user message so
				// the model knows the prior response did not complete.
				if ctx.Err() == nil && errors.Is(err, context.Canceled) {
					glog.QueueLog("agent.Run: turn interrupted by user, resuming wait")
					// Consume the latch that triggered this cancel so the
					// next user message can start a fresh turn. Narrow
					// race: a brand-new Interrupt that arrives between
					// close(h.done) and this Store can be clobbered; the
					// 2nd Esc is treated as a duplicate of the first.
					a.interruptPending.Store(false)
					break
				}
				runErr = err
				return err
			}

			n, drainErr := a.drainInbox(ctx)
			if drainErr != nil {
				if drainErr == errStopped {
					return nil
				}
				runErr = drainErr
				return drainErr
			}
			glog.QueueLog("agent.Run: post-ThinkAct drain n=%d", n)
			if n == 0 {
				break
			}
		}
	}
}

// runOneTurn runs a single ThinkAct under a per-turn cancellable ctx and
// returns whether an interrupt was latched (instead of running the turn).
//
// The latch is checked AFTER publishing turn=h so that any concurrent
// InterruptCurrentTurn is honored exactly once:
//   - If InterruptCurrentTurn ran BEFORE our Store, its Swap saw turn=nil
//     and set interruptPending=true; our post-Store Swap reads it.
//   - If InterruptCurrentTurn ran AFTER our Store, its Swap saw turn=h
//     and cancelled turnCtx; ThinkAct exits via context.Canceled.
//
// Cleanup (detach + close(done)) is deferred so a panic in ThinkAct still
// releases turnCtx and signals waiters in Task.InterruptTurn.
func (a *agent) runOneTurn(ctx context.Context) (*Result, error, bool) {
	turnCtx, turnCancel := context.WithCancel(ctx)
	h := &turnHandle{cancel: turnCancel, done: make(chan struct{})}
	a.turn.Store(h)
	defer func() {
		if a.turn.CompareAndSwap(h, nil) {
			turnCancel()
		}
		close(h.done)
	}()

	if a.interruptPending.Swap(false) {
		return nil, nil, true
	}

	result, err := a.ThinkAct(turnCtx)
	return result, err, false
}

// InterruptCurrentTurn cancels the ctx of the currently-running ThinkAct
// without ending Run. Returns a channel that closes when the in-flight
// ThinkAct has fully unwound — callers that need to observe a quiescent
// agent (e.g. before mutating shared state that the agent goroutine
// might also touch) should wait on the channel.
//
// When called between turns (turn pointer is nil), latches the
// interrupt so the next inner-loop iteration bails before starting a
// fresh ThinkAct, and returns an already-closed channel.
func (a *agent) InterruptCurrentTurn() <-chan struct{} {
	a.interruptPending.Store(true)
	if h := a.turn.Swap(nil); h != nil {
		h.cancel()
		return h.done
	}
	closed := make(chan struct{})
	close(closed)
	return closed
}

var errStopped = errors.New("stopped")

// TruncatedResumePrompt is injected when generation stops at the output limit
// and the caller wants the model to continue in the next turn.
const TruncatedResumePrompt = "Your response was truncated due to output token limits. Resume directly from where you left off. Do not repeat any content."

// TruncatedToolCallResumePrompt is injected after a max_tokens stop that still
// produced tool calls whose arguments look cut mid-JSON. Tools already ran
// (ParseToolInput fails soft); this asks the model to reissue complete calls.
const TruncatedToolCallResumePrompt = "Your previous tool call arguments were truncated due to output token limits. Reissue any incomplete tool calls with complete, valid JSON arguments. Do not repeat successful tool results."

// waitForInput blocks until a real (turn-starting) message arrives, then drains
// remaining. Control-only signals such as SigCompact are processed but do not
// start a turn: if a wake-up delivered nothing but signals, we loop back to
// blocking rather than returning, so e.g. a manual /compact while idle compacts
// the chain without triggering a spurious inference on the lone summary.
func (a *agent) waitForInput(ctx context.Context) error {
	for {
		// Block until a message arrives (idle state).
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-a.inbox:
			startsTurn, err := a.ingestBatch(ctx, msg, ok)
			if err != nil {
				return err
			}
			if startsTurn {
				return nil
			}
			// Only control signals arrived — keep waiting.
		}
	}
}

// ingestBatch processes the just-received message plus any others already
// queued (non-blocking), and reports whether any of them starts a turn. A
// closed inbox or SigStop yields errStopped.
func (a *agent) ingestBatch(ctx context.Context, msg Message, ok bool) (startsTurn bool, err error) {
	for {
		if !ok || msg.Signal == SigStop {
			return false, errStopped
		}
		if a.ingest(ctx, msg) {
			startsTurn = true
		}
		select {
		case msg, ok = <-a.inbox:
			// another message was already queued — loop to process it
		default:
			return startsTurn, nil
		}
	}
}

// ingest processes one inbox message and reports whether it starts a turn
// (i.e. a real message was appended to the conversation). SigCompact applies
// an in-place compaction with the precomputed summary it carries; signals
// never start a turn.
func (a *agent) ingest(ctx context.Context, msg Message) bool {
	if msg.Signal == SigCompact {
		a.applyCompaction(ctx, msg.Content, len(a.snapshot()), "manual")
		return false
	}
	a.emit(ctx, MessageEvent(a.id, msg))
	if msg.Signal == "" {
		a.append(msg)
		return true
	}
	return false
}

// ThinkAct runs one full inference-action cycle until end_turn.
// Returns the result directly — the caller decides whether to emit TurnEvent.
//
// A Result accompanies every outcome, including the errors: a turn that ends
// on cancellation or an inference failure still carries the messages, steps
// and token usage it accumulated, which is what lets the caller persist the
// run. The sole exception is a deliberate shutdown (errStopped), where no turn
// outcome exists to report.
func (a *agent) ThinkAct(ctx context.Context) (*Result, error) {
	var steps, toolUses, tokensIn, tokensOut int
	var maxOutputRecoveryCount int
	var turnRetries int
	// lastContent tracks the newest assistant text this turn, so every exit —
	// including cancel and the step cap — reports what the model actually said
	// rather than an empty string or a status placeholder.
	var lastContent string
	// No-progress tracking is per-turn: a fresh turn deserves a fresh tolerance.
	a.lastCallSig, a.repeatCount = "", 0

	makeResult := func(stop StopReason) *Result {
		return &Result{
			Content: lastContent, Messages: a.snapshot(),
			Steps: steps, ToolUses: toolUses, InputTokens: tokensIn, OutputTokens: tokensOut,
			StopReason: stop,
		}
	}

	for {
		if ctx.Err() != nil {
			return makeResult(StopCancelled), ctx.Err()
		}

		// Max steps guard. The cap itself is reported through StopReason —
		// interpretStopReason turns it into "reached maximum steps (N)" — so
		// Content stays the model's own last output rather than a status string.
		if maxSteps := a.maxSteps.Load(); maxSteps > 0 && int64(steps) >= maxSteps {
			return makeResult(StopMaxSteps), nil
		}

		// Between steps: drain any new inbox messages (non-blocking).
		// errStopped is drainInbox's only error, and it means a deliberate
		// shutdown (closed inbox or SigStop) rather than a failed turn — the
		// one exit with no outcome to report, hence no Result.
		if steps > 0 {
			if _, err := a.drainInbox(ctx); err != nil {
				return nil, err
			}
		}

		// Proactive compaction. Checked against what the provider measured on
		// the previous step, so it lags by one step's worth of appended output —
		// absorbed by the threshold's headroom, and a step large enough to
		// overshoot the limit outright still lands on the reactive
		// prompt-too-long path below.
		if a.compactFunc != nil {
			// InputLimit resolves through the provider on first use, so it stays
			// behind the compactFunc guard — without a compactFunc the result
			// could not be acted on anyway.
			if limit := a.llm.InputLimit(); limit > 0 &&
				NeedsCompaction(a.promptTokensOrEstimate(), limit) && a.compact(ctx) {
				continue
			}
		}

		resp, err := a.streamInfer(ctx)
		if err != nil {
			// Reactive compaction: if prompt too long, compact and retry
			if a.compactFunc != nil && isPromptTooLong(err) && a.compact(ctx) {
				continue
			}
			// On turn cancellation, return a Result so observers see a
			// turn boundary with StopCancelled. The error is still
			// propagated so Run's loop can branch on it.
			if errors.Is(err, context.Canceled) {
				return makeResult(StopCancelled), err
			}
			// Transient stream failure (network blip, 5xx/529 overload,
			// 429, idle stall, truncation): discard the partial assistant
			// output and retry this inference step after a backoff. Bounded
			// by maxTurnRetries so a sustained outage still surfaces.
			var re RetryableError
			if errors.As(err, &re) {
				if turnRetries < a.maxTurnRetries {
					turnRetries++
					a.emit(ctx, StreamResetEvent(a.id))
					if werr := BackoffSleep(ctx, turnRetries, re.RetryAfter()); werr != nil {
						return makeResult(StopCancelled), werr
					}
					continue
				}
			}
			// Retry budget exhausted, or the failure was not retryable. Report
			// the turn rather than dropping it: the steps already taken are
			// billed, and a caller with no Result cannot persist what the run
			// produced — a subagent loses its entire transcript that way.
			failed := makeResult(StopError)
			failed.StopDetail = err.Error()
			return failed, err
		}
		turnRetries = 0 // reset budget once a step completes

		steps++
		// Record crush-aligned prompt occupancy (Input + CacheRead), not the
		// uncached delta alone: under prompt caching InputTokens is only the
		// fresh slice. Testing that against the limit undercounted occupancy
		// so auto-compaction never fired (issue #338). TotalInputTokens is
		// also what the status bar displays, so the two agree.
		a.lastTotalInputTokens = resp.TotalInputTokens()
		tokensIn += resp.InputTokens
		tokensOut += resp.OutputTokens

		a.emit(ctx, PostInferEvent(a.id, resp))
		a.append(Message{
			Role:    RoleAssistant,
			Content: resp.Content, Thinking: resp.Thinking,
			ThinkingSignature: resp.ThinkingSignature,
			Reasoning:         resp.Reasoning,
			ToolCalls:         resp.ToolCalls,
		})
		// Unconditional: a tool-only step carries no text, and reporting that
		// honestly beats resurrecting an earlier step's narration as the outcome.
		lastContent = resp.Content

		// Max tokens recovery — output truncated, ask LLM to continue.
		// Text-only truncation resumes via TruncatedResumePrompt. Tool-call
		// truncation is riskier: partial JSON args would execTools with garbage,
		// so we still run tools that parse, then inject a resume nudge for the
		// next step when any call looks truncated (empty/invalid JSON object).
		if resp.StopReason == StopMaxTokens && len(resp.ToolCalls) == 0 {
			maxRecovery := a.maxOutputRecovery
			if maxRecovery <= 0 {
				maxRecovery = 3
			}
			if maxOutputRecoveryCount >= maxRecovery {
				return makeResult(StopMaxOutputRecoveryExhausted), nil
			}
			maxOutputRecoveryCount++
			a.append(Message{Role: RoleUser, Content: TruncatedResumePrompt})
			continue
		}

		// No tool calls → end turn
		if len(resp.ToolCalls) == 0 {
			return makeResult(StopEndTurn), nil
		}

		// Execute tool calls
		used, stop := a.execTools(ctx, resp.ToolCalls)
		toolUses += used

		// Tool-use budget: a breadth guard, not a step guard. The model can
		// answer in few steps while fanning out endlessly; this caps the fan-out
		// so a subagent hands back a partial report instead of running for hours.
		if maxUses := a.maxToolUses.Load(); maxUses > 0 && int64(toolUses) >= maxUses {
			return makeResult(StopToolBudget), nil
		}
		// No-progress: the model re-issued the same call until it hit the repeat
		// tolerance. More steps would only repeat it again.
		if stop == StopNoProgress {
			return makeResult(StopNoProgress), nil
		}

		// After max_tokens + tool calls: if any tool input looks cut mid-JSON,
		// nudge the model to reissue complete tool calls rather than silently
		// continuing with possibly-corrupt results only.
		if resp.StopReason == StopMaxTokens && anyTruncatedToolInput(resp.ToolCalls) {
			maxRecovery := a.maxOutputRecovery
			if maxRecovery <= 0 {
				maxRecovery = 3
			}
			if maxOutputRecoveryCount >= maxRecovery {
				return makeResult(StopMaxOutputRecoveryExhausted), nil
			}
			maxOutputRecoveryCount++
			a.append(Message{Role: RoleUser, Content: TruncatedToolCallResumePrompt})
			continue
		}
	}
}

// promptTokensOrEstimate returns the prompt size to test against the input
// limit. The name is a disclosure, not a hedge: the caller cannot tell from
// the return value whether it got the provider's measurement or Packboy Builder's guess,
// and the two are not equally trustworthy.
//
// The measurement is used whenever it exists. It is missing only before this
// agent has inferred once, which is not always a small conversation:
// ensureAgentSession seeds a rebuilt agent with the full existing history
// (session resume, model switch, toolset drift), so the very first prompt can
// already be near the limit.
//
// The estimate is the repo's usual 4-bytes-per-token approximation. That is
// right for English prose and low for CJK (nearer 2–3), and it ignores the tool
// schemas the real prompt also carries — so it errs low by design. Erring low
// just defers to the reactive prompt-too-long retry, whereas erring high would
// compact a conversation that still had room.
func (a *agent) promptTokensOrEstimate() int {
	if a.lastTotalInputTokens > 0 {
		return a.lastTotalInputTokens
	}
	return (len(a.system.Prompt()) + a.conversationTextLen()) / 4
}

// conversationTextLen reads the live history without making a snapshot copy.
func (a *agent) conversationTextLen() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return conversationTextLen(a.messages)
}

// execTools runs tool calls in three phases:
//  1. Resolve — look up tool (unknown tools short-circuit with an error result)
//  2. Execute — parallel-safe calls (read-only + agent-spawn) fan out immediately;
//     side-effecting calls run sequentially in original order, concurrent with
//     the parallel-safe group so an Agent does not block a Read/Bash sibling
//  3. Record results — sequential, in original call order
//
// PreTool is emitted at the start of each call's Execute (not at batch resolve)
// so UI timers reflect real per-call start times under mixed batches.
//
// Permission checking is handled by the tool decorator (tool.WithPermission),
// not by the agent. See docs/concepts/permission-model.md.
func (a *agent) execTools(ctx context.Context, calls []ToolCall) (int, StopReason) {
	var tasks []agentToolTask
	for _, tc := range calls {
		if ctx.Err() != nil {
			break
		}
		t := a.tools.Get(tc.Name)
		if t == nil {
			// Emit PreTool so the UI still sees the unknown call, then fail it.
			a.emit(ctx, PreToolEvent(tc))
			a.appendResult(tc, fmt.Sprintf("unknown tool: %s", tc.Name), true)
			continue
		}
		tasks = append(tasks, agentToolTask{tc, t})
	}
	if len(tasks) == 0 {
		return 0, ""
	}

	// Phase 2: partition + execute. Serial tasks re-check ctx between calls —
	// nothing obliges a tool to consult ctx before doing its work, so without
	// it an Esc during the first of three Edits still applied the other two.
	results := make([]toolTaskOutput, len(tasks))
	if len(tasks) == 1 {
		results[0] = a.executeToolTask(ctx, tasks[0])
	} else {
		var parallelIdx, serialIdx []int
		for i, t := range tasks {
			if isParallelSafeToolCall(t.call.Name) {
				parallelIdx = append(parallelIdx, i)
			} else {
				serialIdx = append(serialIdx, i)
			}
		}

		var wg sync.WaitGroup
		for _, i := range parallelIdx {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i] = a.executeToolTask(ctx, tasks[i])
			}(i)
		}
		// Side-effecting tools keep original order among themselves, but run
		// in their own goroutine so they do not stall parallel-safe siblings
		// (Agent + Read, Agent + Bash, etc.).
		if len(serialIdx) > 0 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for _, i := range serialIdx {
					if ctx.Err() != nil {
						results[i] = toolTaskOutput{"", ctx.Err()}
						continue
					}
					results[i] = a.executeToolTask(ctx, tasks[i])
				}
			}()
		}
		wg.Wait()
	}

	// Phase 3: Record results in order + PostTool hooks. Bail on ctx cancel
	// so an InterruptCurrentTurn that lands mid-batch does not keep
	// appending tool results into a.messages after the UI's cancel handler
	// has already written its own cancelled-tool-result entries.
	var toolUses int
	var stop StopReason
	for i, t := range tasks {
		if ctx.Err() != nil {
			break
		}
		// Every attempt consumes the budget and feeds no-progress detection,
		// including a failing one. A tool that always errors is retried, never
		// "used", so counting only successes let a broken tool loop until
		// max_steps — the most realistic no-progress loop of all slipped both
		// guards.
		toolUses++
		r := results[i]
		if r.err != nil {
			a.appendResult(t.call, r.err.Error(), true)
			a.emit(ctx, PostToolEvent(ToolResult{
				ToolCallID: t.call.ID, ToolName: t.call.Name, Content: r.err.Error(), IsError: true,
			}))
		} else {
			a.appendResult(t.call, r.content, false)
			a.emit(ctx, PostToolEvent(ToolResult{
				ToolCallID: t.call.ID, ToolName: t.call.Name, Content: r.content,
			}))
		}
		// No-progress detection: the same (name, args) pair re-issued until it
		// crosses the tolerance. Read-only tools are excluded — re-reading or
		// re-searching after edits is legitimate and the content, not the call,
		// is what changed.
		if a.trackRepeatedCall(t.call) {
			stop = StopNoProgress
			break
		}
	}
	return toolUses, stop
}

// trackRepeatedCall counts consecutive identical tool calls and reports whether
// the run has stopped making progress. Disabled when maxRepeatedCalls is 0.
func (a *agent) trackRepeatedCall(tc ToolCall) bool {
	limit := a.maxRepeatedCalls.Load()
	if limit <= 0 {
		return false
	}
	if isReadOnlyToolCall(tc.Name) {
		a.lastCallSig, a.repeatCount = "", 0
		return false
	}
	sig := tc.Name + "\x00" + tc.Input
	if sig == a.lastCallSig {
		a.repeatCount++
	} else {
		a.lastCallSig, a.repeatCount = sig, 1
	}
	return int64(a.repeatCount) >= limit
}

func (a *agent) executeToolTask(ctx context.Context, t agentToolTask) (result toolTaskOutput) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("core/agent: tool %s panicked: %v\n%s", t.call.Name, r, debug.Stack())
			result = toolTaskOutput{"", fmt.Errorf("tool %s panicked: %v", t.call.Name, r)}
		}
	}()
	// Stamp PreTool at real start so each row's elapsed timer is independent
	// under mixed/parallel batches (not the batch-resolve wall clock).
	a.emit(ctx, PreToolEvent(t.call))
	params, err := ParseToolInput(t.call.Input)
	if err != nil || params == nil {
		params = map[string]any{}
	}
	execCtx := WithToolCallID(ctx, t.call.ID)
	content, err := t.tool.Execute(execCtx, params)
	return toolTaskOutput{content, err}
}

// anyTruncatedToolInput reports whether any tool call looks cut mid-stream:
// empty args or JSON that fails to parse. Used after StopMaxTokens so we can
// re-prompt instead of treating a half-written tool call as final.
func anyTruncatedToolInput(calls []ToolCall) bool {
	for _, tc := range calls {
		if strings.TrimSpace(tc.Input) == "" {
			return true
		}
		if _, err := ParseToolInput(tc.Input); err != nil {
			return true
		}
	}
	return false
}

// isParallelSafeToolCall reports tools that may fan out with siblings. Read-
// only tools have no side-effect ordering constraints; agent-spawn tools are
// independent workers. Everything else serializes among itself.
func isParallelSafeToolCall(name string) bool {
	return isReadOnlyToolCall(name) || isAgentSpawnToolCall(name)
}

// isReadOnlyToolCall reports whether a tool only reads. These are exempt from
// no-progress detection: re-reading a file or re-running a search after an edit
// is legitimate, and the tool's output — not the call — is what changed.
func isReadOnlyToolCall(name string) bool {
	switch name {
	case "Read", "MultiRead", "Grep", "Glob", "WebFetch", "WebSearch", "LSP", "CodeGraph":
		return true
	default:
		return false
	}
}

func isAgentSpawnToolCall(name string) bool {
	return name == "Agent" || name == "SendMessage"
}

// CompactMaxTokens is the max output tokens for compaction LLM calls.
const CompactMaxTokens = 4096

// CompactSummaryPrefix marks a user message as the post-compaction summary.
// The UI uses it to render that message as a system notice rather than a normal
// user turn, while the model and session store keep the full text.
const CompactSummaryPrefix = "Previous context:\n"

// FormatCompactSummary formats a compaction summary for injection as a user message.
func FormatCompactSummary(summary string) string {
	return CompactSummaryPrefix + summary
}

// IsCompactSummary reports whether content is a post-compaction summary message
// (produced by FormatCompactSummary).
func IsCompactSummary(content string) bool {
	return strings.HasPrefix(content, CompactSummaryPrefix)
}

// compact calls CompactFunc and replaces messages with the summary.
// Returns true if compaction succeeded.
func (a *agent) compact(ctx context.Context) bool {
	msgs := a.snapshot()
	if len(msgs) < 3 {
		return false
	}
	// Announce the start so the UI can show a progress line during the blocking
	// summarization call. On failure the loop falls through to streamInfer,
	// whose PreInfer clears the indicator.
	a.emit(ctx, CompactStartEvent(a.id, CompactStart{Count: len(msgs)}))
	summary, err := a.compactFunc(ctx, msgs)
	if err != nil || summary == "" {
		return false
	}
	a.applyCompaction(ctx, summary, len(msgs), "auto")
	return true
}

// applyCompaction replaces the conversation chain with a single summary
// message in place. The summary becomes the sole message of the new chain;
// it gets a stable ID and is recorded as a normal message.appended so
// transcript replay can resolve the ID the next inference references, then a
// CompactEvent is emitted carrying that ID as the boundary so replay truncates
// the summarized-away history. Both auto-compaction (compact) and manual
// /compact (SigCompact) funnel through here so they record identically and
// neither rebuilds the agent.
func (a *agent) applyCompaction(ctx context.Context, summary string, originalCount int, trigger string) {
	summaryMsg := UserMessage(FormatCompactSummary(summary), nil)
	summaryMsg.ID = NewMessageID()
	a.SetMessages([]Message{summaryMsg})
	// The chain just collapsed to one message, so the last measurement is stale
	// and clearing it is what stops the check from immediately re-firing:
	// keeping the pre-compaction figure would still read "full" against the
	// now-tiny chain and compact again on the very next step, forever. Zero
	// suppresses the check until the next inference measures the new prompt.
	a.lastTotalInputTokens = 0
	a.emitAppend(summaryMsg)
	a.emit(ctx, CompactEvent(a.id, CompactInfo{
		Summary:          summary,
		OriginalCount:    originalCount,
		SummaryMessageID: summaryMsg.ID,
		Trigger:          trigger,
	}))
}

// isPromptTooLong reports whether the prompt overflowed the model's context
// window. The llm layer tags that case during classification (see
// llmerr.Wrap), so this stays free of provider error vocabulary.
func isPromptTooLong(err error) bool {
	var exceeded ContextExceededError
	return errors.As(err, &exceeded)
}

// --- context keys ---

type contextKey string

const toolCallIDKey contextKey = "tool_call_id"

// WithToolCallID returns a context carrying the given tool call ID.
func WithToolCallID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, toolCallIDKey, id)
}

// ToolCallIDFromContext extracts the tool call ID from the context.
func ToolCallIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(toolCallIDKey).(string); ok {
		return id
	}
	return ""
}

// --- internals ---

// streamInfer calls the LLM, streams chunks to outbox, returns the final response.
//
// Emits PreInferEvent (with input digests) before the LLM call so observers
// can record exactly what was sent without copying the bytes on every turn.
func (a *agent) streamInfer(ctx context.Context) (*InferResponse, error) {
	sys := a.system.Prompt()
	msgs := a.snapshot()
	tools := a.tools.Schemas()

	a.emit(ctx, PreInferEvent(a.id, InferenceContext{
		SystemDigest: sha256Hex([]byte(sys)),
		ToolsDigest:  toolsDigest(tools),
		MessageIDs:   messageIDs(msgs),
	}))

	// Per-inference child ctx so an idle stall can be torn down without
	// cancelling the whole turn. The provider and bridge goroutines are
	// ctx-aware, so cancelling inferCtx unwinds them cleanly.
	inferCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	started := time.Now()
	chunks, err := a.llm.Infer(inferCtx, InferRequest{
		System:   sys,
		Messages: msgs,
		Tools:    tools,
	})
	if err != nil {
		return nil, fmt.Errorf("infer: %w", err)
	}

	// First chunk gets the generous TTFT budget (a reasoning model may emit
	// nothing while it thinks); every chunk thereafter rearms the timer with
	// the tighter inter-chunk idle budget.
	idle := time.NewTimer(a.firstChunkTimeout)
	defer idle.Stop()

	var resp *InferResponse
	for {
		select {
		case chunk, ok := <-chunks:
			if !ok {
				// ctx-cancellation racing the bridge's defer close(ch)
				// produces both ok==false and ctx.Done() ready at the
				// same time — select picks randomly. Check the caller
				// ctx first so a user interrupt is always reported as
				// context.Canceled, never as a (retryable) truncation.
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				if resp == nil {
					// Closed without a Done chunk: the provider always
					// emits Done on success, so this is an abnormal
					// truncation — retryable.
					return nil, errStreamTruncated
				}
				return resp, nil
			}
			idle.Reset(a.idleTimeout)
			if chunk.Err != nil {
				return nil, fmt.Errorf("infer: %w", chunk.Err)
			}
			if chunk.Done && chunk.Response != nil {
				// Leave the provider's response untouched; the outbox may retain it.
				completed := *chunk.Response
				completed.InferDuration = time.Since(started)
				resp = &completed
			}
			if chunk.Text != "" || chunk.Thinking != "" || chunk.Done {
				a.emit(ctx, ChunkEvent(a.id, chunk))
			}
		case <-idle.C:
			// The stream went silent (connection alive but no bytes —
			// half-open socket, stalled provider). Tear it down and let
			// the turn loop retry. Caller ctx is still live, so this is
			// classified retryable, not a cancel.
			cancel()
			return nil, errStreamStalled
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// emit sends an event to the outbox for external observation.
// No-op when outbox is nil (subagent direct path).
// Blocks if outbox is full (backpressure). Skips if outbox is closed or ctx is cancelled.
func (a *agent) emit(ctx context.Context, event Event) {
	if a.onEvent != nil {
		a.onEvent(event)
	}
	if a.outbox == nil || a.closed.Load() {
		return
	}
	select {
	case a.outbox <- event:
	case <-ctx.Done():
	}
}

// emitTelemetry delivers a fire-and-forget event: synchronously to onEvent,
// non-blocking to the outbox (dropped if full). Used for events whose
// consumers tolerate misses (system changes, hot-path tracing) and which can
// fire from goroutines without a useful ctx (e.g. system observer callbacks).
func (a *agent) emitTelemetry(event Event) {
	if a.onEvent != nil {
		a.onEvent(event)
	}
	if a.outbox == nil || a.closed.Load() {
		return
	}
	select {
	case a.outbox <- event:
	default:
	}
}

// emitFinal sends a critical event that must be delivered even on ctx cancellation.
// Used for StopEvent — consumers rely on it for cleanup/session saving.
// No-op when outbox is nil. Blocks up to 5 seconds; logs a warning if delivery fails.
func (a *agent) emitFinal(event Event) {
	if a.onEvent != nil {
		a.onEvent(event)
	}
	if a.outbox == nil || a.closed.Load() {
		return
	}
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case a.outbox <- event:
	case <-timer.C:
		log.Printf("core/agent: failed to deliver %s event (outbox full for 5s)", event.Type)
	}
}

// drainInbox non-blocking reads ONE pending inbox message.
// Returns 1 if a turn-starting message was consumed, 0 otherwise (nothing
// pending, or a control-only signal such as SigCompact that was applied but
// does not warrant a new ThinkAct). Each turn-starting message gets its own
// ThinkAct cycle so the TUI can pair each user message with its response.
func (a *agent) drainInbox(ctx context.Context) (int, error) {
	select {
	case msg, ok := <-a.inbox:
		if !ok || msg.Signal == SigStop {
			return 0, errStopped
		}
		if a.ingest(ctx, msg) {
			return 1, nil
		}
		return 0, nil
	default:
		return 0, nil
	}
}

// append adds msg to the conversation chain and emits OnAppend so observers
// (notably the session recorder) can persist it in causal order — every
// message.appended record must precede any inference.requested that consumes
// it.
//
// Stamps an ID if msg.ID is empty so the OnAppend payload always carries a
// stable identifier; downstream persistence dedupes on this ID.
func (a *agent) append(msg Message) {
	if msg.ID == "" {
		msg.ID = NewMessageID()
	}
	a.mu.Lock()
	a.messages = append(a.messages, msg)
	a.mu.Unlock()
	// emit outside the lock — onEvent handlers may do I/O (transcript writes).
	a.emitAppend(msg)
}

// emitAppend pushes an OnAppend event without a ctx (callers of append() may
// not have one) and without blocking the outbox. The recorder listens via
// onEvent which is invoked synchronously.
func (a *agent) emitAppend(msg Message) {
	if a.onEvent != nil {
		a.onEvent(AppendEvent(a.id, msg))
	}
	if a.outbox == nil || a.closed.Load() {
		return
	}
	select {
	case a.outbox <- AppendEvent(a.id, msg):
	default:
	}
}

func (a *agent) snapshot() []Message {
	a.mu.RLock()
	defer a.mu.RUnlock()
	cp := make([]Message, len(a.messages))
	copy(cp, a.messages)
	return cp
}

func (a *agent) appendResult(tc ToolCall, content string, isError bool) {
	// A tool result rides on a RoleUser message — its content lives on
	// ToolResult.Content, not on Message.Content. See the Role doc.
	a.append(Message{
		Role:       RoleUser,
		ToolResult: &ToolResult{ToolCallID: tc.ID, ToolName: tc.Name, Content: content, IsError: isError},
	})
}
