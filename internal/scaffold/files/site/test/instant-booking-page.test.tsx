// /book: the instant form when the location says so, else the request form as before.
import { renderToReadableStream } from "react-dom/server";
import { reservationWords } from "@laudrohq/site-kit";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubApi, stubSiteEnv } from "./helpers";
import { BOOKING, FULL_SITE, ROUTES_OK } from "./fixtures";

vi.mock("next/navigation", () => ({
  notFound: () => {
    throw new Error("NOT_FOUND");
  },
  usePathname: () => "/",
}));
vi.mock("@laudrohq/site-kit/server", () => ({
  getPreviewAwareClient: (c: unknown) => c,
}));

beforeEach(() => {
  stubSiteEnv();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

const params = (lang = "et") => ({ params: Promise.resolve({ lang }) });
async function html(el: Promise<React.ReactNode> | React.ReactNode) {
  const stream = await renderToReadableStream(await el);
  await stream.allReady;
  return (await new Response(stream).text()).replaceAll("<!-- -->", "");
}
const withLocation = (over: Record<string, unknown>) =>
  stubApi({
    ...ROUTES_OK,
    "/booking": {
      body: { ...BOOKING, locations: [{ ...BOOKING.locations[0], ...over }] },
    },
  });

describe("book page: instant or request", () => {
  it("renders the request form for a request-only location", async () => {
    stubApi(ROUTES_OK);
    const { default: Book } = await import("@/app/[lang]/book/page");
    const out = await html(Book(params()));
    expect(out).toContain("Saada broneeringusoov");
    expect(out).not.toContain("data-instant-booking");
  });

  it("renders the instant form when the location advertises instant reservations", async () => {
    withLocation({
      mode: "request",
      reservations: { instant: true, max_party: 8 },
    });
    const { default: Book } = await import("@/app/[lang]/book/page");
    const out = await html(Book(params()));
    expect(out).toContain("data-instant-booking");
    expect(out).toContain(reservationWords("et").submit);
    expect(out).toContain('name="email"');
    expect(out).toContain("required");
    // An instant booking is not "only a request".
    expect(out).not.toContain("broneeringusoov, mitte kinnitatud broneering");
  });

  it("keeps the provider link in provider mode", async () => {
    withLocation({
      mode: "provider",
      reservations: { instant: false, max_party: null },
    });
    const { default: Book } = await import("@/app/[lang]/book/page");
    const out = await html(Book(params()));
    expect(out).toContain("https://book.example.com/test");
    expect(out).not.toContain("data-instant-booking");
    expect(out).not.toContain('name="party_size"');
  });

  it("uses the site-level capability when the location has none", async () => {
    stubApi({
      ...ROUTES_OK,
      "/site": {
        body: {
          ...FULL_SITE,
          reservations: { instant: true, max_party: null },
        },
      },
    });
    const { default: Book } = await import("@/app/[lang]/book/page");
    expect(await html(Book(params()))).toContain("data-instant-booking");
  });
});
