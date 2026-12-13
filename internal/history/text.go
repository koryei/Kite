package history

import (
	"encoding/json"
	"sort"
	"strings"
)

// toolInput shows a tool call the way a person would read it: the command for
// a shell, otherwise each argument on its own line.
func toolInput(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		var nested map[string]any
		if json.Unmarshal([]byte(text), &nested) != nil {
			return text
		}
		raw = json.RawMessage(text)
	}
	var args map[string]any
	if json.Unmarshal(raw, &args) != nil {
		return string(raw)
	}
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		value, ok := args[k].(string)
		if !ok {
			encoded, _ := json.Marshal(args[k])
			value = string(encoded)
		}
		if k == "command" || k == "cmd" {
			b.WriteString(value + "\n")
		} else {
			b.WriteString(k + ": " + value + "\n")
		}
	}
	return b.String()
}

// textOf reads output that may be a string or a list of text blocks.
func textOf(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var blocks []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(raw, &blocks)
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}
