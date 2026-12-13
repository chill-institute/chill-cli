package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/chill-institute/chill-cli/v2/internal/releaseassets"
	"go.yaml.in/yaml/v3"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "contracts-pin":
		data, err := os.ReadFile(".github/workflows/main.yml")
		if err != nil {
			return err
		}
		pin, err := contractsPin(data)
		if err != nil {
			return err
		}
		fmt.Println(pin)
		return nil
	case len(args) == 2 && args[0] == "smoke":
		return smoke("dist", args[1])
	default:
		return fmt.Errorf("usage: release-proof contracts-pin | smoke <version>")
	}
}

func contractsPin(data []byte) (string, error) {
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct {
				Uses string
				With struct{ Repository, Ref string }
			}
		}
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		return "", fmt.Errorf("read tagged Main workflow: %w", err)
	}
	var pin string
	for _, step := range workflow.Jobs["verify"].Steps {
		if !strings.HasPrefix(step.Uses, "actions/checkout@") || step.With.Repository != "chill-institute/chill-contracts" {
			continue
		}
		if pin != "" || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(step.With.Ref) {
			return "", fmt.Errorf("expected one immutable contracts checkout in tagged Main verification")
		}
		pin = step.With.Ref
	}
	if pin == "" {
		return "", fmt.Errorf("no contracts checkout in tagged Main verification")
	}
	return pin, nil
}

func smoke(dist, tag string) error {
	version, err := releaseassets.NormalizeVersion(tag)
	if err != nil {
		return err
	}
	name := releaseassets.ArchiveName(version, runtime.GOOS, runtime.GOARCH)
	archive := filepath.Join(dist, name)
	sums, err := releaseassets.ReadChecksums(filepath.Join(dist, releaseassets.ChecksumsFile))
	if err != nil {
		return err
	}
	if err := sums.VerifyFile(name, archive); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "chilly-smoke-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if out, err := exec.Command("tar", "-xzf", archive, "-C", dir, "chilly").CombinedOutput(); err != nil {
		return fmt.Errorf("extract %s: %w: %s", name, err, out)
	}
	binary := filepath.Join(dir, "chilly")
	info, err := os.Lstat(binary)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0100 == 0 {
		return fmt.Errorf("%s: chilly is not a regular executable", name)
	}
	for _, args := range [][]string{{"version"}, {"doctor", "--offline"}, {"schema", "command", "search"}} {
		cmd := exec.Command(binary, append(args, "--output", "json")...)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir}
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("%s: chilly %s: %w", name, strings.Join(args, " "), err)
		}
		if !json.Valid(out) {
			return fmt.Errorf("%s: chilly %s returned invalid JSON", name, strings.Join(args, " "))
		}
		if args[0] == "version" {
			var build struct{ Version string }
			if err := json.Unmarshal(out, &build); err != nil {
				return fmt.Errorf("decode version: %w", err)
			}
			if build.Version != version {
				return fmt.Errorf("%s: embedded version %q, expected %q", name, build.Version, version)
			}
		}
	}
	return nil
}
