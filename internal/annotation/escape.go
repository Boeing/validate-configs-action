package annotation

import "strings"

type commandProperty struct {
	name  string
	value string
}

// EscapeAnnotation escapes special characters for GitHub Actions workflow commands.
// Order matters: % must be escaped first so that the %0A and %0D replacements
// are not double-escaped.
func EscapeAnnotation(s string) string {
	s = strings.ReplaceAll(s, "%", "%25")
	s = strings.ReplaceAll(s, "\n", "%0A")
	s = strings.ReplaceAll(s, "\r", "%0D")
	return s
}

// EscapeProperty escapes special characters in GitHub Actions workflow command
// property values.
func EscapeProperty(s string) string {
	s = EscapeAnnotation(s)
	s = strings.ReplaceAll(s, ":", "%3A")
	s = strings.ReplaceAll(s, ",", "%2C")
	return s
}

func formatWorkflowCommand(command string, properties []commandProperty, message string) string {
	var b strings.Builder
	b.WriteString("::")
	b.WriteString(command)
	if len(properties) > 0 {
		b.WriteByte(' ')
	}
	for i, property := range properties {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(property.name)
		b.WriteByte('=')
		b.WriteString(EscapeProperty(property.value))
	}
	b.WriteString("::")
	b.WriteString(EscapeAnnotation(message))
	return b.String()
}
