import {
  bookingDayCount,
  bookingDays,
  instantFor,
  formatTime,
  groupWeeklyDetailed,
  telHref,
  weekRowLabels,
  type WeeklySlot,
} from "@laudrohq/site-kit";
import type { Metadata } from "next";
import { BookingForm } from "@/components/BookingForm";
import { InstantBookingForm } from "@/components/InstantBookingForm";
import { SiteNav } from "@/components/SiteNav";
import { getBooking, getBookingHours, getSite, getToday } from "@/lib/data";
import { type LangParams, textsFor } from "@/lib/lang";
import { langOf, siteMessages } from "@/lib/site-langs";
import { pageMeta } from "@/lib/meta";
import { formatPhone } from "@/lib/phone";
import { hrefs } from "@/lib/routes";

export async function generateMetadata({ params }: LangParams): Promise<Metadata> {
  const lang = await langOf(params);
  const site = await getSite(lang);
  return pageMeta(lang, hrefs("book", site), {
    siteName: site.name,
    site,
    title: textsFor(lang).bookTitle,
  });
}

/** Day buttons at most: today and the next 60 days. */
const MAX_DAYS_SHOWN = 61;

export default async function BookPage({ params }: LangParams) {
  const lang = await langOf(params);
  const t = textsFor(lang);
  const [site, booking, today] = await Promise.all([getSite(lang), getBooking(lang), getToday()]);
  const main = booking.locations[0] ?? null;
  const dayCount = bookingDayCount(MAX_DAYS_SHOWN, main?.max_days_ahead);
  const hoursDays = main ? await getBookingHours(lang, dayCount) : [];
  // The page is ISR: `today` and the day list can be up to `revalidate` seconds old, so after
  // midnight the first day can be yesterday. The form drops past days in the browser, and
  // /api/booking-times refuses a past or closed day.
  const days = bookingDays(
    today,
    dayCount,
    lang,
    hoursDays,
    formatTime(new Date().toISOString(), site.timezone),
  ).map((x) => {
    const holiday = hoursDays.find((h) => h.date === x.iso)?.holiday;
    return {
      iso: x.iso,
      label: `${x.top} ${x.main}`,
      closed: x.closed === true,
      ...(x.note ? { note: x.note } : {}),
      ...(holiday ? { holiday } : {}),
    };
  });
  // Equal days are grouped ("E–N 10:00–22:00"), the same as the opening hours block.
  const bookingSlots: WeeklySlot[] = [];
  for (const h of main?.booking_hours ?? []) {
    const slot = bookingSlots.find((s) => s.weekday === h.weekday);
    if (slot) slot.intervals.push({ opens: h.opens, closes: h.closes });
    else
      bookingSlots.push({
        weekday: h.weekday,
        intervals: [{ opens: h.opens, closes: h.closes }],
      });
  }
  bookingSlots.sort((a, b) => a.weekday - b.weekday);
  const phone = main?.phone ?? site.contact.phone;
  const takesRequests = main?.mode === "request" || main?.mode === "both";
  // The location's own setting wins over the site's; request-only and provider keep their meaning.
  const instant = !!main && instantFor(main.reservations ? main : site);
  const providerUrl = main?.mode === "provider" || main?.mode === "both" ? main.provider_url : null;

  return (
    <>
      <SiteNav lang={lang} alt={hrefs("book", site)} />
      <main>
        <h1>{t.bookTitle}</h1>
        <p>{instant ? t.bookInstantIntro : t.bookNotConfirmed}</p>
        {!main ? <p>{t.bookNone}</p> : null}
        {main ? (
          <section>
            <p>{t.bookParty(main.min_party, main.max_party)}</p>
            {main.max_days_ahead > 0 ? <p>{t.bookAhead(main.max_days_ahead)}</p> : null}
            {main.min_lead_minutes > 0 ? <p>{t.bookLead(main.min_lead_minutes)}</p> : null}
            {main.booking_hours.length > 0 ? (
              <>
                <h3>{t.bookingHours}</h3>
                <dl>
                  {groupWeeklyDetailed(bookingSlots, lang).map((g) => {
                    const row = weekRowLabels(g, lang, false);
                    return (
                      <div key={g.days}>
                        <dt>{row.days}</dt>
                        <dd>{row.hours}</dd>
                      </div>
                    );
                  })}
                </dl>
              </>
            ) : null}
          </section>
        ) : null}
        {phone ? (
          <p>
            {t.bookCall} <a href={telHref(phone)}>{formatPhone(phone)}</a>
          </p>
        ) : null}
        {providerUrl ? (
          <p>
            <a href={providerUrl} rel="noopener">
              {t.bookProvider}
            </a>
          </p>
        ) : null}
        {main && instant ? (
          <section>
            <InstantBookingForm
              lang={lang}
              messages={siteMessages(lang)}
              days={days}
              timeZone={site.timezone}
              booking={main}
              fallback={
                <section>
                  <p>{t.bookNotConfirmed}</p>
                  <BookingForm
                    lang={lang}
                    messages={siteMessages(lang)}
                    days={days}
                    timeZone={site.timezone}
                    booking={main}
                  />
                </section>
              }
            />
          </section>
        ) : takesRequests ? (
          <section>
            <p>{t.bookIntro}</p>
            <BookingForm
              lang={lang}
              messages={siteMessages(lang)}
              days={days}
              timeZone={site.timezone}
              booking={main}
            />
          </section>
        ) : null}
      </main>
    </>
  );
}
