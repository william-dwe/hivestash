# Phase 1: foundation

## Set up a hivestash-db

```sh
hivestash init ~/path/to/hivestash-db -domains projects,life
cd ~/path/to/hivestash-db && git init -b main
printf '#!/bin/sh\nexec hivestash pre-commit\n' > .git/hooks/pre-commit && chmod +x .git/hooks/pre-commit
```

## Ingest

Put a note in `inbox/`, then have an agent follow the `AGENTS.md` in the hivestash-db.

## Encrypted backup

```sh
export RESTIC_REPOSITORY=<somewhere off this machine> RESTIC_PASSWORD_FILE=<file outside both repos>
scripts/backup.sh ~/path/to/hivestash-db
restic restore latest --tag hivestash-db --target /tmp/restore   # on another machine
hivestash validate /tmp/restore
```

Keep the password somewhere other than this machine. Without it the backup is unreadable.

## Encrypted GitHub copy

Needs `git-remote-gcrypt`, GnuPG, a GPG key made for this purpose and an empty private repository.

```sh
git remote add origin gcrypt::git@github.com:<you>/hivestash-db.git
git config remote.origin.gcrypt-participants <key fingerprint>
git config remote.origin.gcrypt-publish-participants false
git push origin main
```

Keep one offline copy of the private key. Restore on another machine with that key:
`git clone -b main gcrypt::git@github.com:<you>/hivestash-db.git`, then `hivestash validate`.

## Acceptance

- [ ] 20 to 30 real notes ingested and passing `hivestash validate`
- [ ] Backup restored on another machine
- [ ] Encrypted GitHub copy restored on another machine

## Choices made in phase 1

- Go standard library only, so no new dependencies.
- `config` is JSON. Frontmatter is a strict subset of YAML: single values, lists and `relations`.
- Raw items are `raw/<sha256>.<ext>` with `raw/<sha256>.meta.json` beside them.
- A page needs at least one source and one citation. The validator cannot tell whether *every*
  claim is cited.
- A page citing a sensitive source must itself be sensitive. Sensitive pages stay out of `index.md`.
- Broken links are warnings, not errors.
- Attachments are limited to 5 MiB (`max_attachment_bytes`).
- The secret scanner is pattern based and will miss some secrets.
