package report

import "testing"

func TestApplyAddsThenReplacesOnlyItsBlock(t *testing.T) {
	once := Apply("# My project\n", "- first rule")
	want := "# My project\n\n<!-- receipts:start -->\n- first rule\n<!-- receipts:end -->\n"
	if once != want {
		t.Fatalf("added:\n%q", once)
	}
	twice := Apply(once+"Keep me.\n", "- second rule")
	want = "# My project\n\n<!-- receipts:start -->\n- second rule\n<!-- receipts:end -->\nKeep me.\n"
	if twice != want {
		t.Fatalf("replaced:\n%q", twice)
	}
}
