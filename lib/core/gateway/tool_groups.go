package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tedla-brandsema/mcplug/lib/core/config"
)

type publishedGroup struct {
	config   config.ToolGroup
	server   *mcp.Server
	revision uint64
}

// ToolGroups serves curated views of the current filtered catalog.
// A mutation persists the new definitions before publishing them to MCP callers.
type ToolGroups struct {
	source *Server
	path   string
	logger *slog.Logger

	mu     sync.RWMutex
	groups map[string]publishedGroup
}

func (s *Server) LoadToolGroups(path string, logger *slog.Logger) (*ToolGroups, error) {
	if logger == nil {
		logger = slog.Default()
	}
	definitions, err := config.LoadToolGroups(path)
	if err != nil {
		return nil, fmt.Errorf("load tool groups: %w", err)
	}

	g := &ToolGroups{source: s, path: path, logger: logger, groups: make(map[string]publishedGroup, len(definitions))}
	catalog := s.currentCatalog()
	for _, definition := range definitions {
		g.groups[definition.Name] = g.buildGroup(definition, catalog)
	}
	return g, nil
}

func (g *ToolGroups) buildGroup(definition config.ToolGroup, catalog toolCatalog) publishedGroup {
	group := publishedGroup{config: definition, revision: catalog.revision}
	if definition.Disabled {
		return group
	}

	impl := g.source.implementation
	impl.Name += "/" + definition.Name
	group.server = mcp.NewServer(&impl, &mcp.ServerOptions{Capabilities: &mcp.ServerCapabilities{
		Tools: &mcp.ToolCapabilities{},
	}})
	for _, member := range definition.Tools {
		source, ok := catalog.tools[member.ToolSource]
		if !ok {
			g.logger.Warn("group tool unavailable", "group", definition.Name, "upstream", member.Upstream, "tool", member.Tool)
			continue
		}
		tool := *source.definition
		tool.Name = member.ExposedName(definition.Name, tool.Name)
		group.server.AddTool(&tool, proxyHandler(g.logger, source.upstream, member.Tool))
	}
	return group
}

type invalidGroupError struct{ error }

func (g *ToolGroups) save(definition config.ToolGroup, create bool) error {
	if err := definition.Validate(); err != nil {
		return invalidGroupError{err}
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	current, exists := g.groups[definition.Name]
	switch {
	case create && exists:
		return invalidGroupError{errors.New("a group with this name already exists")}
	case !create && !exists:
		return invalidGroupError{errors.New("this group no longer exists")}
	}

	catalog := g.source.currentCatalog()
	for _, member := range definition.Tools {
		if _, ok := catalog.tools[member.ToolSource]; ok {
			continue
		}
		if slices.ContainsFunc(current.config.Tools, func(t config.GroupTool) bool { return t.ToolSource == member.ToolSource }) {
			continue
		}
		return invalidGroupError{fmt.Errorf("tool %q from %q is unavailable in the current catalog", member.Tool, member.Upstream)}
	}

	next := maps.Clone(g.groups)
	next[definition.Name] = g.buildGroup(definition, catalog)
	if err := g.publish(next); err != nil {
		return err
	}
	g.logger.Info("tool group saved", "group", definition.Name,
		"from", groupState(current), "to", groupState(next[definition.Name]), "tools", len(definition.Tools))
	return nil
}

func (g *ToolGroups) delete(name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	current, ok := g.groups[name]
	if !ok {
		return invalidGroupError{errors.New("this group no longer exists")}
	}
	next := maps.Clone(g.groups)
	delete(next, name)
	if err := g.publish(next); err != nil {
		return err
	}
	g.logger.Info("tool group deleted", "group", name, "from", groupState(current), "to", "absent")
	return nil
}

// publish is called with the write lock held.
func (g *ToolGroups) publish(next map[string]publishedGroup) error {
	definitions := make([]config.ToolGroup, 0, len(next))
	for _, name := range slices.Sorted(maps.Keys(next)) {
		definitions = append(definitions, next[name].config)
	}
	if err := config.SaveToolGroups(g.path, definitions); err != nil {
		return fmt.Errorf("write tool groups: %w", err)
	}
	g.groups = next
	return nil
}

func groupState(group publishedGroup) string {
	switch {
	case group.config.Name == "":
		return "absent"
	case group.config.Disabled:
		return "disabled"
	default:
		return "enabled"
	}
}

func toolGroupsPath(mcpPath string) string {
	if mcpPath == "" {
		mcpPath = "/mcp"
	}
	return strings.TrimRight(mcpPath, "/") + "/groups/"
}

// GroupsUsing returns the names of saved groups that reference this source.
func (g *ToolGroups) GroupsUsing(source config.ToolSource) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	var names []string
	for name, group := range g.groups {
		if slices.ContainsFunc(group.config.Tools, func(tool config.GroupTool) bool { return tool.ToolSource == source }) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func (g *ToolGroups) currentGroup(name string) publishedGroup {
	g.mu.RLock()
	group := g.groups[name]
	g.mu.RUnlock()
	if group.server == nil || group.revision == g.source.currentCatalog().revision {
		return group
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	group = g.groups[name]
	catalog := g.source.currentCatalog()
	if group.server != nil && group.revision != catalog.revision {
		group = g.buildGroup(group.config, catalog)
		g.groups[name] = group
	}
	return group
}

type groupServerKey struct{}

func (g *ToolGroups) httpHandler(tunneled bool) http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(req *http.Request) *mcp.Server {
		return req.Context().Value(groupServerKey{}).(*mcp.Server)
	}, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		DisableLocalhostProtection: tunneled,
	})
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		group := g.currentGroup(req.PathValue("group"))
		if group.server == nil {
			http.NotFound(w, req)
			return
		}
		// In-flight requests keep their original group, while each new request
		// resolves the latest published definition.
		ctx := context.WithValue(req.Context(), groupServerKey{}, group.server)
		handler.ServeHTTP(w, req.WithContext(ctx))
	})
}
