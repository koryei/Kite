package runlog

import "regexp"

// Logs can carry keys, webhook links and personal details. They are removed
// before anything leaves the machine.
var redactions = []struct {
	pattern *regexp.Regexp
	with    string
}{
	{regexp.MustCompile(`https://[^\s"]*(discord(app)?\.com/api/webhooks|api\.telegram\.org|hooks\.slack\.com)[^\s"]*`), "[webhook]"},
	{regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._\-]{12,}`), "Bearer [secret]"},
	{regexp.MustCompile(`\b(sk|sq|subq|ghp|gho|xoxb|AKIA)[-_A-Za-z0-9]{16,}`), "[secret]"},
	{regexp.MustCompile(`(?i)\b([A-Z0-9_]*(KEY|TOKEN|SECRET|PASSWORD)[A-Z0-9_]*)=[^\s"]+`), "$1=[secret]"},
	{regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`), "[email]"},
	{regexp.MustCompile(`\b(\d{1,3}\.){3}\d{1,3}\b`), "[ip]"},
	{regexp.MustCompile(`/(home|Users)/[^/\s"]+`), "/$1/[user]"},
}

// Redact returns line with secrets and personal details replaced.
func Redact(line string) string {
	for _, r := range redactions {
		line = r.pattern.ReplaceAllString(line, r.with)
	}
	return line
}
