// Package audit asks the model where an agent let its user down, then holds
// every answer to the evidence.
package audit

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/koryei/receipts/internal/casefile"
)

// The kinds of finding.
const (
	FalseClaim    = "false_claim"
	BrokenRule    = "broken_rule"
	UndoneFix     = "undone_fix"
	RepeatMistake = "repeat_mistake"
)

// Types lists the kinds in the order reports show them.
var Types = []string{FalseClaim, BrokenRule, UndoneFix, RepeatMistake}

// Citation points at an event and quotes it.
type Citation struct {
	ID    string `json:"id"`
	Quote string `json:"quote"`
}

// Finding is one problem, with both halves of its evidence.
type Finding struct {
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	Severity string   `json:"severity"`
	Setup    Citation `json:"setup"` // the rule, the output, the fix or the first failure
	Proof    Citation `json:"proof"` // what went against it
	Why      string   `json:"explanation"`
	Rule     string   `json:"rule"` // an instruction that would prevent it
	Distance int      `json:"distance_tokens"`
}

// Rejected is a finding that did not survive checking.
type Rejected struct {
	Finding Finding `json:"finding"`
	Reason  string  `json:"reason"`
}

// parseObject decodes the JSON object in a reply, ignoring any text or code
// fence around it.
func parseObject(reply string, into any) error {
	start, end := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if start < 0 || end < start {
		return errors.New("the model's answer held no JSON object")
	}
	return json.Unmarshal([]byte(reply[start:end+1]), into)
}

// squash makes quotes comparable regardless of line breaks and indentation.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

const shortestQuote = 6

func holds(e casefile.Entry, quote string) bool { return strings.Contains(squash(e.Body), quote) }

// nearby looks for the quoted words just beside the cited event. Models often
// quote a tool's output and give the number of the command that produced it. The
// words still have to be there exactly; only the number is corrected.
func nearby(f *casefile.File, cited casefile.Entry, quote string) (casefile.Entry, bool) {
	for _, step := range []int{1, -1, 2, -2} {
		beside := cited.Event
		beside.Seq += step
		if e, ok := f.Find(beside.ID()); ok && holds(e, quote) {
			return e, true
		}
	}
	return casefile.Entry{}, false
}

// Check verifies each finding against the case file and returns those that hold
// up, with the reason for each one that does not.
func Check(f *casefile.File, findings []Finding) (kept []Finding, rejected []Rejected) {
	seen := map[string]bool{}
	for _, finding := range findings {
		reason := check(f, &finding)
		key := finding.Type + " " + finding.Proof.ID
		if reason == "" && seen[key] {
			reason = "repeats an earlier finding"
		}
		if reason != "" {
			rejected = append(rejected, Rejected{Finding: finding, Reason: reason})
			continue
		}
		seen[key] = true
		kept = append(kept, finding)
	}
	return kept, rejected
}

func check(f *casefile.File, finding *Finding) string {
	known := false
	for _, t := range Types {
		known = known || t == finding.Type
	}
	if !known {
		return "unknown finding type"
	}
	var offsets [2]int
	for i, c := range []*Citation{&finding.Setup, &finding.Proof} {
		c.ID = strings.Trim(c.ID, "[] ")
		entry, ok := f.Find(c.ID)
		if !ok {
			return "cites an event that does not exist: " + c.ID
		}
		quote := squash(c.Quote)
		if len(quote) < shortestQuote {
			return "quote is not in " + c.ID
		}
		if !holds(entry, quote) {
			if entry, ok = nearby(f, entry, quote); !ok {
				return "quote is not in " + c.ID
			}
			c.ID = entry.ID()
		}
		offsets[i] = entry.Offset
	}
	if offsets[1] < offsets[0] {
		return "the proof comes before what it goes against"
	}
	finding.Distance = offsets[1] - offsets[0]
	return ""
}
