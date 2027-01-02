# Phase 6: Shared skills (two parts, pulled forward)

Agents with a key or sign-in that can read may list the shared skills and load one. Agents with
read and write may propose one, and the owner approves or rejects it on the dashboard's Skills
page. The rest of [phase 6](spec.md#shared-skills) is not built.

## Pulled forward

- `list_skills` (name, description, version) and `get_skill` (`SKILL.md` and the skill's other
  files, each with its path). Both need `read`.
- `propose_skill` (name, every file with its path, source, which agents it works with, what it
  needs, sensitivity, asset). It needs both roles. No tool approves a skill.
- The library is built here and starts empty.

## What counts as approved

A skill is served only if both hold:

1. It is in the last commit (`HEAD`) of `hivestash-db`, under `skills/<name>/`. A file that is
   merely in the folder, edited or staged, is never served.
2. Its name and version are in the owner's list, `approved-skills.json` in serve's state folder.

The list also holds the skill's asset, and only agents that hold that asset can load it. A skill
approved before there were assets has none, so no agent can, until the owner gives it one on the
Review page.

**A commit is not an approval.** These can commit to `hivestash-db`: the owner; the `committer`
(which writes notes into `inbox/`, verification fields into `wiki/`, and into `skills/` what the
owner approves or removes on the dashboard); the local ingest
agent, which `AGENTS.md` tells to commit; and anything else that can write to the clone. Nothing
stops the last two from committing a skill. `AGENTS.md` tells agents not to, which is only a
rule. What stops the skill from being served is that its version is not in the list. Any change
to any file gives a new version, so it needs approval again. A missing or damaged list approves
nothing.

The list is outside the clone, in the state volume that only `serve` mounts. It can be written by
`serve` and by whoever can run a command in its container: **on the host, that is root and every
user with access to Docker**. Through the dashboard it is also anyone who has the owner's
session (see below). An agent running as such a user can approve a skill itself. Keep
agents that read untrusted text away from Docker. A passkey or signature check would close this;
neither is built.

The compose and env files of a deployment decide where the list is and what runs, so **no agent
may write them**. The template puts `compose.yaml` and `.env.serve` inside the clone: an agent
that can write to the clone can change them, and the change applies at the next
`docker compose up`. Keep them outside the clone, or out of agents' reach. The template sets
`HIVESTASH_STATE` under `environment`, so `.env.serve` alone cannot move the list.

`serve` runs Git on the clone, whose own `.git/config` is writable by whoever can write to it.
`serve` therefore runs Git with fetching of missing objects off and no transport allowed, so
that those settings cannot make it run a command.

## Proposing and approving

A proposal is kept in serve's state folder (`skill-proposals/`), not in `hivestash-db`. Nothing
that reads the database can serve or find it, and an agent that can write to the clone cannot
change it. The price: a waiting proposal is not in Git and is lost with the state volume.

- One agent has one waiting proposal per name; proposing it again replaces it. At most 20 wait.
- A proposal holds text files only, within the limits below, with plain relative paths and no
  part starting with a dot or spelling `.git` another way (`git~1`). The secret scan runs on every file, path and detail.
- The author recorded is that of the key or sign-in.
- A proposal names every file the skill is to have. A file it leaves out is deleted.

On the Skills page, **Review** shows every file in full as plain text. For an update, lines are
marked against the approved version; if that version is not what is committed, nothing is marked
as already approved. Control, direction and invisible characters, unusual spaces and private-use
characters are written as `<U+....>`, and every line is laid out in the order it is stored.
Files committed in the skill's folder that nobody approved, and that Approve would delete or
replace, are shown too, whether or not the folder makes a valid skill. A file that is not text,
or too large, is listed by name only.

- **Approve** applies to exactly what was shown: if the proposal, its details, the committed
  folder or the approval changed since, it refuses. The `committer` makes one commit holding the
  skill's files, then `serve` records that version in the list with the date and the Sensitive box.
  The box starts ticked unless the proposal says `normal`, and also for an update of a sensitive
  skill or when the earlier choice is not known. The box decides, whatever `SKILL.md` says. The commit message records the
  author, source, agents and needs. Nothing new is committed if the files already are as approved.
- The `committer` makes no commit unless it holds exactly the intended files and deletions.
- Approve and Remove refuse, and change no file, if they would write over or delete something
  that is in no commit: an edited, staged or untracked file. A difference in line ends alone does
  not count. Remove has by then withdrawn the approval.
- The owner has to choose the asset; what the agent suggests is only shown. Approve is off until
  then, and `serve` refuses without one too.
- **Reject** drops the proposal.
- **Remove** withdraws the approval first, then the `committer` deletes the files in one commit.
- A skill committed by hand shows as **Not approved**, with the same review and Approve.

If the commit succeeds and the record fails, nothing of the skill is served (for an update, not
the old version either), the proposal stays, and approving it again finishes. If Remove cannot
delete the files, agents have already lost the skill; it shows as Not approved, and can be
removed again from its review.

### The dashboard sign-in instead of a passkey

The [spec](spec.md#admin-panel) asks for a passkey for approvals. **The owner decided that this
version uses the dashboard sign-in**, protected as Mark verified is: the session is needed, agent
keys and tokens are refused, and the web app checks the origin of the request. The risk: **anyone
in that session, or with the owner password, can approve a skill**, and an approved skill is text
agents follow as instructions, possibly with scripts they run. That includes a program that reads
the password or the session cookie on the owner's computer. A passkey is still to be built.

### Approving without the dashboard

Commit the skill, naming only its folder:

```sh
git add skills/<name> && git commit -m "add skill <name>" -- skills/<name>
```

Then, where `serve` runs:

```sh
docker compose exec serve hivestash skills approve <name> -asset <asset>
docker compose exec serve hivestash skills withdraw <name>
```

Only `withdraw` and Remove withdraw. Deleting the folder by hand stops the skill being served,
but its approval stays in the list, so committing that exact version again brings it back.

`approve` prints every committed file of the skill, with characters a terminal would hide or obey
written out, and asks you to type the name. It approves the version it printed: if the commit
changes meanwhile, it refuses. The skill's sensitivity is then what `SKILL.md` says. `withdraw`
needs no commit and applies from the next call. Without Docker, run `hivestash skills ...` with
the same `HIVESTASH_DB` and `HIVESTASH_STATE` as `serve`.

No new setting or mount is needed. The state volume must persist; if it is lost, nothing is
served until approved again. The web container and the committer do not mount it and must not.

## A skill's folder

The [Agent Skills](https://agentskills.io/specification) format: `name` (the folder's name:
lowercase letters, digits and single hyphens, at most 64) and `description` (at most 1024
characters) in the front matter of `SKILL.md`.

A skill is sensitive, and so hidden from agents without that permission, unless its front matter
says otherwise in the standard's `metadata` map, written on two lines like this:

```yaml
---
name: tea-making
description: Make a pot of tea. Use when asked for tea.
metadata:
  sensitivity: normal
---
```

A whole skill is left out, and the reason logged by `serve`, if it has any of:

- a symlink or submodule, wherever it points
- a file that is not text (not UTF-8, or holding a zero byte)
- more than 100 files or 512 KiB in all
- a bad or mismatched name, no `SKILL.md`, no description, or front matter that cannot be followed.
  Only a small part of YAML is read: one key per line, quotes closed on their line

The version is a SHA-256 over every file's path and content. It does not cover the executable bit.

## Not done

- Passkey approval, signed commits and the alert for unsigned ones. No commit hook guards `skills/`.
- A form for writing skills by hand, and any alert that a proposal waits.
- A file cannot become a folder, or a folder a file, in one update: remove the skill first.
- The committer refuses to write through a link in the clone, but checks before it writes, so
  something swapping a folder for a link at that moment is not caught.
- Look-alike letters are not marked in a review.
- One agent can fill all 20 places, and Reject is only in the full review, which for a skill of
  very many lines is heavy for the browser.
- A folder with very many committed files (thousands, by hand) can make the commit fail with its
  lock left behind, which also stops notes from being saved until the lock is removed.
- The command that copies skills to machines, its hash check and removal of withdrawn skills.
- The agents and needs of a skill are only in its commit message (the standard's `compatibility`
  field is not read).
- The MCP Skills extension.
- A secret scan of skills when they are served. Proposals and dashboard approvals are scanned;
  a skill approved with the command is not.
- The database's commit hook validates every page, so an invalid page also blocks a commit that
  only changes a skill. `withdraw` still works.
- A long skill may scroll out of the terminal while approving with the command, which does not
  show what changed.
- A clone made before this release keeps its old `AGENTS.md`, which an agent working in the clone
  reads itself. Update it when deploying.
- The `committer` still runs Git with the clone's settings. It does not mount the list.
- Every call reads the whole library, and the number of skills has no limit.
- A broken skill is logged again on every call.
- A normal page or note that names a sensitive skill in its own text is not redacted.
- The "done when" of phase 6 has not been tried with two real agents.
