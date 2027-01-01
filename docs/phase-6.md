# Phase 6: Shared skills (one part, pulled forward)

Agents with a key or sign-in that can read may list the shared skills and load one. The rest of
[phase 6](spec.md#shared-skills), and the approval it depends on, is not built.

## Pulled forward

- `list_skills` (name, description, version) and `get_skill` (`SKILL.md` and the skill's other
  files, each with its path). Both need `read`. No tool adds or changes a skill.
- The library is built here and starts empty.

## What counts as approved

Only what is in the last commit of `hivestash-db`, under `skills/<name>/`. A file that is merely
in the folder, edited or staged, is not served. There is no passkey approval or signature check
yet, so **a commit is the approval**: whoever can commit to the clone can add a skill. Today that
is the owner and the committer, which writes only notes into `inbox/` and the verification fields
of pages in `wiki/`.

To add or change a skill, commit it on the host and nothing else with it:

```sh
git add skills/<name> && git commit -m "approve skill <name>" -- skills/<name>
```

To withdraw one, delete its folder and commit that the same way. It applies from the next call.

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
- The command that copies skills to machines, its hash check and removal of withdrawn skills.
- The record of the agents, operating systems and tools each skill needs (the standard's
  `compatibility` field is not read).
- The MCP Skills extension.
- A secret scan of skills when they are served. Only the database's commit hook scans them, if installed.
- The web app's Skills page still shows `SKILL.md` as it is in the folder, committed or not.
- A normal page or note that names a sensitive skill in its own text is not redacted.
- The "done when" of phase 6 has not been tried with two real agents.
