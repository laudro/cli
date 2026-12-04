import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { notFound } from "next/navigation";
import { createClient } from "@laudrohq/sdk/core";
import {
  dictionary,
  servedLangs,
  setSiteMessages,
  type PackFile,
  type Dictionary,
  type SiteLanguages,
} from "@laudrohq/site-kit";

// No `server-only` here: the proxy imports this file too. It runs on the server only.

/** The site's own words: `src/messages/<code>.json`. They change pack words; see `dictionary()`. */
const MESSAGES_DIR = join(process.cwd(), "src", "messages");
const FILE = /^([a-z]{2,3}(?:-[A-Z]{2})?)\.json$/;

let files: Record<string, PackFile> | null = null;

/** Reads the site's message files once and hands them to the site kit. No API request. */
export function siteMessageFiles(): Record<string, PackFile> {
  if (files) return files;
  const out: Record<string, PackFile> = {};
  let names: string[] = [];
  try {
    names = readdirSync(MESSAGES_DIR);
  } catch {
    // No folder: the site changes no pack word.
  }
  for (const name of names) {
    const code = FILE.exec(name)?.[1];
    if (!code) continue;
    out[code] = JSON.parse(readFileSync(join(MESSAGES_DIR, name), "utf8")) as PackFile;
  }
  files = out;
  setSiteMessages(out);
  return out;
}

/**
 * `dictionary(lang)` with the site's own words (`src/messages/<code>.json`) loaded first. Use it in
 * server code in place of `dictionary`; it needs no API request, so it works when the API is down.
 */
/** The site's own words for `lang` (`src/messages/<lang>.json`), or undefined. Plain JSON: safe to pass to a client component. */
export function siteMessages(lang: string): PackFile | undefined {
  return siteMessageFiles()[lang];
}

export function siteDictionary(lang: string): Dictionary {
  siteMessageFiles();
  return dictionary(lang);
}

export interface SiteLangs {
  defaultLang: string;
  /** Languages the site serves, default first. */
  served: string[];
  /** In `site.languages`, but with no pack and no site file: not served. */
  unserved: string[];
}

/** The served languages of a `GET /v1/site` answer. */
export function langsOf(site: SiteLanguages): SiteLangs {
  const { served, unserved } = servedLangs(site, Object.keys(siteMessageFiles()));
  return { defaultLang: site.default_lang, served, unserved };
}

/** Languages shown in the language switch, `hreflang` and the sitemap. */
export function enabledLangs(site: SiteLanguages): string[] {
  return langsOf(site).served;
}

const TTL_MS = 60_000;

/**
 * A reader of the site's languages that asks the API at most once in 60 seconds and keeps the last
 * good answer when a read fails.
 */
export function createSiteLangs(
  read: () => Promise<SiteLanguages>,
  now: () => number = Date.now,
): () => Promise<SiteLangs> {
  let last: { at: number; value: SiteLangs } | null = null;
  let pending: Promise<SiteLangs> | null = null;
  return async () => {
    if (last && now() - last.at < TTL_MS) return last.value;
    pending ??= read().then(
      (site) => {
        last = { at: now(), value: langsOf(site) };
        return last.value;
      },
      () => {
        siteMessageFiles(); // The site's own words load even when the API is down.
        // Keep the last good answer, and try again after the TTL. With none yet, serve English.
        const value = last?.value ?? { defaultLang: "en", served: ["en"], unserved: [] };
        if (last) last = { at: now(), value };
        return value;
      },
    );
    try {
      return await pending;
    } finally {
      pending = null;
    }
  };
}

async function readFromApi(): Promise<SiteLanguages> {
  const apiUrl = process.env.LAUDRO_API_URL;
  const secret = process.env.LAUDRO_SITE_SECRET;
  if (!apiUrl || !secret) throw new Error("Set LAUDRO_API_URL and LAUDRO_SITE_SECRET.");
  const site = await createClient({ apiUrl, secret }).site();
  return { default_lang: site.default_lang, languages: site.languages };
}

/** `default_lang` and the served languages from `GET /v1/site`, cached in memory for 60 seconds. */
export const getSiteLangs = createSiteLangs(readFromApi);

/** One warning line for each language of the site that is not served. Call it at build. */
export async function warnUnservedLangs(): Promise<void> {
  const { unserved } = await getSiteLangs();
  for (const l of unserved) {
    console.warn(
      `[site] Language "${l}" is in the restaurant's languages but has no pack and no src/messages/${l}.json. It is not served. Run "laudro lang add ${l}".`,
    );
  }
}

/** The `[lang]` segment, or a 404 when the site does not serve it. */
export async function langOf(params: Promise<{ lang: string }>): Promise<string> {
  const { lang } = await params;
  const { served } = await getSiteLangs();
  if (!served.includes(lang)) notFound();
  return lang;
}
