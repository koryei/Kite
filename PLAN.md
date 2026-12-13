# Plan: receipts

**Your coding agent said it was done. Check the receipts.**

A single program that reads a developer's whole coding-agent history (Claude
Code, Codex or an Atrui swarm run), gives all of it to SubQ Savant at once, and
reports where the agent claimed something false, broke a rule, undid a fix or
repeated a mistake. Every finding quotes both halves word for word, and the
program checks each quote.

## Why it needs long context

The two halves can be hundreds of thousands of tokens apart, and there is
nothing to search for in advance: you only know which sentence mattered once you
have seen what happened later. A rule may also be lifted, so judging it fairly
means having seen everything.

## Status

- [x] Loading, redaction and the case file
- [x] Savant client: streaming, retries, prompt cache, limits, cost
- [x] Audit with quote checking, cross-examination and a rules file
- [x] HTML report
- [x] Planted-fault benchmark, with held-out histories
- [x] Live dashboard and a study of how each method holds up as histories grow
- [x] Public repository, releases and example report
- [ ] One command with no arguments that finds this project's history
- [ ] Put the findings back into the project's instructions file
- [ ] Publish the scaling study once it has finished

## Honesty rules

- Publish benchmark numbers as measured, including where Savant does badly.
- Never publish anyone's private transcripts; demos use made-up data.
- Say plainly that the code was written with AI help.

## Decisions

- One search per finding type, not one for all four: on one history this took
  recall from 9 of 16 to 16 of 16. Prompts were adjusted on seeds 11 and 23, so
  published numbers come from seeds 51, 67 and 79, run once.
- A case study on a public agent swarm run was dropped: swarm logs hold no agent
  messages, so three of the four finding types cannot occur.
- One SubQ key from `SUBQ_API_KEY`. No key rotation.
