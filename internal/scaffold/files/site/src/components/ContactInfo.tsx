import { formatPhone } from "@/lib/phone";
import { mailtoHref, telHref, safeHref, type SiteLang } from "@laudrohq/site-kit";
import { textsFor } from "@/lib/lang";

/** Address, phone, email, map link and social links. Each one only when the API sends it. */
export function ContactInfo({
  lang,
  address,
  phone,
  email,
  mapUrl,
  social,
}: {
  lang: SiteLang;
  address?: string | null;
  phone?: string | null;
  email?: string | null;
  mapUrl?: string | null;
  social?: Record<string, string>;
}) {
  const t = textsFor(lang);
  const links = Object.entries(social ?? {}).flatMap(([name, url]) => {
    const safe = safeHref(url);
    return safe ? [{ name, url: safe }] : [];
  });
  const map = safeHref(mapUrl);
  return (
    <dl>
      {address ? (
        <>
          <dt>{t.address}</dt>
          <dd>{address}</dd>
        </>
      ) : null}
      {phone ? (
        <>
          <dt>{t.phone}</dt>
          <dd>
            <a href={telHref(phone)}>{formatPhone(phone)}</a>
          </dd>
        </>
      ) : null}
      {email ? (
        <>
          <dt>{t.email}</dt>
          <dd>
            <a href={mailtoHref(email)}>{email}</a>
          </dd>
        </>
      ) : null}
      {map ? (
        <>
          <dt>{t.map}</dt>
          <dd>
            <a href={map}>{t.openMap}</a>
          </dd>
        </>
      ) : null}
      {links.length > 0 ? (
        <>
          <dt>{t.social}</dt>
          <dd>
            <ul>
              {links.map((l) => (
                <li key={l.name}>
                  <a href={l.url}>{l.name}</a>
                </li>
              ))}
            </ul>
          </dd>
        </>
      ) : null}
    </dl>
  );
}
