package subagent

import (
	"fmt"
	"strings"

	"github.com/boytegar/packboy-builder/internal/core/system"
	"github.com/boytegar/packboy-builder/internal/skill"
	"github.com/boytegar/packboy-builder/internal/todo"
	"github.com/boytegar/packboy-builder/internal/tool"
)

func effectiveToolConstraints(config *AgentConfig, permMode PermissionMode) []string {
	if config.Source == "builtin" {
		if permMode == PermissionAcceptEdits {
			return []string{"Edit, Write, MultiEdit, and MultiWrite only for delegated write_paths; no shell commands"}
		}
		return []string{"Read-only tools; no shell commands"}
	}
	constraints := config.AllowTools.ConstrainedDisplayNames()
	if NormalizePermissionMode(string(permMode)) != PermissionExplore ||
		(config.AllowTools != nil && !config.AllowTools.HasName(tool.ToolBash)) {
		return constraints
	}

	filtered := make([]string, 0, len(constraints)+1)
	for _, constraint := range constraints {
		if !strings.HasPrefix(constraint, tool.ToolBash+"(") {
			filtered = append(filtered, constraint)
		}
	}
	return append(filtered, "Bash limited to commands classified as read-only")
}

// buildBrief renders the SubagentBrief consumed by system.WithSubagentIdentity.
// It bundles the agent's charter (name, description, mode, tool pattern
// constraints) plus the AGENT.md body and any preloaded skills, all of which
// land in the subagent's identity slot — there is no separate "assignment"
// section anymore.
func (e *Executor) buildBrief(config *AgentConfig, permMode PermissionMode) system.SubagentBrief {
	return e.buildBriefWithComplexity(config, permMode, "")
}

func (e *Executor) buildBriefWithComplexity(config *AgentConfig, permMode PermissionMode, complexity string) system.SubagentBrief {
	custom := strings.TrimSpace(config.GetSystemPrompt())

	// Preloaded skills are static configuration on AgentConfig.Skills. We
	// inline their bodies into CustomPrompt so they sit in the identity slot
	// — they are part of "who this agent is", not a runtime invocation.
	if len(config.Skills) > 0 && skill.DefaultIfInit() != nil {
		var sb strings.Builder
		if custom != "" {
			sb.WriteString(custom)
			sb.WriteString("\n\n")
		}
		for _, name := range config.Skills {
			body := skill.Default().GetSkillInvocationPrompt(name)
			if body != "" {
				sb.WriteString(body)
				sb.WriteString("\n\n")
			}
		}
		custom = strings.TrimRight(sb.String(), "\n")
	}

	return system.SubagentBrief{
		AgentName:       config.Name,
		Description:     config.Description,
		Mode:            string(permMode),
		ToolConstraints: effectiveToolConstraints(config, permMode),
		CustomPrompt:    custom,
		Complexity:      complexity,
	}
}

// toolActivityParams maps tool names to the parameter key used for display.
var toolActivityParams = map[string]string{
	"Read":       "file_path",
	"Write":      "file_path",
	"Edit":       "file_path",
	"Bash":       "command",
	"WebFetch":   "url",
	"WebSearch":  "query",
	"TaskCreate": "subject",
	"TaskUpdate": "taskId",
	"TaskGet":    "taskId",
}

// formatToolActivity creates an activity line for a tool call in ToolName(args) format.
func formatToolActivity(toolName string, params map[string]any) string {
	if toolName == "Agent" {
		if label := formatAgentActivity(params); label != "" {
			return label
		}
		return toolName
	}

	// Task tools: show "TaskXxx(#id subject)" by looking up subject from store
	if label := formatTaskToolActivity(toolName, params); label != "" {
		return label
	}

	paramKey, ok := toolActivityParams[toolName]
	if !ok {
		return fmt.Sprintf("%s()", toolName)
	}

	value, ok := params[paramKey].(string)
	if !ok {
		return fmt.Sprintf("%s()", toolName)
	}

	if paramKey == "file_path" || paramKey == "path" {
		value = tool.ElidePath(value)
	}

	if len(value) > 60 {
		value = value[:57] + "..."
	}

	return fmt.Sprintf("%s(%s)", toolName, value)
}

// formatTaskToolActivity formats task tool calls with "#id subject" display.
func formatTaskToolActivity(toolName string, params map[string]any) string {
	switch toolName {
	case "TaskCreate":
		subject, _ := params["subject"].(string)
		if subject == "" {
			return ""
		}
		if len(subject) > 50 {
			subject = subject[:47] + "..."
		}
		return fmt.Sprintf("TaskCreate(%s)", subject)

	case "TaskUpdate", "TaskGet":
		taskID, _ := params["taskId"].(string)
		if taskID == "" {
			return ""
		}
		subject := ""
		if t, ok := todo.Default().Get(taskID); ok {
			subject = t.Subject
		}
		if subject != "" {
			if len(subject) > 40 {
				subject = subject[:37] + "..."
			}
			return fmt.Sprintf("%s(#%s %s)", toolName, taskID, subject)
		}
		return fmt.Sprintf("%s(#%s)", toolName, taskID)

	default:
		return ""
	}
}

