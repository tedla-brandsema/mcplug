package config

import (
	"path/filepath"
	"testing"
)

func TestCLIToolsUpstream(t *testing.T) {
	dir := t.TempDir()
	definitions := filepath.Join(dir, "tool definitions.json")
	direct := MCPServer{Command: "plug-cli", Args: []string{"-config", definitions}}
	bundled := MCPServer{CLITools: "tool definitions.json", Cwd: dir}
	relative := MCPServer{
		Command: filepath.Join(dir, "plug-cli.exe"),
		Args:    []string{"--config=tool definitions.json"},
		Cwd:     dir,
	}
	for _, tc := range []struct {
		name    string
		servers map[string]MCPServer
		key     string
		path    string
	}{
		{name: "no upstream"},
		{name: "default key", servers: map[string]MCPServer{"cli": direct}, key: "cli", path: definitions},
		{name: "bundled worker", servers: map[string]MCPServer{"cli": bundled}, key: "cli", path: definitions},
		{name: "custom key and working directory", servers: map[string]MCPServer{"commands": relative}, key: "commands", path: definitions},
		{name: "default key wins", servers: map[string]MCPServer{"cli": direct, "other": relative}, key: "cli", path: definitions},
		{name: "ambiguous custom keys", servers: map[string]MCPServer{"first": direct, "second": relative}},
		{name: "disabled", servers: map[string]MCPServer{"cli": {Command: "plug-cli", Args: direct.Args, Disabled: true}}},
		{name: "HTTP", servers: map[string]MCPServer{"cli": {URL: "https://example.com/mcp"}}},
		{name: "other command", servers: map[string]MCPServer{"cli": {Command: "another-cli", Args: direct.Args}}},
		{name: "missing config", servers: map[string]MCPServer{"cli": {Command: "plug-cli", Args: []string{"-config"}}}},
		{name: "flag after positional argument", servers: map[string]MCPServer{"cli": {
			Command: "plug-cli", Args: []string{"positional", "-config", definitions},
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{MCPServers: tc.servers}
			if key, path := cfg.CLIToolsUpstream(); key != tc.key || path != tc.path {
				t.Fatalf("CLIToolsUpstream() = (%q, %q), want (%q, %q)", key, path, tc.key, tc.path)
			}
		})
	}
}
