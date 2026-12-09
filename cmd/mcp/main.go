// Command mcp runs the CRM tools as an MCP server over stdio.
//
//	CX_USER_ID=agent-42 CX_ROLE=agent go run ./cmd/mcp
package main

import (
	"context"
	"fmt"
	"os"

	"cxcopilot/internal/domain"
	"cxcopilot/internal/mcp"
	"cxcopilot/internal/tools"
)

func main() {
	role := tools.Role(os.Getenv("CX_ROLE"))
	if role != tools.RoleSupervisor {
		role = tools.RoleAgent
	}
	user := os.Getenv("CX_USER_ID")
	if user == "" {
		user = "mcp-client"
	}
	s := &mcp.Server{
		Registry: tools.NewDefault(domain.NewSeeded()),
		Caller:   tools.Caller{UserID: user, Role: role},
		Name:     "cx-copilot-tools",
		Version:  "0.1.0",
	}
	if err := s.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mcp server error:", err)
		os.Exit(1)
	}
}
