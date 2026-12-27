package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/maco144/aaasp-cli/internal/api"
)

type seenRequest struct {
	Method, URI, Auth, ContentType string
	Body                           map[string]any // nil when the request had no body
}

// apiServer answers every request with a finished run, records what it was
// sent, and points the config at itself through the environment, the way a
// user would. Commands print to stdout, which is discarded.
func apiServer(t *testing.T) func() []seenRequest {
	t.Helper()
	var mu sync.Mutex
	var seen []seenRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := seenRequest{Method: r.Method, URI: r.RequestURI, Auth: r.Header.Get("Authorization"), ContentType: r.Header.Get("Content-Type")}
		data, _ := io.ReadAll(r.Body)
		if len(data) > 0 {
			if err := json.Unmarshal(data, &req.Body); err != nil {
				t.Errorf("%s %s: body is not a JSON object: %q", r.Method, r.RequestURI, data)
			}
		}
		mu.Lock()
		seen = append(seen, req)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"id":"run-1","status":"completed"}`))
	}))
	t.Cleanup(srv.Close)

	t.Setenv("HOME", t.TempDir())
	t.Setenv("AAASP_API_KEY", "test-key")
	t.Setenv("AAASP_BASE_URL", srv.URL)

	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = devnull, devnull
	t.Cleanup(func() { os.Stdout, os.Stderr = stdout, stderr; devnull.Close() })

	return func() []seenRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]seenRequest(nil), seen...)
	}
}

func TestEveryCommandSendsTheRightRequest(t *testing.T) {
	type want struct {
		method, uri string
		body        map[string]any
	}
	cases := []struct {
		name string
		run  func()
		want []want
	}{
		{"whoami", func() { cmdWhoami(nil) }, []want{{"GET", "/v1/account", nil}}},
		{"deployments", func() { cmdDeployments(nil) }, []want{{"GET", "/v1/deployments", nil}}},
		{"deployments list", func() { cmdDeployments([]string{"list"}) }, []want{{"GET", "/v1/deployments", nil}}},
		{"deployments create", func() { cmdDeployments([]string{"create", "agent-1"}) },
			[]want{{"POST", "/v1/deployments", map[string]any{"agent_def_id": "agent-1"}}}},
		{"deployments show", func() { cmdDeployments([]string{"show", "dep-1"}) }, []want{{"GET", "/v1/deployments/dep-1", nil}}},
		{"deployments delete", func() { cmdDeployments([]string{"delete", "dep-1"}) }, []want{{"DELETE", "/v1/deployments/dep-1", nil}}},
		{"runs", func() { cmdRuns(nil) }, []want{{"GET", "/v1/runs", nil}}},
		{"runs create", func() { cmdRuns([]string{"create", "dep-1", "say", "hello"}) },
			[]want{{"POST", "/v1/runs", map[string]any{"deployment_id": "dep-1", "prompt": "say hello"}}}},
		{"runs create without prompt", func() { cmdRuns([]string{"create", "dep-1"}) },
			[]want{{"POST", "/v1/runs", map[string]any{"deployment_id": "dep-1", "prompt": ""}}}},
		// --sync is not sent to the server: the CLI polls the new run instead.
		{"runs create --sync", func() { cmdRuns([]string{"create", "dep-1", "--sync", "hi"}) }, []want{
			{"POST", "/v1/runs", map[string]any{"deployment_id": "dep-1", "prompt": "hi"}},
			{"GET", "/v1/runs/run-1", nil},
		}},
		{"runs show", func() { cmdRuns([]string{"show", "run-1"}) }, []want{{"GET", "/v1/runs/run-1", nil}}},
		{"runs cancel", func() { cmdRuns([]string{"cancel", "run-1"}) }, []want{{"POST", "/v1/runs/run-1/cancel", nil}}},
		{"credentials", func() { cmdCredentials(nil) }, []want{{"GET", "/v1/credentials", nil}}},
		{"credentials delete", func() { cmdCredentials([]string{"delete", "cred-1"}) }, []want{{"DELETE", "/v1/credentials/cred-1", nil}}},
		// credentials add reads the key from the terminal; this is what it sends.
		{"credentials add", func() { credentialCreate(api.New(os.Getenv("AAASP_BASE_URL"), "test-key"), "anthropic", "", "sk-x") },
			[]want{{"POST", "/v1/credentials", map[string]any{"provider": "anthropic", "label": "anthropic", "encrypted_key": "sk-x"}}}},
		{"skills", func() { cmdSkills(nil) }, []want{{"GET", "/v1/skills", nil}}},
		{"skills show", func() { cmdSkills([]string{"show", "sk-1"}) }, []want{{"GET", "/v1/skills/sk-1", nil}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			seen := apiServer(t)
			c.run()
			got := seen()
			if len(got) != len(c.want) {
				t.Fatalf("server saw %+v, want %d requests", got, len(c.want))
			}
			for i, w := range c.want {
				g := got[i]
				if g.Method != w.method || g.URI != w.uri {
					t.Errorf("request %d: %s %s, want %s %s", i, g.Method, g.URI, w.method, w.uri)
				}
				if g.Auth != "Bearer test-key" {
					t.Errorf("request %d: Authorization %q", i, g.Auth)
				}
				if !sameJSON(g.Body, w.body) {
					t.Errorf("request %d: body %v, want %v", i, g.Body, w.body)
				}
				if w.body != nil && g.ContentType != "application/json" {
					t.Errorf("request %d: Content-Type %q", i, g.ContentType)
				}
			}
		})
	}
}

func sameJSON(a, b map[string]any) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
