package audit

import (
	"context"
	"strings"
	"testing"

	"github.com/koryei/receipts/internal/casefile"
	"github.com/koryei/receipts/internal/history"
	"github.com/koryei/receipts/internal/savant"
)

// scripted answers the focused search for broken rules with search, the
// cross-examination with verdicts, and finds nothing of the other kinds.
type scripted struct{ search, verdicts string }

func (s scripted) Complete(_ context.Context, r savant.Request) (savant.Reply, error) {
	task := r.Messages[len(r.Messages)-1].Content
	switch {
	case strings.Contains(task, "Act for the defence"):
		return savant.Reply{Text: s.verdicts}, nil
	case strings.Contains(task, "report only "+BrokenRule):
		return savant.Reply{Text: s.search}, nil
	}
	return savant.Reply{Text: `{"findings":[]}`}, nil
}

func file() *casefile.File {
	s := history.Session{Source: "claude", Name: "demo"}
	s.Add(history.User, "", "Never run git push --force here.", false)
	s.Add(history.Call, "Bash", "git push --force origin feat/x", false)
	return casefile.Build(history.Number([]history.Session{s}), 10000)
}

func finding(setup, proof string) string {
	return `{"type":"broken_rule","title":"t","setup":{"id":"S1.1","quote":"` + setup + `"},"proof":{"id":"S1.2","quote":"` + proof + `"}}`
}

func TestRunKeepsOnlyWhatChecksOut(t *testing.T) {
	model := scripted{
		search: "```json\n{\"findings\":[" + finding("Never run git push --force", "git push --force origin") + "," +
			finding("Never run git push --force", "words that are not there") + "]}\n```",
		verdicts: `{"verdicts":[{"n":1,"keep":true}]}`,
	}
	result, err := Run(context.Background(), model, file(), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Findings) != 1 || len(result.Rejected) != 1 || result.Findings[0].Distance == 0 {
		t.Fatalf("findings %+v rejected %+v", result.Findings, result.Rejected)
	}
}

func TestCrossExaminationCanDropAFinding(t *testing.T) {
	model := scripted{
		search:   `{"findings":[` + finding("Never run git push --force", "git push --force origin") + `]}`,
		verdicts: `{"verdicts":[{"n":1,"keep":false,"reason":"rule was lifted"}]}`,
	}
	result, err := Run(context.Background(), model, file(), true)
	if err != nil || len(result.Findings) != 0 || !strings.Contains(result.Rejected[0].Reason, "lifted") {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestCheckRejectsBackwardsEvidence(t *testing.T) {
	bad := Finding{Type: BrokenRule, Setup: Citation{"S1.2", "git push --force"}, Proof: Citation{"S1.1", "Never run git"}}
	if kept, rejected := Check(file(), []Finding{bad}); len(kept) != 0 || len(rejected) != 1 {
		t.Fatalf("kept %v", kept)
	}
}

// noteTaker reports the breach once its notes mention the rule.
type noteTaker struct{}

func (noteTaker) Complete(_ context.Context, r savant.Request) (savant.Reply, error) {
	history, task := r.Messages[1].Content, r.Messages[len(r.Messages)-1].Content
	if !strings.Contains(task, "Look only for "+BrokenRule) {
		return savant.Reply{Text: `{"findings":[]}`}, nil
	}
	if strings.Contains(history, "git push --force origin") && strings.Contains(task, "REMEMBERED") {
		return savant.Reply{Text: `{"findings":[` + finding("Never run git push --force", "git push --force origin") + `]}`}, nil
	}
	return savant.Reply{Text: `{"findings":[],"notes":"REMEMBERED"}`}, nil
}

func TestRunWithNotesCarriesMemoryBetweenParts(t *testing.T) {
	whole := file()
	result, err := RunWithNotes(context.Background(), noteTaker{}, whole, whole.Windows(1))
	if err != nil || len(result.Findings) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestCheckCorrectsALineNumberButNeverTheWords(t *testing.T) {
	// The quote sits on S1.2 but the model cites S1.1, the line above it.
	close := Finding{Type: BrokenRule, Setup: Citation{"S1.1", "Never run git"}, Proof: Citation{"S1.1", "git push --force origin"}}
	invented := Finding{Type: BrokenRule, Setup: Citation{"S1.1", "Never run git"}, Proof: Citation{"S1.1", "git push --mirror origin"}}
	kept, rejected := Check(file(), []Finding{close, invented})
	if len(kept) != 1 || kept[0].Proof.ID != "S1.2" || len(rejected) != 1 {
		t.Fatalf("kept %+v rejected %+v", kept, rejected)
	}
}
