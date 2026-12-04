import { describe, expect, it } from "vitest";

import type { HomeOption } from "../worker/protocol";
import { defaultCountry, MAX_AIRLINE_NAME, randomSeed, sortByName, validAirlineName } from "./newGameRules";

const opt = (iso2: string): HomeOption => ({ iso2, nameKey: `country.${iso2}.name`, hub: "AAA", hubCityKey: "city.c.name", startCashCents: 1 });
const names: Record<string, string> = { DE: "Germany", AT: "Österreich", US: "United States", GB: "United Kingdom", ZA: "South Africa" };

describe("validAirlineName", () => {
  it("matches the simulation's 1–40 characters after trimming", () => {
    expect(validAirlineName("  ")).toBe(false);
    expect(validAirlineName(" A ")).toBe(true);
    expect(validAirlineName("x".repeat(MAX_AIRLINE_NAME))).toBe(true);
    expect(validAirlineName("x".repeat(MAX_AIRLINE_NAME + 1))).toBe(false);
    expect(validAirlineName("✈".repeat(MAX_AIRLINE_NAME))).toBe(true); // characters, not UTF-16 units
    expect(validAirlineName("😀".repeat(MAX_AIRLINE_NAME))).toBe(true);
  });
});

describe("sortByName", () => {
  it("sorts by the localized name, then ISO2", () => {
    const sorted = sortByName([opt("US"), opt("AT"), opt("DE"), opt("ZA"), opt("GB")], (o) => names[o.iso2] ?? "", "de");
    expect(sorted.map((o) => o.iso2)).toEqual(["DE", "AT", "ZA", "GB", "US"]);
    const same = sortByName([opt("B"), opt("A")], () => "x", "en");
    expect(same.map((o) => o.iso2)).toEqual(["A", "B"]);
  });
});

describe("defaultCountry", () => {
  const options = [opt("DE"), opt("GB"), opt("US")];
  it("uses the first language with a known region", () => {
    expect(defaultCountry(options, ["fr", "not a tag!", "en-FR", "en-US", "de-DE"])).toBe("US");
  });
  it("falls back to GB, then the first option", () => {
    expect(defaultCountry(options, ["en"])).toBe("GB");
    expect(defaultCountry([opt("DE")], [])).toBe("DE");
    expect(defaultCountry([], ["en-US"])).toBeUndefined();
  });
});

describe("randomSeed", () => {
  it("returns a 32-bit integer", () => {
    expect(randomSeed((b) => b.fill(4_000_000_000))).toBe(4_000_000_000);
    const s = randomSeed();
    expect(Number.isInteger(s) && s >= 0 && s < 2 ** 32).toBe(true);
  });
});
