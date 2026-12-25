# etims-mcp

A Go MCP server for Kenya eTIMS/GavaConnect invoicing with **safe two-phase fiscal writes**.

Every fiscal write is split into a `dry_run=true` preview (returns totals + an HMAC confirmation token) and a `dry_run=false` submit that re-verifies the token against the canonical payload before touching KRA. Pending invoice numbers are never reused; duplicate idempotency keys replay the stored receipt.

## Drivers

Set `ETIMS_DRIVER` to one of:

| Driver | Description |
|---|---|
| `simulated` | Local/test simulator; receipts explicitly labeled `simulated: true`. No network. |
| `oscu` | KRA OSCU v2.0 device protocol (requires `ETIMS_DEVICE_SERIAL`, `ETIMS_CMC_KEY`). |
| `digitax` | DigiTax Kenya REST API (requires `ETIMS_DIGITAX_API_KEY`). |

## Configuration (environment)

| Var | Required | Notes |
|---|---|---|
| `ETIMS_ENV` | yes | `sandbox` or `production`. |
| `ETIMS_DRIVER` | no | defaults to `simulated` when `ETIMS_SIMULATED=1`, else `none`. |
| `ETIMS_KRA_PIN` | yes | 11-char KRA PIN, e.g. `P051234567X`. |
| `ETIMS_BRANCH_ID` | no | branch office id (default `00`). |
| `ETIMS_HMAC_SECRET` | yes | 32+ bytes; no default. Production requires it. |
| `ETIMS_DB_PATH` | no | SQLite path (default `etims.db`). |
| `ETIMS_ALLOW_PROD` | prod only | `1` or `--allow-prod`. |
| `ETIMS_DEVICE_SERIAL` | oscu | device serial number. |
| `ETIMS_CMC_KEY` | oscu | communication key (auto-fetched if empty). |
| `ETIMS_DIGITAX_API_KEY` | digitax | API bearer token. |

## Production guard

Production (`ETIMS_ENV=production`) requires `--allow-prod` (or `ETIMS_ALLOW_PROD=1`) **and** an `ETIMS_HMAC_SECRET` of at least 32 bytes. There is no default secret; missing/short secrets fail at startup.

## Tools

- `verify_kra_pin` — validate a KRA PIN.
- `check_tax_compliance` — TCC check (simulated/oscu pending).
- `search_etims_items` — list registered items.
- `reconcile_purchase_invoices` — fetch supplier invoices for a date range.
- `poll_kra_notices` — KRA system notices.
- `register_etims_item` — register a product/service (two-phase).
- `generate_etims_invoice` — preview or submit a fiscal invoice (two-phase).
- `submit_credit_note` — preview or submit a credit note (two-phase).

## Money & tax

All amounts are integer cents (no `float64` in the fiscal core). Tax types A–E (B=16%, E=8%, A/C/D=0). Inputs are tax-inclusive; the engine derives the taxable base and VAT.

## Build & test

```sh
go build ./...
go vet ./...
go test ./...
go test -race ./...
```

No live KRA calls are made in tests.

## Client configs

See `clients/*.example.json`. Replace placeholder secrets before use; never commit real secrets.
EOF
git add README.md && git commit -q -m "Add README documenting setup, env, tools, and two-phase flow" && echo done