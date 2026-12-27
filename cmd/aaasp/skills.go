package main

import (
	"fmt"
	"io"
	"os"

	"github.com/maco144/aaasp-cli/internal/api"
	"github.com/maco144/aaasp-cli/internal/output"
)

func cmdSkills(args []string) {
	sub := "list"
	if len(args) > 0 {
		sub = args[0]
		args = args[1:]
	}

	cfg := mustLoadConfig()
	client := api.New(cfg.BaseURL, cfg.APIKey)

	switch sub {
	case "list", "ls":
		skillsList(client)
	case "show", "get":
		if len(args) == 0 {
			output.Fatal("usage: aaasp skills show <id>")
		}
		skillShow(client, args[0])
	default:
		output.Fatal("unknown subcommand: %s", sub)
	}
}

func skillsList(client *api.Client) {
	var result map[string]any
	if err := client.Get("/skills", &result); err != nil {
		output.Fatal("%v", err)
	}
	if output.IsJSON() {
		output.JSON(result)
		return
	}

	renderSkillList(os.Stdout, result)
}

// renderSkillList takes the whole response: the API sends the skills under "data".
func renderSkillList(w io.Writer, result map[string]any) {
	skills, _ := result["data"].([]any)
	if len(skills) == 0 {
		fmt.Fprintln(w, "No skills found.")
		return
	}
	fmt.Fprintf(w, "  %-36s  %-24s  %s\n", "ID", "NAME", "DESCRIPTION")
	fmt.Fprintf(w, "  %-36s  %-24s  %s\n", "---", "----", "-----------")
	for _, s := range skills {
		m, _ := s.(map[string]any)
		desc := str(m["description"])
		if len(desc) > 50 {
			desc = desc[:47] + "..."
		}
		fmt.Fprintf(w, "  %-36s  %-24s  %s\n", str(m["id"]), str(m["display_name"]), desc)
	}
}

func skillShow(client *api.Client, id string) {
	seg, err := api.PathSegment(id)
	if err != nil {
		output.Fatal("%v", err)
	}
	var result map[string]any
	if err := client.Get("/skills/"+seg, &result); err != nil {
		output.Fatal("%v", err)
	}
	if output.IsJSON() {
		output.JSON(result)
		return
	}
	output.KV(skillRows(result))
}

// skillRows takes the whole response: the API sends the skill under "data".
func skillRows(result map[string]any) [][2]string {
	skill, _ := result["data"].(map[string]any)
	return [][2]string{
		{"id", str(skill["id"])},
		{"name", str(skill["display_name"])},
		{"description", str(skill["description"])},
	}
}
