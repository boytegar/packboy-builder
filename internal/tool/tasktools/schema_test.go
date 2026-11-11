package tasktools

import (
	"strings"
	"testing"
)

// TestTaskGetSchema_ListModeInstruction verifies the TaskGet schema description
// explicitly tells the model to pass an empty object (not omit arguments
// entirely) when calling in list-all mode. Some LLM providers reject tool calls
// with no argument object even when all params are optional, producing the
// "Tool call TaskGet skipped: missing required arguments" error.
func TestTaskGetSchema_ListModeInstruction(t *testing.T) {
	schema := (&TrackerGetTool{}).Schema()

	if !strings.Contains(schema.Description, "{}") {
		t.Fatalf("TaskGet schema description must include '{}' to tell the model "+
			"to send an explicit empty argument object for list-all mode.\n"+
			"Got description:\n%s", schema.Description)
	}
}
