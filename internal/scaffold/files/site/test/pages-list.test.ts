import { describe, expect, it } from "vitest";
import {
  type Page,
  PAGES,
  navLinks,
  navPageKeys,
  pageHrefs,
  pageSlug,
  resolvePublic,
  sitemapPaths,
} from "@/lib/routes";

const GALLERY: Page = {
  key: "gallery",
  slug: "/gallery",
  label: { et: "Galerii", en: "Gallery" },
  internal: "/gallery",
  nav: true,
};
const LIST = [...PAGES, GALLERY];
const ET = { default_lang: "et", languages: ["et", "en"] };
const EN = { default_lang: "en", languages: ["en", "fi"] };

describe("PAGES", () => {
  it("one path per page for every language: the English slugs, default at the root", () => {
    expect(resolvePublic("et", "/book", "et")).toEqual({ rewrite: "/et/book" });
    expect(resolvePublic("en", "/book", "et")).toEqual({ rewrite: "/en/book" });
    expect(resolvePublic("en", "/", "et")).toEqual({ rewrite: "/en" });
    expect(pageHrefs("meist", ET)).toEqual({ et: "/about", en: "/en/about" });
    expect(pageHrefs("meist", EN)).toEqual({ en: "/about", fi: "/fi/about" });
  });

  it("one new entry gets a public URL in every language", () => {
    expect(resolvePublic("fi", "/gallery", "en", LIST)).toEqual({ rewrite: "/fi/gallery" });
    expect(sitemapPaths(EN, LIST)).toContainEqual({ en: "/gallery", fi: "/fi/gallery" });
  });

  it("a new entry appears in the nav with its label, English for a language with none", () => {
    expect(navLinks("et", ET, LIST).map((l) => [l.href, l.label])).toContainEqual([
      "/gallery",
      "Galerii",
    ]);
    expect(navLinks("fi", EN, LIST).map((l) => [l.href, l.label])).toContainEqual([
      "/fi/gallery",
      "Gallery",
    ]);
  });

  it("the sitemap lists CMS pages too, in PAGES order, home first", () => {
    const paths = sitemapPaths(ET);
    expect(paths).toHaveLength(PAGES.length);
    expect(paths[0]).toEqual({ et: "/", en: "/en" });
    expect(paths).toContainEqual({ et: "/about", en: "/en/about" });
  });

  it("a one-language site has no prefix", () => {
    const one = { default_lang: "en", languages: ["en"] };
    expect(sitemapPaths(one)[0]).toEqual({ en: "/" });
    expect(navLinks("en", one).map((l) => l.href)).toContain("/book");
  });

  it("a page without a folder is a CMS page: slug and nav keys come from it", () => {
    const cms: Page = { key: "kontakt", slug: "contact", nav: true };
    const list = [...PAGES, cms];
    expect(navPageKeys(list)).toEqual(["meist", "kontakt"]);
    expect(pageSlug("kontakt", list)).toBe("contact");
    expect(resolvePublic("en", "/contact", "en", list)).toEqual({ rewrite: "/en/contact" });
  });
});
