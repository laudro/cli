---
description: How to read and show opening hours, special days and the open-now state.
---

# Opening hours

Read hours from `hours({ from, to })`. Do not hard-code them and do not work them out from the weekly rows.

## What the API returns

- `locations[].timezone` is the restaurant's IANA time zone. Every date and time is in that zone, not the visitor's.
- Each `days[]` entry has `date`, `weekday` (ISO, 1 = Monday), `holiday` (a name or `null`) and four kinds: `open`, `kitchen`, `booking`, `lunch`. Each kind is a `KindHours` or `null`. `null` means the location has no hours of that kind at all; it is not the same as closed.
- `KindHours` is `{ closed, intervals, special, note }`. `special: true` means a special-day row decided that date and replaced the weekly rows. Show the `note` next to it.
- An interval is `{ opens, closes, opens_at, closes_at }`. `opens` and `closes` are local `HH:MM`. `opens_at` and `closes_at` are ISO date-times with the UTC offset for that date.
- Overnight: when `closes` is earlier than `opens`, the interval ends after midnight and `closes_at` is on the next day. It still belongs to the day it opened.
- One request covers at most 62 days (`HOURS_MAX_DAYS`).

## Open now

The API does not answer "open now?". Fetch from yesterday, so an interval that started yesterday and runs past midnight is in the data, then ask:

```ts
import { addDays, isoDateIn } from "@laudrohq/site-kit";
import { openNow } from "@laudrohq/sdk/next";

const site = await laudro.site();
const today = isoDateIn(site.timezone);
const res = await laudro.hours({ from: addDays(today, -1), to: addDays(today, 13) });
const status = openNow(res.locations[0]!); // { open, closes_at, next_opens_at }
```

`openNow(hours, now, kind)` takes a kind: `open` (default), `kitchen`, `booking` or `lunch`. The site kit has the same rule as `openStatus` (it also runs in client components), `describeOpenStatus` for the text, and `hoursRange` for the date range of a page.

## Showing the week

- `weeklyPattern`, `groupWeekly` and `groupWeeklyDetailed` turn days into "Mon-Fri 09:00-22:00" lines.
- `specialDays`, `specialDaysFrom` and `splitSpecialDays` list the special days. Show closed special days and holidays; a visitor looks for them.
- `upcomingDays` and `dayRowView` make the "next days" rows.
- JSON-LD: `openingHoursSpecification` and `restaurantJsonLd`.

## Do not

- Do not compare times in the visitor's time zone.
- Do not drop the `note` of a special day.
- Do not treat a `null` kind as closed, or an empty `intervals` as "no data".
