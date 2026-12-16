import { createReservationHandler } from "@laudrohq/site-kit/server";
import { getLaudro } from "@/lib/laudro";

export const dynamic = "force-dynamic";
/** Instant reservation. The browser sends an Idempotency-Key; the site secret stays here. */
export const POST = createReservationHandler({ client: getLaudro });
