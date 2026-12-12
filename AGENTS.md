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
- Every error says how to fix it: name the command or flag to run.
- Color only through `a.out` and `a.errs` (`internal/cli/style.go`). Pad text before you color
  it. Never color `--json` output, and never put color in a message that `--json` also prints.
- A command that needs a resto gets it with `a.resto` (`internal/cli/target.go`), never from its own
  flag code. A command never asks a question with `--json` or without a terminal on stdin.
- A command that deletes or replaces data asks first, or needs `--yes` (`resto delete`,
  `demo reset`, and every `laudro api` method but GET).
- Command paths, flags, `--json` keys, error codes and exit codes are a contract. To rename a
  command or flag, keep the old name working and hidden from help (examples: the `restaurants` and
  `sites` groups, and `--restaurant` in `newRoot`). To remove one, first ship a warning on stderr
  that names the replacement. In a later release, keep the old name as a hidden command that fails
  and names the replacement. Never just delete it.

## Check your work

```sh
gofmt -l .
go vet ./...
go test ./...
go generate ./... && git status --porcelain   # must print nothing
LAUDRO_SMOKE=1 go test ./internal/cli -run TestInitSmoke   # needs Node and pnpm
```
