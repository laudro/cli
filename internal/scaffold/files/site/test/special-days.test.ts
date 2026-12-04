import { describe, expect, it } from "vitest";
import type { SpecialDay } from "@laudrohq/site-kit";
import { groupSpecialDates } from "@/lib/special-days";

const day = (date: string, closed: boolean, note: string | null = null): SpecialDay => ({
  date,
  closed,
  intervals: closed ? [] : [{ opens: "10:00", closes: "14:00" }],
  note,
  holiday: null,
});

describe("groupSpecialDates", () => {
  it("shows a date once when all kinds agree", () => {
    const rows = groupSpecialDates([
      { kind: "open", days: [day("2026-12-24", true, "Jõulud")] },
      { kind: "kitchen", days: [day("2026-12-24", true, "Jõulud")] },
    ]);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ date: "2026-12-24", same: true });
    expect(rows[0]!.entries.map((e) => e.kind)).toEqual(["open", "kitchen"]);
  });
  it("lists each kind when they differ, sorted by date", () => {
    const rows = groupSpecialDates([
      { kind: "open", days: [day("2026-12-25", false), day("2026-12-24", true)] },
      { kind: "kitchen", days: [day("2026-12-25", true)] },
    ]);
    expect(rows.map((r) => r.date)).toEqual(["2026-12-24", "2026-12-25"]);
    expect(rows[0]!.same).toBe(true);
    expect(rows[1]!.same).toBe(false);
  });
});
