---
description: How a site picks, routes and translates its languages with the site kit.
---

# Languages and fallback

- A site has any languages. `site().languages` lists them and `site().default_lang` is the default. Nothing is fixed to Estonian or English.
- The default language lives at `/`. Every other language lives under `/<code>/`, for example `/fi/menu`. `/<default>/...` redirects (308) to the root path.
- Pass `lang` to every read: `laudro.menus({ lang })`. Without it the API answers in the default language.
- Missing text in the asked language comes back in the default language, and the object carries `lang_fallback: true`. Show the text. Do not hide the item and do not print "[EN]" or a warning. Staff fix it in the console.
- Route paths: `routeMap(...)`, `localePath(lang, "/menu", defaultLang)`, `splitLocale(pathname, { defaultLang, served })` and `alternatesFor(...)` (for `hreflang`) are in `@laudrohq/site-kit`. The default map uses the same path in every language. Editing the map is not supported yet.
- `servedLangs(site, siteMessageLangs)` returns the languages the site can show (`served`) and the ones it cannot (`unserved`). A language is served when the site kit has a pack for it, or the site has a `src/messages/<code>.json` file. The default language is always served. The build warns once for each unserved language.
- Fixed site words (day names, "open until") come from `dictionary(lang)`. Restaurant content (names, dishes, prices, hours) comes from the API only.
- The pack words are made by people, not by AI. Do not ask an AI to fill them.
- To change a word or add a language the kit has no pack for, put the words in `src/messages/<code>.json`. They win over the pack. The site reads the file on the server and passes it to `dictionary`.
- The CLI manages languages: `laudro lang add <code>`, `laudro lang remove <code>`, `laudro lang list`, `laudro lang default <code>` and `laudro lang pull` (writes the `src/messages/<code>.json` files).
- `laudro lang add <code>` says where the words come from. Built in (`en`, `et`): the site kit has them. Approved: the organisation approved the words on the developer site, and the CLI writes them to `src/messages/<code>.json` (an existing file stays). None: the CLI copies the English words, warns, and prints a link to draft and approve the words on the developer site. Do not translate them yourself.
- `laudro lang pull` rewrites the file of every language that has approved words, and says it replaced the file. Hand edits in that `src/messages/<code>.json` are lost: put word changes in the review page of the developer site instead.
- The switcher shows only when the site has two or more served languages.
- Do not translate restaurant content in your own code. Do not hard-code it.

```ts
import { dictionary, localePath } from "@laudrohq/site-kit";

const site = await laudro.site();
const lang = site.languages.includes(param) ? param : site.default_lang;
const menu = await laudro.menus({ lang });
const href = localePath(lang, "/menu", site.default_lang);
const words = dictionary(lang);
```
