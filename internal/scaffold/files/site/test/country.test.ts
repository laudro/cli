import { describe, expect, it } from "vitest";
import { countryName } from "@/lib/country";

describe("countryName", () => {
  it("names the country in the page language", () => {
    expect(countryName("EE", "en")).toBe("Estonia");
    expect(countryName("EE", "et")).toBe("Eesti");
  });
  it("falls back to the code", () => {
    expect(countryName("not a code", "en")).toBe("not a code");
  });
});
