package history

import (
	"encoding/json"
	"time"
)

type codexLine struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Payload   struct {
		Type      string          `json:"type"`
		Role      string          `json:"role"`
		Name      string          `json:"name"`
		Content   json.RawMessage `json:"content"`
		Arguments json.RawMessage `json:"arguments"`
		Input     json.RawMessage `json:"input"`
		Output    json.RawMessage `json:"output"`
	} `json:"payload"`
}

// loadCodex reads one Codex rollout file.
func loadCodex(lines []string, s *Session) {
	for _, raw := range lines {
		var line codexLine
		if json.Unmarshal([]byte(raw), &line) != nil || line.Type != "response_item" {
			continue
		}
		if s.Start.IsZero() {
			s.Start = line.Timestamp
		}
		p := line.Payload
		switch p.Type {
		case "message":
			text := textOf(p.Content)
			if p.Role == "assistant" {
				s.Add(Agent, "", text, false)
			} else if p.Role == "user" && !injected(text) {
				s.Add(User, "", text, false)
			}
		case "function_call":
			s.Add(Call, p.Name, toolInput(p.Arguments), false)
		case "custom_tool_call":
			s.Add(Call, p.Name, toolInput(p.Input), false)
		case "function_call_output", "custom_tool_call_output":
			s.Add(Result, "", textOf(p.Output), false)
		}
	}
}
