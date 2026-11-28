import type { Difficulty, HomeOption } from "../worker/protocol";

/** Longest airline name, as in sim.MaxAirlineNameLen. */
export const MAX_AIRLINE_NAME = 40;

export const DIFFICULTIES: Difficulty[] = ["easy", "normal", "hard"];

/** The same rule as sim.NewGame: 1–40 characters after trimming. */
export function validAirlineName(name: string): boolean {
  const n = [...name.trim()].length;
  return n >= 1 && n <= MAX_AIRLINE_NAME;
}

/** Options sorted by their localized country name. */
export function sortByName(options: HomeOption[], name: (o: HomeOption) => string, locale: string): HomeOption[] {
  const collator = new Intl.Collator(locale);
  return [...options].sort((a, b) => collator.compare(name(a), name(b)) || a.iso2.localeCompare(b.iso2));
}

/** The country from the browser's language region (e.g. en-US → US), else GB, else the first option. */
export function defaultCountry(options: HomeOption[], languages: readonly string[]): string | undefined {
  const has = (iso2: string | undefined) => iso2 !== undefined && options.some((o) => o.iso2 === iso2);
  for (const lang of languages) {
    let region: string | undefined;
    try {
      region = new Intl.Locale(lang).region;
    } catch {
      continue; // not a valid language tag
    }
    if (has(region)) return region;
  }
  return has("GB") ? "GB" : options[0]?.iso2;
}

/** A random 32-bit seed for a new game. */
export function randomSeed(random: (b: Uint32Array<ArrayBuffer>) => void = (b) => crypto.getRandomValues(b)): number {
  const b = new Uint32Array(1);
  random(b);
  return b[0] ?? 0;
}
