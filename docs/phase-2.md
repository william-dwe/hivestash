# Phase 2: access

## Run

In the hivestash-db, copy `templates/compose.yaml`, then:

```sh
docker build -t hivestash:dev <path to hivestash>
printf 'HIVESTASH_PASSWORD_HASH=%s\n' "$(read -rs p; echo "$p" | docker run --rm -i hivestash:dev hash-password)" > .env.serve
echo 'HIVESTASH_PRIVATE_URL=https://hivestash.example.com' >> .env.serve
docker compose up -d
```

Put an HTTPS proxy in front of `127.0.0.1:8795`. A public address uses `HIVESTASH_PUBLIC_URL`
and port 8796; it has its own sign-ins and never shows sensitive notes.

```sh
docker compose exec serve hivestash agents /state/private.db
docker compose exec serve hivestash revoke /state/private.db <client id>
```

## Keys

The web app can make a key for one agent use, with its own name, roles and assets, under
"Endpoint & Key". It is sent as `Authorization: Bearer hsk_...` and accepted on the private
address only. It does not expire: revoke it when the use ends. Apps that sign in with the owner
password work as before. Keys are an addition to the spec.

The owner can show and copy a key again, so the private sign-in database holds the keys
themselves as well as their hashes. This departs from the spec, which keeps tokens only as
hashes: anyone who gets that file, or a signed-in panel session, can read every key.

## Knowledge Base

The web app lists and searches three kinds of document: raw (originals in `raw/` and notes
still in `inbox/`), wiki and skills. The owner can mark a wiki page verified or unverified.
The committer writes that, changes only the three verification fields, commits only that page,
and refuses if the page is not the version the owner read.

The spec wants a passkey for this (see "Approval"), which is not built. Until it is, whoever
controls the `serve` container can mark pages verified.

## Acceptance

- [ ] Two agents on two devices save and recall a note
- [ ] The same login works in both modes
- [x] An agent without permission cannot find a sensitive note through any tool (automated test)
- [x] An agent cannot find anything of an asset it does not hold through any tool (automated test)

## Not done yet

- Public mode is not ready: a stranger can lock sign-in or fill registration slots, and the
  second login factor is not built. Rate limiting is one shared bucket.
- Only one committer runs per database; a second one refuses to start. If Git says that
  `.git/index.lock` exists, restart the committer first: it finishes or undoes what it left behind.
  Delete the file by hand only if it does not say `hivestash` and no other Git command is running.
- The committer does not pull before writing, so do not push to hivestash-db from elsewhere.
- Encrypted push from the container needs a deploy key and the GPG key mounted, and a network.
  It is off (`HIVESTASH_PUSH` unset).
- Alerts are a plain-text POST to `HIVESTASH_ALERT_URL`, if set, and cover only notes that could not be
  saved. `serve` sends them, because the committer has no network.
- No image registry. CI tests and runs `govulncheck`, but does not build the images.
- Sign-in records (the `state` volume) are not backed up; losing them means signing in again.
- Sensitive page names are hidden in `[[links]]` and relations, not where a normal page
  writes them as plain text.

## Notes from an agent that cannot connect

An agent that cannot reach the server can leave Markdown files in a folder, each starting with
`source:` and `sensitivity:` lines and then `---`. The owner imports them:

```sh
scripts/temp-import-drop.py <folder> <hivestash-db> "<agent name>"
```

A missing sensitivity counts as sensitive, links are not followed, and files that look like
they hold a secret are refused. This only adds raw items; pages still have to be written.
