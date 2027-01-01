# Phase 6: Shared skills (one part, pulled forward)

Agents with a key or sign-in that can read may list the shared skills and load one. The rest of
[phase 6](spec.md#shared-skills), and the approval it depends on, is not built.

## Pulled forward

- `list_skills` (name, description, version) and `get_skill` (`SKILL.md` and the skill's other
  files, each with its path). Both need `read`. No tool adds, changes or approves a skill.
- The library is built here and starts empty.

## What counts as approved

A skill is served only if both hold:

1. It is in the last commit (`HEAD`) of `hivestash-db`, under `skills/<name>/`. A file that is
   merely in the folder, edited or staged, is never served.
2. Its name and version are in the owner's list, `approved-skills.json` in serve's state folder.

**A commit is not an approval.** These can commit to `hivestash-db`: the owner; the `committer`
(which writes only notes into `inbox/` and verification fields into `wiki/`); the local ingest
agent, which `AGENTS.md` tells to commit; and anything else that can write to the clone. Nothing
stops the last two from committing a skill. `AGENTS.md` tells agents not to, which is only a
rule. What stops the skill from being served is that its version is not in the list. Any change
to any file gives a new version, so it needs approval again. A missing or damaged list approves
nothing.

The list is outside the clone, in the state volume that only `serve` mounts. It can be written by
`serve` and by whoever can run a command in its container: **on the host, that is root and every
user with access to Docker**. An agent running as such a user can approve a skill itself. Keep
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

## Approving and withdrawing

Commit the skill, naming only its folder:

```sh
git add skills/<name> && git commit -m "add skill <name>" -- skills/<name>
```

Then, where `serve` runs:

```sh
docker compose exec serve hivestash skills approve <name>
docker compose exec serve hivestash skills withdraw <name>
```

Only `withdraw` withdraws. Deleting the folder stops the skill being served, but its approval
stays in the list, so committing that exact version again brings it back.

`approve` prints every committed file of the skill, with characters a terminal would hide or obey
written out, and asks you to type the name. It approves the version it printed: if the commit
changes meanwhile, it refuses. `withdraw` needs no commit and applies from the next call. Without
Docker, run `hivestash skills ...` with the same `HIVESTASH_DB` and `HIVESTASH_STATE` as `serve`.

No new setting or mount is needed. The state volume must persist; if it is lost, nothing is
served until approved again.

The dashboard's propose and approve steps are to use the same list, through `serve`'s panel API
and `SkillApprovalUsecase` (`Review`, `Approve(name, version)`, `Withdraw`). The web container and
the committer do not mount the list and must not.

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

- Passkey approval, signed commits and the alert for unsigned ones. Agents cannot propose skills.
- Approval in the dashboard. No commit hook guards `skills/`.
- The command that copies skills to machines, its hash check and removal of withdrawn skills.
- The record of the agents, operating systems and tools each skill needs (the standard's
  `compatibility` field is not read).
- The MCP Skills extension.
- A secret scan of skills when they are served. Only the database's commit hook scans them, if installed.
- The web app's Skills page still shows `SKILL.md` as it is in the folder, approved or not.
- The database's commit hook validates every page, so an invalid page also blocks a commit that
  only changes a skill. `withdraw` still works.
- A long skill may scroll out of the terminal while approving, and approving again does not show
  what changed or that an earlier version was approved.
- A clone made before this release keeps its old `AGENTS.md`, which an agent working in the clone
  reads itself. Update it when deploying.
- The `committer` still runs Git with the clone's settings. It does not mount the list.
- Every call reads the whole library, and the number of skills has no limit.
- A broken skill is logged again on every call.
- A normal page or note that names a sensitive skill in its own text is not redacted.
- The "done when" of phase 6 has not been tried with two real agents.
