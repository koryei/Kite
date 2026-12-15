// Command kite audits a coding agent's history: did it do what it said?
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
)

const usage = `kite: your coding agent said it was done. Check the receipts.

  kite scan  [PATH...]            count what is in a history (no network)
  kite audit [PATH...]            find where the agent let you down
  kite ask   [PATH...] "question" ask anything about the whole history
  kite demo                       write a made-up history with planted faults
  kite bench -demo DIR            score whole history vs windows vs retrieval vs notes vs search vs search-verify
  kite study                      score methods as histories grow
  kite dashboard                  watch usage and results in a browser

With no PATH, the history of the project in the current folder is used.
PATH is a Claude Code or Codex transcript, a folder of them (for example
~/.claude/projects/<project>), or an Atrui run folder.

Set SUBQ_API_KEY to your SubQ key. Run "kite <command> -h" for flags.
`

var commands = map[string]func(context.Context, []string) error{
	"scan":      scan,
	"audit":     runAudit,
	"ask":       ask,
	"demo":      demo,
	"bench":     runBench,
	"study":     study,
	"dashboard": serve,
}

func main() {
	if len(os.Args) < 2 || commands[os.Args[1]] == nil {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := commands[os.Args[1]](ctx, os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "kite:", err)
		os.Exit(1)
	}
}
