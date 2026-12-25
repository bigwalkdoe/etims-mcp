# AGENTS.md — etims-mcp

## Purpose

`etims-mcp` is a Go MCP server exposing Kenya eTIMS/GavaConnect invoicing tools to AI agents. It enforces safe two-phase fiscal writes (dry-run preview + HMAC confirmation token) so no invoice is submitted without an explicit, tamper-evident approval step.

## Architecture

- `cmd/etims-mcp/main.go` — MCP server wiring, tool registration, driver/store construction.
- `internal/config` — environment loading, production guard, secret validation.
- `internal/fiscal` — money (integer cents), tax engine, payload parsing/normalization, HMAC guard.
- `internal/store` — SQLite-backed invoice counter, idempotency, pending reconciliation.
- `internal/driver` — `Driver` interface; implementations: `simulated`, `oscu`, `digitax`.
- `internal/service` — `InvoiceService`, `CreditNoteService` orchestrating preview/submit.
- `clients/` — placeholder-only example client configs.

## Common commands

```sh
go build ./...
go vet ./...
go test ./...
go test -race ./...
gofmt -w .
```

Production runs require `ETIMS_ENV=production`, `--allow-prod` (or `ETIMS_ALLOW_PROD=1`), and a 32+ byte `ETIMS_HMAC_SECRET`.

## Conventions

- Money is integer cents; never use `float64` in the fiscal core. Tax types A–E.
- No live KRA calls in tests; drivers are exercised via the simulated driver.
- Commits are atomic and scoped; no AI co-author trailers.
- Internal plans/notes live in the private hub, not this repo.

## Security notes

- Never commit secrets, `.env`, or real client configs. Use `clients/*.example.json` placeholders.
- `ETIMS_HMAC_SECRET` must be 32+ bytes; no default is provided.
- Simulated driver receipts are explicitly labeled `simulated: true`.

## Before changing

1. Read `README.md` and this file.
2. Run `go test ./...` and `go test -race ./...` before and after.
3. Keep handlers fail-closed when a driver/service is nil.
EOF
git add AGENTS.md && git commit -q -m "Add standard AGENTS.md per workspace policy" && echo done