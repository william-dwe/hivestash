# Web app

`web/` is a Next.js app for the owner: search and read pages and inbox notes, sensitive ones
included, list signed-in agents and revoke them. It cannot write notes. It is for the private
address only.

Each Knowledge Base page (Raw, Wiki, Skills) searches its own documents, and a full document ID
finds that document. The same search serves agents, who find by ID only what they may already read.
The Wiki's filters are in its column headers (one Filter button on a phone) and stay in the address.
Their logic is tested with `npm test` in `web/` (Node's own test runner).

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

When you are signed in, the consent page on `/authorize` asks for no password for an app on
your own computer: one whose "Returns to" address starts with `http://` and names exactly
`localhost`, `127.0.0.1` or `[::1]`, and which asks for the answer in the address's query (the
default; not `fragment` or `form_post`). One click on Approve connects it, so read the client's
name and "Returns to" first. Any other app, such as claude.ai or ChatGPT, needs the password,
even when you are signed in. The session also counts only on the private address, with the web
app and `/authorize` on one hostname, for an unexpired session, and for a request the browser
marks `Sec-Fetch-Site: same-origin`. Anything else gets the password form, and a public address
always asks. A proxy must pass that header through.
Sign out, or restart `serve`, to end it.

Arriving from another site with such an app, the page reloads itself once, because the
browser holds back the `SameSite=Strict` cookie on that first load.

Route one hostname like this: `/mcp`, `/authorize`, `/token`, `/revoke`, `/register` and
`/.well-known/*` to port 8795, everything else to port 3300.

This differs from the spec, which asks for server-rendered pages without a web framework.
The owner chose Next.js on 2026-12-30. Pages still show notes as plain text.

Build: `docker build -t hivestash-web:dev web`.
