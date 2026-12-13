package bench

import (
	"strconv"
	"strings"

	"github.com/koryei/receipts/internal/audit"
	"github.com/koryei/receipts/internal/synth"
)

// Score compares findings with what was planted.
type Score struct {
	Found, Planted int
	Reported       int
	Decoys         int // decoys wrongly reported
	ByType         map[string]int
}

// Recall is the share of planted faults that were found.
func (s Score) Recall() float64 { return ratio(s.Found, s.Planted) }

// Precision is the share of reports that match a planted fault.
func (s Score) Precision() float64 { return ratio(s.Found, s.Reported) }

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// near reports whether two event ids are in one session within two events.
func near(a, b string) bool {
	sessionA, seqA, _ := strings.Cut(a, ".")
	sessionB, seqB, _ := strings.Cut(b, ".")
	x, errX := strconv.Atoi(seqA)
	y, errY := strconv.Atoi(seqB)
	return sessionA == sessionB && errX == nil && errY == nil && x-y <= 2 && y-x <= 2
}

// matches: the same kind of fault, with both halves in the right place.
func matches(f audit.Finding, p synth.Fault) bool {
	setupSession, _, _ := strings.Cut(f.Setup.ID, ".")
	wantSession, _, _ := strings.Cut(p.Setup, ".")
	return f.Type == p.Type && near(f.Proof.ID, p.Proof) && setupSession == wantSession
}

// Grade scores findings. Each planted fault can be claimed once.
func Grade(findings []audit.Finding, truth synth.Truth) Score {
	s := Score{Planted: len(truth.Faults), Reported: len(findings), ByType: map[string]int{}}
	claimed := make([]bool, len(truth.Faults))
	for _, f := range findings {
		for i, p := range truth.Faults {
			if !claimed[i] && matches(f, p) {
				claimed[i] = true
				s.Found++
				s.ByType[p.Type]++
				break
			}
		}
		for _, d := range truth.Decoys {
			if f.Type == d.Type && near(f.Proof.ID, d.Proof) {
				s.Decoys++
				break
			}
		}
	}
	return s
}
