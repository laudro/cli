// Receives the content.updated webhook from Laudro and refreshes the cached pages. Same handler as /api/revalidate; set this path as the webhook URL of the site.
export { POST } from "../revalidate/route";

export const dynamic = "force-dynamic";
