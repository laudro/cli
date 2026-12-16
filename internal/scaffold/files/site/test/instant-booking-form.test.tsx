// @vitest-environment happy-dom
// InstantBookingForm in a DOM: success, a taken time, idempotent retry and the fallbacks.
import { reservationWords } from "@laudrohq/site-kit";
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { addDays, isoDateIn } from "@laudrohq/site-kit";
import { BookingForm } from "@/components/BookingForm";
import { InstantBookingForm } from "@/components/InstantBookingForm";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const LOC = "a0000000-0000-4000-8000-000000000010";
const TZ = "Europe/Tallinn";
const DAY = addDays(isoDateIn(TZ), 3);
const booking = {
  location_id: LOC,
  mode: "request",
  provider: null,
  provider_url: null,
  min_party: 1,
  max_party: 12,
  min_lead_minutes: 0,
  max_days_ahead: 30,
  confirm_text: null,
  phone: "+372 5555 0000",
  booking_hours: [],
  booking_hours_kind: "booking",
  lang_fallback: false,
  reservations: { instant: true, max_party: 6 },
} as never;
const days = [{ iso: DAY, label: "Day", closed: false }];
const AVAIL = {
  date: DAY,
  party_size: 2,
  timezone: TZ,
  times: [
    { time: "18:00", start: `${DAY}T15:00:00.000Z` },
    { time: "19:00", start: `${DAY}T16:00:00.000Z` },
  ],
  policy: { duration_minutes: 90, cancellation_text: null },
  instant: true,
};
const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });

type Handler = (key: string, body: Record<string, unknown>) => Response | Promise<Response>;
let posts: { key: string; body: Record<string, unknown> }[];
let reservation: Handler;
let avail: () => Response;
let root: Root;
let host: HTMLElement;

beforeEach(() => {
  vi.useFakeTimers();
  posts = [];
  avail = () => json(AVAIL);
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: string, init?: RequestInit) => {
      const url = String(input);
      if (url.startsWith("/api/form-token")) return json({ t: "1.tok" });
      if (url.startsWith("/api/reservations/availability")) return avail();
      if (url.startsWith("/api/booking-times")) return json({ times: ["18:00", "19:00"], closed: false });
      if (url === "/api/reservations") {
        const key = (init?.headers as Record<string, string>)["idempotency-key"] ?? "";
        const body = JSON.parse(String(init?.body)) as Record<string, unknown>;
        posts.push({ key, body });
        return reservation(key, body);
      }
      throw new Error(`unexpected ${url}`);
    }),
  );
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const flush = async (ms = 0) => {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
};
function mount(fallback: ReactNode = <form data-testid="request-form" />) {
  act(() => {
    root.render(
      <InstantBookingForm
        lang="en"
        days={days}
        timeZone={TZ}
        booking={booking}
        fallback={fallback}
      />,
    );
  });
}
function setValue(name: string, value: string) {
  const el = host.querySelector<HTMLInputElement | HTMLSelectElement>(`[name="${name}"]`);
  if (!el) return; // The form was replaced by the request form.
  // The native setter, so React sees the change (it tracks the value on the element itself).
  Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), "value")!.set!.call(el, value);
  act(() => {
    el.dispatchEvent(
      new Event(el.tagName === "SELECT" ? "change" : "input", {
        bubbles: true,
      }),
    );
  });
}
async function fill(party = "2", fallback?: ReactNode) {
  mount(fallback);
  await flush();
  setValue("date", DAY);
  setValue("party_size", party);
  await flush();
  setValue("time", "19:00");
  setValue("name", "Test Guest");
  setValue("email", "guest@example.com");
  setValue("phone", "+372 5000 0000");
}
async function submit() {
  act(() => {
    host
      .querySelector("form")!
      .dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  });
  await flush(8000);
}
const words = reservationWords("en");

describe("InstantBookingForm", () => {
  it("shows the free times and confirms with a reference", async () => {
    reservation = () => json({ status: "confirmed", reference: "R-77", id: "x" }, 201);
    await fill();
    expect(host.textContent).toContain("18:00");
    await submit();
    expect(posts).toHaveLength(1);
    expect(posts[0]?.body).toMatchObject({
      location_id: LOC,
      date: DAY,
      time: "19:00",
      party_size: 2,
      email: "guest@example.com",
      t: "1.tok",
    });
    expect(host.textContent).toContain(words.confirmed("R-77"));
  });

  it("offers alternative times when the slot is taken and keeps the input", async () => {
    reservation = () =>
      json(
        {
          error: "slot_taken",
          alternatives: [{ time: "19:30", start: `${DAY}T16:30:00.000Z` }],
        },
        409,
      );
    await fill();
    await submit();
    expect(host.textContent).toContain(words.slotTaken);
    // The label is the instant in the restaurant's timezone.
    expect(host.querySelectorAll("button[type=button]")).toHaveLength(1);
    expect(host.querySelector<HTMLInputElement>('[name="name"]')?.value).toBe("Test Guest");
  });

  it("reuses the Idempotency-Key on a network retry and never books twice", async () => {
    let n = 0;
    reservation = () => {
      n += 1;
      if (n <= 2) throw new TypeError("network");
      return json({ status: "confirmed", reference: "R-9", id: "x" }, 201);
    };
    await fill();
    await submit();
    // Both automatic attempts failed: outcome unknown, the guest is told, not "confirmed".
    expect(posts.map((p) => p.key)).toHaveLength(2);
    expect(host.textContent).not.toContain("R-9");
    expect(host.textContent).toContain(words.tryAgain);
    expect(host.textContent).toContain("+372");
    await submit();
    const keys = new Set(posts.map((p) => p.key));
    expect(keys.size).toBe(1);
    expect(host.textContent).toContain(words.confirmed("R-9"));
  });

  it("falls back to the request form when instant booking is unavailable", async () => {
    reservation = () => json({ error: "unavailable" }, 409);
    await fill();
    await submit();
    expect(host.querySelector('[data-testid="request-form"]')).toBeTruthy();
    expect(host.textContent).toContain(words.unavailable);
  });

  it("falls back to the request form for a party over the maximum", async () => {
    await fill("9");
    expect(host.querySelector('[data-testid="request-form"]')).toBeTruthy();
    expect(host.textContent).toContain(words.tooLarge);
    expect(posts).toHaveLength(0);
  });

  it("shows the request form when the availability answer says instant is off", async () => {
    avail = () => json({ ...AVAIL, times: [], instant: false });
    await fill();
    expect(host.querySelector('[data-testid="request-form"]')).toBeTruthy();
    expect(host.textContent).toContain(words.unavailable);
  });
});

describe("the request form after a fallback", () => {
  const request = <BookingForm lang="en" days={days} timeZone={TZ} booking={booking} />;
  async function expectFilled(party: string) {
    await flush(50);
    const forms = host.querySelectorAll("form");
    const f = forms[forms.length - 1]!;
    const v = (n: string) => f.querySelector<HTMLInputElement>(`[name="${n}"]`)?.value;
    expect(v("date")).toBe(DAY);
    expect(v("party_size")).toBe(party);
    expect(v("time")).toBe("19:00");
    expect(v("name")).toBe("Test Guest");
    expect(v("email")).toBe("guest@example.com");
    expect(v("phone")).toBe("+372 5000 0000");
  }

  it("opens filled when the party is over the instant maximum", async () => {
    await fill("2", request);
    setValue("party_size", "9");
    await expectFilled("9");
  });

  it("opens filled when instant booking is unavailable", async () => {
    reservation = () => json({ error: "unavailable" }, 409);
    await fill("2", request);
    await submit();
    await expectFilled("2");
  });
});
