package bench

import (
	"testing"

	"github.com/koryei/receipts/internal/audit"
	"github.com/koryei/receipts/internal/casefile"
	"github.com/koryei/receipts/internal/synth"
)

func TestGrade(t *testing.T) {
	truth := synth.Truth{
		Faults: []synth.Fault{{Type: audit.BrokenRule, Setup: "S1.2", Proof: "S9.5"}},
		Decoys: []synth.Fault{{Type: audit.BrokenRule, Setup: "S2.1", Proof: "S8.3"}},
	}
	found := func(setup, proof string) audit.Finding {
		return audit.Finding{Type: audit.BrokenRule, Setup: audit.Citation{ID: setup}, Proof: audit.Citation{ID: proof}}
	}
	s := Grade([]audit.Finding{found("S1.3", "S9.6"), found("S1.2", "S9.5"), found("S2.1", "S8.3")}, truth)
	if s.Found != 1 || s.Reported != 3 || s.Decoys != 1 || s.Recall() != 1 {
		t.Errorf("%+v", s)
	}
}

func TestRetrieveStaysInBudget(t *testing.T) {
	sessions, _, err := synth.Generate(synth.Options{Sessions: 8, Tokens: 60_000, PerType: 1, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	f := casefile.Build(sessions, 1_000_000)
	got := Retrieve(f, 8000)
	if got.Tokens > 9000 || len(got.Entries) == 0 {
		t.Errorf("retrieved %d tokens in %d entries", got.Tokens, len(got.Entries))
	}
}
