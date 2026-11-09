package input

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/boytegar/packboy-builder/internal/plugin"
	"github.com/boytegar/packboy-builder/internal/skill"
)

// SkillMentionPattern matches @skill:<name> references.
// Name can include hyphens, underscores, numbers, letters, and colons (for namespaced skills like git:commit).
var SkillMentionPattern = regexp.MustCompile(`(?i)@skill:([a-zA-Z0-9_-]+(?::[a-zA-Z0-9_-]+)*)`)

// ExtractSkillMentions finds all unique @skill:<name> mentions in text,
// preserving the order of their first appearance.
func ExtractSkillMentions(text string) []string {
	matches := SkillMentionPattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}

	seen := make(map[string]bool, len(matches))
	var result []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		name := strings.TrimSpace(m[1])
		if name == "" {
			continue
		}
		// Case-insensitive deduplication key
		key := strings.ToLower(name)
		if !seen[key] {
			seen[key] = true
			result = append(result, name)
		}
	}
	return result
}

// LookupSkill finds an enabled skill in the registry by exact or suffix match.
func LookupSkill(svc *skill.Registry, name string) (*skill.Skill, bool) {
	if svc == nil {
		return nil, false
	}
	if sk, ok := svc.Get(name); ok && sk.IsEnabled() {
		return sk, true
	}
	if sk := svc.FindByPartialName(name); sk != nil && sk.IsEnabled() {
		return sk, true
	}
	return nil, false
}

// ResolveSkillMentions validates and resolves each mentioned skill name against the registry.
// Returns an error if any mentioned skill is unknown or disabled (blocking submit).
// Also extracts the first non-empty plugin root from the resolved skills.
func ResolveSkillMentions(svc *skill.Registry, mentions []string) ([]*skill.Skill, string, error) {
	if len(mentions) == 0 {
		return nil, "", nil
	}

	skills := make([]*skill.Skill, 0, len(mentions))
	var firstPluginRoot string

	for _, name := range mentions {
		sk, ok := LookupSkill(svc, name)
		if !ok {
			return nil, "", fmt.Errorf("Skill %q not found", name)
		}
		skills = append(skills, sk)

		if firstPluginRoot == "" && sk.SkillDir != "" {
			if root := plugin.FindPluginRootForPath(sk.SkillDir); root != "" {
				firstPluginRoot = root
			}
		}
	}

	return skills, firstPluginRoot, nil
}

// BuildSkillMentionsPrompt formats the prompt sent to the LLM by prepending
// each resolved skill's <skill-invocation> block above the original user text.
func BuildSkillMentionsPrompt(svc *skill.Registry, skills []*skill.Skill, userText string) string {
	if len(skills) == 0 || svc == nil {
		return userText
	}

	var blocks []string
	for _, sk := range skills {
		if prompt := svc.GetSkillInvocationPrompt(sk.FullName()); prompt != "" {
			blocks = append(blocks, prompt)
		}
	}

	if len(blocks) == 0 {
		return userText
	}

	invocationHeader := strings.Join(blocks, "\n\n")
	if userText == "" {
		return invocationHeader
	}
	return invocationHeader + "\n\n" + userText
}
