import { airlines, countries, PLAYER } from "../../game/entities";
import { useStore } from "../../game/store";
import { Action } from "../Action";
import { useUi } from "../context";
import { airportName, countryName } from "../format";
import { airportLevel, Facts, Section } from "./common";

export function CountryPanel({ iso2 }: { iso2: string }) {
  const { t, game, data, select } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const owner = countries(world)[iso2]?.ownerId ?? "";
  const ownerName = owner === PLAYER ? t("panel.country.owner_you") : owner ? (airlines(world)[owner]?.name ?? owner) : t("panel.country.owner_none");
  const airports = data.airports.filter((a) => a.iso2 === iso2);
  return (
    <div class="panel-body">
      <h2>{countryName(t, iso2)}</h2>
      <Facts rows={[[t("panel.country.owner"), ownerName], [t("panel.country.airports"), airports.length]]} />
      {!owner && <Action cmd={{ type: "buyCountry", country: iso2 }} label={t("panel.country.buy")} primary />}
      {owner === PLAYER && <p class="hint">{t("panel.country.owned_hint")}</p>}
      {owner && owner !== PLAYER && <p class="hint">{t("panel.country.rival_hint")}</p>}
      {airports.length > 0 && (
        <Section title={t("panel.country.airports")}>
          <ul class="list">
            {airports.map((a) => (
              <li key={a.iata}>
                <button type="button" class="link" onClick={() => select({ kind: "airport", iata: a.iata })}>
                  {airportName(t, data, a.iata)}
                </button>
                <span class="tag">{t("panel.airport.level_short", { level: airportLevel(world, a) })}</span>
              </li>
            ))}
          </ul>
        </Section>
      )}
    </div>
  );
}
