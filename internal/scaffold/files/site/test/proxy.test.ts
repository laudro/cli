import { NextRequest } from "next/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubApi, stubSiteEnv, SITE } from "./helpers";

beforeEach(() => {
  stubSiteEnv();
  vi.resetModules();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

async function run(path: string, site: Record<string, unknown>) {
  stubApi({ "/site": { body: { ...SITE, ...site } } });
  const { proxy } = await import("@/proxy");
  return proxy(new NextRequest(`http://site.test${path}`));
}
const rewrite = (res: Response) => res.headers.get("x-middleware-rewrite");

describe("proxy", () => {
  it("serves the default language at the root and rewrites it to the [lang] segment", async () => {
    const res = await run("/menu", { default_lang: "en", languages: ["en"] });
    expect(rewrite(res)).toBe("http://site.test/en/menu");
  });

  it("does not redirect a one-language site to a language prefix", async () => {
    const res = await run("/", { default_lang: "en", languages: ["en"] });
    expect(res.status).toBe(200);
    expect(rewrite(res)).toBe("http://site.test/en");
  });

  it("takes /<code>/... as a language when the site serves it", async () => {
    const res = await run("/en/book", { default_lang: "et", languages: ["et", "en"] });
    expect(rewrite(res)).toBe("http://site.test/en/book");
  });

  it("redirects /<default>/... to the root path with 308", async () => {
    const res = await run("/et/menu", { default_lang: "et", languages: ["et", "en"] });
    expect(res.status).toBe(308);
    expect(res.headers.get("location")).toBe("http://site.test/menu");
  });

  it("treats a code that is not served as a path of the default language", async () => {
    const res = await run("/ja/menu", { default_lang: "en", languages: ["en", "ja"] });
    // ja has no pack and the test site has no src/messages/ja.json
    expect(rewrite(res)).toBe("http://site.test/en/ja/menu");
  });
});
