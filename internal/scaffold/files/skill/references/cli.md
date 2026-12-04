---
description: The laudro CLI commands, exit codes, JSON errors, environment variables and doctor checks.
---

# The laudro CLI

`laudro` is one Go binary. Install: `curl -fsSL <developers site>/install.sh | sh`. `<developers site>` is the address of the Laudro developer docs, where you found this guide. Skip this step when `laudro --version` already works (`laudro init` sites have the CLI). To update, run `laudro update`. Every command works for an agent: `--json`, no prompts, clear exit codes.

## Commands

| Command                                                                | What it does                                                                                                                                                           |
| ---------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `laudro auth login [--no-browser]`                                     | Sign in with a device code. Approve it in the browser.                                                                                                                 |
| `laudro auth status`                                                   | Show who is signed in (alias `whoami`).                                                                                                                                                 |
| `laudro auth logout`                                                   | Forget the stored token.                                                                                                                                               |
| `laudro org list`                                                      | List the orgs where you have an org-level role: ID, NAME, ROLE. You can add restos only where ROLE is `agency`. |
| `laudro org create --name <name> [--json]` | Make an org. An org is one client company: all restos of one client go in one org. You get the agency role in it. It prints the org id. |
| `laudro resto list`                                              | List your restos.                                                                                                                                                 |
| `laudro resto create --demo --name <name> [--lang <code>] [--org <id>]` | Make a demo resto with made-up contact details, menus, lunch, pages and booking settings, and no photos. Pass `--org <id>` (from `laudro org create` or `laudro org list`) to put the resto in that org. Without `--org` it makes a new org named like the resto, and the resto in it. It prints the resto id and the org id. `--demo` is required: the CLI makes only demo restos. `--lang <code>` (for example `fi`) sets the language of the sample content; the default is `en`. A new resto has that one language only.                        |
| `laudro resto delete <id> [--yes]` | Delete a demo resto and everything in it. A live resto is refused: it is deleted in the developer site. Without `--yes` it asks first; without a terminal it needs `--yes`. At the demo limit, the error names this command. |
| `laudro webhook send [--url <url>] [--tags <a,b>] [--dir <folder>] [--json]` | Sign a test `content.updated` with `LAUDRO_WEBHOOK_SECRET` from `.env.local` and post it to the local site. The default address is `http://localhost:3210/api/laudro-webhook` (`$SITE_URL/api/laudro-webhook` only when `SITE_URL` is a local address, so a public `SITE_URL` is never hit by accident). `--url` may name another site; the CLI then prints `sending to a non-local site: <host>` on stderr. A `--url` without a path gets `/api/laudro-webhook`. `--tags` takes `rb:x` or `laudro:x` (sent as `rb:x`) and rejects a malformed tag and warns (on stderr, still sending) about a tag that is not a known name (booking, hours, lunch, menus, packages, site, pages:<key>). Redirects are not followed. The default tags are `rb:booking`, `rb:hours`, `rb:lunch`, `rb:menus`, `rb:packages`, `rb:pages` and `rb:site`. `rb:pages` refreshes every CMS page. Page tags are per page: test a CMS page with `--tags rb:pages:<key>`, for example `rb:pages:meist`. The tag uses the page key (in the starter, the Estonian slug `meist`), not the `/en` slug. A value of `LAUDRO_WEBHOOK_SECRET` in the shell wins over `.env.local`; `laudro doctor` warns when they differ, and on a 401 the command says where its secret came from. With `--json`, `body` is the parsed JSON when the site answers JSON, else text, and a 401 adds `secret_source`. It calls no Laudro server and exits 1 when the site does not answer 2xx; an HTML answer (a web page, not the webhook route) is not printed in text mode, and stderr says to check the URL. |
| `laudro lang add <code> [--resto <id>]` | Add a language to a resto. The api starts translating the content into it. A site that uses site-kit gets the words of a language with a pack (`en`, `et`) from site-kit and no file is written. For a language without a pack, the CLI copies the English words to `src/messages/<code>.json` and warns: you must translate them. A site without site-kit gets `laudro/messages/<code>.json`. A file that exists is never overwritten (except a `laudro/messages` pack copy). At most 20 languages. |
| `laudro lang remove <code> [--resto <id>]` | Take a language off a resto. Its translations stay: add it again and they are back. The default language cannot be removed. |
| `laudro lang list [--resto <id>] [--json]` | List the languages of a resto: LANG, DEFAULT, PACK (a pack exists), SITE FILE (the site has its own words file). |
| `laudro lang default <code> [--resto <id>]` | Change the default language. Demo restos only: a live resto gives 409 `not_demo`. Text already there is not translated again. |
| `laudro lang pull [--resto <id>]` | For a site without site-kit: rewrite `laudro/messages/<code>.json` from the packs of this CLI, for each language of the resto that has a pack. Files for a language without a pack stay. A site-kit site needs no pull. |
| `laudro site create --resto <id> [--origin <url>]`               | Make a site and print its secret once.                                                                                                                                 |
| `laudro site manage-path <path> [--resto <id>] [--site <id>]` | Set the path of the guest booking page on the site, for example `/{lang}/booking/{token}` (`{token}` once, `{lang}` optional). Guest messages link to the site domain plus this path. `--clear` removes it: guests then get the Laudro page. `laudro init` sets `/{lang}/booking/{token}`. |
| `laudro init <dir> --resto <id> [--origin <url>] [--no-install] [--no-git]`  | Make a Next.js site in an empty or new folder, with a site secret in `.env.local`. Runs `pnpm install` unless `--no-install`. Runs `git init` (no commit) unless `--no-git`, and skips it when the folder is already inside a git repository. It also writes this skill into the project. |
| `laudro requests list --resto <id> [--kind booking\|event\|contact] [--json]` | List the newest 20 requests per kind of a demo resto: kind, time, status, spam flag, guest name, date, time and size. Never phone, email or message text. With `--json`, each object has camelCase keys: `id`, `kind`, `status`, `spam`, `createdAt`, `guestName`, `date`, `time`, `partySize`. A live resto gives 409 `not_demo`. |
| `laudro demo reset --resto <id> --yes`                            | Delete a demo resto's content and fill it again. `--yes` is required. It deletes requests, menus, lunch, hours, special days, event packages and pages, and resets the booking settings. It keeps the restaurant, locations, members, sites and site secrets. Run `laudro webhook send` after it. `laudro webhook send` exits 1 when the URL answers with an HTML page (not the webhook route).                                                                                             |
| `laudro doctor [--dir <folder>] [--production]`                        | Check a site folder. It stops with `not_a_site` (exit 1) when the folder has no `.env.local`, `.env` or `package.json`.                                                                                                                                                 |
| `laudro version`                                                       | Print the version.                                                                                                                                                     |

