import { absoluteUrl, restaurantJsonLd } from "@laudrohq/site-kit";
import type { Metadata } from "next";
import { ContactForm } from "@/components/ContactForm";
import { ContactInfo } from "@/components/ContactInfo";
import { JsonLd } from "@/components/JsonLd";
import { LunchIfToday } from "@/components/LunchIfToday";
import { LunchToday } from "@/components/LunchToday";
import { OpeningHours } from "@/components/OpeningHours";
import { SiteNav } from "@/components/SiteNav";
import { getHours, getLunch, getMainLocation, getSite, getToday } from "@/lib/data";
import { fullAddress } from "@/lib/address";
import { siteUrl } from "@/lib/env";
import { type LangParams, textsFor } from "@/lib/lang";
import { langOf, siteMessages } from "@/lib/site-langs";
import { pageMeta } from "@/lib/meta";
import { href, hrefs, pageLabel } from "@/lib/routes";

export async function generateMetadata({ params }: LangParams): Promise<Metadata> {
  const lang = await langOf(params);
  const site = await getSite(lang);
  const loc = await getMainLocation(lang);
  return {
    ...pageMeta(lang, hrefs("home", site), {
      siteName: site.name,
      site,
      description: loc?.address ?? null,
    }),
    title: { absolute: site.name },
  };
}

export default async function HomePage({ params }: LangParams) {
  const lang = await langOf(params);
  const t = textsFor(lang);
  const [site, location, hours, lunch, today] = await Promise.all([
    getSite(lang),
    getMainLocation(lang),
    getHours(lang),
    getLunch(lang),
    getToday(),
  ]);
  const phone = location?.phone ?? site.contact.phone;
  return (
    <>
      <SiteNav lang={lang} alt={hrefs("home", site)} />
      <main>
        <h1>{site.name}</h1>
        {site.short_name && site.short_name !== site.name ? <p>{site.short_name}</p> : null}
        {site.logo ? (
          // eslint-disable-next-line @next/next/no-img-element -- plain img on purpose
          <img src={site.logo.url} alt={site.logo.alt ?? site.name} />
        ) : null}
        {Object.keys(site.brand).length > 0 ? (
          <dl>
            {Object.entries(site.brand).map(([k, v]) => (
              <div key={k}>
                <dt>{k}</dt>
                <dd>{v}</dd>
              </div>
            ))}
          </dl>
        ) : null}

        <section>
          <h2>{location?.name && location.name !== site.name ? location.name : t.visit}</h2>
          <ContactInfo
            lang={lang}
            address={location ? fullAddress(location, lang) : site.contact.address}
            phone={phone}
            email={location?.email ?? site.contact.email}
            mapUrl={location?.google_maps_url}
            social={site.social_links}
          />
        </section>

        {hours ? <OpeningHours hours={hours} lang={lang} today={today} /> : null}
        <LunchIfToday
          date={lunch.date}
          timezone={site.timezone}
          fallback={
            <section>
              <h2>{t.lunchToday}</h2>
              <p>
                <a href={href("lunch", lang, site)}>{t.lunchWholeWeek}</a>
              </p>
            </section>
          }
        >
          <LunchToday
            lunch={lunch}
            lang={lang}
            title={t.lunchToday}
            fullWeek={
              <p>
                <a href={href("lunch", lang, site)}>{t.lunchWholeWeek}</a>
              </p>
            }
          />
        </LunchIfToday>

        <nav aria-label={t.visit}>
          <ul>
            <li>
              <a href={href("menu", lang, site)}>{t.heroMenu}</a>
            </li>
            <li>
              <a href={href("book", lang, site)}>{t.heroBook}</a>
            </li>
            <li>
              <a href={href("events", lang, site)}>{pageLabel("events", lang)}</a>
            </li>
          </ul>
          {/* CMS pages live at /<key>. The API has no list of them: link yours here. */}
        </nav>

        <section>
          <h2>{t.contactTitle}</h2>
          <ContactForm lang={lang} messages={siteMessages(lang)} phone={phone} />
        </section>
      </main>
      <JsonLd
        data={restaurantJsonLd({
          site,
          location,
          hours,
          url: absoluteUrl(siteUrl(), href("home", lang, site)),
          siteUrl: absoluteUrl(siteUrl(), "/"),
          menuUrl: absoluteUrl(siteUrl(), href("menu", lang, site)),
          image: site.logo?.url,
        })}
      />
    </>
  );
}
