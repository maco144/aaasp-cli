package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/maco144/aaasp-cli/internal/config"
)

func registerHome(t *testing.T, envURL string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AAASP_API_KEY", "")
	t.Setenv("AAASP_BASE_URL", envURL)
}

func TestFinishRegisterSavesKeyAndPrintsItOnce(t *testing.T) {
	registerHome(t, "")
	var out bytes.Buffer
	finishRegister(&out, "sk-test-123")

	if n := strings.Count(out.String(), "sk-test-123"); n != 1 {
		t.Errorf("key printed %d times, want 1:\n%s", n, out.String())
	}
	saved, err := config.LoadFile()
	if err != nil {
		t.Fatal(err)
	}
	if saved.APIKey != "sk-test-123" || saved.BaseURL != config.DefaultBaseURL {
		t.Errorf("saved %+v", saved)
	}
}

func TestFinishRegisterDoesNotSaveEnvOnlyBaseURL(t *testing.T) {
	registerHome(t, "")
	if err := config.Save(&config.Config{APIKey: "old-key", BaseURL: config.DefaultBaseURL}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AAASP_BASE_URL", "https://staging.example.com")

	var out bytes.Buffer
	finishRegister(&out, "sk-test-123")

	if n := strings.Count(out.String(), "sk-test-123"); n != 1 {
		t.Errorf("key printed %d times, want 1:\n%s", n, out.String())
	}
	if !strings.Contains(out.String(), "it was not saved") {
		t.Errorf("no note that the key was not saved:\n%s", out.String())
	}
	saved, err := config.LoadFile()
	if err != nil {
		t.Fatal(err)
	}
	if saved.APIKey != "old-key" || saved.BaseURL != config.DefaultBaseURL {
		t.Errorf("config file changed: %+v", saved)
	}
}
