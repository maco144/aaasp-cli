package config

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// home points HOME at a fresh directory and clears the env overrides.
func home(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("AAASP_API_KEY", "")
	t.Setenv("AAASP_BASE_URL", "")
	return dir
}

func TestValidateBaseURL(t *testing.T) {
	ok := []string{"https://aaasp.ai", "https://example.com:8443/api", "http://localhost:8000", "http://127.0.0.1", "http://[::1]:8080", "http://LOCALHOST:8000"}
	bad := []string{"http://aaasp.ai", "http://localhost.example.com", "http://10.0.0.1", "ftp://aaasp.ai", "aaasp.ai", "https://", "https://:443", ""}
	for _, u := range ok {
		if err := ValidateBaseURL(u); err != nil {
			t.Errorf("%q refused: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := ValidateBaseURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
}

func TestLoadRefusesPlainHTTPFromEnv(t *testing.T) {
	home(t)
	t.Setenv("AAASP_BASE_URL", "http://aaasp.ai")
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted an http base URL")
	}
	t.Setenv("AAASP_BASE_URL", "http://localhost:8000")
	cfg, err := Load()
	if err != nil || cfg.BaseURL != "http://localhost:8000" {
		t.Fatalf("localhost: %v, %+v", err, cfg)
	}
}

func TestLoadRefusesPlainHTTPFromFile(t *testing.T) {
	dir := home(t)
	os.MkdirAll(filepath.Join(dir, ".aaasp"), 0700)
	os.WriteFile(filepath.Join(dir, ".aaasp", "config.json"), []byte(`{"base_url":"http://aaasp.ai"}`), 0600)
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted an http base URL from the file")
	}
	t.Setenv("AAASP_BASE_URL", "https://aaasp.ai")
	if _, err := Load(); err != nil {
		t.Fatalf("a valid AAASP_BASE_URL should override the file: %v", err)
	}
}

func TestSaveRefusesPlainHTTP(t *testing.T) {
	home(t)
	if err := Save(&Config{APIKey: "k", BaseURL: "http://aaasp.ai"}); err == nil {
		t.Fatal("Save accepted an http base URL")
	}
}

func TestSaveNarrowsExistingModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix modes")
	}
	dir := home(t)
	cfgDir := filepath.Join(dir, ".aaasp")
	path := filepath.Join(cfgDir, "config.json")
	os.MkdirAll(cfgDir, 0755)
	os.Chmod(cfgDir, 0755)
	os.WriteFile(path, []byte(`{}`), 0644)
	os.Chmod(path, 0644)

	if err := Save(&Config{APIKey: "k", BaseURL: DefaultBaseURL}); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]os.FileMode{cfgDir: 0700, path: 0600} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: mode %04o, want %04o", p, got, want)
		}
	}
	cfg, err := Load()
	if err != nil || cfg.APIKey != "k" {
		t.Fatalf("reload: %v, %+v", err, cfg)
	}
}

func TestLoadWarnsWhenOthersCanRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix modes")
	}
	var buf bytes.Buffer
	warnOut = &buf
	t.Cleanup(func() { warnOut = os.Stderr })

	home(t)
	if err := Save(&Config{APIKey: "k", BaseURL: DefaultBaseURL}); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Fatalf("warned on private modes: %s", buf.String())
	}

	path, _ := configPath()
	os.Chmod(path, 0644)
	os.Chmod(filepath.Dir(path), 0755)
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "chmod 600 "+path) || !strings.Contains(out, "chmod 700 "+filepath.Dir(path)) {
		t.Fatalf("missing warnings:\n%s", out)
	}
}

func TestLoadFileIgnoresEnv(t *testing.T) {
	home(t)
	t.Setenv("AAASP_BASE_URL", "https://staging.example.com")
	t.Setenv("AAASP_API_KEY", "envkey")
	cfg, err := LoadFile()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != DefaultBaseURL || cfg.APIKey != "" {
		t.Fatalf("LoadFile read env: %+v", cfg)
	}
}

func writeConfig(t *testing.T, dir, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".aaasp"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".aaasp", "config.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadPrecedence(t *testing.T) {
	cases := []struct {
		name, file, envKey, envURL string
		wantKey, wantURL           string
	}{
		{"nothing set", "", "", "", "", DefaultBaseURL},
		{"file only", `{"api_key":"filekey","base_url":"https://file.example.com"}`, "", "", "filekey", "https://file.example.com"},
		{"file without base_url", `{"api_key":"filekey"}`, "", "", "filekey", DefaultBaseURL},
		{"env over file", `{"api_key":"filekey","base_url":"https://file.example.com"}`, "envkey", "https://env.example.com", "envkey", "https://env.example.com"},
		{"env key, file URL", `{"api_key":"filekey","base_url":"https://file.example.com"}`, "envkey", "", "envkey", "https://file.example.com"},
		{"env URL, file key", `{"api_key":"filekey","base_url":"https://file.example.com"}`, "", "https://env.example.com", "filekey", "https://env.example.com"},
		{"env only", "", "envkey", "https://env.example.com", "envkey", "https://env.example.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := home(t)
			if c.file != "" {
				writeConfig(t, dir, c.file)
			}
			t.Setenv("AAASP_API_KEY", c.envKey)
			t.Setenv("AAASP_BASE_URL", c.envURL)
			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.APIKey != c.wantKey || cfg.BaseURL != c.wantURL {
				t.Errorf("got key %q url %q, want %q %q", cfg.APIKey, cfg.BaseURL, c.wantKey, c.wantURL)
			}
		})
	}
}

func TestLoadRejectsBrokenFile(t *testing.T) {
	dir := home(t)
	writeConfig(t, dir, `{"api_key":`)
	t.Setenv("AAASP_API_KEY", "envkey") // the env does not hide a broken file
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted a broken config file")
	}
}

func TestSaveCreatesPrivateFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix modes")
	}
	dir := home(t)
	if err := Save(&Config{APIKey: "k", BaseURL: DefaultBaseURL}); err != nil {
		t.Fatal(err)
	}
	cfgDir := filepath.Join(dir, ".aaasp")
	for p, want := range map[string]os.FileMode{cfgDir: 0700, filepath.Join(cfgDir, "config.json"): 0600} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: mode %04o, want %04o", p, got, want)
		}
	}
	entries, _ := os.ReadDir(cfgDir)
	if len(entries) != 1 {
		t.Errorf("Save left temp files: %v", entries)
	}
}
