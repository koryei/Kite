package history

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadClaude(t *testing.T) {
	path := write(t, "a.jsonl", `{"type":"user","timestamp":"2026-01-02T00:00:00Z","message":{"content":"never force push"}}
{"type":"user","message":{"content":"<system-reminder>not typed</system-reminder>"}}
{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"private"},{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":[{"type":"text","text":"FAIL"}],"is_error":true}]}}`)
	sessions, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got := sessions[0].Events
	if len(got) != 3 || got[0].Kind != User || got[1].Text != "go test ./..." || !got[2].Failed || got[2].ID() != "S1.3" {
		t.Fatalf("unexpected events: %+v", got)
	}
}

func TestLoadCodex(t *testing.T) {
	path := write(t, "b.jsonl", `{"type":"session_meta","payload":{}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"add a retry"}]}}
{"type":"response_item","payload":{"type":"function_call","name":"shell","arguments":"{\"cmd\":\"ls\"}"}}
{"type":"response_item","payload":{"type":"function_call_output","output":"main.go"}}`)
	sessions, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got := sessions[0].Events
	if sessions[0].Source != "codex" || len(got) != 3 || got[1].Text != "ls" {
		t.Fatalf("unexpected events: %+v", got)
	}
}
