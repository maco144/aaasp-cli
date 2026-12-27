package mcp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maco144/aaasp-cli/internal/api"
)

func TestGetRunSendsRunIDAsOneSegment(t *testing.T) {
	for id, want := range map[string]string{
		"../x": "/v1/runs/..%2Fx",
		"a?b":  "/v1/runs/a%3Fb",
	} {
		var got []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = append(got, r.RequestURI)
			_, _ = w.Write([]byte(`{}`))
		}))
		if _, err := getRun(api.New(srv.URL, "k"), map[string]any{"run_id": id}); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		if len(got) != 1 || got[0] != want {
			t.Errorf("run_id %q: server saw %v, want [%s]", id, got, want)
		}
	}
}

func TestGetRunRejectsDotSegments(t *testing.T) {
	for _, id := range []string{".", ".."} {
		res, err := getRun(api.New("http://127.0.0.1:0", "k"), map[string]any{"run_id": id})
		if err != nil || res == nil || !res.IsError {
			t.Errorf("run_id %q: want an error result, got %+v, %v", id, res, err)
		}
	}
}
