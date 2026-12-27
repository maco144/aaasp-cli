package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/maco144/aaasp-cli/internal/api"
	"github.com/maco144/aaasp-cli/internal/output"
)

func cmdRuns(args []string) {
	sub := "list"
	if len(args) > 0 {
		sub = args[0]
		args = args[1:]
	}

	cfg := mustLoadConfig()
	client := api.New(cfg.BaseURL, cfg.APIKey)

	switch sub {
	case "list", "ls":
		runsList(client)
	case "create":
		runCreate(client, args)
	case "show", "get":
		if len(args) == 0 {
			output.Fatal("usage: aaasp runs show <id>")
		}
		runShow(client, args[0])
	case "cancel":
		if len(args) == 0 {
			output.Fatal("usage: aaasp runs cancel <id>")
		}
		runCancel(client, args[0])
	default:
		output.Fatal("unknown subcommand: %s", sub)
	}
}

func runCreate(client *api.Client, args []string) {
	sync := false
	positional := args[:0]
	for _, a := range args {
		if a == "--sync" {
			sync = true
		} else {
			positional = append(positional, a)
		}
	}

	if len(positional) == 0 {
		output.Fatal("usage: aaasp runs create <deployment_id> [prompt...] [--sync]")
	}

	deploymentID := positional[0]
	prompt := strings.Join(positional[1:], " ")

	// --sync is done client-side: create the run (the server answers at once
	// with its ID), then poll it. Asking the server to hold the request open
	// until the run ends hits the HTTP client timeout on long runs, and the
	// run ID is lost with the response.
	body := map[string]any{"deployment_id": deploymentID, "prompt": prompt}

	var result map[string]any
	if err := client.Post("/runs", body, &result); err != nil {
		output.Fatal("%v", err)
	}

	if sync {
		id := str(result["id"])
		if id == "" {
			output.Fatal("server returned no run ID")
		}
		fmt.Fprintf(os.Stderr, "Created run %s, waiting for it to finish...\n", id)
		final, err := waitForRun(client, id, pollInterval, syncMaxWait)
		if err != nil {
			output.Fatal("%v", err)
		}
		if output.IsJSON() {
			output.JSON(final)
			return
		}
		renderRunDetail(os.Stdout, final)
		return
	}

	if output.IsJSON() {
		output.JSON(result)
		return
	}

	fmt.Printf("Created run %s\n", str(result["id"]))
	output.KV([][2]string{
		{"status", str(result["status"])},
		{"deployment", str(result["deployment_id"])},
	})
}

var (
	pollInterval = 2 * time.Second
	syncMaxWait  = 30 * time.Minute
)

const maxPollFailures = 3

// runInProgress reports whether status means the run has not ended yet.
// Any other status, including a missing one, is treated as terminal.
func runInProgress(status string) bool {
	switch status {
	case "created", "queued", "pending", "starting", "running", "in_progress":
		return true
	}
	return false
}

// runEnded reports whether the run has ended. A failed run that the server
// will retry (will_retry true) has not ended. Servers that send no
// will_retry treat failed as the end.
func runEnded(run map[string]any) bool {
	status := str(run["status"])
	if status == "failed" {
		retry, _ := run["will_retry"].(bool)
		return !retry
	}
	return !runInProgress(status)
}

// waitForRun polls GET /runs/{id} until the run has ended (see runEnded)
// or maxWait passes. Every error names the run and how to check it later.
func waitForRun(client *api.Client, id string, interval, maxWait time.Duration) (map[string]any, error) {
	run, err := pollRun(client, id, interval, maxWait)
	if err != nil {
		return nil, fmt.Errorf("%v\nrun %s was created; check it with: aaasp runs show %s", err, id, id)
	}
	return run, nil
}

func pollRun(client *api.Client, id string, interval, maxWait time.Duration) (map[string]any, error) {
	deadline := time.Now().Add(maxWait)
	failures := 0
	for {
		var run map[string]any
		if err := client.Get("/runs/"+id, &run); err != nil {
			// Retry network errors and 5xx a few times; a 4xx will not change.
			var apiErr *api.APIError
			failures++
			if (errors.As(err, &apiErr) && apiErr.Status < 500) || failures >= maxPollFailures || time.Now().Add(interval).After(deadline) {
				return nil, err
			}
			time.Sleep(interval)
			continue
		}
		failures = 0
		if runEnded(run) {
			return run, nil
		}
		if time.Now().Add(interval).After(deadline) {
			return nil, fmt.Errorf("run did not finish within %s (status %s)", maxWait, str(run["status"]))
		}
		time.Sleep(interval)
	}
}

func runsList(client *api.Client) {
	var result map[string]any
	if err := client.Get("/runs", &result); err != nil {
		output.Fatal("%v", err)
	}
	if output.IsJSON() {
		output.JSON(result)
		return
	}

	runs, _ := result["runs"].([]any)
	if len(runs) == 0 {
		fmt.Println("No runs found.")
		return
	}
	fmt.Printf("  %-36s  %-12s  %s\n", "ID", "STATUS", "CREATED")
	fmt.Printf("  %-36s  %-12s  %s\n", "---", "------", "-------")
	for _, r := range runs {
		m, _ := r.(map[string]any)
		fmt.Printf("  %-36s  %-12s  %s\n",
			str(m["id"]),
			str(m["status"]),
			str(m["created_at"]),
		)
	}
}

func runShow(client *api.Client, id string) {
	seg, err := api.PathSegment(id)
	if err != nil {
		output.Fatal("%v", err)
	}
	var result map[string]any
	if err := client.Get("/runs/"+seg, &result); err != nil {
		output.Fatal("%v", err)
	}
	if output.IsJSON() {
		output.JSON(result)
		return
	}
	renderRunDetail(os.Stdout, result)
}

func renderRunDetail(w io.Writer, m map[string]any) {
	pairs := [][2]string{
		{"id", str(m["id"])},
		{"status", str(m["status"])},
		{"deployment", str(m["deployment_id"])},
		{"created", str(m["created_at"])},
	}
	if e := str(m["error"]); e != "" {
		pairs = append(pairs, [2]string{"error", e})
	}
	if r := str(m["result"]); r != "" {
		pairs = append(pairs, [2]string{"result", r})
	}
	output.KVTo(w, pairs)
}

func runCancel(client *api.Client, id string) {
	seg, err := api.PathSegment(id)
	if err != nil {
		output.Fatal("%v", err)
	}
	var result map[string]any
	if err := client.Post("/runs/"+seg+"/cancel", nil, &result); err != nil {
		output.Fatal("%v", err)
	}
	fmt.Printf("Cancelled run %s\n", id)
}
