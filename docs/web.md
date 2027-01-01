# Web app

`web/` is a Next.js app for the owner: search and read pages and inbox notes, sensitive ones
included, list signed-in agents and revoke them. It cannot write notes. It is for the private
address only.

It talks to `serve` over the Compose network (`HIVESTASH_PANEL_ADDR`, never published). The
owner password signs in; a session lasts 12 hours, and five wrong passwords block sign-in for
15 minutes.

A signed-in app has one line, even if it was approved several times, such as on two devices. The
line shows the widest access among the sign-ins that still work: adding notes, reading and seeing
sensitive notes, each counted on its own. Approving an app again does not end its earlier
sign-ins, so to give it less, revoke it and connect it again.

A key or a signed-in app is "Read only" (`read`: searches and reads notes) or "Read and write"
(`capture`: also adds notes), and either can include sensitive notes. The consent page on
`/authorize` and the screens here offer these two. A key's permission can be changed in the
list of keys, from its next request. The server still accepts `save` (adds notes only) and
`maintain` (the same as `capture` for now); a key that has `save` shows as "Only add notes".

The consent page marks its password field `new-password` so a browser does not fill it by itself; another browser or an extension may still do so.

Route one hostname like this: `/mcp`, `/authorize`, `/token`, `/revoke`, `/register` and
`/.well-known/*` to port 8795, everything else to port 3300.

This differs from the spec, which asks for server-rendered pages without a web framework.
The owner chose Next.js on 2026-12-30. Pages still show notes as plain text.

Build: `docker build -t hivestash-web:dev web`.
