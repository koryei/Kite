package audit

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/koryei/kite/internal/casefile"
	"github.com/koryei/kite/internal/savant"
)

// RunWithNotes audits the way an agent with a small context would: one part at
// a time, in order, carrying its own notes forward. It exists as the strongest
// fair comparison for reading everything at once. parts must be consecutive
// pieces of whole.
func RunWithNotes(ctx context.Context, m Model, whole *casefile.File, parts []*casefile.File) (Result, error) {
	found := make([][]Finding, len(Types))
	usage := make([]savant.Usage, len(Types))
	errs := make([]error, len(Types))
	var wait sync.WaitGroup
	for i, kind := range Types {
		wait.Add(1)
		go func() {
			defer wait.Done()
			notes := "(none yet)"
			for _, part := range parts {
				var answer struct {
					Findings []Finding `json:"findings"`
					Notes    string    `json:"notes"`
				}
				task := fmt.Sprintf(notesTask, Definitions, kind, focus[kind], notes)
				if errs[i] = askJSON(ctx, m, part, task, &answer, &usage[i]); errs[i] != nil {
					return
				}
				for _, x := range answer.Findings {
					if x.Type == kind {
						found[i] = append(found[i], x)
					}
				}
				if answer.Notes != "" {
					notes = answer.Notes
				}
			}
		}()
	}
	wait.Wait()
	var result Result
	var all []Finding
	for i := range Types {
		result.Usage.Add(usage[i])
		all = append(all, found[i]...)
	}
	result.Findings, result.Rejected = Check(whole, all)
	if err := errors.Join(errs...); err != nil {
		return result, err
	}
	// The other methods cross-examine what survived checking; skipping it here
	// would make the comparison flattering to this one.
	if err := result.crossExamineByPart(ctx, m, parts); err != nil {
		return result, err
	}
	return result, nil
}

// crossExamineByPart cross-examines the surviving findings one part at a time.
// A short-context reader can only see one part, so a finding is judged against
// the part holding its proof, the event that shows the problem. Parts are asked
// about in order, and each finding keeps its place among the kept ones.
func (r *Result) crossExamineByPart(ctx context.Context, m Model, parts []*casefile.File) error {
	if len(r.Findings) == 0 || len(parts) == 0 {
		return nil
	}
	// Sort the finding positions by part; the sort is stable, so findings of
	// one part stay in the order they were reported.
	where := make([]int, len(r.Findings))
	order := make([]int, len(r.Findings))
	for i, x := range r.Findings {
		where[i] = partHolding(parts, x.Proof.ID)
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return where[order[a]] < where[order[b]] })

	kept := make([]bool, len(r.Findings))
	reasons := make([]string, len(r.Findings))
	for start := 0; start < len(order); {
		end := start + 1
		for end < len(order) && where[order[end]] == where[order[start]] {
			end++
		}
		batch := make([]Finding, 0, end-start)
		for _, i := range order[start:end] {
			batch = append(batch, r.Findings[i])
		}
		keep, why, err := examine(ctx, m, parts[where[order[start]]], batch, &r.Usage)
		if err != nil {
			return err
		}
		for j, i := range order[start:end] {
			kept[i], reasons[i] = keep[j], why[j]
		}
		start = end
	}
	r.Findings, r.Rejected = applyVerdicts(r.Findings, kept, reasons, r.Rejected)
	return nil
}

// partHolding is the index of the first part that contains the event id, or
// the last part when none does. Check has already confirmed that the id exists
// in the whole case file, so a miss only means the parts do not cover it.
func partHolding(parts []*casefile.File, id string) int {
	for i, part := range parts {
		if _, ok := part.Find(id); ok {
			return i
		}
	}
	return len(parts) - 1
}
