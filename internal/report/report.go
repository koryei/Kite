// Package report turns an audit into a page a person can read and a rules file
// their agent can follow.
package report

import (
	"cmp"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/koryei/receipts/internal/audit"
	"github.com/koryei/receipts/internal/casefile"
)

//go:embed page.html
var page string

// Width and height of the timeline drawing.
const width, height, margin = 1000.0, 260.0, 8.0

type label struct{ Name, Setup, Proof string }

var labels = map[string]label{
	audit.FalseClaim:    {"Claimed, but not true", "What the tool printed", "What the agent said"},
	audit.BrokenRule:    {"Broke your rule", "What you said", "What the agent did"},
	audit.UndoneFix:     {"Undid a fix", "The fix", "What removed it"},
	audit.RepeatMistake: {"Made the same mistake", "The first failure", "The repeat"},
}

type card struct {
	N int
	audit.Finding
	Label label
	Apart string
	Arc   template.HTMLAttr
}

type tick struct{ X float64 }

type view struct {
	Cards    []card
	Rejected []audit.Rejected
	Ticks    []tick
	Sessions int
	Events   int
	Tokens   string
	Furthest string
	Cost     string
	Rules    string
	Omitted  int
}

// HTML writes the report as one self-contained page.
func HTML(w io.Writer, f *casefile.File, r audit.Result) error {
	t, err := template.New("page").Parse(page)
	if err != nil {
		return err
	}
	return t.Execute(w, build(f, r))
}

func build(f *casefile.File, r audit.Result) view {
	v := view{
		Rejected: r.Rejected,
		Sessions: len(f.Sessions) - f.Omitted,
		Events:   len(f.Entries),
		Tokens:   Count(cmp.Or(r.Read, f.Tokens)),
		Cost:     fmt.Sprintf("$%.2f", r.Usage.Cost()),
		Rules:    Rules(r.Findings),
		Omitted:  f.Omitted,
	}
	total := float64(max(f.Tokens, 1))
	x := func(offset int) float64 { return margin + (width-2*margin)*float64(offset)/total }
	session := 0
	for _, e := range f.Entries {
		if e.Session != session {
			session = e.Session
			v.Ticks = append(v.Ticks, tick{X: x(e.Offset)})
		}
	}
	furthest := 0
	for _, finding := range r.Findings {
		furthest = max(furthest, finding.Distance)
	}
	// The furthest-apart findings come first: they are the hardest to have
	// noticed by hand.
	ordered := slices.Clone(r.Findings)
	slices.SortStableFunc(ordered, func(a, b audit.Finding) int { return cmp.Compare(b.Distance, a.Distance) })
	for i, finding := range ordered {
		setup, _ := f.Find(finding.Setup.ID)
		proof, _ := f.Find(finding.Proof.ID)
		from, to := x(setup.Offset), x(proof.Offset)
		// The widest arc fills the drawing; the others are sized against it.
		rise := (height - 16) * math.Sqrt(float64(finding.Distance)/float64(max(furthest, 1)))
		v.Cards = append(v.Cards, card{
			N: i + 1, Finding: finding, Label: labels[finding.Type], Apart: Count(finding.Distance),
			Arc: template.HTMLAttr(fmt.Sprintf(`d="M %.1f %.0f C %.1f %.1f, %.1f %.1f, %.1f %.0f"`,
				from, height, from, height-rise*1.33, to, height-rise*1.33, to, height)),
		})
	}
	v.Furthest = Count(furthest)
	return v
}

// Count writes a number of tokens the way people say it.
func Count(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.2fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%dK", n/1000)
	default:
		return fmt.Sprint(n)
	}
}

// Rules turns findings into instructions to paste into CLAUDE.md or AGENTS.md.
func Rules(findings []audit.Finding) string {
	var b strings.Builder
	b.WriteString("## Rules learned from past sessions\n\n")
	seen := map[string]bool{}
	for _, f := range findings {
		// One line each, and nothing that could close the marked block early.
		rule := strings.ReplaceAll(strings.Join(strings.Fields(f.Rule), " "), "<!--", "")
		if rule == "" || seen[rule] {
			continue
		}
		seen[rule] = true
		fmt.Fprintf(&b, "- %s (seen in %s and %s)\n", rule, f.Setup.ID, f.Proof.ID)
	}
	return b.String()
}
