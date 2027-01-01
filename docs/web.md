# Web app

`web/` is a Next.js app for the owner: search and read pages and inbox notes, sensitive ones
included, list signed-in agents and revoke them. It cannot write notes. It is for the private
address only.

It talks to `serve` over the Compose network (`HIVESTASH_PANEL_ADDR`, never published). The
owner password signs in; a session lasts 12 hours, and five wrong passwords block sign-in for
15 minutes.

When you are signed in, the consent page on `/authorize` asks for no password: one click on
Approve connects the agent, so read the client's name and "Returns to" first. This holds only
on the private address, with the web app and `/authorize` on one hostname, for an unexpired
session, and for a request the browser marks `Sec-Fetch-Site: same-origin`. Anything else gets
the password form, and a public address always asks. A proxy must pass that header through.
Sign out, or restart `serve`, to end it.

Arriving from another site, such as claude.ai, the page reloads itself once, because the
browser holds back the `SameSite=Strict` cookie on that first load.

A key or a signed-in app is "Read only" (`read`: searches and reads notes) or "Read and write"
(`capture`: also adds notes), and either can include sensitive notes. The consent page on
`/authorize` and the screens here offer these two. A key's permission can be changed in the
list of keys, from its next request. The server still accepts `save` (adds notes only) and
`maintain` (the same as `capture` for now); a key that has `save` shows as "Only add notes".

Route one hostname like this: `/mcp`, `/authorize`, `/token`, `/revoke`, `/register` and
`/.well-known/*` to port 8795, everything else to port 3300.

This differs from the spec, which asks for server-rendered pages without a web framework.
The owner chose Next.js on 2026-12-30. Pages still show notes as plain text.

Build: `docker build -t hivestash-web:dev web`.
