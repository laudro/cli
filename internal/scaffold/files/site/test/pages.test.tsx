// These tests describe the starter pages. When you change a page, change or delete its tests.
import { renderToReadableStream } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { addDays, isoDateIn, priceLabel } from "@laudrohq/site-kit";
import { stubApi, stubSiteEnv } from "./helpers";
import { BOOKING, LOCATION, PAGE, ROUTES_OK } from "./fixtures";

vi.mock("next/navigation", () => ({
  notFound: () => {
    throw new Error("NOT_FOUND");
  },
  redirect: (to: string) => {
    throw new Error(`REDIRECT ${to}`);
  },
  usePathname: () => "/",
}));
vi.mock("@laudrohq/site-kit/server", () => ({
  getPreviewAwareClient: (c: unknown) => c,
}));

beforeEach(() => {
  stubSiteEnv();
  stubApi(ROUTES_OK);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

const eur = (cents: number) => ({ cents, currency: "EUR" as const });
const params = (lang = "et") => ({ params: Promise.resolve({ lang }) });
/** Renders to HTML and waits for every async server component and Suspense boundary. */
async function html(el: Promise<React.ReactNode> | React.ReactNode) {
  const stream = await renderToReadableStream(await el);
  await stream.allReady;
  // Streaming output splits adjacent text with `<!-- -->`; drop it to read like static markup.
  return (await new Response(stream).text()).replaceAll("<!-- -->", "");
}

describe("html helper", () => {
  it("waits for an async child", async () => {
    async function Child() {
      await new Promise((r) => setTimeout(r, 5));
      return <p>async child output</p>;
    }
    const out = await html(
      <div>
        <Child />
      </div>,
    );
    expect(out).toContain("async child output");
  });
});

describe("home", () => {
  it("shows site data, contact links, hours, lunch and links", async () => {
    const { default: Home } = await import("@/app/[lang]/page");
    const out = await html(Home(params()));
    expect(out).toContain("Kohvik Test");
    expect(out).toContain("Test tn 1, 10111 Tallinn, ");
    expect(out).toContain('href="tel:+37255550000"');
    expect(out).toContain('href="mailto:hello@example.com"');
    expect(out).toContain("https://maps.example.com/test");
    expect(out).toContain("https://instagram.com/example");
    expect(out).toContain("Lahtiolekuajad");
    // No time zone or language name in the page body, no raw map URL as link text.
    expect(out).not.toContain("Europe/Tallinn");
    expect(out).toMatch(/>Ava kaardil<\/a>/);
    expect(out).toContain("Saada sõnum");
    // The about page is in the nav because it exists.
    expect(out).toMatch(/<a [^>]*href="\/about"/);
    expect(out).toContain("11:00–22:00");
    expect(out).toContain("Päevasupp");
    expect(out).toContain("Supp kaasas");
    expect(out).toContain('href="/menu"');
    expect(out).toContain('href="/book"');
    expect(out).toContain('href="/events"');
    expect(out).toContain('href="/en"');
    expect(out).toContain('type="application/ld+json"');
    expect(out).toContain('name="message"');
    // The honeypot is hidden by attribute, not by CSS.
    expect(out).toMatch(
      /<p [^>]*hidden=""[^>]*><label[^>]*>Website<input[^>]*tabindex="-1"[^>]*name="website"/,
    );
  });

  it("shows the location name as heading, or the visit label when it repeats the site name", async () => {
    const { default: Home } = await import("@/app/[lang]/page");
    expect(await html(Home(params()))).toMatch(/<h2[^>]*>Kohvik Test Vanalinn<\/h2>/);
    for (const name of ["Kohvik Test", ""]) {
      stubApi({
        ...ROUTES_OK,
        "/locations": { body: { lang: "et", locations: [{ ...LOCATION, name }] } },
      });
      const out = await html(Home(params()));
      expect(out).toMatch(/<h2[^>]*>Asukoht<\/h2>/);
      expect(out.match(/<h[12][^>]*>Kohvik Test<\/h[12]>/g)).toHaveLength(1);
    }
  });

  it("says there is no lunch when the API has none", async () => {
    stubApi({
      ...ROUTES_OK,
      "/lunch": {
        body: { date: "2099-01-01", location_id: null, next_date: null, lang: "et", offer: null },
      },
    });
    const { default: Home } = await import("@/app/[lang]/page");
    expect(await html(Home(params()))).toContain("Täna päevapakkumist pole.");
  });
});

describe("menu", () => {
  it("shows every item field and the allergen legend", async () => {
    const { default: Menu } = await import("@/app/[lang]/menu/page");
    const out = await html(Menu(params()));
    for (const s of [
      "Põhimenüü",
      "Meie põhimenüü kirjeldus",
      "Suupisted",
      "Sektsiooni kirjeldus",
      "Hapukoore supp",
      "Kreemine supp",
      "Kodune · Soe",
      "koor, kartul, till",
      priceLabel(eur(750), "et"),
      "Suur",
      priceLabel(eur(950), "et"),
      "otsas",
      "Piim",
      "Gluteen",
      "vegetaarne",
      'src="https://img.example.com/supp.jpg"',
      'alt="Supp kausis"',
    ])
      expect(out).toContain(s);
    expect(out).toContain("<abbr");
    expect(out).toContain('type="application/ld+json"');
  });

  it("shows a single menu named like the page title once", async () => {
    const menus = {
      ...ROUTES_OK["/menus"]!.body,
      menus: [{ ...ROUTES_OK["/menus"]!.body.menus[0], name: "menüü" }],
    };
    stubApi({ ...ROUTES_OK, "/menus": { body: menus } });
    const { default: Menu } = await import("@/app/[lang]/menu/page");
    const out = await html(Menu(params()));
    expect(out.match(/<h[12][^>]*>\s*Menüü\s*<\/h[12]>/gi)).toHaveLength(1);
    // Sections move up to h2 so no heading level is skipped.
    expect(out).toMatch(/<h2[^>]*>Suupisted<\/h2>/);
  });
});

describe("book", () => {
  it("shows the settings and says a booking is a request", async () => {
    const { default: Book } = await import("@/app/[lang]/book/page");
    const out = await html(Book(params()));
    expect(out).toContain("broneeringusoov, mitte kinnitatud broneering");
    expect(out).toContain("1–12");
    expect(out).toContain("kuni 90 päeva ette");
    // Guest text only: no raw mode or provider name.
    expect(out).not.toMatch(/<dd[^>]*>(request|both|provider)<\/dd>/);
    // The time is a list the API answered, not a free time input.
    expect(out).toContain('<select id="');
    expect(out).not.toContain('type="time"');
    expect(out).toContain("Saada broneeringusoov");
    expect(out).toContain("https://book.example.com/test");
    expect(out).toContain("12:00");
    // Equal booking days are grouped, not listed one by one.
    expect(out).toContain("E–R");
    expect(out).toContain("12:00–21:00");
    expect(out).not.toMatch(/<dt[^>]*>Esmaspäev<\/dt>/);
    expect(out).toContain('name="party_size"');
    expect(out).toContain('name="date"');
  });

  it("offers every bookable day: today to today + max_days_ahead, and no later day", async () => {
    const loc = BOOKING.locations[0];
    stubApi({
      ...ROUTES_OK,
      "/booking": { body: { ...BOOKING, locations: [{ ...loc, max_days_ahead: 60 }] } },
    });
    const { default: Book } = await import("@/app/[lang]/book/page");
    const out = await html(Book(params()));
    const today = isoDateIn("Europe/Tallinn");
    expect(out).toContain(`value="${addDays(today, 60)}"`);
    expect(out).not.toContain(`value="${addDays(today, 61)}"`);
  });

  it("says so in English", async () => {
    const { default: Book } = await import("@/app/[lang]/book/page");
    expect(await html(Book(params("en")))).toContain("not a confirmed reservation");
  });
});

describe("BookingForm day choices", () => {
  it("says why a closed day is closed when it has a note", async () => {
    const { BookingForm } = await import("@/components/BookingForm");
    const days = [
      { iso: "2026-11-29", label: "P 29.11", closed: true, note: "Private event" },
      { iso: "2026-11-30", label: "E 30.11", closed: true },
    ];
    const out = await html(<BookingForm lang="en" days={days} timeZone="Europe/Tallinn" />);
    expect(out).toContain("P 29.11 – closed (Private event)");
    expect(out).toContain("E 30.11 – closed<");
  });
});

describe("BookingForm holidays", () => {
  it("names the holiday on an open day, and on a closed day without a note", async () => {
    const { BookingForm } = await import("@/components/BookingForm");
    const days = [
      { iso: "2026-12-24", label: "N 24.12", closed: false, holiday: "Christmas Eve" },
      { iso: "2026-12-25", label: "R 25.12", closed: true, holiday: "Christmas Day" },
      {
        iso: "2026-12-26",
        label: "L 26.12",
        closed: true,
        note: "Private event",
        holiday: "Boxing",
      },
    ];
    const out = await html(<BookingForm lang="en" days={days} timeZone="Europe/Tallinn" />);
    expect(out).toContain("N 24.12 (Christmas Eve)");
    expect(out).toContain("R 25.12 – closed (Christmas Day)");
    expect(out).toContain("L 26.12 – closed (Private event)");
  });
});

describe("TodayHours", () => {
  it("picks the day by the date in the location time zone", async () => {
    const { todayLine } = await import("@/components/TodayHours");
    const mk = (date: string, to: string) => ({
      date,
      holiday: null,
      open: {
        closed: false,
        special: false,
        note: null,
        intervals: [{ opens: "10:00", closes: to }],
      },
    });
    const hours = {
      timezone: "Europe/Tallinn",
      days: [mk("2026-11-21", "20:00"), mk("2026-11-22", "22:00")],
    };
    // 22:30 UTC on the 21st is the 22nd in Tallinn.
    const now = new Date("2026-11-21T22:30:00Z");
    expect(todayLine(hours as never, "en", now)).toBe("Today: 10:00–22:00");
    expect(todayLine(hours as never, "en", new Date("2026-11-21T12:00:00Z"))).toBe(
      "Today: 10:00–20:00",
    );
    expect(todayLine(hours as never, "en", new Date("2026-12-30T12:00:00Z"))).toBeNull();
  });
});

describe("BookingForm past days", () => {
  it("drops days before today in the time zone", async () => {
    const { upcomingDays } = await import("@/components/BookingForm");
    const days = ["2026-11-21", "2026-11-22", "2026-11-23"].map((iso) => ({
      iso,
      label: iso,
      closed: false,
    }));
    // 22:30 UTC on the 21st is already the 22nd in Tallinn, still the 21st in UTC.
    const now = new Date("2026-11-21T22:30:00Z");
    expect(upcomingDays(days, "Europe/Tallinn", now).map((x) => x.iso)).toEqual([
      "2026-11-22",
      "2026-11-23",
    ]);
    expect(upcomingDays(days, "UTC", now)).toHaveLength(3);
  });
});

describe("events", () => {
  it("shows every package with price and the request form", async () => {
    const { default: Events } = await import("@/app/[lang]/events/page");
    const out = await html(Events(params()));
    for (const s of [
      "Firmaõhtu pakett",
      "Eelroog, praad ja magustoit",
      priceLabel(eur(4500), "et"),
      "10–60",
      "Pulmapakett",
      priceLabel(eur(120000), "et"),
      'name="event_date"',
      'name="guests"',
    ])
      expect(out).toContain(s);
  });
});

describe("cms page", () => {
  it("renders every block type plainly", async () => {
    const { default: Cms } = await import("@/app/[lang]/[...slug]/page");
    const out = await html(Cms({ params: Promise.resolve({ lang: "et", slug: ["about"] }) }));
    expect(out).toMatch(/<article[^>]*><h1[^>]*>Meist<\/h1>/);
    expect(out).toMatch(/<h3[^>]*>Alapealkiri<\/h3>/);
    expect(out).toContain("Esimene lõik");
    expect(out).toContain("teine rida");
    expect(out).toMatch(/<li[^>]*>Punkt kaks<\/li>/);
    expect(out).toContain("Hea koht");
    expect(out).toContain("Külaline");
    expect(out).toContain('src="https://img.example.com/a.jpg"');
    expect(out).toContain("Meie saal");
    expect(out).not.toContain("javascript:");
    expect(out).toContain('href="/book"');
    // Unknown type: labeled fallback, nothing hidden.
    expect(out).toContain("gallery");
    expect(out).toContain("Galerii");
  });

  it("uses seo.title as the whole title, else the page title", async () => {
    const { generateMetadata } = await import("@/app/[lang]/[...slug]/page");
    const args = { params: Promise.resolve({ lang: "et", slug: ["about"] }) };
    const withSeo = await generateMetadata(args);
    expect(withSeo.title).toEqual({ absolute: "Meist SEO" });
    expect(withSeo.openGraph?.title).toBe("Meist SEO");
    stubApi({
      ...ROUTES_OK,
      "/pages/meist": { body: { ...PAGE, seo: { title: null, description: null } } },
    });
    const without = await generateMetadata(args);
    expect(without.title).toBe("Meist");
  });

  it("is a 404 when the page does not exist", async () => {
    const { default: Cms } = await import("@/app/[lang]/[...slug]/page");
    await expect(
      Cms({ params: Promise.resolve({ lang: "et", slug: ["puudub"] }) }),
    ).rejects.toThrow("NOT_FOUND");
  });

  it("warns once in development when the page does not exist", async () => {
    vi.stubEnv("NODE_ENV", "development");
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const { default: Cms } = await import("@/app/[lang]/[...slug]/page");
    await expect(
      Cms({ params: Promise.resolve({ lang: "et", slug: ["puudub"] }) }),
    ).rejects.toThrow("NOT_FOUND");
    expect(warn).toHaveBeenCalledTimes(1);
    expect(String(warn.mock.calls[0]?.[0])).toContain("restart next dev");
    warn.mockRestore();
  });
});

/** Stubs the API with a `/lunch` answer per `week` value (a 400 for a week it does not know). */
function stubLunchWeeks(weeks: Record<string, unknown>) {
  const asked: string[] = [];
  const base = vi.fn(async (input: URL | string | Request) => {
    const url = new URL(input instanceof Request ? input.url : String(input));
    const path = url.pathname.replace(/^\/v1/, "");
    if (path === "/lunch") {
      const week = url.searchParams.get("week") ?? "";
      asked.push(week);
      const body = weeks[week];
      return new Response(JSON.stringify(body ?? { title: "bad week", status: 400 }), {
        status: body ? 200 : 400,
        headers: { "content-type": "application/json" },
      });
    }
    const hit = (ROUTES_OK as Record<string, { body: unknown }>)[path];
    return new Response(JSON.stringify(hit?.body ?? { title: "nope", status: 404 }), {
      status: hit ? 200 : 404,
      headers: { "content-type": "application/json" },
    });
  });
  vi.stubGlobal("fetch", base);
  return asked;
}

const weekBody = (week: string, days: { date: string; offer: unknown }[]) => ({
  week,
  location_id: null,
  days,
  next_date: null,
  lang: "et",
});
const offerOf = (date: string, name: string, soldOut = false) => ({
  id: "a3000000-0000-4000-8000-000000000031",
  location_id: null,
  date,
  status: "live",
  set_price: null,
  served_from: null,
  served_to: null,
  note: null,
  lang_fallback: false,
  items: [
    {
      id: "a3000000-0000-4000-8000-000000000032",
      name,
      description: null,
      price: eur(690),
      allergens: [],
      tags: [],
      sold_out: soldOut,
      lang_fallback: false,
    },
  ],
});
const lunchPage = async (week?: string, lang = "et") => {
  const { default: Lunch } = await import("@/app/[lang]/lunch/page");
  return Lunch({ ...params(lang), searchParams: Promise.resolve(week ? { week } : {}) });
};

describe("lunch week", () => {
  afterEach(() => vi.useRealTimers());

  it("shows each day with items, marks sold out and links the weeks", async () => {
    stubLunchWeeks({
      "2026-W48": weekBody("2026-W48", [
        { date: "2026-11-23", offer: offerOf("2026-11-23", "Kalasupp") },
        { date: "2026-11-24", offer: offerOf("2026-11-24", "Praad", true) },
        { date: "2026-11-25", offer: null },
      ]),
    });
    const out = await html(lunchPage("2026-W48"));
    expect(out).toContain("Kalasupp");
    expect(out).toContain("Praad");
    expect(out).toContain("otsas");
    expect(out).toContain("23.11");
    expect(out).toContain("?week=2026-W47");
    expect(out).toContain("?week=2026-W49");
    expect(out).toContain('href="/lunch?week=');
  });

  it("labels the week with the days that have lunch, not all seven", async () => {
    const days = ["23", "24", "25", "26", "27", "28", "29"].map((d, i) => {
      const date = `2026-11-${d}`;
      return { date, offer: i < 5 ? offerOf(date, "Supp") : null };
    });
    stubLunchWeeks({ "2026-W48": weekBody("2026-W48", days) });
    const out = await html(lunchPage("2026-W48", "en"));
    expect(out).toContain("23–27 November");
    expect(out).not.toContain("29 November");
  });

  it("says so when the week is empty", async () => {
    stubLunchWeeks({ "2026-W48": weekBody("2026-W48", [{ date: "2026-11-23", offer: null }]) });
    expect(await html(lunchPage("2026-W48"))).toContain("Sel nädalal päevapakkumist pole.");
  });

  it("is a 404 when the API refuses the week", async () => {
    stubLunchWeeks({});
    await expect(lunchPage("bad")).rejects.toThrow("NOT_FOUND");
  });

  it("shows the next week on a weekend", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-11-22T10:00:00+02:00")); // Sunday of 2026-W47
    const asked = stubLunchWeeks({
      "2026-W47": weekBody("2026-W47", [
        { date: "2026-11-20", offer: offerOf("2026-11-20", "Vana") },
      ]),
      "2026-W48": weekBody("2026-W48", [
        { date: "2026-11-23", offer: offerOf("2026-11-23", "Uus") },
      ]),
    });
    const out = await html(lunchPage());
    expect(asked).toEqual(["2026-W47", "2026-W48"]);
    expect(out).toContain("Uus");
    expect(out).not.toContain("Vana");
    expect(out).toContain("Selle nädala päevapakkumised on läbi. Siin on järgmise nädala omad.");
  });

  it("says nothing about the next week when ?week= was given", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-11-22T10:00:00+02:00"));
    stubLunchWeeks({
      "2026-W48": weekBody("2026-W48", [
        { date: "2026-11-23", offer: offerOf("2026-11-23", "Uus") },
      ]),
    });
    const out = await html(lunchPage("2026-W48"));
    expect(out).toContain("Uus");
    expect(out).not.toContain("lõunad on läbi");
  });
});

