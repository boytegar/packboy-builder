package tool

import (
	"context"
	"os"
)

type workspaceWriterKey struct{}

// WorkspaceWriter handles file mutations on behalf of a scoped executor.
type WorkspaceWriter interface {
	WriteFile(path string, content []byte, mode os.FileMode) error
	Remove(path string) error
}

func WithWorkspaceWriter(ctx context.Context, writer WorkspaceWriter) context.Context {
	return context.WithValue(ctx, workspaceWriterKey{}, writer)
}

func WorkspaceWriterFromContext(ctx context.Context) WorkspaceWriter {
	key := workspaceWriterKey{}
	writer, _ := ctx.Value(key).(WorkspaceWriter)
	return writer
}
