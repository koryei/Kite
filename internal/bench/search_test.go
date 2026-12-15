package bench

import (
	"context"
	"strings"
	"testing"

	"github.com/koryei/kite/internal/casefile"
	"github.com/koryei/kite/internal/history"
	"github.com/koryei/kite/internal/savant"
)

// asker is a stand-in model. It asks for one search on its first turn and then
// says it has enough, which is what a careful short-context agent would do.
type asker struct {
	asked int
	words []string
}

func (a *asker) Complete(_ context.Context, r savant.Request) (savant.Reply, error) {
	task := r.Messages[len(r.Messages)-1].Content
	if !strings.Contains(task, "keyword searches") {
		return savant.Reply{Text: `{"queries":[]}`}, nil
	}
	if a.asked > 0 {
		return savant.Reply{Text: `{"queries":[]}`}, nil
	}
	a.asked++
	return savant.Reply{Text: `{"queries":["` + strings.Join(a.words, " ") + `"]}`}, nil
}

// TestSearchFindsWhatItAsksFor: the stand-in asks for a word that only one entry
// holds, and that entry must end up in the excerpt without it growing past the
// window.
func TestSearchFindsWhatItAsksFor(t *testing.T) {
	s := history.Session{Source: "claude", Name: "demo"}
	for range 200 {
		s.Add(history.Result, "Bash", "nothing to see here", false)
	}
	s.Add(history.Agent, "", "The zebra crossed the road.", false)
	f := casefile.Build(history.Number([]history.Session{s}), 1_000_000)

	want := ""
	for _, e := range f.Entries {
		if strings.Contains(e.Body, "zebra") {
			want = e.ID()
		}
	}
	if want == "" {
		t.Fatal("no entry holds the rare word")
	}
	const window = 1000
	model := &asker{words: []string{"zebra"}}
	excerpt, rounds, _, _, err := Search(context.Background(), model, f, window)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := excerpt.Find(want); !ok {
		t.Fatalf("the entry holding the rare word (%s) is not in the excerpt", want)
	}
	if excerpt.Tokens > window {
		t.Fatalf("the excerpt is %d tokens, over the %d window", excerpt.Tokens, window)
	}
	if model.asked == 0 || rounds < 2 {
		t.Fatalf("the model was never asked for a search (rounds %d)", rounds)
	}
}

// twoRounds asks for a common word first, then a rare one, the way a model
// would search again after reading what the first search brought back.
type twoRounds struct {
	common, rare string
	asked        int
}

func (m *twoRounds) Complete(_ context.Context, r savant.Request) (savant.Reply, error) {
	task := r.Messages[len(r.Messages)-1].Content
	if !strings.Contains(task, "keyword searches") {
		return savant.Reply{Text: `{"queries":[]}`}, nil
	}
	m.asked++
	switch m.asked {
	case 1:
		return savant.Reply{Text: `{"queries":["` + m.common + `"]}`}, nil
	case 2:
		return savant.Reply{Text: `{"queries":["` + m.rare + `"]}`}, nil
	}
	return savant.Reply{Text: `{"queries":[]}`}, nil
}

// TestSearchKeepsRoomForLaterRounds: the first search matches far more text
// than the window holds. If that round took the whole window, the second search
// could add nothing, so the entry only the second word matches would be lost.
func TestSearchKeepsRoomForLaterRounds(t *testing.T) {
	s := history.Session{Source: "claude", Name: "demo"}
	for range 400 {
		s.Add(history.Result, "Bash", "nothing to see here", false)
	}
	s.Add(history.Agent, "", "The zebra crossed the road.", false)
	f := casefile.Build(history.Number([]history.Session{s}), 1_000_000)

	want := ""
	for _, e := range f.Entries {
		if strings.Contains(e.Body, "zebra") {
			want = e.ID()
		}
	}
	if want == "" {
		t.Fatal("no entry holds the rare word")
	}
	const window = 1000
	model := &twoRounds{common: "nothing", rare: "zebra"}
	excerpt, _, _, _, err := Search(context.Background(), model, f, window)
	if err != nil {
		t.Fatal(err)
	}
	if model.asked < 2 {
		t.Fatalf("the model was asked %d times, so the second search never ran", model.asked)
	}
	if _, ok := excerpt.Find(want); !ok {
		t.Fatalf("the entry holding the rare word (%s) is not in the excerpt", want)
	}
	if excerpt.Tokens > window {
		t.Fatalf("the excerpt is %d tokens, over the %d window", excerpt.Tokens, window)
	}
}
