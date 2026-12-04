import type { Metadata } from "next";
import type { ReactNode } from "react";
import { PageViewTracker } from "@/components/PageViewTracker";
import { getSite } from "@/lib/data";
import { siteUrl } from "@/lib/env";
import { type LangParams } from "@/lib/lang";
import { langOf, warnUnservedLangs } from "@/lib/site-langs";
import { closedCopy } from "@/lib/paused";

// Pages render on the first visit and stay cached until the API webhook revalidates their
// tags. A page is re-rendered at most every 10 minutes, but the first visit after that still gets
// the old page while the new one renders (stale-while-revalidate). So anything that depends on
// today's date (open now, today's hours, bookable days) is computed in the browser: see
// LiveOpenStatus and TodayHours.
// The client in src/lib/laudro.ts uses the same value for its reads.
// Pages are ISR. A page that reads `searchParams` must export `dynamic = "force-dynamic"`, or
// `next build` fails with DYNAMIC_SERVER_USAGE.
// `next build` lists every `[lang]` page as ● (SSG) because of `generateStaticParams`; a page with
// `dynamic = "force-dynamic"` is still rendered per request.
export const revalidate = 600;

export async function generateStaticParams() {
  // No page is built at build time, so pages need no API during `next build`.
  // The only API read at build: a warning for each language the site does not serve.
  await warnUnservedLangs();
  // `robots.ts`, `sitemap.ts` and `llms.txt/` are built at `next build` and read the API then.
  // When it does not answer, they keep their fallback until their 10-minute revalidate runs out.
  return [];
}

export async function generateMetadata({ params }: LangParams): Promise<Metadata> {
  const lang = await langOf(params);
  const site = await getSite(lang);
  return {
    metadataBase: new URL(siteUrl()),
    title: { default: site.name, template: `%s · ${site.name}` },
    // Demo sites must never be indexed.
    robots: site.status === "live" ? undefined : { index: false, follow: false },
    icons: site.logo ? { icon: site.logo.url } : undefined,
  };
}

export default async function LangLayout({
  children,
  params,
}: LangParams & { children: ReactNode }) {
  const lang = await langOf(params);
  const site = await getSite(lang);
  // Paused: the site call is the only one the API answers. Show the notice, call nothing else.
  if (site.status === "paused") {
    const { title, reopens } = closedCopy(lang, site.reopen_on);
    return (
      <html lang={lang}>
        <body>
          <main>
            <h1>{site.name}</h1>
            <p role="status">{title}</p>
            {reopens ? <p>{reopens}</p> : null}
          </main>
        </body>
      </html>
    );
  }
  return (
    <html lang={lang}>
      <body>
        {children}
        <PageViewTracker lang={lang} />
      </body>
    </html>
  );
}
