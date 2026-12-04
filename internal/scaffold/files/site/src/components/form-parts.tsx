"use client";
import { cleanInt, cleanText, type Dictionary } from "@laudrohq/site-kit";
import type { FormStatus } from "@laudrohq/site-kit/client";
import { useEffect, useRef, useState, type FocusEvent, type ReactNode } from "react";

type Control = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;

function isControl(el: EventTarget): el is Control {
  return (
    el instanceof HTMLInputElement ||
    el instanceof HTMLTextAreaElement ||
    el instanceof HTMLSelectElement
  );
}

/** Text for a filled field the browser finds invalid. Empty fields wait for submit. */
function blurMessage(el: Control, d: Dictionary): string | undefined {
  if (el.validity.valid || el.validity.valueMissing) return undefined;
  if (el.type === "email" && el.validity.typeMismatch) return d.form.invalidEmail;
  return d.form.invalid;
}

/** Optional text; empty becomes undefined so optional schema fields pass. */
export function text(fd: FormData, key: string): string | undefined {
  return cleanText(fd.get(key));
}

/** Integer or undefined. */
export function int(fd: FormData, key: string): number | undefined {
  return cleanInt(fd.get(key));
}

/** Label, control and error text, wired with ids for screen readers. */
export function Field({
  name,
  label,
  error,
  children,
  idPrefix,
  d,
}: {
  name: string;
  label: string;
  error?: string | undefined;
  idPrefix: string;
  /** With the dictionary, a filled field is checked when focus leaves it. */
  d?: Dictionary;
  children: (props: {
    id: string;
    name: string;
    "aria-invalid"?: true;
    "aria-describedby"?: string;
  }) => ReactNode;
}) {
  const [blurError, setBlurError] = useState<string | undefined>();
  const shown = error ?? blurError;
  const id = `${idPrefix}-${name}`;
  const errId = `${id}-error`;
  const check = (e: FocusEvent<HTMLParagraphElement>) => {
    if (d && isControl(e.target)) setBlurError(blurMessage(e.target, d));
  };
  return (
    <p
      onBlur={check}
      onChange={(e) => {
        // Clear the note as soon as the value is fixed; do not add one while typing.
        if (blurError && d && isControl(e.target) && !blurMessage(e.target, d))
          setBlurError(undefined);
      }}
    >
      <label htmlFor={id}>{label}</label>{" "}
      {children({
        id,
        name,
        ...(shown ? { "aria-invalid": true, "aria-describedby": errId } : {}),
      })}
      {shown ? (
        <span id={errId} role="alert">
          {" "}
          {shown}
        </span>
      ) : null}
    </p>
  );
}

/**
 * Trap for bots. People never see it: `hidden` removes it from view and from the tab order of
 * assistive tech. Bots fill it; the form sends it as `hp`. Keep it hidden.
 */
export function Honeypot() {
  return (
    <p hidden aria-hidden="true">
      <label>
        Website
        <input type="text" name="website" tabIndex={-1} autoComplete="off" defaultValue="" />
      </label>
    </p>
  );
}

export function FormFooter({
  d,
  status,
  message,
  label,
}: {
  d: Dictionary;
  status: FormStatus;
  message: string | null;
  /** Submit text that names the action. Defaults to the generic `d.form.send`. */
  label?: string;
}) {
  return (
    <>
      {message ? <p role="alert">{message}</p> : null}
      <button type="submit" disabled={status === "sending"}>
        {status === "sending" ? d.form.sending : (label ?? d.form.send)}
      </button>
    </>
  );
}

export function SentNotice({
  text: msg,
  again,
  onAgain,
  detail,
}: {
  detail?: string;
  text: string;
  again: string;
  onAgain: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  // Move focus to the notice so keyboard and screen reader users land on the result.
  useEffect(() => {
    ref.current?.focus();
  }, []);
  return (
    <div role="status" ref={ref} tabIndex={-1}>
      <p>{msg}</p>
      {detail ? <p>{detail}</p> : null}
      <button type="button" onClick={onAgain}>
        {again}
      </button>
    </div>
  );
}
