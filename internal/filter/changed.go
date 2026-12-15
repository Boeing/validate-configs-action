package filter

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Boeing/config-file-validator/v3/pkg/finder"
)

// ChangedFilesFilter wraps a FileFinder and filters results to only changed files.
// RepoRoot specifies the Git working-tree root that Changed keys are relative to;
// when empty, Find falls back to the current working directory.
type ChangedFilesFilter struct {
	Inner    finder.FileFinder
	Changed  map[string]struct{}
	RepoRoot string
}

// Find returns only files that appear in the Changed set.
func (f *ChangedFilesFilter) Find() ([]finder.FileMetadata, error) {
	all, err := f.Inner.Find()
	if err != nil {
		return nil, err
	}

	baseDir := f.RepoRoot
	if baseDir == "" {
		if wd, wdErr := os.Getwd(); wdErr == nil {
			baseDir = wd
		}
	}
	if baseDir != "" {
		baseDir = canonicalizePath(baseDir)
	}

	var filtered []finder.FileMetadata
	for _, file := range all {
		rel := file.Path
		if baseDir != "" {
			abs := canonicalizePath(file.Path)
			if r, relErr := filepath.Rel(baseDir, abs); relErr == nil {
				rel = r
			}
		}
		_, ok := f.Changed[filepath.ToSlash(rel)]
		if !ok {
			_, ok = f.Changed[rel]
		}
		if ok {
			filtered = append(filtered, file)
		}
	}
	return filtered, nil
}

// canonicalizePath resolves p to an absolute path and evaluates symlinks on the
// deepest existing ancestor so paths from os.Getwd() and git rev-parse
// --show-toplevel share a consistent root even when temp directories traverse
// symlinks (for example /var -> /private/var on macOS).
func canonicalizePath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}

	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved
		}
	}
}

// GetRepoRoot returns the top-level directory of the current Git working tree.
func GetRepoRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func validateBaseRef(baseBranch string) error {
	if baseBranch == "" {
		return fmt.Errorf("GITHUB_BASE_REF not set (not a pull request?)")
	}
	if strings.HasPrefix(baseBranch, "-") {
		return fmt.Errorf("invalid GITHUB_BASE_REF %q: must not start with '-'", baseBranch)
	}
	if strings.HasPrefix(baseBranch, "/") {
		return fmt.Errorf("invalid GITHUB_BASE_REF %q: not a valid branch name", baseBranch)
	}
	if err := exec.Command("git", "check-ref-format", "refs/heads/"+baseBranch).Run(); err != nil {
		return fmt.Errorf("invalid GITHUB_BASE_REF %q: not a valid branch name", baseBranch)
	}
	return nil
}

// GetChangedFiles uses git to determine which files changed in the current PR.
func GetChangedFiles() (map[string]struct{}, error) {
	baseBranch := os.Getenv("GITHUB_BASE_REF")
	if err := validateBaseRef(baseBranch); err != nil {
		return nil, err
	}

	// Docker containers run as root but the workspace is owned by the runner user.
	// Only modify global git config when running in GitHub Actions to avoid
	// polluting the developer's local ~/.gitconfig.
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		safe := exec.Command("git", "config", "--global", "--add", "safe.directory", "/github/workspace")
		_ = safe.Run() // best-effort; non-fatal if it fails
	}

	trackingRef := "refs/remotes/origin/" + baseBranch
	refspec := "+refs/heads/" + baseBranch + ":" + trackingRef

	fetch := exec.Command("git", "fetch", "--no-tags", "origin", "--", refspec)
	fetch.Stderr = os.Stderr
	if err := fetch.Run(); err != nil {
		return nil, fmt.Errorf("git fetch: %w", err)
	}

	if err := ensureMergeBase(trackingRef, refspec); err != nil {
		return nil, err
	}

	cmd := exec.Command("git", "diff", "-z", "--name-only", trackingRef+"...HEAD")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}

	changed := make(map[string]struct{})
	for _, entry := range strings.Split(string(out), "\x00") {
		if entry != "" {
			changed[filepath.ToSlash(entry)] = struct{}{}
		}
	}
	return changed, nil
}

func ensureMergeBase(trackingRef, refspec string) error {
	if exec.Command("git", "merge-base", trackingRef, "HEAD").Run() == nil {
		return nil
	}

	shallowOut, err := exec.Command("git", "rev-parse", "--is-shallow-repository").Output()
	if err != nil {
		return fmt.Errorf("git rev-parse --is-shallow-repository: %w", err)
	}
	if strings.TrimSpace(string(shallowOut)) != "true" {
		return nil
	}

	unshallow := exec.Command("git", "fetch", "--no-tags", "--unshallow", "origin")
	unshallow.Stderr = os.Stderr
	_ = unshallow.Run()
	if exec.Command("git", "merge-base", trackingRef, "HEAD").Run() == nil {
		return nil
	}

	headOut, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	headSHA := strings.TrimSpace(string(headOut))
	unshallowHead := exec.Command("git", "fetch", "--no-tags", "--unshallow", "origin", "--", headSHA, refspec)
	unshallowHead.Stderr = os.Stderr
	if err := unshallowHead.Run(); err != nil {
		return fmt.Errorf("git fetch --unshallow: %w", err)
	}
	return nil
}
