package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/boytegar/packboy-builder/internal/atomicfile"
	"github.com/boytegar/packboy-builder/internal/confdir"
)

// ConfigLoader handles loading MCP configuration from multiple sources
type ConfigLoader struct {
	userDir    string // ~/.pcb
	projectDir string // ./.pcb or cwd
}

// NewConfigLoader creates a new configuration loader.
//
// The project directory is anchored at the launch workspace (confdir.Anchor)
// rather than cwd, so a Bash tool that ends in another directory cannot move
// project-scope MCP config with it.
func NewConfigLoader(cwd string) *ConfigLoader {
	return NewConfigLoaderWithRoot(cwd, confdir.Anchor())
}

// NewConfigLoaderWithRoot creates a configuration loader whose project config
// directory is anchored at root instead of cwd. root is the workspace the app
// was launched in; cwd may drift when the agent runs a command that ends
// elsewhere. An empty root keeps the legacy cwd-relative behaviour.
func NewConfigLoaderWithRoot(cwd, root string) *ConfigLoader {
	homeDir, _ := os.UserHomeDir()
	if root == "" {
		root = cwd
	}
	return &ConfigLoader{
		userDir:    confdir.Dir(homeDir),
		projectDir: confdir.Dir(root),
	}
}

// NewConfigLoaderForTest creates a configuration loader where both userDir
// and projectDir point to subdirectories of the given base directory.
// This avoids touching the real home directory in tests.
func NewConfigLoaderForTest(baseDir string) *ConfigLoader {
	return &ConfigLoader{
		userDir:    confdir.Dir(filepath.Join(baseDir, "user")),
		projectDir: confdir.Dir(filepath.Join(baseDir, "project")),
	}
}

// EnsureProjectMCP ensures that the project directory (.pcb) has an mcp.json file.
// If .pcb/mcp.json does not exist:
// - It creates the .pcb directory.
// - If ~/.pcb/mcp.json exists and has servers, it copies them to .pcb/mcp.json with mode "local".
// - Otherwise, it creates .pcb/mcp.json with mode "local" and an empty server list.
func (l *ConfigLoader) EnsureProjectMCP() error {
	if l.projectDir == "" {
		return nil
	}
	if filepath.Clean(l.projectDir) == filepath.Clean(l.userDir) {
		return nil
	}
	projectFile := filepath.Join(l.projectDir, "mcp.json")
	if _, err := os.Stat(projectFile); err == nil {
		return nil
	}

	if err := os.MkdirAll(l.projectDir, 0o755); err != nil {
		return err
	}

	userFile := filepath.Join(l.userDir, "mcp.json")
	newConfig := MCPConfig{
		Mode:       ModeLocal,
		MCPServers: make(map[string]ServerConfig),
	}

	if userData, err := os.ReadFile(userFile); err == nil {
		var userConfig MCPConfig
		if err := json.Unmarshal(userData, &userConfig); err == nil && len(userConfig.MCPServers) > 0 {
			for k, v := range userConfig.MCPServers {
				newConfig.MCPServers[k] = v
			}
		}
	}

	if err := atomicfile.WriteJSON(projectFile, newConfig, 0o644); err != nil {
		return err
	}
	fireConfigChanged("project_settings", projectFile)
	return nil
}

// EnsureProjectMCP initializes <root>/.pcb/mcp.json if it doesn't exist.
// Call this only from startup paths — loading config must not write it.
func EnsureProjectMCP(root string) error {
	loader := NewConfigLoader(root)
	return loader.EnsureProjectMCP()
}

// GetMode returns the current MCP mode for this loader.
// If project mcp.json has a mode set, it is returned.
// If project mcp.json exists without a mode, it defaults to ModeLocal.
// If project mcp.json does not exist, it defaults to ModeGlobal.
func (l *ConfigLoader) GetMode() Mode {
	projectFile := filepath.Join(l.projectDir, "mcp.json")
	data, err := os.ReadFile(projectFile)
	if err != nil {
		if _, errLocal := os.Stat(filepath.Join(l.projectDir, "mcp.local.json")); errLocal == nil {
			return ModeLocal
		}
		return ModeGlobal
	}
	var cfg MCPConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return ModeLocal
	}
	if cfg.Mode != "" {
		return cfg.Mode
	}
	return ModeLocal
}

// SetMode sets the MCP mode (local or global) in project mcp.json.
func (l *ConfigLoader) SetMode(mode Mode) error {
	if mode != ModeLocal && mode != ModeGlobal {
		return fmt.Errorf("invalid MCP mode: %q (must be 'local' or 'global')", mode)
	}
	if err := os.MkdirAll(l.projectDir, 0o755); err != nil {
		return err
	}
	projectFile := filepath.Join(l.projectDir, "mcp.json")
	var cfg MCPConfig
	if data, err := os.ReadFile(projectFile); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	if cfg.MCPServers == nil {
		cfg.MCPServers = make(map[string]ServerConfig)
	}
	cfg.Mode = mode
	if err := atomicfile.WriteJSON(projectFile, cfg, 0o644); err != nil {
		return err
	}
	fireConfigChanged("project_settings", projectFile)
	return nil
}