describe("LunchIfToday", () => {
  const children = <p>Kalasupp</p>;
  const fallback = <p>Terve nädal</p>;

  it("shows the server lunch when the date is today in the time zone", async () => {
    const { pickLunch, LunchIfToday } = await import("@/components/LunchIfToday");
    // 22:30 UTC on the 21st is the 22nd in Tallinn.
    const now = new Date("2026-11-21T22:30:00Z");
    expect(pickLunch("2026-11-22", "Europe/Tallinn", now)).toBe(true);
    const out = await html(
      <LunchIfToday date="2026-11-22" timezone="Europe/Tallinn" fallback={fallback}>
        {children}
      </LunchIfToday>,
    );
    expect(out).toContain("Kalasupp");
    expect(out).not.toContain("Terve nädal");
  });

  it("shows only the fallback when the date is not today", async () => {
    const { pickLunch, LunchIfToday } = await import("@/components/LunchIfToday");
    expect(pickLunch("2026-11-21", "Europe/Tallinn", new Date("2026-11-21T22:30:00Z"))).toBe(false);
    const out = await html(
      <LunchIfToday
        date="2026-11-21"
        timezone="Europe/Tallinn"
        fallback={fallback}
        now={new Date("2026-11-21T22:30:00Z")}
      >
        {children}
      </LunchIfToday>,
    );
    expect(out).toContain("Terve nädal");
    expect(out).not.toContain("Kalasupp");
  });
});

