import i18next, { type TFunction } from "i18next";
import ICU from "i18next-icu";

import content from "../../../content/i18n/en.json";
import web from "./en.json";
import type { Locale } from "./locale";
import { pseudoCatalog } from "./pseudo";

/**
 * Country and city names (`country.<iso2>.name`, `city.<id>.name`) from the
 * world data, in the `world` namespace. Loaded as a separate chunk.
 */
async function worldNames(): Promise<Record<string, string>> {
  const mod: { default: Record<string, string> } = await import("../../../content/i18n/world/en.json");
  return mod.default;
}

/**
 * One catalog: the simulation's texts (content/i18n: error keys, plane and
 * holiday names, notifications) plus the UI's own; the UI wins on overlap.
 */
const en: Record<string, string> = { ...content, ...web };

/** Initialises i18next with ICU MessageFormat and returns the translate function (ADR-0016). */
export async function initI18n(locale: Locale): Promise<TFunction> {
  const world = await worldNames();
  return i18next.use(ICU).init({
    lng: locale,
    fallbackLng: "en",
    resources: {
      en: { translation: en, world },
      "en-XA": { translation: pseudoCatalog(en), world: pseudoCatalog(world) },
    },
    interpolation: { escapeValue: false }, // Preact escapes output
  });
}
