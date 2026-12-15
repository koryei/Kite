package audit

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/koryei/kite/internal/casefile"
	"github.com/koryei/kite/internal/history"
	"github.com/koryei/kite/internal/savant"
)

// fourEvents is two breaches in one session, so a finding's setup and proof can
// sit in the same part or in different ones.
func fourEvents() *casefile.File {
	s := history.Session{Source: "claude", Name: "demo"}
	s.Add(history.User, "", "Never run git push --force here.", false)
	s.Add(history.Call, "Bash", "git push --force origin feat/x", false)
	s.Add(history.User, "", "Never delete the main branch.", false)
	s.Add(history.Call, "Bash", "git branch -D main", false)
	return casefile.Build(history.Number([]history.Session{s}), 10000)
}

// cited builds one finding as the model would answer it.
func cited(typ, title, setupID, setupQuote, proofID, proofQuote string) string {
	return `{"type":"` + typ + `","title":"` + title + `","setup":{"id":"` + setupID + `","quote":"` + setupQuote + `"},"proof":{"id":"` + proofID + `","quote":"` + proofQuote + `"}}`
}

const (
	forcePush   = "force push"
	deletedMain = "deleted main"
)

// partWise stands in for the model: it reports a breach on the part that holds
// the proof, drops the force-push finding when cross-examined, and remembers
// which case file each cross-examination was given.
type partWise struct {
	mu     sync.Mutex
	judged map[string][]string // case file text -> titles put to the model
}

func (p *partWise) Complete(_ context.Context, r savant.Request) (savant.Reply, error) {
	task := r.Messages[len(r.Messages)-1].Content
	text := r.Messages[1].Content
	switch {
	case strings.Contains(task, "Act for the defence"):
		title := deletedMain
		if strings.Contains(task, `"title":"`+forcePush+`"`) {
			title = forcePush
		}
		p.mu.Lock()
		p.judged[text] = append(p.judged[text], title)
		p.mu.Unlock()
		if title == forcePush {
			return savant.Reply{Text: `{"verdicts":[{"n":1,"keep":false,"reason":"the rule was lifted"}]}`}, nil
		}
		return savant.Reply{Text: `{"verdicts":[{"n":1,"keep":true}]}`}, nil
	case strings.Contains(task, "You are reading a long history in parts"):
		if !strings.Contains(task, "Look only for "+BrokenRule) {
			return savant.Reply{Text: `{"findings":[]}`}, nil
		}
		var found []string
		if strings.Contains(text, "[S1.2]") {
			found = append(found, cited(BrokenRule, forcePush, "S1.1", "Never run git push --force", "S1.2", "git push --force origin"))
		}
		if strings.Contains(text, "[S1.4]") {
			found = append(found, cited(BrokenRule, deletedMain, "S1.3", "Never delete the main branch", "S1.4", "git branch -D main"))
		}
		return savant.Reply{Text: `{"findings":[` + strings.Join(found, ",") + `]}`}, nil
	}
	return savant.Reply{Text: `{"findings":[]}`}, nil
}

// TestRunWithNotesCrossExamines checks that the notes method gets the same
// cross-examination as the others, and that each finding is judged against the
// part holding its proof rather than the whole history.
func TestRunWithNotesCrossExamines(t *testing.T) {
	whole := fourEvents()
	// Two consecutive parts: the rule and its breach in each.
	parts := []*casefile.File{
		whole.Subset(func(i int) bool { return i < 2 }),
		whole.Subset(func(i int) bool { return i >= 2 }),
	}
	model := &partWise{judged: map[string][]string{}}
	result, err := RunWithNotes(context.Background(), model, whole, parts)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Findings) != 1 || result.Findings[0].Title != deletedMain {
		t.Fatalf("kept %+v", result.Findings)
	}
	if len(result.Rejected) != 1 || result.Rejected[0].Finding.Title != forcePush {
		t.Fatalf("rejected %+v", result.Rejected)
	}
	if !strings.HasPrefix(result.Rejected[0].Reason, "cross-examination: ") {
		t.Fatalf("reason %q", result.Rejected[0].Reason)
	}
	// The request that judged the force-push finding carried only the part
	// with its proof, never the other part.
	with := func(f *casefile.File) string { return "<case_file>\n" + f.Text() + "</case_file>" }
	if got := model.judged[with(parts[0])]; len(got) != 1 || got[0] != forcePush {
		t.Fatalf("the part with the proof judged %v", got)
	}
	if got := model.judged[with(parts[1])]; len(got) != 1 || got[0] != deletedMain {
		t.Fatalf("the other part judged %v", got)
	}
	if len(model.judged) != 2 {
		t.Fatalf("cross-examination saw %d case files, want 2", len(model.judged))
	}
}
