package history

import (
	"encoding/json"
	"strings"
	"time"
)

type claudeLine struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Sidechain bool      `json:"isSidechain"`
	Meta      bool      `json:"isMeta"`
	Summary   bool      `json:"isCompactSummary"`
	Message   struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeBlock struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input"`
	Content json.RawMessage `json:"content"`
	IsError bool            `json:"is_error"`
}

// loadClaude reads one Claude Code transcript. The agent's private reasoning
// and its helpers' side conversations are left out.
func loadClaude(lines []string, s *Session) {
	for _, raw := range lines {
		var line claudeLine
		if json.Unmarshal([]byte(raw), &line) != nil || line.Sidechain || line.Meta || line.Summary {
			continue
		}
		if line.Type != "user" && line.Type != "assistant" {
			continue
		}
		if s.Start.IsZero() {
			s.Start = line.Timestamp
		}
		speaker := Agent
		if line.Type == "user" {
			speaker = User
		}
		for _, b := range claudeBlocks(line.Message.Content) {
			switch b.Type {
			case "text":
				if speaker != User || !injected(b.Text) {
					s.Add(speaker, "", b.Text, false)
				}
			case "tool_use":
				s.Add(Call, b.Name, toolInput(b.Input), false)
			case "tool_result":
				s.Add(Result, "", textOf(b.Content), b.IsError)
			}
		}
	}
}

// claudeBlocks accepts both forms of message content: plain text or blocks.
func claudeBlocks(content json.RawMessage) []claudeBlock {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return []claudeBlock{{Type: "text", Text: text}}
	}
	var blocks []claudeBlock
	_ = json.Unmarshal(content, &blocks)
	return blocks
}

// injected reports text the tool itself added to a user turn, which the person
// never typed.
func injected(text string) bool {
	text = strings.TrimSpace(text)
	for _, prefix := range []string{"<system-reminder>", "<command-", "<local-command", "<task-notification>", "<environment_context>", "<user_instructions>", "# AGENTS.md", "Caveat: The messages below"} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}
