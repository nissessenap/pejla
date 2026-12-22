# pejla

> *pejla läget* (Swedish): to take a sounding; to check how things stand.

pejla measures how healthy your code is and where it hurts: per-function code
smells, a 1–10 score, and hotspots and change coupling from git history.

One Go binary that runs where the code already is:

- **CLI**: `pejla analyze`, `pejla review --base <ref>`, `pejla hotspots`
- **MCP server** over stdio for coding agents: `pejla mcp`
- **CI step** that flags functions a PR made worse
- **Optional server** (`pejla serve`, Postgres + web UI) for org-wide views,
  fed metrics by CI. It never receives source code.

No telemetry. No code or metrics leave your machine unless you send them to your
own server. Auto-update checks for new releases and can be turned off.

## Status

Pre-alpha: design and proofs of concept. See
[docs/architecture.md](docs/architecture.md) and [docs/adr](docs/adr).

## Licence

[Apache-2.0](LICENSE)
