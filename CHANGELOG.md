# Changelog

All notable changes to the `laudro` CLI. The format follows
[Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org). Each release is the tag `vX.Y.Z`; its GitHub
release shows the same section as this file.

## [Unreleased]

## [0.5.3] - 2026-12-23

### Fixed

- `laudro init` scaffolds site-base 0.3.0, with sdk 0.12.0 and site-kit 0.14.0. A form that a guest
  opened before the site secret changed (for example at go-live) still arrives after the change.

## [0.5.2] - 2026-12-16

### Changed

- `laudro init` adds the `laudro` skill 0.3.0, which teaches instant reservations next to booking
  requests.

## [0.5.1] - 2026-12-16

### Changed

- `laudro init` scaffolds site-base 0.2.0. The booking page shows the instant booking form when
  the restaurant turns instant reservations on. New sites use sdk 0.11.0 and site-kit 0.13.0.

## [0.5.0] - 2026-12-16

### Added

- `laudro reservations check` shows which times a guest could book instantly for a
  location, a date and a party size. It is read-only: it never books a table and sends nothing to guests.
- `laudro status` shows the booking mode of each location, when you are signed in and the folder is
  linked to a resto.
- `laudro link` connects a site folder to a resto, for example a site you cloned on a new computer.
  It makes a new site and writes `LAUDRO_RESTO_ID`, `LAUDRO_SITE_ID` and `LAUDRO_SITE_SECRET` to
  `.env.local`. It keeps the other lines and never prints the secret.
- `laudro status` shows the CLI version, the API url, who is signed in, what the folder is linked to,
  and the next command to run. It never prints a secret.
- `laudro api <method> <path>` calls any route of the manage API with your token, for example
  `laudro api GET /me`. Every method but GET asks first, or needs `--yes`.
- `laudro issue` opens a GitHub issue with your CLI version and system filled in.
- A typo in a command or a flag gets a suggestion, for example `Did you mean "list"?`.
- A usage error in text output ends with the `--help` command to run.
- Colors in the brand palette at a terminal: commands in teal, ok/warn/fail in green, yellow and
  red (`doctor`, `status`), errors in red. `laudro --help` and a successful `laudro auth login` show
  the laudro wordmark. There are no colors and no wordmark with `--json` or in a pipe.
  `--no-color` or `NO_COLOR=1` turns colors off; `FORCE_COLOR=1` turns them on in a pipe.

### Changed

- The site language packs come from `@laudrohq/site-kit` 0.13.0.
- You do not need to give `--resto` every time. `site create`, `demo reset`, `demo flip`,
  `requests list`, `site manage-path` and `lang` take the resto from `LAUDRO_RESTO_ID` in the
  shell, then from `.env.local` (or `.env`) in the site folder. At a terminal, with no resto found,
  they (and `init`) show your restos and ask which one to use. With one resto, they use it.
  With `--json` or without a terminal they never ask: they fail and say how to name the resto.
- When the resto does not come from `--resto`, the command first names it on stderr, for example
  `Resto 3f2b… (from .env.local)`. `--json` output does not change.
- `demo reset` checks `--yes` before it looks for the resto.
- When the API cannot be reached, the error names the API url and how to change it.

## [0.4.0] - 2026-12-12

### Added

- `laudro demo flip --resto <id>` marks the first dish of a demo resto sold out (or on sale again)
  and sends the `rb:menus` webhook to your local site, so you can watch the menu page change. Run
  it in the site folder; `--dir` and `--url` work as in `laudro webhook send`. It only changes a
  demo resto.

## [0.3.0] - 2026-12-11

### Changed

- **Breaking:** `--json` output now uses camelCase keys everywhere. If a script reads one of these keys,
  change it to the new name:
  - `default_lang` → `defaultLang`: `laudro resto list --json`, `laudro resto create --json`,
    `laudro lang remove --json` and `laudro lang default --json`.
  - `language_settings` → `languageSettings`: `laudro resto list --json` and
    `laudro resto create --json`. It is now `[]`, not `null`, when the API sends no settings.
  - `secret_source` → `secretSource`: `laudro webhook send --json` when the site answers 401.

  The other keys stay the same. The error object on stderr is still `{"code": ..., "message": ...}`.
  The webhook body that `laudro webhook send` signs and sends to the site does not change: it keeps
  `site_id`.

## Older releases

Releases before 0.3.0 (v0.1.0 to v0.2.97) have no entries here. See their
[GitHub releases](https://github.com/laudro/cli/releases).
