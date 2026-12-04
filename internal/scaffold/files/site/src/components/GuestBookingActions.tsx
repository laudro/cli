"use client";
import type { SiteLang } from "@laudrohq/site-kit";
import { useId, useState, type FormEvent } from "react";
import { textsFor } from "@/lib/lang";

type Phase = "idle" | "confirming" | "sending" | "cancelled" | "changed" | "asked";

/** Words for an API answer. The page shows its own words, never the text of the API. */
function errorText(status: number, t: ReturnType<typeof textsFor>): string {
  if (status === 404) return t.guestErrGone;
  if (status === 409) return t.guestErrState;
  if (status === 422) return t.guestErrHours;
  if (status === 429) return t.guestErrBusy;
  return t.guestErrGeneric;
}

/**
 * Cancel button and change form of the guest manage page. Both post JSON to this site's own
 * routes (`/api/guest-booking/cancel` and `/change`); the page itself only reads. The token
 * goes in the body, never in a URL the browser could store or send on.
 */
export function GuestBookingActions({
  token,
  lang,
  canCancel,
  canChange,
  date,
  time,
  partySize,
}: {
  token: string;
  lang: SiteLang;
  canCancel: boolean;
  canChange: boolean;
  /** Current values, `YYYY-MM-DD`, `HH:MM`, guests. They pre-fill the change form. */
  date: string;
  time: string;
  partySize: number;
}) {
  const t = textsFor(lang);
  const idPrefix = useId();
  const [phase, setPhase] = useState<Phase>("idle");
  const [error, setError] = useState<string | null>(null);

  async function post(action: "cancel" | "change", extra: Record<string, unknown>) {
    setError(null);
    const before = phase;
    setPhase("sending");
    try {
      const res = await fetch(`/api/guest-booking/${action}`, {
        method: "POST",
        headers: { "content-type": "application/json", accept: "application/json" },
        body: JSON.stringify({ token, ...extra }),
      });
      if (!res.ok) {
        setError(errorText(res.status, t));
        setPhase(before === "sending" ? "idle" : before);
        return;
      }
      if (action === "cancel") return setPhase("cancelled");
      const view = (await res.json().catch(() => null)) as { change_request?: unknown } | null;
      setPhase(view?.change_request ? "asked" : "changed");
    } catch {
      setError(t.guestErrGeneric);
      setPhase(before === "sending" ? "idle" : before);
    }
  }

  function onChange(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    void post("change", {
      date: String(fd.get("date") ?? ""),
      time: String(fd.get("time") ?? ""),
      party_size: Number(fd.get("party_size")),
    });
  }

  if (phase === "cancelled") return <p role="status">{t.guestCancelled}</p>;
  if (phase === "changed") return <p role="status">{t.guestChanged}</p>;
  if (phase === "asked") return <p role="status">{t.guestChangeAsked}</p>;
  const busy = phase === "sending";
  return (
    <>
      {canChange ? (
        <section>
          <h2>{t.guestChangeTitle}</h2>
          <p>{t.guestChangeIntro}</p>
          <form onSubmit={onChange}>
            <p>
              <label htmlFor={`${idPrefix}-date`}>{t.guestDate}</label>{" "}
              <input id={`${idPrefix}-date`} name="date" type="date" required defaultValue={date} />
            </p>
            <p>
              <label htmlFor={`${idPrefix}-time`}>{t.guestTime}</label>{" "}
              <input id={`${idPrefix}-time`} name="time" type="time" required defaultValue={time} />
            </p>
            <p>
              <label htmlFor={`${idPrefix}-party`}>{t.guestParty}</label>{" "}
              <input
                id={`${idPrefix}-party`}
                name="party_size"
                type="number"
                inputMode="numeric"
                min={1}
                max={500}
                required
                defaultValue={partySize}
              />
            </p>
            <p>
              <button type="submit" disabled={busy}>
                {busy ? t.guestSending : t.guestChangeSend}
              </button>
            </p>
          </form>
        </section>
      ) : null}
      {canCancel ? (
        <section>
          {phase === "confirming" ? (
            <>
              <p>{t.guestCancelSure}</p>
              <p>
                <button type="button" onClick={() => void post("cancel", {})}>
                  {t.guestCancelYes}
                </button>{" "}
                <button type="button" onClick={() => setPhase("idle")}>
                  {t.guestCancelNo}
                </button>
              </p>
            </>
          ) : (
            <p>
              <button type="button" disabled={busy} onClick={() => setPhase("confirming")}>
                {busy ? t.guestSending : t.guestCancel}
              </button>
            </p>
          )}
        </section>
      ) : null}
      {error ? <p role="alert">{error}</p> : null}
    </>
  );
}
