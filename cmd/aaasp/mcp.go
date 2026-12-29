package main

import (
	"os"

	"github.com/maco144/aaasp-cli/internal/mcp"
	"github.com/maco144/aaasp-cli/internal/output"
)

func cmdMcp(args []string) {
	sub, _ := subcommand(args, "serve")

	switch sub {
	case "serve":
		mcpServe()
	default:
		output.Fatal("unknown subcommand: %s\n\nusage: aaasp mcp serve", sub)
	}
}

// mcpServe runs an MCP (Model Context Protocol) server over stdio, exposing
// the AAASP core loop — dispatch a goal, check a run, list deployments/agents
// — as MCP tools for any MCP client (Claude Desktop, Claude Code, etc.).
func mcpServe() {
	client := newClient()

	server := mcp.NewServer(client, version, os.Stderr)
	if err := server.Serve(os.Stdin, os.Stdout); err != nil {
		output.Fatal("mcp server error: %v", err)
	}
}
