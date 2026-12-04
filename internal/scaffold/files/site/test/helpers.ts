import { vi } from "vitest";

export const API_URL = "http://api.test/v1";
export const SECRET = "REPLACE_ME_site_secret";

export const SITE = {
  name: "Kohvik Test",
  status: "live",
  timezone: "Europe/Tallinn",
  default_lang: "et",
  languages: ["et", "en"],
  contact: { phone: null, email: null, address: null },
  booking_mode: null,
  reopen_on: null,
  logo: null,
};

export interface Call {
  url: URL;
  headers: Record<string, string>;
  init?: RequestInit;
}

/** Stubs global `fetch`. `routes` maps an API path (after /v1) to a status and body. */
export function stubApi(routes: Record<string, { status?: number; body: unknown }>) {
  const calls: Call[] = [];
  const fn = vi.fn(async (input: URL | string | Request, init?: RequestInit) => {
    const url = new URL(input instanceof Request ? input.url : String(input));
    calls.push({ url, headers: { ...(init?.headers as Record<string, string>) }, init });
    const hit = routes[url.pathname.replace(/^\/v1/, "")];
    if (!hit) return new Response(JSON.stringify({ title: "nope", status: 404 }), { status: 404 });
    return new Response(JSON.stringify(hit.body), {
      status: hit.status ?? 200,
      headers: { "content-type": "application/json" },
    });
  });
  vi.stubGlobal("fetch", fn);
  return calls;
}

export function stubSiteEnv() {
  vi.stubEnv("LAUDRO_API_URL", API_URL);
  vi.stubEnv("LAUDRO_SITE_SECRET", SECRET);
  vi.stubEnv("SITE_URL", "http://site.test");
}
