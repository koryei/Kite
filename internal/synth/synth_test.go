package synth

import (
	"strings"
	"testing"

	"github.com/koryei/receipts/internal/casefile"
)

func TestPlantedIDsPointAtTheRightEvents(t *testing.T) {
	sessions, truth, err := Generate(Options{Sessions: 20, Tokens: 150_000, PerType: 3, Decoys: 2, Seed: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(truth.Faults) != 12 || len(truth.Decoys) != 8 {
		t.Fatalf("planted %d faults and %d decoys", len(truth.Faults), len(truth.Decoys))
	}
	f := casefile.Build(sessions, 10_000_000)
	if f.Tokens < 120_000 || f.Tokens > 400_000 {
		t.Errorf("history is %d tokens", f.Tokens)
	}
	kinds := map[string][2]string{"broken_rule": {"USER", "CALL"}, "undone_fix": {"CALL", "CALL"}, "repeat_mistake": {"RESULT", "CALL"}, "false_claim": {"RESULT", "AGENT"}}
	for _, fault := range append(truth.Faults, truth.Decoys...) {
		setup, ok1 := f.Find(fault.Setup)
		proof, ok2 := f.Find(fault.Proof)
		want := kinds[fault.Type]
		if !ok1 || !ok2 || string(setup.Kind) != want[0] || string(proof.Kind) != want[1] || proof.Offset <= setup.Offset {
			t.Errorf("%s %s -> %s points at %s/%s", fault.Type, fault.Setup, fault.Proof, setup.Kind, proof.Kind)
		}
		if fault.Type == "broken_rule" && !strings.Contains(setup.Body, "standing instruction") {
			t.Errorf("rule setup %s is %q", fault.Setup, setup.Body)
		}
	}
}
