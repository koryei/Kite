// Package bench measures what reading the whole history is worth, against the
// two usual ways of coping with a short context.
package bench

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/koryei/receipts/internal/casefile"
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

// Retrieve keeps the entries that best match the queries, taking turns between
// them, each with its neighbours, up to budget tokens.
func Retrieve(f *casefile.File, budget int) *casefile.File {
	docs := make([]map[string]int, len(f.Entries))
	lengths := make([]int, len(f.Entries))
	for i, e := range f.Entries {
		docs[i] = map[string]int{}
		for _, w := range words(e.Body) {
			docs[i][w]++
			lengths[i]++
		}
	}
	ranked := make([][]int, len(queries))
	for q, query := range queries {
		ranked[q] = rank(docs, lengths, query)
	}
	chosen := map[int]bool{}
	used := 0
	for place := 0; place < len(f.Entries) && used < budget; place++ {
		for _, order := range ranked {
			for i := order[place] - 1; i <= order[place]+1; i++ {
				if i < 0 || i >= len(f.Entries) || chosen[i] {
					continue
				}
				size := casefile.EstimateTokens(f.Entries[i].Body) + 8
				if used+size <= budget {
					chosen[i] = true
					used += size
				}
			}
		}
	}
	return f.Subset(func(i int) bool { return chosen[i] })
}
