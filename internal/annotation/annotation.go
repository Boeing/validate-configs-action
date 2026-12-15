package annotation

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Boeing/config-file-validator/v3/pkg/reporter"
)

// StripWorkspacePrefix removes the active GitHub Actions workspace directory
// prefix ($GITHUB_WORKSPACE on composite runners, or /github/workspace/ on
// container runners) from file paths so annotations resolve relative to the
// repository root.
func StripWorkspacePrefix(path string) string {
	if path == "" {
		return ""
	}
	if ws := os.Getenv("GITHUB_WORKSPACE"); ws != "" {
		if stripped, ok := stripDirPrefix(path, ws); ok {
			return stripped
		}
		if resolved, err := filepath.EvalSymlinks(ws); err == nil && resolved != ws {
			if stripped, ok := stripDirPrefix(path, resolved); ok {
				return stripped
			}
		}
	}
	return strings.TrimPrefix(path, "/github/workspace/")
}

func stripDirPrefix(path, ws string) (string, bool) {
	if os.PathSeparator == '\\' || isWindowsDrivePath(ws) {
		wsNorm := strings.TrimRight(strings.ReplaceAll(ws, "\\", "/"), "/")
		if wsNorm == "" {
			return "", false
		}
		pathNorm := strings.ReplaceAll(path, "\\", "/")
		prefix := wsNorm + "/"
		if strings.HasPrefix(pathNorm, prefix) {
			return strings.TrimPrefix(pathNorm, prefix), true
		}
		return "", false
	}

	wsNorm := strings.TrimRight(ws, "/")
	if wsNorm == "" {
		return "", false
	}
	prefix := wsNorm + "/"
	if strings.HasPrefix(path, prefix) {
		return strings.TrimPrefix(path, prefix), true
	}
	return "", false
}

func isWindowsDrivePath(p string) bool {
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}

// EmitAnnotations writes GitHub Actions annotations for non-passing reports.
// formatCheckMode controls how format issues are reported:
//   - "warn": format issues emit ::warning
//   - "strict": format issues emit ::error
//   - "off": format issues are skipped entirely
//
// TODO: accept io.Writer for testability instead of writing to os.Stdout directly.
func EmitAnnotations(reports []reporter.Report, formatCheckMode string) {
	for i := range reports {
		if reports[i].Status == reporter.StatusPass {
			continue
		}

		path := StripWorkspacePrefix(reports[i].FilePath)

		for _, issue := range reports[i].Issues {
			// In off mode, skip format issues entirely.
			if issue.Type == reporter.IssueTypeFormat && formatCheckMode == "off" {
				continue
			}

			level := "error"
			if issue.Type == reporter.IssueTypeFormat && formatCheckMode == "warn" {
				level = "warning"
			}

			title := classifyIssue(issue.Type)
			line := issue.Line
			if line == 0 {
				line = 1
			}

			properties := []commandProperty{
				{name: "file", value: path},
				{name: "title", value: title},
				{name: "line", value: fmt.Sprintf("%d", line)},
			}
			if issue.Column > 0 {
				properties = append(properties, commandProperty{
					name:  "col",
					value: fmt.Sprintf("%d", issue.Column),
				})
			}
			fmt.Println(formatWorkflowCommand(level, properties, issue.Message))
		}
	}
}

// EmitNotes writes GitHub Actions notice annotations for report notes.
func EmitNotes(reports []reporter.Report) {
	for i := range reports {
		if len(reports[i].Notes) == 0 {
			continue
		}
		path := StripWorkspacePrefix(reports[i].FilePath)
		for _, note := range reports[i].Notes {
			properties := []commandProperty{
				{name: "file", value: path},
				{name: "title", value: "Note"},
			}
			fmt.Println(formatWorkflowCommand("notice", properties, note))
		}
	}
}

// classifyIssue maps a v3 IssueType to a human-readable annotation title.
func classifyIssue(t reporter.IssueType) string {
	switch t {
	case reporter.IssueTypeSyntax:
		return "Syntax Error"
	case reporter.IssueTypeSchema:
		return "Schema Error"
	case reporter.IssueTypeFormat:
		return "Formatting"
	default:
		return "Validation Error"
	}
}
