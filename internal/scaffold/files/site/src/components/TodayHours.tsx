"use client";
import type { LocationHours } from "@laudrohq/sdk/core";
import { dayRowView, isoDateIn, type SiteLang } from "@laudrohq/site-kit";
import { useEffect, useState } from "react";
import { textsFor } from "@/lib/lang";

type TodayHoursInput = Pick<LocationHours, "days" | "timezone">;

/** "Today: 10:00–22:00" for the date `now` has in the location time zone; null without a row. */
export function todayLine(hours: TodayHoursInput, lang: SiteLang, now: Date): string | null {
  const today = isoDateIn(hours.timezone, now);
  const day = hours.days.find((d) => d.date === today);
  if (!day) return null;
  const row = dayRowView(day, "open", lang, today);
  return `${textsFor(lang).hoursToday}: ${row.label}${row.note !== null ? ` (${row.note})` : ""}`;
}

/**
 * Today's opening hours, picked in the browser. The page is ISR (stale-while-revalidate), so the
 * server HTML can still be from yesterday. `serverNow` is the render time: the first client render
 * equals the server HTML, then the real date takes over, refreshed every minute.
 */
export function TodayHours({
  hours,
  lang,
  serverNow,
}: {
  hours: TodayHoursInput;
  lang: SiteLang;
  serverNow: string;
}) {
  const [line, setLine] = useState(() => todayLine(hours, lang, new Date(serverNow)));
  useEffect(() => {
    const tick = () => setLine(todayLine(hours, lang, new Date()));
    const first = setTimeout(tick, 0);
    const id = setInterval(tick, 60_000);
    return () => {
      clearTimeout(first);
      clearInterval(id);
    };
  }, [hours, lang]);
  return line ? <p suppressHydrationWarning>{line}</p> : null;
}
