import { describe, expect, it } from "vitest";
import { pageHrefs, pageKeyFromSlug, pageSlug } from "@/lib/routes";

const SITE = { default_lang: "et", languages: ["et", "en"] };

describe("page slugs", () => {
  it("pageSlug maps a key and keeps unlisted keys", () => {
    expect(pageSlug("meist")).toBe("about");
    expect(pageSlug("kontakt")).toBe("kontakt");
  });

  it("pageKeyFromSlug maps a slug back to the key", () => {
    expect(pageKeyFromSlug("about")).toBe("meist");
    expect(pageKeyFromSlug("kontakt")).toBe("kontakt");
  });

  it("the default list serves the demo page meist at /about and /en/about", () => {
    expect(pageHrefs("meist", SITE)).toEqual({ et: "/about", en: "/en/about" });
  });

  it("a key without an entry keeps slug = key", () => {
    expect(pageHrefs("menuu", SITE)).toEqual({ et: "/menuu", en: "/en/menuu" });
  });
});
