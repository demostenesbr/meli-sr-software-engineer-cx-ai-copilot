// Package mcp implements the subset of the Model Context Protocol needed to
// expose the CRM tools to any MCP client over stdio (newline-delimited JSON-RPC 2.0):
// initialize, ping, tools/list and tools/call.
//
// The confirmation step is intentionally not an MCP tool: a model must not be
// able to approve its own sensitive actions. Humans confirm through the HTTP API.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"

	"cxcopilot/internal/tools"
)

const ProtocolVersion = "2025-03-26"

type Server struct {
	Registry *tools.Registry
	Caller   tools.Caller
	Name     string
	Version  string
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

const (
	codeParse          = -32700
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
)

// Serve reads requests from r until EOF and writes responses to w.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(w)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			if err := enc.Encode(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeParse, "parse error"}}); err != nil {
				return err
			}
			continue
		}
		if len(req.ID) == 0 { // notification: no response
			continue
		}
		if err := enc.Encode(s.handle(ctx, req)); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (s *Server) handle(ctx context.Context, req request) response {
	resp := response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		infos := s.Registry.List()
		list := make([]map[string]any, 0, len(infos))
		for _, t := range infos {
			list = append(list, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema})
		}
		resp.Result = map[string]any{"tools": list}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			resp.Error = &rpcError{codeInvalidParams, "invalid params: name is required"}
			return resp
		}
		resp.Result = s.callTool(ctx, p.Name, p.Arguments)
	default:
		resp.Error = &rpcError{codeMethodNotFound, "method not found: " + req.Method}
	}
	return resp
}

// callTool maps registry outcomes to MCP tool results. Tool-level failures are
// reported with isError=true (so the model can see and recover), not as JSON-RPC errors.
func (s *Server) callTool(ctx context.Context, name string, args json.RawMessage) map[string]any {
	res, err := s.Registry.Call(ctx, s.Caller, name, args)
	if err != nil {
		return toolText(map[string]any{"error": err.Error(), "code": errorCode(err)}, true)
	}
	return toolText(res, false)
}

func toolText(v any, isErr bool) map[string]any {
	b, _ := json.Marshal(v)
	return map[string]any{"content": []map[string]any{{"type": "text", "text": string(b)}}, "isError": isErr}
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, tools.ErrForbidden):
		return "forbidden"
	case errors.Is(err, tools.ErrInvalidArgs):
		return "invalid_args"
	case errors.Is(err, tools.ErrUnknownTool):
		return "unknown_tool"
	default:
		return "error"
	}
}
