# receipts

Audits coding-agent histories with SubQ Savant. See `PLAN.md` for the design and
status, `README.md` for use.

- Go standard library only. One binary.
- Every finding must be checkable: two event ids and word-for-word quotes.
- Redact secrets when a history is loaded, before anything else sees it.
- Use one SubQ key from `SUBQ_API_KEY`. No key rotation.
- Never commit real transcripts, keys or `.env`.
