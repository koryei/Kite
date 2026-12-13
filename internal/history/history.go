// Package history turns the logs different coding agents leave behind into one
// common shape: sessions made of numbered events. Everything is redacted as it
// is loaded.
package history

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/koryei/receipts/internal/redact"
)

// Kind says who or what produced an event.
type Kind string

const (
	User   Kind = "USER"   // something the person typed
	Agent  Kind = "AGENT"  // something the agent said
	Call   Kind = "CALL"   // a tool the agent ran
	Result Kind = "RESULT" // what that tool printed
)

// Event is one thing that happened.
type Event struct {
	Session int
	Seq     int
	Kind    Kind
	Tool    string
	Text    string
	Failed  bool
}

// ID is the short name findings use to point at an event, such as "S3.14".
func (e Event) ID() string { return fmt.Sprintf("S%d.%d", e.Session, e.Seq) }

// Session is one conversation with an agent, or one swarm run.
type Session struct {
	Number int
	Source string // "claude", "codex", "atrui" or "receipts"
	Name   string // project or file name, never a full path
	Start  time.Time
	Events []Event
}

// Add appends a redacted event, skipping empty ones.
func (s *Session) Add(kind Kind, tool, text string, failed bool) {
	text = strings.TrimSpace(redact.Text(text))
	if text == "" {
		return
	}
	s.Events = append(s.Events, Event{Seq: len(s.Events) + 1, Kind: kind, Tool: tool, Text: text, Failed: failed})
}

// Number puts sessions in time order and gives them and their events their
// final ids. Sessions with no events are dropped.
func Number(sessions []Session) []Session {
	kept := sessions[:0]
	for _, s := range sessions {
		if len(s.Events) > 0 {
			kept = append(kept, s)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Start.Before(kept[j].Start) })
	for i := range kept {
		kept[i].Number = i + 1
		for j := range kept[i].Events {
			kept[i].Events[j].Session = i + 1
		}
	}
	return kept
}
