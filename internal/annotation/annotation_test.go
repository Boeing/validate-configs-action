package annotation

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Boeing/config-file-validator/v3/pkg/reporter"
)

// captureStdout redirects os.Stdout to a pipe, runs fn, and returns whatever
// was written to stdout as a string.
func captureStdout(fn func()) string {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	fn()
	w.Close() //nolint:errcheck,gosec // test helper, pipe close error is non-critical
	out, _ := io.ReadAll(r)
	os.Stdout = old
	return string(out)
}

// ---------------------------------------------------------------------------
// EscapeAnnotation
// ---------------------------------------------------------------------------

func TestEscapeAnnotation(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "newline", in: "line1\nline2", want: "line1%0Aline2"},
		{name: "carriage_return", in: "a\rb", want: "a%0Db"},
		{name: "crlf", in: "a\r\nb", want: "a%0D%0Ab"},
		{name: "clean_string", in: "no special chars", want: "no special chars"},
		{name: "empty_string", in: "", want: ""},
		{name: "multiple_newlines", in: "a\nb\nc", want: "a%0Ab%0Ac"},
		{name: "only_newline", in: "\n", want: "%0A"},
		{name: "only_cr", in: "\r", want: "%0D"},
		{name: "percent_escaped_first", in: "100% done", want: "100%25 done"},
		{name: "literal_percent_0A", in: "has %0A literal", want: "has %250A literal"},
		{name: "only_percent", in: "%", want: "%25"},
		{name: "percent_and_newline", in: "50%\n", want: "50%25%0A"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := EscapeAnnotation(tt.in)
			if got != tt.want {
				t.Errorf("EscapeAnnotation(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// EscapeProperty
// ---------------------------------------------------------------------------

func TestEscapeProperty(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "colon", in: "dir:file.yml", want: "dir%3Afile.yml"},
		{name: "comma", in: "dir,file.yml", want: "dir%2Cfile.yml"},
		{name: "workflow_command_injection", in: "bad\n::error file=x::owned", want: "bad%0A%3A%3Aerror file=x%3A%3Aowned"},
		{name: "all_special_characters", in: "50%,\r\n:", want: "50%25%2C%0D%0A%3A"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EscapeProperty(tt.in); got != tt.want {
				t.Errorf("EscapeProperty(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// StripWorkspacePrefix
// ---------------------------------------------------------------------------

func TestStripWorkspacePrefix(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "with_prefix",
			in:   "/github/workspace/src/config.json",
			want: "src/config.json",
		},
		{
			name: "without_prefix",
			in:   "src/config.json",
			want: "src/config.json",
		},
		{
			name: "exact_prefix",
			in:   "/github/workspace/",
			want: "",
		},
		{
			name: "empty",
			in:   "",
			want: "",
		},
		{
			name: "similar_but_not_prefix",
			in:   "/github/workspace-extra/foo.yaml",
			want: "/github/workspace-extra/foo.yaml",
		},
		{
			name: "double_prefix",
			in:   "/github/workspace//github/workspace/bar.json",
			want: "/github/workspace/bar.json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := StripWorkspacePrefix(tt.in)
			if got != tt.want {
				t.Errorf("StripWorkspacePrefix(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestStripWorkspacePrefix_GitHubWorkspaceEnv(t *testing.T) {
	tests := []struct {
		name      string
		workspace string
		in        string
		want      string
	}{
		{
			name:      "linux_composite_runner",
			workspace: "/home/runner/work/my-repo/my-repo",
			in:        "/home/runner/work/my-repo/my-repo/configs/app.yaml",
			want:      "configs/app.yaml",
		},
		{
			name:      "macos_composite_runner_with_trailing_slash",
			workspace: "/Users/runner/work/my-repo/my-repo/",
			in:        "/Users/runner/work/my-repo/my-repo/sub/settings.json",
			want:      "sub/settings.json",
		},
		{
			name:      "windows_composite_runner",
			workspace: `D:\a\my-repo\my-repo`,
			in:        `D:\a\my-repo\my-repo\configs\app.yaml`,
			want:      "configs/app.yaml",
		},
		{
			name:      "sibling_directory_not_stripped",
			workspace: "/home/runner/work/my-repo/my-repo",
			in:        "/home/runner/work/my-repo/my-repo-extra/configs/app.yaml",
			want:      "/home/runner/work/my-repo/my-repo-extra/configs/app.yaml",
		},
		{
			name:      "root_workspace_ignored_safely",
			workspace: "/",
			in:        "/repo/bad.yaml",
			want:      "/repo/bad.yaml",
		},
		{
			name:      "docker_prefix_still_stripped_as_fallback",
			workspace: "/home/runner/work/my-repo/my-repo",
			in:        "/github/workspace/src/config.json",
			want:      "src/config.json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GITHUB_WORKSPACE", tt.workspace)
			got := StripWorkspacePrefix(tt.in)
			if got != tt.want {
				t.Errorf("StripWorkspacePrefix(%q) with GITHUB_WORKSPACE=%q = %q, want %q", tt.in, tt.workspace, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// EmitAnnotations
// ---------------------------------------------------------------------------

func TestEmitAnnotations(t *testing.T) {
	t.Run("single_syntax_error", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "/github/workspace/cfg/app.yaml",
				FileName: "app.yaml",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "unexpected indent", Line: 3, Column: 14},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		want := "::error file=cfg/app.yaml,title=Syntax Error,line=3,col=14::unexpected indent\n"
		if out != want {
			t.Errorf("EmitAnnotations() =\n  %q\nwant\n  %q", out, want)
		}
	})

	t.Run("path_cannot_inject_workflow_command", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "/github/workspace/dir/a,b:c%\n::error::owned.yml",
				FileName: "owned.yml",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "bad token", Line: 1},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		want := "::error file=dir/a%2Cb%3Ac%25%0A%3A%3Aerror%3A%3Aowned.yml,title=Syntax Error,line=1::bad token\n"
		if out != want {
			t.Errorf("EmitAnnotations() =\n  %q\nwant\n  %q", out, want)
		}
	})

	t.Run("schema_error", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "config.json",
				FileName: "config.json",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSchema, Message: "missing required field 'name'", Line: 10, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		// Column is 0 so no ,col= segment
		want := "::error file=config.json,title=Schema Error,line=10::missing required field 'name'\n"
		if out != want {
			t.Errorf("EmitAnnotations() =\n  %q\nwant\n  %q", out, want)
		}
	})

	t.Run("format_issue", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "style.json",
				FileName: "style.json",
				Status:   reporter.StatusUnformatted,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeFormat, Message: "incorrect indentation", Line: 5, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		want := "::error file=style.json,title=Formatting,line=5::incorrect indentation\n"
		if out != want {
			t.Errorf("EmitAnnotations() =\n  %q\nwant\n  %q", out, want)
		}
	})

	t.Run("status_pass_skipped", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "good.json",
				FileName: "good.json",
				Status:   reporter.StatusPass,
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		if out != "" {
			t.Errorf("expected no output for passing report, got %q", out)
		}
	})

	t.Run("line_zero_defaults_to_1", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "bad.ini",
				FileName: "bad.ini",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "unknown format", Line: 0, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		want := "::error file=bad.ini,title=Syntax Error,line=1::unknown format\n"
		if out != want {
			t.Errorf("EmitAnnotations() =\n  %q\nwant\n  %q", out, want)
		}
	})

	t.Run("column_gt_zero_includes_col", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "x.json",
				FileName: "x.json",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "bad token", Line: 7, Column: 12},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		if !strings.Contains(out, ",col=12") {
			t.Errorf("expected col=12 in output, got:\n%s", out)
		}
	})

	t.Run("column_zero_omits_col", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "x.json",
				FileName: "x.json",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "bad token", Line: 7, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		if strings.Contains(out, "col=") {
			t.Errorf("expected no col= for Column=0, got:\n%s", out)
		}
	})

	t.Run("nil_reports_no_output", func(t *testing.T) {
		out := captureStdout(func() { EmitAnnotations(nil, "strict") })
		if out != "" {
			t.Errorf("expected no output for nil reports, got %q", out)
		}
	})

	t.Run("empty_reports_no_output", func(t *testing.T) {
		out := captureStdout(func() { EmitAnnotations([]reporter.Report{}, "strict") })
		if out != "" {
			t.Errorf("expected no output for empty reports, got %q", out)
		}
	})

	t.Run("multiple_issues_on_same_report", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "app.json",
				FileName: "app.json",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSchema, Message: "type mismatch", Line: 4, Column: 12},
					{Type: reporter.IssueTypeSchema, Message: "min length", Line: 4, Column: 12},
					{Type: reporter.IssueTypeSyntax, Message: "trailing comma", Line: 10, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		// Each issue produces its own ::error line — no coalescing in v3
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 3 {
			t.Errorf("expected 3 ::error lines, got %d:\n%s", len(lines), out)
		}
		if !strings.Contains(lines[0], "type mismatch") {
			t.Errorf("first line should contain 'type mismatch', got %q", lines[0])
		}
		if !strings.Contains(lines[1], "min length") {
			t.Errorf("second line should contain 'min length', got %q", lines[1])
		}
		if !strings.Contains(lines[2], "trailing comma") {
			t.Errorf("third line should contain 'trailing comma', got %q", lines[2])
		}
	})

	t.Run("workspace_prefix_stripped", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "/github/workspace/deep/config.yml",
				FileName: "config.yml",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "oops", Line: 1, Column: 1},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		if strings.Contains(out, "/github/workspace/") {
			t.Errorf("workspace prefix should be stripped, got:\n%s", out)
		}
		if !strings.Contains(out, "file=deep/config.yml") {
			t.Errorf("expected stripped path in output, got:\n%s", out)
		}
	})

	t.Run("message_newlines_escaped", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "f.json",
				FileName: "f.json",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "line1\nline2", Line: 1, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		if !strings.Contains(out, "line1%0Aline2") {
			t.Errorf("expected escaped newline in message, got:\n%s", out)
		}
		// The only raw newline should be the trailing \n from Println
		body := strings.TrimSuffix(out, "\n")
		if strings.Contains(body, "\n") {
			t.Errorf("raw newline found in annotation body:\n%s", out)
		}
	})

	t.Run("multiple_reports_mixed_statuses", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "a.json",
				FileName: "a.json",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "bad token", Line: 1, Column: 5},
				},
			},
			{
				FilePath: "b.json",
				FileName: "b.json",
				Status:   reporter.StatusPass,
			},
			{
				FilePath: "c.yaml",
				FileName: "c.yaml",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "indent error", Line: 3, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 2 {
			t.Errorf("expected 2 annotation lines, got %d:\n%s", len(lines), out)
		}
		if !strings.Contains(lines[0], "a.json") {
			t.Errorf("first annotation should be for a.json, got:\n%s", lines[0])
		}
		if !strings.Contains(lines[1], "c.yaml") {
			t.Errorf("second annotation should be for c.yaml, got:\n%s", lines[1])
		}
	})

	t.Run("fail_with_no_issues_emits_nothing", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "empty.json",
				FileName: "empty.json",
				Status:   reporter.StatusFail,
				Issues:   nil,
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		if out != "" {
			t.Errorf("expected no output for failed report with no issues, got %q", out)
		}
	})

	t.Run("format_issue_warn_mode", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "style.json",
				FileName: "style.json",
				Status:   reporter.StatusUnformatted,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeFormat, Message: "incorrect indentation", Line: 5, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "warn") })

		want := "::warning file=style.json,title=Formatting,line=5::incorrect indentation\n"
		if out != want {
			t.Errorf("EmitAnnotations(warn) =\n  %q\nwant\n  %q", out, want)
		}
	})

	t.Run("format_issue_strict_mode", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "style.json",
				FileName: "style.json",
				Status:   reporter.StatusUnformatted,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeFormat, Message: "incorrect indentation", Line: 5, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "strict") })

		want := "::error file=style.json,title=Formatting,line=5::incorrect indentation\n"
		if out != want {
			t.Errorf("EmitAnnotations(strict) =\n  %q\nwant\n  %q", out, want)
		}
	})

	t.Run("format_issue_off_mode", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "style.json",
				FileName: "style.json",
				Status:   reporter.StatusUnformatted,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeFormat, Message: "incorrect indentation", Line: 5, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "off") })

		if out != "" {
			t.Errorf("expected no output for format issues in off mode, got %q", out)
		}
	})

	t.Run("syntax_error_ignores_format_mode", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "broken.yaml",
				FileName: "broken.yaml",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "unexpected indent", Line: 3, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "warn") })

		want := "::error file=broken.yaml,title=Syntax Error,line=3::unexpected indent\n"
		if out != want {
			t.Errorf("syntax errors should always be ::error regardless of format mode:\n  got  %q\n  want %q", out, want)
		}
	})

	t.Run("mixed_fail_and_format_warn", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "broken.yaml",
				FileName: "broken.yaml",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "bad syntax", Line: 1, Column: 0},
				},
			},
			{
				FilePath: "messy.json",
				FileName: "messy.json",
				Status:   reporter.StatusUnformatted,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeFormat, Message: "wrong indent", Line: 2, Column: 0},
				},
			},
		}
		out := captureStdout(func() { EmitAnnotations(reports, "warn") })

		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 annotation lines, got %d:\n%s", len(lines), out)
		}
		if !strings.HasPrefix(lines[0], "::error ") {
			t.Errorf("first line (syntax) should be ::error, got:\n%s", lines[0])
		}
		if !strings.HasPrefix(lines[1], "::warning ") {
			t.Errorf("second line (format) should be ::warning in warn mode, got:\n%s", lines[1])
		}
	})
}

