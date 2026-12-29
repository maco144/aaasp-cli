package scripts

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The asset name install.sh picks for this machine.
var asset = "aaasp_" + runtime.GOOS + "_" + runtime.GOARCH

const binary = "#!/bin/sh\necho fake aaasp\n"

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// runInstall sets up a test folder with release/ holding the binary and, if
// checksums is not nil, checksums.txt; runs install.sh against it; and
// returns its output and the installed file's path.
func runInstall(t *testing.T, checksums *string) (string, string, error) {
	t.Helper()
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("install.sh needs curl")
	}
	dir := t.TempDir()
	for _, d := range []string{"release", "bin"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "release", asset), []byte(binary), 0o644); err != nil {
		t.Fatal(err)
	}
	if checksums != nil {
		if err := os.WriteFile(filepath.Join(dir, "release", "checksums.txt"), []byte(*checksums), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(os.Environ(), "AAASP_INSTALL_TEST_DIR="+dir, "AAASP_CLI_VERSION=")
	out, err := cmd.CombinedOutput()
	return string(out), filepath.Join(dir, "bin", "aaasp"), err
}

func checksums(lines ...string) *string {
	s := strings.Join(lines, "\n") + "\n"
	return &s
}

func TestInstallMatchingChecksum(t *testing.T) {
	out, installed, err := runInstall(t, checksums(
		sum("other")+"  aaasp_other_arch",
		sum(binary)+"  "+asset,
	))
	if err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}
	got, err := os.ReadFile(installed)
	if err != nil || string(got) != binary {
		t.Fatalf("installed file = %q, %v\n%s", got, err, out)
	}
	if fi, _ := os.Stat(installed); fi.Mode()&0o111 == 0 {
		t.Errorf("installed file is not executable: %v", fi.Mode())
	}
}

func TestInstallRefuses(t *testing.T) {
	for _, tc := range []struct {
		name      string
		checksums *string
		want      string
	}{
		{"mismatch", checksums(sum("tampered") + "  " + asset), "Checksum mismatch"},
		{"missing line", checksums(sum(binary) + "  aaasp_other_arch"), "No checksum for " + asset},
		{"missing checksums.txt", nil, "Could not download checksums.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, installed, err := runInstall(t, tc.checksums)
			if err == nil {
				t.Fatalf("install succeeded, want it to stop\n%s", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("output lacks %q:\n%s", tc.want, out)
			}
			if _, err := os.Stat(installed); !os.IsNotExist(err) {
				t.Errorf("something was installed (%v)", err)
			}
		})
	}
}

func TestInstallTestDirMustBeLocalFolder(t *testing.T) {
	for _, dir := range []string{"https://example.com/release", "relative/dir", t.TempDir()} {
		cmd := exec.Command("sh", "install.sh")
		cmd.Env = append(os.Environ(), "AAASP_INSTALL_TEST_DIR="+dir)
		out, err := cmd.CombinedOutput()
		if err == nil || strings.Contains(string(out), "Installing") {
			t.Errorf("AAASP_INSTALL_TEST_DIR=%s was accepted:\n%s", dir, out)
		}
	}
}