describe("OpeningHours heading", () => {
  it("hides its h2 with heading={false}", async () => {
    const { OpeningHours } = await import("@/components/OpeningHours");
    const hours = ROUTES_OK["/hours"]!.body.locations[0]!;
    const on = await html(OpeningHours({ hours, lang: "et", today: isoDateIn("Europe/Tallinn") }));
    const off = await html(
      OpeningHours({ hours, lang: "et", today: isoDateIn("Europe/Tallinn"), heading: false }),
    );
    expect(on).toMatch(/<h2[\s>]/);
    expect(off).not.toMatch(/<h2[\s>]/);
  });
});

describe("home hours today", () => {
  it("shows today's hours first and links the lunch week", async () => {
    const { default: Home } = await import("@/app/[lang]/page");
    const out = await html(Home(params()));
    expect(out).toMatch(/<p[^>]*>Täna: 11:00–22:00<\/p>/);
    expect(out).toContain('href="/lunch"');
  });

  it("home special days", async () => {
    const { default: Home } = await import("@/app/[lang]/page");
    const out = await html(Home(params()));
    expect(out).toContain("Suletud pidu tõttu");
  });

  it("reads closed when the place is closed today", async () => {
    const body = ROUTES_OK["/hours"]!.body;
    const days = body.locations[0]!.days.map((d, i) =>
      i === 0 ? { ...d, open: { closed: true, special: false, note: null, intervals: [] } } : d,
    );
    stubApi({
      ...ROUTES_OK,
      "/hours": { body: { ...body, locations: [{ ...body.locations[0]!, days }] } },
    });
    const { default: Home } = await import("@/app/[lang]/page");
    expect(await html(Home(params("en")))).toContain("Today: closed");
  });
});

describe("not-found", () => {
  it("shows the restart hint in development only", async () => {
    const { default: NotFound } = await import("@/app/[lang]/not-found");
    vi.stubEnv("NODE_ENV", "development");
    expect(await html(<NotFound />)).toContain("restart next dev");
    vi.stubEnv("NODE_ENV", "production");
    const out = await html(<NotFound />);
    expect(out).toContain("Page not found");
    expect(out).not.toContain("restart next dev");
  });
});

describe("form words from the server", () => {
  it("shows a src/messages override of a form word passed as `messages`", async () => {
    const { ContactForm } = await import("@/components/ContactForm");
    const messages = { "form.sendMessage": "Ping us" };
    const out = await html(<ContactForm lang="en" messages={messages} />);
    expect(out).toContain("Ping us");
    expect(await html(<ContactForm lang="en" />)).not.toContain("Ping us");
  });
});
