package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/tedla-brandsema/mcplug/lib/core/config"
	"github.com/tedla-brandsema/mcplug/lib/core/upstream"
)

// routedTool preserves the filtered catalog entry and its upstream route.
type routedTool struct {
	definition *mcp.Tool
	upstream   upstream.Upstream
}

// BuildServer assembles the aggregate from the startup listing. Subsequent
// listings are supplied by the upstream package through UpdateTools.
func BuildServer(cfg config.Config, startup *upstream.StartupResult, logger *slog.Logger) (*Server, error) {
	if logger == nil {
		logger = slog.Default()
	}

	implementation := mcp.Implementation{Name: cfg.Server.Name, Version: cfg.Server.Version}
	server := &Server{
		MCP: mcp.NewServer(&implementation, &mcp.ServerOptions{
			Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{ListChanged: true}},
		}),
		implementation: implementation,
		cfg:            cfg,
		logger:         logger,
	}
	catalog := make(map[config.ToolSource]routedTool)
	for _, active := range startup.ActiveUpstreams {
		if err := server.addSnapshot(catalog, active); err != nil {
			return nil, err
		}
	}
	server.publishCatalog(toolCatalog{}, catalog)
	logger.Info("aggregated upstream tools", "upstreams", len(startup.ActiveUpstreams), "tools", len(catalog))
	return server, nil
}

// UpdateTools accepts a fresh listing from the upstream package.
func (s *Server) UpdateTools(active upstream.ActiveUpstream) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	old := s.currentCatalog()
	next := maps.Clone(old.tools)
	maps.DeleteFunc(next, func(source config.ToolSource, _ routedTool) bool {
		return source.Upstream == active.Upstream.Name()
	})
	if err := s.addSnapshot(next, active); err != nil {
		return err
	}
	if !maps.EqualFunc(old.tools, next, func(a, b routedTool) bool {
		return reflect.DeepEqual(a.definition, b.definition)
	}) {
		s.publishCatalog(old, next)
		s.logger.Info("upstream tool catalog updated", "upstream", active.Upstream.Name(), "from", old.revision, "to", old.revision+1)
	}
	return nil
}

func (s *Server) addSnapshot(catalog map[config.ToolSource]routedTool, active upstream.ActiveUpstream) error {
	name := active.Upstream.Name()
	srvCfg, ok := s.cfg.MCPServers[name]
	if !ok {
		return fmt.Errorf("active upstream %q has no config entry", name)
	}
	prefix, err := config.SanitizeServerName(name)
	if err != nil {
		return fmt.Errorf("upstream %q: %w", name, err)
	}
	for _, tool := range active.Tools {
		if tool == nil {
			return fmt.Errorf("upstream %q listed a null tool", name)
		}
	}
	tools, missing := FilterTools(active.Tools, srvCfg.IncludeTools, srvCfg.ExcludeTools)
	for _, m := range missing {
		s.logger.Warn("includeTools names a tool the upstream did not report", "upstream", name, "tool", m)
	}
	names := make(map[string]string, len(catalog)+len(tools))
	for source, tool := range catalog {
		names[tool.definition.Name] = source.Upstream
	}
	for _, tool := range tools {
		exposed := prefix + "_" + tool.Name
		if existing, ok := names[exposed]; ok {
			return fmt.Errorf("exposed tool name %q from upstream %q collides with upstream %q", exposed, name, existing)
		}
		clone, err := cloneTool(tool)
		if err != nil {
			return fmt.Errorf("clone tool %q from upstream %q: %w", tool.Name, name, err)
		}
		if !objectSchema(clone.InputSchema) || (clone.OutputSchema != nil && !objectSchema(clone.OutputSchema)) {
			return fmt.Errorf("tool %q from upstream %q requires object schemas", tool.Name, name)
		}
		clone.Name = exposed
		names[exposed] = name
		catalog[config.ToolSource{Upstream: name, Tool: tool.Name}] = routedTool{definition: clone, upstream: active.Upstream}
	}
	return nil
}

func objectSchema(schema any) bool {
	object, ok := schema.(map[string]any)
	kind, _ := object["type"].(string)
	return ok && kind == "object"
}

func (s *Server) publishCatalog(old toolCatalog, next map[config.ToolSource]routedTool) {
	var removed []string
	for source, tool := range old.tools {
		if _, ok := next[source]; !ok {
			removed = append(removed, tool.definition.Name)
		}
	}
	if len(removed) > 0 {
		s.MCP.RemoveTools(removed...)
	}
	for source, tool := range next {
		if reflect.DeepEqual(old.tools[source].definition, tool.definition) {
			continue
		}
		s.MCP.AddTool(tool.definition, proxyHandler(s.logger, tool.upstream, source.Tool))
	}
	s.catalog.Store(&toolCatalog{revision: old.revision + 1, tools: next})
}

// cloneTool deep-copies a tool definition via JSON so renaming the clone can
// never mutate or alias upstream-owned schemas, slices, or maps.
func cloneTool(tool *mcp.Tool) (*mcp.Tool, error) {
	data, err := json.Marshal(tool)
	if err != nil {
		return nil, err
	}
	var clone mcp.Tool
	if err := json.Unmarshal(data, &clone); err != nil {
		return nil, err
	}
	return &clone, nil
}

// proxyHandler forwards a tool call to its upstream. Per the upstream
// CallTool contract, expected upstream failures arrive as tool-error results
// and pass through; a Go error from the upstream is a gateway invariant
// violation and surfaces as a protocol error. A malformed client argument
// payload is also a protocol error.
func proxyHandler(logger *slog.Logger, ups upstream.Upstream, tool string) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args map[string]any
		if raw := req.Params.Arguments; len(raw) > 0 {
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if err := decoder.Decode(&args); err != nil {
				return nil, fmt.Errorf("malformed tool arguments: %w", err)
			}
		}

		start := time.Now()
		result, err := ups.CallTool(ctx, tool, args)
		elapsed := time.Since(start)

		category := "ok"
		switch {
		case err != nil:
			category = "internal_error"
		case result.IsError:
			category = "tool_error"
		}

		logger.Info("proxied tool call",
			"upstream", ups.Name(),
			"tool", tool,
			"duration_ms", elapsed.Milliseconds(),
			"category", category,
		)

		if err != nil {
			return nil, fmt.Errorf("upstream %q: %w", ups.Name(), err)
		}
		return result, nil
	}
}
