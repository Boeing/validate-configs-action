package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Boeing/validate-configs-action/internal/config"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s failed: %v\n%s", strings.Join(args, " "), dir, err, string(out))
	}
}

func chdirForTest(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("os.Chdir(%q): %v", dir, err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(orig)
	})
}

func writeRepoFile(t *testing.T, repoDir, relPath, content string) {
	t.Helper()
	full := filepath.Join(repoDir, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(%q): %v", full, err)
	}
}

func initOriginAndClone(t *testing.T, setupMain func(originDir string)) string {
	t.Helper()
	root := t.TempDir()
	originDir := filepath.Join(root, "origin")
	workDir := filepath.Join(root, "work")

	if err := os.MkdirAll(originDir, 0o750); err != nil {
		t.Fatalf("MkdirAll(origin): %v", err)
	}
	runGit(t, originDir, "init", "-b", "main")
	runGit(t, originDir, "config", "user.email", "test@example.com")
	runGit(t, originDir, "config", "user.name", "Test")

	setupMain(originDir)
	runGit(t, originDir, "add", ".")
	runGit(t, originDir, "commit", "-m", "initial main")

	runGit(t, root, "clone", "file://"+filepath.ToSlash(originDir), workDir)
	runGit(t, workDir, "config", "user.email", "test@example.com")
	runGit(t, workDir, "config", "user.name", "Test")
	runGit(t, workDir, "checkout", "-b", "feature")
	return workDir
}

func baseOnlyChangedConfig() *config.Config {
	return &config.Config{
		OnlyChanged: true,
		NoConfig:    true,
		NoSchema:    true,
		FormatCheck: "off",
		Quiet:       true,
		Reporter:    "standard",
	}
}

func TestRun_OnlyChanged_EmptyDiffDoesNotFallbackToFullRepo(t *testing.T) {
	workDir := initOriginAndClone(t, func(originDir string) {
		// Pre-existing invalid file on main that was NOT touched in this PR.
		writeRepoFile(t, originDir, "legacy-broken.json", `{"broken":`)
	})

	runGit(t, workDir, "commit", "--allow-empty", "-m", "empty trigger commit")

	outFile := filepath.Join(t.TempDir(), "github_output")
	if err := os.WriteFile(outFile, nil, 0o600); err != nil {
		t.Fatalf("WriteFile(output): %v", err)
	}
	t.Setenv("GITHUB_BASE_REF", "main")
	t.Setenv("GITHUB_OUTPUT", outFile)
	t.Setenv("GITHUB_STEP_SUMMARY", "")
	chdirForTest(t, workDir)

	code := Run(baseOnlyChangedConfig())
	if code != 0 {
		t.Fatalf("expected exit code 0 when PR diff has 0 changed files, got %d", code)
	}

	rawOut, err := os.ReadFile(outFile) //nolint:gosec // test output file in t.TempDir()
	if err != nil {
		t.Fatalf("ReadFile(output): %v", err)
	}
	if !strings.Contains(string(rawOut), "files-validated=0") {
		t.Errorf("expected files-validated=0 for empty PR diff, got:\n%s", string(rawOut))
	}
}

func TestRun_OnlyChanged_NonASCIIFilenameValidatedAndFails(t *testing.T) {
	workDir := initOriginAndClone(t, func(originDir string) {
		writeRepoFile(t, originDir, "configs/région.json", `{"ok": true}`)
	})

	writeRepoFile(t, workDir, "configs/région.json", `{"broken":`)
	runGit(t, workDir, "add", ".")
	runGit(t, workDir, "commit", "-m", "break non-ASCII config")

	t.Setenv("GITHUB_BASE_REF", "main")
	t.Setenv("GITHUB_OUTPUT", "")
	t.Setenv("GITHUB_STEP_SUMMARY", "")
	chdirForTest(t, workDir)

	code := Run(baseOnlyChangedConfig())
	if code != 1 {
		t.Fatalf("expected exit code 1 for invalid non-ASCII config file changed in PR, got %d", code)
	}
}

func TestRun_OnlyChanged_SubdirectoryInvocationValidatesChangedFile(t *testing.T) {
	workDir := initOriginAndClone(t, func(originDir string) {
		writeRepoFile(t, originDir, "services/api/config.json", `{"ok": true}`)
		writeRepoFile(t, originDir, "services/api/untouched.json", `{"ok": true}`)
	})

	writeRepoFile(t, workDir, "services/api/config.json", `{"broken":`)
	runGit(t, workDir, "add", ".")
	runGit(t, workDir, "commit", "-m", "break subdirectory config")

	t.Setenv("GITHUB_BASE_REF", "main")
	t.Setenv("GITHUB_OUTPUT", "")
	t.Setenv("GITHUB_STEP_SUMMARY", "")
	chdirForTest(t, filepath.Join(workDir, "services", "api"))

	code := Run(baseOnlyChangedConfig())
	if code != 1 {
		t.Fatalf("expected exit code 1 when running only-changed from monorepo subdirectory, got %d", code)
	}
}

func TestRun_OnlyChanged_InvalidBaseRefReturnsExit2(t *testing.T) {
	t.Setenv("GITHUB_BASE_REF", "--upload-pack=/bin/false")
	t.Setenv("GITHUB_OUTPUT", "")
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	code := Run(baseOnlyChangedConfig())
	if code != 2 {
		t.Fatalf("expected exit code 2 for leading-dash GITHUB_BASE_REF, got %d", code)
	}
}
