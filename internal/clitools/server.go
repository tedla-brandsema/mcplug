package clitools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/tedla-brandsema/mcplug/internal/clitools/definitions"
	"github.com/tedla-brandsema/mcplug/internal/process"
)

// Run serves the currently published tools and reloads complete revisions.
func Run(ctx context.Context, store *definitions.Store, logger *slog.Logger) error {
	state, err := store.Load()
	if err != nil {
		return fmt.Errorf("load CLI definitions: %w", err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "plug-cli", Version: "1"}, &mcp.ServerOptions{
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{ListChanged: true}},
	})
	replaceTools(server, nil, state.Published, logger)

	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	defer func() {
		cancel()
		<-done
	}()
	go func() {
		defer close(done)
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		readFailed := false
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				next, err := store.Load()
				if err != nil {
					if !readFailed {
						logger.Warn("reload CLI definitions failed", "error", err)
					}
					readFailed = true
					continue
				}
				readFailed = false
				if next.Revision <= state.Revision {
					continue
				}
				replaceTools(server, state.Published, next.Published, logger)
				logger.Info("CLI release activated", "from", state.Revision, "to", next.Revision)
				state = next
			}
		}
	}()
	return server.Run(ctx, &mcp.StdioTransport{})
}

func replaceTools(server *mcp.Server, previous, current map[string]definitions.Tool, logger *slog.Logger) {
	var removed []string
	for name := range previous {
		if _, ok := current[name]; !ok {
			removed = append(removed, name)
		}
	}
	if len(removed) > 0 {
		server.RemoveTools(removed...)
	}
	for _, name := range slices.Sorted(maps.Keys(current)) {
		tool := current[name]
		if reflect.DeepEqual(previous[name], tool) {
			continue
		}
		server.AddTool(&mcp.Tool{Name: name, Description: tool.Description, InputSchema: inputSchema(tool.Inputs)}, toolHandler(tool, logger))
	}
}

func inputSchema(inputs []definitions.Input) map[string]any {
	properties := make(map[string]any, len(inputs))
	required := make([]string, 0, len(inputs))
	for _, input := range inputs {
		property := map[string]string{"type": input.Type}
		if input.Description != "" {
			property["description"] = input.Description
		}
		properties[input.Name] = property
		required = append(required, input.Name)
	}
	return map[string]any{
		"type": "object", "properties": properties, "required": required, "additionalProperties": false,
	}
}

func toolHandler(tool definitions.Tool, logger *slog.Logger) mcp.ToolHandler {
	timeout := tool.TimeoutSeconds
	if timeout == 0 {
		timeout = definitions.DefaultTimeoutSeconds
	}
	limit := tool.MaxOutputBytes
	if limit == 0 {
		limit = definitions.DefaultMaxOutputBytes
	}
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := bindArguments(tool, req.Params.Arguments)
		if err != nil {
			logger.Info("CLI tool call", "tool", tool.Name, "duration_ms", 0, "category", "invalid_arguments")
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
		}
		start := time.Now()
		result, err := process.Run(ctx, tool.Command, args, tool.Cwd, time.Duration(timeout)*time.Second, limit)
		category := "ok"
		switch {
		case result.TimedOut:
			category = "timeout"
		case ctx.Err() != nil:
			category = "canceled"
		case err != nil && result.ExitCode > 0:
			category = "nonzero_exit"
		case err != nil:
			category = "execution_failed"
		}
		logger.Info("CLI tool call", "tool", tool.Name, "duration_ms", time.Since(start).Milliseconds(), "category", category)
		payload, marshalErr := json.Marshal(result)
		if marshalErr != nil {
			return nil, marshalErr
		}
		content := []mcp.Content{&mcp.TextContent{Text: string(payload)}}
		if category == "execution_failed" {
			content = append(content, &mcp.TextContent{Text: "Could not execute the configured command."})
		}
		return &mcp.CallToolResult{Content: content, StructuredContent: result, IsError: err != nil}, nil
	}
}

func bindArguments(tool definitions.Tool, raw json.RawMessage) ([]string, error) {
	values := map[string]any{}
	if len(raw) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&values); err != nil || values == nil {
			return nil, fmt.Errorf("tool arguments must be an object")
		}
	}
	bound := make(map[string]string, len(tool.Inputs))
	for _, input := range tool.Inputs {
		value, exists := values[input.Name]
		if !exists {
			return nil, fmt.Errorf("required input %q is missing", input.Name)
		}
		arg, valid := scalarArgument(value, input.Type)
		if !valid || strings.ContainsRune(arg, 0) {
			return nil, fmt.Errorf("invalid %s input %q", input.Type, input.Name)
		}
		bound[input.Name] = arg
	}
	if len(values) != len(bound) {
		return nil, fmt.Errorf("tool arguments contain undeclared inputs")
	}
	args := make([]string, 0, len(tool.Args))
	for _, arg := range tool.Args {
		if name, ok := definitions.InputReference(arg); ok {
			arg = bound[name]
		}
		args = append(args, arg)
	}
	return args, nil
}

func scalarArgument(value any, kind string) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, kind == "string"
	case bool:
		return fmt.Sprint(v), kind == "boolean"
	case json.Number:
		number := v.String()
		return number, kind == "number" || (kind == "integer" && !strings.ContainsAny(number, ".eE"))
	default:
		return "", false
	}
}
