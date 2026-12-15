package filter

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Boeing/config-file-validator/v3/pkg/finder"
)

// mockFinder implements finder.FileFinder for testing.
type mockFinder struct {
	files []finder.FileMetadata
	err   error
}

func (m *mockFinder) Find() ([]finder.FileMetadata, error) {
	return m.files, m.err
}

// relPath returns an absolute-then-relative path rooted at cwd so that
// ChangedFilesFilter's filepath.Abs → filepath.Rel normalisation produces
// a predictable key that we can put into the Changed map.
func relPath(t *testing.T, elem ...string) string {
	t.Helper()
	p := filepath.Join(elem...)
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("filepath.Abs(%q): %v", p, err)
	}
	rel, err := filepath.Rel(mustGetwd(t), abs)
	if err != nil {
		t.Fatalf("filepath.Rel: %v", err)
	}
	return rel
}

func mustGetwd(t *testing.T) string {
	t.Helper()
	wd, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("filepath.Abs(.): %v", err)
	}
	return wd
}

func TestChangedFilesFilterFind_FiltersToOnlyChanged(t *testing.T) {
	// Inner returns 3 files, changed set has 1 → result has 1.
	pathA := relPath(t, "a.json")
	pathB := relPath(t, "b.yaml")
	pathC := relPath(t, "c.toml")

	inner := &mockFinder{
		files: []finder.FileMetadata{
			{Name: "a.json", Path: "a.json"},
			{Name: "b.yaml", Path: "b.yaml"},
			{Name: "c.toml", Path: "c.toml"},
		},
	}

	f := &ChangedFilesFilter{
		Inner: inner,
		Changed: map[string]struct{}{
			pathB: {},
		},
	}

	got, err := f.Find()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 file, got %d", len(got))
	}
	if got[0].Name != "b.yaml" {
		t.Errorf("expected b.yaml, got %s", got[0].Name)
	}

	// Verify the other files were indeed excluded.
	_ = pathA
	_ = pathC
}

func TestChangedFilesFilterFind_NoMatchingFiles(t *testing.T) {
	// Inner returns files, changed set has none of them → empty result.
	inner := &mockFinder{
		files: []finder.FileMetadata{
			{Name: "a.json", Path: "a.json"},
			{Name: "b.yaml", Path: "b.yaml"},
		},
	}

	f := &ChangedFilesFilter{
		Inner: inner,
		Changed: map[string]struct{}{
			relPath(t, "x.json"): {},
			relPath(t, "y.yaml"): {},
		},
	}

	got, err := f.Find()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected 0 files, got %d", len(got))
	}
}

func TestChangedFilesFilterFind_AllMatching(t *testing.T) {
	// Inner returns files, changed set has all → result is all.
	pathA := relPath(t, "a.json")
	pathB := relPath(t, "b.yaml")
	pathC := relPath(t, "c.toml")

	inner := &mockFinder{
		files: []finder.FileMetadata{
			{Name: "a.json", Path: "a.json"},
			{Name: "b.yaml", Path: "b.yaml"},
			{Name: "c.toml", Path: "c.toml"},
		},
	}

	f := &ChangedFilesFilter{
		Inner: inner,
		Changed: map[string]struct{}{
			pathA: {},
			pathB: {},
			pathC: {},
		},
	}

	got, err := f.Find()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 files, got %d", len(got))
	}

	names := make(map[string]bool)
	for _, file := range got {
		names[file.Name] = true
	}
	for _, want := range []string{"a.json", "b.yaml", "c.toml"} {
		if !names[want] {
			t.Errorf("missing expected file %s in results", want)
		}
	}
}

func TestChangedFilesFilterFind_InnerErrorPropagates(t *testing.T) {
	// Inner returns an error → error propagates, nil result.
	innerErr := errors.New("disk on fire")
	inner := &mockFinder{
		err: innerErr,
	}

	f := &ChangedFilesFilter{
		Inner:   inner,
		Changed: map[string]struct{}{"a.json": {}},
	}

	got, err := f.Find()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, innerErr) {
		t.Errorf("expected inner error, got: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil result on error, got %d files", len(got))
	}
}

func TestChangedFilesFilterFind_EmptyChangedSet(t *testing.T) {
	// Changed set is empty → returns nothing.
	inner := &mockFinder{
		files: []finder.FileMetadata{
			{Name: "a.json", Path: "a.json"},
			{Name: "b.yaml", Path: "b.yaml"},
		},
	}

	f := &ChangedFilesFilter{
		Inner:   inner,
		Changed: map[string]struct{}{},
	}

	got, err := f.Find()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected 0 files, got %d", len(got))
	}
}

func TestChangedFilesFilterFind_ChangedSetHasExtraFiles(t *testing.T) {
	// Changed set has files not in inner results → no error, returns intersection.
	pathA := relPath(t, "a.json")

	inner := &mockFinder{
		files: []finder.FileMetadata{
			{Name: "a.json", Path: "a.json"},
		},
	}

	f := &ChangedFilesFilter{
		Inner: inner,
		Changed: map[string]struct{}{
			pathA:                          {},
			relPath(t, "deleted.json"):     {},
			relPath(t, "not-found.yaml"):   {},
			relPath(t, "sub/dir/deep.xml"): {},
		},
	}

	got, err := f.Find()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 file (intersection), got %d", len(got))
	}
	if got[0].Name != "a.json" {
		t.Errorf("expected a.json, got %s", got[0].Name)
	}
}

func runGitTestCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s failed: %v\n%s", strings.Join(args, " "), dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func chdirInTest(t *testing.T, dir string) {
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

func TestValidateBaseRef_RejectsInvalidAndLeadingDash(t *testing.T) {
	invalid := []string{
		"",
		"--upload-pack=/bin/false",
		"-q",
		"/main",
		"main..other",
		"branch with space",
		"bad:ref",
	}
	for _, ref := range invalid {
		if err := validateBaseRef(ref); err == nil {
			t.Errorf("expected validateBaseRef(%q) to fail, got nil", ref)
		}
	}

	valid := []string{
		"main",
		"release/v3.0",
		"feature/my-branch_1",
	}
	for _, ref := range valid {
		if err := validateBaseRef(ref); err != nil {
			t.Errorf("expected validateBaseRef(%q) to succeed, got: %v", ref, err)
		}
	}
}

func TestChangedFilesFilterFind_SubdirectoryWithRepoRoot(t *testing.T) {
	repoRoot := t.TempDir()
	subDir := filepath.Join(repoRoot, "services", "api")
	if err := os.MkdirAll(subDir, 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "config.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "untouched.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	chdirInTest(t, subDir)

	inner := &mockFinder{
		files: []finder.FileMetadata{
			{Name: "config.json", Path: "config.json"},
			{Name: "untouched.json", Path: "untouched.json"},
		},
	}

	f := &ChangedFilesFilter{
		Inner:    inner,
		Changed:  map[string]struct{}{"services/api/config.json": {}},
		RepoRoot: repoRoot,
	}

	got, err := f.Find()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Name != "config.json" {
		t.Fatalf("expected [config.json], got %+v", got)
	}
}

func TestGetChangedFiles_NonASCIIAndShallowDetachedCheckout(t *testing.T) {
	root := t.TempDir()
	originDir := filepath.Join(root, "origin")
	if err := os.MkdirAll(filepath.Join(originDir, "configs"), 0o750); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	runGitTestCmd(t, originDir, "init", "-b", "main")
	runGitTestCmd(t, originDir, "config", "user.email", "test@example.com")
	runGitTestCmd(t, originDir, "config", "user.name", "Test")

	if err := os.WriteFile(filepath.Join(originDir, "configs", "base.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	runGitTestCmd(t, originDir, "add", ".")
	runGitTestCmd(t, originDir, "commit", "-m", "m1")

	// Create PR branch with 2 commits touching a non-ASCII path and a spaced path.
	runGitTestCmd(t, originDir, "checkout", "-b", "feat")
	if err := os.WriteFile(filepath.Join(originDir, "configs", "région.json"), []byte(`{"v":1}`), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	runGitTestCmd(t, originDir, "add", ".")
	runGitTestCmd(t, originDir, "commit", "-m", "b1")

	if err := os.WriteFile(filepath.Join(originDir, "configs", "with space.yaml"), []byte("a: 1\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	runGitTestCmd(t, originDir, "add", ".")
	runGitTestCmd(t, originDir, "commit", "-m", "b2")
	featSHA := runGitTestCmd(t, originDir, "rev-parse", "HEAD")

	// Advance main independently so three-dot merge-base semantics are exercised.
	runGitTestCmd(t, originDir, "checkout", "main")
	if err := os.WriteFile(filepath.Join(originDir, "configs", "main-only.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	runGitTestCmd(t, originDir, "add", ".")
	runGitTestCmd(t, originDir, "commit", "-m", "m2")

	// Simulate actions/checkout@v4 default shallow detached PR checkout (depth=1, no origin/main ref).
	shallowDir := filepath.Join(root, "shallow")
	if err := os.MkdirAll(shallowDir, 0o750); err != nil {
		t.Fatalf("MkdirAll(shallow): %v", err)
	}
	runGitTestCmd(t, shallowDir, "init", "-b", "main")
	runGitTestCmd(t, shallowDir, "remote", "add", "origin", "file://"+filepath.ToSlash(originDir))
	runGitTestCmd(t, shallowDir, "fetch", "--no-tags", "--depth=1", "origin", "+"+featSHA+":refs/remotes/pull/1/merge")
	runGitTestCmd(t, shallowDir, "checkout", "--detach", "refs/remotes/pull/1/merge")

	t.Setenv("GITHUB_BASE_REF", "main")
	chdirInTest(t, shallowDir)

	changed, err := GetChangedFiles()
	if err != nil {
		t.Fatalf("GetChangedFiles() on shallow detached checkout failed: %v", err)
	}

	if _, ok := changed["configs/région.json"]; !ok {
		t.Errorf("expected raw UTF-8 path 'configs/région.json' in changed set, got: %v", changed)
	}
	if _, ok := changed["configs/with space.yaml"]; !ok {
		t.Errorf("expected 'configs/with space.yaml' in changed set, got: %v", changed)
	}
	if _, ok := changed["configs/main-only.json"]; ok {
		t.Errorf("did not expect base-branch-only file 'configs/main-only.json' in three-dot PR diff: %v", changed)
	}
}
