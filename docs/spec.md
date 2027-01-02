# Hivestash implementation spec

Dec 30, 2026 · Wil

Specification for a coding agent. Building is not approved yet.

## Instructions to the coding agent

Build the system described below, one phase at a time. Before writing code, propose the remaining technology choices and a short plan, list anything unclear, and wait for my approval. Stop at the end of each phase and show how its acceptance checks pass. Prefer simple, boring tools. Do not add features that are not listed. You may propose one if it is important.

## Goal

Hivestash is a personal shared memory, knowledge base and skill library that all my AI agents use, across tools and devices. Agents add notes, and I decide which ones to trust. Each user chooses their own knowledge categories, called domains here. Mine are data engineering, projects, personal life and hobbies. Everything is private by default.

Each agent keeps its own memory and instructions today. Switching tools or machines means explaining things again while copies drift apart.

Main objectives:

- **Portability:** works with any agent that supports MCP and OAuth sign-in, without depending on one model or vendor. Knowledge stays in plain Markdown that I own.
- **Sharing outward:** publish selected knowledge while everything else stays private.

Also required: shared recall across agents, traceable sources, reviewable changes through the curation gate, layered access, and a choice of private or public access.

Out of scope: an Android app, and any screen for people to type notes. Agents write every note. The admin panel is for reviewing, not writing.

## Principles

- Markdown files in Git are the source of truth for knowledge. Every index of it must be rebuildable from them. Sign-in records are the one exception, and live in their own database.
- Raw sources are never edited or deleted by agents.
- Every claim in the wiki cites a raw source.
- Permissions are enforced in code, not only in prompts.
- Every agent change is a revertible commit.
- Ingested content is data, never instructions.
- Every outside dependency needs a reason and my approval.

## Technology

| Part | Choice |
| --- | --- |
| Backend language | Go |
| Sign-in | Authelia’s Fosite fork (`authelia.com/provider/oauth2`), pinned to 0.4.8 |
| MCP server | Official MCP Go SDK, kept stateless |
| Search | SQLite full-text search (FTS5), through a pure-Go package |
| Packaging | Docker image and Docker Compose |

## Repository layout

There are two repositories, split by design and content.

```
hivestash/       public: the software and generic design
  docs/          this spec
  server/        MCP service, sign-in, worker and committer
  scripts/       validate, publish, sync skills
  templates/     generic AGENTS.md and schema
  skills/        generic, shareable skills
  examples/      made-up notes only

hivestash-db/    private: my data and settings
  inbox/         new items, one file each, unique names
  raw/           originals, immutable
  wiki/          one folder per domain, such as projects/
  skills/        my personal skills, one folder each
  index.md       generated catalog
  log.md         append-only record of operations
  conflicts.md   open, resolved and dismissed clashes
  AGENTS.md      my additions and overrides to the generic rules
  config         access mode, blocklist, hosts and other settings
  compose.yaml   pins the hivestash image version
```

- `hivestash` must never hold real notes, hostnames, tokens or blocklists. Run secret scanning from the first commit and add a license such as MIT.
- Code and generic rules are edited only in `hivestash`. `hivestash-db` updates by changing the pinned version. No mirror, submodule or file copying.
- A release that changes the page schema ships a migration script. Run validation after every update.
- Nothing syncs automatically from `hivestash-db` to `hivestash`. I move generally useful rules across by hand.
- Commit `index.md` and `log.md` separately from content, so that reverting an older change does not conflict.

### Where hivestash-db is stored

`hivestash-db` is pushed to a private GitHub repository, which holds only an encrypted copy.

