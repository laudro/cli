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

The API does not answer "open now?". Work it out in the browser, never on the server: a cached page keeps an old "open" or "closed" for minutes. Fetch from yesterday, so an interval that started yesterday and runs past midnight is in the data.

The page fetches the hours (`hoursRange` gives the range) and passes them to a client component:

```tsx
import { hoursRange } from "@laudrohq/site-kit";
import { OpenBadge } from "@/components/OpenBadge";

export default async function Home() {
  const site = await laudro.site();
  const res = await laudro.hours(hoursRange(site.timezone));
  const loc = res.locations[0];
  return (
    <header>{loc ? <OpenBadge hours={loc} timeZone={loc.timezone} lang={lang} /> : null}</header>
  );
}
```

The component asks `openStatus` with the visitor's clock and the restaurant's time zone, and checks again every minute:

```tsx
"use client";
import { useEffect, useState } from "react";
import type { LocationHours } from "@laudrohq/contracts";
import { describeOpenStatus, openStatus, type SiteLang } from "@laudrohq/site-kit";

type Props = { hours: Pick<LocationHours, "days">; timeZone: string; lang: SiteLang };

export function OpenBadge({ hours, timeZone, lang }: Props) {
  const [now, setNow] = useState<Date | null>(null);
  useEffect(() => {
    setNow(new Date());
    const id = setInterval(() => setNow(new Date()), 60_000);
    return () => clearInterval(id);
  }, []);
  if (!now) return null; // no guess on the server
  return <span>{describeOpenStatus(openStatus(hours, now), lang, timeZone, now)}</span>;
}
```

`openStatus(hours, now, kind)` returns `{ open, closes_at, next_opens_at }` and takes a kind: `open` (default), `kitchen`, `booking` or `lunch`. `describeOpenStatus` makes the text ("Open until 22:00", "Opens tomorrow at 09:00"). The SDK has the same rule as `openNow` in `@laudrohq/sdk/next`, for server code only, such as a check in an API route.

## Showing the week

- `weeklyPattern`, `groupWeekly` and `groupWeeklyDetailed` turn days into "Mon-Fri 09:00-22:00" lines.
- `specialDays`, `specialDaysFrom` and `splitSpecialDays` list the special days. Show closed special days and holidays; a visitor looks for them.
- `upcomingDays` and `dayRowView` make the "next days" rows.
- JSON-LD: `openingHoursSpecification` and `restaurantJsonLd`.

## Do not

- Do not compare times in the visitor's time zone.
- Do not drop the `note` of a special day.
- Do not treat a `null` kind as closed, or an empty `intervals` as "no data".
