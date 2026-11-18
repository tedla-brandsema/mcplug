package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tedla-brandsema/mcplug/internal/auth"
	"github.com/tedla-brandsema/mcplug/internal/config"
	"github.com/tedla-brandsema/mcplug/internal/upstream"
)

func TestToolGroupLifecycle(t *testing.T) {
	left := &stubUpstream{name: "first"}
	right := &stubUpstream{name: "second"}
	cfg := gatewayConfig(map[string]config.MCPServer{
		"first":  {Command: "first", ExcludeTools: []string{"hidden"}},
		"second": {Command: "second"},
	})
	server := buildTestServer(t, cfg, []upstream.ActiveUpstream{
		{Upstream: left, Tools: []*mcp.Tool{testTool("echo"), testTool("status"), testTool("hidden")}},
		{Upstream: right, Tools: []*mcp.Tool{testTool("echo")}},
	}, testLogger())
	groupFile := filepath.Join(t.TempDir(), "groups.json")
	groups := loadTestToolGroups(t, server, groupFile)

	editorURL, err := groups.StartManager(t.Context(), "/custom/mcp/", nil)
	if err != nil {
		t.Fatal(err)
	}
	editorURL = strings.TrimSuffix(editorURL, "/")
	web := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	page, headers := groupRequest(t, web, http.MethodGet, editorURL+"/", nil, http.StatusOK)
	csrf := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(page)
	if len(csrf) != 2 || !strings.Contains(page, "first_echo") || strings.Contains(page, "first_hidden") {
		t.Fatalf("unexpected editor page: %s", page)
	}
	if headers.Get("Cache-Control") != "no-store" {
		t.Fatal("editor page is cacheable")
	}
	groupRequest(t, web, http.MethodGet, editorURL+"/toolgroups/editor.js", nil, http.StatusOK)
	groupRequest(t, web, http.MethodGet, editorURL+"/toolgroups/style.css", nil, http.StatusOK)

	create := url.Values{"csrf": {csrf[1]}, "name": {"desk"}, "tool": {"first/hidden"}}
	invalid, _ := groupRequest(t, web, http.MethodPost, editorURL+"/groups", create, http.StatusUnprocessableEntity)
	if !strings.Contains(invalid, "unavailable") {
		t.Fatalf("missing validation message: %s", invalid)
	}
	create["tool"] = []string{"first/echo", "second/echo"}
	create.Set("alias-first/echo", "repeat")
	_, headers = groupRequest(t, web, http.MethodPost, editorURL+"/groups", create, http.StatusSeeOther)
	if got := headers.Get("Location"); got != "/groups/desk?saved=1" {
		t.Fatalf("create redirect = %q", got)
	}
	groupRequest(t, web, http.MethodPost, editorURL+"/groups", create, http.StatusUnprocessableEntity)

	page, _ = groupRequest(t, web, http.MethodGet, editorURL+"/groups/desk", nil, http.StatusOK)
	if !strings.Contains(page, "/custom/mcp/groups/desk") || !strings.Contains(page, `value="repeat"`) {
		t.Fatalf("editor did not show the saved group: %s", page)
	}

	handler, err := server.HTTPHandler(HTTPOptions{
		Path: "/custom/mcp/", Authenticator: auth.NewBearer("test-token"), ToolGroups: groups, Logger: testLogger(),
	})
	if err != nil {
		t.Fatal(err)
	}
	remote := httptest.NewServer(handler)
	defer remote.Close()
	endpoint := remote.URL + "/custom/mcp/groups/desk"
	groupRequest(t, web, http.MethodPost, endpoint, nil, http.StatusUnauthorized)
	groupRequest(t, web, http.MethodGet, remote.URL+"/groups/desk", nil, http.StatusNotFound)
	groupRequest(t, web, http.MethodPost, editorURL+"/custom/mcp/groups/desk", nil, http.StatusNotFound)

	authorized := &http.Client{Transport: groupTestBearerTransport{}}
	session := connectGroupClient(t, authorized, endpoint)
	assertGroupTools(t, session, "desk_repeat", "second_echo")
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "desk_repeat", Arguments: map[string]any{"text": "hello"}})
	if err != nil || result.IsError || left.lastTool.Load() != "echo" {
		t.Fatalf("alias call = %v, %v, source call = %v", result, err, left.lastTool.Load())
	}
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "first_status"}); err == nil {
		t.Fatal("group invoked an unselected tool")
	}
	aggregate := connectGroupClient(t, authorized, remote.URL+"/custom/mcp/")
	assertGroupTools(t, aggregate, "first_echo", "first_status", "second_echo")

	edit := url.Values{"csrf": {csrf[1]}, "tool": {"first/status"}}
	groupRequest(t, web, http.MethodPost, editorURL+"/groups/desk", edit, http.StatusSeeOther)
	assertGroupTools(t, session, "first_status")
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "desk_repeat"}); err == nil {
		t.Fatal("removed alias was still callable on the existing client")
	}
	edit.Set("disabled", "1")
	groupRequest(t, web, http.MethodPost, editorURL+"/groups/desk", edit, http.StatusSeeOther)
	groupRequest(t, authorized, http.MethodPost, endpoint, nil, http.StatusNotFound)

	reloaded := loadTestToolGroups(t, server, groupFile)
	if got := reloaded.groups["desk"]; !got.config.Disabled || got.server != nil || got.config.Tools[0].Tool != "status" {
		t.Fatalf("reloaded group = %+v", got)
	}
	edit.Del("disabled")
	groupRequest(t, web, http.MethodPost, editorURL+"/groups/desk", edit, http.StatusSeeOther)
	assertGroupTools(t, session, "first_status")
	groupRequest(t, web, http.MethodPost, editorURL+"/groups/desk/delete", url.Values{"csrf": {csrf[1]}}, http.StatusSeeOther)
	groupRequest(t, authorized, http.MethodPost, endpoint, nil, http.StatusNotFound)
	if len(loadTestToolGroups(t, server, groupFile).groups) != 0 {
		t.Fatal("deleted group reappeared on reload")
	}
	if left.listCalls.Load()+right.listCalls.Load() != 0 {
		t.Fatal("group management repeated upstream tool discovery")
	}
}

