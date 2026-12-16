"use client";
import type { BookingLocation } from "@laudrohq/sdk/core";
import { ReservationCreate } from "@laudrohq/sdk/forms";
import {
  clampParty,
  dictionary,
  failureMessage,
  initialParty,
  instantFor,
  partyLimits,
  telHref,
  type PackFile,
  type SiteLang,
} from "@laudrohq/site-kit";
import { useInstantReservation } from "@laudrohq/site-kit/client";
import { useEffect, useId, useMemo, useState, type ReactNode } from "react";
import { textsFor } from "@/lib/lang";
import { formatPhone } from "@/lib/phone";
import {
  BookingPrefillContext,
  upcomingDays,
  type BookingDayChoice,
  type BookingPrefill,
} from "./BookingForm";
import { Field, FormFooter, Honeypot, int, text } from "./form-parts";

interface Availability {
  key: string;
  times: string[];
  /** "unavailable" when the API says instant booking is off for this day or location. */
  state: "ok" | "unavailable" | "failed";
}

/**
 * Instant booking form: the guest picks a free time and the table is confirmed at once.
 * Posts to `/api/reservations` with one Idempotency-Key per form open. When instant booking
 * cannot take the booking (off, or party too large) it shows `fallback`, the request form.
 */
export function InstantBookingForm({
  lang,
  messages,
  days: allDays,
  timeZone,
  booking,
  fallback,
}: {
  lang: SiteLang;
  messages?: PackFile;
  days: BookingDayChoice[];
  timeZone: string;
  booking: BookingLocation;
  /** The request form (`BookingForm`), shown when instant booking does not apply. */
  fallback: ReactNode;
}) {
  const t = textsFor(lang);
  const idPrefix = useId();
  const { min: minParty, max: maxParty } = partyLimits(booking);
  const [date, setDate] = useState("");
  const [party, setParty] = useState(initialParty(minParty, maxParty));
  const [time, setTime] = useState("");
  const [nonce, setNonce] = useState(0);
  // What the guest typed in the text fields, kept for the request form on a fallback.
  const [typed, setTyped] = useState<BookingPrefill>({});
  const [today, setToday] = useState<Date | null>(null);
  const [answer, setAnswer] = useState<Availability | null>(null);
  useEffect(() => {
    const later = setTimeout(() => setToday(new Date()), 0);
    return () => clearTimeout(later);
  }, []);
  const days = useMemo(
    () => (today ? upcomingDays(allDays, timeZone, today) : allDays),
    [allDays, timeZone, today],
  );
  useEffect(() => {
    const q = new URLSearchParams(window.location.search);
    const asked = q.get("date");
    const guests = Number(q.get("guests"));
    const later = setTimeout(() => {
      if (asked && days.some((x) => x.iso === asked && !x.closed)) setDate(asked);
      if (Number.isInteger(guests) && guests > 0) setParty(clampParty(guests, minParty, maxParty));
    }, 0);
    return () => clearTimeout(later);
  }, [days, minParty, maxParty]);

  const partyOk = Number.isInteger(party) && party >= minParty && party <= maxParty;
  const tooLarge = partyOk && !instantFor(booking, party);
  const key = date && partyOk && !tooLarge ? `${date}|${party}|${nonce}` : "";
  useEffect(() => {
    if (!key) return;
    const ctl = new AbortController();
    const q = new URLSearchParams({ date, party_size: String(party) });
    if (booking.location_id) q.set("location_id", booking.location_id);
    fetch(`/api/reservations/availability?${q}`, {
      signal: ctl.signal,
      headers: { accept: "application/json" },
    })
      .then(async (res): Promise<Omit<Availability, "key">> => {
        if (res.status === 409) return { times: [], state: "unavailable" };
        if (!res.ok) throw new Error("availability");
        const j = (await res.json()) as {
          times?: { time: string }[];
          instant?: boolean;
        };
        if (j.instant === false) return { times: [], state: "unavailable" };
        return { times: (j.times ?? []).map((x) => x.time), state: "ok" };
      })
      .then((j) => {
        setTime((prev) => (j.times.includes(prev) ? prev : ""));
        setAnswer({ key, ...j });
      })
      .catch((e: unknown) => {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setTime("");
        setAnswer({ key, times: [], state: "failed" });
      });
    return () => ctl.abort();
    // `date`, `party` and `nonce` are in `key`.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, booking.location_id]);

  const loading = !!key && answer?.key !== key;
  const current = key && answer?.key === key ? answer : null;
  const times = current?.times ?? [];
  const shownTime = times.includes(time) ? time : "";

  const {
    d: kitWords,
    words,
    status,
    errors,
    message,
    alternatives,
    fallback: useRequest,
    onSubmit,
    formRef,
    warmToken,
  } = useInstantReservation({
    action: "/api/reservations",
    tokenUrl: "/api/form-token",
    lang,
    timezone: timeZone,
    schema: ReservationCreate,
    phone: booking.phone ?? null,
    // Optional fields are left out when empty: the API refuses an empty phone.
    build: (fd) => {
      const optional = { phone: text(fd, "phone"), note: text(fd, "note") };
      return {
        ...(booking.location_id ? { location_id: booking.location_id } : {}),
        date: text(fd, "date") ?? "",
        time: text(fd, "time") ?? "",
        party_size: int(fd, "party_size"),
        name: text(fd, "name") ?? "",
        email: text(fd, "email") ?? "",
        ...(optional.phone ? { phone: optional.phone } : {}),
        ...(optional.note ? { note: optional.note } : {}),
      };
    },
  });
  const d = messages ? dictionary(lang, messages) : kitWords;

  const prefill: BookingPrefill = {
    ...typed,
    ...(date ? { date } : {}),
    ...(time ? { time } : {}),
    ...(Number.isInteger(party) ? { party_size: party } : {}),
  };
  if (useRequest || current?.state === "unavailable") {
    return (
      <>
        <p role="alert">{useRequest && message ? message : words.unavailable}</p>
        <BookingPrefillContext value={prefill}>{fallback}</BookingPrefillContext>
      </>
    );
  }
  if (status === "confirmed")
    return (
      <div role="status" tabIndex={-1}>
        <p>{message}</p>
      </div>
    );

  const sending = status === "sending" || status === "recovering";
  const phone = booking.phone;
  const timesNote = !date
    ? t.pickDayFirst
    : loading
      ? t.timesLoading
      : current?.state === "failed"
        ? failureMessage(d.form, phone)
        : key && times.length === 0
          ? t.noTimesLeft
          : null;
  return (
    <>
      <form
        data-instant-booking
        ref={formRef}
        onSubmit={(e) => {
          // A party over the instant maximum is never posted: the request form below takes it.
          if (tooLarge) e.preventDefault();
          else void onSubmit(e);
        }}
        onFocus={warmToken}
        onInput={warmToken}
        onChange={(e) => {
          const fd = new FormData(e.currentTarget);
          const v = (n: string) => String(fd.get(n) ?? "");
          setTyped({ name: v("name"), email: v("email"), phone: v("phone"), note: v("note") });
        }}
        noValidate
      >
        <Field name="date" label={d.form.date} error={errors.date} idPrefix={idPrefix} d={d}>
          {(p) => (
            <select {...p} required value={date} onChange={(e) => setDate(e.target.value)}>
              <option value="">{t.pickDay}</option>
              {days.map((day) => (
                <option key={day.iso} value={day.iso} disabled={day.closed}>
                  {day.closed ? `${day.label} – ${d.closed}` : day.label}
                </option>
              ))}
            </select>
          )}
        </Field>
        <Field
          name="party_size"
          label={d.form.partySize}
          error={errors.party_size}
          idPrefix={idPrefix}
          d={d}
        >
          {(p) => (
            <input
              {...p}
              type="number"
              inputMode="numeric"
              required
              min={minParty}
              max={maxParty}
              value={Number.isNaN(party) ? "" : party}
              onChange={(e) => setParty(e.target.valueAsNumber)}
            />
          )}
        </Field>
        <Field name="time" label={d.form.time} error={errors.time} idPrefix={idPrefix} d={d}>
          {(p) => (
            <>
              <select
                {...p}
                required
                value={shownTime}
                onChange={(e) => setTime(e.target.value)}
                disabled={loading || times.length === 0}
              >
                <option value="">—</option>
                {times.map((x) => (
                  <option key={x} value={x}>
                    {x}
                  </option>
                ))}
              </select>
              {timesNote ? <span role="status"> {timesNote}</span> : null}
            </>
          )}
        </Field>
        <Field name="name" label={d.form.name} error={errors.name} idPrefix={idPrefix} d={d}>
          {(p) => <input {...p} type="text" required autoComplete="name" maxLength={200} />}
        </Field>
        <Field name="email" label={d.form.email} error={errors.email} idPrefix={idPrefix} d={d}>
          {(p) => <input {...p} type="email" required autoComplete="email" maxLength={254} />}
        </Field>
        <Field name="phone" label={d.form.phone} error={errors.phone} idPrefix={idPrefix} d={d}>
          {(p) => <input {...p} type="tel" autoComplete="tel" maxLength={40} />}
        </Field>
        <Field name="note" label={d.form.note} error={errors.note} idPrefix={idPrefix} d={d}>
          {(p) => <textarea {...p} rows={3} maxLength={2000} />}
        </Field>
        <Honeypot />
        {status === "slot_taken" && alternatives.length > 0 ? (
          <p>
            {alternatives.map((a) => (
              <button
                key={a.start}
                type="button"
                onClick={() => {
                  setTime(a.time);
                  setNonce((n) => n + 1);
                }}
              >
                {a.label}
              </button>
            ))}
          </p>
        ) : null}
        {status === "retry" && phone ? (
          <p role="status">
            {t.bookUnknownHint} <a href={telHref(phone)}>{formatPhone(phone)}</a>
          </p>
        ) : null}
        {tooLarge ? <p role="alert">{words.tooLarge}</p> : null}
        <FormFooter
          d={d}
          status={sending ? "sending" : "idle"}
          message={status === "recovering" ? words.recovering : tooLarge ? null : message}
          label={words.submit}
        />
      </form>
      {tooLarge ? (
        <BookingPrefillContext value={prefill}>{fallback}</BookingPrefillContext>
      ) : null}
    </>
  );
}
