import "server-only";
import { createClient } from "@laudrohq/sdk/next";

/** Returns null when the site env is not set yet (fresh checkout). */
export function getLaudro() {
  const apiUrl = process.env.LAUDRO_API_URL;
  const secret = process.env.LAUDRO_SITE_SECRET;
  if (!apiUrl || !secret) return null;
  // Keep equal to `revalidate` in src/app/[lang]/layout.tsx (Next needs that one as a literal).
  return createClient({ apiUrl, secret, revalidate: 600 });
}
