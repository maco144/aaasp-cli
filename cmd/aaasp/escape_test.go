package main

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/maco144/aaasp-cli/internal/api"
)

// recorder answers every request with {} and records the raw request URI,
// i.e. the path exactly as it arrived on the wire.
func recorder(t *testing.T) (*api.Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.RequestURI)
		mu.Unlock()
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return api.New(srv.URL, "k"), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), got...)
	}
}

func TestIDsAreSentAsOneSegment(t *testing.T) {
	cases := []struct {
		name string
		call func(*api.Client, string)
		want map[string]string // id -> request URI
	}{
		{"run show", runShow, map[string]string{"../x": "/v1/runs/..%2Fx", "a?b": "/v1/runs/a%3Fb"}},
		{"run cancel", runCancel, map[string]string{"../x": "/v1/runs/..%2Fx/cancel", "a?b": "/v1/runs/a%3Fb/cancel"}},
		{"deployment show", deploymentShow, map[string]string{"../x": "/v1/deployments/..%2Fx", "a?b": "/v1/deployments/a%3Fb"}},
		{"deployment delete", deploymentDelete, map[string]string{"../x": "/v1/deployments/..%2Fx", "a?b": "/v1/deployments/a%3Fb"}},
		{"skill show", skillShow, map[string]string{"../x": "/v1/skills/..%2Fx", "a?b": "/v1/skills/a%3Fb"}},
		{"credential delete", credentialsDelete, map[string]string{"../x": "/v1/credentials/..%2Fx", "a?b": "/v1/credentials/a%3Fb"}},
	}
	for _, c := range cases {
		for id, want := range c.want {
			client, seen := recorder(t)
			c.call(client, id)
			if got := seen(); len(got) != 1 || got[0] != want {
				t.Errorf("%s %q: server saw %v, want [%s]", c.name, id, got, want)
			}
		}
	}
}
