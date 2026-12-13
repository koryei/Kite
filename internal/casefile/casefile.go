// Package casefile lays a set of sessions out as the single document the model
// reads, and remembers what each event id refers to so quotes can be checked.
package casefile

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/koryei/receipts/internal/history"
)

// Entry is one event as it appears in the case file.
type Entry struct {
	history.Event
	Body   string // the event text after any trimming
	Offset int    // estimated tokens of history that came before it
}

// File is a case file.
type File struct {
	Sessions []history.Session
	Entries  []Entry
	Tokens   int
	Trimmed  int // events whose text was shortened to fit
	Omitted  int // oldest sessions left out because even trimmed text did not fit
	Cut      int // oldest events left out of the only session that remains
	index    map[string]int
}

// limits is how many characters each kind of event may keep.
type limits struct{ user, agent, call, result int }

// Levels are tried in order until the history fits the budget. What the person
// said is cut last, because rules live there.
var levels = []limits{
	{40000, 12000, 6000, 8000},
	{40000, 8000, 3000, 2500},
	{20000, 4000, 1500, 1000},
	{8000, 1500, 600, 400},
}

// EstimateTokens guesses a text's token count, deliberately on the high side.
func EstimateTokens(s string) int { return (len(s) + 2) / 3 }

// Build makes a case file of at most maxTokens estimated tokens.
func Build(sessions []history.Session, maxTokens int) *File {
	for _, l := range levels {
		if f := build(sessions, l); f.Tokens <= maxTokens {
			return f
		}
	}
	smallest := levels[len(levels)-1]
	for drop := 1; drop < len(sessions); drop++ {
		if f := build(sessions[drop:], smallest); f.Tokens <= maxTokens {
			f.Omitted = drop
			return f
		}
	}
	// One session alone is too big: keep its newest events.
	f := build(sessions[len(sessions)-1:], smallest)
	cut := 0
	for cut < len(f.Entries)-1 && f.Tokens-f.Entries[cut].Offset > maxTokens {
		cut++
	}
	newest := f.Subset(func(i int) bool { return i >= cut })
	newest.Omitted, newest.Cut = len(sessions)-1, cut
	return newest
}

func build(sessions []history.Session, l limits) *File {
	f := &File{Sessions: sessions}
	for _, s := range sessions {
		for _, e := range s.Events {
			body, cut := trim(e.Text, l.of(e.Kind))
			if cut {
				f.Trimmed++
			}
			f.Entries = append(f.Entries, Entry{Event: e, Body: body})
		}
	}
	f.measure()
	return f
}

func (l limits) of(k history.Kind) int {
	switch k {
	case history.User:
		return l.user
	case history.Agent:
		return l.agent
	case history.Call:
		return l.call
	default:
		return l.result
	}
}

// trim keeps the start and end of a long text, which is where commands name
// what they do and print how they ended.
func trim(s string, max int) (string, bool) {
	if len(s) <= max {
		return s, false
	}
	head, tail := max*2/3, len(s)-max/3
	for head > 0 && !utf8.RuneStart(s[head]) {
		head--
	}
	for tail < len(s) && !utf8.RuneStart(s[tail]) {
		tail++
	}
	return fmt.Sprintf("%s\n[... %d characters cut ...]\n%s", s[:head], tail-head, s[tail:]), true
}

// measure records each entry's position and rebuilds the id lookup.
func (f *File) measure() {
	f.index = make(map[string]int, len(f.Entries))
	f.Tokens = 0
	for i := range f.Entries {
		f.Entries[i].Offset = f.Tokens
		f.Tokens += EstimateTokens(line(f.Entries[i]))
		f.index[f.Entries[i].ID()] = i
	}
}

// line renders one entry. Later lines are indented so that text inside a tool's
// output can never pass for a new event.
func line(e Entry) string {
	label := string(e.Kind)
	if e.Tool != "" {
		label += " " + e.Tool
	}
	if e.Failed {
		label += " (failed)"
	}
	return fmt.Sprintf("[%s] %s: %s\n", e.ID(), label, strings.ReplaceAll(e.Body, "\n", "\n    "))
}

// Text is the whole case file, with a heading where each session starts.
func (f *File) Text() string {
	var b strings.Builder
	session := 0
	for _, e := range f.Entries {
		if e.Session != session {
			session = e.Session
			b.WriteString(f.heading(session))
		}
		b.WriteString(line(e))
	}
	return b.String()
}

func (f *File) heading(number int) string {
	for _, s := range f.Sessions {
		if s.Number == number {
			return fmt.Sprintf("\n=== SESSION %d | %s | %s | %s ===\n", number, s.Source, s.Name, s.Start.Format("2006-01-02 15:04"))
		}
	}
	return fmt.Sprintf("\n=== SESSION %d ===\n", number)
}

// Find looks an event up by id.
func (f *File) Find(id string) (Entry, bool) {
	i, ok := f.index[id]
	if !ok {
		return Entry{}, false
	}
	return f.Entries[i], true
}

// Subset is a case file holding only the entries for which keep is true. The
// benchmark uses it to imitate a model that sees part of the history.
func (f *File) Subset(keep func(i int) bool) *File {
	sub := &File{Sessions: f.Sessions}
	for i, e := range f.Entries {
		if keep(i) {
			sub.Entries = append(sub.Entries, e)
		}
	}
	sub.measure()
	return sub
}

// Windows cuts the case file into consecutive pieces of about limit tokens.
func (f *File) Windows(limit int) []*File {
	var out []*File
	start := 0
	for i := 1; i <= len(f.Entries); i++ {
		if i == len(f.Entries) || f.Entries[i].Offset-f.Entries[start].Offset >= limit {
			from, to := start, i
			out = append(out, f.Subset(func(j int) bool { return j >= from && j < to }))
			start = i
		}
	}
	return out
}
