package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tedla-brandsema/mcplug/lib/cli"
	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
	clieditor "github.com/tedla-brandsema/mcplug/lib/cli/editor"
	"github.com/tedla-brandsema/mcplug/lib/core/config"
	"github.com/tedla-brandsema/mcplug/lib/core/gateway"
	"github.com/tedla-brandsema/mcplug/lib/core/upstream"
)

func TestCLIToolsFixture(t *testing.T) {
	start := slices.Index(os.Args, "--")
	if start == -1 || start+1 >= len(os.Args) {
		return
	}
	args := os.Args[start+1:]
	switch args[0] {
	case "cli-server":
		if len(args) != 2 {
			os.Exit(2)
		}
		if err := cli.Run(context.Background(), definitions.NewStore(args[1]), slog.New(slog.DiscardHandler)); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	case "echo":
		fmt.Fprintln(os.Stdout, strings.Join(args[1:], "|"))
		os.Exit(0)
	}
}

func TestPublishCLIToolsThroughLiveGateway(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "cli.json")
	cfg := config.Config{
		Server: config.ServerConfig{Name: "mcplug", Version: "test"},
		MCPServers: map[string]config.MCPServer{"cli": {
			Command: exe, Args: []string{"-test.run=^TestCLIToolsFixture$", "--", "cli-server", path},
		}},
	}
	logger := slog.New(slog.DiscardHandler)
	startup, err := upstream.StartAll(t.Context(), cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(startup.Close)
	server, err := gateway.BuildServer(cfg, startup, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(startup.WatchTools(t.Context(), server.UpdateTools, logger))

	groups, err := server.LoadToolGroups(filepath.Join(dir, "groups.json"), logger)
	if err != nil {
		t.Fatal(err)
	}
	editor, err := groups.StartManager(t.Context(), "/mcp", clieditor.CLITools(clieditor.CLIToolsOptions{
		DefinitionsPath: path,
		GroupsUsing: func(name string) []string {
			return groups.GroupsUsing(config.ToolSource{Upstream: "cli", Tool: name})
		},
	}, logger), nil)
	if err != nil {
		t.Fatal(err)
	}
	editor = strings.TrimSuffix(editor, "/") + "/api"
	web := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	handler, err := server.HTTPHandler(gateway.HTTPOptions{ToolGroups: groups, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	remote := httptest.NewServer(handler)
	t.Cleanup(remote.Close)
	aggregate := connectGroupClient(t, remote.Client(), remote.URL+"/mcp")
	assertGroupTools(t, aggregate)
	groupRequest(t, web, http.MethodGet, remote.URL+"/api/cli-tools/", nil, http.StatusNotFound)
	groupRequest(t, web, http.MethodGet, remote.URL+"/api/cli-tools/import/", nil, http.StatusNotFound)

	page := groupRequest(t, web, http.MethodGet, editor+"/cli-tools/", nil, http.StatusOK)
	csrf := csrfValue(t, page)
	args := func(label string) string {
		data, err := json.Marshal([]string{"-test.run=^TestCLIToolsFixture$", "--", "echo", label, "${text}", "${count}", "${verbose}"})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	form := url.Values{
		"csrf": {csrf}, "name": {"hello"}, "command": {exe}, "description": {"First version"},
		"args": {args("first")}, "inputs": {`[{"name":"text","type":"string"},{"name":"count","type":"integer"},{"name":"verbose","type":"boolean","optional":true,"flag":"--verbose","flagStyle":"switch"}]`},
	}
	toolURL := editor + "/cli-tools/hello"
	groupRequest(t, web, http.MethodPost, editor+"/cli-tools/", form, http.StatusSeeOther)
	assertGroupTools(t, aggregate)
	groupRequest(t, web, http.MethodPost, toolURL+"/publish", url.Values{}, http.StatusForbidden)
	mutation := url.Values{"csrf": {csrf}}
	groupRequest(t, web, http.MethodPost, toolURL+"/publish", mutation, http.StatusSeeOther)
	awaitToolList(t, aggregate, "cli_hello", "First version")

	page = groupRequest(t, web, http.MethodGet, editor+"/groups", nil, http.StatusOK)
	if !strings.Contains(page, "cli_hello") {
		t.Fatal("editor did not show the published tool")
	}
	groupRequest(t, web, http.MethodPost, editor+"/groups", url.Values{
		"csrf": {csrfValue(t, page)}, "name": {"desk"}, "tool": {"cli/hello"}, "alias-cli/hello": {"speak"},
	}, http.StatusSeeOther)
	group := connectGroupClient(t, remote.Client(), remote.URL+"/mcp/groups/desk")
	assertGroupTools(t, group, "desk_speak")
	listed, err := group.ListTools(t.Context(), nil)
	if err != nil || len(listed.Tools) != 1 {
		t.Fatalf("list CLI tools: %v, %v", listed, err)
	}
	schemaJSON, err := json.Marshal(listed.Tools[0].InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string
		Properties map[string]map[string]string
	}
	if err := json.Unmarshal(schemaJSON, &schema); err != nil || !slices.Equal(schema.Required, []string{"text", "count"}) ||
		schema.Properties["verbose"]["type"] != "boolean" {
		t.Fatalf("unexpected CLI tool schema: %s, %v", schemaJSON, err)
	}
	assertCLIOutput(t, group, "first")
	withSwitch, err := group.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "desk_speak", Arguments: map[string]any{"text": "one argument", "count": 3, "verbose": true},
	})
	if err != nil || withSwitch.IsError {
		t.Fatalf("CLI switch invocation: %v, %v", withSwitch, err)
	}
	if result, ok := withSwitch.StructuredContent.(map[string]any); !ok || result["stdout"] != "first|one argument|3|--verbose\n" {
		t.Fatalf("CLI switch output: %v", withSwitch.StructuredContent)
	}

	page = groupRequest(t, web, http.MethodGet, toolURL, nil, http.StatusOK)
	if !strings.Contains(page, `"groups":["desk"]`) {
		t.Fatal("CLI editor did not show the affected group")
	}
	form.Set("args", args("second"))
	form.Set("description", "Second version")
	form.Set("command", "")
	groupRequest(t, web, http.MethodPost, toolURL+"/draft", form, http.StatusSeeOther)
	groupRequest(t, web, http.MethodPost, toolURL+"/publish", mutation, http.StatusUnprocessableEntity)
	assertCLIOutput(t, group, "first")

	form.Set("command", exe)
	groupRequest(t, web, http.MethodPost, toolURL+"/draft", form, http.StatusSeeOther)
	assertCLIOutput(t, group, "first")
	groupRequest(t, web, http.MethodPost, toolURL+"/publish", mutation, http.StatusSeeOther)
	awaitToolList(t, group, "desk_speak", "Second version")
	assertCLIOutput(t, group, "second")

	groupRequest(t, web, http.MethodPost, toolURL+"/unpublish", mutation, http.StatusSeeOther)
	awaitToolList(t, aggregate, "", "")
	awaitToolList(t, group, "", "")
	if _, err := group.CallTool(t.Context(), &mcp.CallToolParams{Name: "desk_speak"}); err == nil {
		t.Fatal("unpublished CLI tool was still callable")
	}
	groupRequest(t, web, http.MethodPost, toolURL+"/publish", mutation, http.StatusSeeOther)
	awaitToolList(t, group, "desk_speak", "Second version")
	assertCLIOutput(t, group, "second")
}

func csrfValue(t *testing.T, page string) string {
	t.Helper()
	var view struct {
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal([]byte(page), &view); err != nil || view.CSRF == "" {
		t.Fatal("editor form is missing its CSRF token")
	}
	return view.CSRF
}

func groupRequest(t *testing.T, client *http.Client, method, address string, form url.Values, status int) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("%s %s = %d %s, want %d", method, address, res.StatusCode, body, status)
	}
	return string(body)
}

func connectGroupClient(t *testing.T, client *http.Client, endpoint string) *mcp.ClientSession {
	t.Helper()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil).
		Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: client, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func assertGroupTools(t *testing.T, session *mcp.ClientSession, want ...string) {
	t.Helper()
	list, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tool := range list.Tools {
		got = append(got, tool.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
}

func awaitToolList(t *testing.T, session *mcp.ClientSession, name, description string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		result, err := session.ListTools(ctx, nil)
		if err == nil {
			if name == "" && len(result.Tools) == 0 {
				return
			}
			if len(result.Tools) == 1 && result.Tools[0].Name == name && result.Tools[0].Description == description {
				return
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("did not see updated tool %q (%q): %v, %v", name, description, result, err)
		case <-ticker.C:
		}
	}
}

func assertCLIOutput(t *testing.T, session *mcp.ClientSession, version string) {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "desk_speak", Arguments: map[string]any{"text": "one argument", "count": int64(9007199254740993)},
	})
	if err != nil || result.IsError {
		t.Fatalf("CLI invocation: %v, %v", result, err)
	}
	content, ok := result.StructuredContent.(map[string]any)
	if !ok || content["stdout"] != version+"|one argument|9007199254740993\n" {
		t.Fatalf("CLI output = %v", result.StructuredContent)
	}
}
