import {
  localePath,
  routeMap,
  type RouteMap,
  type SiteLang,
  type SiteLanguages,
} from "@laudrohq/site-kit";

/**
 * Every page of the site, in one list. Add a page here and nothing else in the routing.
 *
 * Each page has one path, the same in every language: the default language is at `/`, every other
 * language under `/<code>/` (`/fi/menu`). That is the site kit's default route map (`routeMap`).
 *
 * - `key`: the page key. A page with a `internal` folder is a fixed page; one without is a CMS
 *   page (its text comes from the Laudro CMS and the `[...slug]` route renders it).
 * - `slug`: public path, without the language prefix (`/` is the home page). For a CMS page it is
 *   the slug without the leading `/`.
 * - `label`: nav text per language of a fixed page. A language with no label gets English.
 * - `internal`: folder under `app/[lang]/` that renders a fixed page (`""` is the home page).
 * - `nav`: show the page in the main navigation. A CMS page shows only when it is published.
 */
export type Page = {
  key: string;
  slug: string;
  label?: Partial<Record<SiteLang, string>>;
  internal?: string;
  nav: boolean;
};

// Restart `next dev` after you edit PAGES (the proxy reads it at start).
export const PAGES = [
  {
    key: "home",
    slug: "/",
    label: { et: "Avaleht", en: "Home" },
    internal: "",
    nav: true,
  },
  {
    key: "menu",
    slug: "/menu",
    label: { et: "Menüü", en: "Menu" },
    internal: "/menu",
    nav: true,
  },
  {
    key: "lunch",
    slug: "/lunch",
    label: { et: "Päevapakkumine", en: "Lunch" },
    internal: "/lunch",
    nav: true,
  },
  {
    key: "book",
    slug: "/book",
    label: { et: "Broneeri laud", en: "Book a table" },
    internal: "/book",
    nav: true,
  },
  {
    key: "events",
    slug: "/events",
    label: { et: "Üritused", en: "Events" },
    internal: "/events",
    nav: true,
  },
  // A CMS page: the page `meist` is served at `/about` and `/fi/about`.
  { key: "meist", slug: "about", nav: true },
] as const satisfies readonly Page[];

/** The key of a fixed page (one with an `internal` folder), derived from `PAGES`. */
export type RouteKey = Extract<(typeof PAGES)[number], { internal: string }>["key"];

/** What the route functions need of the site: `default_lang` and `languages` of `site()`. */
export type RouteSite = SiteLanguages;

const fixed = (pages: readonly Page[]) => pages.filter((p) => p.internal !== undefined);
const cms = (pages: readonly Page[]) => pages.filter((p) => p.internal === undefined);
const pathOf = (p: Page) => (p.internal === undefined ? `/${p.slug}` : p.slug);

/** The route map of the site: every page of the list in every language of `site.languages`. */
export function routesFor(site: RouteSite, pages: readonly Page[] = PAGES): RouteMap {
  return routeMap({
    defaultLang: site.default_lang,
    languages: site.languages,
    pages: pages.map((p) => ({ key: p.key, path: pathOf(p) })),
  });
}

/** Link to a fixed page: `href("book", "fi", site)` is `/fi/book`; the default language has none. */
export function href(key: RouteKey, lang: SiteLang, site: RouteSite): string {
  return routesFor(site).path(fixedPage(key).key, lang);
}

function fixedPage(key: string, pages: readonly Page[] = PAGES): Page {
  const page = fixed(pages).find((p) => p.key === key);
  if (!page) {
    throw new Error(
      `Unknown page key "${key}". If you just added it to PAGES while next dev runs, restart next dev. Otherwise add it to PAGES in src/lib/routes.ts.`,
    );
  }
  return page;
}

/** The page in every language, for the language switcher and hreflang. */
export function hrefs(key: RouteKey, site: RouteSite): Record<SiteLang, string> {
  return routesFor(site).paths(fixedPage(key).key);
}

/** CMS page keys linked in the main navigation, in order. Linked only when the page is published. */
export function navPageKeys(pages: readonly Page[] = PAGES): string[] {
  return cms(pages)
    .filter((p) => p.nav)
    .map((p) => p.key);
}
export const NAV_PAGES: readonly string[] = navPageKeys();

/** Nav text of a fixed page: the label of the language, else English, else the key. */
export function pageLabel(key: string, lang: SiteLang, pages: readonly Page[] = PAGES): string {
  const label = pages.find((p) => p.key === key)?.label;
  return label?.[lang] ?? label?.en ?? key;
}

/** Links of the fixed pages in the main navigation. */
export function navLinks(
  lang: SiteLang,
  site: RouteSite,
  pages: readonly Page[] = PAGES,
): { key: string; href: string; label: string }[] {
  const map = routesFor(site, pages);
  return fixed(pages)
    .filter((p) => p.nav)
    .map((p) => ({
      key: p.key,
      href: map.path(p.key, lang),
      label: pageLabel(p.key, lang, pages),
    }));
}

/** The slug a CMS page has (the key itself when it is not listed). */
export function pageSlug(key: string, pages: readonly Page[] = PAGES): string {
  return cms(pages).find((p) => p.key === key)?.slug ?? key;
}

/** The CMS page key behind a slug (the slug itself when it is not listed). */
export function pageKeyFromSlug(slug: string, pages: readonly Page[] = PAGES): string {
  return cms(pages).find((p) => p.slug === slug)?.key ?? slug;
}

/** A CMS page lives at `/<slug>` and `/<code>/<slug>`. */
export function pageHrefs(
  key: string,
  site: RouteSite,
  pages: readonly Page[] = PAGES,
): Record<SiteLang, string> {
  const map = routeMap({
    defaultLang: site.default_lang,
    languages: site.languages,
    pages: [{ key, path: `/${pageSlug(key, pages)}` }],
  });
  return map.paths(key);
}

/** Paths for the sitemap: every page of the list, fixed and CMS, in list order. */
export function sitemapPaths(
  site: RouteSite,
  pages: readonly Page[] = PAGES,
): Record<SiteLang, string>[] {
  const map = routesFor(site, pages);
  return pages.map((p) => map.paths(p.key));
}

/**
 * Links for /llms.txt: every page of the list (the same set as the sitemap), with its title.
 * A fixed page uses its label; a CMS page uses its CMS title from `titles` (key to title), else its key.
 */
export function llmsLinks(
  pages: readonly Page[] = PAGES,
  lang: SiteLang,
  site: RouteSite,
  titles: Readonly<Record<string, string>> = {},
): { title: string; href: string }[] {
  const map = routesFor(site, pages);
  return pages.map((p) => ({
    title: p.label ? pageLabel(p.key, lang, pages) : (titles[p.key] ?? p.key),
    href: map.path(p.key, lang),
  }));
}

/**
 * Where the proxy sends a public path (already without the language prefix). A known path is
 * rewritten to its folder; the folder path of a page whose slug differs redirects to the slug;
 * anything else goes to the CMS catch-all.
 */
export function resolvePublic(
  lang: SiteLang,
  path: string,
  defaultLang: string,
  pages: readonly Page[] = PAGES,
): { rewrite: string } | { redirect: string } {
  const list = fixed(pages);
  for (const p of list) {
    if (p.slug === path) return { rewrite: `/${lang}${p.internal}` };
  }
  for (const p of list) {
    if (p.internal !== "" && p.internal === path)
      return { redirect: localePath(lang, p.slug, defaultLang) };
  }
  return { rewrite: `/${lang}${path === "/" ? "" : path}` };
}
