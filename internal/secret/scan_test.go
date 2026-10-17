package secret_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/boytegar/packboy-builder/internal/secret"
)

func TestDetectSecrets(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		wantRules []string
	}{
		{
			name:      "clean content",
			content:   "func Hello() string { return \"world\" }",
			wantRules: nil,
		},
		{
			name:      "aws access key",
			content:   "AWS_ACCESS_KEY_ID = \"AKIAIOSFODNN7EXAMPLE\"",
			wantRules: []string{"AWS Access Key"},
		},
		{
			name:      "github personal access token",
			content:   "token := \"ghp_1234567890abcdef1234567890abcdef1234\"",
			wantRules: []string{"GitHub Token"},
		},
		{
			name:      "openai / anthropic api key",
			content:   "const key = 'sk-proj-abc1234567890abcdef1234567890';",
			wantRules: []string{"API Secret Key"},
		},
		{
			name: "rsa private key",
			content: `-----BEGIN RSA PRIVATE KEY-----
MIIEowIBAAKCAQEA0Y1k...
-----END RSA PRIVATE KEY-----`,
			wantRules: []string{"Private Key"},
		},
		{
			name:      "database connection string",
			content:   "DATABASE_URL=postgres://admin:supersecret123@db.example.com:5432/mydb",
			wantRules: []string{"Database Credentials"},
		},
		{
			name:      "stripe secret key",
			content:   "STRIPE_KEY=sk_live_51Abcdefghijklmnopqrstuvw",
			wantRules: []string{"Stripe Key"},
		},
		{
			name:      "slack token",
			content:   "SLACK_BOT_TOKEN=xoxb-123456789012-abcdefghijklmnopqrstuvwx",
			wantRules: []string{"Slack Token"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matches := secret.DetectSecrets(tt.content)
			if len(matches) != len(tt.wantRules) {
				t.Fatalf("DetectSecrets() got %d matches, want %d", len(matches), len(tt.wantRules))
			}
			for i, wantRule := range tt.wantRules {
				if matches[i].Rule != wantRule {
					t.Errorf("match[%d].Rule = %q; want %q", i, matches[i].Rule, wantRule)
				}
				if matches[i].Masked == "" || matches[i].Masked == matches[i].Raw {
					t.Errorf("match[%d].Masked is not properly masked: %q", i, matches[i].Masked)
				}
			}
		})
	}
}

func TestScanPath(t *testing.T) {
	tmp := t.TempDir()
	cleanFile := filepath.Join(tmp, "clean.go")
	dirtyFile := filepath.Join(tmp, "config.env")

	if err := os.WriteFile(cleanFile, []byte("package main\nvar x = 1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dirtyFile, []byte("OPENAI_API_KEY=sk-proj-1234567890abcdef1234567890\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Scan single clean file
	matches, err := secret.ScanPath(cleanFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Errorf("expected 0 matches for clean file, got %d", len(matches))
	}

	// Scan single dirty file
	matches, err = secret.ScanPath(dirtyFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected 1 match for dirty file, got %d", len(matches))
	}
	if matches[0].Rule != "API Secret Key" {
		t.Errorf("expected 'API Secret Key', got %s", matches[0].Rule)
	}

	// Scan directory
	matches, err = secret.ScanPath(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected 1 match in directory scan, got %d", len(matches))
	}
}
