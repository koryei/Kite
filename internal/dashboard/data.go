// Package dashboard shows, in a browser, what is being sent to the model right
// now and what the measurements say so far.
package dashboard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/koryei/receipts/internal/ledger"
	"github.com/koryei/receipts/internal/savant"
)

// Outcome is one measured audit: a history of one size read one way.
type Outcome struct {
	Asked         int     `json:"asked"` // history size requested
	Read          int     `json:"read"`  // tokens the service counted, when it saw everything at once
	Tokens        int     `json:"tokens"`
	Trimmed       int     `json:"sessions_left_out"`
	Seed          uint64  `json:"seed"`
	Method        string  `json:"method"`
	Found         int     `json:"found"`
	Planted       int     `json:"planted"`
	Reported      int     `json:"reported"`
	Decoys        int     `json:"decoys"`
	DecoysPlanted int     `json:"decoys_planted"`
	Cost          float64 `json:"cost"`
	Seconds       float64 `json:"seconds"`
}

// Point sums the runs of one method at one history size.
type Point struct {
	Size   int    `json:"size"`
	Method string `json:"method"`
	Runs   int    `json:"runs"`
	Found  int    `json:"found"`
	Of     int    `json:"planted"`
	Said   int    `json:"reported"`
	Decoys int    `json:"decoys"`
	DOf    int    `json:"decoys_planted"`
}

// Job is one named piece of work and what it has used.
type Job struct {
	Name     string    `json:"name"`
	Requests int       `json:"requests"`
	Running  int       `json:"running"`
	Tokens   int       `json:"tokens"`
	Failed   int       `json:"failed"`
	Last     time.Time `json:"last"`
}

// Bucket is the tokens that finished in one stretch of time.
type Bucket struct {
	At     time.Time `json:"at"`
	Fresh  int       `json:"fresh"`
	Cached int       `json:"cached"`
}

// Snapshot is everything the page draws.
type Snapshot struct {
	Now      time.Time `json:"now"`
	Deadline time.Time `json:"deadline"`
	Prompt   int       `json:"prompt"`
	Cached   int       `json:"cached"`
	Output   int       `json:"output"`
	Requests int       `json:"requests"`
	Running  int       `json:"running"`
	Cost     float64   `json:"cost"`
	Timeline []Bucket  `json:"timeline"`
	Jobs     []Job     `json:"jobs"`
	Points   []Point   `json:"points"`
	Failed   int       `json:"failed"`
	Planned  int       `json:"planned"` // audits the study means to measure
	Goal     int       `json:"goal"`    // tokens aimed for, if any
	Credit   string    `json:"credit"`
	Older    bool      `json:"older"` // whether another dashboard sits behind this one
}

const (
	bucketSize = 10 * time.Minute
	// A request that never reported an end is assumed lost after this long.
	forgottenAfter = 30 * time.Minute
)

// Collect reads the ledger and the study folder.
func Collect(ledgerFile, studyDir string, now, deadline time.Time) (Snapshot, error) {
	s := Snapshot{Now: now, Deadline: deadline, Timeline: []Bucket{}, Jobs: []Job{}, Points: []Point{}}
	entries, err := ledger.Read(ledgerFile)
	if err != nil {
		return s, err
	}
	s.addUsage(entries)
	// The study writes how many audits it means to run.
	if planned, err := os.ReadFile(filepath.Join(studyDir, "planned")); err == nil {
		s.Planned, _ = strconv.Atoi(strings.TrimSpace(string(planned)))
	}
	outcomes, err := readOutcomes(studyDir)
	s.Points = summarise(outcomes)
	return s, err
}

