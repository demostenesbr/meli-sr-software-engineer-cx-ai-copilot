package main

import (
	"log/slog"
	"os"

	"cxcopilot/internal/domain"
	"cxcopilot/internal/mcp"
	"cxcopilot/internal/tools"
)

func main() {
	user := os.Getenv("MCP_USER_ID")
	if user == "" {
		user = "local-agent"
	}
	s := mcp.Server{Registry: tools.NewRegistry(domain.NewStore(), nil), Caller: tools.Caller{UserID: user, Role: os.Getenv("MCP_ROLE")}}
	if err := s.Serve(os.Stdin, os.Stdout); err != nil {
		slog.Error("mcp", "error", err)
		os.Exit(1)
	}
}
