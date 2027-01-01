# Web app

`web/` is a Next.js app for the owner: search and read pages and inbox notes, sensitive ones
included, list signed-in agents and revoke them. It cannot write notes. It is for the private
address only.

It talks to `serve` over the Compose network (`HIVESTASH_PANEL_ADDR`, never published). The
owner password signs in; a session lasts 12 hours, and five wrong passwords block sign-in for
15 minutes.

A key can be read-only (`read`) or read and write (`capture`). The panel API takes either in
`POST /keys` and `POST /permission`, and a change applies from the key's next request. The
screens do not offer `read` yet: until they do, do not use the permission list on a read-only
key, which the web app shows as `save`.

Route one hostname like this: `/mcp`, `/authorize`, `/token`, `/revoke`, `/register` and
`/.well-known/*` to port 8795, everything else to port 3300.

This differs from the spec, which asks for server-rendered pages without a web framework.
The owner chose Next.js on 2026-12-30. Pages still show notes as plain text.

Build: `docker build -t hivestash-web:dev web`.
