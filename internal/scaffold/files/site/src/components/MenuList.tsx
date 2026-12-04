import type { Menu, MenuItem } from "@laudrohq/sdk/core";
import {
  menuAllergens,
  menuHeadings,
  priceLabel,
  soldOutUntilLabel,
  type SiteLang,
} from "@laudrohq/site-kit";
import { siteDictionary } from "@/lib/site-langs";
import type { ReactNode } from "react";
import { AllergenLegend, AllergenLetters, DietTags } from "./Allergens";

function Heading({ level, children }: { level: number; children: ReactNode }) {
  if (level <= 2) return <h2>{children}</h2>;
  if (level === 3) return <h3>{children}</h3>;
  return <h4>{children}</h4>;
}

function Item({ item, lang }: { item: MenuItem; lang: SiteLang }) {
  const d = siteDictionary(lang);
  const price = priceLabel(item.price, lang);
  return (
    <li>
      <h4>{item.name}</h4>
      {item.tagline ? <p>{item.tagline}</p> : null}
      {item.description ? <p>{item.description}</p> : null}
      {item.ingredients ? (
        <p>
          {d.ingredients}: {item.ingredients}
        </p>
      ) : null}
      {price ? <p>{price}</p> : null}
      {item.sold_out ? (
        <p>
          {d.soldOut}
          {soldOutUntilLabel(item.sold_out_until, lang)}
        </p>
      ) : null}
      {item.variants.length > 0 ? (
        <ul>
          {item.variants.map((v) => (
            <li key={v.id}>
              {v.name} {priceLabel(v.price, lang)}
            </li>
          ))}
        </ul>
      ) : null}
      <DietTags tags={item.tags} lang={lang} />
      <AllergenLetters allergens={item.allergens} lang={lang} />
      {item.image ? (
        // eslint-disable-next-line @next/next/no-img-element -- plain img on purpose
        <img
          src={item.image.url}
          alt={item.image.alt ?? item.name}
          {...(item.image.width ? { width: item.image.width } : {})}
          {...(item.image.height ? { height: item.image.height } : {})}
          loading="lazy"
        />
      ) : null}
    </li>
  );
}

/** Menus with sections, items, prices, variants, tags, allergen letters and a legend. */
export function MenuList({
  menus,
  lang,
  pageTitle,
}: {
  menus: Menu[];
  lang: SiteLang;
  /** The page h1. A single menu with the same name does not repeat it as a heading. */
  pageTitle?: string;
}) {
  const sameAsTitle =
    menus.length === 1 &&
    pageTitle !== undefined &&
    menus[0]!.name.trim().toLowerCase() === pageTitle.trim().toLowerCase();
  const { showNames, sectionLevel } = menuHeadings(menus.length, !sameAsTitle, 2);
  return (
    <>
      {menus.map((menu) => (
        <section key={menu.id}>
          {showNames ? <Heading level={2}>{menu.name}</Heading> : null}
          {menu.description ? <p>{menu.description}</p> : null}
          {menu.sections.map((section) => (
            <section key={section.id}>
              <Heading level={sectionLevel}>{section.name}</Heading>
              {section.description ? <p>{section.description}</p> : null}
              <ul>
                {section.items.map((item) => (
                  <Item key={item.id} item={item} lang={lang} />
                ))}
              </ul>
            </section>
          ))}
          <AllergenLegend allergens={menuAllergens(menu)} lang={lang} />
        </section>
      ))}
    </>
  );
}
