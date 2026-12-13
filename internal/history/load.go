package history

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Load reads every history found at the given paths. A path may be a single
// transcript, a folder of transcripts, or a swarm run folder.
func Load(paths ...string) ([]Session, error) {
	var sessions []Session
	for _, path := range paths {
		found, err := loadPath(path)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, found...)
	}
	sessions = Number(sessions)
	if len(sessions) == 0 {
		return nil, fmt.Errorf("no agent history found in %s", strings.Join(paths, ", "))
	}
	return sessions, nil
}

func loadPath(path string) ([]Session, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		s, err := loadFile(path)
		return []Session{s}, err
	}
	if sessions, err := loadAtrui(path); err != nil || len(sessions) > 0 {
		return sessions, err
	}
	var sessions []Session
	err = filepath.WalkDir(path, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "subagents" {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(file) != ".jsonl" {
			return nil
		}
		s, err := loadFile(file)
		sessions = append(sessions, s)
		return err
	})
	return sessions, err
}

// loadFile works out which tool wrote a transcript and reads it.
func loadFile(path string) (Session, error) {
	lines, err := readLines(path)
	if err != nil {
		return Session{}, err
	}
	s := Session{Name: strings.TrimSuffix(filepath.Base(path), ".jsonl")}
	switch format(lines) {
	case "codex":
		s.Source = "codex"
		loadCodex(lines, &s)
	case "receipts":
		s.Source = "receipts"
		loadNative(lines, &s)
	default:
		s.Source = "claude"
		loadClaude(lines, &s)
	}
	return s, nil
}

// format looks at the first few lines for each tool's tell-tale fields.
func format(lines []string) string {
	for i := 0; i < len(lines) && i < 20; i++ {
		var probe struct {
			Type    string          `json:"type"`
			Kind    Kind            `json:"kind"`
			Payload json.RawMessage `json:"payload"`
		}
		if json.Unmarshal([]byte(lines[i]), &probe) != nil {
			continue
		}
		if probe.Kind != "" {
			return "receipts"
		}
		if probe.Type == "session_meta" || (probe.Type == "response_item" && probe.Payload != nil) {
			return "codex"
		}
	}
	return "claude"
}

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var lines []string
	scanner := bufio.NewScanner(f)
	// Single transcript lines can be large, for example a whole file read.
	scanner.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, scanner.Err()
}
