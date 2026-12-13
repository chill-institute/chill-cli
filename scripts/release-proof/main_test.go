package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestContractsPin(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/main.yml")
	if err != nil {
		t.Fatal(err)
	}
	pin, err := contractsPin(data)
	if err != nil {
		t.Fatal(err)
	}
	tagged := strings.Repeat("a", 40)
	got, err := contractsPin([]byte(strings.ReplaceAll(string(data), pin, tagged)))
	if err != nil || got != tagged {
		t.Fatalf("tagged pin = %q, %v; want %s", got, err, tagged)
	}
	for _, ref := range []string{"main", "", "abc1234"} {
		if _, err := contractsPin([]byte(strings.ReplaceAll(string(data), pin, ref))); err == nil {
			t.Fatalf("accepted contracts ref %q", ref)
		}
	}
}

func TestNativeArchive(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("release runners use tar archives")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "chilly")
	build := exec.Command("go", "build", "-o", binary, "-ldflags",
		"-X github.com/chill-institute/chill-cli/v2/internal/buildinfo.version=2.3.4", "../../cmd/chilly")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build chilly: %v: %s", err, out)
	}
	for _, tc := range []struct {
		version string
		mode    os.FileMode
		want    string
	}{
		{"2.3.4", 0755, ""},
		{"2.3.5", 0755, "embedded version"},
		{"2.3.4", 0644, "not a regular executable"},
	} {
		t.Run(fmt.Sprintf("%s-%o", tc.version, tc.mode), func(t *testing.T) {
			if err := os.Chmod(binary, tc.mode); err != nil {
				t.Fatal(err)
			}
			name := fmt.Sprintf("chilly_%s_%s_%s.tar.gz", tc.version, runtime.GOOS, runtime.GOARCH)
			archive := filepath.Join(dir, name)
			if out, err := exec.Command("tar", "-czf", archive, "-C", dir, "chilly").CombinedOutput(); err != nil {
				t.Fatalf("archive: %v: %s", err, out)
			}
			data, err := os.ReadFile(archive)
			if err != nil {
				t.Fatal(err)
			}
			manifest := fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)
			if err := os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(manifest), 0600); err != nil {
				t.Fatal(err)
			}
			err = smoke(dir, tc.version)
			if tc.want == "" && err != nil {
				t.Fatal(err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("smoke = %v, want %q", err, tc.want)
			}
		})
	}
}
