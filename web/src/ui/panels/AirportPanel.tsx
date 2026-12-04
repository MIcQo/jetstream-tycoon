import { useEffect, useState } from "preact/hooks";

import type { RouteForecast } from "../../game/commands";
import { countries, landingRights, player, PLAYER, routes, sorted } from "../../game/entities";
import { useStore } from "../../game/store";
import { Action } from "../Action";
import { useUi } from "../context";
import { airportName, countryName, formatMoney, number, percent } from "../format";
import { access, airportLevel, Facts, Section } from "./common";

export function AirportPanel({ iata }: { iata: string }) {
  const { t, locale, game, data, select } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const tick = useStore(game.store, (s) => s.view?.tick ?? 0);
  const catalog = useStore(game.store, (s) => s.catalog);
  const a = data.byIata.get(iata);
  if (!a) return null;
  const level = airportLevel(world, a);
  const lv = catalog?.airportLevels[level - 1];
  const acc = access(world, a, tick);
  const lease = landingRights(world)[`${PLAYER}:${iata}`];
  const owner = countries(world)[a.iso2]?.ownerId ?? "";
  const isHub = (player(world)?.hubs ?? []).includes(iata);
  const flows = (player(world)?.hubFlows ?? []).filter((f) => f.hub === iata);
  const myRoutes = sorted(routes(world)).filter((r) => r.airlineId === PLAYER && (r.from === iata || r.to === iata));

  return (
    <div class="panel-body">
      <h2>{airportName(t, data, iata)}</h2>
      <p class="sub">
        <button type="button" class="link" onClick={() => select({ kind: "country", iso2: a.iso2 })}>
          {countryName(t, a.iso2)}
        </button>
      </p>
      <Facts
        rows={[
          [t("panel.airport.level"), lv ? t("panel.airport.level_detail", { level, tier: lv.maxPlaneTier, slots: lv.routeSlots }) : level],
          [t("panel.airport.runway"), t("panel.airport.runway_ft", { ft: number(a.runwayFt, locale) })],
          [t("panel.airport.access"), t(`panel.airport.access_${acc}`)],
          ...(isHub ? ([[t("panel.airport.hub"), t("panel.airport.hub_yes")]] as [string, string][]) : []),
          ...(lease ? ([[t("panel.airport.lease"), t("panel.airport.lease_detail", { cost: formatMoney(lease.yearlyLeaseCents, locale), day: Math.floor(lease.expiresTick / 24) })]] as [string, string][]) : []),
        ]}
      />
      <div class="actions">
        {acc === "closed" && <Action cmd={{ type: "activateAirport", airport: iata }} label={t("panel.airport.activate")} primary />}
        {acc === "owned" && <Action cmd={{ type: "upgradeAirport", airport: iata }} label={t("panel.airport.upgrade")} />}
        {acc === "owned" && !isHub && <Action cmd={{ type: "designateHub", airport: iata }} label={t("panel.airport.make_hub")} />}
        {isHub && <Action cmd={{ type: "removeHub", airport: iata }} label={t("panel.airport.remove_hub")} />}
        {acc === "none" && owner !== PLAYER && <Action cmd={{ type: "leaseLandingRights", airport: iata }} label={t("panel.airport.lease_rights")} primary />}
        {acc === "none" && !owner && <p class="hint">{t("panel.airport.buy_country_hint")}</p>}
        {lease && <Action cmd={{ type: "endLandingRights", airport: iata }} label={t("panel.airport.end_lease")} />}
      </div>
      {isHub && (
        <Section title={t("panel.airport.flows")}>
          {flows.length === 0 ? (
            <p class="hint">{t("panel.airport.no_flows")}</p>
          ) : (
            <ul class="list" data-testid="hub-flows">
              {flows.map((f) => (
                <li key={`${f.from}-${f.to}`}>
                  <span>
                    {airportName(t, data, f.from)} ⇄ {airportName(t, data, f.to)}
                  </span>
                  <span class="tag">{t("panel.route.pax_day", { pax: number(f.pax, locale) })}</span>
                </li>
              ))}
            </ul>
          )}
        </Section>
      )}
      {(acc === "owned" || acc === "leased") && <OpenRoute from={iata} />}
      {myRoutes.length > 0 && (
        <Section title={t("panel.airport.routes")}>
          <ul class="list">
            {myRoutes.map((r) => (
              <li key={r.id}>
                <button type="button" class="link" onClick={() => select({ kind: "route", id: r.id })}>
                  {airportName(t, data, r.from)} – {airportName(t, data, r.to)}
                </button>
                {r.today.seats > 0 && <span class="tag">{percent(r.today.pax / r.today.seats, locale)}</span>}
              </li>
            ))}
          </ul>
        </Section>
      )}
    </div>
  );
}

/** Pick a destination the player can fly to and see its forecast before opening the route. */
function OpenRoute({ from }: { from: string }) {
  const { t, locale, game, data, select } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const tick = useStore(game.store, (s) => s.view?.tick ?? 0);
  const options = data.airports.filter((a) => a.iata !== from && (access(world, a, tick) === "owned" || access(world, a, tick) === "leased"));
  const [to, setTo] = useState("");
  const dest = options.some((o) => o.iata === to) ? to : (options[0]?.iata ?? "");
  const [forecast, setForecast] = useState<RouteForecast | undefined>();
  // A command applies at the next tick boundary: select the route once it exists.
  const [opened, setOpened] = useState<string | undefined>();
  useEffect(() => {
    if (!opened) return;
    const r = sorted(routes(world)).find(
      (x) => x.airlineId === PLAYER && ((x.from === from && x.to === opened) || (x.from === opened && x.to === from)),
    );
    if (r) {
      setOpened(undefined);
      select({ kind: "route", id: r.id });
    }
  }, [world, opened, from, select]);
  useEffect(() => {
    if (!dest) return;
    let live = true;
    game.query({ type: "routeForecast", from, to: dest }).then((f) => live && setForecast(f), () => {});
    return () => {
      live = false;
    };
  }, [game, from, dest]);

  return (
    <Section title={t("panel.route.open_title")}>
      {options.length === 0 ? (
        <p class="hint">{t("panel.route.no_destinations")}</p>
      ) : (
        <>
          <label class="field">
            {t("panel.route.destination")}
            <select value={dest} onChange={(e) => setTo(e.currentTarget.value)}>
              {options.map((o) => (
                <option key={o.iata} value={o.iata}>
                  {airportName(t, data, o.iata)}
                </option>
              ))}
            </select>
          </label>
          {forecast?.ok && (
            <Facts
              rows={[
                [t("panel.route.distance"), t("panel.route.km", { km: number(forecast.km, locale) })],
                [t("panel.route.demand"), t("panel.route.pax_day", { pax: number(forecast.demandPerDay, locale) })],
                [t("panel.route.fare"), formatMoney(forecast.refPriceCents, locale)],
              ]}
            />
          )}
          <Action
            cmd={{ type: "openRoute", from, to: dest }}
            label={t("panel.route.open")}
            primary
            onDone={() => setOpened(dest)}
          />
        </>
      )}
    </Section>
  );
}
