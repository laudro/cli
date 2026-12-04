import {
  addDays,
  addIsoWeeks,
  buildLlmsTxt,
  hasLunchFrom,
  isoDateIn,
  isoWeek,
  word,
} from "@laudrohq/site-kit";
import { closedCopy } from "@/lib/paused";
import { getLaudro } from "@/lib/laudro";
import { HOURS_DAYS } from "@/lib/data";
import { siteUrl } from "@/lib/env";
import { formatPhone } from "@/lib/phone";
import { PAGES, href, llmsLinks } from "@/lib/routes";
import { getSiteLangs } from "@/lib/site-langs";

// Keep this equal to `revalidate` in `src/lib/laudro.ts`.
export const revalidate = 600;

/** A plain-text summary for AI assistants: hours, menu, lunch and how to book. */
export async function GET(): Promise<Response> {
  const laudro = getLaudro();
  if (!laudro) return new Response("Not configured\n", { status: 503 });
  try {
    // The default language of the restaurant, at the root.
    const { defaultLang: lang, served } = await getSiteLangs();
    const site = await laudro.site({ lang });
    const routeSite = { default_lang: lang, languages: served };
    if (site.status === "paused") {
      // The API answers only the site call while paused.
      const { title, reopens } = closedCopy(lang, site.reopen_on);
      const text = [`# ${site.name}`, "", title, ...(reopens ? [reopens] : [])].join("\n");
      return new Response(`${text}\n`, {
        headers: { "content-type": "text/plain; charset=utf-8" },
      });
    }
    const today = isoDateIn(site.timezone);
    const week = isoWeek(new Date(), site.timezone);
    const [locations, hours, menus, thisWeek, booking] = await Promise.all([
      laudro.locations({ lang }),
      laudro.hours({ from: today, to: addDays(today, HOURS_DAYS - 1), lang }),
      laudro.menus({ lang }),
      laudro.lunch({ week, lang }),
      laudro.booking({ lang }),
    ]);
    // Like the lunch page: the next day with lunch, this week or else next week (a weekend).
    const lunchWeek = hasLunchFrom(thisWeek, today)
      ? thisWeek
      : await laudro.lunch({ week: addIsoWeeks(week, 1), lang });
    const day = lunchWeek.days.find((d) => d.date >= today && d.offer && d.offer.items.length > 0);
    const lunch = day
      ? {
          date: day.date,
          location_id: lunchWeek.location_id,
          offer: day.offer,
          next_date: null,
          lang,
        }
      : null;
    const body = buildLlmsTxt({
      baseUrl: siteUrl(),
      lang,
      site,
      location: locations.locations[0] ?? null,
      hours: hours.locations[0] ?? null,
      menus: menus.menus,
      lunch,
      booking,
      formatPhone,
      links: {
        menu: href("menu", lang, site),
        booking: href("book", lang, site),
        events: href("events", lang, site),
      },
    });
    const base = siteUrl();
    const pages = llmsLinks(PAGES, lang, routeSite)
      .map((l) => `- ${l.title}: ${base}${l.href === "/" ? "" : l.href}`)
      .join("\n");
    const text = `${body.trimEnd()}\n\n## ${word(lang, "llms.pages")}\n\n${pages}\n`;
    return new Response(text, { headers: { "content-type": "text/plain; charset=utf-8" } });
  } catch {
    return new Response("Temporarily unavailable\n", {
      status: 503,
      headers: { "retry-after": "60" },
    });
  }
}
