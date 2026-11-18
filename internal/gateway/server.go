package gateway

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tedla-brandsema/mcplug/internal/config"
)

// Server wraps the aggregated MCP server. Construct it with BuildServer.
type Server struct {
	MCP *mcp.Server

	implementation mcp.Implementation
	tools          map[config.ToolSource]routedTool
}
