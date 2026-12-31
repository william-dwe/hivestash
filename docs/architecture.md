# Server architecture

The Go service follows the layering of the owner's `ewallet` project. New code goes in the
layer that matches its job.

| Package in `server/internal` | Holds | May use |
|---|---|---|
| `entity` | Shared types and what they can answer about themselves | nothing |
| `errorlist` | Errors passed between layers | nothing |
| `repository` | Files, Git, search index, sign-in records, sockets | `entity`, `errorlist` |
| `usecase` | The rules: permissions, hiding, saving | `repository` interfaces, `entity`, `errorlist` |
| `handler` | MCP tools and HTTP requests to usecase calls | `usecase`, `entity`, `errorlist` |
| `middleware` | Request logging and rate limiting | nothing |
| `server` | Wiring, routes, environment | all of the above |

- A repository or usecase is an interface with an `...Impl` struct and a constructor. Larger ones
  take a `Config` struct.
- Permission checks live in `usecase`, never only in a handler.
- `vault` (the `hivestash-db` schema, validator and ingest) and `secrets` are libraries used by
  the CLI, `repository` and `usecase`.
- The router is the standard library's, so there is no web framework dependency.

Handlers are grouped by where the request comes from, and each file is named for the object it handles:

| Folder in `handler` | Serves |
|---|---|
| `mcptool` | agents calling tools |
| `oauth` | sign-in |
| `socket` | the main server, over the committer's Unix socket |
| `adminpanel` | the owner's web app |

`server/internal/architecture_test.go` fails when a layer imports what it should not.
