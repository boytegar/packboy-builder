// Package registry imports all tool sub-packages to trigger their init() registration.
package registry

import (
	_ "github.com/boytegar/packboy-builder/internal/tool/agent"
	_ "github.com/boytegar/packboy-builder/internal/tool/astedit"
	_ "github.com/boytegar/packboy-builder/internal/tool/browser"
	_ "github.com/boytegar/packboy-builder/internal/tool/codegraph"
	_ "github.com/boytegar/packboy-builder/internal/tool/cron"
	_ "github.com/boytegar/packboy-builder/internal/tool/eval"
	_ "github.com/boytegar/packboy-builder/internal/tool/evolve"
	_ "github.com/boytegar/packboy-builder/internal/tool/fs"
	_ "github.com/boytegar/packboy-builder/internal/tool/graph"
	_ "github.com/boytegar/packboy-builder/internal/tool/knowledge"
	_ "github.com/boytegar/packboy-builder/internal/tool/lsp"
	_ "github.com/boytegar/packboy-builder/internal/tool/mode"
	_ "github.com/boytegar/packboy-builder/internal/tool/process"
	_ "github.com/boytegar/packboy-builder/internal/tool/security"
	_ "github.com/boytegar/packboy-builder/internal/tool/skill"
	_ "github.com/boytegar/packboy-builder/internal/tool/specmode"
	_ "github.com/boytegar/packboy-builder/internal/tool/tasktools"
	_ "github.com/boytegar/packboy-builder/internal/tool/vision"
	_ "github.com/boytegar/packboy-builder/internal/tool/web"
)