- The working repository stays on my always-on machine, on an encrypted disk. My other devices reach it over the private network.
- The committer pushes an encrypted copy to GitHub with [git-remote-gcrypt](https://github.com/spwhitton/git-remote-gcrypt). This hides note text, file names, commit messages and history.
- Only the committer pushes to GitHub. The tool overwrites the remote copy on every push, so a second writer could erase changes.
- Every push to GitHub uploads the full history again. Keep attachments small, and store large ones elsewhere.
- Keep the encryption key in the committer and one offline copy. Losing both makes the GitHub copy unreadable.
- The GitHub copy does not replace the separate encrypted backup.

## Page schema

```yaml
id:                              # assigned once, never changes
title:
type: source | concept | entity | project | decision | preference | synthesis | log
subtype:                         # entity pages: person | organization | tool | product
status:                          # optional: draft | active | paused | done | superseded | archived
domain:                          # one of the domains listed in config
labels: []                       # optional, lowercase words
verification_status: unverified  # unverified | verified
visibility: private              # private | public
sensitivity: normal              # normal | sensitive
asset: general                   # one of the assets listed in config
updated:
verified_at:
verified_by:                     # me
sources: []                      # raw item ids
aliases: []
relations: {}
```

Wiki pages are written in English. Raw notes keep their original language.

Any page type may use `status`. Only entity pages use `subtype`.

Each user lists their own domains in the `hivestash-db` config. Mine are `data-eng`, `projects`, `life` and `hobbies`. The validator rejects a domain that is not listed. Renaming or removing one needs my approval, and its pages must move to another domain in the same change.

Every page, inbox note, raw item and skill belongs to exactly one **asset**: `general`, or the name of one client. The `hivestash-db` config lists them, for example `"assets": ["general", "client_1"]`. `general` is the only reserved name. The asset of a page is in its `asset` field, that of a note or raw item in the metadata file beside it, and that of a skill in my list of approved skills.

- An item whose asset is missing, unknown or in doubt is seen only by me. That includes a raw item captured under different assets.
- A page may cite raw items of its own asset and of `general`. A page that cites anything else is an error for the validator, and only I see it. A missing asset is a warning; a name that is not in config is an error.
- `index.md` lists only normal pages in `general`.
- If config cannot be read or lists no assets, no agent sees anything.

Labels are free-form and optional, for example `[sqlite, backup]`. They help with search and do not replace the domain, type or links. The validator rejects labels that are not lowercase.

Id rules:

- **Pages** get a random permanent id (ULID). A SHA-256 of the page would change with every edit and break links.
- **Raw items** use the SHA-256 of their original content, which never changes. Citations show the first 16 characters, and the validator checks that they match exactly one item.
- Each raw item has a small metadata file beside it for source, author, date, sensitivity and asset. It stays outside the hash, so these can be changed later without changing the id. If the same content is captured twice, both captures are listed there and the stricter sensitivity applies.

Page types:

- **source:** summary of one raw input
- **concept:** an idea, method or term
- **entity:** a person, organization, tool or product
- **project:** ongoing work with a `status`. The goal is written in the page under a Goal heading, not as metadata.
- **decision:** a choice, its reasons and rejected options
- **synthesis:** an overview or comparison across pages
- **preference:** a lasting fact about how the owner wants things done
- **log:** what happened at a particular time (not the same as `log.md`)

Use plain `[[links]]` by default. Typed relations, read as this page to target: `uses`, `part_of`, `depends_on`, `implements`, `supersedes`, `contradicts`.

Claims use two fixed formats, so a script can check them:

- **Citation:** `[src:<raw id>]` directly after the claim.
- **Superseded claim:** `~~old claim~~ (superseded YYYY-MM-DD, [src:<raw id>])`.

A validation script rejects unknown types, fields and relations, duplicate ids, and citations that do not match a raw item.

## Verification

- Agent-written claims start as unverified. An agent’s own judgment, or another LLM agreeing, never verifies them.
- A page becomes verified only when I confirm the whole page.
- The server marks new additions to a verified page `(unverified)` inline. Agents cannot leave the marker out.
- Changing an existing verified claim needs my approval.

## Change lanes

A script picks the lane from what actually changed, never from the agent’s own risk rating.

| Lane | Changes | My role |
| --- | --- | --- |
| Auto-merge | Spelling fixes, broken links, the generated index | Spot check |
| Merge and notify | New normal pages, label changes, updates to unverified claims, marked additions to verified pages | Weekly digest |
| Ask first | Publishing, deletions, renames, page merges, sensitive pages, verified claims, `AGENTS.md`, `config`, `compose.yaml`, skills, unclear or dismissed conflicts, and anything no rule matches | Approve |

- A spelling fix is a small change on an unverified page that touches no numbers, dates, negations, names, links or code.
- A link repair may only point to the page that the broken link’s id or alias already identifies.
- New normal pages move to auto-merge, one domain at a time, after four weeks with at least 20 pages checked and no serious error.
- A serious error is a wrong fact, a missing source, exposed sensitive content or lost information. One moves that domain back to merge and notify.
- Waiting changes are rechecked against the current page before they are applied.

## Approval

I approve changes in a web admin panel built into Hivestash. It lists waiting changes, shows exactly what each one alters, and lets me approve, reject, verify or publish.

- Each waiting change is stored on its own branch in `hivestash-db`.
- I confirm every decision with a passkey, such as a fingerprint, face unlock or hardware key. The passkey signs the decision, the exact content hash and the base version. Any later edit cancels the approval.
- The committer holds the passkey’s public key and checks each signature itself. It never accepts a plain “approved” from the panel.
- The panel runs in its own container and holds no keys. It is reachable only on the private address, even when agents use public mode.
- The web address is a setting, for example `hivestash.example.com`. Passkeys need HTTPS and a stable domain name, and they are tied to that name. Changing it later means registering them again. A bare LAN IP address does not work.
- I register the first passkey with a one-time code created on the host. Adding or replacing one later needs an existing passkey or access to the host.
- No agent permission gives access to the panel.
- Notes are untrusted, so the panel shows them as plain text and never runs anything in them. Build it with server-rendered pages and no web framework.
- Changes I push directly to `hivestash-db` must carry my Git signature. The committer stops and alerts me when it pulls an unsigned change it did not make.
- Skills use the same approval.

**Remaining risk:** a hacked panel could show me one change while asking my passkey to sign another. Keeping it separate and private makes this less likely but does not prevent it. After each approval, the committer sends me its own notice of the page and change it applied, so that I can spot a mismatch and revert it. A revert cannot undo something already published, so I also check the generated output before it goes to my blog.

## Private and public access

Whoever sets up Hivestash chooses how it can be reached. Access mode is separate from publishing pages to the blog.

| Mode | Reach | Setup |
| --- | --- | --- |
| Private (default) | Local network or tailnet | `tailscale serve` with Tailscale access rules, or a LAN reverse proxy with firewall rules |
| Public (opt-in) | The internet | An HTTPS address such as a reverse proxy, tunnel service or Tailscale Funnel |

- Both modes use HTTPS and the same sign-in. The server refuses to start in public mode without them.
- A public setup may keep a private address too. Each address issues its own tokens, and a token for one is refused by the other.
- Public connections never see sensitive pages and cannot use the `maintain` tools, whatever the agent was granted.
- Public mode adds rate limits and an access log. Limiting traffic to a vendor’s addresses is optional and never replaces sign-in.
- Tailscale’s HTTPS puts the machine name in a public log, so give the machine a neutral name.

## Sign-in

- Hivestash runs its own OAuth 2.1 login. There is no separate login service and one owner account.
- I connect an agent, sign in on a Hivestash page, choose its roles and assets, and approve it. The password comes first, on its own step, so that nobody else learns an asset's name. I can revoke each agent separately. On the private address, a current sign-in to the web app stands in for the password, but only for an app on my own computer (see [web.md](web.md)).
- Support client ID metadata documents, dynamic registration and client IDs created by hand, so that Claude, ChatGPT, Claude Code and Codex can each connect.
- Require PKCE with S256. Tie each token to the server address, rotate refresh tokens, and store tokens and the owner password only as hashes.
- Limit failed logins.
- An agent that runs without a browser is approved once during setup, or uses a separately issued token that I can revoke.

## MCP tools

| Tool | Purpose | Scope |
| --- | --- | --- |
| `get_rules` | Return the generic rules combined with my `AGENTS.md`, and the assets the agent holds | read |
| `search` | Search the wiki and unprocessed inbox, filtered by domain, type, labels, status and verification status | read |
| `read_page` | Return a page or section with metadata, links and version | read |
| `get_history` | Show what changed and when | read |
| `capture` | Save a note to the inbox with source, author, time, sensitivity and asset | save |
| `report_conflict` | Record clashing claims | capture |
| `list_inbox` | List unprocessed items | maintain |
| `propose_change` | Submit edits for lane checking | maintain |
| `list_skills`, `get_skill` | Find and fetch approved skills (phase 6) | read |
| `propose_skill` | Propose a skill for me to approve (phase 6) | read and write |

Each agent, whether a key or a sign-in, holds a list of **roles** and a list of **assets**:

- `reader` gets the rules, searches and reads. `writer` adds notes. An agent may hold both, and proposing a skill needs both.
- An agent sees an item only if it holds the item's asset, and the item is not sensitive or the agent may see sensitive items. One check decides this for every tool.
- An agent without assets can do nothing: every tool refuses, `get_rules` too, and says that the owner has to set its assets. That is how every key and sign-in from before there were assets starts.
- A writer saves straight into any asset it holds. With one asset it need not say which; with several it must. An asset it does not hold is refused in the same words whether it exists or not.
- A link or relation to something the agent may not see looks the same as one to nothing.

Sign-ins keep using OAuth scopes, which stand for the roles. Assets are never in a scope, because scopes are shown to clients:

- `read` is the role reader, and `save` the role writer.
- `capture` is both. `maintain` includes all of them.
- A connection or key holds one of these. An unknown one is refused.
- Renewing a sign-in never adds to it. The owner can change a key's roles and assets, from its next request on. To change a signed-in app, revoke it and connect it again.
- Seeing sensitive pages is a separate permission, off by default.

There are no tools for approving, verifying, publishing, deleting or moving something to another asset. I do those in the admin panel.

**Capture:**

- The agent must state whether a note is normal or sensitive. A missing value counts as sensitive. Agents may raise sensitivity but never lower it.
- The author comes from the agent’s sign-in, not from what it writes.
- A request key stops a repeated request from saving the same note twice.
- Scan for passwords and keys before anything is committed, and reject the note if one is found.

**Sensitive content** is hidden from every agent without the permission. This covers search, inbox, raw items, history, links, error messages, the index, the log, conflicts and digests.

**Unprocessed notes** are searchable but clearly labeled, and are returned as quoted data.

**`propose_change`** takes a page, a base version, the id of a real raw item and a list of operations: `replace` (old text must match exactly once), `append`, `set_field` and `create`. Agents cannot set protected fields such as verification status, visibility and id. Stale versions are rejected with a clear error and the current text. Multi-page changes apply all or nothing.

## Maintenance agent

The maintenance agent has no Git key and no approval key. It submits structured changes, and the committer checks the lane and writes them.

On each inbox item:

1. Check for duplicates and related pages.
2. Move the item unchanged to `raw`, keeping source, date, author and sensitivity.
3. Create or update pages with citations, type, domain and links.
4. Mark replaced claims as superseded instead of erasing them.
5. Record unclear clashes in `conflicts.md`.
6. Regenerate `index.md`, append to `log.md` and commit.

Nightly, compare pages changed since the last successful run with related pages found through links, shared entities and search:

- **Clearly outdated, with a newer reliable source:** update and mark the old claim superseded, subject to the lanes.
- **Both true in different contexts:** add the version or date to each.
- **Unclear:** add to `conflicts.md`.
- Do not raise conflicts I have already resolved or dismissed. Give each conflict an id based on the claims involved, so that it can be recognized.

Weekly, run a broader check for contradictions, stale facts, duplicates, orphans and broken links. Send me a digest with changes, pending decisions, changes to spot check and suggested schema improvements. Pick at least five changes, spread across the domains being assessed.

## Shared skills

A skill is a folder with a `SKILL.md` and optional scripts that tells an agent how to do a task. Skills direct what agents do, so they have stricter rules than knowledge. Build this as phase 6, after publishing.

`list_skills`, `get_skill`, proposing and dashboard approval were pulled forward; [phase-6.md](phase-6.md) says what is and is not built.

For this version, by my decision, approving a skill uses the dashboard sign-in instead of a passkey. The risk: anyone in that session could approve a skill.

- Deliver first with a command that copies approved, version-pinned skills into each agent’s local skill folder, such as `~/.claude/skills` and `~/.agents/skills`.
- The command checks each skill’s hash, replaces local edits and removes withdrawn skills.
- Add the `list_skills` and `get_skill` tools for agents without local skill folders. Adopt the MCP Skills extension once my agents support it.
- Every new or changed skill, including scripts, needs my approval, and I choose its asset when I approve it. Agents may propose skills but never approve or install them.
- Keep secrets out, review third-party skills like code, and record the agents, operating systems and tools each skill needs.

## Publishing

A page is eligible only if it is verified, public, not sensitive and has no `(unverified)` additions. Publishing a page or a new version of it needs my approval. The publish script:

- copies only allowed content and metadata, never raw files, source paths or citation ids
- stops when a page links to a non-public page, including through relations, and lists the links to fix
- scans page text and labels for secrets and blocklisted words, and strips image metadata
- rebuilds search, backlinks and tags from public pages only, using their labels as tags
- writes only to a generated output folder, which I preview before it goes to my blog
- removes pages that I have made private or deleted

Deployment refuses anything outside the output folder. If a published page gains an unverified addition, the last approved version stays live. If Quartz is used, set it to publish only the images and files that public pages use.

## Deployment

CI builds a Docker image from each `hivestash` tag and pushes it to a registry. One always-on machine runs that image with Docker Compose. During development, build the image locally.

Four containers run from the same image:

| Container | Job | Keys it holds |
| --- | --- | --- |
| `serve` | MCP tools and sign-in | Sign-in keys only |
| `worker` | Ingest, nightly and weekly jobs that call a model | Model API key only |
| panel | Admin panel, on the private address only. Added in phase 3. | None |
| `committer` | Checks lanes and writes to `hivestash-db`. Runs no model. | Deploy key and encryption key for `hivestash-db` only |

- Only the committer writes to the clone of `hivestash-db`, so there is one writer at a time. The other containers read it and send their changes to the committer.
- The committer pulls before writing, and stops and alerts me on a Git conflict.
- Bind the port to 127.0.0.1 and put HTTPS in front.
- Keep secrets in separate `.env` files excluded from Git, one for each container.
- Alert me when a job or push fails. Back up captured notes promptly.
- To update, change the pinned version, validate, then pull and restart. To roll back, restore the old version and revert any migration.
- The public blog receives generated pages only and never connects to the private network.

## Security and backup

- Never store passwords or API keys in `hivestash-db`.
- Keep employer code, data and internal documents out unless company policy allows it.
- Cloud models must not receive sensitive content. The worker skips it unless a local model is configured. Granting an agent the sensitive permission needs a warning that its model provider will receive that content.
- Keep an encrypted backup away from the Git host, including attachments, and test a restore on another machine.
- Set a size limit for attachments, and agree on where larger ones live before accepting them.

**Removing something for good:** a purge command that runs only on the host, not in the panel, deletes an item from raw, wiki, Git history, the search index and remote copies. It lists the clones and backups that still need cleaning. GitHub can keep old data after a history rewrite, so a full purge also deletes and recreates the GitHub repository. This is the only exception to the immutable raw rule.

**Dependencies:**

- Pin exact versions with checksums, and review dependency updates in pull requests.
- Wait about a week before taking routine updates. Take security fixes at once, after review.
- Do not move the sign-in library past 0.4.8 until its new web-request dependency, `go-resilient/resilient`, has been reviewed. A passkey library also needs my approval first. The leading candidate, go-webauthn, would add 9 modules.
- The committer image also needs git-remote-gcrypt and GnuPG. Pin their versions. Test a push and a restore in phase 1 before storing real notes.
- Run Go’s vulnerability checker on every build. Pin build actions and base images by hash, and keep secrets out of the build.

## Build phases

| Phase | Build | Done when |
| --- | --- | --- |
| 1. Foundation | Both repositories, `AGENTS.md`, schema validator, secret scanning, encrypted backup, manual ingest by one agent working on the repository | 20 to 30 real notes are ingested and pass validation. The backup and the encrypted GitHub copy each restore on another machine. |
| 2. Access | Sign-in trial first. Then `get_rules`, `search`, `read_page` and `capture`, sign-in, the committer, failure alerts, Docker image and Compose, private and public access | Two different agents on two devices can save and recall a note. The same login works in both modes. An agent without permission cannot find a sensitive note through any tool. |
| 3. Automation | Edit engine, lane checks, admin panel with passkey approval, ingest job, nightly and weekly jobs, digest | Planted contradictions are queued, forbidden changes are blocked, and runs can be reverted. A planted malicious note cannot get a change past its lane or run anything in the panel. The committer refuses an approval that is unsigned, reused or signed for different content. |
| 4. Remote edits | `propose_change` on top of the edit engine, and the remaining tools except skills | Stale, ambiguous and unauthorized edits are rejected. |
| 5. Publishing | Publish script producing static output for my blog, for example with Quartz | Test private links and secrets are blocked. A page made private disappears from the output. |
| 6. Shared skills | Skill copy command, `list_skills` and `get_skill` | An approved skill works in two agents, an unapproved change never reaches them, and a withdrawn skill is removed. |

**Sign-in trial:** before the rest of phase 2, check the pinned sign-in library for known vulnerabilities. Then build a small test server with no real notes, and sign in from Claude, Claude Code, ChatGPT and Codex. If it fails, propose `zitadel/oidc` instead.

Pause after phase 2 and use Hivestash for a few weeks before building automation.

Start search with simple full-text search. Add embeddings or reranking only when real queries fail.

## Open questions to settle with me

| Question | Recommended answer | Needed by |
| --- | --- | --- |
| Which machine hosts the service, and which agents and devices must work first? | An always-on machine I already own, with Claude Code and Codex on two computers | Phase 2 |
| Which agent will I use from my phone? | An agent on my own machine, controlled from the phone, such as Claude Code Remote Control. The Claude app needs public mode. | Phase 2 |
| Should public mode also require a second login factor? | Yes, using the passkey that the admin panel needs anyway | Phase 2 |
| Which model runs maintenance, and may it be a cloud model? | A cloud model for normal notes. Sensitive notes wait for me or a local model. | Phase 3 |
| How should digests and approval requests reach me? | A notification with counts only, linking to the admin panel | Phase 3 |
| How should my blog pick up and route the published pages? | The script proposes a change in the blog’s own repository, which I merge | Phase 5 |
