import { type SiteLang } from "@laudrohq/site-kit";
import { siteDictionary } from "@/lib/site-langs";
import { getPage, getSite } from "@/lib/data";
import { enabledLangs } from "@/lib/site-langs";
import { NAV_PAGES, navLinks, pageHrefs } from "@/lib/routes";

/** Links to the fixed pages and to the same page in every language. */
export async function SiteNav({
  lang,
  alt,
}: {
  lang: SiteLang;
  /** This page in every language, from `hrefs()` or `pageHrefs()`. */
  alt: Record<SiteLang, string>;
}) {
  const site = await getSite(lang);
  const langs = enabledLangs(site);
  const pages = (await Promise.all(NAV_PAGES.map((key) => getPage(key, lang)))).flatMap(
    (page, i) => {
      const key = NAV_PAGES[i];
      return page && key ? [{ key, title: page.title }] : [];
    },
  );
  return (
    <header>
      <nav aria-label={siteDictionary(lang).mainNav}>
        <ul>
          {navLinks(lang, site).map((l) => (
            <li key={l.key}>
              <a href={l.href}>{l.label}</a>
            </li>
          ))}
          {pages.map((p) => (
            <li key={p.key}>
              <a href={pageHrefs(p.key, site)[lang]}>{p.title}</a>
            </li>
          ))}
        </ul>
      </nav>
      {langs.length > 1 ? (
        <nav aria-label={siteDictionary(lang).language}>
          <ul>
            {langs.map((l) => (
              <li key={l}>
                <a
                  href={alt[l]}
                  hrefLang={l}
                  lang={l}
                  aria-current={l === lang ? "page" : undefined}
                >
                  {siteDictionary(l).langName}
                </a>
              </li>
            ))}
          </ul>
        </nav>
      ) : null}
    </header>
  );
}
