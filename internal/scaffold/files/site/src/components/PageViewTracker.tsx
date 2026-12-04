"use client";
import type { SiteLang } from "@laudrohq/site-kit";
import { usePageView } from "@laudrohq/site-kit/client";

/** Counts a `page_view` on every client navigation. Rendered once in the layout. */
export function PageViewTracker({ lang }: { lang: SiteLang }) {
  usePageView({ lang });
  return null;
}
