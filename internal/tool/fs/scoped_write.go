package fs

import (
	"context"
	"os"
	"path/filepath"

	"github.com/boytegar/packboy-builder/internal/tool"
)

func writeToolFile(ctx context.Context, path string, content []byte, mode os.FileMode) error {
	if writer := tool.WorkspaceWriterFromContext(ctx); writer != nil {
		return writer.WriteFile(path, content, mode)
	}
	return os.WriteFile(path, content, mode)
}

func removeToolFile(ctx context.Context, path string) error {
	if writer := tool.WorkspaceWriterFromContext(ctx); writer != nil {
		return writer.Remove(path)
	}
	return os.Remove(path)
}

func ensureToolParent(ctx context.Context, path string) error {
	if tool.WorkspaceWriterFromContext(ctx) != nil {
		return nil // Delegated writes cannot create directories.
	}
	return os.MkdirAll(filepath.Dir(path), 0o755)
}
