package history

import (
	"encoding/json"
	"io"
	"time"
)

// The "receipts" format is a plain one-event-per-line file. The benchmark
// writes it, and it lets any other tool feed its history in.
type nativeLine struct {
	Kind   Kind      `json:"kind"`
	Tool   string    `json:"tool,omitempty"`
	Text   string    `json:"text"`
	Failed bool      `json:"failed,omitempty"`
	Time   time.Time `json:"time,omitzero"`
}

func loadNative(lines []string, s *Session) {
	for _, raw := range lines {
		var line nativeLine
		if json.Unmarshal([]byte(raw), &line) != nil {
			continue
		}
		if s.Start.IsZero() {
			s.Start = line.Time
		}
		s.Add(line.Kind, line.Tool, line.Text, line.Failed)
	}
}

// Write saves a session in the "receipts" format.
func Write(w io.Writer, s Session) error {
	enc := json.NewEncoder(w)
	for i, e := range s.Events {
		line := nativeLine{Kind: e.Kind, Tool: e.Tool, Text: e.Text, Failed: e.Failed}
		if i == 0 {
			line.Time = s.Start
		}
		if err := enc.Encode(line); err != nil {
			return err
		}
	}
	return nil
}
