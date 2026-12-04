// The guest manage page (`/booking/<token>`): the view, a cancel button and a change form.
import { renderToReadableStream } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubApi, stubSiteEnv } from "./helpers";
import { ROUTES_OK } from "./fixtures";

vi.mock("next/navigation", () => ({
  notFound: () => {
    throw new Error("NOT_FOUND");
  },
  redirect: (to: string) => {
    throw new Error(`REDIRECT ${to}`);
  },
  usePathname: () => "/",
}));

vi.mock("@laudrohq/site-kit/server", async (original) => ({
  ...(await original<typeof import("@laudrohq/site-kit/server")>()),
  getPreviewAwareClient: (c: unknown) => c,
}));

beforeEach(() => {
  stubSiteEnv();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

const TOKEN = "tK3nT0kenT0kenT0kenAb";
const VIEW = {
  restaurant_name: "Kohvik Test",
  location_id: "a0000000-0000-4000-8000-000000000010",
  location_name: "Kohvik Test Vanalinn",
  restaurant_phone: "+372 5555 0000",
  date: "2026-12-05",
  time: "19:00:00",
  party_size: 4,
  name: "Mari",
  note: null,
  lang: "et",
  status: "confirmed",
  change_request: null,
  can_cancel: true,
  can_change: true,
  change_until: "2026-12-04T19:00:00Z",
};
const params = (lang = "et", token = TOKEN) => ({ params: Promise.resolve({ lang, token }) });
async function html(el: Promise<React.ReactNode> | React.ReactNode) {
  const stream = await renderToReadableStream(await el);
  await stream.allReady;
  return (await new Response(stream).text()).replaceAll("<!-- -->", "");
}
const stubView = (view: Record<string, unknown> | null, status = 200) =>
  stubApi({
    ...ROUTES_OK,
    [`/guest/bookings/${TOKEN}`]: view
      ? { status, body: view }
      : { status: 404, body: { title: "Booking not found", status: 404 } },
  });

describe("guest booking page", () => {
  it("shows the booking, a cancel button and the change form in the site's words", async () => {
    stubView(VIEW);
    const { default: Page } = await import("@/app/[lang]/booking/[token]/page");
    const out = await html(Page(params()));
    expect(out).toContain("Sinu broneering");
    expect(out).toContain("Kohvik Test Vanalinn");
    expect(out).toContain("19:00");
    expect(out).toContain("Tühista broneering");
    expect(out).toContain('name="date"');
    expect(out).toContain('name="time"');
    expect(out).toContain('name="party_size"');
    expect(out).not.toContain("<script src");
    expect(out).not.toContain("https://");
  });

  it("speaks English and never sends ?lang= to the API", async () => {
    const calls = stubView(VIEW);
    const { default: Page } = await import("@/app/[lang]/booking/[token]/page");
    expect(await html(Page(params("en")))).toContain("Your booking");
    const guest = calls.filter((c) => c.url.pathname.includes("/guest/"));
    expect(guest).toHaveLength(1);
    expect(guest[0]?.url.searchParams.has("lang")).toBe(false);
  });

  it("sends the guest to the phone when the booking can no longer be changed here", async () => {
    stubView({ ...VIEW, can_cancel: false, can_change: false });
    const { default: Page } = await import("@/app/[lang]/booking/[token]/page");
    const out = await html(Page(params()));
    expect(out).not.toContain("Tühista broneering");
    expect(out).not.toContain('name="party_size"');
    expect(out).toContain('href="tel:+37255550000"');
  });

  it("shows a waiting change request", async () => {
    stubView({
      ...VIEW,
      change_request: {
        date: "2026-12-06",
        time: "20:30:00",
        party_size: 5,
        at: "2026-12-01T10:00:00Z",
      },
    });
    const { default: Page } = await import("@/app/[lang]/booking/[token]/page");
    const out = await html(Page(params()));
    expect(out).toContain("20:30");
    expect(out).toContain("Muudatussoov ootab kinnitust");
  });

  it("says the same thing for any bad token and does not echo it", async () => {
    stubView(null);
    const { default: Page } = await import("@/app/[lang]/booking/[token]/page");
    const out = await html(Page(params()));
    expect(out).toContain("Broneeringut ei leitud");
    expect(out).not.toContain(TOKEN);
    expect(out).not.toContain("Tühista broneering");
  });

  it("says it cannot show the booking when the API is down", async () => {
    stubApi({ ...ROUTES_OK, [`/guest/bookings/${TOKEN}`]: { status: 500, body: { status: 500 } } });
    const { default: Page } = await import("@/app/[lang]/booking/[token]/page");
    const out = await html(Page(params()));
    expect(out).toContain("praegu");
    expect(out).not.toContain(TOKEN);
  });

  it("is not indexed and sends no referrer", async () => {
    stubView(VIEW);
    const { generateMetadata } = await import("@/app/[lang]/booking/[token]/page");
    const meta = await generateMetadata(params());
    expect(meta.robots).toMatchObject({ index: false, follow: false });
    expect(meta.referrer).toBe("no-referrer");
    expect(JSON.stringify(meta)).not.toContain(TOKEN);
  });

  it("sets Referrer-Policy: no-referrer on the page, with and without a language prefix", async () => {
    const { default: config } = await import("../next.config");
    const rules = await config.headers!();
    const hit = (src: string) =>
      rules.find((r) => r.source === src)?.headers.find((h) => h.key === "Referrer-Policy");
    expect(hit("/booking/:token")?.value).toBe("no-referrer");
    expect(hit("/:lang/booking/:token")?.value).toBe("no-referrer");
  });
});

describe("guest booking routes", () => {
  it("only answer POST", async () => {
    const cancel = await import("@/app/api/guest-booking/cancel/route");
    const change = await import("@/app/api/guest-booking/change/route");
    expect(Object.keys(cancel)).toContain("POST");
    expect(Object.keys(change)).toContain("POST");
    expect(Object.keys(cancel)).not.toContain("GET");
    expect(Object.keys(change)).not.toContain("GET");
  });
});

describe("booking form contact", () => {
  it("asks for a phone or an email and does not require the phone", async () => {
    stubApi(ROUTES_OK);
    const { default: Book } = await import("@/app/[lang]/book/page");
    const out = await html(Book({ params: Promise.resolve({ lang: "et" }) }));
    expect(out).toContain("Telefon või e-post on piisav");
    expect(out).not.toContain("E-post (soovi korral)");
    expect(out).toMatch(/<input[^>]*type="tel"(?![^>]*required)[^>]*>/);
  });
});
