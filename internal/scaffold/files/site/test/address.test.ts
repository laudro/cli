import { describe, expect, it } from "vitest";
import { fullAddress } from "@/lib/address";

describe("fullAddress", () => {
  it("joins street, postcode and city, country with commas", () => {
    expect(
      fullAddress(
        { address: "Näidise 1", postcode: "10111", city: "Tallinn", country: "EE" },
        "et",
      ),
    ).toBe("Näidise 1, 10111 Tallinn, Eesti");
  });
  it("skips empty parts", () => {
    expect(fullAddress({ address: "Näidise 1", city: "Tallinn", postcode: null }, "en")).toBe(
      "Näidise 1, Tallinn",
    );
    expect(fullAddress({ address: null, postcode: null, city: null }, "en")).toBeNull();
  });
});
