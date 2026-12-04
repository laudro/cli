"use client";
import type { HoursKind, LocationHours } from "@laudrohq/sdk/core";
import { describeOpenStatus, openStatus, type SiteLang } from "@laudrohq/site-kit";
import { useEffect, useState } from "react";

export interface LiveOpenStatusProps {
  hours: Pick<LocationHours, "days" | "timezone">;
  lang: SiteLang;
  kind?: HoursKind;
}

function compute({ hours, lang, kind }: LiveOpenStatusProps) {
  const now = new Date();
  const s = openStatus(hours, now, kind);
  return { open: s.open, text: describeOpenStatus(s, lang, hours.timezone, now) };
}

/**
 * "Open until 22:00", computed in the browser and refreshed every minute. The page is cached
 * (the layout revalidates every 10 minutes), so a server-rendered open/closed state goes stale.
 */
export function LiveOpenStatus(props: LiveOpenStatusProps) {
  const [state, setState] = useState(() => compute(props));
  const { hours, lang, kind } = props;
  useEffect(() => {
    const tick = () => setState(compute({ hours, lang, ...(kind ? { kind } : {}) }));
    const first = setTimeout(tick, 0);
    const id = setInterval(tick, 60_000);
    return () => {
      clearTimeout(first);
      clearInterval(id);
    };
  }, [hours, lang, kind]);
  return (
    <p data-open={state.open ? "true" : "false"} suppressHydrationWarning>
      {state.text}
    </p>
  );
}
