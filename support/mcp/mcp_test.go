package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

func testServer() *Server {
	return &Server{
		Name:         "ferry",
		Title:        "Ferry",
		Version:      "1.0.0",
		Instructions: "Search Ferry before writing a package.",
		Tools: []Tool{
			{
				Name:        "echo",
				Title:       "Echo",
				Description: "Echoes a word.",
				ReadOnly:    true,
				InputSchema: map[string]any{"type": "object", "properties": map[string]any{"word": map[string]any{"type": "string"}}},
				Handler: func(_ context.Context, args json.RawMessage) (Result, error) {
					var in struct {
						Word string `json:"word"`
					}
					if err := DecodeArgs(args, &in); err != nil {
						return Result{}, err
					}
					if in.Word == "" {
						return Result{}, Errorf("word is required")
					}

					return Result{Text: in.Word, Structured: map[string]string{"word": in.Word}}, nil
				},
			},
			{
				Name:    "broken",
				Handler: func(context.Context, json.RawMessage) (Result, error) { return Result{}, errors.New("database down") },
			},
		},
	}
}

func call(t *testing.T, body string) (map[string]any, int) {
	t.Helper()
	out, status := testServer().Handle(context.Background(), []byte(body))
	if out == nil {
		return nil, status
	}

	var decoded map[string]any
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatalf("response isn't JSON: %s", out)
	}

	return decoded, status
}

func TestInitializeNegotiatesTheVersion(t *testing.T) {
	res, status := call(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}

	result := res["result"].(map[string]any)
	if result["protocolVersion"] != "2025-06-18" {
		t.Fatalf("version = %v", result["protocolVersion"])
	}
	if result["serverInfo"].(map[string]any)["name"] != "ferry" || result["instructions"] == nil {
		t.Fatalf("result = %v", result)
	}
	if _, ok := result["capabilities"].(map[string]any)["tools"]; !ok {
		t.Fatal("tools capability missing")
	}

	res, _ = call(t, `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if res["result"].(map[string]any)["protocolVersion"] != Versions[0] {
		t.Fatal("unknown versions should get the newest")
	}
}

func TestNotificationsGetNoBody(t *testing.T) {
	out, status := testServer().Handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	if out != nil || status != http.StatusAccepted {
		t.Fatalf("got %s %d", out, status)
	}
}

func TestToolsList(t *testing.T) {
	res, _ := call(t, `{"jsonrpc":"2.0","id":"a","method":"tools/list"}`)
	if res["id"] != "a" {
		t.Fatalf("id = %v", res["id"])
	}

	tools := res["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("tools = %v", tools)
	}

	echo := tools[0].(map[string]any)
	if echo["name"] != "echo" || echo["title"] != "Echo" || echo["inputSchema"] == nil {
		t.Fatalf("echo = %v", echo)
	}
	if echo["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Fatal("readOnlyHint missing")
	}
	if tools[1].(map[string]any)["inputSchema"] == nil {
		t.Fatal("tools without a schema still need one")
	}
}

func TestToolsCall(t *testing.T) {
	res, _ := call(t, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"word":"ferry"}}}`)
	result := res["result"].(map[string]any)
	content := result["content"].([]any)[0].(map[string]any)
	if content["type"] != "text" || content["text"] != "ferry" || result["isError"] != false {
		t.Fatalf("result = %v", result)
	}
	if result["structuredContent"].(map[string]any)["word"] != "ferry" {
		t.Fatalf("structured = %v", result["structuredContent"])
	}
}

func TestToolErrorsAreResultsTheAgentCanRead(t *testing.T) {
	res, _ := call(t, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"echo","arguments":{}}}`)
	result := res["result"].(map[string]any)
	if result["isError"] != true || result["content"].([]any)[0].(map[string]any)["text"] != "word is required" {
		t.Fatalf("result = %v", result)
	}
	if _, ok := result["structuredContent"]; ok {
		t.Fatal("errors carry no structured content")
	}

	res, _ = call(t, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo","arguments":{"word":7}}}`)
	if res["result"].(map[string]any)["isError"] != true {
		t.Fatal("bad argument types should be tool errors")
	}
}

func TestInternalFailuresDoNotLeakDetails(t *testing.T) {
	res, _ := call(t, `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"broken"}}`)
	rpcErr := res["error"].(map[string]any)
	if rpcErr["code"].(float64) != InternalError || rpcErr["message"] == "database down" {
		t.Fatalf("error = %v", rpcErr)
	}
}

func TestProtocolErrors(t *testing.T) {
	cases := []struct {
		body string
		code float64
	}{
		{`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"nope"}}`, InvalidParams},
		{`{"jsonrpc":"2.0","id":8,"method":"sampling/createMessage"}`, MethodNotFound},
		{`{"jsonrpc":"1.0","id":9,"method":"ping"}`, InvalidRequest},
		{`{not json`, ParseError},
	}
	for _, tc := range cases {
		res, _ := call(t, tc.body)
		if res["error"].(map[string]any)["code"].(float64) != tc.code {
			t.Errorf("%s: got %v", tc.body, res["error"])
		}
	}

	if _, status := testServer().Handle(context.Background(), nil); status != http.StatusBadRequest {
		t.Fatalf("empty body status = %d", status)
	}
}

func TestBatches(t *testing.T) {
	out, status := testServer().Handle(context.Background(), []byte(`[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/initialized"},{"jsonrpc":"2.0","id":2,"method":"tools/list"}]`))
	var answers []map[string]any
	if err := json.Unmarshal(out, &answers); err != nil || status != http.StatusOK || len(answers) != 2 {
		t.Fatalf("got %s %d", out, status)
	}
}
