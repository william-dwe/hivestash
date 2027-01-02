# Web app

`web/` is a Next.js app for the owner: search and read pages and inbox notes, sensitive ones
included, sort them into assets, choose what each agent may do, and revoke agents. It cannot write notes. It is for the private
address only.

Each Knowledge Base page (Raw, Wiki, Skills) searches its own documents, and a full document ID
finds that document. The same search serves agents, who find by ID only what they may already read.
The Wiki's filters are in its column headers (one Filter button on a phone) and stay in the address.
Their logic is tested with `npm test` in `web/` (Node's own test runner).

It talks to `serve` over the Compose network (`HIVESTASH_PANEL_ADDR`, never published). The
owner password signs in; a session lasts 12 hours, and five wrong passwords block sign-in for
15 minutes.

A signed-in app has one line, even if it was approved several times, such as on two devices. The
line shows the widest access among the sign-ins that still work: adding notes, reading, seeing
sensitive notes and each asset, each counted on its own. Approving an app again does not end its
earlier sign-ins, so to give it less, revoke it and connect it again.

## Roles and assets

A key or a signed-in app holds roles, Reader (search and read) and Writer (add notes), at least
one of them, and a list of assets: whose notes it works with. Either can include sensitive notes.
New ones start with both roles and `general`; no client asset is ever chosen for you. **Edit**
changes a key from its next request. To change a signed-in app, revoke it and connect it again.
"Assets not set" marks one that holds no asset: every tool refuses it until you set them.

The server still accepts the earlier input with one `permission` (`read`, `save`, `capture` or
`maintain`), which grants no asset.

Lists and pages show each item's asset, and the lists can be filtered by it.

- **Review** lists every wiki page, inbox note, raw item and approved skill without a valid asset.
  Tick some, choose an asset and press Assign: all of them get it, or none.
- **Change asset** on a page moves that one item. It warns when the move shows the item to an agent
  that cannot see it now, and always for `general`.

Both change only the asset: a verified page stays verified, and a raw item's content is never
touched. Both refuse what would leave a page citing a source of another client, and say which. So a
page and its source cannot move straight from one client to another. Moving the source to `general`
in between shows it to every agent with `general` for that time.

Files change in one commit, and skills in the list of approved skills. If only the second fails,
the message says so and the skill stays as it was.

## Connecting an app

The consent page on `/authorize` has two steps: the password, then roles, assets and sensitive
notes. No answer before the password, and none to a wrong one, names an asset. The second step is
tied to the first by a ticket that works once, for that exact request, for 5 minutes. It is kept
in memory, so restarting `serve` means starting again. Step 2 is accepted only from the page
itself, which the browser has to confirm with `Sec-Fetch-Site: same-origin`.

Without scripts the assets are a list of checkboxes. One small script turns them into a box to
search in; the checkboxes stay what is sent. The browser runs that script only, by its hash, and
the password step has none.

When you are signed in, the consent page on `/authorize` asks for no password for an app on
your own computer: one whose "Returns to" address starts with `http://` and names exactly
`localhost`, `127.0.0.1` or `[::1]`, and which asks for the answer in the address's query (the
default; not `fragment` or `form_post`). Allow then connects it, so read the client's
name and "Returns to" first. Any other app, such as claude.ai or ChatGPT, needs the password,
even when you are signed in. The session also counts only on the private address, with the web
app and `/authorize` on one hostname, for an unexpired session, and for a request the browser
marks `Sec-Fetch-Site: same-origin`. Anything else gets the password form, and a public address
always asks. A proxy must pass that header through.
Sign out, or restart `serve`, to end it.

Step 2 still asks for the roles and assets; only the password is skipped.

Arriving from another site with such an app, the page reloads itself once, because the
browser holds back the `SameSite=Strict` cookie on that first load.

Route one hostname like this: `/mcp`, `/authorize`, `/token`, `/revoke`, `/register` and
`/.well-known/*` to port 8795, everything else to port 3300.

This differs from the spec, which asks for server-rendered pages without a web framework.
The owner chose Next.js on 2026-12-30. Pages still show notes as plain text.

Build: `docker build -t hivestash-web:dev web`.
