# laudro CLI

`laudro` is the command line tool for Laudro. Laudro is a backend for restaurant websites: menu,
opening hours, booking requests and contact forms. The CLI signs you in, makes demo restaurants
and sites, and writes a new Next.js site that is ready to build on.

## Install

macOS and Linux:

```sh
curl -fsSL https://developers.laudro.app/install.sh | sh
```

The script downloads the archive for your system from the
[latest release](https://github.com/laudro/cli/releases/latest), checks the sha256 against
`checksums.txt` and puts `laudro` in `~/.local/bin`. It needs no root rights.

- `LAUDRO_VERSION=1.2.3` installs one version. The default is the latest release.
- `LAUDRO_INSTALL_DIR=/some/dir` puts the binary in a different folder.

Windows: download `laudro_windows_amd64.zip` or `laudro_windows_arm64.zip` from the
[releases page](https://github.com/laudro/cli/releases) and put `laudro.exe` on your `PATH`.

`laudro update` installs the newest release.

## Start a site

```sh
laudro auth login
laudro resto create --demo --name "My test restaurant"
laudro init my-site --resto <id>
cd my-site
laudro doctor
```

`laudro init` writes a Next.js site with a working `.env.local`, an `AGENTS.md` and the Laudro
skill for coding agents. Then you, or your coding agent, build the site. The site comes from
[laudro/site-base](https://github.com/laudro/site-base).

Without `--resto`, `laudro init` shows your restos and asks which one to use (at a terminal only).

Run `laudro --help` to see every command.

## Work in a site folder

`laudro init` writes the resto of the site to `.env.local`. Commands that you run in the site
folder (`lang`, `requests list`, `demo reset`, `demo flip`, `site create`, `site manage-path`) use
it, so you do not need `--resto`. The order is: `--resto`, then `LAUDRO_RESTO_ID` in the shell, then
`.env.local` (or `.env`). The command names the resto on stderr before it acts.

```sh
laudro status          # who is signed in, and what this folder is linked to
laudro link            # connect a cloned site folder to a resto (writes .env.local)
laudro requests list   # uses the resto of this folder
```

`laudro status` also shows the booking mode of each location of the site: `instant` (with the
largest party) or `request`.

## Check instant reservations

```sh
laudro reservations check                                   # tomorrow, 2 guests
laudro reservations check --date 2026-12-01 --party 6 --location <id> --json
```

It asks the site API (`GET /v1/reservations/availability`, with the site secret of the folder)
which times a guest could book instantly. It prints the times, or why there are none: the
location takes requests only, instant booking is paused or not available now, or the party is too
large. It is read-only: it never books a table and sends nothing to a guest.

## Call the API

`laudro api` calls any route of the manage API with your token. The path is relative to
`/manage/v1`.

```sh
laudro api GET /me
laudro api GET /restaurants
laudro api POST /organisations --data '{"name":"Client Ltd"}' --yes
```

Every method but GET changes data. It asks first, or needs `--yes` without a terminal.

## Report a bug

`laudro issue` opens a GitHub issue with your CLI version and system filled in. The issue is
public: do not paste a secret into it.

## Colors

At a terminal the CLI uses colors. `--no-color` or `NO_COLOR=1` turns them off. `FORCE_COLOR=1`
turns them on when the output goes to a pipe. With `--json` there are never colors.

## JSON output

Add `--json` to a command to get its result as JSON on stdout, for scripts.
Every `--json` output uses camelCase keys, for example `defaultLang`.
Errors go to stderr as `{"code": ..., "message": ...}`, and the exit code is not 0.
With `--json` the CLI never asks a question: a command that needs an answer fails and says which
flag to pass. This makes `--json` safe for scripts and coding agents.

## Build from source

You need Go (the version in `go.mod`).

```sh
go build ./cmd/laudro
go test ./...
```

The site template, the skill, the site language packs and the manage API spec are embedded in the
binary, so `laudro init` needs no download at run time. `deps.json` pins each one to a release. `go generate ./...`
downloads them, checks each checksum and writes the embedded files. CI fails when the embedded
files do not match `deps.json`.

## Releases

A tag `vX.Y.Z` on `main` makes a release. Each release has one archive per system
(`laudro_<os>_<arch>.tar.gz`, `.zip` on Windows) and `checksums.txt` with the sha256 of each.

## Contributing

See [CONTRIBUTING.md](https://github.com/laudro/.github/blob/main/CONTRIBUTING.md). Report a
security problem as in [SECURITY.md](https://github.com/laudro/.github/blob/main/SECURITY.md).

## License

MIT. See [LICENSE](LICENSE).
