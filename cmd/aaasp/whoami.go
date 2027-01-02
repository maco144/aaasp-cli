package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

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
	info := [][2]string{
		{"email", str(account["email"])},
		{"plan", str(account["plan"])},
	}
	// An account without a balance gets no credits row rather than an empty one.
	if credits := plain(account["credit_balance"]); credits != "" {
		info = append(info, [2]string{"credits", credits})
	}
	output.KVTo(w, append(info, [2]string{"active", plain(account["active"])}))

	// Servers that predate the field send none: print nothing rather than zeros.
	attention, ok := account["attention"].(map[string]any)
	if !ok {
		return
	}
	fmt.Fprintln(w, "\nAttention (all 0 means nothing to do):")
	counts := make([][2]string, 0, len(attention))
	commands := make([]string, 0, len(attention))
	known := map[string]bool{}
	for _, r := range attentionRows {
		known[r.key] = true
		n := plain(attention[r.key])
		if n == "" {
			n = "?"
		}
		counts = append(counts, [2]string{r.label, n})
		commands = append(commands, r.command)
	}
	// A count this CLI does not know yet still shows, under its API name.
	var extra []string
	for k := range attention {
		if !known[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		counts = append(counts, [2]string{k, plain(attention[k])})
		commands = append(commands, "")
	}
	width := 0
	for _, c := range counts {
		width = max(width, len(c[1]))
	}
	rows := make([][2]string, len(counts))
	for i, c := range counts {
		rows[i] = [2]string{c[0], strings.TrimRight(fmt.Sprintf("%-*s  %s", width, c[1], commands[i]), " ")}
	}
	output.KVTo(w, rows)
}

// plain prints a JSON value, a number in full: %v on a float64 gives
// 1.5e+06 for 1500000. A missing value is empty, not <nil>.
func plain(v any) string {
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
