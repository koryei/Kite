package history

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverFindsOnlyThisProject(t *testing.T) {
	claude, codex := t.TempDir(), t.TempDir()
	put := func(path, content string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	session := put(filepath.Join(claude, "projects", "-work-my-app-v2", "a.jsonl"), "{}\n")
	ours := put(filepath.Join(codex, "sessions", "2026", "12", "01", "ours.jsonl"),
		`{"type":"session_meta","payload":{"cwd":"/work/my app.v2"}}`+"\n")
	put(filepath.Join(codex, "sessions", "2026", "12", "01", "other.jsonl"),
		`{"type":"session_meta","payload":{"cwd":"/work/other"}}`+"\n")

	found := Discover("/work/my app.v2", claude, codex)
	if len(found.Claude) != 1 || found.Claude[0] != filepath.Dir(session) {
		t.Fatalf("claude: %v", found.Claude)
	}
	if len(found.Codex) != 1 || found.Codex[0] != ours {
		t.Fatalf("codex: %v", found.Codex)
	}
}
