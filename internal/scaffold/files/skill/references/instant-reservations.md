---
description: When a guest can book a table at once, how to build it with the site kit, and what to do when a time is taken or the outcome is unknown.
---

# Instant reservations

An instant reservation is a table that is confirmed at once, with no staff step. A booking request is not (see [Booking requests](booking-requests.md)). A request form never promises a table. An instant form may say "confirmed", but only after the API answered `confirmed`.

## When

- The owner turns instant booking on for each location in the Laudro console. The site configures nothing.
- Instant only when `instantFor(location, partySize)` is true (from `@laudrohq/site-kit`). It reads `reservations` of `site()` or of a location of `booking()`: `instant` must be true and the party must fit `max_party` (`null` means no limit). A site with no `reservations` is request-only.
- In every other case keep the request form. Build both forms: the instant form can fall back to the request form.

## Build

Use the site kit. Do not write your own route, retry or key logic.

```ts
// src/app/api/reservation/route.ts
import { createReservationHandler } from "@laudrohq/site-kit/server";
import { getLaudro } from "@/lib/laudro";

export const POST = createReservationHandler({ client: getLaudro });
```

```ts
// src/app/api/reservation-availability/route.ts
import { createReservationAvailabilityHandler } from "@laudrohq/site-kit/server";
import { getLaudro } from "@/lib/laudro";

export const GET = createReservationAvailabilityHandler({ client: getLaudro });
```

In a client component, `useInstantReservation({ action, tokenUrl, lang, timezone, build })` from `@laudrohq/site-kit/client` runs the form: `status`, `errors`, `message`, `reference`, `alternatives`, `fallback`, `onSubmit`. `timezone` is the `timezone` of the availability answer. Keep the hidden `website` honeypot and the form token (`tokenUrl`, `createFormTokenHandler`) like the request form. `reservationWords(lang)` gives the fixed words. See the site-kit reference for the signatures.

## Rules

- The secret stays on the server. The browser posts to your own `/api/*` route, never to the Laudro API.
- `email` is required for instant booking (the guest gets the confirmation there). `phone` is optional.
- One `Idempotency-Key` per booking attempt. Reuse the same key and body on every retry; the hook and the SDK do. Make a new key only for a new attempt with a changed form.
- Show "confirmed" and the `reference` only when the status is `confirmed`. Never from a click, a 2xx you did not read, or a retry.
- `slot_taken`: the time went meanwhile. Keep what the guest typed and show `alternatives` (up to 3 nearby free times) as choices.
- `too_large` (party over `max_party`) or `instant_unavailable` (instant booking is off or paused): show the request form instead. It is a request, so use the request words.
- Outcome unknown (network failure or a 5xx): the table may be booked. Never post again with a new key. The hook replays once with the same key; if it stays unknown (`status` is `retry`), tell the guest to check their email or call the restaurant, and offer the same request again (same key) only.
- `idempotency_mismatch`: the same key was used with another body. Start a new attempt with a new key.
- `availability` is advice only and never cached. `create` checks again.
- Read the policy text from the availability answer (`policy.cancellation_text`) and show it near the button.

## SDK on the server

Without site-kit (another runtime), call the SDK. Errors:

```ts
import {
  createClient,
  LaudroReservationError,
  LaudroReservationOutcomeUnknownError,
} from "@laudrohq/sdk/core";

const client = createClient({
  apiUrl: process.env.LAUDRO_API_URL!,
  secret: process.env.LAUDRO_SITE_SECRET!,
});

export async function book(body: Parameters<typeof client.reservations.create>[0], key: string) {
  try {
    const booking = await client.reservations.create(body, { idempotencyKey: key });
    return { kind: "confirmed", reference: booking.reference } as const;
  } catch (err) {
    if (err instanceof LaudroReservationError) {
      if (err.code === "slot_taken")
        return { kind: "slot_taken", alternatives: err.alternatives } as const;
      if (err.code === "idempotency_mismatch") return { kind: "new_attempt" } as const;
      return { kind: "request_form" } as const; // too_large, instant_unavailable
    }
    if (err instanceof LaudroReservationOutcomeUnknownError) return { kind: "unknown" } as const;
    throw err;
  }
}
```

## Check without booking

`laudro reservations check` shows which times a guest could book now (read-only: it books nothing and sends nothing). `laudro status` shows the booking mode of each location: `instant` or `request`.
