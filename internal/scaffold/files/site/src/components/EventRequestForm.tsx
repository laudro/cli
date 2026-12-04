"use client";
import type { EventPackage } from "@laudrohq/sdk/core";
import { EventRequestCreate } from "@laudrohq/sdk/forms";
import {
  EVENT_KINDS,
  budgetToCents,
  packagePriceLabel,
  dictionary,
  type PackFile,
  type SiteLang,
} from "@laudrohq/site-kit";
import { useLaudroForm } from "@laudrohq/site-kit/client";
import { useId } from "react";
import { textsFor } from "@/lib/lang";
import { Field, FormFooter, Honeypot, int, SentNotice, text } from "./form-parts";

/** Event or group request form (company party, birthday, wedding). Posts to `/api/event-request`. */
export function EventRequestForm({
  lang,
  messages,
  today,
  packages = [],
  locationId,
  phone,
}: {
  lang: SiteLang;
  /** The site's own words for this language (`siteMessages(lang)`): plain JSON, so `src/messages` overrides show. */
  messages?: PackFile;
  today: string;
  packages?: EventPackage[];
  locationId?: string | undefined;
  phone?: string | null;
}) {
  const t = textsFor(lang);
  const idPrefix = useId();
  const {
    d: kitWords,
    status,
    errors,
    message,
    onSubmit,
    reset,
    formRef,
    warmToken,
  } = useLaudroForm({
    action: "/api/event-request",
    tokenUrl: "/api/form-token",
    lang,
    schema: EventRequestCreate,
    phone: phone ?? null,
    build: (fd) => ({
      ...(locationId ? { location_id: locationId } : {}),
      event_date: text(fd, "event_date") ?? "",
      guests: int(fd, "guests"),
      kind: text(fd, "kind") ?? "",
      budget: budgetToCents(text(fd, "budget")),
      package_id: text(fd, "package_id"),
      name: text(fd, "name") ?? "",
      company: text(fd, "company"),
      phone: text(fd, "phone"),
      email: text(fd, "email"),
      message: text(fd, "message"),
    }),
  });
  const d = messages ? dictionary(lang, messages) : kitWords;
  if (status === "sent")
    return <SentNotice text={d.form.eventSent} again={d.form.sendAnother} onAgain={reset} />;
  return (
    <form ref={formRef} onSubmit={onSubmit} onFocus={warmToken} onInput={warmToken} noValidate>
      <Field
        name="event_date"
        label={d.form.eventDate}
        error={errors.event_date}
        idPrefix={idPrefix}
        d={d}
      >
        {(p) => <input {...p} type="date" required min={today} />}
      </Field>
      <Field name="guests" label={d.form.guests} error={errors.guests} idPrefix={idPrefix} d={d}>
        {(p) => <input {...p} type="number" inputMode="numeric" required min={1} max={5000} />}
      </Field>
      <Field name="kind" label={d.form.kind} error={errors.kind} idPrefix={idPrefix} d={d}>
        {(p) => (
          <select {...p} required defaultValue="company">
            {EVENT_KINDS.map((k) => (
              <option key={k} value={k}>
                {d.form.kinds[k]}
              </option>
            ))}
          </select>
        )}
      </Field>
      {packages.length > 0 ? (
        <Field
          name="package_id"
          label={d.form.package}
          error={errors.package_id}
          idPrefix={idPrefix}
          d={d}
        >
          {(p) => (
            <select {...p} defaultValue="">
              <option value="">{d.form.noPackage}</option>
              {packages.map((pk) => (
                <option key={pk.id} value={pk.id}>
                  {pk.name}
                  {packagePriceLabel(pk, lang) ? ` – ${packagePriceLabel(pk, lang)}` : ""}
                </option>
              ))}
            </select>
          )}
        </Field>
      ) : null}
      <Field name="budget" label={d.form.budget} error={errors.budget} idPrefix={idPrefix} d={d}>
        {(p) => <input {...p} type="number" inputMode="decimal" min={0} step="any" />}
      </Field>
      <Field name="name" label={d.form.name} error={errors.name} idPrefix={idPrefix} d={d}>
        {(p) => <input {...p} type="text" required autoComplete="name" maxLength={200} />}
      </Field>
      <Field name="company" label={d.form.company} error={errors.company} idPrefix={idPrefix} d={d}>
        {(p) => <input {...p} type="text" autoComplete="organization" maxLength={200} />}
      </Field>
      <Field name="phone" label={d.form.phone} error={errors.phone} idPrefix={idPrefix} d={d}>
        {(p) => <input {...p} type="tel" autoComplete="tel" maxLength={40} />}
      </Field>
      <Field name="email" label={d.form.email} error={errors.email} idPrefix={idPrefix} d={d}>
        {(p) => <input {...p} type="email" autoComplete="email" maxLength={254} />}
      </Field>
      <p>{t.bookContactHint}</p>
      <Field name="message" label={d.form.message} error={errors.message} idPrefix={idPrefix} d={d}>
        {(p) => <textarea {...p} rows={5} maxLength={5000} />}
      </Field>
      <Honeypot />
      <FormFooter d={d} status={status} message={message} label={d.form.sendEvent} />
    </form>
  );
}
