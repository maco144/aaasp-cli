package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
)

const DefaultBaseURL = "https://aaasp.ai"

type Config struct {
	APIKey  string `json:"api_key"`
	BaseURL string `json:"base_url"`
}

// warnOut receives warnings from Load. Tests replace it.
var warnOut io.Writer = os.Stderr

func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".aaasp", "config.json"), nil
}

// ValidateBaseURL refuses anything but https, except http to localhost.
func ValidateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid base URL %q: %v", raw, err)
	}
	if u.Host == "" {
		return fmt.Errorf("invalid base URL %q: no host", raw)
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if isLocalhost(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("base URL %q uses plain http: use https (http is only allowed for localhost)", raw)
	default:
		return fmt.Errorf("invalid base URL %q: scheme must be https", raw)
	}
}

func isLocalhost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Load returns the config: environment variables first, then the config file.
func Load() (*Config, error) {
	cfg, err := LoadFile()
	if err != nil {
		return nil, err
	}

	// Env vars take priority
	if key := os.Getenv("AAASP_API_KEY"); key != "" {
		cfg.APIKey = key
	}
	if u := os.Getenv("AAASP_BASE_URL"); u != "" {
		if err := ValidateBaseURL(u); err != nil {
			return nil, fmt.Errorf("AAASP_BASE_URL: %w", err)
		}
		cfg.BaseURL = u
	}
	return cfg, nil
}

// LoadFile returns only what the config file holds, with the default base
// URL when the file sets none. It warns when other users can read the file.
func LoadFile() (*Config, error) {
	cfg := &Config{}
	path, err := configPath()
	if err == nil {
		data, err := os.ReadFile(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return nil, err
		default:
			warnIfShared(filepath.Dir(path))
			warnIfShared(path)
			if err := json.Unmarshal(data, cfg); err != nil {
				return nil, err
			}
		}
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	} else if err := ValidateBaseURL(cfg.BaseURL); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func warnIfShared(path string) {
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 == 0 {
		return
	}
	want := "600"
	if info.IsDir() {
		want = "700"
	}
	fmt.Fprintf(warnOut, "warning: %s can be read by other users (mode %04o); run: chmod %s %s\n",
		path, info.Mode().Perm(), want, path)
}

// Save writes the config file, and makes the directory 0700 and the file
// 0600 even when they already exist with wider modes.
func Save(cfg *Config) error {
	if err := ValidateBaseURL(cfg.BaseURL); err != nil {
		return err
	}
	path, err := configPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	// Narrow the mode before the key is written.
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
