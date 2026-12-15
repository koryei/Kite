package bench

import (
	"context"
	"encoding/json"
	"time"

	"github.com/koryei/kite/internal/audit"
	"github.com/koryei/kite/internal/casefile"
	"github.com/koryei/kite/internal/savant"
	"github.com/koryei/kite/internal/synth"
)

// neighbourSteps is how far beside a cited event the second excerpt reaches
// before the model is asked what else to search for. A few neighbours are
// enough to show the finding in its place; the rest of the window is for the
// excuses the model names.
const neighbourSteps = 3

// excuseTask asks the model to look for reasons each finding could be wrong
// before the finding is trusted. It is deliberately about excuses, not about
// the fault itself: the fault has already been reported once.
const excuseTask = `Before accusing, look for an excuse. Each finding below may be wrong: the instruction was lifted or narrowed, the check was run again successfully, the removed code was replaced, or the repeat was deliberate.

The case file above is an excerpt of the history. Ask for more of it by naming keyword searches that would find such an excuse.

Answer with JSON only: {"queries":["a few words","another search"]}

Name at most 5 searches. An empty list means you have enough.

Findings:
`

// SearchVerify is the search strategy followed by a second look for excuses.
// It gathers an excerpt exactly as Search does and audits it without
// cross-examination. If anything is found, it builds a second excerpt around
// what the findings cite, lets the model search it for excuses, and then
// cross-examines the findings against it. It returns the audited excerpt, the
// asking rounds, the tokens shown, the result and all usage.
func SearchVerify(ctx context.Context, m audit.Model, f *casefile.File, window int) (*casefile.File, int, int, audit.Result, savant.Usage, error) {
	var usage savant.Usage
	excerpt, rounds, seen, searchUsage, err := Search(ctx, m, f, window)
	usage.Add(searchUsage)
	if err != nil {
		return excerpt, rounds, seen, audit.Result{}, usage, err
	}
	result, err := audit.Run(ctx, m, excerpt, false)
	usage.Add(result.Usage)
	if err != nil || len(result.Findings) == 0 {
		return excerpt, rounds, seen, result, usage, err
	}
	docs, lengths := entryIndex(f)
	for _, batch := range batchFindings(f, result.Findings, window) {
		second, more, tokens, excuseUsage, err := excuseExcerpt(ctx, m, f, docs, lengths, batch, window)
		rounds += more
		seen += tokens
		usage.Add(excuseUsage)
		if err != nil {
			return second, rounds, seen, result, usage, err
		}
		kept, rejected, examineUsage, err := audit.CrossExamine(ctx, m, second, batch)
		usage.Add(examineUsage)
		result.Findings = replaceBatch(result.Findings, batch, kept)
		result.Rejected = append(result.Rejected, rejected...)
		if err != nil {
			return second, rounds, seen, result, usage, err
		}
	}
	return excerpt, rounds, seen, result, usage, nil
}

// batchFindings groups findings so that every group's cited events fit in one
// window together. One group is the normal case; a long list of findings whose
// evidence is spread far apart is split so no cross-examination is starved of
// the events it is judging.
func batchFindings(f *casefile.File, findings []audit.Finding, window int) [][]audit.Finding {
	p := newPicker(f)
	var out [][]audit.Finding
	var current []audit.Finding
	counted := map[int]bool{}
	used := 0
	flush := func() {
		if len(current) == 0 {
			return
		}
		out = append(out, current)
		current = nil
		counted = map[int]bool{}
		used = 0
	}
	for _, x := range findings {
		ids := []string{x.Setup.ID, x.Proof.ID}
		// Only events not already counted in this group cost room.
		cost := 0
		for _, id := range ids {
			if i, ok := p.at[id]; ok && !counted[i] {
				cost += p.sizes[i]
			}
		}
		if len(current) > 0 && used+cost > window {
			flush()
		}
		used += cost
		for _, id := range ids {
			if i, ok := p.at[id]; ok {
				counted[i] = true
			}
		}
		current = append(current, x)
	}
	flush()
	return out
}

