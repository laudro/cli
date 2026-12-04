import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const SRC = join(import.meta.dirname, "..", "src");

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? files(p) : [p];
  });
}

describe("layout", () => {
  it("renders the page view tracker", () => {
    const layout = readFileSync(join(SRC, "app", "[lang]", "layout.tsx"), "utf8");
    expect(layout).toContain("<PageViewTracker");
  });
});

describe("the secret stays on the server", () => {
  const comps = files(join(SRC, "components"));
  it("has components", () => expect(comps.length).toBeGreaterThan(0));
  it("no component imports @/lib/laudro or reads process.env", () => {
    const bad = comps.filter((f) => {
      const s = readFileSync(f, "utf8");
      return /@\/lib\/laudro|lib\/laudro["']|process\.env/.test(s);
    });
    expect(bad).toEqual([]);
  });
  it("client components start with use client and the forms exist", () => {
    for (const n of ["BookingForm", "EventRequestForm", "ContactForm", "PageViewTracker"]) {
      expect(
        readFileSync(join(SRC, "components", `${n}.tsx`), "utf8").startsWith('"use client"'),
      ).toBe(true);
    }
  });
});
