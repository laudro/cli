import { createPreviewHandler } from "@laudrohq/site-kit/server";
import { getLaudro } from "@/lib/laudro";

export const dynamic = "force-dynamic";
export const GET = createPreviewHandler({ client: getLaudro });
