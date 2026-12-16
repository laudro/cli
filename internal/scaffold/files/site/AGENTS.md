# AGENTS.md

This is a Laudro restaurant site. It is a Next.js App Router site. Staff edit all restaurant data in the Laudro console. This site only reads that data and sends guest forms (booking requests, event requests, contact).

The pages are plain on purpose. They are semantic HTML with no CSS. They show all the data the API sends. The design is yours. Add any CSS, components and layout you want.

## Start here

1. Read the Laudro skill first: `.claude/skills/laudro/SKILL.md`. It is also at `.agents/skills/laudro/SKILL.md`. `laudro init` writes it there. If it is missing (a site made from the GitHub template), copy the npm package `@laudrohq/skill` there, or run `laudro init` once.
2. `laudro init` writes `.env.local` with the key of this site. Keep that file. Never copy `.env.example` over it. Never use a key from another site. Only if there is no `.env.local`: copy `.env.example` to `.env.local` and fill in the values. Use `REPLACE_ME` for secrets you do not have yet.
3. Start the site with `pnpm dev`. It runs on port 3210. On another port, change `SITE_URL` in `.env.local` too. `laudro webhook send` posts to `SITE_URL` + `/api/laudro-webhook` when `SITE_URL` is a local address. Else it posts to `http://localhost:3210/api/laudro-webhook`. Use `--url` for another address.
4. Run `laudro doctor` in this folder. It checks the env, the site secret and the API. If the key check fails, stop and tell the person. Do not change the key yourself. The owner makes a new key with `laudro site create --resto <id>` or in the console.

## Where things are

