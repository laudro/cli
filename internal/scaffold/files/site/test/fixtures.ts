import { addDays, isoDateIn, isoWeekday } from "@laudrohq/site-kit";
import { SITE } from "./helpers";

const ID = (n: number) => `a0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const eur = (cents: number) => ({ cents, currency: "EUR" });

export const FULL_SITE = {
  ...SITE,
  id: ID(1),
  site_id: ID(2),
  short_name: "Test",
  brand: { primary: "#1f6f5c" },
  social_links: { instagram: "https://instagram.com/example" },
  booking_mode: "request",
  contact: { phone: "+372 5555 0000", email: "hello@example.com", address: "Test tn 1, Tallinn" },
  lang: "et",
  lang_fallback: false,
  logo: null,
};

export const LOCATION = {
  id: ID(10),
  name: "Kohvik Test Vanalinn",
  address: "Test tn 1",
  city: "Tallinn",
  postcode: "10111",
  country: "EE",
  geo: { lat: 59.4, lng: 24.7 },
  phone: "+372 5555 0000",
  email: "hello@example.com",
  google_maps_url: "https://maps.example.com/test",
  timezone: "Europe/Tallinn",
  lang_fallback: false,
};

export const MENUS = {
  lang: "et",
  menus: [
    {
      id: ID(20),
      name: "Põhimenüü",
      description: "Meie põhimenüü kirjeldus",
      kind: "main",
      lang_fallback: false,
      sections: [
        {
          id: ID(21),
          name: "Suupisted",
          description: "Sektsiooni kirjeldus",
          lang_fallback: false,
          items: [
            {
              id: ID(22),
              name: "Hapukoore supp",
              description: "Kreemine supp",
              tagline: "Kodune · Soe",
              ingredients: "koor, kartul, till",
              price: eur(750),
              sold_out: true,
              sold_out_until: "2099-01-01",
              image: {
                id: ID(23),
                url: "https://img.example.com/supp.jpg",
                width: 800,
                height: 600,
                alt: "Supp kausis",
                blurhash: null,
                lang_fallback: false,
              },
              allergens: [
                { code: "milk", name: "Piim", icon: null, state: "contains" },
                { code: "gluten", name: "Gluteen", icon: null, state: "may_contain" },
              ],
              tags: ["vegetarian"],
              variants: [{ id: ID(24), name: "Suur", price: eur(950), lang_fallback: false }],
              lang_fallback: false,
            },
          ],
        },
      ],
    },
  ],
};

/** 14 days from today in the restaurant time zone. Day 3 is a special closed day. */
export function hoursBody() {
  const today = isoDateIn("Europe/Tallinn");
  const kind = (date: string, closed: boolean, special: boolean, note: string | null) => ({
    closed,
    special,
    note,
    intervals: closed
      ? []
      : [
          {
            opens: "11:00",
            closes: "22:00",
            opens_at: `${date}T11:00:00+02:00`,
            closes_at: `${date}T22:00:00+02:00`,
          },
        ],
  });
  const days = Array.from({ length: 14 }, (_, i) => {
    const date = addDays(today, i);
    const special = i === 3;
    return {
      date,
      weekday: isoWeekday(date),
      holiday: special ? "Pidupäev" : null,
      open: kind(date, special, special, special ? "Suletud pidu tõttu" : null),
      kitchen: kind(date, false, false, null),
      booking: null,
      lunch: null,
    };
  });
  return {
    from: today,
    to: addDays(today, 13),
    lang: "et",
    locations: [{ location_id: ID(10), timezone: "Europe/Tallinn", days }],
  };
}

export function lunchBody() {
  const date = isoDateIn("Europe/Tallinn");
  return {
    date,
    location_id: ID(10),
    next_date: null,
    lang: "et",
    offer: {
      id: ID(30),
      location_id: ID(10),
      date,
      status: "live",
      set_price: eur(1090),
      served_from: "12:00",
      served_to: "15:00",
      note: "Supp kaasas",
      lang_fallback: false,
      items: [
        {
          id: ID(31),
          name: "Päevasupp",
          description: "Köögivilja",
          price: eur(690),
          allergens: [{ code: "celery", name: "Seller", icon: null, state: "contains" }],
          tags: ["vegan"],
          sold_out: false,
          lang_fallback: false,
        },
      ],
    },
  };
}

export const BOOKING = {
  mode: "request",
  lang: "et",
  locations: [
    {
      location_id: ID(10),
      mode: "both",
      provider: "zenchef",
      provider_url: "https://book.example.com/test",
      min_party: 1,
      max_party: 12,
      min_lead_minutes: 60,
      max_days_ahead: 90,
      confirm_text: "Täname, võtame ühendust",
      phone: "+372 5555 0000",
      booking_hours: [1, 2, 3, 4, 5].map((weekday) => ({
        weekday,
        opens: "12:00",
        closes: "21:00",
      })),
      booking_hours_kind: "booking",
      lang_fallback: false,
    },
  ],
};

export const PACKAGES = {
  lang: "et",
  packages: [
    {
      id: ID(40),
      name: "Firmaõhtu pakett",
      description: "Eelroog, praad ja magustoit",
      min_guests: 10,
      max_guests: 60,
      price: eur(4500),
      price_unit: "per_person",
      lang_fallback: false,
    },
    {
      id: ID(41),
      name: "Pulmapakett",
      description: null,
      min_guests: null,
      max_guests: null,
      price: eur(120000),
      price_unit: "total",
      lang_fallback: false,
    },
  ],
};

export const PAGE = {
  id: ID(50),
  key: "meist",
  title: "Meist",
  lang: "et",
  lang_fallback: false,
  seo: { title: "Meist SEO", description: "Meie lugu" },
  blocks: [
    { type: "heading", level: 3, text: "Alapealkiri" },
    { type: "paragraph", text: "Esimene lõik\nteine rida" },
    { type: "list", items: ["Punkt üks", "Punkt kaks"] },
    { type: "quote", text: "Hea koht", cite: "Külaline" },
    { type: "image", src: "https://img.example.com/a.jpg", alt: "Saal", caption: "Meie saal" },
    { type: "image", src: "javascript:alert(1)", alt: "Paha" },
    { type: "cta", label: "Broneeri", href: "/broneeri" },
    { type: "gallery", title: "Galerii", photos: 3 },
  ],
};

export const ROUTES_OK = {
  "/site": { body: FULL_SITE },
  "/locations": { body: { lang: "et", locations: [LOCATION] } },
  "/hours": { body: hoursBody() },
  "/menus": { body: MENUS },
  "/lunch": { body: lunchBody() },
  "/booking": { body: BOOKING },
  "/events/packages": { body: PACKAGES },
  "/pages/meist": { body: PAGE },
};
