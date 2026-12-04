import { splitLocale } from "@laudrohq/site-kit";
import { NextResponse, type NextRequest } from "next/server";
import { resolvePublic } from "./lib/routes";
import { getSiteLangs } from "./lib/site-langs";

/**
 * The default language of the site (`default_lang` of `GET /v1/site`) lives at the root, every
 * other served language under `/<code>`. Pages render from `app/[lang]/`, so a public path is
 * rewritten to `/<lang>/...`. `/<code>/...` is a language only when the site serves it and it is
 * not the default; any other path is the default language. Typing `/<default>/...` redirects to
 * the clean URL.
 */
export async function proxy(req: NextRequest) {
  const { pathname } = req.nextUrl;
  const url = req.nextUrl.clone();
  const { defaultLang, served } = await getSiteLangs();
  const { lang, path, redirect } = splitLocale(pathname, { defaultLang, served });
  if (redirect !== undefined) {
    url.pathname = redirect;
    return NextResponse.redirect(url, 308);
  }
  const target = resolvePublic(lang, path, defaultLang);
  if ("redirect" in target) {
    url.pathname = target.redirect;
    return NextResponse.redirect(url, 308);
  }
  url.pathname = target.rewrite;
  // The closed notice answers 503: crawlers and uptime checks must not take it for a page.
  if (path === "/closed") return NextResponse.rewrite(url, { status: 503 });
  return NextResponse.rewrite(url);
}

export const config = {
  // Everything except API routes, Next.js assets and files with an extension (sitemap.xml, robots.txt, llms.txt).
  matcher: ["/((?!api/|_next/|.*\\.[a-z0-9]+$).*)"],
};
