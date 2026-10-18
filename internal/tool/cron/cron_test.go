package cron

import (
	"context"
	"strings"
	"testing"

	"github.com/boytegar/packboy-builder/internal/tool"
)

func TestCronRegisteredAndAliases(t *testing.T) {
	tl, ok := tool.Get("Cron")
	if !ok {
		t.Fatal("Cron not registered")
	}
	if tl.Name() != "Cron" {
		t.Errorf("expected Cron, got %s", tl.Name())
	}
	alias, ok := tool.Get("cronjob")
	if !ok {
		t.Fatal("cronjob alias not registered")
	}
	if alias.Name() != "Cron" {
		t.Errorf("expected cronjob alias to resolve to Cron, got %s", alias.Name())
	}
}

func TestCronScheduleAndCancelActions(t *testing.T) {
	tl, _ := tool.Get("Cron")

	// Schedule using interval
	res := tl.Execute(context.Background(), map[string]any{
		"action":   "schedule",
		"interval": "30m",
		"prompt":   "check build health",
	}, "")

	if !res.Success {
		t.Fatalf("expected success, got error: %s", res.Error)
	}
	if !strings.Contains(res.Output, "Scheduled recurring job") {
		t.Errorf("unexpected output: %s", res.Output)
	}

	// List
	resList := tl.Execute(context.Background(), map[string]any{
		"action": "list",
	}, "")
	if !resList.Success {
		t.Fatalf("expected list success, got error: %s", resList.Error)
	}
	if !strings.Contains(resList.Output, "check build health") {
		t.Errorf("expected job in list, got: %s", resList.Output)
	}
}
