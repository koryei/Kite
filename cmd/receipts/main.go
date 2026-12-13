// Command receipts audits a coding agent's history: did it do what it said?
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
)

const usage = `receipts: your coding agent said it was done. Check the receipts.

  receipts scan  [PATH...]            count what is in a history (no network)
  receipts audit [PATH...]            find where the agent let you down
  receipts ask   [PATH...] "question" ask anything about the whole history
  receipts demo                       write a made-up history with planted faults
  receipts bench -demo DIR            score whole history vs windows vs retrieval
  receipts study                      score methods as histories grow
  receipts dashboard                  watch usage and results in a browser

With no PATH, the history of the project in the current folder is used.
PATH is a Claude Code or Codex transcript, a folder of them (for example
~/.claude/projects/<project>), or an Atrui run folder.

Set SUBQ_API_KEY to your SubQ key. Run "receipts <command> -h" for flags.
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
		fmt.Fprintln(os.Stderr, "receipts:", err)
		os.Exit(1)
	}
}
