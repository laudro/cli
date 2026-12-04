---
description: How to read and show menus, prices, sold-out items and the 14 allergens.
---

# Menus and allergens

Read `menus({ lang, kind })`. `kind` is `main`, `drinks`, `lunch`, `kids` or `event`. Menus come in the order staff set in the console (`position`), then by creation time.

## Shape

`menus[]` -> `sections[]` -> `items[]`. An item has `name`, `description`, `tagline`, `ingredients`, `price`, `sold_out`, `sold_out_until`, `image`, `allergens`, `tags`, `variants` and `lang_fallback`. Show all of the data the API sends.

- `price` is `{ cents, currency }` or `null`. Format with `formatMoney(price, lang)` or `priceLabel(price, lang)`. Show nothing for `null`; do not print "0".
- `variants[]` each have a `name` and their own `price` (also nullable).
- `sold_out` is true while `sold_out_until` is today or later. Show the item as sold out; do not remove it. `soldOutUntilLabel` makes the text.
- `tags` are `vegan`, `vegetarian`, `gluten_free`, `lactose_free`, `spicy`, `new`, `popular`, `chef_choice` and `kids`.

## Allergens: never invent them

- Show only what the API returns in `allergens`. The API returns only allergens that staff confirmed. AI guesses are never public.
- An empty `allergens` array means "no confirmed allergens". It does not mean "free of allergens". Do not write "allergen-free".
- Do not work out allergens from the dish name, the `description` or the `ingredients` text. `ingredients` is free text for guests, not allergen data.
- Each allergen has `code` (one of 14: `gluten`, `crustaceans`, `eggs`, `fish`, `peanuts`, `soybeans`, `milk`, `nuts`, `celery`, `mustard`, `sesame`, `sulphites`, `lupin`, `molluscs`), `name`, `icon` and `state`. `state` is `contains` or `may_contain`. Show the difference.
- Site kit helpers: `allergenName(a, lang)`, `allergenLetter(a, codes?)`, `uniqueAllergens(list)` (a legend) and `menuAllergens(menu)` (all allergens of a menu).
- The letters in `ALLERGEN_CODES` are fixed restaurant codes (Estonian initials, as on the menu board). They are the same in every language, so a guest sees the same letter on every page. To use other letters, pass `codes` to `allergenLetter(a, codes)`.
- Do not drop an item because it has allergens.

```ts
import { allergenName, formatMoney, uniqueAllergens } from "@laudrohq/site-kit";

const { menus } = await laudro.menus({ lang });
for (const item of menus.flatMap((m) => m.sections.flatMap((s) => s.items))) {
  const price = formatMoney(item.price, lang);
  const allergens = item.allergens.map((a) => `${allergenName(a, lang)} (${a.state})`);
}
```
