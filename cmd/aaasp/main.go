package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/maco144/aaasp-cli/internal/api"
	"github.com/maco144/aaasp-cli/internal/config"
	"github.com/maco144/aaasp-cli/internal/output"
)

// Set at build time via -ldflags "-X main.version=..." (goreleaser, make build).
// Must be a var: -X silently ignores constants, which is how v0.4.0 shipped
// binaries reporting 0.3.0.
var version = "dev"

func main() {
	version = resolveVersion(version, debug.ReadBuildInfo)
	args := globalFlags(os.Args[1:])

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

// resolveVersion keeps a version set by -ldflags. A binary built by
// "go install module@version" has none, so it falls back to the module
// version in the build info.
func resolveVersion(v string, readInfo func() (*debug.BuildInfo, bool)) string {
	if v != "dev" {
		return v
	}
	if info, ok := readInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return v
}

// globalFlags takes --json out of args and turns it on. It stops right
// after "runs create", so that runCreate alone decides which words are its
// flags and which are the prompt.
func globalFlags(args []string) []string {
	var out []string
	for i, a := range args {
		if len(out) == 2 && (out[0] == "runs" || out[0] == "run") && out[1] == "create" {
			return append(out, args[i:]...)
		}
		if a == "--json" {
			output.SetJSON(true)
			continue
		}
		out = append(out, a)
	}
	return out
}

// subcommand splits off the subcommand, def when there is none. Help is
// answered here, before any key is needed.
func subcommand(args []string, def string) (string, []string) {
	if len(args) == 0 {
		return def, nil
	}
	switch args[0] {
	case "help", "--help", "-h":
		printHelp()
		os.Exit(0)
	}
	return args[0], args[1:]
}

// newClient needs an API key, so commands call it only once they know
// they will make a request.
func newClient() *api.Client {
	cfg := mustLoadConfig()
	return api.New(cfg.BaseURL, cfg.APIKey)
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
  register                     Create a new account (reads the password from
                                stdin when it is not a terminal)
  whoami                       Show account info and what needs attention
                                (refused keys, deployments not runnable,
                                runs failed in 24h)

  deployments list             List deployments
  deployments create <agent_def_id>
                                Create a deployment
  deployments show <id>        Show a deployment
  deployments delete <id>      Delete a deployment

  runs list                    List runs
  runs create <deployment_id> [--sync] [prompt...]
                                Trigger a run (--sync waits for the result).
                                Flags after the first prompt word or after --
                                are part of the prompt.
  runs show <id>               Show run details
  runs cancel <id>             Cancel a run

  credentials list             List stored credentials
  credentials add              Add a credential (reads the key from stdin
                                when it is not a terminal)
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
