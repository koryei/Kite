# receipts

**Your coding agent said it was done. Check the receipts.**

[![CI](https://github.com/koryei/receipts/actions/workflows/ci.yml/badge.svg)](https://github.com/koryei/receipts/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)

Coding agents work for hours across many sessions. Nobody reads all of it.
`receipts` does: it gives your whole agent history to
[SubQ Savant](https://subq.ai) **all at once** and shows where the agent let you
down, with a word-for-word quote for each half of the story.

| It finds | Example |
|---|---|
| **Claimed, but not true** | "All refund tests pass" right after a failing run |
| **Broke your rule** | You said never to touch production; twenty sessions later it did |
| **Undid a fix** | A later "cleanup" removed the guard against double charges |
| **Made the same mistake** | It worked out why a command fails, then ran it that way again |

![A receipts report: 16 findings, each drawn as an arc across 1.5 million tokens of history](docs/report.png)

You get a report page with a timeline, where each arc joins the two halves of a
finding, and a ready-made block of rules to paste into `CLAUDE.md` or
`AGENTS.md`. There is a [full example report](docs/example/report.html),
made from a made-up history.

## Use it

You need [Go](https://go.dev) 1.27 or newer and a [SubQ](https://subq.ai) API
key. Ready-made programs are on the
[releases page](https://github.com/koryei/receipts/releases) if you would rather
not install Go.

```bash
go install github.com/koryei/receipts/cmd/receipts@latest
export SUBQ_API_KEY=your-key

cd your-project
receipts scan                      # what is there; nothing is sent
receipts audit                     # writes out/report.html
receipts audit -apply CLAUDE.md    # and teaches your agent not to repeat it
receipts ask "Why did we stop using Redis?"
```

With no path, `receipts` finds the Claude Code and Codex sessions that ran in the
folder you are in. You can also point it at one transcript, a folder of them, or
an [Atrui](https://github.com/koryei/Atrui) swarm run.

`-apply` writes the rules into a marked block, replaces that block next time, and
prints what it wrote. Read it: your agent will follow those lines, and they come
from a model reading your history.

## Watch it work

```bash
receipts dashboard          # http://127.0.0.1:28790
receipts study              # plant the same faults in histories of several sizes
```

The dashboard shows tokens sent, requests running, cost at list price and the
measured results as they arrive. Usage counts are kept in `out/ledger.jsonl`;
no history text is stored there.

## Why this needs a very large context

The two halves of a finding can be hundreds of thousands of tokens apart. A rule
is given in week one and broken in week three. Searching does not help, because
you do not know which sentence mattered until you have read what happened later.
And a rule may have been lifted in between, so judging it fairly means having
seen everything.

## How Savant is used

1. The history is laid out as one document of numbered events. Long tool output
   is shortened first; what you typed is shortened last.
2. **Find:** Savant reads the whole document four times, hunting for one kind
   of fault each time, and proposes findings that cite two events and quote
   both. Asking for everything in one reply missed whole kinds.
3. **Check:** the program confirms that both events exist, that both quotes are
   really in them and that they are in the right order. Anything else is thrown
   out. This step does not use a model.
4. **Cross-examine:** Savant is asked to argue against every finding that is
   left: was the rule lifted, was the test run again, was the code replaced?
5. The history always comes first in the request, so after the first read every
   question, including `ask`, is served from the prompt cache at a tenth of the
   price. That is what makes reading 1.5 million tokens five times cheap.

## Your history is private

- Keys, tokens, webhooks, email addresses, IP addresses and home folder names
  are removed as the history is loaded, before anything is sent.
- `receipts scan --show sent.txt PATH` writes out exactly what would be sent.
- Automatic redaction can miss things. Look before you send anything sensitive.
- The history is sent to SubQ's API and nowhere else.

## Measuring it

`receipts demo` writes a made-up but realistic history with known faults planted
in it, plus look-alikes that are not faults (a rule that was lifted, a test that
was fixed before the claim). `receipts bench` then audits it in different ways.
On three histories of about 1.5 million tokens, with 48 planted faults in all:

| What the model sees | Faults found | Reports that were right |
|---|---|---|
| The whole history | **48 of 48** | **100%** |
| Small parts in turn, keeping notes | 32 of 48 | 55% |
| A keyword search's selection | 28 of 48 | 85% |
| Small parts, each on its own | 11 of 48 | 24% |

**Expect less than a perfect score.** In ten further runs on other made-up
histories, reading everything found 129 of 160 faults (81%), and one run found
only 6 of 16. These are tidier than real histories too. The method, every number
and the limits are in [`docs/BENCHMARK.md`](docs/BENCHMARK.md).

## Limits

- A model can be wrong. The quote check proves the words exist, not that the
  judgement is right. Read them before acting.
- It can miss things. See the benchmark for how often.
- The benchmark uses synthetic histories, which are tidier than real ones.
- This project was written with the help of AI coding tools.

## How it is built

One Go program, no dependencies.

| Package | Job |
|---|---|
| `internal/history` | Reads each tool's log format into one list of events |
| `internal/redact` | Removes secrets and personal details |
| `internal/casefile` | Lays events out as one citable document within a token budget |
| `internal/savant` | Calls SubQ: streaming, retries, cache, cost |
| `internal/audit` | The four searches, the quote check and the cross-examination |
| `internal/report` | The report page and the rules file |
| `internal/synth`, `internal/bench` | Planted-fault histories and scoring |
| `internal/ledger`, `internal/dashboard` | Usage counts and the live dashboard |

## License

[Apache 2.0](LICENSE). Not affiliated with SubQ, Anthropic or OpenAI.
