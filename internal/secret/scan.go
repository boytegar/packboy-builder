package secret

import (
	"bufio"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Match represents a detected secret.
type Match struct {
	Rule        string `json:"rule"`
	Raw         string `json:"raw,omitempty"`
	Masked      string `json:"masked"`
	Line        int    `json:"line"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	FilePath    string `json:"file_path,omitempty"`
	Description string `json:"description"`
}

type secretRule struct {
	name        string
	description string
	regex       *regexp.Regexp
}

var defaultRules = []secretRule{
	{
		name:        "AWS Access Key",
		description: "AWS standard access key ID",
		regex:       regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	},
	{
		name:        "GitHub Token",
		description: "GitHub Personal Access Token, OAuth, or Server token",
		regex:       regexp.MustCompile(`\b(ghp_[0-9a-zA-Z]{36}|github_pat_[0-9a-zA-Z_]{82}|gho_[0-9a-zA-Z]{36}|ghs_[0-9a-zA-Z]{36})\b`),
	},
	{
		name:        "API Secret Key",
		description: "OpenAI, Anthropic, or standard high-entropy API key",
		regex:       regexp.MustCompile(`\bsk-(?:proj-|ant-|live-)?[a-zA-Z0-9_\-]{20,}\b`),
	},
	{
		name:        "Stripe Key",
		description: "Stripe standard secret or restricted key",
		regex:       regexp.MustCompile(`\b(?:sk|rk)_(?:live|test)_[0-9a-zA-Z]{24,}\b`),
	},
	{
		name:        "Slack Token",
		description: "Slack user/bot/app token",
		regex:       regexp.MustCompile(`\bxox[baprs]-[0-9a-zA-Z]{10,48}\b`),
	},
	{
		name:        "Private Key",
		description: "PEM-encoded private key block",
		regex:       regexp.MustCompile(`-----BEGIN (?:[A-Z0-9_-]+ )?PRIVATE KEY-----`),
	},
	{
		name:        "Database Credentials",
		description: "Database connection URI containing plaintext user and password",
		regex:       regexp.MustCompile(`\b(?:postgres|postgresql|mysql|mongodb|redis):\/\/[a-zA-Z0-9_\-\.]+:[^@\s/]+@[a-zA-Z0-9_\-\.]+\b`),
	},
}

// Mask hides sensitive parts of a secret string, leaving a small prefix.
func Mask(secret string) string {
	if len(secret) <= 8 {
		return "********"
	}
	prefixLen := 4
	if len(secret) > 20 {
		prefixLen = 6
	}
	return secret[:prefixLen] + strings.Repeat("*", len(secret)-prefixLen)
}

// DetectSecrets scans content in memory and returns all rule matches.
func DetectSecrets(content string) []Match {
	var matches []Match
	lines := strings.Split(content, "\n")

	for lineIdx, line := range lines {
		lineNum := lineIdx + 1
		for _, rule := range defaultRules {
			locs := rule.regex.FindAllStringIndex(line, -1)
			for _, loc := range locs {
				raw := line[loc[0]:loc[1]]
				matches = append(matches, Match{
					Rule:        rule.name,
					Raw:         raw,
					Masked:      Mask(raw),
					Line:        lineNum,
					Start:       loc[0],
					End:         loc[1],
					Description: rule.description,
				})
			}
		}
	}
	return matches
}

// ScanPath scans a file or recursively scans a directory for secrets.
func ScanPath(path string) ([]Match, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	if !info.IsDir() {
		return scanSingleFile(path)
	}

	var allMatches []Match
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // skip unreadable files
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") && name != "." {
				return filepath.SkipDir
			}
			if name == "node_modules" || name == "vendor" || name == "bin" {
				return filepath.SkipDir
			}
			return nil
		}

		// Skip binary files and large files (> 2MB)
		info, err := d.Info()
		if err != nil || info.Size() > 2*1024*1024 {
			return nil
		}

		matches, err := scanSingleFile(p)
		if err == nil && len(matches) > 0 {
			allMatches = append(allMatches, matches...)
		}
		return nil
	})

	return allMatches, err
}

func scanSingleFile(path string) ([]Match, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Quick check if file is binary
	var buf [512]byte
	n, err := f.Read(buf[:])
	if err != nil && err != io.EOF {
		return nil, err
	}
	for i := 0; i < n; i++ {
		if buf[i] == 0 {
			return nil, nil // binary file
		}
	}

	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}

	contentBytes, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}

	matches := DetectSecrets(string(contentBytes))
	for i := range matches {
		matches[i].FilePath = path
	}
	return matches, nil
}

// CheckContentForSecrets returns an error if any secret is detected.
func CheckContentForSecrets(content string) (Match, bool) {
	scanner := bufio.NewScanner(strings.NewReader(content))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		for _, rule := range defaultRules {
			if loc := rule.regex.FindStringIndex(line); loc != nil {
				raw := line[loc[0]:loc[1]]
				return Match{
					Rule:        rule.name,
					Raw:         raw,
					Masked:      Mask(raw),
					Line:        lineNum,
					Description: rule.description,
				}, true
			}
		}
	}
	return Match{}, false
}
