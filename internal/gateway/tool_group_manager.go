package gateway

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"errors"
	"html/template"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/tedla-brandsema/mcplug/internal/config"
)

//go:embed toolgroups/*
var managerAssets embed.FS

var managerPage = template.Must(template.ParseFS(managerAssets, "toolgroups/index.html"))

// StartManager gives local operators a browser UI on a dedicated loopback
// listener. The MCP listener and its tunnel never serve this handler.
func (g *ToolGroups) StartManager(ctx context.Context, mcpPath string) (string, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	host := listener.Addr().String()
	server := &http.Server{
		Handler:           g.managerHandler(host, mcpPath),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	go func() {
		defer stop()
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			g.logger.Error("serve tool group manager", "error", err)
		}
	}()
	return "http://" + host + "/", nil
}

type groupEditor struct {
	groups   *ToolGroups
	basePath string
	csrf     string
}

func (g *ToolGroups) managerHandler(host, mcpPath string) http.Handler {
	editor := groupEditor{groups: g, basePath: toolGroupsPath(mcpPath), csrf: rand.Text()}
	mux := http.NewServeMux()
	assets := http.FileServerFS(managerAssets)
	mux.Handle("GET /toolgroups/style.css", assets)
	mux.Handle("GET /toolgroups/editor.js", assets)
	mux.HandleFunc("GET /{$}", editor.show)
	mux.HandleFunc("GET /groups/{group}", editor.show)
	mux.HandleFunc("POST /groups", editor.save)
	mux.HandleFunc("POST /groups/{group}", editor.save)
	mux.HandleFunc("POST /groups/{group}/delete", editor.delete)
	handler := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Host != host {
			http.Error(w, "invalid Host", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		handler.ServeHTTP(w, req)
	})
}

func (e groupEditor) show(w http.ResponseWriter, req *http.Request) {
	name := req.PathValue("group")
	if name == "" {
		e.render(w, config.ToolGroup{}, true, req.URL.Query().Get("deleted") == "1", "", http.StatusOK)
		return
	}
	e.groups.mu.RLock()
	group, exists := e.groups.groups[name]
	e.groups.mu.RUnlock()
	if !exists {
		http.NotFound(w, req)
		return
	}
	e.render(w, group.config, false, req.URL.Query().Get("saved") == "1", "", http.StatusOK)
}

func (e groupEditor) save(w http.ResponseWriter, req *http.Request) {
	if !e.checkForm(w, req) {
		return
	}
	name := req.PathValue("group")
	create := name == ""
	if create {
		name = strings.TrimSpace(req.PostForm.Get("name"))
	}
	group := config.ToolGroup{Name: name, Disabled: req.PostForm.Get("disabled") == "1"}
	for _, key := range req.PostForm["tool"] {
		upstreamPart, toolPart, found := strings.Cut(key, "/")
		upstreamName, upstreamErr := url.QueryUnescape(upstreamPart)
		toolName, toolErr := url.QueryUnescape(toolPart)
		if !found || upstreamErr != nil || toolErr != nil {
			http.Error(w, "invalid tool selection", http.StatusBadRequest)
			return
		}
		group.Tools = append(group.Tools, config.GroupTool{
			ToolSource: config.ToolSource{Upstream: upstreamName, Tool: toolName},
			Alias:      strings.TrimSpace(req.PostForm.Get("alias-" + key)),
		})
	}
	if err := e.groups.save(group, create); err != nil {
		message, status := e.mutationError(err)
		e.render(w, group, create, false, message, status)
		return
	}
	http.Redirect(w, req, "/groups/"+group.Name+"?saved=1", http.StatusSeeOther)
}

func (e groupEditor) delete(w http.ResponseWriter, req *http.Request) {
	if !e.checkForm(w, req) {
		return
	}
	if err := e.groups.delete(req.PathValue("group")); err != nil {
		message, status := e.mutationError(err)
		http.Error(w, message, status)
		return
	}
	http.Redirect(w, req, "/?deleted=1", http.StatusSeeOther)
}

func (e groupEditor) checkForm(w http.ResponseWriter, req *http.Request) bool {
	req.Body = http.MaxBytesReader(w, req.Body, 1<<20)
	if err := req.ParseForm(); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "form is too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid form", http.StatusBadRequest)
		}
		return false
	}
	if subtle.ConstantTimeCompare([]byte(req.PostForm.Get("csrf")), []byte(e.csrf)) != 1 {
		http.Error(w, "reload the editor and try again", http.StatusForbidden)
		return false
	}
	return true
}

func (e groupEditor) mutationError(err error) (string, int) {
	var invalid invalidGroupError
	if errors.As(err, &invalid) {
		return invalid.Error(), http.StatusUnprocessableEntity
	}
	e.groups.logger.Error("persist tool group change", "error", err)
	return "Could not save changes to the group file.", http.StatusInternalServerError
}

type toolChoice struct {
	Key         string
	Name        string
	Upstream    string
	Description string
	Available   bool
	Selected    bool
	Alias       string
}

func toolFormKey(source config.ToolSource) string {
	return url.QueryEscape(source.Upstream) + "/" + url.QueryEscape(source.Tool)
}

func (e groupEditor) render(w http.ResponseWriter, current config.ToolGroup, create, changed bool, message string, status int) {
	e.groups.mu.RLock()
	groups := make([]config.ToolGroup, 0, len(e.groups.groups))
	for _, name := range slices.Sorted(maps.Keys(e.groups.groups)) {
		groups = append(groups, e.groups.groups[name].config)
	}
	e.groups.mu.RUnlock()

	selected := make(map[config.ToolSource]string, len(current.Tools))
	for _, tool := range current.Tools {
		selected[tool.ToolSource] = tool.Alias
	}
	tools := make([]toolChoice, 0, len(e.groups.source.tools))
	for source, tool := range e.groups.source.tools {
		alias, checked := selected[source]
		tools = append(tools, toolChoice{
			Key: toolFormKey(source), Name: tool.definition.Name, Upstream: source.Upstream,
			Description: tool.definition.Description, Available: true, Selected: checked, Alias: alias,
		})
		delete(selected, source)
	}
	for source, alias := range selected {
		name, err := source.AggregateName()
		if err != nil {
			name = source.Tool
		}
		tools = append(tools, toolChoice{
			Key: toolFormKey(source), Name: name, Upstream: source.Upstream, Selected: true, Alias: alias,
		})
	}
	slices.SortFunc(tools, func(a, b toolChoice) int {
		if a.Name == b.Name {
			return cmp.Compare(a.Key, b.Key)
		}
		return cmp.Compare(a.Name, b.Name)
	})

	page := struct {
		Groups             []config.ToolGroup
		Current            config.ToolGroup
		Tools              []toolChoice
		Create, Changed    bool
		Action, Path, CSRF string
		Error              string
	}{
		Groups: groups, Current: current, Tools: tools, Create: create,
		Changed: changed, Action: "/groups", Path: e.basePath + current.Name, CSRF: e.csrf, Error: message,
	}
	if !create {
		page.Action += "/" + current.Name
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := managerPage.Execute(w, page); err != nil {
		e.groups.logger.Error("render tool group editor", "error", err)
	}
}
