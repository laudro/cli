import type { LunchDayResponse } from "@laudrohq/sdk/core";
import {
  hasLunchOffer,
  lunchDayLabel,
  lunchEmpty,
  lunchServed,
  priceLabel,
  type SiteLang,
} from "@laudrohq/site-kit";
import { siteDictionary } from "@/lib/site-langs";
import { AllergenList, DietTags } from "./Allergens";

/** The lunch of one day, or the line that there is none. */
export function LunchToday({
  lunch,
  lang,
  title,
  fullWeek,
}: {
  lunch: LunchDayResponse;
  lang: SiteLang;
  /** Heading; defaults to the site-kit text. */
  title?: string;
  /** A node shown at the end of the block, for example a link to the week page. */
  fullWeek?: React.ReactNode;
}) {
  const d = siteDictionary(lang);
  const heading = title ?? d.lunchToday;
  const offer = lunch.offer;
  if (!offer || !hasLunchOffer(lunch)) {
    const empty = lunchEmpty(lunch, lang);
    return (
      <section>
        <h2>{heading}</h2>
        <p>{empty.message}</p>
        {empty.next ? <p>{empty.next}</p> : null}
        {fullWeek}
      </section>
    );
  }
  return (
    <section>
      <h2>{heading}</h2>
      <p>{lunchDayLabel(lunch.date, lang)}</p>
      <LunchOfferView offer={offer} lang={lang} />
      {fullWeek}
    </section>
  );
}

type Offer = NonNullable<LunchDayResponse["offer"]>;

/** The served time, items, set price and note of one offer. Sold-out items are marked. */
export function LunchOfferView({ offer, lang }: { offer: Offer; lang: SiteLang }) {
  const d = siteDictionary(lang);
  const served = lunchServed(offer, lang);
  const set = priceLabel(offer.set_price, lang);
  return (
    <>
      {served ? <p>{served}</p> : null}
      <ul>
        {offer.items.map((item) => (
          <li key={item.id} data-sold-out={item.sold_out ? "" : undefined}>
            <h3>
              {item.name}
              {item.sold_out ? <small> ({d.soldOut})</small> : null}
            </h3>
            {item.description ? <p>{item.description}</p> : null}
            {priceLabel(item.price, lang) ? <p>{priceLabel(item.price, lang)}</p> : null}
            <DietTags tags={item.tags} lang={lang} />
            <AllergenList allergens={item.allergens} lang={lang} />
          </li>
        ))}
      </ul>
      {set ? (
        <p>
          {d.setPrice}: {set}
        </p>
      ) : null}
      {offer.note ? <p>{offer.note}</p> : null}
    </>
  );
}
