package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
	"github.com/tedla-brandsema/mcplug/lib/core/config"
)

const testPlugCLIEnv = "MCPLUG_TEST_RUN_CLI"

func TestMain(m *testing.M) {
	if os.Getenv(testPlugCLIEnv) == "gateway" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestLocalBrowserUI(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		flags   []string
		wantUI  bool
		withCLI bool
		legacy  bool
	}{
		{name: "disabled by default"},
		{name: "ui flag", flags: []string{"-ui"}, wantUI: true},
		{name: "ui with bundled CLI worker", flags: []string{"-ui"}, wantUI: true, withCLI: true},
		{name: "ui with legacy CLI config", flags: []string{"-ui"}, wantUI: true, withCLI: true, legacy: true},
		{name: "legacy flag", flags: []string{"-manage-tool-groups"}, wantUI: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Config{Server: config.ServerConfig{
				Name: "mcplug", Version: "test", Transport: "http", Addr: "127.0.0.1:0",
			}}
			if tc.withCLI {
				cfg.MCPServers = map[string]config.MCPServer{"commands": configuredCLIFixture(t, tc.legacy)}
			}
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			path := writeConfig(t, string(data))

			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			args := append([]string{"-config", path}, tc.flags...)
			cmd := exec.CommandContext(ctx, exe, args...)
			cmd.Env = append(os.Environ(), testPlugCLIEnv+"=gateway")
			stderr, err := cmd.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				cancel()
				_ = cmd.Wait()
			}()

			var editorURL string
			logs := json.NewDecoder(stderr)
			for {
				var entry struct {
					Message string `json:"msg"`
					URL     string `json:"url"`
				}
				if err := logs.Decode(&entry); err != nil {
					t.Fatalf("read CLI startup log: %v", err)
				}
				if entry.Message == "tool group editor ready" {
					editorURL = entry.URL
				}
				if entry.Message == "starting plug" {
					break
				}
			}
			if (editorURL != "") != tc.wantUI {
				t.Fatalf("editor URL = %q, want UI enabled: %t", editorURL, tc.wantUI)
			}
			if !tc.wantUI {
				return
			}

			page := getUIPage(t, ctx, editorURL)
			if !strings.Contains(page, "Tool groups") || !strings.Contains(page, `href="/cli-tools/"`) {
				t.Fatal("the main page should show Tool groups and link to CLI tools")
			}
			if tc.withCLI && !strings.Contains(page, "commands_configured_tool") {
				t.Fatal("the gateway did not list the bundled worker's published tool")
			}
			page = getUIPage(t, ctx, editorURL+"cli-tools/")
			if !strings.Contains(page, "New CLI tool") || !strings.Contains(page, "Import a CLI") {
				t.Fatal("the CLI tools page should show its editor and import link")
			}
			if tc.withCLI {
				if !strings.Contains(page, "configured_tool") {
					t.Fatal("the CLI tools page did not use the configured definitions file")
				}
			} else if !strings.Contains(page, ".cli-tools.json") {
				t.Fatal("the CLI tools page did not show the standalone definitions path")
			}
			if page := getUIPage(t, ctx, editorURL+"cli-tools/import/"); !strings.Contains(page, "Discover commands") {
				t.Fatal("the CLI import page should offer command discovery")
			}
		})
	}
}

func configuredCLIFixture(t *testing.T, legacy bool) config.MCPServer {
	t.Helper()
	dir := t.TempDir()
	file := "definitions.json"
	store := definitions.NewStore(filepath.Join(dir, file))
	tool := definitions.Tool{Name: "configured_tool", Command: "example", Description: "Test tool"}
	if err := store.SaveDraft(tool, true); err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(tool.Name); err != nil {
		t.Fatal(err)
	}
	if legacy {
		// The old executable path is deliberately absent.
		return config.MCPServer{Command: filepath.Join(dir, "plug-cli"), Args: []string{"-config", file}, Cwd: dir}
	}
	return config.MCPServer{CLITools: file, Cwd: dir}
}

func getUIPage(t *testing.T, ctx context.Context, url string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %s", url, resp.Status)
	}
	page, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}
