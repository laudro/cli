import { createRevalidateHandler } from "@laudrohq/site-kit/server";

// The API signs each content.updated webhook with LAUDRO_WEBHOOK_SECRET; this drops the cache tags.
export const dynamic = "force-dynamic";
export const POST = createRevalidateHandler({
  secret: process.env.LAUDRO_WEBHOOK_SECRET,
  siteId: process.env.LAUDRO_SITE_ID,
});
