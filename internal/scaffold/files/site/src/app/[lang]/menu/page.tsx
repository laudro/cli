import { absoluteUrl, menuJsonLd } from "@laudrohq/site-kit";
import type { Metadata } from "next";
import { JsonLd } from "@/components/JsonLd";
import { MenuList } from "@/components/MenuList";
import { SiteNav } from "@/components/SiteNav";
import { getMenus, getSite } from "@/lib/data";
import { siteUrl } from "@/lib/env";
import { type LangParams, textsFor } from "@/lib/lang";
import { langOf } from "@/lib/site-langs";
import { pageMeta } from "@/lib/meta";
import { href, hrefs } from "@/lib/routes";

export async function generateMetadata({ params }: LangParams): Promise<Metadata> {
  const lang = await langOf(params);
  const site = await getSite(lang);
  return pageMeta(lang, hrefs("menu", site), {
    siteName: site.name,
    site,
    title: textsFor(lang).menuTitle,
  });
}

export default async function MenuPage({ params }: LangParams) {
  const lang = await langOf(params);
  const [site, menus] = await Promise.all([getSite(lang), getMenus(lang)]);
  const url = absoluteUrl(siteUrl(), href("menu", lang, site));
  return (
    <>
      <SiteNav lang={lang} alt={hrefs("menu", site)} />
      <main>
        <h1>{textsFor(lang).menuTitle}</h1>
        {menus.length === 0 ? (
          <p>{textsFor(lang).noMenu}</p>
        ) : (
          <MenuList menus={menus} lang={lang} pageTitle={textsFor(lang).menuTitle} />
        )}
      </main>
      {menus.map((m) => (
        <JsonLd key={m.id} data={menuJsonLd(m, url)} />
      ))}
    </>
  );
}
