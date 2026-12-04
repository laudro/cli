import { createFormTokenHandler } from "@laudrohq/site-kit/server";

export const dynamic = "force-dynamic";
export const GET = createFormTokenHandler({ secret: process.env.LAUDRO_SITE_SECRET });
