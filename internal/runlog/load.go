// Package runlog reads what an agent swarm left behind and turns it into one
// document, the "case file", that a model can read from start to finish.
package runlog

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Run is one swarm run: its job board, its event log and its commit history.
type Run struct {
	Board   []string // one JSON ticket per line
	Log     []string
	Commits []string // git log with changed files; may be empty

	TicketIDs map[string]bool
}

// Load reads a run from dir. It accepts both a flat folder and a real Atrui
// project, where the board and log live in swarm/ and .atrui/.
func Load(dir string) (*Run, error) {
	board, err := readFirst(dir, "TASKS.jsonl", "swarm/TASKS.jsonl")
	if err != nil {
		return nil, fmt.Errorf("job board: %w", err)
	}
	log, err := readFirst(dir, "swarm.log", ".atrui/swarm.log")
	if err != nil {
		return nil, fmt.Errorf("event log: %w", err)
	}
	commits, err := readFirst(dir, "commits.txt")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("commits: %w", err)
	}
	run := &Run{Board: board, Log: log, Commits: commits, TicketIDs: map[string]bool{}}
	for number, line := range board {
		var ticket struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(line), &ticket); err != nil || ticket.ID == "" {
			return nil, fmt.Errorf("job board line %d is not a ticket with an id", number+1)
		}
		run.TicketIDs[ticket.ID] = true
	}
	return run, nil
}

// readFirst returns the non-empty lines of the first of names that exists,
// with secrets and personal details removed.
func readFirst(dir string, names ...string) ([]string, error) {
	var missing error
	for _, name := range names {
		file, err := os.Open(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			missing = err
			continue
		}
		if err != nil {
			return nil, err
		}
		defer file.Close()
		var lines []string
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			if line := strings.TrimRight(scanner.Text(), " \r"); line != "" {
				lines = append(lines, Redact(line))
			}
		}
		return lines, scanner.Err()
	}
	return nil, missing
}
