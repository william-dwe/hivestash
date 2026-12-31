# Hivestash

A personal shared memory and knowledge base for AI agents. Knowledge is plain Markdown in Git,
kept in a separate private repository (`hivestash-db`). This repository holds only the software
and generic rules: never real notes, hostnames, tokens or blocklists.

Status: phases 1 and 2 are built, neither is accepted yet. See [docs/spec.md](docs/spec.md), [architecture](docs/architecture.md), [phase 1](docs/phase-1.md) and [phase 2](docs/phase-2.md).

```sh
go test ./...
go build -o ~/.local/bin/hivestash ./server/cmd/hivestash
git config core.hooksPath .githooks     # secret scan before every commit
hivestash validate examples/db
```

MIT license.
