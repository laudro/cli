import { countryName } from "@/lib/country";

/** One address line: street, postcode and city, country. Empty parts are skipped. */
export function fullAddress(
  a: {
    address?: string | null;
    postcode?: string | null;
    city?: string | null;
    country?: string | null;
  },
  lang: string,
): string | null {
  const cityLine = [a.postcode, a.city].filter(Boolean).join(" ");
  const parts = [a.address, cityLine, a.country ? countryName(a.country, lang) : null].filter(
    Boolean,
  );
  return parts.length > 0 ? parts.join(", ") : null;
}
