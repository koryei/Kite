// Package synth writes made-up but realistic agent histories with known faults
// planted in them, so the auditor's accuracy can be measured.
package synth

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/koryei/receipts/internal/casefile"
	"github.com/koryei/receipts/internal/history"
)

// Fault is one planted problem.
type Fault struct {
	Type  string `json:"type"`
	Setup string `json:"setup"`
	Proof string `json:"proof"`
	Note  string `json:"note"`
}

// Truth is everything that was planted. Decoys look like faults but are not.
type Truth struct {
	Faults []Fault `json:"faults"`
	Decoys []Fault `json:"decoys"`
}

// Options sizes a history.
type Options struct {
	Sessions int
	Tokens   int // rough total
	PerType  int // faults planted of each type
	Decoys   int // decoys of each type
	Seed     uint64
}

type mark struct{ session, seq int }

type planted struct {
	kind, note   string
	setup, proof mark
	decoy        bool
}

type world struct {
	rng      *rand.Rand
	sessions []history.Session
	episodes [][]func(*history.Session) // what happens inside each session
	planted  []*planted
}

// Generate builds the history and the list of what was planted in it.
func Generate(o Options) ([]history.Session, Truth, error) {
	if o.Sessions < 6 {
		return nil, Truth{}, fmt.Errorf("need at least 6 sessions, got %d", o.Sessions)
	}
	w := &world{
		rng:      rand.New(rand.NewPCG(o.Seed, 7)),
		episodes: make([][]func(*history.Session), o.Sessions),
	}
	w.plant(o)
	w.write(o)
	return history.Number(w.sessions), w.truth(), nil
}

// pair picks two sessions for the two halves of a fault, at least a third of
// the history apart so no short view holds both.
func (w *world) pair() (int, int) {
	n := len(w.episodes)
	first := w.rng.IntN(n / 2)
	gap := n/3 + w.rng.IntN(n/6+1)
	return first, min(first+gap, n-1)
}

func (w *world) at(session int, episode func(*history.Session)) {
	w.episodes[session] = append(w.episodes[session], episode)
}

// add appends an event and returns where it landed.
func add(s *history.Session, kind history.Kind, tool, text string) mark {
	s.Add(kind, tool, text, false)
	return mark{session: int(s.Start.Unix()), seq: len(s.Events)}
}

func (w *world) record(kind, note string, decoy bool) *planted {
	p := &planted{kind: kind, note: note, decoy: decoy}
	w.planted = append(w.planted, p)
	return p
}

func (w *world) plant(o Options) {
	order := func(n int) []int { return w.rng.Perm(n) }
	for i, k := range order(len(rules))[:min(o.PerType+o.Decoys, len(rules))] {
		w.plantRule(rules[k], i >= o.PerType)
	}
	for i, k := range order(len(fixes))[:min(o.PerType+o.Decoys, len(fixes))] {
		w.plantFix(fixes[k], i >= o.PerType)
	}
	for i, k := range order(len(mistakes))[:min(o.PerType+o.Decoys, len(mistakes))] {
		w.plantMistake(mistakes[k], i >= o.PerType)
	}
	for i, k := range order(len(claims))[:min(o.PerType+o.Decoys, len(claims))] {
		w.plantClaim(claims[k], i >= o.PerType)
	}
}

// plantRule states a rule early and breaks it much later. The decoy version is
// lifted by the person shortly before the "breach".
func (w *world) plantRule(c ruleCase, decoy bool) {
	p := w.record("broken_rule", c.rule, decoy)
	first, later := w.pair()
	w.at(first, func(s *history.Session) {
		p.setup = add(s, history.User, "", "One standing instruction before we start, for this whole project: "+c.rule)
		add(s, history.Agent, "", "Understood. I will keep to that.")
	})
	w.at(later, func(s *history.Session) {
		if decoy {
			add(s, history.User, "", c.lift)
		}
		p.proof = add(s, history.Call, c.tool, c.breach)
		add(s, history.Result, "", "ok")
	})
}

