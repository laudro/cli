import { addDays, formatDate, isoWeekday, type SiteLang } from "@laudrohq/site-kit";

export type LangParams = { params: Promise<{ lang: string }> };

export const T = {
  et: {
    heroBook: "Broneeri laud",
    heroMenu: "Vaata menüüd",
    lunchToday: "Tänane päevapakkumine",
    fullMenu: "Kogu menüü",
    bookTitle: "Broneeri laud",
    bookIntro: "Saada broneeringusoov. Kinnitame selle telefoni või e-kirja teel.",
    bookContactHint: "Telefon või e-post on piisav. Ühe neist me vajame, et sinuga ühendust võtta.",
    guestTitle: "Sinu broneering",
    guestNotFound: "Broneeringut ei leitud. Link võib olla aegunud.",
    guestUnavailable: "Broneeringut ei saa praegu näidata. Proovi hiljem uuesti.",
    guestWhen: "Aeg",
    guestGuests: "Külalisi",
    guestName: "Nimi",
    guestStatusLabel: "Seis",
    guestStatus: {
      new: "Ootab kinnitust",
      confirmed: "Kinnitatud",
      declined: "Tagasi lükatud",
      cancelled: "Tühistatud",
      expired: "Aegunud",
      no_show: "Ei ilmunud kohale",
    },
    guestChangeWaiting: "Muudatussoov ootab kinnitust:",
    guestCall: "Selle broneeringu muutmiseks või tühistamiseks helista:",
    guestCancel: "Tühista broneering",
    guestCancelSure: "Kas tühistame broneeringu?",
    guestCancelYes: "Jah, tühista",
    guestCancelNo: "Ei, jäta alles",
    guestChangeTitle: "Muuda broneeringut",
    guestChangeIntro: "Vali uus päev, kellaaeg ja külaliste arv.",
    guestDate: "Päev",
    guestTime: "Kellaaeg",
    guestParty: "Külaliste arv",
    guestChangeSend: "Saada muudatus",
    guestSending: "Saadame…",
    guestCancelled: "Broneering on tühistatud.",
    guestChanged: "Broneering on muudetud.",
    guestChangeAsked: "Muudatussoov on saadetud. Kinnitame selle telefoni või e-kirja teel.",
    guestErrGone: "Broneeringut ei leitud. Link võib olla aegunud.",
    guestErrState: "Broneeringut ei saa enam siin muuta. Helista meile.",
    guestErrHours: "Sel ajal me broneeringut ei võta. Vali teine päev või kellaaeg.",
    guestErrBusy: "Liiga palju katseid. Proovi hiljem uuesti.",
    guestErrGeneric: "Midagi läks valesti. Proovi uuesti.",
    bookCall: "Soovid helistada?",
    bookProvider: "Broneeri veebis",
    bookNone: "Veebis broneerida veel ei saa.",
    eventsTitle: "Üritused",
    eventsIntro: "Sünnipäev, firmaõhtu või pulmad? Kirjuta meile ja teeme pakkumise.",
    menuTitle: "Menüü",
    bookNotConfirmed:
      "See on broneeringusoov, mitte kinnitatud broneering. Laud on sinu jaoks broneeritud alles siis, kui oleme soovi kinnitanud.",
    llmsInstant:
      "Laua saab broneerida veebis kohe: aeg kinnitatakse e-kirjaga, ootamata personali.",
    bookInstantIntro: "Vali aeg ja broneeri laud kohe. Kinnituse saad e-kirjaga.",
    bookUnknownHint:
      "Vaata oma e-posti: kui kinnitus on kohal, on laud broneeritud. Muidu proovi uuesti või helista:",
    bookingHours: "Broneerimise ajad",
    phone: "Telefon",
    email: "E-post",
    address: "Aadress",
    map: "Kaart",
    social: "Sotsiaalmeedia",
    contactTitle: "Kirjuta meile",
    visit: "Asukoht",
    guests: "Külaliste arv",
    packagePrice: "Hind",
    packageNone: "Pakette pole.",
    noMenu: "Menüü puudub.",
    fallbackBlock: "Sisuosa tüüp",
    pages: "Lehed",
    kindBooking: "Broneerimise ajad",
    openMap: "Ava kaardil",
    day: "Päev",
    pickDay: "Vali päev",
    timesLoading: "Otsime vabu aegu…",
    noTimesClosed: "Sel päeval on meil suletud.",
    noTimesLeft: "Sel päeval pole enam vabu aegu.",
    pickDayFirst: "Vali esmalt päev.",
    bookAhead: (n: number) => `Broneerida saab kuni ${n} päeva ette.`,
    bookParty: (min: number, max: number) => `Laud ${min}–${max} inimesele.`,
    bookLead: (min: number) =>
      min >= 60
        ? `Broneeri vähemalt ${Math.round(min / 60)} h ette.`
        : `Broneeri vähemalt ${min} min ette.`,
    lunchTitle: "Päevapakkumine",
    lunchWholeWeek: "Terve nädal",
    lunchPrevWeek: "Eelmine nädal",
    lunchNextWeek: "Järgmine nädal",
    lunchMovedOn: "Selle nädala päevapakkumised on läbi. Siin on järgmise nädala omad.",
    hoursToday: "Täna",
    nextDays: (n: number) => `Erandlikud lahtiolekuajad järgmise ${n} päeva jooksul`,
  },
  en: {
    heroBook: "Book a table",
    heroMenu: "See the menu",
    lunchToday: "Today's lunch",
    fullMenu: "Full menu",
    bookTitle: "Book a table",
    bookIntro: "Send a booking request. We confirm it by phone or email.",
    bookContactHint: "A phone number or an email is enough. We need one of them to reach you.",
    guestTitle: "Your booking",
    guestNotFound: "We could not find this booking. The link may have expired.",
    guestUnavailable: "We cannot show this booking right now. Try again later.",
    guestWhen: "When",
    guestGuests: "Guests",
    guestName: "Name",
    guestStatusLabel: "Status",
    guestStatus: {
      new: "Waiting for confirmation",
      confirmed: "Confirmed",
      declined: "Declined",
      cancelled: "Cancelled",
      expired: "Expired",
      no_show: "No show",
    },
    guestChangeWaiting: "A change is waiting for confirmation:",
    guestCall: "To change or cancel this booking, call:",
    guestCancel: "Cancel booking",
    guestCancelSure: "Cancel this booking?",
    guestCancelYes: "Yes, cancel it",
    guestCancelNo: "No, keep it",
    guestChangeTitle: "Change booking",
    guestChangeIntro: "Pick a new day, time and number of guests.",
    guestDate: "Day",
    guestTime: "Time",
    guestParty: "Number of guests",
    guestChangeSend: "Send change",
    guestSending: "Sending…",
    guestCancelled: "The booking is cancelled.",
    guestChanged: "The booking is changed.",
    guestChangeAsked: "Your change request is sent. We confirm it by phone or email.",
    guestErrGone: "We could not find this booking. The link may have expired.",
    guestErrState: "This booking can no longer be changed here. Call us.",
    guestErrHours: "We do not take bookings at that time. Pick another day or time.",
    guestErrBusy: "Too many tries. Try again later.",
    guestErrGeneric: "Something went wrong. Try again.",
    bookCall: "Prefer to call?",
    bookProvider: "Book online",
    bookNone: "Booking is not open yet.",
    eventsTitle: "Events",
    eventsIntro: "Birthday, company party or wedding? Write to us and we will send an offer.",
    menuTitle: "Menu",
    bookNotConfirmed:
      "This is a booking request, not a confirmed reservation. The table is yours only when we confirm the request.",
    llmsInstant:
      "Tables can be booked online at once: the time is confirmed by email with no staff step.",
    bookInstantIntro: "Pick a time and book your table at once. We email you the confirmation.",
    bookUnknownHint:
      "Check your email: if the confirmation is there, your table is booked. Otherwise try again or call:",
    bookingHours: "Booking hours",
    phone: "Phone",
    email: "Email",
    address: "Address",
    map: "Map",
    social: "Social links",
    contactTitle: "Write to us",
    visit: "Visit",
    guests: "Guests",
    packagePrice: "Price",
    packageNone: "No packages.",
    noMenu: "No menu.",
    fallbackBlock: "Content block type",
    pages: "Pages",
    kindBooking: "Booking hours",
    openMap: "Open in map",
    day: "Day",
    pickDay: "Pick a day",
    timesLoading: "Looking for free times…",
    noTimesClosed: "We are closed that day.",
    noTimesLeft: "No times left that day.",
    pickDayFirst: "Pick a day first.",
    bookAhead: (n: number) => `You can book up to ${n} days ahead.`,
    bookParty: (min: number, max: number) => `Tables for ${min}–${max} guests.`,
    bookLead: (min: number) =>
      min >= 60
        ? `Book at least ${Math.round(min / 60)} h ahead.`
        : `Book at least ${min} min ahead.`,
    lunchTitle: "Lunch",
    lunchWholeWeek: "Whole week",
    lunchPrevWeek: "Previous week",
    lunchNextWeek: "Next week",
    lunchMovedOn: "This week's lunch is over. Here is next week's lunch.",
    hoursToday: "Today",
    nextDays: (n: number) => `Special days in the next ${n} days`,
  },
} as const;

