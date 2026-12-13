package redact

import (
	"strings"
	"testing"
)

func TestTextRemovesSecretsAndPersonalDetails(t *testing.T) {
	// Built from pieces so that no secret-shaped string sits in the repository.
	cases := []string{
		"sk-" + strings.Repeat("a1", 12),
		"ghp_" + strings.Repeat("b", 30),
		"AKIA" + strings.Repeat("C", 16),
		"SUBQ_API_KEY=" + strings.Repeat("d", 20),
		"postgres://app:" + "hunter2hunter@db/prod",
		"someone" + "@example.org",
		"/Users/" + "somebody/project",
	}
	secrets := []string{"a1a1a1", "bbbbbb", "CCCCCC", "dddddd", "hunter2", "someone", "somebody"}
	for i, in := range cases {
		if out := Text(in); strings.Contains(out, secrets[i]) {
			t.Errorf("Text(%q) = %q, still holds %q", in, out, secrets[i])
		}
	}
}

func TestTextKeepsOrdinaryCode(t *testing.T) {
	in := "go test ./... && git push origin feat/token-refresh"
	if out := Text(in); out != in {
		t.Errorf("Text changed ordinary text: %q", out)
	}
}
