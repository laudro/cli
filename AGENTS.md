# AGENTS.md

The `laudro` CLI, in Go. It talks to the Laudro manage API and writes new restaurant sites.

## Layout

- `cmd/laudro`: the main package.
- `internal/cli`: the commands (cobra). One file per command, with its test.
- `internal/api`: the manage API client. `client.gen.go` is generated from `manage-openapi.json`.
- `internal/scaffold/files`: the embedded site template (from `laudro/site-base`).
- `internal/packs/files`: the embedded site language packs (from `@laudrohq/site-kit`).
- `internal/gen/deps`: the `go generate` tool. It reads `deps.json`, downloads each pinned input
  and checks its checksum.
- `deps.json`: the pinned inputs: the site-base release asset, the skill, site-kit and the manage
  API spec, with the sdk and site-kit versions a new site gets.

## Rules

- Never edit the generated files by hand. Change `deps.json`, then run `go generate ./...`.
- A new site range for `@laudrohq/sdk` or `@laudrohq/site-kit` must equal `^<version>` in
  `deps.json`. A test checks it.
- `laudro init` downloads nothing at run time. It only calls the Laudro API.
- Never print or log a site secret, token, email or phone number.
- Write the test first. Tests use the fake API in `internal/cli`, never the real one.
- `gofmt` and `go vet` must be clean.

## Check your work

```sh
gofmt -l .
go vet ./...
go test ./...
go generate ./... && git status --porcelain   # must print nothing
LAUDRO_SMOKE=1 go test ./internal/cli -run TestInitSmoke   # needs Node and pnpm
```