func formatAgentActivity(params map[string]any) string {
	requestedName, _ := params["name"].(string)
	agentName := requestedName
	mode, _ := params["mode"].(string)
	desc, _ := params["description"].(string)
	if desc == "" {
		desc, _ = params["prompt"].(string)
		if len(desc) > 40 {
			desc = desc[:37] + "..."
		}
	}

	agentName = displayAgentName(agentName, PermissionMode(mode))
	if desc == "" {
		return fmt.Sprintf("Agent - %s", agentName)
	}
	return fmt.Sprintf("Agent - %s: %s", agentName, desc)
}

func (e *Executor) displayNameFor(config *AgentConfig, req tool.AgentExecRequest) string {
	return displayAgentName(config.Name, e.requestPermissionMode(config, req))
}

func (e *Executor) requestPermissionMode(config *AgentConfig, req tool.AgentExecRequest) PermissionMode {
	parentMode := e.currentParentPermissionMode()
	// Normal/read-only parent sessions impose a hard read-only ceiling on every
	// subagent request, including named configs and explicit edit requests.
	if parentMode == PermissionDefault || parentMode == PermissionExplore {
		return PermissionExplore
	}

	// Explicit explore is a read-only ceiling; edit preserves the accept-edits
	// policy. An unnamed definition snapshots the parent session, while a named
	// definition retains its configured policy.
	switch strings.TrimSpace(req.Mode) {
	case "explore":
		return PermissionExplore
	case "edit":
		parentMode := e.currentParentPermissionMode()
		if parentMode == PermissionDefault || parentMode == PermissionExplore {
			return PermissionExplore
		}
		return PermissionAcceptEdits
	case "", "default":
		if strings.TrimSpace(req.Agent) == "" || config.displayOnly {
			return e.currentParentPermissionMode()
		}
		// An explicit frontmatter mode (explore/acceptEdits/bypass) is the
		// agent author's declared policy and wins over the soft AllowWrite
		// upgrade. AllowWrite only upgrades the default/empty case.
		if normalized := NormalizePermissionMode(string(config.PermissionMode)); normalized != "" && normalized != PermissionDefault {
			return normalized
		}
		// In normal/default parent mode, default-mode subagents stay in read/explore-only
		// unless this is an explicit edit/explore request or the caller passes mode=write.
		parentMode := e.currentParentPermissionMode()
		if parentMode == PermissionDefault {
			return PermissionExplore
		}
		// AllowWrite (frontmatter allow_write or runtime /agent toggle) upgrades
		// an otherwise-default agent to accept-edits so write tools run without
		// per-call confirmation.
		if config.AllowWrite || e.isWriteEnabled(config.Name) {
			return PermissionAcceptEdits
		}
		return PermissionDefault
	default:
		return PermissionMode(strings.TrimSpace(req.Mode))
	}
}

// isWriteEnabled checks the runtime store toggle (set via the /agent screen).
// Returns false when no registry is wired (headless/tests).
func (e *Executor) isWriteEnabled(name string) bool {
	if e.registry == nil || strings.TrimSpace(name) == "" {
		return false
	}
	return e.registry.IsWriteEnabled(name)
}

func displayAgentName(name string, mode PermissionMode) string {
	if strings.TrimSpace(name) == "" {
		switch NormalizePermissionMode(string(mode)) {
		case PermissionExplore, PermissionDontAsk:
			return "Explorer"
		case PermissionAcceptEdits, PermissionAuto:
			return "Editor"
		case PermissionBypass:
			return "Bypass"
		}
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "explore", "explorer":
			return "Explorer"
		case "editor":
			return "Editor"
		default:
			return "General"
		}
	}
	return shortAgentName(name)
}

func shortAgentName(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool {
		return r == '-' || r == '_' || r == ' '
	})
	kept := make([]string, 0, 2)
	for _, word := range words {
		word = strings.ToLower(strings.TrimSpace(word))
		if word == "" || word == "current" || word == "change" || word == "changes" {
			continue
		}
		kept = append(kept, word)
		if len(kept) == 2 {
			break
		}
	}
	if len(kept) == 0 {
		return "Agent"
	}
	for i, word := range kept {
		kept[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(kept, " ")
}

func displayPermissionMode(mode PermissionMode) string {
	switch mode {
	case PermissionExplore:
		return "Explore"
	case PermissionAcceptEdits:
		return "Accept Edits"
	case PermissionBypass:
		return "Bypass"
	case PermissionDontAsk:
		return "Don't Ask"
	case PermissionAuto:
		return "Auto"
	default:
		return "Default"
	}
}

// normalizeComplexity resolves the effective complexity level from the
// request, then the agent config, then the default "medium".
func normalizeComplexity(reqComplexity, configComplexity string) string {
	if c := strings.ToLower(strings.TrimSpace(reqComplexity)); c == "light" || c == "medium" || c == "heavy" {
		return c
	}
	if c := strings.ToLower(strings.TrimSpace(configComplexity)); c == "light" || c == "medium" || c == "heavy" {
		return c
	}
	return "medium"
}
