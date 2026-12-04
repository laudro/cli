import { describe, expect, it } from "vitest";
import { formatPhone } from "@/lib/phone";

describe("formatPhone", () => {
  it("groups an unspaced +372 number readably", () => {
    expect(formatPhone("+37200000000")).toBe("+372 0000 0000");
    expect(formatPhone("+3725123456")).toBe("+372 512 3456");
  });
  it("leaves numbers that are already spaced or from other countries alone", () => {
    expect(formatPhone("+372 5123 4567")).toBe("+372 5123 4567");
    expect(formatPhone("+358401234567")).toBe("+358401234567");
    expect(formatPhone("not a number")).toBe("not a number");
  });
});
