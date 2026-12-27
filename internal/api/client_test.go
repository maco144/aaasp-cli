package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIError_IncludesMessageWhenPresent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"not_runnable","message":"This deployment has no anthropic key"}`))
	}))
	defer srv.Close()

	err := New(srv.URL, "k").Post("/runs/stream", map[string]any{}, nil)

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("want *APIError, got %v", err)
	}
	if apiErr.Status != 422 {
		t.Errorf("status = %d, want 422", apiErr.Status)
	}
	if !strings.Contains(apiErr.Message, "not_runnable") || !strings.Contains(apiErr.Message, "no anthropic key") {
		t.Errorf("message = %q, want both the code and the human message", apiErr.Message)
	}
}

func TestAPIError_CodeOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found"}`))
	}))
	defer srv.Close()

	err := New(srv.URL, "k").Get("/deployments/x", nil)

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Message != "not_found" {
		t.Fatalf("want message not_found, got %v", err)
	}
}

// Proxies and load balancers answer with plain text or HTML; the body is the
// only explanation, so it must reach the user.
func TestAPIError_NotJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream unavailable"))
	}))
	defer srv.Close()

	c := New(srv.URL, "k")
	_, regErr := c.Register("a@example.com", "pw")
	for name, err := range map[string]error{
		"get":      c.Get("/account", nil),
		"post":     c.Post("/runs", map[string]any{}, nil),
		"delete":   c.Delete("/deployments/x"),
		"register": regErr,
	} {
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != 502 || apiErr.Message != "upstream unavailable" {
			t.Errorf("%s: want API error 502 with the body, got %v", name, err)
		}
	}
}

func TestRegisterSendsCredentialsWithoutAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/register" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if h := r.Header.Get("Authorization"); h != "" {
			t.Errorf("register sent Authorization %q", h)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("body: %v", err)
		}
		if len(body) != 2 || body["email"] != "a@example.com" || body["password"] != "pw" {
			t.Errorf("body = %v", body)
		}
		_, _ = w.Write([]byte(`{"api_key":"sk-new"}`))
	}))
	defer srv.Close()

	out, err := New(srv.URL, "").Register("a@example.com", "pw")
	if err != nil || out["api_key"] != "sk-new" {
		t.Fatalf("got %v, %v", out, err)
	}
}

func TestAPIError_Fallbacks(t *testing.T) {
	for body, want := range map[string]string{
		`{"message":"label required"}`: "label required",
		"bad gateway page\n":           "bad gateway page",
		"":                             "Service Unavailable",
	} {
		err := newAPIError(503, []byte(body))
		if err.Message != want {
			t.Errorf("body %q: message %q, want %q", body, err.Message, want)
		}
	}
}
