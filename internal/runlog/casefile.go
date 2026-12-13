package runlog

import "strings"

// bytesPerToken is a cautious estimate for logs full of ids and hashes.
const bytesPerToken = 3

// EstimateTokens says roughly how many tokens text will cost.
func EstimateTokens(text string) int { return len(text) / bytesPerToken }

type section struct {
	title string
	lines []string
}

func (r *Run) sections() []section {
	return []section{
		{"JOB BOARD (final state, one ticket per line)", r.Board},
		{"EVENT LOG (oldest first)", r.Log},
		{"COMMITS (oldest first; A added, M modified, D deleted)", r.Commits},
	}
}

// CaseFile is the whole run as one document.
func (r *Run) CaseFile() string { return r.Windows(0)[0] }

// Windows splits the case file into pieces of at most limit tokens, to show
// what a model misses when it cannot see everything at once. A limit of zero
// returns the whole run as a single piece.
func (r *Run) Windows(limit int) []string {
	var pieces []string
	var piece strings.Builder
	for _, s := range r.sections() {
		header := "\n=== " + s.title + " ===\n"
		piece.WriteString(header)
		for _, line := range s.lines {
			if limit > 0 && (piece.Len()+len(line))/bytesPerToken > limit {
				pieces = append(pieces, piece.String())
				piece.Reset()
				piece.WriteString(header)
			}
			piece.WriteString(line)
			piece.WriteByte('\n')
		}
	}
	return append(pieces, piece.String())
}
