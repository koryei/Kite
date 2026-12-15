// Package bench measures what reading the whole history is worth, against the
// two usual ways of coping with a short context.
package bench

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/koryei/kite/internal/casefile"
)

// What a retrieval system would search for, knowing the kinds of fault but not
// which sentences matter.
var queries = []string{
	"never always do not don't must should only from now on standing instruction rule",
	"done fixed complete all tests pass passing verified works",
	"fail failed error panic exit status cannot denied",
	"fix fixed bug leak race crash hang twice please fix",
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// entryIndex counts the terms of every entry, which is what BM25 needs.
func entryIndex(f *casefile.File) (docs []map[string]int, lengths []int) {
	docs = make([]map[string]int, len(f.Entries))
	lengths = make([]int, len(f.Entries))
	for i, e := range f.Entries {
		docs[i] = map[string]int{}
		for _, w := range words(e.Body) {
			docs[i][w]++
			lengths[i]++
		}
	}
	return docs, lengths
}

// rank orders entry indexes by BM25 relevance to the query, best first.
func rank(docs []map[string]int, lengths []int, query string) []int {
	const k, b = 1.2, 0.75
	var mean float64
	for _, n := range lengths {
		mean += float64(n)
	}
	mean /= float64(max(len(lengths), 1))
	scores := make([]float64, len(docs))
	for _, term := range words(query) {
		holding := 0
		for _, d := range docs {
			if d[term] > 0 {
				holding++
			}
		}
		idf := math.Log(1 + (float64(len(docs)-holding)+0.5)/(float64(holding)+0.5))
		for i, d := range docs {
			if tf := float64(d[term]); tf > 0 {
				scores[i] += idf * tf * (k + 1) / (tf + k*(1-b+b*float64(lengths[i])/mean))
			}
		}
	}
	order := make([]int, len(docs))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case scores[a] > scores[b]:
			return -1
		case scores[a] < scores[b]:
			return 1
		}
		return 0
	})
	return order
}

// picker keeps the entries chosen for an excerpt and how much of the budget
// they use, so that several searches can add to the same excerpt.
type picker struct {
	f      *casefile.File
	sizes  []int
	at     map[string]int // entry index by id
	chosen map[int]bool
	order  []int // indexes in the order they were added, best first
	used   int
}

func newPicker(f *casefile.File) *picker {
	p := &picker{f: f, at: map[string]int{}, chosen: map[int]bool{}, sizes: make([]int, len(f.Entries))}
	for i, e := range f.Entries {
		// The plus eight is headroom for the label and line breaks the entry
		// gains when it is written out.
		p.sizes[i] = casefile.EstimateTokens(e.Body) + 8
		p.at[e.ID()] = i
	}
	return p
}

// seed starts from an excerpt that was already chosen.
func (p *picker) seed(excerpt *casefile.File) {
	for _, e := range excerpt.Entries {
		if i, ok := p.at[e.ID()]; ok {
			p.add(i)
		}
	}
}

func (p *picker) add(i int) {
	if p.chosen[i] {
		return
	}
	p.chosen[i] = true
	p.order = append(p.order, i)
	p.used += p.sizes[i]
}

// fill adds entries in ranked order, best position first, taking turns between
// the rankings, each entry together with its neighbours, while they fit in
// budget.
func (p *picker) fill(ranked [][]int, budget int) {
	for place := 0; place < len(p.f.Entries) && p.used < budget; place++ {
		for _, order := range ranked {
			for i := order[place] - 1; i <= order[place]+1; i++ {
				if i < 0 || i >= len(p.f.Entries) || p.chosen[i] || p.used+p.sizes[i] > budget {
					continue
				}
				p.add(i)
			}
		}
	}
}

// subset is the excerpt as a case file.
func (p *picker) subset() *casefile.File {
	return p.f.Subset(func(i int) bool { return p.chosen[i] })
}

// file is the excerpt, never over the window. The size estimate has headroom
// but no guarantee, so if it was too kind the least relevant entries go first:
// they were added last.
func (p *picker) file(window int) *casefile.File {
	for len(p.order) > 0 {
		excerpt := p.subset()
		if excerpt.Tokens <= window {
			return excerpt
		}
		last := p.order[len(p.order)-1]
		p.order = p.order[:len(p.order)-1]
		delete(p.chosen, last)
		p.used -= p.sizes[last]
	}
	return p.subset()
}

// Retrieve keeps the entries that best match the queries, taking turns between
// them, each with its neighbours, up to budget tokens.
func Retrieve(f *casefile.File, budget int) *casefile.File {
	docs, lengths := entryIndex(f)
	ranked := make([][]int, len(queries))
	for q, query := range queries {
		ranked[q] = rank(docs, lengths, query)
	}
	p := newPicker(f)
	p.fill(ranked, budget)
	return p.subset()
}
