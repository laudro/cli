---
description: How to read and show the lunch offer, its days, prices and served times.
---

# Lunch

Read lunch from `lunch({ date, lang })` for one day or `lunch({ week, lang })` for a week (`YYYY-Www`, Monday to Sunday). Do not send both. The site kit has `isoWeek(date, timeZone)` (the ISO week of a day in the site zone) and `addIsoWeeks(week, n)` (move a week; `n` may be negative; throws on a bad week) to make the `week` value. `hasLunchFrom(lunch, today)` is true when a day of a week answer, on or after `today`, has an offer with an item. With neither, the API uses today in the restaurant's time zone.

- A day answer is `{ date, location_id, offer, next_date, lang }`. A week answer is `{ week, location_id, days, next_date, lang }`, and each day has `offer` or `null`.
- `offer` is `null` when there is no lunch that day. Show an empty state, and `next_date` (the next date with an offer) when it is set. The site kit has `lunchEmpty(lunch, lang)` for both lines.
- An offer has `set_price`, `served_from`, `served_to`, `note` and `items`. Each item has a `name`, `description`, `price`, `allergens`, `tags`, `sold_out` and `lang_fallback`. A `sold_out` item stays listed; show it as sold out today. Every price field can be `null`; show nothing for a `null` price.
- `lunchServed(offer, lang)` makes "served 11:00-14:00", or `null` unless both times are set.
- `hasLunchOffer(lunch)` is true only when the offer has at least one item.
- `status: "draft"` appears only in preview mode. A normal site never sees it.
- Lunch hours (when the lunch is served as a service) are the `lunch` kind in `hours()`. The lunch offer is separate data.
- "Today" is the restaurant's day. Get it from the site time zone with `isoDateIn(site.timezone)`, not from the visitor's clock. `lunchIsToday(date, today)` and `lunchDayLabel(date, lang)` help.
- Allergens on lunch items follow the same rule as menus: show only what the API sends. See `menus-and-allergens.md`.

```ts
import { hasLunchOffer, lunchEmpty, lunchServed } from "@laudrohq/site-kit";

const lunch = await laudro.lunch({ date, lang });
if (!hasLunchOffer(lunch)) {
  const empty = lunchEmpty(lunch, lang); // { message, next }
}
```

## Week page

A page that reads `?week=` from `searchParams` must be dynamic (ISR pages fail the build otherwise). A week the API refuses (status 400) is a 404, not a 500. `laudro.lunch({ week })` answers a `LunchWeekResponse`; without `week` it answers a `LunchDayResponse` (both exported from `@laudrohq/sdk`). The `laudro init` template already has this page in `src/app/[lang]/lunch/page.tsx` (`/louna` in et, `/lunch` in en); the sample below shows how it works. `getLunchWeek(lang, week)` in `src/lib/data.ts` makes the call.

```tsx
import { LaudroApiError } from "@laudrohq/sdk/next";
import { addIsoWeeks, hasLunchFrom, isoWeek, lunchEmpty } from "@laudrohq/site-kit";
import { notFound } from "next/navigation";
import { getLunchWeek, getSite, getToday } from "@/lib/data";
import { langOf } from "@/lib/site-langs";

export const dynamic = "force-dynamic";

export default async function LunchWeekPage({
  params,
  searchParams,
}: {
  params: Promise<{ lang: string }>;
  searchParams: Promise<{ week?: string }>;
}) {
  const lang = await langOf(params);
  const site = await getSite(lang);
  const today = await getToday(); // YYYY-MM-DD in the site time zone
  const requested = (await searchParams).week;
  let week = requested ?? isoWeek(new Date(), site.timezone);
  let lunch;
  try {
    lunch = await getLunchWeek(lang, week);
    // No ?week= and no lunch from today on (a weekend): show the next week.
    if (!requested && !hasLunchFrom(lunch, today)) {
      week = addIsoWeeks(week, 1);
      lunch = await getLunchWeek(lang, week);
    }
  } catch (e) {
    if (e instanceof LaudroApiError && e.status === 400) notFound();
    throw e;
  }
  const empty = lunch.days.some((day) => day.offer)
    ? null
    : lunchEmpty(lunch, lang, { week: true });
  return (
    <main>
      <a href={`?week=${addIsoWeeks(week, -1)}`}>Previous</a>
      <a href={`?week=${addIsoWeeks(week, 1)}`}>Next</a>
      {lunch.days.map((day) => (day.offer ? <section key={day.date}>...</section> : null))}
      {empty ? <p>{[empty.message, empty.next].filter(Boolean).join(" ")}</p> : null}
    </main>
  );
}
```

`addIsoWeeks` throws on a bad week string: call it after the API accepted the week.