// ---------------------------------------------------------------------------
// EmitNotes
// ---------------------------------------------------------------------------

func TestEmitNotes(t *testing.T) {
	t.Run("single_note", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "/github/workspace/pkg/app.json",
				FileName: "app.json",
				Status:   reporter.StatusPass,
				Notes:    []string{"schema validation skipped: no schema found"},
			},
		}
		out := captureStdout(func() { EmitNotes(reports) })

		want := "::notice file=pkg/app.json,title=Note::schema validation skipped: no schema found\n"
		if out != want {
			t.Errorf("EmitNotes() =\n  %q\nwant\n  %q", out, want)
		}
	})

	t.Run("no_notes_skipped", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "a.json",
				FileName: "a.json",
				Status:   reporter.StatusPass,
				Notes:    nil,
			},
			{
				FilePath: "b.yaml",
				FileName: "b.yaml",
				Status:   reporter.StatusFail,
				Notes:    []string{},
			},
		}
		out := captureStdout(func() { EmitNotes(reports) })

		if out != "" {
			t.Errorf("expected no output for reports without notes, got %q", out)
		}
	})

	t.Run("multiple_notes_multiple_reports", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "first.yml",
				FileName: "first.yml",
				Status:   reporter.StatusPass,
				Notes:    []string{"note A", "note B"},
			},
			{
				FilePath: "second.yml",
				FileName: "second.yml",
				Status:   reporter.StatusFail,
				Notes:    []string{"note C"},
			},
		}
		out := captureStdout(func() { EmitNotes(reports) })

		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 3 {
			t.Errorf("expected 3 notice lines, got %d:\n%s", len(lines), out)
		}
		if !strings.Contains(lines[0], "note A") {
			t.Errorf("first line should contain 'note A', got %q", lines[0])
		}
		if !strings.Contains(lines[1], "note B") {
			t.Errorf("second line should contain 'note B', got %q", lines[1])
		}
		if !strings.Contains(lines[2], "note C") {
			t.Errorf("third line should contain 'note C', got %q", lines[2])
		}
	})

	t.Run("note_with_newline_escaped", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "x.json",
				FileName: "x.json",
				Status:   reporter.StatusPass,
				Notes:    []string{"line1\nline2"},
			},
		}
		out := captureStdout(func() { EmitNotes(reports) })

		if !strings.Contains(out, "%0A") {
			t.Errorf("expected escaped newline in note, got:\n%s", out)
		}
		// Raw newline should not appear inside the annotation body (only the trailing \n from Println)
		body := strings.TrimSuffix(out, "\n")
		if strings.Contains(body, "\n") {
			t.Errorf("raw newline found in annotation body:\n%s", out)
		}
	})

	t.Run("nil_reports_no_output", func(t *testing.T) {
		out := captureStdout(func() { EmitNotes(nil) })
		if out != "" {
			t.Errorf("expected no output for nil reports, got %q", out)
		}
	})

	t.Run("workspace_prefix_stripped_in_notes", func(t *testing.T) {
		reports := []reporter.Report{
			{
				FilePath: "/github/workspace/sub/config.ini",
				FileName: "config.ini",
				Status:   reporter.StatusPass,
				Notes:    []string{"some note"},
			},
		}
		out := captureStdout(func() { EmitNotes(reports) })

		if strings.Contains(out, "/github/workspace/") {
			t.Errorf("workspace prefix should be stripped, got:\n%s", out)
		}
		if !strings.Contains(out, "file=sub/config.ini") {
			t.Errorf("expected stripped path, got:\n%s", out)
		}
	})

	t.Run("github_workspace_stripped_and_escaped_in_notes_and_annotations", func(t *testing.T) {
		t.Setenv("GITHUB_WORKSPACE", "/home/runner/work/repo/repo")
		craftedPath := "/home/runner/work/repo/repo/configs/a,title=Spoofed,line=99::fake\n::notice file=README.md::injected.json"
		reports := []reporter.Report{
			{
				FilePath: craftedPath,
				FileName: "injected.json",
				Status:   reporter.StatusFail,
				Issues: []reporter.Issue{
					{Type: reporter.IssueTypeSyntax, Message: "invalid character", Line: 2, Column: 4},
				},
				Notes: []string{"schema skipped"},
			},
		}

		errOut := captureStdout(func() { EmitAnnotations(reports, "strict") })
		wantErr := "::error file=configs/a%2Ctitle=Spoofed%2Cline=99%3A%3Afake%0A%3A%3Anotice file=README.md%3A%3Ainjected.json,title=Syntax Error,line=2,col=4::invalid character\n"
		if errOut != wantErr {
			t.Errorf("EmitAnnotations() =\n  %q\nwant\n  %q", errOut, wantErr)
		}

		noteOut := captureStdout(func() { EmitNotes(reports) })
		wantNote := "::notice file=configs/a%2Ctitle=Spoofed%2Cline=99%3A%3Afake%0A%3A%3Anotice file=README.md%3A%3Ainjected.json,title=Note::schema skipped\n"
		if noteOut != wantNote {
			t.Errorf("EmitNotes() =\n  %q\nwant\n  %q", noteOut, wantNote)
		}
	})
}
