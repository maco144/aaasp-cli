package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maco144/aaasp-cli/internal/api"
)

// A run that takes longer than the per-request timeout must still be
// followed to the end: each poll is short, only the run is slow.
func TestWaitForRun_OutlastsRequestTimeout(t *testing.T) {
	start := time.Now()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/runs/run-1" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		status := "running"
		if time.Since(start) > 600*time.Millisecond {
			status = "completed"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "run-1", "status": status, "result": "ok"})
	}))
	defer srv.Close()

	client := api.New(srv.URL, "k")
	client.SetTimeout(200 * time.Millisecond)

	run, err := waitForRun(client, "run-1", 50*time.Millisecond, 5*time.Second)
	if err != nil {
		t.Fatalf("waitForRun: %v", err)
	}
	if run["status"] != "completed" || run["result"] != "ok" {
		t.Fatalf("got %v", run)
	}
}

// When a poll times out, the error must name the run and how to check it.
func TestWaitForRun_SlowServerKeepsRunID(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	defer close(release)

	client := api.New(srv.URL, "k")
	client.SetTimeout(100 * time.Millisecond)

	_, err := waitForRun(client, "run-42", 10*time.Millisecond, time.Second)
	if err == nil {
		t.Fatal("want an error from the slow server")
	}
	if !strings.Contains(err.Error(), "run-42") || !strings.Contains(err.Error(), "aaasp runs show run-42") {
		t.Fatalf("error does not give the run ID and how to check it: %v", err)
	}
}

func TestWaitForRun_GivesUpAfterMaxWait(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		polls.Add(1)
		_, _ = w.Write([]byte(`{"id":"run-7","status":"queued"}`))
	}))
	defer srv.Close()

	_, err := waitForRun(api.New(srv.URL, "k"), "run-7", 20*time.Millisecond, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "aaasp runs show run-7") {
		t.Fatalf("want a timeout naming run-7, got %v", err)
	}
	if polls.Load() < 2 {
		t.Errorf("polled %d times, want several", polls.Load())
	}
}

func TestRunInProgress(t *testing.T) {
	for _, s := range []string{"queued", "pending", "running"} {
		if !runInProgress(s) {
			t.Errorf("%q should be in progress", s)
		}
	}
	for _, s := range []string{"", "completed", "failed", "cancelled", "error"} {
		if runInProgress(s) {
			t.Errorf("%q should be terminal", s)
		}
	}
}

func TestWaitForRun_RetriesTransientErrors(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if polls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"id":"run-9","status":"completed"}`))
	}))
	defer srv.Close()

	run, err := waitForRun(api.New(srv.URL, "k"), "run-9", 10*time.Millisecond, time.Second)
	if err != nil || run["status"] != "completed" {
		t.Fatalf("want completed after one 502, got %v, %v", run, err)
	}
}

func TestRunEnded(t *testing.T) {
	cases := []struct {
		run  map[string]any
		want bool
	}{
		{map[string]any{"status": "completed"}, true},
		{map[string]any{"status": "cancelled"}, true},
		{map[string]any{"status": "failed"}, true}, // older server: no will_retry
		{map[string]any{"status": "failed", "will_retry": false}, true},
		{map[string]any{"status": "failed", "will_retry": true}, false},
		{map[string]any{"status": "running", "will_retry": false}, false},
		{map[string]any{"status": "completed", "will_retry": true}, true},
	}
	for _, c := range cases {
		if got := runEnded(c.run); got != c.want {
			t.Errorf("runEnded(%v) = %v, want %v", c.run, got, c.want)
		}
	}
}

// serveSequence answers each poll with the next body, repeating the last.
func serveSequence(t *testing.T, bodies ...string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(polls.Add(1)) - 1
		if i >= len(bodies) {
			i = len(bodies) - 1
		}
		_, _ = w.Write([]byte(bodies[i]))
	}))
	t.Cleanup(srv.Close)
	return srv, &polls
}

func TestWaitForRun_KeepsWaitingWhileWillRetry(t *testing.T) {
	srv, polls := serveSequence(t,
		`{"id":"run-3","status":"running"}`,
		`{"id":"run-3","status":"failed","will_retry":true}`,
		`{"id":"run-3","status":"running","will_retry":false}`,
		`{"id":"run-3","status":"completed","will_retry":false}`,
	)
	run, err := waitForRun(api.New(srv.URL, "k"), "run-3", 10*time.Millisecond, time.Second)
	if err != nil || run["status"] != "completed" {
		t.Fatalf("want completed after the retry, got %v, %v", run, err)
	}
	if polls.Load() != 4 {
		t.Errorf("polled %d times, want 4", polls.Load())
	}
}

func TestWaitForRun_StopsAtFailedWithoutRetry(t *testing.T) {
	srv, polls := serveSequence(t,
		`{"id":"run-4","status":"failed","will_retry":true}`,
		`{"id":"run-4","status":"failed","will_retry":false}`,
		`{"id":"run-4","status":"completed"}`,
	)
	run, err := waitForRun(api.New(srv.URL, "k"), "run-4", 10*time.Millisecond, time.Second)
	if err != nil || run["status"] != "failed" || run["will_retry"] != false {
		t.Fatalf("want the final failed run, got %v, %v", run, err)
	}
	if polls.Load() != 2 {
		t.Errorf("polled %d times, want 2", polls.Load())
	}
}

// An older server sends no will_retry: failed is the end.
func TestWaitForRun_FailedWithoutWillRetryField(t *testing.T) {
	srv, polls := serveSequence(t,
		`{"id":"run-5","status":"failed"}`,
		`{"id":"run-5","status":"completed"}`,
	)
	run, err := waitForRun(api.New(srv.URL, "k"), "run-5", 10*time.Millisecond, time.Second)
	if err != nil || run["status"] != "failed" {
		t.Fatalf("want failed, got %v, %v", run, err)
	}
	if polls.Load() != 1 {
		t.Errorf("polled %d times, want 1", polls.Load())
	}
}

// Retries count towards the same time limit.
func TestWaitForRun_WillRetryRespectsMaxWait(t *testing.T) {
	srv, _ := serveSequence(t, `{"id":"run-6","status":"failed","will_retry":true}`)
	_, err := waitForRun(api.New(srv.URL, "k"), "run-6", 20*time.Millisecond, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "did not finish") || !strings.Contains(err.Error(), "aaasp runs show run-6") {
		t.Fatalf("want a timeout naming run-6, got %v", err)
	}
}
