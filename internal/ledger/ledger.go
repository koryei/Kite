// Package ledger keeps a running record of what has been sent to the model, so
// usage can be watched while work is going on. It holds counts, never content.
package ledger

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Entry is one line: a request starting, finishing or failing.
type Entry struct {
	Time       time.Time `json:"time"`
	ID         string    `json:"id"`
	Job        string    `json:"job"`
	Status     string    `json:"status"` // "start", "ok" or "error"
	Prompt     int       `json:"prompt,omitempty"`
	Cached     int       `json:"cached,omitempty"`
	Completion int       `json:"completion,omitempty"`
	Seconds    float64   `json:"seconds,omitempty"`
}

// Append adds one line. Each line is written in a single call, so several
// programs can share a file.
func Append(path string, e Entry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// Read returns every entry. A missing file means nothing has been sent yet, and
// a half-written last line is skipped.
func Read(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var entries []Entry
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var e Entry
		if json.Unmarshal(scanner.Bytes(), &e) == nil {
			entries = append(entries, e)
		}
	}
	return entries, scanner.Err()
}
