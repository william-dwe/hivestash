# Hivestash

A personal shared memory and knowledge base for AI agents. Knowledge is plain Markdown in Git,
kept in a separate private repository (`hivestash-db`). This repository holds only the software
and generic rules: never real notes, hostnames, tokens or blocklists.

Status: phase 1 (foundation). See [docs/spec.md](docs/spec.md) and [docs/phase-1.md](docs/phase-1.md).

```sh
go test ./...
go build -o ~/.local/bin/hivestash ./server/cmd/hivestash
git config core.hooksPath .githooks     # secret scan before every commit
hivestash validate examples/db
```

MIT license.