func TestToolGroupEditorRejectsForeignHostAndCrossSitePosts(t *testing.T) {
	groups := loadTestToolGroups(t, &Server{}, filepath.Join(t.TempDir(), "groups.json"))
	handler := groups.managerHandler("127.0.0.1:42", "/mcp", nil)
	for _, tt := range []struct {
		name, method, host, origin, body string
	}{
		{"invalid Host", http.MethodGet, "untrusted.example", "", ""},
		{"cross-site POST", http.MethodPost, "127.0.0.1:42", "https://untrusted.example", ""},
		{"missing form token", http.MethodPost, "127.0.0.1:42", "", "name=work"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := "/"
			if tt.method == http.MethodPost {
				path = "/groups"
			}
			req := httptest.NewRequest(tt.method, "http://"+tt.host+path, strings.NewReader(tt.body))
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("response = %d %s, want 403", rec.Code, rec.Body)
			}
		})
	}
}

func TestToolGroupKeepsUnavailableSelectionAcrossStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "groups.json")
	definition := config.ToolGroup{Name: "saved", Tools: []config.GroupTool{{
		ToolSource: config.ToolSource{Upstream: "first+ops", Tool: "echo"}, Alias: "say",
	}}}
	if err := config.SaveToolGroups(path, []config.ToolGroup{definition}); err != nil {
		t.Fatal(err)
	}
	// The replacement happens to have the same aggregate tool name.
	replacement := buildTestServer(t, gatewayConfig(map[string]config.MCPServer{"first": {Command: "first"}}), []upstream.ActiveUpstream{
		{Upstream: &stubUpstream{name: "first"}, Tools: []*mcp.Tool{testTool("ops_echo")}},
	}, testLogger())
	groups := loadTestToolGroups(t, replacement, path)
	session := connectClient(t, &Server{MCP: groups.groups["saved"].server})
	assertGroupTools(t, session)
	if err := groups.save(definition, false); err != nil {
		t.Fatalf("save existing selection: %v", err)
	}
	page := httptest.NewRecorder()
	groups.managerHandler("127.0.0.1:42", "/mcp", nil).ServeHTTP(page,
		httptest.NewRequest(http.MethodGet, "http://127.0.0.1:42/groups/saved", nil))
	if !strings.Contains(page.Body.String(), "Unavailable in this run") || !strings.Contains(page.Body.String(), `value="first%2Bops/echo"`) {
		t.Fatal("editor omitted unavailable tool")
	}
	server := buildTestServer(t, gatewayConfig(map[string]config.MCPServer{"first+ops": {Command: "first"}}), []upstream.ActiveUpstream{
		{Upstream: &stubUpstream{name: "first+ops"}, Tools: []*mcp.Tool{testTool("echo")}},
	}, testLogger())
	reloaded := loadTestToolGroups(t, server, path)
	assertGroupTools(t, connectClient(t, &Server{MCP: reloaded.groups["saved"].server}), "saved_say")
}

