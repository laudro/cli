import { createHmac } from "node:crypto";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SECRET, SITE, stubApi, stubSiteEnv } from "./helpers";

vi.mock("next/cache", () => ({ revalidateTag: vi.fn() }));
vi.mock("next/headers", () => ({
  cookies: async () => ({ get: () => undefined }),
  draftMode: async () => ({ isEnabled: false }),
}));

const SITE_ID = "a3000000-0000-4000-8000-000000000001";
const WEBHOOK_SECRET = "REPLACE_ME_webhook";

beforeEach(() => {
  stubSiteEnv();
  vi.stubEnv("LAUDRO_WEBHOOK_SECRET", WEBHOOK_SECRET);
  vi.stubEnv("LAUDRO_SITE_ID", SITE_ID);
  vi.resetModules();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

const noSecret = (text: string) => expect(text).not.toContain(SECRET);

describe("llms.txt", () => {
  it("builds the text from the API and leaks no secret", async () => {
    const calls = stubApi({
      "/site": { body: SITE },
      "/locations": { body: { locations: [] } },
      "/hours": { body: { locations: [] } },
      "/menus": { body: { menus: [] } },
      "/lunch": {
        body: { week: "2026-W01", location_id: null, days: [], next_date: null, lang: "et" },
      },
      "/booking": { body: { mode: null, locations: [], lang: "et" } },
    });
    const { GET } = await import("@/app/llms.txt/route");
    const res = await GET();
    const text = await res.text();
    expect(res.status).toBe(200);
    expect(text).toContain("Kohvik Test");
    noSecret(text);
    expect(calls.every((c) => c.headers.authorization === `Bearer ${SECRET}`)).toBe(true);
    expect(calls.map((c) => c.url.pathname)).toContain("/v1/menus");
  });

  it("lists a CMS page by its CMS title, and by its key when the title cannot be read", async () => {
    const api = {
      "/site": { body: SITE },
      "/locations": { body: { locations: [] } },
      "/hours": { body: { locations: [] } },
      "/menus": { body: { menus: [] } },
      "/lunch": {
        body: { week: "2026-W01", location_id: null, days: [], next_date: null, lang: "et" },
      },
      "/booking": { body: { mode: null, locations: [], lang: "et" } },
    };
    stubApi({ ...api, "/pages/meist": { body: { key: "meist", title: "Meist lähemalt" } } });
    let { GET } = await import("@/app/llms.txt/route");
    let res = await GET();
    let text = await res.text();
    expect(res.status).toBe(200);
    expect(text).toContain("- Meist lähemalt: http://site.test/about");
    expect(text).not.toContain("- meist:");
    expect(text).toContain("- Menüü: http://site.test/menu");
    noSecret(text);

    // No published page (404): still listed, by its key.
    stubApi(api);
    vi.resetModules();
    ({ GET } = await import("@/app/llms.txt/route"));
    res = await GET();
    text = await res.text();
    expect(res.status).toBe(200);
    expect(text).toContain("- meist: http://site.test/about");
  });

  it("lists a special day 7+ days ahead and the next lunch day when today has none", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-11-21T10:00:00Z")); // a Saturday
    const offer = (name: string) => ({
      date: "2026-11-23",
      title: null,
      served_from: "11:00",
      served_to: "14:00",
      set_price: null,
      items: [{ name, price: null }],
    });
    const day = (date: string, o: unknown) => ({ date, offer: o });
    const special = {
      date: "2026-11-28",
      holiday: null,
      open: { closed: true, special: true, note: "Private party", intervals: [] },
    };
    const calls = stubApi({
      "/site": { body: SITE },
      "/locations": { body: { locations: [] } },
      "/hours": { body: { locations: [{ days: [special] }] } },
      "/menus": { body: { menus: [] } },
      "/lunch": {
        body: {
          week: "2026-W47",
          location_id: null,
          days: [day("2026-11-21", null), day("2026-11-22", null)],
          next_date: null,
          lang: "et",
        },
      },
      "/booking": { body: { mode: null, locations: [], lang: "et" } },
    });
    // The second lunch call (next week) answers with a Monday offer.
    const base = globalThis.fetch;
    vi.stubGlobal("fetch", async (input: URL | string | Request, init?: RequestInit) => {
      const url = new URL(input instanceof Request ? input.url : String(input));
      if (url.pathname === "/v1/lunch" && url.searchParams.get("week") === "2026-W48")
        return new Response(
          JSON.stringify({
            week: "2026-W48",
            location_id: null,
            days: [day("2026-11-23", offer("Kotlet"))],
            next_date: null,
            lang: "et",
          }),
          { headers: { "content-type": "application/json" } },
        );
      return base(input, init);
    });
    try {
      const { GET } = await import("@/app/llms.txt/route");
      const text = await (await GET()).text();
      expect(text).toContain("2026-11-28");
      expect(text).toContain("Kotlet");
      expect(text).toContain("2026-11-23");
      const hours = calls.find((c) => c.url.pathname === "/v1/hours");
      expect(hours?.url.searchParams.get("to")).toBe("2026-12-20");
    } finally {
      vi.useRealTimers();
    }
  });

  it("says closed while paused and calls only /site", async () => {
    const calls = stubApi({ "/site": { body: { ...SITE, status: "paused" } } });
    const { GET } = await import("@/app/llms.txt/route");
    const text = await (await GET()).text();
    expect(text).toContain("Ajutiselt suletud");
    // The site call and the language read (`getSiteLangs`) are both `GET /v1/site`.
    expect(new Set(calls.map((c) => c.url.pathname))).toEqual(new Set(["/v1/site"]));
  });

  it("answers 503 when the API fails", async () => {
    stubApi({ "/site": { status: 500, body: {} } });
    const { GET } = await import("@/app/llms.txt/route");
    const res = await GET();
    expect(res.status).toBe(503);
    noSecret(await res.text());
  });
});

describe("llmsLinks", () => {
  it("lists every public PAGES entry, fixed and CMS", async () => {
    const { llmsLinks, PAGES } = await import("@/lib/routes");
    const links = llmsLinks(PAGES, "en", { default_lang: "et", languages: ["et", "en"] });
    expect(links).toHaveLength(PAGES.length);
    expect(links).toContainEqual({ title: "Menu", href: "/en/menu" });
    // Without a CMS title the key is the fallback.
    expect(links).toContainEqual({ title: "meist", href: "/en/about" });
  });

  it("lists a CMS page by its CMS title and keeps the fixed labels", async () => {
    const { llmsLinks, PAGES } = await import("@/lib/routes");
    const links = llmsLinks(
      PAGES,
      "en",
      { default_lang: "et", languages: ["et", "en"] },
      { meist: "About us", menu: "Ignored" },
    );
    expect(links).toContainEqual({ title: "About us", href: "/en/about" });
    expect(links).toContainEqual({ title: "Menu", href: "/en/menu" });
    expect(links.map((l) => l.title)).not.toContain("meist");
  });

  it("follows the PAGES list passed in", async () => {
    const { llmsLinks } = await import("@/lib/routes");
    const pages = [
      {
        key: "gift",
        slug: "/gift",
        label: { et: "Kinkekaart", en: "Gift card" },
        internal: "/gift",
        nav: true,
      },
      { key: "cms", slug: "gallery", nav: false },
    ] as const;
    expect(llmsLinks(pages, "et", { default_lang: "et", languages: ["et"] })).toEqual([
      { title: "Kinkekaart", href: "/gift" },
      { title: "cms", href: "/gallery" },
    ]);
  });

  it("puts the pages in /llms.txt", async () => {
    stubApi({
      "/site": { body: SITE },
      "/locations": { body: { locations: [] } },
      "/hours": { body: { locations: [] } },
      "/menus": { body: { menus: [] } },
      "/lunch": {
        body: { week: "2026-W01", location_id: null, days: [], next_date: null, lang: "et" },
      },
      "/booking": { body: { mode: null, locations: [], lang: "et" } },
    });
    const { GET } = await import("@/app/llms.txt/route");
    const text = await (await GET()).text();
    expect(text).toContain("http://site.test/about");
    expect(text).toContain("http://site.test/lunch");
  });
});

describe("sitemap and robots", () => {
  it("lists the fixed routes on the site origin", async () => {
    stubApi({ "/site": { body: SITE } });
    const { default: sitemap } = await import("@/app/sitemap");
    const entries = await sitemap();
    expect(entries.length).toBeGreaterThan(0);
    expect(entries.every((e) => e.url.startsWith("http://site.test"))).toBe(true);
    noSecret(JSON.stringify(entries));
  });

  it("lists only the home page while paused", async () => {
    stubApi({ "/site": { body: { ...SITE, status: "paused" } } });
    const { default: sitemap } = await import("@/app/sitemap");
    const entries = await sitemap();
    expect(
      new Set(entries.map((e) => new URL(e.url).pathname.replace(/^\/en/, "") || "/")),
    ).toEqual(new Set(["/"]));
  });

  it("blocks crawlers until the site is live", async () => {
    stubApi({ "/site": { body: { ...SITE, status: "draft" } } });
    const { default: robots } = await import("@/app/robots");
    expect(await robots()).toMatchObject({ rules: { disallow: "/" } });
  });

  it("allows crawlers when live", async () => {
    stubApi({ "/site": { body: SITE } });
    const { default: robots } = await import("@/app/robots");
    const r = await robots();
    expect(r).toMatchObject({ rules: { allow: "/" }, sitemap: "http://site.test/sitemap.xml" });
    noSecret(JSON.stringify(r));
  });
});

const post = (body: string, headers: Record<string, string> = {}) =>
  new Request("http://site.test/api/contact", {
    method: "POST",
    headers: { "content-type": "application/json", ...headers },
    body,
  });

describe("POST /api/contact", () => {
  it("forwards a valid message with the secret and returns only id and status", async () => {
    const calls = stubApi({
      "/contact-requests": { status: 201, body: { id: "c1", status: "new" } },
      "/contact": { status: 201, body: { id: "c1", status: "new" } },
    });
    const { POST } = await import("@/app/api/contact/route");
    const res = await POST(
      post(
        JSON.stringify({ name: "Mari", email: "mari@example.com", message: "Tere!", t: "1.abc" }),
        {
          "x-real-ip": "203.0.113.5",
        },
      ),
    );
    const text = await res.text();
    expect(res.status).toBe(201);
    expect(JSON.parse(text)).toEqual({ id: "c1", status: "new" });
    noSecret(text);
    expect(calls).toHaveLength(1);
    expect(calls[0]?.headers.authorization).toBe(`Bearer ${SECRET}`);
    expect(calls[0]?.headers["x-forwarded-for"]).toBe("203.0.113.5");
  });

  it("rejects a body that is not JSON", async () => {
    const calls = stubApi({});
    const { POST } = await import("@/app/api/contact/route");
    const res = await POST(post("{nope"));
    expect(res.status).toBe(400);
    noSecret(await res.text());
    expect(calls).toHaveLength(0);
  });

  it("rejects an invalid message with 422 before calling the API", async () => {
    const calls = stubApi({});
    const { POST } = await import("@/app/api/contact/route");
    const res = await POST(post(JSON.stringify({ name: "" })));
    expect(res.status).toBe(422);
    noSecret(await res.text());
    expect(calls).toHaveLength(0);
  });

  it("rejects a cross-site post", async () => {
    stubApi({});
    const { POST } = await import("@/app/api/contact/route");
    const res = await POST(post("{}", { origin: "http://evil.test", host: "site.test" }));
    expect(res.status).toBe(403);
  });
});

describe("POST /api/laudro-webhook", () => {
  const body = JSON.stringify({
    id: "evt_1",
    event: "content.updated",
    site_id: SITE_ID,
    at: "2026-01-01T00:00:00Z",
    tags: ["rb:menus"],
  });
  const sign = (t: number, secret = WEBHOOK_SECRET) =>
    `t=${t},v1=${createHmac("sha256", secret).update(`${t}.${body}`).digest("hex")}`;
  const hook = (sig?: string) =>
    new Request("http://site.test/api/laudro-webhook", {
      method: "POST",
      headers: sig ? { "laudro-signature": sig } : {},
      body,
    });

  it("rejects a missing and a bad signature", async () => {
    const { POST } = await import("@/app/api/laudro-webhook/route");
    expect((await POST(hook())).status).toBe(401);
    const now = Math.floor(Date.now() / 1000);
    const res = await POST(hook(sign(now, "REPLACE_ME_wrong")));
    expect(res.status).toBe(401);
    expect(await res.json()).toEqual({ error: "bad_signature" });
  });

  it("accepts a good signature and revalidates tags", async () => {
    const { revalidateTag } = await import("next/cache");
    const { POST } = await import("@/app/api/laudro-webhook/route");
    const res = await POST(hook(sign(Math.floor(Date.now() / 1000))));
    expect(res.status).toBe(200);
    expect(revalidateTag).toHaveBeenCalled();
  });
});

describe("POST /api/form-token", () => {
  it("returns a token, never the secret", async () => {
    const { GET } = await import("@/app/api/form-token/route");
    const res = await GET();
    const text = await res.text();
    expect(res.status).toBe(200);
    expect(JSON.parse(text).t).toBeTruthy();
    noSecret(text);
  });
});

describe("href", () => {
  it("links a known page key", async () => {
    const { href } = await import("@/lib/routes");
    const site = { default_lang: "et", languages: ["et", "en"] };
    expect(href("menu", "en", site)).toBe("/en/menu");
    expect(href("menu", "et", site)).toBe("/menu");
  });

  it("throws for an unknown page key", async () => {
    const { href } = await import("@/lib/routes");
    expect(() => href("nope" as never, "en", { default_lang: "en", languages: ["en"] })).toThrow(
      'Unknown page key "nope". If you just added it to PAGES while next dev runs, restart next dev. Otherwise add it to PAGES in src/lib/routes.ts.',
    );
  });
});
