import type { TFunction } from "i18next";

import { formatMoney, type Locale } from "../i18n/locale";
import type { WorldData } from "../map/worlddata";

export { formatMoney };

/** The i18n key of a city name, as sim/content.CityNameKey ("ne:12" → "city.ne_12.name"). */
export function cityKey(cityId: string): string {
  return `city.${cityId.replace(/[:-]/g, "_").toLowerCase()}.name`;
}

export function countryName(t: TFunction, iso2: string): string {
  return t(`country.${iso2.toLowerCase()}.name`, { ns: "world" });
}

/** "London (LHR)" for an airport, from the world names. */
export function airportName(t: TFunction, data: WorldData, iata: string): string {
  const a = data.byIata.get(iata);
  return a ? `${t(cityKey(a.cityId), { ns: "world" })} (${iata})` : iata;
}

/** A signed amount, e.g. "+$1,200" / "−$3,400". */
export function signedMoney(cents: number, locale: Locale): string {
  const s = formatMoney(Math.abs(cents), locale);
  return cents < 0 ? `−${s}` : `+${s}`;
}

export function percent(x: number, locale: Locale): string {
  return new Intl.NumberFormat(locale === "en-XA" ? "en" : locale, { style: "percent", maximumFractionDigits: 0 }).format(x);
}

export function number(x: number, locale: Locale): string {
  return new Intl.NumberFormat(locale === "en-XA" ? "en" : locale, { maximumFractionDigits: 0 }).format(x);
}

/** Short month name (1–12) in the player's locale. */
export function monthName(month: number, locale: Locale): string {
  return new Intl.DateTimeFormat(locale === "en-XA" ? "en" : locale, { month: "short", timeZone: "UTC" }).format(Date.UTC(2001, month - 1, 1));
}
