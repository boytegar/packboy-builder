package tool

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/boytegar/packboy-builder/internal/core"
)

const (
	// IconAgent is the display icon for agent tool results.
	IconAgent = "a"
)

// messagesGetterKey is the context key for parent messages getter (used by fork).
type messagesGetterKey struct{}

// agentIDKey carries the broker address of the agent whose tools are running,
// so SendMessage can stamp the sender. Empty for the main conversation.
type agentIDKey struct{}

// WithAgentID marks the context with the running subagent's broker address.
func WithAgentID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, agentIDKey{}, id)
}

// AgentIDFromContext returns the running subagent's broker address, or "" when
// the caller is the main conversation.
func AgentIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(agentIDKey{}).(string); ok {
		return id
	}
	return ""
}

// WithMessagesGetter returns a context carrying a messages getter for fork support.
func WithMessagesGetter(ctx context.Context, getter MessagesGetter) context.Context {
	return context.WithValue(ctx, messagesGetterKey{}, getter)
}

// GetMessagesGetter returns the messages getter from context, if any.
func GetMessagesGetter(ctx context.Context) MessagesGetter {
	if g, ok := ctx.Value(messagesGetterKey{}).(MessagesGetter); ok {
		return g
	}
	return nil
}

// AgentExecutor is the interface for executing agents.
// This allows the Agent tool to be decoupled from the agent package.
type AgentExecutor interface {
	// Run may return an incomplete result alongside an execution error.
	Run(ctx context.Context, req AgentExecRequest) (*AgentExecResult, error)
	RunBackground(req AgentExecRequest) (AgentTaskInfo, error)
	GetAgentConfig(name string) (AgentConfigInfo, bool)
	ResolveAgentSelection(name string) (AgentConfigInfo, any, bool)
	GetParentModelID() string
	// SwapRunModelByName hot-swaps the model of every live subagent run whose
	// config name matches agentName (or every inherited-default run when
	// agentName is a global-default slot). Returns the number of runs swapped.
	// The swap takes effect at the next inference step; conversation is
	// preserved. modelRef is the same form the /models Subagents tab persists.
	SwapRunModelByName(ctx context.Context, agentName, modelRef string) int
	// CanSpawnWriteSubagent reports whether subagents with write/edit capability
	// are permitted to run in the current session mode (e.g. ModeSwarm).
	CanSpawnWriteSubagent() bool
}

// ErrDefaultModeExploreOnly is the actionable rejection error returned when
// attempting to launch a write/edit capable subagent while in default mode.
const ErrDefaultModeExploreOnly = "subagent execution denied: default mode allows explore-only subagents. Do not delegate implementation or edits to subagents — use Edit, Write, or Bash tools directly."

// IsWriteSubagent reports whether an agent or mode request has write/edit capability.
func IsWriteSubagent(mode string, config AgentConfigInfo) bool {
	if strings.EqualFold(strings.TrimSpace(mode), "edit") {
		return true
	}
	if config.AllowWrite {
		return true
	}
	perm := strings.ToLower(strings.TrimSpace(config.PermissionMode))
	if perm != "" && perm != "default" && perm != "explore" && perm != "readonly" && perm != "read-only" {
		return true
	}
	return false
}

// AgentRoleError describes the fixed catalog and migration options.
func AgentRoleError(name string) string {
	message := "invalid or disabled subagent role " + strconv.Quote(name) + "; name must be implementer, planner, explorer, or reviewer"
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "researcher":
		return message + "; use explorer"
	case "worker":
		return message + "; use explorer for research or implementer for scoped edits"
	case "tester":
		return message + "; parent runs tests; use reviewer for independent review"
	}
	return message
}

// ActivityFunc is called when the agent reports activity.
type ActivityFunc func(msg string)

// MessagesGetter returns the current parent conversation messages.
// Used by fork to inherit conversation context.
type MessagesGetter func() []core.Message

// AgentExecRequest contains parameters for agent execution.
type AgentExecRequest struct {
	Agent               string
	ResolvedAgentConfig any // exact approval-time configuration; never model-facing
	Prompt              string
	Description         string
	Background          bool
	Model               string
	MaxSteps            int
	WritePaths          []string // explicit workspace-relative files for swarm edit runs
	Mode                string
	Complexity          string // light / medium / heavy; overrides agent default
	// TaskID is the background-task id of this run; the executor registers it
	// with the broker so main can message the subagent while it runs. Empty
	// for foreground runs.
	TaskID     string
	OnActivity ActivityFunc
	OnQuestion AskQuestionFunc
}

// AgentExecResult contains the result of agent execution.
type AgentExecResult struct {
	AgentID           string
	AgentName         string
	OutputFile        string
	Model             string
	Success           bool
	Content           string
	PartialEvidence   string // bounded excerpts, not a final report
	StepCount         int
	ToolUses          int
	TotalInputTokens  int
	TotalOutputTokens int
	Duration          time.Duration
	Activity          []string
	Error             string
}

// AgentTaskInfo contains info about a background agent task.
type AgentTaskInfo struct {
	TaskID     string
	AgentName  string
	OutputFile string
}

// AgentConfigInfo contains agent configuration for display. It is the single
// projection of an agent definition, shared by the Agent tool (GetAgentConfig)
// and the TUI agent selector.
type AgentConfigInfo struct {
	Name           string
	Description    string
	Color          string
	Model          string
	PermissionMode string
	Tools          []string // nil = all tools
	SourceFile     string
	// Source indicates where the agent definition came from:
	// "user", "project", or a plugin scope. Empty defaults to project.
	Source string
	// AllowWrite mirrors AgentConfig.AllowWrite for display/UI.
	AllowWrite bool
}

type skillLoadTrackerKey struct{}

// SkillLoadTracker records successful Skill tool loads for one agent session.
type SkillLoadTracker interface {
	MarkLoaded(name string)
}

func WithSkillLoadTracker(ctx context.Context, tracker SkillLoadTracker) context.Context {
	return context.WithValue(ctx, skillLoadTrackerKey{}, tracker)
}

func SkillLoadTrackerFromContext(ctx context.Context) SkillLoadTracker {
	tracker, _ := ctx.Value(skillLoadTrackerKey{}).(SkillLoadTracker)
	return tracker
}
