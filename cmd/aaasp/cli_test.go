package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseRunCreate(t *testing.T) {
	tests := []struct {
		args []string
		want runCreateArgs
	}{
		{[]string{"dep", "hello", "world"}, runCreateArgs{deploymentID: "dep", prompt: "hello world"}},
		{[]string{"--sync", "dep", "hi"}, runCreateArgs{deploymentID: "dep", prompt: "hi", sync: true}},
		{[]string{"dep", "--sync", "--json", "hi"}, runCreateArgs{deploymentID: "dep", prompt: "hi", sync: true, jsonOut: true}},
		{[]string{"dep", "explain", "--json", "and", "--sync"}, runCreateArgs{deploymentID: "dep", prompt: "explain --json and --sync", flagInPrompt: "--json"}},
		{[]string{"dep", "--", "--sync", "is", "a", "flag"}, runCreateArgs{deploymentID: "dep", prompt: "--sync is a flag"}},
		{[]string{"dep", "say", "--", "this"}, runCreateArgs{deploymentID: "dep", prompt: "say -- this"}},
		{[]string{"dep", "-n", "is", "prompt"}, runCreateArgs{deploymentID: "dep", prompt: "-n is prompt"}},
		{[]string{"--help"}, runCreateArgs{help: true}},
		{[]string{"-h", "dep"}, runCreateArgs{help: true}},
	}
	for _, tt := range tests {
		got, err := parseRunCreate(tt.args)
		if err != nil || got != tt.want {
			t.Errorf("parseRunCreate(%q) = %+v, %v; want %+v", tt.args, got, err, tt.want)
		}
	}
	for _, args := range [][]string{{"--sync"}, {"-s", "dep"}, {}} {
		if _, err := parseRunCreate(args); err == nil {
			t.Errorf("parseRunCreate(%q): want an error", args)
		}
	}
}

func TestGlobalFlagsLeaveThePromptAlone(t *testing.T) {
	got := globalFlags([]string{"--json", "runs", "create", "dep", "say", "--json"})
	want := []string{"runs", "create", "dep", "say", "--json"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got %q, want %q", got, want)
	}
	got = globalFlags([]string{"runs", "list", "--json"})
	if strings.Join(got, " ") != "runs list" {
		t.Errorf("got %q", got)
	}
}

func TestResolveVersion(t *testing.T) {
	info := func(v string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Main: debug.Module{Version: v}}, true
		}
	}
	none := func() (*debug.BuildInfo, bool) { return nil, false }
	for _, tt := range []struct {
		v    string
		read func() (*debug.BuildInfo, bool)
		want string
	}{
		{"v0.5.2", info("v0.6.0"), "v0.5.2"},
		{"dev", info("v0.6.0"), "v0.6.0"},
		{"dev", info("(devel)"), "dev"},
		{"dev", none, "dev"},
	} {
		if got := resolveVersion(tt.v, tt.read); got != tt.want {
			t.Errorf("resolveVersion(%q) = %q, want %q", tt.v, got, tt.want)
		}
	}
}

func TestReadSecretFromPipe(t *testing.T) {
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	defer pw.Close()
	fd := int(pr.Fd())

	r := bufio.NewReader(strings.NewReader("openai\nmy-key\nsk-secret\r\n"))
	_, _ = r.ReadString('\n')
	_, _ = r.ReadString('\n')
	if got, err := readSecret(r, fd); err != nil || got != "sk-secret" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := readSecret(bufio.NewReader(strings.NewReader("")), fd); err == nil {
		t.Error("empty input: want an error")
	}
	if got, _ := readSecret(bufio.NewReader(strings.NewReader("no-newline")), fd); got != "no-newline" {
		t.Errorf("last line without newline: got %q", got)
	}
}

func TestPlainNumber(t *testing.T) {
	var m map[string]any
	if err := json.Unmarshal([]byte(`{"a":1500000,"b":12345678901.5,"c":0}`), &m); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"a": "1500000", "b": "12345678901.5", "c": "0"} {
		if got := plainNumber(m[k]); got != want {
			t.Errorf("%s: got %q, want %q", k, got, want)
		}
	}
	if got := plainNumber(nil); got != "" {
		t.Errorf("nil: got %q", got)
	}
}

// cli runs the binary with the given API key (none if empty) and an empty HOME.
func cli(t *testing.T, bin, key, baseURL, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = []string{"HOME=" + t.TempDir(), "AAASP_API_KEY=" + key, "AAASP_BASE_URL=" + baseURL}
	cmd.Stdin = strings.NewReader(stdin)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return o.String(), e.String(), code
}

func TestHelpAndUnknownSubcommandsNeedNoKey(t *testing.T) {
	bin := buildCLI(t)
	for _, args := range [][]string{{"runs", "help"}, {"credentials", "--help"}, {"skills", "-h"}, {"mcp", "help"},
		{"whoami", "--help"}, {"register", "-h"}, {"runs", "create", "--help"}} {
		out, errOut, code := cli(t, bin, "", "", "", args...)
		if code != 0 || out != helpText {
			t.Errorf("%q: exit %d, stderr %q", args, code, errOut)
		}
	}
	for _, args := range [][]string{{"runs", "bogus"}, {"deployments", "bogus"}, {"runs", "create"}, {"runs", "create", "-s", "dep"}} {
		_, errOut, code := cli(t, bin, "", "", "", args...)
		if code == 0 || strings.Contains(errOut, "API key") {
			t.Errorf("%q: exit %d, stderr %q", args, code, errOut)
		}
	}
}

// fakeServer answers every request with reply. The returned func gives
// the body of the last POST.
func fakeServer(t *testing.T, reply string) (*httptest.Server, func() map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var last map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			last = body
			mu.Unlock()
		}
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return srv, func() map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return last
	}
}

func TestRunsCreateSendsEveryPromptWord(t *testing.T) {
	bin := buildCLI(t)
	srv, body := fakeServer(t, `{"id":"run-1","status":"queued"}`)
	out, errOut, code := cli(t, bin, "test-key", srv.URL, "", "runs", "create", "dep-1", "explain", "--json", "and", "--sync")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if p := body()["prompt"]; p != "explain --json and --sync" {
		t.Errorf("prompt sent: %q", p)
	}
	if !strings.Contains(errOut, "note: --json after the prompt") {
		t.Errorf("no note about the flag in the prompt: %q", errOut)
	}
	if !strings.HasPrefix(out, "Created run run-1") {
		t.Errorf("want plain output, no waiting; got %q", out)
	}
}

func TestCredentialsAddReadsPipedKey(t *testing.T) {
	bin := buildCLI(t)
	srv, body := fakeServer(t, `{"id":"cred-1"}`)
	_, errOut, code := cli(t, bin, "test-key", srv.URL, "openai\n\nsk-piped\n", "credentials", "add")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if got := body(); got["provider"] != "openai" || got["encrypted_key"] != "sk-piped" {
		t.Errorf("sent %v", got)
	}
}
