# Live Sandbox Validation Runbook

This document describes how to validate `etims-mcp` against a real KRA sandbox.
No live KRA calls are made in CI; this is a manual procedure.

## Prerequisites

- KRA sandbox credentials: TIN, branch id, device serial, CMC key (OSCU) or DigiTax API key.
- A sandbox eTIMS device registered for the TIN/branch.
- `ETIMS_HMAC_SECRET` of 32+ bytes.

## OSCU (device) validation

1. Set env:
   ```
   ETIMS_ENV=sandbox
   ETIMS_DRIVER=oscu
   ETIMS_KRA_PIN=<TIN>
   ETIMS_BRANCH_ID=00
   ETIMS_DEVICE_SERIAL=<serial>
   ETIMS_CMC_KEY=<cmc key>
   ETIMS_HMAC_SECRET=<32+ bytes>
   ETIMS_DB_PATH=/tmp/etims-sandbox.db
   ```
2. Run `make build && ./etims-mcp --version`.
3. Use an MCP client to call `verify_kra_pin` with a known sandbox taxpayer PIN; expect `valid: true`.
4. Call `generate_etims_invoice` with `dry_run=true` and a sample payload; confirm totals and a `confirmation_token`.
5. Call `generate_etims_invoice` with `dry_run=false` and the token; confirm `status: SIGNED` and a real KRA receipt number/signature.
6. Repeat the same submit (idempotency replay); confirm `replayed: true` and identical receipt.
7. Submit a tampered payload with the original token; confirm rejection.
8. Call `submit_credit_note` for the signed invoice; confirm SIGNED credit note.
9. Check `poll_kra_notices` and `search_etims_items`.

## DigiTax validation

Same flow with `ETIMS_DRIVER=digitax` and `ETIMS_DIGITAX_API_KEY`.

## Pass criteria

- Every fiscal write returns a real KRA receipt (not `simulated: true`).
- Idempotent replay returns the original receipt.
- Tampered tokens are rejected before any KRA call.
- No secrets appear in tool responses or logs.
EOF
mkdir -p docs && cat > docs/SANDBOX-VALIDATION.md <<'EOF'
# Live Sandbox Validation Runbook

This document describes how to validate `etims-mcp` against a real KRA sandbox.
No live KRA calls are made in CI; this is a manual procedure.

## Prerequisites

- KRA sandbox credentials: TIN, branch id, device serial, CMC key (OSCU) or DigiTax API key.
- A sandbox eTIMS device registered for the TIN/branch.
- `ETIMS_HMAC_SECRET` of 32+ bytes.

## OSCU (device) validation

1. Set env:
   ```
   ETIMS_ENV=sandbox
   ETIMS_DRIVER=oscu
   ETIMS_KRA_PIN=<TIN>
   ETIMS_BRANCH_ID=00
   ETIMS_DEVICE_SERIAL=<serial>
   ETIMS_CMC_KEY=<cmc key>
   ETIMS_HMAC_SECRET=<32+ bytes>
   ETIMS_DB_PATH=/tmp/etims-sandbox.db
   ```
2. Run `make build && ./etims-mcp --version`.
3. Use an MCP client to call `verify_kra_pin` with a known sandbox taxpayer PIN; expect `valid: true`.
4. Call `generate_etims_invoice` with `dry_run=true` and a sample payload; confirm totals and a `confirmation_token`.
5. Call `generate_etims_invoice` with `dry_run=false` and the token; confirm `status: SIGNED` and a real KRA receipt number/signature.
6. Repeat the same submit (idempotency replay); confirm `replayed: true` and identical receipt.
7. Submit a tampered payload with the original token; confirm rejection.
8. Call `submit_credit_note` for the signed invoice; confirm SIGNED credit note.
9. Check `poll_kra_notices` and `search_etims_items`.

## DigiTax validation

Same flow with `ETIMS_DRIVER=digitax` and `ETIMS_DIGITAX_API_KEY`.

## Pass criteria

- Every fiscal write returns a real KRA receipt (not `simulated: true`).
- Idempotent replay returns the original receipt.
- Tampered tokens are rejected before any KRA call.
- No secrets appear in tool responses or logs.
EOF
git add docs/SANDBOX-VALIDATION.md && git commit -q -m "Add live sandbox validation runbook" && git push origin main 2>&1 | tail -3 && echo done