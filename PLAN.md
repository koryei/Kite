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

1. [x] Load histories (Claude Code, Codex, Atrui) into one redacted event list
2. [x] Case file: event ids, trimming to a token budget, windows
3. [x] Savant client (streaming, retries, prompt cache, cost)
4. [x] Audit: findings, quote checking, cross-examination pass, rules file
5. [x] HTML report with a timeline showing how far apart the halves are
6. [x] Planted-fault benchmark: whole history vs small windows vs retrieval
7. [-] Real case study on a public agent swarm run (dropped: swarm logs hold no
       agent messages, so three of the four finding types cannot occur)
8. [ ] README, demo screenshots and video script, public repo

## Honesty rules

- Publish the benchmark numbers as measured, including where Savant does badly.
- Never publish anyone's private transcripts; demos use synthetic or public data.
- Say plainly that the code was written with AI help.

## Decisions since the plan

- One search per finding type, not one for all four: on one history this took
  recall from 9/16 to 16/16. Prompts were adjusted on seeds 11 and 23, so
  published numbers come from seeds 51, 67 and 79, run once.
