package bench

import (
	"context"
	"sync"
	"time"

	"github.com/koryei/receipts/internal/audit"
	"github.com/koryei/receipts/internal/casefile"
	"github.com/koryei/receipts/internal/synth"
)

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
var Strategies = []string{"whole", "windows", "retrieval"}

// Compare audits the same history in different ways. window is the context a
// short model is assumed to have.
func Compare(ctx context.Context, m audit.Model, f *casefile.File, truth synth.Truth, strategy string, window int) (Row, error) {
	var views []*casefile.File
	switch strategy {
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
