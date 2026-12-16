// llms.txt mentions instant booking only when the location advertises it.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SITE, stubApi, stubSiteEnv } from "./helpers";

vi.mock("next/cache", () => ({ revalidateTag: vi.fn() }));
vi.mock("next/headers", () => ({
  cookies: async () => ({ get: () => undefined }),
  draftMode: async () => ({ isEnabled: false }),
}));

beforeEach(() => {
  stubSiteEnv();
  vi.resetModules();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

const api = (location: Record<string, unknown>) =>
  stubApi({
    "/site": { body: SITE },
    "/locations": { body: { locations: [] } },
    "/hours": { body: { locations: [] } },
    "/menus": { body: { menus: [] } },
    "/lunch": {
      body: {
        week: "2026-W01",
        location_id: null,
        days: [],
        next_date: null,
        lang: "et",
      },
    },
    "/booking": {
      body: {
        mode: "request",
        lang: "et",
        locations: [
          {
            location_id: "a0000000-0000-4000-8000-000000000010",
            mode: "request",
            provider: null,
            provider_url: null,
            min_party: 1,
            max_party: 8,
            min_lead_minutes: 0,
            max_days_ahead: 30,
            confirm_text: null,
            phone: null,
            booking_hours: [],
            booking_hours_kind: "booking",
            lang_fallback: false,
            ...location,
          },
        ],
      },
    },
  });

describe("llms.txt and instant booking", () => {
  it("says tables can be booked at once for an instant location", async () => {
    api({ reservations: { instant: true, max_party: null } });
    const { GET } = await import("@/app/llms.txt/route");
    const res = await GET();
    expect(res.status).toBe(200);
    expect(await res.text()).toContain("Laua saab broneerida veebis kohe");
  });

  it("stays silent for a request-only location", async () => {
    api({});
    const { GET } = await import("@/app/llms.txt/route");
    const res = await GET();
    expect(res.status).toBe(200);
    expect(await res.text()).not.toContain("Laua saab broneerida veebis kohe");
  });
});
