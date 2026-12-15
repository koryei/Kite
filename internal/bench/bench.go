package bench

import (
	"context"
	"sync"
	"time"

	"github.com/koryei/kite/internal/audit"
	"github.com/koryei/kite/internal/casefile"
	"github.com/koryei/kite/internal/synth"
)

// Model is what Compare sends requests to.
type Model = audit.Model

// Row is one strategy's outcome.
type Row struct {
	Strategy string
	Requests int // audits run
	Seen     int // history tokens the model was shown
	Score    Score
	Cost     float64
	Took     time.Duration
	Result   audit.Result
}

// Strategies lists the names Compare accepts.
var Strategies = []string{"whole", "windows", "retrieval", "notes", "search", "search-verify"}

// Compare audits the same history in different ways. window is the context a
// short model is assumed to have.
func Compare(ctx context.Context, m audit.Model, f *casefile.File, truth synth.Truth, strategy string, window int) (Row, error) {
	var views []*casefile.File
	switch strategy {
	case "notes":
		return compareNotes(ctx, m, f, truth, window)
	case "search":
		return compareSearch(ctx, m, f, truth, window)
	case "search-verify":
		return compareSearchVerify(ctx, m, f, truth, window)
	case "windows":
		views = f.Windows(window)
	case "retrieval":
		views = []*casefile.File{Retrieve(f, window)}
	default:
		views = []*casefile.File{f}
	}
	row := Row{Strategy: strategy, Requests: len(views)}
	start := time.Now()
	results := make([]audit.Result, len(views))
	errs := make([]error, len(views))
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4) // stay well inside the service's limits
	for i, view := range views {
		row.Seen += view.Tokens
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer wait.Done()
			defer func() { <-slots }()
			results[i], errs[i] = audit.Run(ctx, m, view, true)
		}()
	}
	wait.Wait()
	for i, r := range results {
		if errs[i] != nil {
			return row, errs[i]
		}
		row.Result.Findings = append(row.Result.Findings, r.Findings...)
		row.Result.Rejected = append(row.Result.Rejected, r.Rejected...)
		row.Result.Usage.Add(r.Usage)
		row.Result.Read += r.Read
	}
	row.Took = time.Since(start)
	row.Cost = row.Result.Usage.Cost()
	row.Score = Grade(row.Result.Findings, truth)
	return row, nil
}

// compareNotes reads the history in order, part by part, keeping notes.
func compareNotes(ctx context.Context, m audit.Model, f *casefile.File, truth synth.Truth, window int) (Row, error) {
	parts := f.Windows(window)
	start := time.Now()
	result, err := audit.RunWithNotes(ctx, m, f, parts)
	row := Row{Strategy: "notes", Requests: len(parts) * len(audit.Types), Seen: f.Tokens, Result: result}
	row.Took, row.Cost = time.Since(start), result.Usage.Cost()
	row.Score = Grade(result.Findings, truth)
	return row, err
}
