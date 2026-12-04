import { describe, expect, it } from "vitest";
import { closedDayText, T, textsFor, weekLabel } from "@/lib/lang";

describe("closedDayText", () => {
  it("shows the note of the day, else the generic text", () => {
    expect(closedDayText({ closed: true, note: "Jaanipäev" }, T.et)).toBe("Jaanipäev");
    expect(closedDayText({ closed: true, note: null }, T.en)).toBe(T.en.noTimesClosed);
    expect(closedDayText({ closed: true, note: "  " }, T.en)).toBe(T.en.noTimesClosed);
    expect(closedDayText({ closed: false, note: "x" }, T.en)).toBe(T.en.noTimesLeft);
  });
});

describe("weekLabel", () => {
  it("shows the dates of the days the API returned", () => {
    const days = [{ date: "2026-11-23" }, { date: "2026-11-27" }];
    expect(weekLabel("2026-W48", days, "en")).toBe("23–27 November");
    expect(weekLabel("2026-W48", days, "et")).toBe("23.–27. november");
  });
  it("names both months when the week crosses a month", () => {
    const days = [{ date: "2026-11-30" }, { date: "2026-12-04" }];
    expect(weekLabel("2026-W49", days, "en")).toBe("30 November – 4 December");
    expect(weekLabel("2026-W49", days, "et")).toBe("30. november – 4. detsember");
  });
  it("uses Monday to Friday of the ISO week when there are no days", () => {
    expect(weekLabel("2026-W48", [], "en")).toBe("23–27 November");
    expect(weekLabel("2027-W01", [], "et")).toBe("4.–8. jaanuar");
  });
  it("never shows the raw ISO week", () => {
    expect(weekLabel("2026-W48", [], "en")).not.toMatch(/W\d/);
  });
});

describe("textsFor", () => {
  it("gives the table of the language, else English", () => {
    expect(textsFor("et")).toBe(T.et);
    expect(textsFor("ja")).toBe(T.en);
  });
});

describe("weekLabel in other languages", () => {
  it("goes to Intl for a code with no template table", () => {
    const days = [{ date: "2026-11-23" }, { date: "2026-11-27" }];
    expect(weekLabel("2026-W48", days, "fi")).toMatch(/^23.*27/);
  });
});
