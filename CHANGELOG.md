# Changelog

## v0.1.0 - 2026-12-26

- Initial MCP server for safe Kenya eTIMS / GavaConnect invoicing workflows.
- Two-phase fiscal writes (`dry_run` preview + HMAC confirmation token) for invoice/credit-note submission.
- Simulated and DigiTax/OSCU driver support with idempotent submission handling.
- SQLite-backed persistence for invoice/receipt state.
- Stdio MCP server with tool/resource/prompt support and read-safe operational surfaces.
