// Package redact strips secrets and personal details from history text before
// anything else in the program sees it, so they can never reach the model or a
// report.
package redact

import "regexp"

var rules = []struct {
	pattern *regexp.Regexp
	replace string
}{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`), "[private-key]"},
	{regexp.MustCompile(`https://(?:ptb\.|canary\.)?discord(?:app)?\.com/api/webhooks/\S+`), "[webhook]"},
	{regexp.MustCompile(`https://hooks\.slack\.com/\S+`), "[webhook]"},
	{regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/=-]{12,}`), "Bearer [secret]"},
	{regexp.MustCompile(`\b(?:sk|rk|pk)[-_][A-Za-z0-9_-]{16,}`), "[secret]"},
	{regexp.MustCompile(`\b(?:ghp|gho|ghs|github_pat)_[A-Za-z0-9_]{20,}`), "[secret]"},
	{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`), "[secret]"},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`), "[secret]"},
	{regexp.MustCompile(`(?i)\b([A-Z0-9_]*(?:API_KEY|TOKEN|SECRET|PASSWORD|PASSWD)[A-Z0-9_]*)(\s*[=:]\s*)["']?[^\s"'$]{8,}["']?`), "$1$2[secret]"},
	{regexp.MustCompile(`([a-z]+://[^/\s:@]+):[^/\s@]+@`), "$1:[secret]@"},
	{regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`), "[email]"},
	{regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`), "[ip]"},
	{regexp.MustCompile(`(/home/|/Users/|C:\\Users\\)[^/\\\s"']+`), "${1}user"},
}

// Text returns s with secrets and personal details replaced by placeholders.
func Text(s string) string {
	for _, r := range rules {
		s = r.pattern.ReplaceAllString(s, r.replace)
	}
	return s
}
