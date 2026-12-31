# Phase 2: sign-in trial

The sign-in flow was tried with a throwaway server that had one tool, `whoami`. Both have
since been removed. This records what the trial found.

## Results

| Client | Signs in | `whoami` works | Still signed in after 1 hour |
|---|---|---|---|
| Claude Code 2.1.358 | yes | yes | renewed twice (see below) |
| Codex | | | |
| Claude | | | |
| ChatGPT | | | |

Claude Code was run on the server itself, not from a second device. Renewal was tested with
tokens shortened to 1 minute, not by waiting an hour. Its client metadata document lists a
`localhost` redirect, which the library refused; the server now checks a copy that reads it as
`127.0.0.1`. The other clients have not been tried.

If a client fails, the server log shows the reason. If it cannot be fixed, the spec says to
propose `zitadel/oidc` instead.

## Checked before the trial (2026-12-30)

- `authelia.com/provider/oauth2` 0.4.8: no published advisory, and `govulncheck` found nothing.
- MCP Go SDK 1.9.1. Go 1.27.5, for standard library security fixes.
- Dependencies are pinned with checksums. Their code has not been read line by line.

## Not good enough yet for public use

- Five wrong passwords lock sign-in for everyone for 15 minutes, so a stranger can lock you out.
- A stranger can fill the 100 client registration slots.
- There are no request rate limits.
- The second login factor for public mode is not built.
