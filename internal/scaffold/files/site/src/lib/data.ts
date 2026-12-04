import "server-only";
import { LaudroApiError, type LaudroClient, type LunchWeekResponse } from "@laudrohq/sdk/next";
import { addDays, isoDateIn, localePath, type SiteLang } from "@laudrohq/site-kit";
import { getPreviewAwareClient } from "@laudrohq/site-kit/server";
import { redirect } from "next/navigation";
import { cache } from "react";
import { isPausedError } from "./paused";
import { getLaudro } from "./laudro";

/** The API client for this request: a preview client while Draft Mode is on. */
const client = cache(async (): Promise<LaudroClient> => {
  const base = getLaudro();
  if (!base) throw new Error("Set LAUDRO_API_URL and LAUDRO_SITE_SECRET (see .env.example).");
  return getPreviewAwareClient(base);
});

/**
 * Runs an API call. If the restaurant was paused after the site call, send the visitor to the
 * closed page instead of crashing. Other errors pass through.
 */
async function open<T>(lang: SiteLang, fn: (c: LaudroClient) => Promise<T>): Promise<T> {
  try {
    return await fn(await client());
  } catch (e) {
    if (isPausedError(e)) redirect(localePath(lang, "/closed", (await getSite()).default_lang));
    throw e;
  }
}

/** `GET /v1/site`. With no `lang` it answers in the restaurant's default language. */
export const getSite = cache(async (lang?: SiteLang) =>
  (await client()).site(lang ? { lang } : undefined),
);

/** Today in the restaurant's time zone. */
export const getToday = cache(async () => isoDateIn((await getSite()).timezone));

export const getMainLocation = cache(
  async (lang: SiteLang) => (await open(lang, (c) => c.locations({ lang }))).locations[0] ?? null,
);

/** Days of opening hours the site loads and shows special days for, counted from today. */
export const HOURS_DAYS = 30;

/**
 * Hours of the main location: yesterday plus `HOURS_DAYS` days from today. Yesterday is included so
 * a night that started yesterday and runs past midnight is open now. Views start at today
 * (`specialDaysFrom`).
 */
export const getHours = cache(async (lang: SiteLang) => {
  const today = await getToday();
  const res = await open(lang, (c) =>
    c.hours({ from: addDays(today, -1), to: addDays(today, HOURS_DAYS - 1), lang }),
  );
  return res.locations[0] ?? null;
});

/**
 * Hours of the main location for the booking form: today up to `days - 1` days ahead (at most
 * 62, the API limit). The form marks closed days from them.
 */
export const getBookingHours = cache(async (lang: SiteLang, days: number) => {
  const today = await getToday();
  const res = await open(lang, (c) =>
    c.hours({ from: today, to: addDays(today, Math.min(Math.max(days, 1), 62) - 1), lang }),
  );
  return res.locations[0]?.days ?? [];
});

export const getMenus = cache(
  async (lang: SiteLang) => (await open(lang, (c) => c.menus({ lang }))).menus,
);

export const getLunch = cache(async (lang: SiteLang) => {
  const date = await getToday();
  return open(lang, (c) => c.lunch({ date, lang }));
});

/** The lunch of an ISO week (`2026-W48`), Monday to Sunday. */
export const getLunchWeek = cache(
  async (lang: SiteLang, week: string): Promise<LunchWeekResponse> =>
    open(lang, (c) => c.lunch({ week, lang })),
);

export const getBooking = cache(async (lang: SiteLang) => open(lang, (c) => c.booking({ lang })));

export const getPackages = cache(
  async (lang: SiteLang) => (await open(lang, (c) => c.packages({ lang }))).packages,
);

/** A published CMS page, or null when it does not exist. */
export const getPage = cache(async (key: string, lang: SiteLang) => {
  try {
    return await open(lang, (c) => c.page(key, { lang }));
  } catch (e) {
    if (e instanceof LaudroApiError && (e.status === 404 || e.status === 400)) return null;
    throw e;
  }
});
