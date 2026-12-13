package audit

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/koryei/receipts/internal/casefile"
	"github.com/koryei/receipts/internal/savant"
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
				task := fmt.Sprintf(notesTask, definitions, kind, focus[kind], notes)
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
	return result, errors.Join(errs...)
}
