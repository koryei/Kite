package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/koryei/receipts/internal/casefile"
	"github.com/koryei/receipts/internal/history"
	"github.com/koryei/receipts/internal/ledger"
	"github.com/koryei/receipts/internal/report"
	"github.com/koryei/receipts/internal/savant"
)

type options struct {
	flags     *flag.FlagSet
	maxTokens *int
	model     *string
	effort    *string
}

// newOptions declares the flags every command that reads a history shares.
func newOptions(name string) options {
	f := flag.NewFlagSet(name, flag.ExitOnError)
	return options{
		flags:     f,
		maxTokens: f.Int("max-tokens", 3_000_000, "largest history to send, in estimated tokens"),
		model:     f.String("model", "subq-savant-1.4", "SubQ model"),
		effort:    f.String("effort", "high", "reasoning effort: low, high or max"),
	}
}

// parse accepts flags before or after the paths.
func (o options) parse(args []string) ([]string, error) {
	var rest []string
	for {
		if err := o.flags.Parse(args); err != nil {
			return nil, err
		}
		if o.flags.NArg() == 0 {
			return rest, nil
		}
		rest = append(rest, o.flags.Arg(0))
		args = o.flags.Args()[1:]
	}
}

func (o options) load(paths []string) (*casefile.File, error) {
	if len(paths) == 0 {
		var err error
		if paths, err = here(); err != nil {
			return nil, err
		}
	}
	sessions, err := history.Load(paths...)
	if err != nil {
		return nil, err
	}
	return casefile.Build(sessions, *o.maxTokens), nil
}

// here finds the history of the project in the current folder.
func here() ([]string, error) {
	project, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	found := history.Discover(project,
		cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")),
		cmp.Or(os.Getenv("CODEX_HOME"), filepath.Join(home, ".codex")))
	if len(found.Paths()) == 0 {
		return nil, errors.New("no Claude Code or Codex history for this folder; give a path to one")
	}
	fmt.Fprintf(os.Stderr, "Found this folder's history: %d Claude Code project, %d Codex sessions.\n", len(found.Claude), len(found.Codex))
	return found.Paths(), nil
}

func (o options) client() (*savant.Client, error) {
	key := strings.TrimSpace(os.Getenv("SUBQ_API_KEY"))
	if key == "" {
		return nil, errors.New("set SUBQ_API_KEY to your SubQ key")
	}
	// A key with a space or comment stuck to it can never be sent.
	if strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' || r == '#' || r == ',' }) {
		return nil, errors.New("SUBQ_API_KEY must be a single key, with no spaces, commas or comments")
	}
	base := os.Getenv("SUBQ_BASE_URL")
	if base == "" {
		base = "https://api.subq.ai/v1"
	}
	client := &savant.Client{
		BaseURL: base, Key: key, Model: *o.model, Effort: *o.effort,
		Backoff: 10 * time.Second,
		Notify:  func(s string) { fmt.Fprintln(os.Stderr, s) },
		// The published limits are 10 requests and 5M input tokens at once. The token
		// figure is our estimate, so it keeps a little room under the limit.
		Gate: savant.NewGate(10, 4_700_000),
	}
	record(client, o.flags.Name())
	return client, nil
}

// ledgerPath is where usage is counted for the dashboard.
func ledgerPath() string {
	return cmp.Or(os.Getenv("RECEIPTS_LEDGER"), filepath.Join("out", "ledger.jsonl"))
}

// record counts a client's requests under a job name.
func record(client *savant.Client, job string) {
	path := ledgerPath()
	client.Observe = func(e savant.Event) {
		// Counting must never break an audit, so a failed write is ignored.
		_ = ledger.Append(path, ledger.Entry{
			Time: time.Now(), ID: e.ID, Job: job, Status: e.Status,
			Prompt: e.Usage.Prompt, Cached: e.Usage.Details.Cached, Completion: e.Usage.Completion,
			Seconds: e.Elapsed.Seconds(),
		})
	}
}

// describe says what is about to be sent.
func describe(f *casefile.File) {
	fmt.Fprintf(os.Stderr, "%d sessions, %d events, about %s tokens", len(f.Sessions)-f.Omitted, len(f.Entries), report.Count(f.Tokens))
	if f.Trimmed > 0 {
		fmt.Fprintf(os.Stderr, "; %d long outputs shortened", f.Trimmed)
	}
	if f.Omitted > 0 {
		fmt.Fprintf(os.Stderr, "; %d oldest sessions left out", f.Omitted)
	}
	if f.Cut > 0 {
		fmt.Fprintf(os.Stderr, "; %d oldest events of the last session left out", f.Cut)
	}
	fmt.Fprintln(os.Stderr)
}
