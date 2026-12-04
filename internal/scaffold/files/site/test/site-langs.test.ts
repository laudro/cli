import { describe, expect, it, vi } from "vitest";
import { createSiteLangs, langsOf } from "@/lib/site-langs";

describe("langsOf", () => {
  it("serves the languages with a pack and lists the others as unserved", () => {
    expect(langsOf({ default_lang: "en", languages: ["en", "et", "ja"] })).toEqual({
      defaultLang: "en",
      served: ["en", "et"],
      unserved: ["ja"],
    });
  });
});

describe("createSiteLangs", () => {
  it("reads the API once in 60 seconds and keeps the last good answer when a read fails", async () => {
    let t = 0;
    const read = vi
      .fn()
      .mockResolvedValueOnce({ default_lang: "et", languages: ["et", "en"] })
      .mockRejectedValue(new Error("down"));
    const get = createSiteLangs(read, () => t);
    expect((await get()).served).toEqual(["et", "en"]);
    t = 59_000;
    await get();
    expect(read).toHaveBeenCalledTimes(1);
    t = 61_000;
    expect((await get()).defaultLang).toBe("et");
    expect(read).toHaveBeenCalledTimes(2);
  });

  it("serves English when the first read fails", async () => {
    const get = createSiteLangs(() => Promise.reject(new Error("down")));
    expect(await get()).toEqual({ defaultLang: "en", served: ["en"], unserved: [] });
  });
});

describe("siteDictionary", () => {
  it("applies src/messages/<code>.json even when the API read failed", async () => {
    vi.resetModules();
    vi.doMock("node:fs", () => ({
      readdirSync: () => ["en.json"],
      readFileSync: () => JSON.stringify({ openingHours: "Our hours" }),
    }));
    const mod = await import("@/lib/site-langs");
    const get = mod.createSiteLangs(() => Promise.reject(new Error("down")));
    await get();
    expect(mod.siteDictionary("en").openingHours).toBe("Our hours");
    vi.doUnmock("node:fs");
  });
});

describe("siteMessages", () => {
  it("is plain JSON a server page can pass to a client component", async () => {
    vi.resetModules();
    const file = { "form.sendMessage": "Ping us", form: { sendBooking: "Reserve now" } };
    vi.doMock("node:fs", () => ({
      readdirSync: () => ["en.json"],
      readFileSync: () => JSON.stringify(file),
    }));
    const mod = await import("@/lib/site-langs");
    const m = mod.siteMessages("en");
    expect(JSON.parse(JSON.stringify(m))).toEqual(m);
    expect(m).toEqual(file);
    expect(mod.siteMessages("fr")).toBeUndefined();
    vi.doUnmock("node:fs");
  });
});
