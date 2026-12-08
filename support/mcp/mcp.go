// Package mcp is a small, stateless Model Context Protocol server over
// Streamable HTTP: each POST carries a JSON-RPC message and gets a JSON
// answer. It needs no sessions because every tool is a plain lookup, which
// keeps it easy to run behind any load balancer. Standard library only.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
)

// Protocol versions this server speaks, newest first.
var Versions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// JSON-RPC error codes.
const (
	ParseError     = -32700
	InvalidRequest = -32600
	MethodNotFound = -32601
	InvalidParams  = -32602
	InternalError  = -32603
)

// Server describes the server and its tools.
type Server struct {
	Name         string
	Title        string
	Version      string
	Instructions string
	Tools        []Tool
}

// Tool is one tool an agent can call. Handler receives the call's arguments
// and returns what the agent reads.
type Tool struct {
	Name         string
	Title        string
	Description  string
	InputSchema  map[string]any
	OutputSchema map[string]any
	ReadOnly     bool
	Idempotent   bool
	Handler      func(ctx context.Context, args json.RawMessage) (Result, error)
}

// Result is a tool's answer: Text for the model to read, and Structured for
// clients that use the tool's output schema.
type Result struct {
	Text       string
	Structured any
	IsError    bool
}

// ToolError is an error the agent should see and can act on, such as a
// package that isn't listed. Other errors are reported as internal errors.
type ToolError struct{ Message string }

func (e *ToolError) Error() string { return e.Message }

// Errorf returns a ToolError.
func Errorf(format string, args ...any) error {
	return &ToolError{Message: fmt.Sprintf(format, args...)}
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Handle answers one HTTP request body. It returns the body to send (nil
// for none) and the HTTP status.
func (s *Server) Handle(ctx context.Context, body []byte) ([]byte, int) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return encode(errorResponse(nil, ParseError, "the request body is empty")), http.StatusBadRequest
	}

	if body[0] == '[' {
		var batch []json.RawMessage
		if err := json.Unmarshal(body, &batch); err != nil || len(batch) == 0 {
			return encode(errorResponse(nil, ParseError, "the request body isn't valid JSON-RPC")), http.StatusBadRequest
		}

		var answers []response
		for _, raw := range batch {
			if answer, ok := s.handleMessage(ctx, raw); ok {
				answers = append(answers, answer)
			}
		}
		if len(answers) == 0 {
			return nil, http.StatusAccepted
		}

		return encode(answers), http.StatusOK
	}

	answer, ok := s.handleMessage(ctx, body)
	if !ok {
		return nil, http.StatusAccepted
	}

	return encode(answer), http.StatusOK
}

// handleMessage answers one message. Notifications and responses from the
// client get no answer, so ok is false for them.
func (s *Server) handleMessage(ctx context.Context, raw json.RawMessage) (response, bool) {
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		return errorResponse(nil, ParseError, "the message isn't valid JSON"), true
	}

	isNotification := len(req.ID) == 0 || string(req.ID) == "null"
	if req.Method == "" {
		if isNotification {
			return response{}, false
		}

		return errorResponse(req.ID, InvalidRequest, "the message has no method"), true
	}
	if req.JSONRPC != "2.0" {
		if isNotification {
			return response{}, false
		}

		return errorResponse(req.ID, InvalidRequest, `jsonrpc must be "2.0"`), true
	}
	if isNotification {
		return response{}, false
	}

	result, rpcErr := s.dispatch(ctx, req)
	if rpcErr != nil {
		return response{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}, true
	}

	return response{JSONRPC: "2.0", ID: req.ID, Result: result}, true
}

func (s *Server) dispatch(ctx context.Context, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return s.initialize(req.Params), nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.toolList()}, nil
	case "tools/call":
		return s.callTool(ctx, req.Params)
	case "resources/list":
		return map[string]any{"resources": []any{}}, nil
	case "resources/templates/list":
		return map[string]any{"resourceTemplates": []any{}}, nil
	case "prompts/list":
		return map[string]any{"prompts": []any{}}, nil
	default:
		return nil, &rpcError{Code: MethodNotFound, Message: "unknown method " + req.Method}
	}
}

func (s *Server) initialize(params json.RawMessage) map[string]any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &p)

	version := Versions[0]
	if slices.Contains(Versions, p.ProtocolVersion) {
		version = p.ProtocolVersion
	}

	info := map[string]any{"name": s.Name, "version": s.Version}
	if s.Title != "" {
		info["title"] = s.Title
	}

	result := map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      info,
	}
	if s.Instructions != "" {
		result["instructions"] = s.Instructions
	}

	return result
}

func (s *Server) toolList() []map[string]any {
	tools := make([]map[string]any, 0, len(s.Tools))
	for _, t := range s.Tools {
		schema := t.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}

		tool := map[string]any{
			"name":        t.Name,
			"description": t.Description,
			"inputSchema": schema,
			"annotations": map[string]any{
				"title":           cmpOr(t.Title, t.Name),
				"readOnlyHint":    t.ReadOnly,
				"destructiveHint": false,
				"idempotentHint":  t.Idempotent,
				"openWorldHint":   false,
			},
		}
		if t.Title != "" {
			tool["title"] = t.Title
		}
		if t.OutputSchema != nil {
			tool["outputSchema"] = t.OutputSchema
		}
		tools = append(tools, tool)
	}

	return tools
}

func (s *Server) callTool(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &rpcError{Code: InvalidParams, Message: "tools/call needs a tool name"}
	}

	i := slices.IndexFunc(s.Tools, func(t Tool) bool { return t.Name == p.Name })
	if i < 0 {
		return nil, &rpcError{Code: InvalidParams, Message: "unknown tool " + p.Name}
	}

	args := p.Arguments
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}

	result, err := s.Tools[i].Handler(ctx, args)
	if err != nil {
		var toolErr *ToolError
		if !errors.As(err, &toolErr) {
			return nil, &rpcError{Code: InternalError, Message: "the tool failed; try again shortly"}
		}
		result = Result{Text: toolErr.Message, IsError: true}
	}

	out := map[string]any{
		"content": []map[string]any{{"type": "text", "text": result.Text}},
		"isError": result.IsError,
	}
	if result.Structured != nil && !result.IsError {
		out["structuredContent"] = result.Structured
	}

	return out, nil
}

// DecodeArgs reads a tool's arguments into dst, turning malformed input into
// an error the agent can see.
func DecodeArgs(args json.RawMessage, dst any) error {
	if err := json.Unmarshal(args, dst); err != nil {
		return Errorf("the arguments don't match the tool's input schema: %v", err)
	}

	return nil
}

func errorResponse(id json.RawMessage, code int, message string) response {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}

	return response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message}}
}

func encode(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"could not encode the response"}}`)
	}

	return b
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}

	return b
}
