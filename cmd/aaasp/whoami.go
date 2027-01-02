package main

import (
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/maco144/aaasp-cli/internal/output"
)

func cmdWhoami(args []string) {
	subcommand(args, "") // answers help
	client := newClient()

	var account map[string]any
	if err := client.Get("/account", &account); err != nil {
		output.Fatal("%v", err)
	}

	if output.IsJSON() {
		output.JSON(account)
		return
	}

	renderWhoami(os.Stdout, account)
}

// attentionRows are the counts in the account's attention field, the one
// the API docs say to check first, each with the command that lists them.
// A refused key shows as a deployment's readiness_error.
var attentionRows = []struct{ key, label, command string }{
	{"refused_keys", "refused keys", "aaasp deployments list"},
	{"deployments_not_runnable", "deployments not runnable", "aaasp deployments list"},
	{"runs_failed_24h", "runs failed (24h)", "aaasp runs list"},
}

func renderWhoami(w io.Writer, account map[string]any) {
	output.KVTo(w, [][2]string{
		{"email", str(account["email"])},
		{"plan", str(account["plan"])},
		{"credits", plainNumber(account["credit_balance"])},
		{"active", fmt.Sprintf("%v", account["active"])},
	})

	// Servers that predate the field send none: print nothing rather than zeros.
	attention, ok := account["attention"].(map[string]any)
	if !ok {
		return
	}
	fmt.Fprintln(w, "\nAttention (all 0 means nothing to do):")
	rows := make([][2]string, 0, len(attentionRows))
	for _, r := range attentionRows {
		n := plainNumber(attention[r.key])
		if n == "" {
			n = "?"
		}
		rows = append(rows, [2]string{r.label, fmt.Sprintf("%-4s %s", n, r.command)})
	}
	output.KVTo(w, rows)
}

// plainNumber prints a JSON number in full: %v on a float64 gives
// 1.5e+06 for 1500000. A missing number is empty.
func plainNumber(v any) string {
	if v == nil {
		return ""
	}
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprintf("%v", v)
}

func str(v any) string {
	if v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}
