package history

import (
	"os"
	"path/filepath"
)

// atruiFiles are the logs an Atrui swarm leaves, and where each may be found.
var atruiFiles = []struct {
	label string
	paths []string
}{
	{"job board (final state, one ticket per line)", []string{"TASKS.jsonl", "swarm/TASKS.jsonl"}},
	{"event log", []string{"swarm.log", ".atrui/swarm.log"}},
	{"commits (A added, M modified, D deleted)", []string{"commits.txt"}},
}

// loadAtrui reads a swarm run folder, one session per log, one event per line.
func loadAtrui(dir string) ([]Session, error) {
	var sessions []Session
	for _, f := range atruiFiles {
		for _, rel := range f.paths {
			path := filepath.Join(dir, rel)
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			lines, err := readLines(path)
			if err != nil {
				return nil, err
			}
			s := Session{Source: "atrui", Name: f.label, Start: info.ModTime()}
			for _, line := range lines {
				s.Add(Result, "", line, false)
			}
			sessions = append(sessions, s)
			break
		}
	}
	return sessions, nil
}
