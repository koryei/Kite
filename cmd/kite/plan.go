package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// largeHistory is the size from which one request carries enough to be worth a
// place in the fast lane.
const largeHistory = 700_000

// auditJob is one history, one size and one method.
type auditJob struct {
	path   string
	size   int
	seed   int
	method string
}

type studyPlan struct {
	bulk  []auditJob // whole-history audits of large histories
	side  []auditJob // everything else
	total int        // audits this study covers, measured or not
}

// plan lists what is left to measure: every method on every size for the main
// seeds, then the whole history alone on the bulk seeds. Large histories go
// first within a seed, and audits already on disk are skipped so a stopped study
// can resume.
func plan(out string, sizes, seeds []int, methods []string, bulkSizes, bulkSeeds []int) studyPlan {
	var p studyPlan
	sizes = largestFirst(sizes)
	planned := map[string]bool{}
	add := func(size, seed int, method string, bulk bool) {
		path := filepath.Join(out, fmt.Sprintf("%d-%d-%s.json", size, seed, method))
		if planned[path] {
			return
		}
		planned[path] = true
		if _, err := os.Stat(path); err == nil {
			return
		}
		job := auditJob{path: path, size: size, seed: seed, method: method}
		if bulk {
			p.bulk = append(p.bulk, job)
		} else {
			p.side = append(p.side, job)
		}
	}
	for _, seed := range seeds {
		for _, size := range sizes {
			for _, method := range methods {
				add(size, seed, method, method == "whole" && size >= largeHistory)
			}
		}
	}
	for _, seed := range bulkSeeds {
		for _, size := range largestFirst(bulkSizes) {
			add(size, seed, "whole", true)
		}
	}
	// Results measured outside this plan still count towards it.
	if files, err := filepath.Glob(filepath.Join(out, "*.json")); err == nil {
		for _, file := range files {
			planned[file] = true
		}
	}
	p.total = len(planned)
	return p
}

func largestFirst(sizes []int) []int {
	sorted := slices.Clone(sizes)
	slices.Sort(sorted)
	slices.Reverse(sorted)
	return sorted
}

// runLane works through jobs with at most width of them under way.
func runLane(jobs []auditJob, width int, run func(auditJob)) {
	var wait sync.WaitGroup
	slots := make(chan struct{}, width)
	for _, job := range jobs {
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer wait.Done()
			defer func() { <-slots }()
			run(job)
		}()
	}
	wait.Wait()
}

// seedRange reads "101-112" as every seed from 101 to 112.
func seedRange(text string) []int {
	var seeds []int
	if from, to, found := strings.Cut(text, "-"); found {
		for n, last := atoi(from), atoi(to); n > 0 && n <= last; n++ {
			seeds = append(seeds, n)
		}
	}
	return seeds
}
