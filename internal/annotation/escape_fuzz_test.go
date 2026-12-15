package annotation

import (
	"strings"
	"testing"
)

func FuzzFormatWorkflowCommand(f *testing.F) {
	f.Add("config.json", "unexpected token")
	f.Add("dir/a,b:c%name.yml", "100%\ninvalid")
	f.Add("bad\n::error file=owned::injected.yml", "line one\r\nline two")
	f.Add("unicøde/設定.yaml", "invalid value: 🛩️")

	f.Fuzz(func(t *testing.T, path, message string) {
		command := formatWorkflowCommand(
			"error",
			[]commandProperty{
				{name: "file", value: path},
				{name: "title", value: "Syntax Error"},
				{name: "line", value: "1"},
			},
			message,
		)

		if strings.ContainsAny(command, "\r\n") {
			t.Fatalf("command contains an unescaped line break: %q", command)
		}
		if got := strings.Count(command+"\n", "\n"); got != 1 {
			t.Fatalf("command produced %d physical lines: %q", got, command)
		}

		const prefix = "::error "
		if !strings.HasPrefix(command, prefix) {
			t.Fatalf("command = %q, want prefix %q", command, prefix)
		}
		headerAndMessage := strings.TrimPrefix(command, prefix)
		header, encodedMessage, ok := strings.Cut(headerAndMessage, "::")
		if !ok {
			t.Fatalf("command has no message delimiter: %q", command)
		}

		properties := make(map[string]string)
		for _, field := range strings.Split(header, ",") {
			name, value, ok := strings.Cut(field, "=")
			if !ok {
				t.Fatalf("malformed property %q in command %q", field, command)
			}
			if _, exists := properties[name]; exists {
				t.Fatalf("duplicate property %q in command %q", name, command)
			}
			properties[name] = unescapeProperty(value)
		}

		if len(properties) != 3 {
			t.Fatalf("properties = %#v, want exactly 3", properties)
		}
		if got := properties["file"]; got != path {
			t.Fatalf("decoded file = %q, want %q", got, path)
		}
		if got := properties["title"]; got != "Syntax Error" {
			t.Fatalf("decoded title = %q, want %q", got, "Syntax Error")
		}
		if got := properties["line"]; got != "1" {
			t.Fatalf("decoded line = %q, want %q", got, "1")
		}
		if got := unescapeAnnotation(encodedMessage); got != message {
			t.Fatalf("decoded message = %q, want %q", got, message)
		}
	})
}

func unescapeProperty(s string) string {
	s = strings.ReplaceAll(s, "%3A", ":")
	s = strings.ReplaceAll(s, "%2C", ",")
	return unescapeAnnotation(s)
}

func unescapeAnnotation(s string) string {
	s = strings.ReplaceAll(s, "%0D", "\r")
	s = strings.ReplaceAll(s, "%0A", "\n")
	s = strings.ReplaceAll(s, "%25", "%")
	return s
}
