import { LaudroApiError } from "@laudrohq/sdk/next";
import { formatDate, type SiteLang } from "@laudrohq/site-kit";

/** Detail the API sends with the 403 it gives every route but `GET /v1/site` while paused. */
const PAUSED_DETAIL = "not taking requests";

/** True for the 403 of a paused restaurant. Other 403s (inactive site, bad preview) stay errors. */
export function isPausedError(e: unknown): boolean {
  return (
    e instanceof LaudroApiError &&
    e.status === 403 &&
    (e.problem?.detail ?? "").includes(PAUSED_DETAIL)
  );
}

const CLOSED = {
  et: { title: "Ajutiselt suletud", reopens: (date: string) => `Avame uuesti ${date}` },
  en: { title: "Temporarily closed", reopens: (date: string) => `Reopens on ${date}` },
};

/** Text of the closed notice in the page language. A language with no text here gets English. */
export function closedCopy(lang: SiteLang, reopenOn?: string | null) {
  const c = (CLOSED as Record<string, typeof CLOSED.en>)[lang] ?? CLOSED.en;
  return { title: c.title, reopens: reopenOn ? c.reopens(formatDate(reopenOn, lang)) : null };
}
