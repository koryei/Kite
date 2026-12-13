package dashboard

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/koryei/receipts/internal/ledger"
)

func TestCollectAddsUpUsageAndResults(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "ledger.jsonl")
	now := time.Now()
	for _, e := range []ledger.Entry{
		{Time: now, ID: "1", Job: "audit", Status: "start"},
		{Time: now, ID: "1", Job: "audit", Status: "ok", Prompt: 1_000_000, Cached: 500_000, Completion: 1000},
		{Time: now, ID: "2", Job: "audit", Status: "start"},
		{Time: now.Add(-time.Hour), ID: "3", Job: "audit", Status: "start"},
	} {
		if err := ledger.Append(file, e); err != nil {
			t.Fatal(err)
		}
	}
	result := `{"asked":100000,"read":90000,"method":"whole","found":15,"planted":16,"reported":15}`
	if err := os.WriteFile(filepath.Join(dir, "a.json"), []byte(result), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Collect(file, dir, now, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Prompt != 1_000_000 || s.Running != 1 || s.Requests != 1 || len(s.Points) != 1 || s.Points[0].Size != 90000 {
		t.Errorf("%+v", s)
	}
}

func TestSizesThatMadeTheSameHistoryAreOnePoint(t *testing.T) {
	run := func(asked, read int) Outcome {
		return Outcome{Asked: asked, Read: read, Method: "whole", Found: 1, Planted: 2}
	}
	points := summarise([]Outcome{run(100_000, 521_000), run(300_000, 522_000), run(700_000, 880_000)})
	if len(points) != 2 || points[0].Runs != 2 || points[1].Runs != 1 {
		t.Errorf("%+v", points)
	}
}
