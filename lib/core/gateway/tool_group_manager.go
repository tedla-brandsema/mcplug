package gateway

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/tedla-brandsema/mcplug/lib/core/adminui"
	"github.com/tedla-brandsema/mcplug/lib/core/config"
)

// StartManager gives local operators a browser UI on a dedicated loopback
// listener. The MCP listener and its tunnel never serve this handler.
func (g *ToolGroups) StartManager(ctx context.Context, mcpPath string, cliEditor, frontend http.Handler) (string, error) {
	return adminui.Start(ctx, g.logger, func(host string) http.Handler {
		return g.managerHandler(host, mcpPath, cliEditor, frontend)
	})
}

type groupEditor struct {
	groups   *ToolGroups
	basePath string
	form     adminui.Form
}

func (g *ToolGroups) managerHandler(host, mcpPath string, cliEditor, frontend http.Handler) http.Handler {
	editor := groupEditor{groups: g, basePath: toolGroupsPath(mcpPath), form: adminui.NewForm()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/groups", editor.show)
	mux.HandleFunc("GET /api/groups/{group}", editor.show)
	mux.HandleFunc("POST /api/groups", editor.save)
	mux.HandleFunc("POST /api/groups/{group}", editor.save)
	mux.HandleFunc("POST /api/groups/{group}/delete", editor.delete)
	if cliEditor != nil {
		mux.Handle("/api/cli-tools/", cliEditor)
	}
	if frontend != nil {
		mux.Handle("/", frontend)
	}
	return adminui.Protect(host, mux)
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
	if !e.form.Parse(w, req) {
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
	http.Redirect(w, req, "/api/groups/"+group.Name+"?saved=1", http.StatusSeeOther)
}

func (e groupEditor) delete(w http.ResponseWriter, req *http.Request) {
	if !e.form.Parse(w, req) {
		return
	}
	if err := e.groups.delete(req.PathValue("group")); err != nil {
		message, status := e.mutationError(err)
		http.Error(w, message, status)
		return
	}
	http.Redirect(w, req, "/api/groups?deleted=1", http.StatusSeeOther)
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
	Key         string `json:"key"`
	Name        string `json:"name"`
	Upstream    string `json:"upstream"`
	Description string `json:"description"`
	Available   bool   `json:"available"`
	Selected    bool   `json:"selected"`
	Alias       string `json:"alias"`
}

type groupPage struct {
	Groups  []config.ToolGroup `json:"groups"`
	Current config.ToolGroup   `json:"current"`
	Tools   []toolChoice       `json:"tools"`
	Create  bool               `json:"create"`
	Changed bool               `json:"changed"`
	Path    string             `json:"path"`
	CSRF    string             `json:"csrf"`
	Error   string             `json:"error,omitempty"`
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
	catalog := e.groups.source.currentCatalog()
	tools := make([]toolChoice, 0, len(catalog.tools))
	for source, tool := range catalog.tools {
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

	adminui.WriteJSON(w, e.groups.logger, status, groupPage{
		Groups: groups, Current: current, Tools: tools, Create: create,
		Changed: changed, Path: e.basePath + current.Name, CSRF: e.form.Token, Error: message,
	})
}
