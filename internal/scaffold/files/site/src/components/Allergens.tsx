import type { Allergen, DietTag } from "@laudrohq/sdk/core";
import { allergenLetter, allergenName, uniqueAllergens, type SiteLang } from "@laudrohq/site-kit";
import { siteDictionary } from "@/lib/site-langs";

/** Allergens as letters. The name is the `title`; "may contain" is written out. */
export function AllergenLetters({ allergens, lang }: { allergens: Allergen[]; lang: SiteLang }) {
  if (allergens.length === 0) return null;
  const d = siteDictionary(lang);
  return (
    <ul aria-label={d.allergens}>
      {allergens.map((a) => (
        <li key={a.code}>
          <abbr title={allergenName(a, lang)}>{allergenLetter(a)}</abbr>
          {a.state === "may_contain" ? ` (${d.mayContain})` : ""}
        </li>
      ))}
    </ul>
  );
}

/** "Allergeenid: gluteen, piim; võib sisaldada: pähklid". Names come from the API. */
export function AllergenList({ allergens, lang }: { allergens: Allergen[]; lang: SiteLang }) {
  if (allergens.length === 0) return null;
  const d = siteDictionary(lang);
  const contains = allergens.filter((a) => a.state === "contains");
  const may = allergens.filter((a) => a.state === "may_contain");
  return (
    <p>
      {contains.length > 0
        ? `${d.allergens}: ${contains.map((a) => allergenName(a, lang)).join(", ")}`
        : null}
      {contains.length > 0 && may.length > 0 ? "; " : null}
      {may.length > 0
        ? `${d.mayContain}: ${may.map((a) => allergenName(a, lang)).join(", ")}`
        : null}
    </p>
  );
}

/** Legend for the letters: each allergen used, once. */
export function AllergenLegend({ allergens, lang }: { allergens: Allergen[]; lang: SiteLang }) {
  const unique = uniqueAllergens(allergens);
  if (unique.length === 0) return null;
  return (
    <section>
      <h3>{siteDictionary(lang).allergens}</h3>
      <dl>
        {unique.map((a) => (
          <div key={a.code}>
            <dt>{allergenLetter(a)}</dt>
            <dd>{allergenName(a, lang)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

export function DietTags({ tags, lang }: { tags: DietTag[]; lang: SiteLang }) {
  if (tags.length === 0) return null;
  const d = siteDictionary(lang);
  return (
    <ul>
      {tags.map((t) => (
        <li key={t}>{d.tags[t]}</li>
      ))}
    </ul>
  );
}
