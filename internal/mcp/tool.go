package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/audit"
)

// readTool is the handler of a tool that reads: what run returns is its JSON.
func readTool(run func(ctx context.Context, req mcp.CallToolRequest) (any, error)) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		out, err := run(ctx, req)
		return toolResult(out, err)
	}
}

// writeTool is the handler of a tool that writes. It needs ENABLE_WRITE=true. run
// puts in fields what identifies the change, for the audit log.
func writeTool(log audit.Logger, name, module string, run func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error)) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if err := WriteGuardCheck(); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		fields := map[string]any{}
		out, err := run(ctx, req, fields)
		log.Log(audit.NewEntry(name, module, fields, err))
		return toolResult(out, err)
	}
}

func toolResult(out any, err error) (*mcp.CallToolResult, error) {
	if err != nil {
		text := err.Error()
		var kept *keepsError
		if errors.As(err, &kept) {
			text += "\n" + kept.what + ", to show to the user:\n" + kept.text
		}
		return mcp.NewToolResultError(text), nil
	}
	b, err := json.Marshal(out)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("serialization error: %v", err)), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}

// keepsError has what the user would lose with the error, such as the old text of
// a comment. The audit log does not get it.
type keepsError struct {
	error
	what, text string
}

func (e *keepsError) Unwrap() error { return e.error }

// requireID reads an argument that is a positive whole number.
func requireID(req mcp.CallToolRequest, name string) (int, error) {
	id := mcp.ParseFloat64(req, name, 0)
	if id <= 0 || id != math.Trunc(id) || id > 1<<53 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return int(id), nil
}

// optionalID reads an argument that is a positive number, or 0 when it is not given.
func optionalID(req mcp.CallToolRequest, name string) (int, error) {
	if req.GetArguments()[name] == nil {
		return 0, nil
	}
	return requireID(req, name)
}

// boolArg reads an argument that is true or false, and false when it is not given.
// Anything else is an error: read as false, it could do the opposite of what was
// asked.
func boolArg(req mcp.CallToolRequest, name string) (bool, error) {
	switch v := req.GetArguments()[name].(type) {
	case nil:
		return false, nil
	case bool:
		return v, nil
	case string:
		if b, err := strconv.ParseBool(v); err == nil {
			return b, nil
		}
	}
	return false, fmt.Errorf("%s must be true or false", name)
}

// limitArg reads max_results: normal when it is not given, and at most most.
func limitArg(req mcp.CallToolRequest, normal, most int) int {
	n := mcp.ParseInt(req, "max_results", normal)
	if n <= 0 {
		n = normal
	}
	return min(n, most)
}
