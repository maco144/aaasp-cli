package main

import (
	"fmt"
	"os"

	"github.com/maco144/aaasp-cli/internal/config"
	"github.com/maco144/aaasp-cli/internal/output"
)

// Set at build time via -ldflags "-X main.version=..." (goreleaser, make build).
// Must be a var: -X silently ignores constants, which is how v0.4.0 shipped
// binaries reporting 0.3.0.
var version = "dev"

func main() {
	// Global flags
	var args []string
	for _, a := range os.Args[1:] {
		if a == "--json" {
			output.SetJSON(true)
		} else {
			args = append(args, a)
		}
	}

	if len(args) == 0 {
		printHelp()
		os.Exit(0)
	}

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "register":
		cmdRegister(rest)
	case "whoami":
		cmdWhoami(rest)
	case "deployments", "deployment":
		cmdDeployments(rest)
	case "runs", "run":
		cmdRuns(rest)
	case "credentials", "credential", "creds":
		cmdCredentials(rest)
	case "skills", "skill":
		cmdSkills(rest)
	case "mcp":
		cmdMcp(rest)
	case "version", "--version", "-v":
		fmt.Println(version)
	case "help", "--help", "-h":
		printHelp()
	default:
		output.Error("unknown command: %s", cmd)
		printHelp()
		os.Exit(1)
	}
}

func mustLoadConfig() *config.Config {
	cfg, err := config.Load()
	if err != nil {
		output.Fatal("failed to load config: %v", err)
	}
	if cfg.APIKey == "" {
		output.Fatal("no API key found\n\n  Set AAASP_API_KEY or run: aaasp register")
	}
	return cfg
}

func printHelp() {
	fmt.Print(helpText)
}

// helpText lists every command main dispatches; help_test.go checks that.
const helpText = `aaasp — Agent-as-a-Service Platform CLI

Usage:
  aaasp <command> [subcommand] [flags]

Commands:
  register                     Create a new account
  whoami                       Show current account info

  deployments list             List deployments
  deployments create <agent_def_id>
                                Create a deployment
  deployments show <id>        Show a deployment
  deployments delete <id>      Delete a deployment

  runs list                    List runs
  runs create <deployment_id> [prompt...] [--sync]
                                Trigger a run (--sync waits for the result)
  runs show <id>               Show run details
  runs cancel <id>             Cancel a run

  credentials list             List stored credentials
  credentials add              Add a credential
  credentials delete <id>      Delete a credential

  skills list                  List available skills
  skills show <id>             Show a skill

  mcp serve                    Run an MCP server over stdio (dispatch_run,
                                get_run, list_deployments, list_agents) for
                                MCP clients like Claude Desktop or Claude Code

  version                      Print the CLI version
  help                         Show this help

Flags:
  --json                       Output raw JSON

Environment:
  AAASP_API_KEY                API key (required for most commands)
  AAASP_BASE_URL               Override API base URL (default: https://aaasp.ai)
`
