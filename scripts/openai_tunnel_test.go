//go:build unix

package scripts

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const tunnelLauncherStub = `#!/usr/bin/env bash
set -eu
name="${0##*/}"
if [[ "$name" == plug ]]; then
  [[ $# == 2 && "$1" == -config && "$2" == "custom config.json" ]]
  [[ -z "${CONTROL_PLANE_API_KEY+x}" ]]
else
  [[ $# == 1 && "$1" == run ]]
  [[ "$CONTROL_PLANE_TUNNEL_ID" == fixture-tunnel ]]
  [[ "$CONTROL_PLANE_API_KEY" == fixture-runtime-key ]]
  [[ "$MCP_SERVER_URL" == http://127.0.0.1:9090/mcp ]]
  [[ "$HEALTH_LISTEN_ADDR" == 127.0.0.1:8081 ]]
  [[ "$MCP_STARTUP_WAIT_TIMEOUT" == 120s ]]
fi
trap 'touch "$LAUNCHER_TEST_DIR/$name.stopped"; exit 0' TERM
touch "$LAUNCHER_TEST_DIR/$name.started"
while [[ ! -f "$LAUNCHER_TEST_DIR/$name.fail" ]]; do
  sleep 0.05
done
exit 17
`

func TestOpenAITunnelLauncher(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is required to run the launcher")
	}
	script, err := os.ReadFile("openai-tunnel.sh")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		fail       string
		signal     os.Signal
		stopped    []string
		missingKey bool
		wantCode   int
	}{
		{name: "gateway exits", fail: "plug", stopped: []string{"tunnel-client"}, wantCode: 17},
		{name: "tunnel exits", fail: "tunnel-client", stopped: []string{"plug"}, wantCode: 17},
		{name: "launcher receives SIGINT", signal: os.Interrupt, stopped: []string{"plug", "tunnel-client"}, wantCode: 130},
		{name: "launcher receives SIGTERM", signal: syscall.SIGTERM, stopped: []string{"plug", "tunnel-client"}, wantCode: 143},
		{name: "missing runtime key", missingKey: true, wantCode: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			repo := filepath.Join(dir, "checkout")
			launcher := filepath.Join(repo, "scripts", "openai-tunnel.sh")
			bin := filepath.Join(dir, "bin")
			for _, path := range []string{filepath.Dir(launcher), bin} {
				if err := os.MkdirAll(path, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			writeFile := func(path string, content []byte, mode os.FileMode) {
				t.Helper()
				if err := os.WriteFile(path, content, mode); err != nil {
					t.Fatal(err)
				}
			}
			writeFile(launcher, script, 0o700)
			for _, name := range []string{"plug", "tunnel-client"} {
				writeFile(filepath.Join(bin, name), []byte(tunnelLauncherStub), 0o700)
			}
			dotenv := "CONTROL_PLANE_TUNNEL_ID=fixture-tunnel\nMCP_SERVER_URL=http://127.0.0.1:9090/mcp\n"
			if !tc.missingKey {
				dotenv += "CONTROL_PLANE_API_KEY=fixture-runtime-key\n"
			}
			writeFile(filepath.Join(repo, ".env"), []byte(dotenv), 0o600)

			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bash, launcher, "-config", "custom config.json")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				"LAUNCHER_TEST_DIR="+dir,
				"CONTROL_PLANE_API_KEY=",
				"OPENAI_API_KEY=fixture-fallback-key",
				"HEALTH_LISTEN_ADDR=",
				"MCP_STARTUP_WAIT_TIMEOUT=",
			)
			cmd.WaitDelay = time.Second
			var output strings.Builder
			cmd.Stdout, cmd.Stderr = &output, &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					_ = cmd.Process.Signal(syscall.SIGTERM)
					_ = cmd.Wait()
				}
				if t.Failed() {
					t.Log(output.String())
				}
			}()

			if !tc.missingKey {
				for _, name := range []string{"plug", "tunnel-client"} {
					waitForLauncherMarker(t, ctx, filepath.Join(dir, name+".started"))
				}
				if tc.signal != nil {
					if err := cmd.Process.Signal(tc.signal); err != nil {
						t.Fatal(err)
					}
				} else {
					writeFile(filepath.Join(dir, tc.fail+".fail"), nil, 0o600)
				}
			}

			if err := cmd.Wait(); cmd.ProcessState.ExitCode() != tc.wantCode {
				t.Fatalf("exit error = %v, want status %d", err, tc.wantCode)
			}
			for _, name := range tc.stopped {
				if _, err := os.Stat(filepath.Join(dir, name+".stopped")); err != nil {
					t.Fatalf("%s did not shut down: %v", name, err)
				}
			}
			if tc.missingKey {
				if !strings.Contains(output.String(), "Set CONTROL_PLANE_API_KEY") {
					t.Fatal("missing runtime key error")
				}
				for _, name := range []string{"plug", "tunnel-client"} {
					if _, err := os.Stat(filepath.Join(dir, name+".started")); !os.IsNotExist(err) {
						t.Fatalf("%s started without a runtime key", name)
					}
				}
			}
		})
	}
}

func waitForLauncherMarker(t *testing.T, ctx context.Context, path string) {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatalf("waiting for %s: %v", filepath.Base(path), ctx.Err())
		case <-ticker.C:
		}
	}
}