// LoadAll loads MCP configurations based on the active mode (ModeLocal or ModeGlobal).
// ModeGlobal: loads ~/.pcb/mcp.json (user scope).
// ModeLocal: loads ./.pcb/mcp.json (project scope) and ./.pcb/mcp.local.json (local scope).
func (l *ConfigLoader) LoadAll() (map[string]ServerConfig, error) {
	servers := make(map[string]ServerConfig)
	mode := l.GetMode()

	var sources []struct {
		path  string
		scope Scope
	}

	if mode == ModeGlobal {
		sources = []struct {
			path  string
			scope Scope
		}{
			{filepath.Join(l.userDir, "mcp.json"), ScopeUser},
		}
	} else {
		sources = []struct {
			path  string
			scope Scope
		}{
			{filepath.Join(l.projectDir, "mcp.json"), ScopeProject},
			{filepath.Join(l.projectDir, "mcp.local.json"), ScopeLocal},
		}
	}

	for _, src := range sources {
		if configs, err := l.loadFile(src.path); err == nil {
			for name, config := range configs {
				config.Name = name
				config.Scope = src.scope
				servers[name] = config
			}
		}
	}

	return servers, nil
}

// loadFile loads MCP configuration from a single file
func (l *ConfigLoader) loadFile(path string) (map[string]ServerConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var config MCPConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	return config.MCPServers, nil
}

// GetFilePath returns the file path for a given scope
func (l *ConfigLoader) GetFilePath(scope Scope) string {
	switch scope {
	case ScopeUser:
		return filepath.Join(l.userDir, "mcp.json")
	case ScopeProject:
		return filepath.Join(l.projectDir, "mcp.json")
	case ScopeLocal:
		return filepath.Join(l.projectDir, "mcp.local.json")
	default:
		return filepath.Join(l.projectDir, "mcp.local.json")
	}
}

// SaveServer saves a server configuration to the specified scope
func (l *ConfigLoader) SaveServer(name string, config ServerConfig, scope Scope) error {
	filePath := l.GetFilePath(scope)

	// Ensure directory exists
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	// Load existing config
	var mcpConfig MCPConfig
	if data, err := os.ReadFile(filePath); err == nil {
		_ = json.Unmarshal(data, &mcpConfig)
	}

	if mcpConfig.MCPServers == nil {
		mcpConfig.MCPServers = make(map[string]ServerConfig)
	}
	if scope == ScopeProject && mcpConfig.Mode == "" {
		mcpConfig.Mode = ModeLocal
	}

	// Clear scope and name before saving (they're metadata, not config)
	configToSave := config
	configToSave.Name = ""
	configToSave.Scope = ""

	mcpConfig.MCPServers[name] = configToSave

	// Write back
	if err := atomicfile.WriteJSON(filePath, mcpConfig, 0o644); err != nil {
		return err
	}
	fireConfigChanged(scopeConfigSource(scope), filePath)
	return nil
}

// RemoveServer removes a server configuration from the specified scope
func (l *ConfigLoader) RemoveServer(name string, scope Scope) error {
	filePath := l.GetFilePath(scope)

	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	var mcpConfig MCPConfig
	if err := json.Unmarshal(data, &mcpConfig); err != nil {
		return err
	}

	if mcpConfig.MCPServers == nil {
		return nil
	}

	delete(mcpConfig.MCPServers, name)

	// Write back
	if err := atomicfile.WriteJSON(filePath, mcpConfig, 0o644); err != nil {
		return err
	}
	fireConfigChanged(scopeConfigSource(scope), filePath)
	return nil
}

// RemoveServerFromAll removes a server from all config files where it exists
func (l *ConfigLoader) RemoveServerFromAll(name string) error {
	for _, scope := range []Scope{ScopeUser, ScopeProject, ScopeLocal} {
		l.removeServerFromFile(l.GetFilePath(scope), name)
	}
	return nil
}

// removeServerFromFile removes a server from a single config file
func (l *ConfigLoader) removeServerFromFile(filePath, name string) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return
	}

	var mcpConfig MCPConfig
	if err := json.Unmarshal(data, &mcpConfig); err != nil {
		return
	}

	if _, exists := mcpConfig.MCPServers[name]; !exists {
		return
	}

	delete(mcpConfig.MCPServers, name)

	if err := atomicfile.WriteJSON(filePath, mcpConfig, 0o644); err != nil {
		return
	}
	fireConfigChanged(configSourceFromFilePath(filePath), filePath)
}

func configSourceFromFilePath(filePath string) string {
	cleanPath := filepath.Clean(filePath)
	base := filepath.Base(cleanPath)
	switch base {
	case "mcp.local.json":
		return "local_settings"
	case "mcp.json":
		// A user-level mcp.json lives at ~/.pcb/mcp.json. Check it before the
		// project-settings fallthrough, since a project path <cwd>/.pcb/mcp.json
		// also contains "/.pcb/".
		if homeDir, err := os.UserHomeDir(); err == nil {
			if cleanPath == filepath.Clean(filepath.Join(homeDir, confdir.Name, "mcp.json")) {
				return "user_settings"
			}
		}
		sep := string(filepath.Separator)
		if strings.Contains(cleanPath, sep+confdir.Name+sep) {
			return "project_settings"
		}
		return "user_settings"
	default:
		return "user_settings"
	}
}

// GetProjectDir returns the project config directory
func (l *ConfigLoader) GetProjectDir() string {
	return l.projectDir
}

func scopeConfigSource(scope Scope) string {
	switch scope {
	case ScopeProject:
		return "project_settings"
	case ScopeLocal:
		return "local_settings"
	default:
		return "user_settings"
	}
}
