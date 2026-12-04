import { buildSitemap } from "@laudrohq/site-kit";
import type { MetadataRoute } from "next";
import { siteUrl } from "@/lib/env";
import { getLaudro } from "@/lib/laudro";
import { sitemapPaths } from "@/lib/routes";
import { getSiteLangs } from "@/lib/site-langs";

// Keep this equal to `revalidate` in `src/lib/laudro.ts`.
export const revalidate = 600;

// Every page of PAGES, fixed and CMS. A CMS page with no PAGES entry must be added by hand to
// `routes`, because the API has no list of CMS pages yet.
// While the restaurant is paused, only the home page is listed.
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const [site, { defaultLang, served }] = await Promise.all([
    getLaudro()
      ?.site()
      .catch(() => null),
    getSiteLangs(),
  ]);
  const paused = site?.status === "paused";
  const all = sitemapPaths({ default_lang: defaultLang, languages: served });
  return buildSitemap({
    baseUrl: siteUrl(),
    defaultLang,
    routes: (paused ? all.slice(0, 1) : all).map((p) => ({ paths: p })),
    langs: served,
  });
}
