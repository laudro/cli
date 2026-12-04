import { formatDate, formatTime, telHref } from "@laudrohq/site-kit";
import { loadGuestBooking, type GuestBookingResult } from "@laudrohq/site-kit/server";
import type { Metadata } from "next";
import { GuestBookingActions } from "@/components/GuestBookingActions";
import { SiteNav } from "@/components/SiteNav";
import { getSite } from "@/lib/data";
import { getLaudro } from "@/lib/laudro";
import { type LangParams, textsFor } from "@/lib/lang";
import { langOf } from "@/lib/site-langs";
import { formatPhone } from "@/lib/phone";
import { hrefs } from "@/lib/routes";

type Props = { params: Promise<{ lang: string; token: string }> };

// The token is in the path, so the page is rendered for each request and never cached.
export const dynamic = "force-dynamic";

/** Not indexed, and no `Referer` leaves the page (the URL holds a credential; see next.config.ts). */
export async function generateMetadata({ params }: LangParams): Promise<Metadata> {
  const lang = await langOf(params);
  return {
    title: textsFor(lang).guestTitle,
    robots: { index: false, follow: false },
    referrer: "no-referrer",
  };
}

export default async function GuestBookingPage({ params }: Props) {
  const { token } = await params;
  const lang = await langOf(params);
  const t = textsFor(lang);
  const site = await getSite(lang);
  const result = await loadGuestBooking(getLaudro(), token, lang);

  return (
    <>
      <SiteNav lang={lang} alt={hrefs("book", site)} />
      <main>
        <h1>{t.guestTitle}</h1>
        {result.status === "not_found" ? <p>{t.guestNotFound}</p> : null}
        {result.status === "unavailable" ? <p>{t.guestUnavailable}</p> : null}
        {result.status === "ok" ? <View result={result} lang={lang} token={token} /> : null}
      </main>
    </>
  );
}

function View({
  result,
  lang,
  token,
}: {
  result: Extract<GuestBookingResult, { status: "ok" }>;
  lang: string;
  token: string;
}) {
  const t = textsFor(lang);
  const { view } = result;
  const waiting = view.change_request;
  const phone = view.restaurant_phone;
  return (
    <>
      <dl>
        <div>
          <dt>{t.guestWhen}</dt>
          <dd>{result.when}</dd>
        </div>
        <div>
          <dt>{t.guestGuests}</dt>
          <dd>{view.party_size}</dd>
        </div>
        {view.name ? (
          <div>
            <dt>{t.guestName}</dt>
            <dd>{view.name}</dd>
          </div>
        ) : null}
        <div>
          <dt>{t.guestStatusLabel}</dt>
          <dd>{t.guestStatus[view.status]}</dd>
        </div>
      </dl>
      {view.location_name ? <p>{view.location_name}</p> : null}
      {waiting ? (
        <p>
          {t.guestChangeWaiting} {formatDate(waiting.date, lang, true)},{" "}
          {formatTime(waiting.time.slice(0, 5))}, {waiting.party_size}
        </p>
      ) : null}
      {view.can_cancel || view.can_change ? (
        <GuestBookingActions
          token={token}
          lang={lang}
          canCancel={view.can_cancel}
          canChange={view.can_change}
          date={view.date}
          time={view.time.slice(0, 5)}
          partySize={view.party_size}
        />
      ) : phone && view.status !== "cancelled" ? (
        <p>
          {t.guestCall} <a href={telHref(phone)}>{formatPhone(phone)}</a>
        </p>
      ) : null}
    </>
  );
}