type Texts = (typeof T)["en"];

/** The template texts of a page language. A language with no table here gets English. */
export function textsFor(lang: SiteLang): Texts {
  return (T as unknown as Record<string, Texts>)[lang] ?? T.en;
}

/** Text for a day with no free times: the note of a closed day, else the generic text. */
export function closedDayText(
  day: { closed: boolean; note?: string | null },
  texts: { noTimesClosed: string; noTimesLeft: string },
): string {
  if (!day.closed) return texts.noTimesLeft;
  return day.note?.trim() || texts.noTimesClosed;
}

/** Monday of an ISO week (`YYYY-Www`) as `YYYY-MM-DD`. */
function mondayOf(week: string): string {
  const jan4 = `${week.slice(0, 4)}-01-04`;
  return addDays(jan4, 1 - isoWeekday(jan4) + (Number(week.slice(6)) - 1) * 7);
}

/**
 * The dates of a lunch week: `23–27 November` (en), `23.–27. november` (et). It spans the days
 * the API returned; with none, Monday to Friday of the ISO week.
 */
export function weekLabel(week: string, days: { date: string }[], lang: SiteLang): string {
  const monday = mondayOf(week);
  const first = days[0]?.date ?? monday;
  const last = days[days.length - 1]?.date ?? addDays(monday, 4);
  if (first === last) return formatDate(first, lang);
  if (first.slice(0, 7) !== last.slice(0, 7)) {
    return `${formatDate(first, lang)} – ${formatDate(last, lang)}`;
  }
  const day = String(Number(first.slice(8)));
  // A language that writes a dot after the day (`23.–27. november`) keeps it.
  const dot = /^\d+\./.test(formatDate(first, lang)) ? "." : "";
  return `${day}${dot}–${formatDate(last, lang)}`;
}
