import { createGuestBookingHandler } from "@laudrohq/site-kit/server";
import { getLaudro } from "@/lib/laudro";

export const dynamic = "force-dynamic";
export const POST = createGuestBookingHandler({ client: getLaudro, action: "change" });
