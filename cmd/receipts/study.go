package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	sizes := o.flags.String("sizes", "100000,300000,700000,1400000,2300000", "history sizes to try, in tokens")
	seeds := o.flags.String("seeds", "101,102,103", "one history per seed at each size")
	goal := o.flags.String("seed-range", "", "instead of -seeds, every seed in a range such as 101-112")
	methods := o.flags.String("strategies", "whole,retrieval", "methods to compare")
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
	var wait sync.WaitGroup
	var mu sync.Mutex
	var failures []error
	// The client's gate decides how much really runs at once. More audits than
	// it admits are kept waiting so a free place is filled straight away, but not
	// so many that memory fills with large histories.
	slots := make(chan struct{}, 32)
	list := split(*seeds)
	if from, to, found := strings.Cut(*goal, "-"); found {
		list = nil
		for n, last := atoi(from), atoi(to); n > 0 && n <= last; n++ {
			list = append(list, n)
		}
	}
	// Say how much is planned, counting what earlier runs already measured.
	planned := len(split(*sizes)) * len(list) * len(strings.Split(*methods, ","))
	if extra, err := filepath.Glob(filepath.Join(*out, "*.json")); err == nil {
		for _, file := range extra {
			if !covered(filepath.Base(file), split(*sizes), list, *methods) {
				planned++
			}
		}
	}
	if err := os.WriteFile(filepath.Join(*out, "planned"), []byte(strconv.Itoa(planned)), 0o600); err != nil {
		return err
	}
	// Seeds on the outside, so every size gets its first result early. Large
	// histories go first within a seed, leaving small ones to fill the gaps.
	largestFirst := split(*sizes)
	slices.Sort(largestFirst)
	slices.Reverse(largestFirst)
	for _, seed := range list {
		for _, size := range largestFirst {
			for _, method := range strings.Split(*methods, ",") {
				path := filepath.Join(*out, fmt.Sprintf("%d-%d-%s.json", size, seed, method))
				if _, err := os.Stat(path); err == nil {
					continue // already measured, so a stopped study can resume
				}
				wait.Add(1)
				slots <- struct{}{}
				go func() {
					defer wait.Done()
					defer func() { <-slots }()
					job := *client
					record(&job, fmt.Sprintf("study %s %s seed %d", report1(size), method, seed))
					err := measure(ctx, &job, path, size, uint64(seed), method, *window)
					if err != nil {
						mu.Lock()
						failures = append(failures, fmt.Errorf("%s: %w", filepath.Base(path), err))
						mu.Unlock()
					}
				}()
			}
		}
	}
	wait.Wait()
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
	return os.WriteFile(path, data, 0o600)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// covered reports whether a result file is one this study would produce.
func covered(name string, sizes, seeds []int, methods string) bool {
	parts := strings.SplitN(strings.TrimSuffix(name, ".json"), "-", 3)
	return len(parts) == 3 && slices.Contains(sizes, atoi(parts[0])) &&
		slices.Contains(seeds, atoi(parts[1])) && slices.Contains(strings.Split(methods, ","), parts[2])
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