func (s *Snapshot) addUsage(entries []ledger.Entry) {
	jobs := map[string]*Job{}
	open := map[string]ledger.Entry{}
	buckets := map[time.Time]*Bucket{}
	for _, e := range entries {
		job := jobs[e.Job]
		if job == nil {
			job = &Job{Name: e.Job}
			jobs[e.Job] = job
		}
		job.Last = e.Time
		if e.Status == "start" {
			open[e.ID] = e
			continue
		}
		delete(open, e.ID)
		if e.Status == "error" {
			job.Failed++
			s.Failed++
			continue
		}
		job.Requests++
		job.Tokens += e.Prompt + e.Completion
		s.Requests++
		s.Prompt += e.Prompt
		s.Cached += e.Cached
		s.Output += e.Completion
		at := e.Time.Truncate(bucketSize)
		if buckets[at] == nil {
			buckets[at] = &Bucket{At: at}
		}
		buckets[at].Fresh += e.Prompt - e.Cached + e.Completion
		buckets[at].Cached += e.Cached
	}
	for _, e := range open {
		if s.Now.Sub(e.Time) < forgottenAfter {
			jobs[e.Job].Running++
			s.Running++
		}
	}
	usage := savant.Usage{Prompt: s.Prompt, Completion: s.Output}
	usage.Details.Cached = s.Cached
	s.Cost = usage.Cost()
	for _, b := range buckets {
		s.Timeline = append(s.Timeline, *b)
	}
	slices.SortFunc(s.Timeline, func(a, b Bucket) int { return a.At.Compare(b.At) })
	for _, j := range jobs {
		s.Jobs = append(s.Jobs, *j)
	}
	slices.SortFunc(s.Jobs, func(a, b Job) int { return b.Last.Compare(a.Last) })
}

func readOutcomes(dir string) ([]Outcome, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var out []Outcome
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var o Outcome
		// A file still being written is picked up on the next look.
		if json.Unmarshal(data, &o) == nil && o.Planted > 0 {
			out = append(out, o)
		}
	}
	return out, nil
}

// sameSize merges requested sizes that produced histories of the same size. The
// generator has a smallest history it can write, so small requests collide.
func sameSize(outcomes []Outcome) map[int]int {
	total, runs := map[int]int{}, map[int]int{}
	for _, o := range outcomes {
		if o.Method == "whole" && o.Read > 0 {
			total[o.Asked] += o.Read
			runs[o.Asked]++
		}
	}
	asked := []int{}
	for _, o := range outcomes {
		if !slices.Contains(asked, o.Asked) {
			asked = append(asked, o.Asked)
		}
	}
	slices.Sort(asked)
	group := map[int]int{}
	first, measured := 0, 0
	for _, size := range asked {
		mean := 0
		if runs[size] > 0 {
			mean = total[size] / runs[size]
		}
		// Within a twentieth of each other counts as the same history size.
		if mean == 0 || measured == 0 || mean-measured > measured/20 {
			first, measured = size, mean
		}
		group[size] = first
	}
	return group
}

// summarise adds up runs of one method on histories of one size.
func summarise(outcomes []Outcome) []Point {
	type key struct {
		asked  int
		method string
	}
	group := sameSize(outcomes)
	points := map[key]*Point{}
	read := map[int][]int{} // measured sizes of whole-history runs
	for _, o := range outcomes {
		size := group[o.Asked]
		k := key{size, o.Method}
		p := points[k]
		if p == nil {
			p = &Point{Method: o.Method}
			points[k] = p
		}
		p.Runs++
		p.Found += o.Found
		p.Of += o.Planted
		p.Said += o.Reported
		p.Decoys += o.Decoys
		p.DOf += o.DecoysPlanted
		if o.Method == "whole" && o.Read > 0 {
			read[size] = append(read[size], o.Read)
		}
	}
	out := []Point{}
	for k, p := range points {
		// Show sizes as the service counted them; until then, as asked for.
		p.Size = k.asked
		if measured := read[k.asked]; len(measured) > 0 {
			total := 0
			for _, n := range measured {
				total += n
			}
			p.Size = total / len(measured)
		}
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Point) int {
		if a.Size != b.Size {
			return a.Size - b.Size
		}
		return len(a.Method) - len(b.Method)
	})
	return out
}
