# Security Policy

## Supported Versions

Security fixes are applied to the latest release on the `main` branch. Older
releases may receive backports at maintainer discretion.

| Version | Supported          |
| ------- | ------------------ |
| latest  | :white_check_mark: |
| older   | :x:                |

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues.**

If you discover a security issue, report it privately so we can assess and
address it before public disclosure.

### Preferred contact

- **GitHub:** [Private security advisory](https://github.com/mohamedsoufellou/choreo/security/advisories/new)

If that channel is unavailable, open a minimal issue asking for a private
contact path without including exploit details.

### What to include

- A description of the vulnerability and its impact
- Steps to reproduce (proof of concept if available)
- Affected versions or commits
- Any suggested remediation

### What to expect

1. **Acknowledgment** within 3 business days
2. **Initial assessment** within 7 business days
3. **Status updates** as the issue is triaged, fixed, and released
4. **Coordinated disclosure** — we ask that you refrain from public disclosure
   until a fix is available, typically within 90 days

We appreciate responsible disclosure and will credit reporters in release notes
when permitted.

## Scope

Reports are in scope when they demonstrate a practical security impact in
Choreo itself (CLI, Studio server, drivers integration, embedded tooling).

Out of scope:

- Issues in third-party dependencies without a demonstrable Choreo-specific impact
- Social engineering or physical attacks
- Denial-of-service against publicly exposed Studio instances (Studio is intended
  for local use; do not expose it on untrusted networks)