- `src/lib/`: the data layer. `laudro.ts` is the one Laudro client. `data.ts` has the cached reads. `routes.ts` has `PAGES`, the one list of pages; the URLs, nav and sitemap follow it. `paused.ts` handles a paused restaurant. To add a fixed page, see "Add a fixed page" below.
- `src/app/api/`: the site's own server routes. The browser posts forms here. These routes call Laudro with the secret.
  - `booking`, `event-request`, `contact`: form handlers.
  - `reservations`, `reservations/availability`: instant booking (see "Instant booking" below).
  - `guest-booking/cancel`, `guest-booking/change`: the guest manage link (the page is `/{lang}/booking/{token}`; `laudro init` sets that path as the site's guest booking page path, which `laudro site manage-path <path>` changes and the developer site shows; page file `src/app/[lang]/booking/[token]/page.tsx`). The token is a credential: keep the page `noindex`, keep `Referrer-Policy: no-referrer` in `next.config.ts`, load no third-party script there, and never log or echo the token.
  - `form-token`: signs the anti-spam form token.
  - `revalidate`, `laudro-webhook`: content webhooks.
  - `laudro-preview`: draft preview.
  - `track`: page view counts.
- `src/app/[lang]/`: pages. The site's `default_lang` is at `/`; every other served language is under `/<code>/`.
  - `lunch/page.tsx`: the lunch of a week. It reads `?week=`, so it is `force-dynamic`. A 400 from the API becomes `notFound()`. On a weekend it shows next week.
  - Add a language: turn it on in the restaurant's `site.languages` (`laudro lang add <code>`). The kit has packs for some languages. For any other, or to change a word, put the words in `src/messages/<code>.json`. A language without a pack or file is not served and the build warns. The switcher, sitemap and hreflang list only served languages. See `.claude/skills/laudro/references/languages.md`.
- `src/components/`: plain components. The forms are client components. `OpeningHours.tsx` already shows every hours kind the location has (open, kitchen, booking, lunch) and the special and closed days of the next `HOURS_DAYS` days (30, set in `src/lib/data.ts`). You do not need to build a special-days list: restyle or change this component. `<OpeningHours heading={false} ... />` hides its own `h2` when the page shows its own heading.
- `src/app/robots.ts`, `sitemap.ts`, `llms.txt/`: SEO files.
  - Until the resto is live, robots blocks every crawler and the pages have `noindex`. This lifts by itself at go-live (within 10 minutes, or at once after a webhook). Do not change `robots.ts` to fix it.
  - These three are built at `next build` and read the API then. When the API does not answer, they keep the fallback until their revalidate runs out. The fallback: robots blocks crawlers, the sitemap lists the fixed pages, `llms.txt` answers 503.
  - The sitemap lists every page of `PAGES` (fixed pages and CMS pages that have an entry). `/llms.txt` lists them too.
  - A CMS page's `seo.title` is the full `<title>`; the site uses it as is. Without it, the page title gets the site name added.
  - A CMS page with no entry in `PAGES` is not in the sitemap, because the API has no list of CMS pages yet. Add it by hand to the `routes` list that `src/app/sitemap.ts` passes to `buildSitemap`, for example `{ paths: { et: "/gallery", en: "/en/gallery" } }` (`localePath` is from `@laudrohq/site-kit`).

## Instant booking

The owner turns instant booking on per location in the Laudro console. Nothing is set in the site. `src/app/[lang]/book/page.tsx` checks `instantFor(location)` (or the site, when the location says nothing): when it is true the page shows `src/components/InstantBookingForm.tsx` and the guest gets a confirmed table at once, with the confirmation by email. Otherwise it shows the request form as before.

- Email is required for an instant booking (the confirmation and the manage link go there). Phone is optional.
- The form posts to `/api/reservations` with one `Idempotency-Key` per form open, the same on every retry, so a retry never books twice. Keep that: do not generate a new key on a retry.
- A taken time shows nearby times as buttons and keeps the input. A party over the instant maximum, or instant booking being off, shows the request form with a message. An unknown outcome tells the guest to check the email or call; it is never shown as booked.
- Upgrade an older site: copy the two routes (`src/app/api/reservations/route.ts`, `src/app/api/reservations/availability/route.ts`), `src/components/InstantBookingForm.tsx`, the three new texts in `src/lib/lang.ts` and the `/book` page change; use `@laudrohq/sdk` 0.11 and `@laudrohq/site-kit` 0.13 or later.
- Roll back: the owner switches the location back to request in the console. The site falls back by itself to the request form; no deploy is needed.
- The site secret stays on the server: the browser calls only these two routes.

## Add a fixed page

1. Add its entry to `PAGES` in `src/lib/routes.ts`: key, slug, label (`et` and `en`; other languages show the English one), `internal` folder, `nav`. `RouteKey` follows. Then restart `next dev` (see step 5).
2. Add `src/app/[lang]/<internal>/page.tsx`. Use `<SiteNav lang={lang} alt={hrefs(key, site)} />` and `generateMetadata` with `pageMeta(lang, hrefs(key, site), ...)`, like `menu/page.tsx`.
3. Add its texts to `T` in `src/lib/lang.ts` (`et` and `en`; other languages use the English texts).
4. If the page needs data, add a read helper in `src/lib/data.ts`.
5. Restart `next dev` after you edit `PAGES` (or `lang.ts`). Without it the page fails with `Unknown page key`. The dev server can keep old copies of `routes.ts` and `lang.ts`.

## Rules

- The site secret stays on the server. Never import `src/lib/laudro.ts` into a client component. Never put a secret in a `NEXT_PUBLIC_` variable.
- The browser never calls the Laudro API. It calls `src/app/api/*`.
- Do not change the webhook signature checks.
- A booking from the request form is a request, not a confirmed reservation. The text must say so. Only the instant form (`InstantBookingForm`) may say a table is booked, and only after the API confirmed it.
- Show only the allergens the API sends.
- Read every restaurant text, price and opening hour from the API. Do not hard-code them.
- Use the location `timezone` for hours and "open now".
- Keep the honeypot field hidden in the forms. It hides with the `hidden` attribute. If your CSS sets `display` on `p` or on form rows, also add `[hidden] { display: none !important; }`.
- Pages are ISR.
  - `revalidate` is set in `src/app/[lang]/layout.tsx`. Keep `revalidate` in `src/lib/laudro.ts` equal.
  - A page can be one render old on the first visit (stale-while-revalidate). Compute anything that depends on today's date (open now, today's hours, bookable days) in the browser: see `LiveOpenStatus.tsx` and `TodayHours.tsx`.
  - `generateStaticParams` returns `[]`, so the `[lang]` pages render on the first request. The `next build` table shows no revalidate time for them.
  - `/[lang]/lunch` is `force-dynamic` and the table still marks it ●. It renders on every request.
  - To check the cache, run `next start` and read the `x-nextjs-cache` header (`HIT` or `MISS`).
  - A page that reads `searchParams` must export `dynamic = "force-dynamic"`, or `next build` fails with DYNAMIC_SERVER_USAGE.
  - A query value the API refuses (`LaudroApiError` with status 400) must become `notFound()`, not a 500.

## Check your work

- `pnpm lint` (ESLint 10. The Next ESLint plugins do not list ESLint 10 as a peer yet. `pnpm-workspace.yaml` allows it, so the install shows no peer warnings.)
- `pnpm typecheck`
- `pnpm test`
  - `test/pages.test.tsx` checks the texts, status codes and heading levels that each starter page shows. It does not check attributes or classes, so you can add `id` or `className` freely.
  - Update it when you change what a page shows.
  - The `home hours today` describe (it includes the `home special days` test) covers the hours and the special days on the home page. Move or change it when the hours move off the home page.
- `pnpm build`

All of them must pass before the work is done.
