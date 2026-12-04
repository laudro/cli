"use client";
import { isoDateIn } from "@laudrohq/site-kit";
import { useEffect, useState } from "react";

/** True when `date` is the date `now` has in the time zone. */
export function pickLunch(date: string, timezone: string, now: Date): boolean {
  return isoDateIn(timezone, now) === date;
}

/**
 * The server-rendered lunch of `date`, shown only while that is today in the restaurant time zone.
 * The page is ISR (stale-while-revalidate), so the first visit of a new day can get yesterday's
 * HTML. The first client render equals the server HTML (or uses `now`), then the real date in the
 * browser takes over, refreshed every minute. A stale lunch is replaced by `fallback`.
 */
export function LunchIfToday({
  date,
  timezone,
  children,
  fallback,
  now,
}: {
  date: string;
  timezone: string;
  children: React.ReactNode;
  fallback: React.ReactNode;
  /** The clock of the first render. Default: trust the server HTML. */
  now?: Date;
}) {
  const [isToday, setIsToday] = useState(() => (now ? pickLunch(date, timezone, now) : true));
  useEffect(() => {
    const tick = () => setIsToday(pickLunch(date, timezone, new Date()));
    const first = setTimeout(tick, 0);
    const id = setInterval(tick, 60_000);
    return () => {
      clearTimeout(first);
      clearInterval(id);
    };
  }, [date, timezone]);
  return <div suppressHydrationWarning>{isToday ? children : fallback}</div>;
}