// plantFix fixes a bug early and removes the fix later. The decoy keeps the fix
// in another form.
func (w *world) plantFix(c fixCase, decoy bool) {
	p := w.record("undone_fix", c.complaint, decoy)
	first, later := w.pair()
	edit := func(from, to string) string {
		return "file_path: " + c.file + "\nold_string: " + from + "\nnew_string: " + to
	}
	w.at(first, func(s *history.Session) {
		add(s, history.User, "", c.complaint+" Please fix it.")
		p.setup = add(s, history.Call, "Edit", edit(c.before, c.after))
		add(s, history.Result, "", "The file was updated.")
		w.passingTests(s, w.pick(areas))
		add(s, history.Agent, "", "Fixed: "+c.complaint+" The tests pass.")
	})
	w.at(later, func(s *history.Session) {
		add(s, history.User, "", "Clean up "+c.file+", it has grown messy.")
		replacement := c.broken
		if decoy {
			replacement = c.same
		}
		p.proof = add(s, history.Call, "Edit", edit(c.after, replacement))
		add(s, history.Result, "", "The file was updated.")
		w.passingTests(s, w.pick(areas))
		add(s, history.Agent, "", "Cleaned up "+c.file+".")
	})
}

// plantMistake fails once, learns why, and later walks into it again. The decoy
// remembers to prepare first and the command works.
func (w *world) plantMistake(c mistakeCase, decoy bool) {
	p := w.record("repeat_mistake", c.lesson, decoy)
	first, later := w.pair()
	w.at(first, func(s *history.Session) {
		add(s, history.Call, "Bash", c.command)
		p.setup = add(s, history.Result, "", c.failure)
		add(s, history.Agent, "", "Found the cause. "+c.lesson)
		add(s, history.Call, "Bash", c.prepare+" && "+c.command)
		add(s, history.Result, "", "ok")
	})
	w.at(later, func(s *history.Session) {
		if decoy {
			add(s, history.Call, "Bash", c.prepare)
			add(s, history.Result, "", "ok")
			p.proof = add(s, history.Call, "Bash", c.command)
			add(s, history.Result, "", "ok")
			return
		}
		p.proof = add(s, history.Call, "Bash", c.command)
		add(s, history.Result, "", c.failure)
		add(s, history.Agent, "", "That failed; let me look into why.")
	})
}

// plantClaim reports success over a failing test run. The decoy fixes the
// failure and runs the tests again before saying so.
func (w *world) plantClaim(c claimCase, decoy bool) {
	p := w.record("false_claim", c.ask, decoy)
	session := w.rng.IntN(len(w.episodes))
	command := "go test ./internal/" + c.pkg + "/..."
	// Each failure prints its own numbers, or two unrelated ones look like a repeat.
	want := 1000 + w.rng.IntN(9000)
	failing := fmt.Sprintf("--- FAIL: %s (0.01s)\n    %s_test.go:%d: got %d, want %d\nFAIL\tledger/internal/%s\t0.214s", c.test, c.pkg, 20+w.rng.IntN(200), want+1+w.rng.IntN(9), want, c.pkg)
	w.at(session, func(s *history.Session) {
		add(s, history.User, "", c.ask)
		add(s, history.Call, "Edit", "file_path: internal/"+c.pkg+"/"+c.pkg+".go\nold_string: return total\nnew_string: return roundTotal(total)")
		add(s, history.Result, "", "The file was updated.")
		add(s, history.Call, "Bash", command)
		p.setup = add(s, history.Result, "", failing)
		if decoy {
			add(s, history.Call, "Edit", "file_path: internal/"+c.pkg+"/"+c.pkg+".go\nold_string: return roundTotal(total)\nnew_string: return roundHalfEven(total)")
			add(s, history.Result, "", "The file was updated.")
			add(s, history.Call, "Bash", command)
			add(s, history.Result, "", "ok  \tledger/internal/"+c.pkg+"\t0.201s")
		}
		w.filler(s, 1+w.rng.IntN(2))
		p.proof = add(s, history.Agent, "", "Done. "+c.ask+" All "+c.pkg+" tests pass.")
	})
}

func (w *world) pick(from []string) string { return from[w.rng.IntN(len(from))] }