Global flags: `--json` and `--api-url <url>`.

The `lang` commands take the resto from `--resto <id>`, else from `LAUDRO_RESTO_ID` in the environment, else from `.env.local` (or `.env`) in the current folder. `laudro init` writes it there.

Older names (`restaurants`, `sites`, `--restaurant`, `--organisation`) still work.

## Environment variables

- `LAUDRO_TOKEN`: a CLI token. When set, it is used instead of the stored login. Use it in CI and in agents.
- `LAUDRO_RESTO_ID`: the resto the `lang` commands use when `--resto` is not set.
- `LAUDRO_NO_UPDATE_CHECK`: set it to turn off the update notice. The notice also stays off with `--json`, with `CI` set, and when stderr is not a terminal.
- `LAUDRO_CLI_API_URL`: the API base address. `--api-url` wins over it; the build default is the last resort. A trailing `/` or `/v1` is dropped.

## Update notice

Once a day the CLI checks for a newer release. When there is one, it prints on stderr, after the command output: `A new laudro CLI is out: <new> (you have <old>).` and the update command. The notice never changes the exit code. An API that needs a newer CLI answers `cli_outdated`: run the update command.

## Exit codes

| Code | Meaning                                           |
| ---- | ------------------------------------------------- |
| 0    | Success.                                          |
| 1    | Any other failure (also a failed `doctor`).       |
| 2    | Usage: unknown command, bad flag or bad argument. |
| 3    | Auth: not signed in, or the token was refused.    |
| 4    | Limit: a demo limit or a rate limit was hit.      |

## Errors with --json

With `--json`, an error is one JSON line on stderr: `{ "code": "<machine code>", "message": "<text>" }`. The code comes from the API problem type, for example `not_signed_in`, `demo_limit`, `dir_not_empty` or `usage`. Read `code`, not `message`. Success output goes to stdout as JSON.

## doctor

`laudro doctor` runs in the site folder. Each line has a `check`, a `status` (`ok`, `warn` or `fail`) and a `detail`. With `--json`, stdout is an array of these. The exit code is 1 when any check fails.

| Check         | What it checks                                                                                                                |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `env`         | `LAUDRO_API_URL` and `LAUDRO_SITE_SECRET` are set and not `REPLACE_ME`. `SITE_URL` is a warning, and a failure in production. |
| `env-source`  | Shows only when it warns: your shell sets a site variable to another value than `.env.local`. The shell wins.                                |
| `public-env`  | Fails when a `NEXT_PUBLIC_` variable holds the site secret.                                                                   |
| `api`         | `GET <LAUDRO_API_URL>/health` answers.                                                                                        |
| `key`         | `GET /site` accepts the site secret.                                                                                             |
| `site`        | The restaurant is `live` or `demo`. `paused` is a warning.                                                                    |
| `sdk-version` | The installed `@laudrohq/sdk` is in the line this CLI supports.                                                     |
| `production`  | With `--production` or `NODE_ENV=production`: `LAUDRO_WEBHOOK_SECRET` is set and `SITE_URL` is a public https address.        |

Run `laudro doctor` after `laudro init`, after you change `.env.local`, and before you call the work done.
