// The two instant reservation routes call the SDK with the site secret on the server only.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SECRET, stubApi, stubSiteEnv } from "./helpers";

beforeEach(() => {
  stubSiteEnv();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

const LOC = "a0000000-0000-4000-8000-000000000010";
const body = {
  location_id: LOC,
  date: "2030-06-08",
  time: "19:00",
  party_size: 2,
  name: "Test Guest",
  email: "guest@example.com",
  lang: "en",
  t: "1.abc",
  hp: "",
};
const post = (headers: Record<string, string> = { "idempotency-key": "key-12345678" }) =>
  new Request("http://site.test/api/reservations", {
    method: "POST",
    body: JSON.stringify(body),
    headers: { "content-type": "application/json", ...headers },
  });

describe("POST /api/reservations", () => {
  it("sends the browser's Idempotency-Key to the API and answers without the secret", async () => {
    const calls = stubApi({
      "/reservations": {
        status: 201,
        body: {
          id: "a0000000-0000-4000-8000-0000000000aa",
          status: "confirmed",
          reference: "R-1",
        },
      },
    });
    const { POST } = await import("@/app/api/reservations/route");
    const res = await POST(post());
    expect(res.status).toBe(201);
    expect(await res.json()).toMatchObject({
      status: "confirmed",
      reference: "R-1",
    });
    expect(calls).toHaveLength(1);
    const h = Object.fromEntries(
      Object.entries(calls[0]?.headers ?? {}).map(([k, v]) => [k.toLowerCase(), v]),
    );
    expect(h["idempotency-key"]).toBe("key-12345678");
    expect(h["authorization"]).toBe(`Bearer ${SECRET}`);
    expect(JSON.stringify([...res.headers])).not.toContain(SECRET);
  });

  it("refuses a post without an Idempotency-Key and never calls the API", async () => {
    const calls = stubApi({});
    const { POST } = await import("@/app/api/reservations/route");
    const res = await POST(post({}));
    expect(res.status).toBe(400);
    expect(calls).toHaveLength(0);
  });
});

describe("GET /api/reservations/availability", () => {
  it("returns the free times and never the secret", async () => {
    const answer = {
      date: "2030-06-08",
      party_size: 2,
      timezone: "Europe/Tallinn",
      times: [{ time: "19:00", start: "2030-06-08T16:00:00.000Z" }],
      policy: { duration_minutes: 90, cancellation_text: null },
      instant: true,
    };
    const calls = stubApi({ "/reservations/availability": { body: answer } });
    const { GET } = await import("@/app/api/reservations/availability/route");
    const res = await GET(
      new Request(
        `http://site.test/api/reservations/availability?date=2030-06-08&party_size=2&location_id=${LOC}`,
      ),
    );
    expect(res.status).toBe(200);
    expect(await res.json()).toMatchObject({ times: answer.times });
    expect(res.headers.get("cache-control")).toContain("no-store");
    expect(calls[0]?.url.searchParams.get("date")).toBe("2030-06-08");
    expect(JSON.stringify([...res.headers])).not.toContain(SECRET);
  });
});