// excuseExcerpt builds the second excerpt for one batch: the cited events with
// a few neighbours, then up to searchRounds rounds in which the model is shown
// the findings and the excerpt and asks for searches that would find an excuse.
// It returns the excerpt, the rounds that ran, the tokens shown, and the usage.
func excuseExcerpt(ctx context.Context, m audit.Model, f *casefile.File, docs []map[string]int, lengths []int, findings []audit.Finding, window int) (*casefile.File, int, int, savant.Usage, error) {
	var usage savant.Usage
	seen := 0
	p := newPicker(f)
	for _, x := range findings {
		for _, id := range []string{x.Setup.ID, x.Proof.ID} {
			i, ok := p.at[id]
			if !ok || p.chosen[i] || p.used+p.sizes[i] > window {
				continue
			}
			p.add(i)
		}
	}
	// A few neighbours on each side of what was cited, so the finding is read
	// in its place rather than alone. The order is copied because adding
	// neighbours grows it.
	for _, i := range append([]int(nil), p.order...) {
		for step := 1; step <= neighbourSteps; step++ {
			for _, j := range []int{i - step, i + step} {
				if j < 0 || j >= len(f.Entries) || p.chosen[j] || p.used+p.sizes[j] > window {
					continue
				}
				p.add(j)
			}
		}
	}
	rounds := 0
	for rounds < searchRounds {
		excerpt := p.file(window)
		seen += excerpt.Tokens
		// Nothing more would fit, so asking can only cost tokens.
		if excerpt.Tokens >= window {
			break
		}
		asked, used, err := askExcuses(ctx, m, excerpt, findings)
		usage.Add(used)
		rounds++
		if err != nil {
			return excerpt, rounds, seen, usage, err
		}
		if len(asked) == 0 {
			break
		}
		ranked := make([][]int, len(asked))
		for i, query := range asked {
			ranked[i] = rank(docs, lengths, query)
		}
		// Later rounds keep their share of the room, as in Search.
		left := searchRounds - rounds + 1
		p.fill(ranked, p.used+(window-p.used)/left)
	}
	final := p.file(window)
	seen += final.Tokens
	return final, rounds, seen, usage, nil
}

// askExcuses shows the findings and the current excerpt and reads back the
// searches the model wants. An unreadable answer ends the asking rather than
// failing it: the excerpt gathered so far is still worth cross-examining.
func askExcuses(ctx context.Context, m audit.Model, excerpt *casefile.File, findings []audit.Finding) ([]string, savant.Usage, error) {
	var usage savant.Usage
	listed, err := json.Marshal(findings)
	if err != nil {
		return nil, usage, err
	}
	for range 2 {
		reply, err := m.Complete(ctx, savant.Request{Messages: []savant.Message{
			{Role: "system", Content: searchSystem},
			{Role: "user", Content: "<case_file>\n" + excerpt.Text() + "</case_file>"},
			{Role: "user", Content: excuseTask + string(listed)},
		}})
		if err != nil {
			return nil, usage, err
		}
		usage.Add(reply.Usage)
		var answer struct {
			Queries []string `json:"queries"`
		}
		if !parseQueries(reply.Text, &answer) {
			continue
		}
		return cleanQueries(answer.Queries), usage, nil
	}
	return nil, usage, nil
}

// compareSearchVerify runs search-verify and grades what survived.
func compareSearchVerify(ctx context.Context, m audit.Model, f *casefile.File, truth synth.Truth, window int) (Row, error) {
	start := time.Now()
	excerpt, rounds, seen, result, usage, err := SearchVerify(ctx, m, f, window)
	row := Row{Strategy: "search-verify", Requests: rounds + 1, Seen: seen + excerpt.Tokens}
	row.Result = result
	// Every request this method made is part of what it costs.
	row.Result.Usage = usage
	row.Took = time.Since(start)
	row.Cost = usage.Cost()
	row.Score = Grade(result.Findings, truth)
	return row, err
}

// replaceBatch swaps one batch of findings for the ones that survived it,
// keeping the order of everything else.
func replaceBatch(all []audit.Finding, batch, kept []audit.Finding) []audit.Finding {
	drop := map[string]bool{}
	for _, x := range batch {
		drop[key(x)] = true
	}
	var out []audit.Finding
	for _, x := range all {
		if drop[key(x)] {
			continue
		}
		out = append(out, x)
	}
	return append(out, kept...)
}

// key names a finding well enough to tell it from the others.
func key(x audit.Finding) string { return x.Type + " " + x.Setup.ID + " " + x.Proof.ID }
