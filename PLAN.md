# Plan: receipts

**One line:** your coding agent said it was done. Check the receipts.

A single program that reads a developer's whole coding-agent history (weeks of
Claude Code and Codex sessions, or an agent swarm's logs), sends it to SubQ
Savant in **one request**, and reports where the agent:

| Finding | Meaning |
|---|---|
| `false_claim` | said something was done or passing when its own tool output shows otherwise |
| `broken_rule` | did what the user had told it not to do, often many sessions later |
| `undone_fix` | removed or reverted an earlier fix |
| `repeat_mistake` | hit a failure it had already hit and diagnosed |

Every finding has two halves (the rule and the violation, the claim and the
contradiction) with a word-for-word quote from each. The program checks every
quote and drops findings that do not check out.

## Why it needs long context

The two halves can be millions of tokens apart, and there is nothing to search
for in advance: you only know which sentence mattered once you have seen what
happened later. A rule may also be lifted later, so a finding is only right if
the whole history was seen.

## Contest (SubQ Contextmaxxing)

Deadline Tue Dec 15 11:59 PM PT. Free API ends Sun Dec 13 11:59 PM PT.
One account, one key, no key rotation.

## Steps

1. [ ] Load histories (Claude Code, Codex, Atrui) into one redacted event list
2. [ ] Case file: event ids, trimming to a token budget, windows
3. [ ] Savant client (streaming, retries, prompt cache, cost)
4. [ ] Audit: findings, quote checking, cross-examination pass, rules file
5. [ ] HTML report with a timeline showing how far apart the halves are
6. [ ] Planted-fault benchmark: whole history vs small windows vs retrieval
7. [ ] Real case study on a public agent swarm run
8. [ ] README, demo screenshots and video script, public repo

## Honesty rules

- Publish the benchmark numbers as measured, including where Savant does badly.
- Never publish anyone's private transcripts; demos use synthetic or public data.
- Say plainly that the code was written with AI help.
