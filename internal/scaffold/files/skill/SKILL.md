---
name: laudro
description: Build or change a restaurant website on the Laudro API. Use when the task reads restaurant data (site, menus, lunch, opening hours, pages, event packages), sends booking requests or instant reservations, event requests or contact messages, handles preview or content webhooks, runs the `laudro` CLI (auth, demo restaurants, init, doctor), or tests a Laudro site.
---

# Laudro

Laudro is the backend for restaurant websites. A site reads restaurant data and sends guest forms through one versioned REST API (`/v1`). Staff edit the data in the Laudro console. The site never edits restaurant data.

**You own the design.** Laudro gives data and behaviour: an API client, data helpers (hours as lines, prices as text, JSON-LD), form route handlers, webhook, preview, sitemap, robots and `llms.txt`. It gives no visual components and no CSS. Layout, styles, components and interface wording are your choice. The references below give data rules only.

## Flow

1. Install the CLI: `curl -fsSL <developers site>/install.sh | sh`. `<developers site>` is the address of the Laudro developer docs, where you found this guide. Skip this step when `laudro --version` already works (`laudro init` sites have the CLI).
2. `laudro auth login`. Approve the login in the browser. (An agent can set `LAUDRO_TOKEN` instead.)
3. `laudro org create --name "Demo client"` (add `--json` for a script). An org is one client company: all restos of one client go in one org. You get the agency role in it. Copy the org id.
4. `laudro resto create --demo --name "Demo" --org <org id>`. This makes a demo resto in that org with made-up contact details, menus (with drinks and tags), one sold-out dish, two event packages, lunch for the next 5 weekdays, pages and booking settings: opening hours 10:00-22:00 (Fri and Sat to 23:00), kitchen hours 11:00-21:00 (Fri and Sat to 22:00), lunch hours 11:00-15:00 on weekdays, booking hours 11:00-20:00, and one special day (closed, 7 days from today, note "Private event"). The booking confirm text makes no SMS promise. It has no photos. Without `--org` the CLI makes a new org named like the resto.
5. `laudro init my-site --resto <id>`. This makes a Next.js project with plain pages and a site secret in `.env.local`.
6. Work in `my-site`. Build the design. Run `laudro doctor` to check the setup (see below).
7. To see the requests your site sent, run `laudro requests list --resto <id>` (demo only), or sign in to the staff console with the same account (the quick start on the developer site gives its address). To see the site update, run `laudro demo flip --resto <id>` in the site folder and reload the menu page (demo only).
8. Go-live stays in the Laudro developer site. Until go-live, robots blocks every crawler and pages carry `noindex`; this is expected and lifts by itself at go-live.

## Packages

| You build                      | Use                                                                                                            |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------- |
| A Next.js site (recommended)   | `@laudrohq/sdk/next` for calls, `@laudrohq/site-kit` for logic, `@laudrohq/site-kit/server` for route handlers |
| Server code in another runtime | `@laudrohq/sdk/core` (no Next, no `server-only`)                                                               |
| Browser form code              | `@laudrohq/site-kit/client` hooks, `@laudrohq/sdk/forms`                                                       |
| Raw HTTP                       | `GET /v1/openapi.json`                                                                                         |

Create one client on the server: `createClient({ apiUrl, secret })` with `LAUDRO_API_URL` and `LAUDRO_SITE_SECRET`. The type is `LaudroClient`, errors are `LaudroApiError`, the form hook is `useLaudroForm`. The `Rb*` names and `useRbForm` are deprecated aliases.