func TestToolGroupFailedWriteDoesNotPublish(t *testing.T) {
	server := buildTestServer(t, gatewayConfig(map[string]config.MCPServer{"first": {Command: "first"}}), []upstream.ActiveUpstream{
		{Upstream: &stubUpstream{name: "first"}, Tools: []*mcp.Tool{testTool("echo")}},
	}, testLogger())
	path := filepath.Join(t.TempDir(), "groups.json")
	groups := loadTestToolGroups(t, server, path)
	definition := config.ToolGroup{Name: "work", Tools: []config.GroupTool{{
		ToolSource: config.ToolSource{Upstream: "first", Tool: "echo"},
	}}}
	if err := groups.save(definition, true); err != nil {
		t.Fatal(err)
	}
	// Force an I/O error without depending on filesystem permissions.
	groups.path = filepath.Join(t.TempDir(), "missing-dir", "groups.json")
	definition.Disabled = true
	if err := groups.save(definition, false); err == nil {
		t.Fatal("editing the group succeeded despite failed persistence")
	}
	if err := groups.delete("work"); err == nil {
		t.Fatal("deleting the group succeeded despite failed persistence")
	}
	assertGroupTools(t, connectClient(t, &Server{MCP: groups.groups["work"].server}), "first_echo")
	if got := loadTestToolGroups(t, server, path).groups["work"]; got.config.Disabled || got.server == nil {
		t.Fatal("failed mutations changed the durable group")
	}
}

func TestToolGroupsConcurrentSavesPreserveBothGroups(t *testing.T) {
	server := buildTestServer(t, gatewayConfig(map[string]config.MCPServer{"first": {Command: "first"}}), []upstream.ActiveUpstream{
		{Upstream: &stubUpstream{name: "first"}, Tools: []*mcp.Tool{testTool("echo")}},
	}, testLogger())
	path := filepath.Join(t.TempDir(), "groups.json")
	groups := loadTestToolGroups(t, server, path)
	t.Run("parallel edits", func(t *testing.T) {
		for _, name := range []string{"work", "research"} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				err := groups.save(config.ToolGroup{Name: name, Tools: []config.GroupTool{{
					ToolSource: config.ToolSource{Upstream: "first", Tool: "echo"},
				}}}, true)
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	})
	reloaded := loadTestToolGroups(t, server, path)
	for _, name := range []string{"work", "research"} {
		if groups.groups[name].server == nil || reloaded.groups[name].server == nil {
			t.Fatalf("group %q was lost during concurrent saves", name)
		}
	}
}

func loadTestToolGroups(t *testing.T, server *Server, path string) *ToolGroups {
	t.Helper()
	groups, err := server.LoadToolGroups(path, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	return groups
}

func groupRequest(t *testing.T, client *http.Client, method, address string, form url.Values, status int) (string, http.Header) {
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
	return string(body), res.Header
}

type groupTestBearerTransport struct{}

func (groupTestBearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer test-token")
	return http.DefaultTransport.RoundTrip(req)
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
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
}
