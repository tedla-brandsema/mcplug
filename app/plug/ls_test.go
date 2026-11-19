package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tedla-brandsema/mcplug/lib/core/config"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cfg.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func lsLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func TestLsRequiredFailureExitsNonZero(t *testing.T) {
	path := writeConfig(t, `{
		"server": {"name": "mcplug", "version": "0.5.0", "transport": "stdio"},
		"mcpServers": {
			"broken": {"command": "/no/such/binary/anywhere"}
		}
	}`)

	if code := runLs([]string{"-config", path}, lsLogger()); code != 1 {
		t.Fatalf("runLs exit code = %d, want 1", code)
	}
}

func TestLsOptionalFailureExitsZero(t *testing.T) {
	path := writeConfig(t, `{
		"server": {"name": "mcplug", "version": "0.5.0", "transport": "stdio"},
		"mcpServers": {
			"broken": {"command": "/no/such/binary/anywhere", "optional": true}
		}
	}`)

	if code := runLs([]string{"-config", path}, lsLogger()); code != 0 {
		t.Fatalf("runLs exit code = %d, want 0", code)
	}
}

func TestLsDisabledOnlyExitsZero(t *testing.T) {
	path := writeConfig(t, `{
		"server": {"name": "mcplug", "version": "0.5.0", "transport": "stdio"},
		"mcpServers": {
			"off": {"command": "/no/such/binary/anywhere", "disabled": true}
		}
	}`)

	if code := runLs([]string{"-config", path}, lsLogger()); code != 0 {
		t.Fatalf("runLs exit code = %d, want 0", code)
	}
}

func TestLsEmptyMCPServersExitsZero(t *testing.T) {
	path := writeConfig(t, `{
		"server": {"name": "mcplug", "version": "0.5.0", "transport": "stdio"},
		"mcpServers": {}
	}`)

	if code := runLs([]string{"-config", path}, lsLogger()); code != 0 {
		t.Fatalf("runLs exit code = %d, want 0", code)
	}
}

func TestLsInvalidConfigExitsNonZero(t *testing.T) {
	path := writeConfig(t, `{
		"server": {"name": "mcplug", "version": "0.5.0", "transport": "stdio"},
		"mcpServers": {
			"bad": {"command": "x", "url": "https://example.com/mcp"}
		}
	}`)

	if code := runLs([]string{"-config", path}, lsLogger()); code != 1 {
		t.Fatalf("runLs exit code = %d, want 1", code)
	}
}

func TestLsListsBundledCLITools(t *testing.T) {
	cfg := config.Config{
		Server:     config.ServerConfig{Name: "mcplug", Version: "test", Transport: "http"},
		MCPServers: map[string]config.MCPServer{"cli": configuredCLIFixture(t, false)},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "ls", "-config", writeConfig(t, string(data)))
	cmd.Env = append(os.Environ(), testPlugCLIEnv+"=gateway")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("plug ls: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "cli_configured_tool") || strings.Contains(string(out), "starting plug") {
		t.Fatalf("unexpected plug ls output:\n%s", out)
	}
}
