import type { TFunction } from "i18next";
import { useMemo, useState } from "preact/hooks";

import { formatMoney, type Locale } from "../i18n/locale";
import type { Difficulty, HomeOption, NewGameParams } from "../worker/protocol";
import { DIFFICULTIES, defaultCountry, MAX_AIRLINE_NAME, randomSeed, sortByName, validAirlineName } from "./newGameRules";

export interface NewGameProps {
  t: TFunction;
  locale: Locale;
  options: HomeOption[] | undefined;
  onStart: (params: NewGameParams) => void;
  /** Shown when a game is running, to go back to it. */
  onCancel?: (() => void) | undefined;
}

/** New-game screen: airline name, home country and difficulty (VISION "Game start"). */
export function NewGame({ t, locale, options, onStart, onCancel }: NewGameProps) {
  const countryName = (o: HomeOption) => t(o.nameKey, { ns: "world" });
  const sorted = useMemo(() => sortByName(options ?? [], countryName, locale === "en-XA" ? "en" : locale), [options, locale]);
  const [name, setName] = useState("");
  const [home, setHome] = useState<string | undefined>();
  const [difficulty, setDifficulty] = useState<Difficulty>("normal");
  const [touched, setTouched] = useState(false);

  if (options === undefined) {
    return <p>{t("app.loading.sim")}</p>;
  }
  const country = home ?? defaultCountry(options, navigator.languages);
  const chosen = options.find((o) => o.iso2 === country);
  const nameOk = validAirlineName(name);

  const submit = (e: Event) => {
    e.preventDefault();
    setTouched(true);
    if (!nameOk || chosen === undefined) return;
    onStart({ seed: randomSeed(), airlineName: name.trim(), homeCountry: chosen.iso2, difficulty });
  };

  return (
    <form onSubmit={submit} noValidate>
      <h2>{t("newgame.title")}</h2>
      <label>
        {t("newgame.airline_name.label")}
        <input
          value={name}
          maxLength={MAX_AIRLINE_NAME}
          required
          aria-invalid={touched && !nameOk}
          onInput={(e) => setName(e.currentTarget.value)}
        />
      </label>
      {touched && !nameOk && <p role="alert">{t("errors.newgame.airline_name")}</p>}

      <label>
        {t("newgame.home_country.label")}
        <select value={country} onChange={(e) => setHome(e.currentTarget.value)}>
          {sorted.map((o) => (
            <option key={o.iso2} value={o.iso2}>
              {countryName(o)}
            </option>
          ))}
        </select>
      </label>
      {chosen && (
        <p>
          {t("newgame.home_country.summary", {
            city: t(chosen.hubCityKey, { ns: "world" }),
            iata: chosen.hub,
            cash: formatMoney(chosen.startCashCents, locale),
          })}
        </p>
      )}

      <fieldset>
        <legend>{t("newgame.difficulty.label")}</legend>
        {DIFFICULTIES.map((d) => (
          <label key={d}>
            <input type="radio" name="difficulty" value={d} checked={difficulty === d} onChange={() => setDifficulty(d)} />
            {t(`newgame.difficulty.${d}`)}
          </label>
        ))}
      </fieldset>

      <button type="submit">{t("newgame.start")}</button>
      {onCancel && (
        <button type="button" onClick={onCancel}>
          {t("newgame.cancel")}
        </button>
      )}
    </form>
  );
}
