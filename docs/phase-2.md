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

## Acceptance

- [ ] Two agents on two devices save and recall a note
- [ ] The same login works in both modes
- [x] An agent without permission cannot find a sensitive note through any tool (automated test)

## Not done yet

- Public mode is not ready: a stranger can lock sign-in or fill registration slots, and the
  second login factor is not built. Rate limiting is one shared bucket.
- The committer does not pull before writing, so do not push to hivestash-db from elsewhere.
- Encrypted push from the container needs a deploy key and the GPG key mounted, and a network.
  It is off (`HIVESTASH_PUSH` unset).
- Alerts are a plain-text POST to `HIVESTASH_ALERT_URL`, if set, and cover only notes that could not be
  saved. `serve` sends them, because the committer has no network.
- No image registry. CI tests and runs `govulncheck`, but does not build the images.
- Sign-in records (the `state` volume) are not backed up; losing them means signing in again.
- Sensitive page names are hidden in `[[links]]` and relations, not where a normal page
  writes them as plain text.
