import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { API_URL, SECRET, SITE, stubApi, stubSiteEnv } from "./helpers";

vi.mock("react", () => ({ cache: <T>(fn: T) => fn }));
vi.mock("next/navigation", () => ({
  redirect: (to: string) => {
    throw new Error(`REDIRECT ${to}`);
  },
}));
vi.mock("@laudrohq/site-kit/server", () => ({
  getPreviewAwareClient: (c: unknown) => c,
}));

import { getHours, getLunchWeek, getMenus, getPage, getSite } from "@/lib/data";

const PAUSED = {
  type: "x",
  title: "Forbidden",
  status: 403,
  detail: "This restaurant is not taking requests right now",
};

beforeEach(stubSiteEnv);
afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

describe("data layer over a stubbed fetch", () => {
  it("getSite calls GET /site with the secret as a bearer token", async () => {
    const calls = stubApi({ "/site": { body: SITE } });
    const site = await getSite("en");
    expect(site.name).toBe("Kohvik Test");
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url.href.split("?")[0]).toBe(`${API_URL}/site`);
    expect(calls[0]?.url.searchParams.get("lang")).toBe("en");
    expect(calls[0]?.headers.authorization).toBe(`Bearer ${SECRET}`);
  });

  it("a cached read goes out with next.revalidate 600, the same as the layout", async () => {
    const calls = stubApi({ "/site": { body: SITE } });
    await getSite("en");
    const next = (calls[0]?.init as { next?: { revalidate?: number } } | undefined)?.next;
    expect(next?.revalidate).toBe(600);
  });

  it("getMenus returns the menus list", async () => {
    const calls = stubApi({ "/menus": { body: { menus: [{ id: "m1", kind: "main" }] } } });
    const menus = await getMenus("et");
    expect(menus).toHaveLength(1);
    expect(calls[0]?.url.pathname).toBe("/v1/menus");
  });

  it("getHours asks for two weeks from today and returns the first location", async () => {
    const calls = stubApi({
      "/site": { body: SITE },
      "/hours": { body: { locations: [{ location_id: "l1", days: [] }] } },
    });
    const hours = await getHours("et");
    expect(hours).toMatchObject({ location_id: "l1" });
    const call = calls.find((c) => c.url.pathname === "/v1/hours");
    expect(call?.url.searchParams.get("from")).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    expect(call?.url.searchParams.get("to")).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });

  it("getHours starts from yesterday so an overnight interval is included", async () => {
    const calls = stubApi({
      "/site": { body: SITE },
      "/hours": { body: { locations: [{ location_id: "l1", days: [] }] } },
    });
    await getHours("et");
    const q = calls.find((c) => c.url.pathname === "/v1/hours")?.url.searchParams;
    const day = 86_400_000;
    const span = (Date.parse(q?.get("to") ?? "") - Date.parse(q?.get("from") ?? "")) / day;
    expect(span).toBe(30);
  });

  it("getLunchWeek asks for the week and returns the body", async () => {
    const calls = stubApi({ "/lunch": { body: { week: "2026-W48", days: [] } } });
    const res = await getLunchWeek("en", "2026-W48");
    expect(res).toMatchObject({ week: "2026-W48" });
    const q = calls[0]?.url.searchParams;
    expect(calls[0]?.url.pathname).toBe("/v1/lunch");
    expect(q?.get("week")).toBe("2026-W48");
    expect(q?.get("lang")).toBe("en");
  });

  it("getPage returns null on 404", async () => {
    stubApi({
      "/pages/missing": { status: 404, body: { type: "x", title: "Not found", status: 404 } },
    });
    await expect(getPage("missing", "en")).resolves.toBeNull();
  });

  it("a paused 403 redirects to the closed page of the language", async () => {
    stubApi({ "/menus": { status: 403, body: PAUSED }, "/site": { body: SITE } });
    await expect(getMenus("en")).rejects.toThrow("REDIRECT /en/closed");
    await expect(getMenus("et")).rejects.toThrow("REDIRECT /closed");
  });

  it("another 403 stays an error", async () => {
    stubApi({ "/menus": { status: 403, body: { ...PAUSED, detail: "This site is not active" } } });
    await expect(getMenus("en")).rejects.toMatchObject({ status: 403 });
  });
});
