package gateway

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tedla-brandsema/mcplug/internal/config"
)

// Server wraps the aggregated MCP server. Construct it with BuildServer.
type Server struct {
	MCP *mcp.Server

	implementation mcp.Implementation
	cfg            config.Config
	logger         *slog.Logger
	updateMu       sync.Mutex
	catalog        atomic.Pointer[toolCatalog]
}

type toolCatalog struct {
	revision uint64
	tools    map[config.ToolSource]routedTool
}

func (s *Server) currentCatalog() toolCatalog {
	if catalog := s.catalog.Load(); catalog != nil {
		return *catalog
	}
	return toolCatalog{}
}
