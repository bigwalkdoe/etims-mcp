<div align="center">

# `etims-mcp`

**Safe Kenya eTIMS / GavaConnect invoicing for AI agents**

[![CI](https://github.com/bigwalkdoe/etims-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/bigwalkdoe/etims-mcp/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/License-Apache-2.0-blue.svg)](LICENSE)
[![Built With Go](https://img.shields.io/badge/built_with-Go-00ADD8.svg)](https://go.dev)
[![MCP Compatible](https://img.shields.io/badge/MCP-compatible-8A2BE2.svg)](https://modelcontextprotocol.io)

Stop letting an agent “accidentally” submit a fiscal invoice.<br/>
`etims-mcp` makes every KRA eTIMS write two-phase: a dry-run preview issues an HMAC confirmation token, and only a verified submit can reach the driver.

[Why etims-mcp?](#why-etims-mcp) • [Quickstart](#quickstart) • [MCP Setup](#mcp-setup) • [Tools](#tools) • [Safety Model](#safety-model) • [Configuration](#configuration)

</div>

```text
dry_run=true  -> validate + compute tax totals + issue confirmation token (no fiscal write)
dry_run=false -> verify token + reserve invoice no + submit + persist signed receipt
```

## Why `etims-mcp`?

Kenya eTIMS invoices are fiscal documents: a bad submit is not just a bad API call. `etims-mcp` is built so agents can prepare invoices safely while humans keep control of the final write.

* **Two-phase writes**: `generate_etims_invoice` and `submit_credit_note` require a dry-run preview token before submission.
* **Exact tax math**: integer-cent money (`shopspring/decimal`), no `float64` in the fiscal core; KRA tax types A-E (B=16%, E=8%, A/C/D=0).
* **Idempotent by design**: SQLite store reserves invoice numbers, records payload hash, and replays the original signed receipt for duplicate idempotency keys.
* **Fail-closed**: missing driver/service/secret, bad token, payload mismatch, or unknown submission outcome never fabricate a fiscal success.
* **Simulated mode**: local end-to-end testing with receipts explicitly labeled `simulated: true`.
* **Production guard**: production requires `ETIMS_ENV=production`, `--allow-prod`/`ETIMS_ALLOW_PROD=1`, and a 32+ byte `ETIMS_HMAC_SECRET`.

## Quickstart

```sh
# build
go build -o etims-mcp ./cmd/etims-mcp

# run (simulated, local)
export ETIMS_ENV=sandbox
export ETIMS_DRIVER=simulated
export ETIMS_KRA_PIN=P051234567X
export ETIMS_BRANCH_ID=00
export ETIMS_HMAC_SECRET="$(openssl rand -hex 32)"
export ETIMS_DB_PATH=./etims.db

./etims-mcp --stdio
```

Verify:

```sh
make test
make test-race
```

## MCP Setup

Add `etims-mcp` as a stdio MCP server. See `clients/*.example.json` for placeholders.

```json
{
  "mcpServers": {
    "etims": {
      "command": "/path/to/etims-mcp",
      "args": ["--stdio"],
      "env": {
        "ETIMS_ENV": "sandbox",
        "ETIMS_DRIVER": "simulated",
        "ETIMS_KRA_PIN": "P051234567X",
        "ETIMS_BRANCH_ID": "00",
        "ETIMS_HMAC_SECRET": "REPLACE_WITH_32_BYTE_OR_LONGER_SECRET",
        "ETIMS_DB_PATH": "/path/to/etims.db"
      }
    }
  }
}
```

Do not commit real secrets or client configs.

## Tools

| Tool | Purpose | Write? |
|---|---|---|
| `verify_kra_pin` | Validate a KRA PIN via configured driver | No |
| `check_tax_compliance` | Check Tax Compliance Certificate status | No |
| `search_etims_items` | List/search registered items and classifications | No |
| `reconcile_purchase_invoices` | Fetch supplier eTIMS invoices for a date range | No |
| `poll_kra_notices` | Retrieve KRA eTIMS notices/announcements | No |
| `register_etims_item` | Register a product/service (two-phase) | Yes (guarded) |
| `generate_etims_invoice` | Preview or submit a fiscal sales invoice | Yes (two-phase) |
| `submit_credit_note` | Preview or submit a credit note | Yes (two-phase) |

### Two-phase invoice flow

1. Call `generate_etims_invoice` with `dry_run=true` and `payload_json`.
2. Review the returned totals and `confirmation_token`.
3. Call `generate_etims_invoice` with `dry_run=false`, the same `payload_json`, and the `confirmation_token`.

The token is HMAC-SHA256 bound to tool name, driver, environment, and canonical payload hash (10-minute TTL).

## Safety Model

- **No fabricated fiscal receipts.** Simulated receipts are labeled `simulated: true` and never mimic real KRA signatures/CU serials/QR URLs.
- **No secret leakage.** PINs, secrets, and credentials are never returned in tool responses.
- **Payload binding.** Confirmation tokens are bound to the canonical payload; any payload change invalidates the token.
- **Idempotency.** Same idempotency key + same payload hash replays the stored receipt; same key + different payload is rejected.
- **Unknown outcomes become pending.** If a driver submission outcome is ambiguous, the invoice is marked `pending` and is not resubmitted automatically.

## Configuration

| Variable | Required | Notes |
|---|---|---|
| `ETIMS_ENV` | yes | `sandbox` or `production` |
| `ETIMS_DRIVER` | no | `simulated`, `oscu`, `digitax` (default depends on env; unset => fail-closed) |
| `ETIMS_KRA_PIN` | yes | 11-char KRA PIN (`^[AP][0-9]{9}[A-Z]$`) |
| `ETIMS_BRANCH_ID` | no | Branch office id (default `00`) |
| `ETIMS_HMAC_SECRET` | yes | 32+ bytes; no default |
| `ETIMS_DB_PATH` | no | SQLite path (default `etims.db`) |
| `ETIMS_ALLOW_PROD` | prod only | `1` (or `--allow-prod`) required for production |
| `ETIMS_DEVICE_SERIAL` | oscu | Device serial |
| `ETIMS_CMC_KEY` | oscu | Communication key (auto-fetched if empty where supported) |
| `ETIMS_DIGITAX_API_KEY` | digitax | DigiTax bearer token |

## Drivers

| Driver | Status | Notes |
|---|---|---|
| `simulated` | Ready | Local/test only; explicit simulated receipts |
| `oscu` | Implemented | KRA OSCU v2.0 device protocol; sandbox validation required with real credentials |
| `digitax` | Implemented (core) | DigiTax sales/credit-note submission; remaining endpoints fail closed until verified |

## Development

```sh
make fmt
make vet
make test
make test-race
make build
```

See `docs/SANDBOX-VALIDATION.md` for the manual live sandbox runbook. No live KRA calls are made in CI.

## Security

See [SECURITY.md](SECURITY.md). Never commit `.env` files, API keys, HMAC secrets, or device credentials.

## License

Released under the Apache License 2.0 (OSI-approved). See [LICENSE](LICENSE).
