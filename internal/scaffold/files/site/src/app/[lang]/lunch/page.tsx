import { LaudroApiError } from "@laudrohq/sdk/next";
import {
  addIsoWeeks,
  hasLunchFrom,
  hasLunchOffer,
  isoWeek,
  lunchDayLabel,
  lunchEmpty,
} from "@laudrohq/site-kit";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { LunchOfferView } from "@/components/LunchToday";
import { SiteNav } from "@/components/SiteNav";
import { getLunchWeek, getSite, getToday } from "@/lib/data";
import { type LangParams, weekLabel, textsFor } from "@/lib/lang";
import { langOf } from "@/lib/site-langs";
import { pageMeta } from "@/lib/meta";
import { href, hrefs } from "@/lib/routes";

// The page reads `?week=`, so it cannot be built ahead of time.
export const dynamic = "force-dynamic";

export async function generateMetadata({ params }: LangParams): Promise<Metadata> {
  const lang = await langOf(params);
  const site = await getSite(lang);
  return pageMeta(lang, hrefs("lunch", site), {
    siteName: site.name,
    site,
    title: textsFor(lang).lunchTitle,
  });
}

export default async function LunchPage({
  params,
  searchParams,
}: LangParams & { searchParams: Promise<{ week?: string }> }) {
  const lang = await langOf(params);
  const t = textsFor(lang);
  const requested = (await searchParams).week;
  const [site, today] = await Promise.all([getSite(lang), getToday()]);
  let week = requested ?? isoWeek(new Date(), site.timezone);
  let lunch;
  let movedOn = false;
  try {
    lunch = await getLunchWeek(lang, week);
    // No `?week=` and no lunch from today on (a weekend): show the next week.
    if (requested === undefined && !hasLunchFrom(lunch, today)) {
      week = addIsoWeeks(week, 1);
      movedOn = true;
      lunch = await getLunchWeek(lang, week);
    }
  } catch (e) {
    // The API refuses a bad week with status 400.
    if (e instanceof LaudroApiError && e.status === 400) notFound();
    throw e;
  }
  const base = href("lunch", lang, site);
  const days = lunch.days.filter(hasLunchOffer);
  const empty = lunchEmpty(lunch, lang, { week: true });
  return (
    <>
      <SiteNav lang={lang} alt={hrefs("lunch", site)} />
      <main>
        <h1>{t.lunchTitle}</h1>
        <p>{weekLabel(week, days, lang)}</p>
        {movedOn ? <p>{t.lunchMovedOn}</p> : null}
        {days.length === 0 ? (
          <>
            <p>{empty.message}</p>
            {empty.next ? <p>{empty.next}</p> : null}
          </>
        ) : (
          days.map((day) => (
            <section key={day.date}>
              <h2>{lunchDayLabel(day.date, lang)}</h2>
              {day.offer ? <LunchOfferView offer={day.offer} lang={lang} /> : null}
            </section>
          ))
        )}
        <nav aria-label={t.lunchTitle}>
          <ul>
            <li>
              <a href={`${base}?week=${addIsoWeeks(week, -1)}`}>{t.lunchPrevWeek}</a>
            </li>
            <li>
              <a href={`${base}?week=${addIsoWeeks(week, 1)}`}>{t.lunchNextWeek}</a>
            </li>
          </ul>
        </nav>
      </main>
    </>
  );
}
