package mcp

import (
	"bufio"
	"encoding/json"
	"io"

	"cxcopilot/internal/tools"
)

type Server struct {
	Registry *tools.Registry
	Caller   tools.Caller
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func response(id json.RawMessage, result any, err *rpcError) any {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	if err != nil {
		return map[string]any{"jsonrpc": "2.0", "id": id, "error": err}
	}
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

func (s *Server) Handle(line []byte) any {
	var req request
	if !json.Valid(line) {
		return response(nil, nil, &rpcError{-32700, "Parse error"})
	}
	if err := json.Unmarshal(line, &req); err != nil || req.JSONRPC != "2.0" || req.Method == "" {
		return response(nil, nil, &rpcError{-32600, "Invalid Request"})
	}
	if len(req.ID) == 0 {
		return nil
	}
	switch req.Method {
	case "initialize":
		return response(req.ID, map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "cx-copilot", "version": "0.1.0"}}, nil)
	case "ping":
		return response(req.ID, map[string]any{}, nil)
	case "tools/list":
		return response(req.ID, map[string]any{"tools": s.Registry.List()}, nil)
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" || len(params.Arguments) == 0 {
			return response(req.ID, nil, &rpcError{-32602, "Invalid params"})
		}
		result, err := s.Registry.Call(s.Caller, params.Name, params.Arguments)
		if err != nil {
			return response(req.ID, map[string]any{"content": []any{map[string]string{"type": "text", "text": err.Error()}}, "isError": true}, nil)
		}
		data, _ := json.Marshal(result)
		return response(req.ID, map[string]any{"content": []any{map[string]string{"type": "text", "text": string(data)}}, "isError": false}, nil)
	default:
		return response(req.ID, nil, &rpcError{-32601, "Method not found"})
	}
}

func (s *Server) Serve(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	enc := json.NewEncoder(out)
	for scanner.Scan() {
		if result := s.Handle(scanner.Bytes()); result != nil {
			if err := enc.Encode(result); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}