All pages are one list, `PAGES` in `src/lib/routes.ts`: key, one slug for every language, optional nav label per language, folder and nav flag. To add a fixed page: 1) add its entry to `PAGES` (`RouteKey` follows from it), then restart `next dev` (see step 5), or the page fails with `Unknown page key`; 2) add the page file `src/app/[lang]/<internal>/page.tsx`, using `hrefs(key)` for the `SiteNav` `alt` and for `pageMeta`; 3) add its texts to `T` in `src/lib/lang.ts`, for each language you serve (a language with no table gets English); 4) add a data helper to `src/lib/data.ts` if the page needs data; 5) restart `next dev` after a `PAGES` or `lang.ts` edit. The URLs, the nav and the sitemap follow. An entry without `internal` is a CMS page (served by the `[...slug]` route; the default maps `meist` to `/about`, and `/<code>/about` for another language). The `seo.title` of a CMS page is the full `<title>`: use it as is (the template does). Without it, the page title gets the site name added.

The template `OpeningHours.tsx` already shows every hours kind and the special and closed days of the next `HOURS_DAYS` days (30). Do not build a special-days list: restyle or change that component. `heading={false}` hides its `h2`. The template sitemap lists every page of `PAGES`, fixed and CMS. A CMS page with no entry in `PAGES` is not in it (the API has no list of CMS pages yet). To add one, add its paths to the `routes` passed to `buildSitemap` in `src/app/sitemap.ts`.

Languages: a new resto is English only. `laudro resto create --demo --lang <code>` starts a demo in another language. The default language changes only in a demo (`laudro lang default <code>`). Add and remove languages with `laudro lang add|remove|list|default|pull`. The kit has checked word packs for `en` and `et`. A language without a pack gets `src/messages/<code>.json` (`laudro/messages/<code>.json` for a site without site-kit) with English words: you must write the real words. A site file overrides the pack key by key. See [Languages and fallback](references/languages.md).

To add a language to the template site: run `laudro lang add <code>`, and add the page texts of the template to `T` in `src/lib/lang.ts` (a language with no table gets English). Add nav labels to `PAGES` if you want them. The language switcher, sitemap and hreflang show only served languages: a pack, or a `src/messages/<code>.json` file (`enabledLangs`).

## References

- [Booking requests](references/booking-requests.md): a request is not a booking; the site never says "confirmed".
- [Instant reservations](references/instant-reservations.md): a confirmed table, only where the owner turned it on; one idempotency key; fall back to the request form.
- [Opening hours](references/opening-hours.md): time zone, overnight ranges, special days, "open now".
- [Languages and fallback](references/languages.md): `lang`, `lang_fallback`.
- [Lunch](references/lunch.md): day and week reads, empty days.
- [Menus and allergens](references/menus-and-allergens.md): show only the allergens the API returns.
- [Webhooks and cache](references/webhooks-and-cache.md): cache tags, `content.updated`, preview.
- Site-kit reference: every export of `@laudrohq/site-kit`, `/server` and `/client` with its signature, at `<developers site>/docs/site-kit.md`. Check it before you write a helper of your own.
- [The laudro CLI](references/cli.md): commands, exit codes, `--json` errors, env vars, doctor checks.
- [Common mistakes](references/common-mistakes.md): a table of the usual errors.

## Never

- Never expose the site secret to the browser. No `NEXT_PUBLIC_` variable, no client component import.
- Never call the Laudro API from the browser. Post to the site's own `/api/*` route.
- Never show a booking request as confirmed. Only an instant reservation the API answered `confirmed` is.
- Never resubmit an instant reservation with a new `Idempotency-Key` after an unknown outcome.
- Never show allergens the API did not send.
- Never skip the webhook signature check.
- Never hard-code restaurant text, prices or hours.
- Never use a field that is not in the SDK types or `GET /v1/openapi.json`.

## Verify with laudro doctor

Run `laudro doctor` in the site folder (add `--json` for an agent; `--production` before go-live). It checks the env, the site secret against the API, the restaurant status and the SDK version. Exit code 0 means no check failed; 1 means at least one did. Then run the site's own checks: `pnpm typecheck`, `pnpm test` and `pnpm build`. A demo resto sends no messages to guests (Laudro records them as "would send"), so a request you post shows up in the console inbox and in `laudro requests list` (demo only).
