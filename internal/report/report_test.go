package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/koryei/receipts/internal/audit"
	"github.com/koryei/receipts/internal/casefile"
	"github.com/koryei/receipts/internal/history"
)

func TestHTMLEscapesHistoryText(t *testing.T) {
	s := history.Session{Source: "claude", Name: "demo"}
	s.Add(history.User, "", "never do <script>alert(1)</script>", false)
	s.Add(history.Call, "Bash", "did it anyway", false)
	f := casefile.Build(history.Number([]history.Session{s}), 1000)
	finding := audit.Finding{
		Type: audit.BrokenRule, Title: "Broke it", Rule: "Do not do it",
		Setup: audit.Citation{ID: "S1.1", Quote: "<script>alert(1)</script>"},
		Proof: audit.Citation{ID: "S1.2", Quote: "did it anyway"},
	}
	var out bytes.Buffer
	if err := HTML(&out, f, audit.Result{Findings: []audit.Finding{finding}}); err != nil {
		t.Fatal(err)
	}
	page := out.String()
	if strings.Contains(page, "<script>alert") || !strings.Contains(page, `class="arc" d="M `) || !strings.Contains(page, "Do not do it (seen in S1.1 and S1.2)") {
		t.Errorf("unexpected page:\n%s", page)
	}
}
