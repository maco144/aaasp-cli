package main

import (
	"fmt"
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

	output.KV([][2]string{
		{"email", str(account["email"])},
		{"plan", str(account["plan"])},
		{"credits", plainNumber(account["credit_balance"])},
		{"active", fmt.Sprintf("%v", account["active"])},
	})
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
