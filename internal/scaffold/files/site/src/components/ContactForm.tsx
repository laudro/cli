"use client";
import { ContactCreate } from "@laudrohq/sdk/forms";
import { contactPayload, dictionary, type PackFile, type SiteLang } from "@laudrohq/site-kit";
import { useLaudroForm } from "@laudrohq/site-kit/client";
import { useId } from "react";
import { Field, FormFooter, Honeypot, SentNotice, text } from "./form-parts";

/** Contact form: name, email, optional phone, message. Posts to `/api/contact`. */
export function ContactForm({
  lang,
  phone,
  messages,
}: {
  lang: SiteLang;
  phone?: string | null;
  /** The site's own words for this language (`siteMessages(lang)`): plain JSON, so `src/messages` overrides show. */
  messages?: PackFile;
}) {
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
    action: "/api/contact",
    tokenUrl: "/api/form-token",
    lang,
    schema: ContactCreate,
    phone: phone ?? null,
    build: (fd) =>
      contactPayload({
        name: text(fd, "name"),
        email: text(fd, "email"),
        phone: text(fd, "phone"),
        message: text(fd, "message"),
      }),
  });
  const d = messages ? dictionary(lang, messages) : kitWords;
  if (status === "sent")
    return (
      <SentNotice text={d.form.contactSent} again={d.form.sendAnotherMessage} onAgain={reset} />
    );
  return (
    <form ref={formRef} onSubmit={onSubmit} onFocus={warmToken} onInput={warmToken} noValidate>
      <Field name="name" label={d.form.name} error={errors.name} idPrefix={idPrefix} d={d}>
        {(p) => <input {...p} type="text" required autoComplete="name" maxLength={200} />}
      </Field>
      <Field name="email" label={d.form.email} error={errors.email} idPrefix={idPrefix} d={d}>
        {(p) => <input {...p} type="email" required autoComplete="email" maxLength={254} />}
      </Field>
      <Field name="phone" label={d.form.phone} error={errors.phone} idPrefix={idPrefix} d={d}>
        {(p) => <input {...p} type="tel" autoComplete="tel" maxLength={40} />}
      </Field>
      <Field name="message" label={d.form.message} error={errors.message} idPrefix={idPrefix} d={d}>
        {(p) => <textarea {...p} rows={5} required maxLength={5000} />}
      </Field>
      <Honeypot />
      <FormFooter d={d} status={status} message={message} label={d.form.sendMessage} />
    </form>
  );
}
