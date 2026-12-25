# Security Policy

## Reporting

Report vulnerabilities privately to the maintainer (bigwalkdoe@gmail.com). Do not open public issues for security findings.

## Secrets

- Never commit `.env`, API keys, HMAC secrets, or device credentials.
- Use `clients/*.example.json` placeholders only.
- Rotate any credential that may have been exposed.

## Supported versions

Only the latest commit on `main` is supported.
EOF
git add SECURITY.md && git commit -q -m "Add SECURITY.md" && echo done