---
description: The mistakes agents make most often when they build a Laudro site, and the fix for each.
---

# Common mistakes

Laudro gives the data and the behaviour. You own the design: layout, CSS, components and wording of the interface. These rules are about data only.

| Mistake                                                                             | Do this instead                                                                                                                                   |
| ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| Saying "confirmed" or "booked" after a booking form                                 | Say "request sent". See `booking-requests.md`.                                                                                                    |
| Showing allergens the API did not send, or "allergen-free"                          | Show only `allergens` from the API. See `menus-and-allergens.md`.                                                                                 |
| `NEXT_PUBLIC_LAUDRO_SITE_SECRET` or the secret in a client component                | Keep the secret on the server. `laudro doctor` fails on this.                                                                                     |
| Calling the Laudro API from the browser                                             | Post to your own `/api/*` route. There is no CORS on purpose.                                                                                     |
| Hard-coding restaurant text, prices or hours                                        | Read them from the API.                                                                                                                           |
| Computing "open now" in the visitor's zone                                          | Use the location `timezone` and `openNow`. See `opening-hours.md`.                                                                                |
| Fetching hours from today only                                                      | Start from yesterday, so an overnight interval is included.                                                                                       |
| Treating a `null` hours kind as "closed"                                            | `null` means the location has no hours of that kind.                                                                                              |
| Hiding an item with `lang_fallback: true`                                           | Show it. See `languages.md`.                                                                                                                      |
| Printing `0` or `NaN` for a `null` price                                            | Show nothing for a `null` price.                                                                                                                  |
| Removing a sold-out item                                                            | Show it as sold out (`sold_out`, `sold_out_until`).                                                                                               |
| Skipping the webhook signature check                                                | Use `createRevalidateHandler` or `verifyWebhook`. See `webhooks-and-cache.md`.                                                                    |
| Using a new `Idempotency-Key` on a retry                                            | The SDK reuses one key per call.                                                                                                                  |
| Using the form answer to detect spam                                                | A spam post still gets a normal success answer.                                                                                                   |
| Expecting an error when a form is dropped                                           | A live site drops silently, by design. On a demo site the answer has the header `laudro-debug: dropped=<reason>` and the server logs one warning. |
| Removing the hidden `hp` field                                                      | Keep it, empty and hidden.                                                                                                                        |
| Renaming `rb-signature`, `rb:*` tags, `rb-preview-token` or the `rb_preview` cookie | Laudro still uses these older names on the wire. Keep them. Site-kit sets `laudro_preview` and also reads `rb_preview`.                           |
| Using a field that is not in the contract                                           | Read `GET /v1/openapi.json` or the types of `@laudrohq/sdk`. Do not guess field names.                                                            |
| Not serving a paused restaurant                                                     | Every route but `GET /v1/site` answers 403 while paused. Read `site().status` and show a closed page with `reopen_on`.                            |
| Not setting `noindex` on a demo site                                                | `site().status === "demo"` must not be indexed.                                                                                                   |
| Copying `.env.example` over `.env.local`, or using the key of another site          | Keep the `.env.local` that `laudro init` wrote. If `laudro doctor` fails on the key, stop and tell the person.                                    |
