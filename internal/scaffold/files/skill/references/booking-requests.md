---
description: How to read the booking mode, list booking times and post booking, event and contact requests from a site.
---

# Booking requests

A booking form sends a request. It does not make a reservation. Staff confirm later. For a table confirmed at once, see [Instant reservations](instant-reservations.md); use it only where `instantFor` is true, and keep this form as the fallback.

## Rules

- `bookingRequests.create` answers `{ id, status: "new" }` (`RequestCreated`). The status is the literal `"new"`.
- The site never says "confirmed", "booked" or "your table is reserved". Say "request sent" and "we will confirm". Show `confirm_text` from `GET /v1/booking` after a send; it is the text the restaurant chose.
- Read `booking()` first. `mode` is one of `provider`, `request`, `both`, `phone_only` (or `null` when booking is not set up).
  - `request`: show the form.
  - `provider`: link to `provider_url`. Never embed a widget.
  - `both`: show the link and the form.
  - `phone_only`: show `phone`, no form. `telHref(phone)` builds the `tel:` link only. Show `site.phone` as staff wrote it, or format it in the site.
  - `null`: no booking is set up; show the contact details.
- Respect `min_party`, `max_party`, `min_lead_minutes` and `max_days_ahead`. The site kit has `partyLimits`, `clampParty`, `bookingDays` and `bookingSlots`; use `booking_hours` for the slots.
- For the time select, call `booking.times({ date, location_id?, party_size?, lang? })`. `note` comes in `lang`, like the hours notes. Always pass `lang`. Without it, the notes and labels are in Estonian (`et`). The end of the booking hours is a valid start time (booking hours 11:00 to 20:00 allow 20:00). With no booking hours, the opening hours decide and the closing time is not valid.
- A date or time outside the booking hours is a `422` with field errors. A location that takes no requests is `409`. Map field errors to the form fields with `LaudroApiError.fieldErrors`. Show each `errors[].message` next to its field. `detail` is for the whole form: it names the fields when more than one fails, and can say more (for `invalid_phone` it gives the phone format). Each `errors[]` entry has `path`, `code`, a plain English `message` (`Required`, `Must be at least 1`) and `minimum` or `maximum` for a size error. For your own texts, map `code`, not `message`. Format codes are zod codes (`too_small`, `too_big`, `invalid_type`, `invalid_format`). The stable field codes are `closed`, `outside_hours`, `past`, `too_far`, `too_soon`, `out_of_range`, `off_grid` (the time is between two booking-time steps), `invalid_date` and `invalid_phone` (the phone is too short or not valid).
- Format errors (phone, email, a missing or bad field) come together in one `422`. The booking rules are checked only after the format is valid. The booking rules (`closed`, `outside_hours`, `too_soon`, `out_of_range` for party size, and so on) are checked one at a time. The API returns only the first rule that fails, so fix it and send again to see the next one.
- The API limits form posts to 5 a minute and 20 a day, per visitor IP, per site and per form. A 429 has `Retry-After` (seconds until the window ends); the SDK waits only up to 5 s, and `createFormHandler` passes the header on. Test with curl: wait a minute after 5 posts.
- The API checks that the time is inside the booking hours, after the lead time and on the time grid: a start time must be one of the `step_minutes` steps of `booking.times`, counted from midnight. A time between two steps, such as 18:07, gets a 422 with the code `off_grid` on `time`. Offer the times from `booking.times`, so the guest picks a real slot.

## Forms are always posted to your own route

The browser never calls the API and never holds the site secret. The route handler calls the server client.

```ts
import { createFormHandler } from "@laudrohq/site-kit/server";
import { createClient } from "@laudrohq/sdk/next";

const client = () =>
  process.env.LAUDRO_API_URL && process.env.LAUDRO_SITE_SECRET
    ? createClient({ apiUrl: process.env.LAUDRO_API_URL, secret: process.env.LAUDRO_SITE_SECRET })
    : null;

export const POST = createFormHandler({ client, kind: "booking" });
```

## Spam fields

- `hp` is a hidden honeypot. Keep it in the form, empty, and hidden from people. A filled `hp` is dropped. The API answers a dropped request with the same 200 and an id as a real request, and your route (`createFormHandler`) answers 201 with an id, also for a dropped request, so a bot cannot tell. On a demo site the 201 body also has `dropped` with the reason, and the route forwards the header `laudro-debug: dropped=<reason>`: check it in the browser network tab. The dev server log also shows the reason. A dropped post (for example a form token less than 4 s old) is answered before the booking rules run, so it never shows a rule error. Wait 4 s after `/api/form-token` before a test post. A 201 does not prove that the request was stored. To check, read the `laudro-debug` header (demo site) or run `laudro requests list`.
- `t` is the form token. Make it on the server with `signFormToken(secret)` and send it back with the form. The API drops a form sent less than 3 seconds or more than 2 hours after the token. The site kit route `createFormTokenHandler` makes it; the hook `useFormToken` from `@laudrohq/site-kit/client` fetches it.
- `turnstile_token` is needed only when the site has Turnstile on.
- A write sends an `Idempotency-Key` automatically, so a retry does not create a second request. Do not make a new key for a retry. Each new send makes a new request, and staff see each one: the same booking sent twice is two requests. The form in the `laudro init` template disables its button while it sends.

## Wire format

The site's own route takes JSON. Send `content-type: application/json`; a form-encoded body gets `415 Send JSON`. The body fields (`BookingRequestCreate`):

- `location_id` (uuid, optional), `date` (`YYYY-MM-DD`), `time` (`HH:MM`), `party_size` (1 to 500), `name`, `phone`.
- `email`, `note` (optional), `lang` (`et` or `en`, default `et`).
- `hp`: the honeypot, empty. The HTML input is named `website`; `useLaudroForm` sends it as `hp`.
- `t`: the form token. `turnstile_token`: only when Turnstile is on.

The form token route of the site (`createFormTokenHandler`, the `/api/form-token` route) answers `{"t":"<token>"}`. Get the token, wait at least 4 seconds, then post. The API drops a form sent less than 3 seconds after the token, and the site kit waits 3.5 seconds, so 4 seconds is safe.

```bash
TOK=$(curl -s http://localhost:3210/api/form-token | jq -r .t)
sleep 4
curl -i -X POST http://localhost:3210/api/booking \
  -H "content-type: application/json" \
  -d '{"date":"2026-12-05","time":"18:00","party_size":2,"name":"Test","phone":"+372 5555 0000","lang":"en","hp":"","t":"'"$TOK"'"}'
```

## Test phone number

The API checks that the phone number is valid. A number without a country code is read as an Estonian (+372) number. `+372 5555 0000` (a made-up test number) passes. A demo resto sends no messages to guests, so nothing is sent to it. The demo restaurant's own phone `+37200000000` is an obvious fake on purpose and fails the API phone check, so tests should use `+372 5555 0000`.

## Client checks

`@laudrohq/sdk/forms` has `BookingRequestCreate` (zod) for checks in the browser and `submitForm` to post to your own route.
