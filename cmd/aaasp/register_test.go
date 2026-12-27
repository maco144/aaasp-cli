package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/maco144/aaasp-cli/internal/config"
)

func TestFinishRegisterSavesKeyNotEnvBaseURL(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AAASP_API_KEY", "")
	t.Setenv("AAASP_BASE_URL", "https://staging.example.com")

	var out bytes.Buffer
	finishRegister(&out, "sk-test-123")

	if n := strings.Count(out.String(), "sk-test-123"); n != 1 {
		t.Errorf("key printed %d times, want 1:\n%s", n, out.String())
	}
	if !strings.Contains(out.String(), "AAASP_BASE_URL was not saved") {
		t.Errorf("no note about the unsaved base URL:\n%s", out.String())
	}

	saved, err := config.LoadFile()
	if err != nil {
		t.Fatal(err)
	}
	if saved.APIKey != "sk-test-123" {
		t.Errorf("saved key %q", saved.APIKey)
	}
	if saved.BaseURL != config.DefaultBaseURL {
		t.Errorf("saved base URL %q, want the default", saved.BaseURL)
	}
}
