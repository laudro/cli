import { buildRobots } from "@laudrohq/site-kit";
import type { MetadataRoute } from "next";
import { getLaudro } from "@/lib/laudro";
import { siteUrl } from "@/lib/env";

// Keep this equal to `revalidate` in `src/lib/laudro.ts`.
export const revalidate = 600;

/** Crawlers are blocked until the restaurant is live (and when the API cannot be reached). */
export default async function robots(): Promise<MetadataRoute.Robots> {
  const live = await getLaudro()
    ?.site()
    .then((s) => s.status === "live")
    .catch(() => false);
  return buildRobots({ baseUrl: siteUrl(), noindex: !live });
}
