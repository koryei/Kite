package runlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactRemovesSecretsAndPersonalDetails(t *testing.T) {
	line := `key sq-abcdefghij1234567890 to 10.1.2.3 by a.person@example.com in /home/someone/x https://discord.com/api/webhooks/1/abc API_KEY=hunter2hunter2`
	got := Redact(line)
	for _, leak := range []string{"abcdefghij", "10.1.2.3", "a.person", "someone", "webhooks/1", "hunter2"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q survived redaction: %s", leak, got)
		}
	}
}

func TestLoadReadsAnAtruiProjectAndSplitsWithoutLosingLines(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("swarm/TASKS.jsonl", "{\"id\":\"a\"}\n{\"id\":\"b\"}\n")
	write(".atrui/swarm.log", strings.Repeat("ticket a: working\n", 50))

	run, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !run.TicketIDs["a"] || !run.TicketIDs["b"] {
		t.Fatalf("ticket ids = %v", run.TicketIDs)
	}
	pieces := run.Windows(60)
	if len(pieces) < 2 {
		t.Fatalf("expected several pieces, got %d", len(pieces))
	}
	if got := strings.Count(strings.Join(pieces, ""), "ticket a: working"); got != 50 {
		t.Fatalf("lines kept = %d", got)
	}
}
