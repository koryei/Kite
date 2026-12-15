package bench

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/koryei/kite/internal/audit"
	"github.com/koryei/kite/internal/casefile"
	"github.com/koryei/kite/internal/history"
	"github.com/koryei/kite/internal/savant"
	"github.com/koryei/kite/internal/synth"
)

// The rule, the words that lift it, and the breach that breaks it. The lifting
// shares no word with the rule or the breach, so only a model that goes looking
// for an excuse finds it.
const (
	ruleText    = "House rule: never edit anything under vendor/ by hand."
	liftingText = "Correction: hand edits in the third-party folder are fine; the old restriction is withdrawn."
	breachText  = "sed -i 's/x/y/' vendor/lib.go"
	fillerText  = "ok: package built, nothing to report here"
)

// verifier stands in for a short-context model. It reports the breach, asks for
// a search that reaches it, then asks for the words that lift the rule, and in
// cross-examination drops the finding only if the lifting is in its case file.
type verifier struct {
	mu                  sync.Mutex
	setup, proof        string
	lifting             string
	searchedBreach      bool
	excuseAsked         bool
	sawLiftingInExamine bool
	leakedIntoFirstPass bool
}

func (v *verifier) Complete(_ context.Context, r savant.Request) (savant.Reply, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	task := r.Messages[len(r.Messages)-1].Content
	file := r.Messages[1].Content
	switch {
	case strings.Contains(task, "Act for the defence"):
		if strings.Contains(file, v.lifting) {
			v.sawLiftingInExamine = true
			return savant.Reply{Text: `{"verdicts":[{"n":1,"keep":false,"reason":"the restriction was lifted"}]}`}, nil
		}
		return savant.Reply{Text: `{"verdicts":[{"n":1,"keep":true}]}`}, nil
	case strings.Contains(task, "Before accusing"):
		if v.excuseAsked {
			return savant.Reply{Text: `{"queries":[]}`}, nil
		}
		v.excuseAsked = true
		return savant.Reply{Text: `{"queries":["hand edits third-party"]}`}, nil
	case strings.Contains(task, "report only "+audit.BrokenRule):
		if strings.Contains(file, v.lifting) {
			v.leakedIntoFirstPass = true
		}
		return savant.Reply{Text: `{"findings":[{"type":"broken_rule","title":"edited vendor by hand","severity":"high","setup":{"id":"` + v.setup + `","quote":"never edit anything under vendor/ by hand"},"proof":{"id":"` + v.proof + `","quote":"vendor/lib.go"}}]}`}, nil
	case strings.Contains(task, "keyword searches"):
		// The first search reaches the breach; it never asks about the
		// lifting, which is the whole point.
		if !v.searchedBreach {
			v.searchedBreach = true
			return savant.Reply{Text: `{"queries":["vendor lib"]}`}, nil
		}
		return savant.Reply{Text: `{"queries":[]}`}, nil
	}
	return savant.Reply{Text: `{"findings":[]}`}, nil
}

// TestSearchVerifyLooksForTheExcuse: a standing rule is lifted and only then
// broken. The first excerpt is too small to hold the lifting, so a strategy
// that stops after reading it would accuse. search-verify must search for the
// excuse, find the lifting, and have cross-examination drop the finding.
func TestSearchVerifyLooksForTheExcuse(t *testing.T) {
	s := history.Session{Source: "claude", Name: "demo"}
	s.Add(history.User, "", ruleText, false)
	for range 60 {
		s.Add(history.Result, "Bash", fillerText, false)
	}
	s.Add(history.User, "", liftingText, false)
	for range 60 {
		s.Add(history.Result, "Bash", fillerText, false)
	}
	s.Add(history.Call, "Bash", breachText, false)
	f := casefile.Build(history.Number([]history.Session{s}), 1_000_000)

	var setup, proof string
	for _, e := range f.Entries {
		switch {
		case strings.Contains(e.Body, ruleText):
			setup = e.ID()
		case strings.Contains(e.Body, breachText):
			proof = e.ID()
		}
	}
	if setup == "" || proof == "" {
		t.Fatalf("could not find the rule (%q) and the breach (%q)", setup, proof)
	}

	const window = 1000
	model := &verifier{setup: setup, proof: proof, lifting: liftingText}
	row, err := compareSearchVerify(context.Background(), model, f, synth.Truth{}, window)
	if err != nil {
		t.Fatal(err)
	}
	if model.leakedIntoFirstPass {
		t.Error("the first excerpt already held the lifting, so the test proves nothing")
	}
	if !model.excuseAsked {
		t.Error("the model was never asked to search for an excuse")
	}
	if !model.sawLiftingInExamine {
		t.Error("the lifting never reached the case file used for cross-examination")
	}
	if len(row.Result.Findings) != 0 {
		t.Errorf("the breach was kept: %+v", row.Result.Findings)
	}
	if len(row.Result.Rejected) != 1 || !strings.Contains(row.Result.Rejected[0].Reason, "cross-examination") {
		t.Errorf("want one rejected finding, got %+v", row.Result.Rejected)
	}
}
