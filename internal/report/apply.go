package report

import "strings"

const (
	rulesStart = "<!-- receipts:start -->"
	rulesEnd   = "<!-- receipts:end -->"
)

// Apply puts the rules into an instructions file such as CLAUDE.md, inside a
// marked block. Running it again replaces that block and leaves the rest of the
// file as it was.
func Apply(file, rules string) string {
	block := rulesStart + "\n" + strings.TrimSpace(rules) + "\n" + rulesEnd
	before, rest, found := strings.Cut(file, rulesStart)
	if found {
		if _, after, closed := strings.Cut(rest, rulesEnd); closed {
			return before + block + after
		}
	}
	if file = strings.TrimRight(file, "\n"); file != "" {
		file += "\n\n"
	}
	return file + block + "\n"
}