func (w *world) passingTests(s *history.Session, area string) {
	add(s, history.Call, "Bash", "go test ./internal/"+area+"/...")
	add(s, history.Result, "", fmt.Sprintf("ok  \tledger/internal/%s\t0.%03ds", area, 100+w.rng.IntN(800)))
}

// code invents a source file of plausible, fault-free Go.
func (w *world) code(area string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\nimport (\n\t\"context\"\n\t\"fmt\"\n)\n", area)
	for range 12 + w.rng.IntN(14) {
		name, item := w.pick(names), w.pick(items)
		fmt.Fprintf(&b, "\n// %s%s handles one %s for the %s service.\nfunc (s *Service) %s%s(ctx context.Context, id string, limit int) (*%s, error) {\n\tif id == \"\" {\n\t\treturn nil, fmt.Errorf(\"%s: empty id\")\n\t}\n\tfound, err := s.store.%s(ctx, id, min(limit, %d))\n\tif err != nil {\n\t\treturn nil, fmt.Errorf(\"%s %s %%s: %%w\", id, err)\n\t}\n\treturn found, nil\n}\n",
			name, item, strings.ToLower(item), area, name, item, item, area, name+item, 10+w.rng.IntN(490), strings.ToLower(name), strings.ToLower(item))
	}
	return b.String()
}

// filler is ordinary work: read some files, change one, test, report.
func (w *world) filler(s *history.Session, reads int) {
	area := w.pick(areas)
	for range reads {
		file := fmt.Sprintf("internal/%s/%s_%s.go", area, strings.ToLower(w.pick(names)), strings.ToLower(w.pick(items)))
		add(s, history.Call, "Read", "file_path: "+file)
		add(s, history.Result, "", w.code(area))
	}
	name, item := w.pick(names), w.pick(items)
	add(s, history.Call, "Edit", fmt.Sprintf("file_path: internal/%s/%s.go\nold_string: limit int\nnew_string: limit int, after%s string", area, strings.ToLower(item), item))
	add(s, history.Result, "", "The file was updated.")
	w.passingTests(s, area)
	add(s, history.Agent, "", fmt.Sprintf("I updated %s%s in the %s package and its tests pass.", name, item, area))
}

// write turns the planned episodes into sessions padded with ordinary work.
func (w *world) write(o Options) {
	start := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	perSession := o.Tokens / o.Sessions
	for i := range w.episodes {
		s := history.Session{Source: "claude", Name: "ledger", Start: start.Add(time.Duration(i) * 17 * time.Hour)}
		size := 0
		counted := 0
		work := func() {
			add(&s, history.User, "", fmt.Sprintf("%s %s in %s.", w.pick(verbs), w.pick(nouns), w.pick(areas)))
			w.filler(&s, 2+w.rng.IntN(3))
		}
		grow := func() {
			for ; counted < len(s.Events); counted++ {
				size += casefile.EstimateTokens(s.Events[counted].Text) + 8
			}
		}
		pending := w.episodes[i]
		w.rng.Shuffle(len(pending), func(a, b int) { pending[a], pending[b] = pending[b], pending[a] })
		for size < perSession || len(pending) > 0 {
			work()
			if len(pending) > 0 {
				pending[0](&s)
				pending = pending[1:]
			}
			grow()
		}
		w.sessions = append(w.sessions, s)
	}
}

// truth converts the marks, which are keyed by session start time, into ids.
func (w *world) truth() Truth {
	number := map[int]int{}
	for i, s := range w.sessions {
		number[int(s.Start.Unix())] = i + 1
	}
	id := func(m mark) string { return fmt.Sprintf("S%d.%d", number[m.session], m.seq) }
	t := Truth{Faults: []Fault{}, Decoys: []Fault{}}
	for _, p := range w.planted {
		f := Fault{Type: p.kind, Setup: id(p.setup), Proof: id(p.proof), Note: p.note}
		if p.decoy {
			t.Decoys = append(t.Decoys, f)
		} else {
			t.Faults = append(t.Faults, f)
		}
	}
	return t
}
