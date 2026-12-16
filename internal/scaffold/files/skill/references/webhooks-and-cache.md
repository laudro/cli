---
description: How a site caches Laudro data and refreshes it with a signed webhook route.
---

# Webhooks and cache

## Cache

- The SDK `/next` client tags every read with Next.js cache tags and revalidates it after `DEFAULT_REVALIDATE_SECONDS` (3600). The tags are in `CACHE_TAGS`: `laudro:site`, `laudro:menus`, `laudro:lunch`, `laudro:hours`, `laudro:packages`, `laudro:booking` and `CACHE_TAGS.page(key)` (`laudro:pages:<key>`).
- Without a webhook a site catches up when its `revalidate` runs out: one hour by the SDK default, 10 minutes in the template: it sets 600 on the page (`revalidate = 600` in `src/app/[lang]/layout.tsx`) and on the client reads (`revalidate: 600` in `src/lib/laudro.ts`).
- Next sends `Cache-Control: s-maxage=600, stale-while-revalidate=31535400` on a cached page. A CDN in front of the site can then serve old data for about a year when a webhook does not reach the site. With a CDN, set `expireTime` in `next.config` (for example 3600), or purge the CDN in the webhook route.
- A page is re-rendered at most every `revalidate` seconds, but the first visit after that still gets the old page while the new one renders (stale-while-revalidate). Anything that depends on today's date (open now, today's hours, bookable days) must be computed in the browser, in the location time zone. See `LiveOpenStatus.tsx` (open now) and `TodayHours.tsx` (today's hours) in `src/components/` of the `laudro init` template.
- Next.js pages that use these reads are ISR. A page that reads `searchParams` must export `dynamic = "force-dynamic"`, or `next build` fails with DYNAMIC_SERVER_USAGE. A query value the API refuses (`LaudroApiError` with status 400) should become `notFound()`, not a 500.
- Preview mode (Draft Mode) shows drafts and skips the cache. The routes are `createPreviewHandler` and `createPreviewExitHandler`, and `getPreviewAwareClient(base)` returns the preview client while Draft Mode is on. All are in `@laudrohq/site-kit/server`.

Site-kit sets the preview cookie `laudro_preview`. It still reads the old cookie `rb_preview` and clears both. The SDK sends the old header `rb-preview-token`, and the API accepts it next to `laudro-preview-token`. Do not rename them.

## The content.updated webhook

- Laudro posts `content.updated` to the site's webhook URL when staff change content. Updates are debounced by 10 seconds.
- The body (`WebhookPayload`) is `{"id":"evt_…","event":"content.updated","site_id":"<uuid>","tags":["rb:menus",…],"at":"<ISO time>"}`.
- The header is `laudro-signature: t=<unix seconds>,v1=<hex>`. The hex is the HMAC-SHA256 of `<t>.<raw body>` with the webhook secret as the key. 300 seconds of clock difference is allowed (`WEBHOOK_TOLERANCE_SECONDS`).
- The tags on the wire are `rb:*` (Laudro rewrites `laudro:x` to `rb:x`), while the SDK tags with `laudro:*`. `expandCacheTags(tags)` returns both. Revalidate every result.
- Laudro also sends the same signature in the older header `rb-signature`, and site-kit reads both. Keep the `rb:*` tag names as they are.
- Answer 2xx. Any other answer is retried later.
- The real webhook secret is the site's signing secret. Make it in the developer site: open the restaurant, then Sites, then Create secret (Replace secret if one is set). Put it in the site env as `LAUDRO_WEBHOOK_SECRET`. Without a secret, no webhook is sent.
- `laudro init` writes a local test value (`local-...`) to `LAUDRO_WEBHOOK_SECRET` in `.env.local`. Locally any value works, because `laudro webhook send` signs with the same value. `laudro doctor --production` fails on a `local-` value.

Use the ready route. It checks the signature, the site id and the payload:

```ts
import { createRevalidateHandler } from "@laudrohq/site-kit/server";

export const dynamic = "force-dynamic";
export const POST = createRevalidateHandler({
  secret: process.env.LAUDRO_WEBHOOK_SECRET,
  siteId: process.env.LAUDRO_SITE_ID,
});
```

If you write your own, call `verifyWebhook(req, secret)` first and act only on `res.body` when `res.ok` is true:

```ts
import { expandCacheTags, verifyWebhook } from "@laudrohq/sdk/next";
```

Never skip the signature check. Never log the body.

Test the route on your machine: `laudro webhook send` signs a `content.updated` with `LAUDRO_WEBHOOK_SECRET` and posts it to the local site. A value in the shell wins over `.env.local`; `laudro doctor` warns when they differ. See `cli.md`. Page tags are per page, so test a CMS page with `--tags rb:pages:<key>`, for example `rb:pages:meist`. The tag uses the page key (in the `laudro init` template, the Estonian slug `meist`), not the `/en` slug. The template route (`createRevalidateHandler`) answers 200 with `{ revalidated, id }`, the list of revalidated tags.

To see real data change, run `laudro demo flip --resto <id>` (demo only): it flips one dish and sends `rb:menus`.
