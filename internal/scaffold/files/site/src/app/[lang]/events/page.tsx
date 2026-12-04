import { packagePriceLabel } from "@laudrohq/site-kit";
import type { Metadata } from "next";
import { EventRequestForm } from "@/components/EventRequestForm";
import { SiteNav } from "@/components/SiteNav";
import { getMainLocation, getPackages, getSite, getToday } from "@/lib/data";
import { type LangParams, textsFor } from "@/lib/lang";
import { langOf, siteMessages } from "@/lib/site-langs";
import { pageMeta } from "@/lib/meta";
import { hrefs } from "@/lib/routes";

export async function generateMetadata({ params }: LangParams): Promise<Metadata> {
  const lang = await langOf(params);
  const site = await getSite(lang);
  return pageMeta(lang, hrefs("events", site), {
    siteName: site.name,
    site,
    title: textsFor(lang).eventsTitle,
  });
}

export default async function EventsPage({ params }: LangParams) {
  const lang = await langOf(params);
  const t = textsFor(lang);
  const [site, location, packages, today] = await Promise.all([
    getSite(lang),
    getMainLocation(lang),
    getPackages(lang),
    getToday(),
  ]);
  return (
    <>
      <SiteNav lang={lang} alt={hrefs("events", site)} />
      <main>
        <h1>{t.eventsTitle}</h1>
        <p>{t.eventsIntro}</p>
        {packages.length === 0 ? <p>{t.packageNone}</p> : null}
        <ul>
          {packages.map((pk) => {
            const price = packagePriceLabel(pk, lang);
            return (
              <li key={pk.id}>
                <h2>{pk.name}</h2>
                {pk.description ? <p>{pk.description}</p> : null}
                {pk.min_guests !== null || pk.max_guests !== null ? (
                  <p>
                    {t.guests}: {pk.min_guests ?? ""}–{pk.max_guests ?? ""}
                  </p>
                ) : null}
                {price ? (
                  <p>
                    {t.packagePrice}: {price}
                  </p>
                ) : null}
              </li>
            );
          })}
        </ul>
        <EventRequestForm
          lang={lang}
          messages={siteMessages(lang)}
          today={today}
          packages={packages}
          locationId={location?.id}
          phone={site.contact.phone}
        />
      </main>
    </>
  );
}
