import type { HoursKind } from "@laudrohq/sdk/core";
import type { SpecialDay } from "@laudrohq/site-kit";

export interface SpecialDateRow {
  date: string;
  /** Every kind decided by this date, with its day. */
  entries: { kind: HoursKind; day: SpecialDay }[];
  /** True when all kinds have the same result: show the row once, without a kind label. */
  same: boolean;
}

function result(s: SpecialDay): string {
  return JSON.stringify([s.closed, s.intervals, s.note, s.holiday]);
}

/** One row per date, sorted by date. Input: the special days of each kind. */
export function groupSpecialDates(
  perKind: { kind: HoursKind; days: SpecialDay[] }[],
): SpecialDateRow[] {
  const byDate = new Map<string, { kind: HoursKind; day: SpecialDay }[]>();
  for (const { kind, days } of perKind) {
    for (const day of days) {
      const list = byDate.get(day.date) ?? [];
      list.push({ kind, day });
      byDate.set(day.date, list);
    }
  }
  return [...byDate.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([date, entries]) => ({
      date,
      entries,
      same: entries.every((e) => result(e.day) === result(entries[0]!.day)),
    }));
}
