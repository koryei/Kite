package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/koryei/receipts/internal/bench"
	"github.com/koryei/receipts/internal/casefile"
	"github.com/koryei/receipts/internal/dashboard"
	"github.com/koryei/receipts/internal/history"
	"github.com/koryei/receipts/internal/synth"
)

// study measures how each method holds up as histories grow.
func study(ctx context.Context, args []string) error {
	o := newOptions("study")
	out := o.flags.String("out", "out/study", "folder for results")
	sizes := o.flags.String("sizes", "500000,700000,1400000,2300000", "history sizes to try, in tokens; the smallest possible is about 500000")
	seeds := o.flags.String("seeds", "101,102,103", "one history per seed at each size")
	goal := o.flags.String("seed-range", "", "instead of -seeds, every seed in a range such as 101-112")
	methods := o.flags.String("strategies", "whole,retrieval", "methods to compare")
	extra := o.flags.String("bulk-seeds", "", "a further range of seeds, such as 201-600, run with the whole history only")
	bulkSizes := o.flags.String("bulk-sizes", "700000,1400000", "history sizes for -bulk-seeds, in tokens")
	window := o.flags.Int("window", 128_000, "context of the short model being imitated")
	if _, err := o.parse(args); err != nil {
		return err
	}
	client, err := o.client()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o700); err != nil {
		return err
	}
	list := split(*seeds)
	if *goal != "" {
		list = seedRange(*goal)
	}
	plan := plan(*out, split(*sizes), list, strings.Split(*methods, ","), split(*bulkSizes), seedRange(*extra))
	// Say how much is planned, counting what earlier runs already measured.
	if err := os.WriteFile(filepath.Join(*out, "planned"), []byte(strconv.Itoa(plan.total)), 0o600); err != nil {
		return err
	}
	var mu sync.Mutex
	var failures []error
	run := func(a auditJob) {
		job := *client
		record(&job, fmt.Sprintf("study %s %s seed %d", report1(a.size), a.method, a.seed))
		if err := measure(ctx, &job, a.path, a.size, uint64(a.seed), a.method, *window); err != nil {
			mu.Lock()
			failures = append(failures, fmt.Errorf("%s: %w", filepath.Base(a.path), err))
			mu.Unlock()
		}
	}
	// The service takes about as long over a small request as a large one, so
	// large audits fill most of the room and a few small ones run beside them.
	var lanes sync.WaitGroup
	lanes.Add(2)
	go func() { defer lanes.Done(); runLane(plan.bulk, 16, run) }()
	go func() { defer lanes.Done(); runLane(plan.side, 2, run) }()
	lanes.Wait()
	return errors.Join(failures...)
}

func measure(ctx context.Context, m bench.Model, path string, size int, seed uint64, method string, window int) error {
	sessions, truth, err := synth.Generate(synth.Options{Sessions: 60, Tokens: size, PerType: 4, Decoys: 2, Seed: seed})
	if err != nil {
		return err
	}
	f := casefile.Build(history.Number(sessions), 3_000_000)
	row, err := bench.Compare(ctx, m, f, truth, method, window)
	if err != nil {
		return err
	}
	outcome := dashboard.Outcome{
		Asked: size, Seed: seed, Method: method, Tokens: f.Tokens, Trimmed: f.Omitted,
		Found: row.Score.Found, Planted: row.Score.Planted, Reported: row.Score.Reported,
		Decoys: row.Score.Decoys, DecoysPlanted: len(truth.Decoys), Cost: row.Cost, Seconds: row.Took.Seconds(),
	}
	if method != "retrieval" {
		outcome.Read = row.Result.Read
	} else {
		outcome.Read = 0
	}
	data, err := json.MarshalIndent(outcome, "", "  ")
	if err != nil {
		return err
	}
	fmt.Printf("%-9s %6s seed %d: %d/%d found, %d reported, %s\n", method, report1(size), seed, outcome.Found, outcome.Planted, outcome.Reported, row.Took.Round(1e9))
	// Keep what was found and what was thrown out, so a low score can be explained.
	detail := filepath.Join(filepath.Dir(path), "detail")
	if err := os.MkdirAll(detail, 0o700); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(detail, filepath.Base(path)), row.Result); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func split(list string) []int {
	var out []int
	for _, part := range strings.Split(list, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func report1(size int) string { return fmt.Sprintf("%dK", size/1000) }
