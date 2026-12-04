import type { HoursKind, LocationHours } from "@laudrohq/sdk/core";
import {
  addDays,
  groupWeeklyDetailed,
  specialDaysFrom,
  specialRowView,
  type SpecialDay,
  weekRowLabels,
  weeklyPattern,
  type SiteLang,
} from "@laudrohq/site-kit";
import { siteDictionary } from "@/lib/site-langs";
import { HOURS_DAYS } from "@/lib/data";
import { textsFor } from "@/lib/lang";
import { groupSpecialDates } from "@/lib/special-days";
import { LiveOpenStatus } from "./LiveOpenStatus";
import { TodayHours } from "./TodayHours";

const KINDS: HoursKind[] = ["open", "kitchen", "booking", "lunch"];

function kindTitle(kind: HoursKind, lang: SiteLang): string {
  const d = siteDictionary(lang);
  return kind === "open"
    ? d.openingHours
    : kind === "kitchen"
      ? d.kitchen
      : kind === "lunch"
        ? textsFor(lang).lunchTitle
        : textsFor(lang).kindBooking;
}

function KindHoursView({
  hours,
  kind,
  lang,
}: {
  hours: LocationHours;
  kind: HoursKind;
  lang: SiteLang;
}) {
  const title = kindTitle(kind, lang);
  return (
    <section>
      {kind === "open" ? null : <h3>{title}</h3>}
      {kind === "open" ? <LiveOpenStatus hours={hours} lang={lang} /> : null}
      <dl>
        {groupWeeklyDetailed(weeklyPattern(hours, kind), lang).map((g) => {
          const row = weekRowLabels(g, lang, false);
          return (
            <div key={g.days}>
              <dt>{row.days}</dt>
              <dd>{row.hours}</dd>
            </div>
          );
        })}
      </dl>
    </section>
  );
}

/**
 * The regular week (equal consecutive days grouped, "E–N 10:00–22:00") and the closed or
 * special days of the next `HOURS_DAYS` days with their note. One block for each kind the location has
 * (open, kitchen, booking, lunch). The first one shows whether the place is open now.
 */
export function OpeningHours({
  hours,
  lang,
  today,
  heading = true,
}: {
  hours: LocationHours;
  lang: SiteLang;
  today: string;
  /** `false` hides the `h2`, for a page that shows its own heading. */
  heading?: boolean;
}) {
  const kinds = KINDS.filter((k) => hours.days.some((day) => day[k] !== null));
  // Closed and special days of the next `HOURS_DAYS` days: the weekly hours cover the rest. One row
  // per date; the kinds are named only when their results differ.
  const last = addDays(today, HOURS_DAYS - 1);
  const specials = groupSpecialDates(
    kinds.map((kind) => ({
      kind,
      days: specialDaysFrom(hours, kind, today).filter((s) => s.date <= last),
    })),
  );
  return (
    <section>
      {heading ? <h2>{siteDictionary(lang).openingHours}</h2> : null}
      <TodayHours hours={hours} lang={lang} serverNow={new Date().toISOString()} />
      {kinds.map((k) => (
        <KindHoursView key={k} hours={hours} kind={k} lang={lang} />
      ))}
      {specials.length > 0 ? (
        <>
          <h3>{textsFor(lang).nextDays(HOURS_DAYS)}</h3>
          <dl>
            {specials.map((r) => {
              const view = (day: SpecialDay) => {
                const row = specialRowView(day, lang);
                return `${row.label}${row.note !== null ? ` (${row.note})` : ""}`;
              };
              const first = specialRowView(r.entries[0]!.day, lang);
              return (
                <div key={r.date}>
                  <dt>{first.dateLabel}</dt>
                  <dd>
                    {r.same
                      ? view(r.entries[0]!.day)
                      : r.entries
                          .map((e) => `${kindTitle(e.kind, lang)}: ${view(e.day)}`)
                          .join("; ")}
                  </dd>
                </div>
              );
            })}
          </dl>
        </>
      ) : null}
    </section>
  );
}
