import { useState } from "preact/hooks";

import { PLAYER, planes, routes, sorted } from "../../game/entities";
import { useStore } from "../../game/store";
import { Action } from "../Action";
import { useUi } from "../context";
import { airportName, formatMoney, number, percent } from "../format";
import { Facts, Section } from "./common";
import { Competitors, FareSlider, ForecastFacts, OutlookBars, useForecast } from "./Forecast";

export function RoutePanel({ id }: { id: string }) {
  const { t, locale, game, data, select } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const catalog = useStore(game.store, (s) => s.catalog);
  const r = routes(world)[id];
  const [eco, setEco] = useState<number | undefined>();
  const [biz, setBiz] = useState<number | undefined>();
  const [plane, setPlane] = useState("");
  const ecoDollars = eco ?? (r ? Math.round(r.priceEcoCents / 100) : 0);
  const bizDollars = biz ?? (r ? Math.round(r.priceBizCents / 100) : 0);
  const fc = useForecast(r && r.airlineId === PLAYER ? { type: "routeForecast", route: id, priceCents: ecoDollars * 100, priceBizCents: bizDollars * 100 } : undefined);
  if (!r || r.airlineId !== PLAYER) return <p class="hint">{t("panel.route.gone")}</p>;
  const assigned = (r.planeIds ?? []).map((pid) => planes(world)[pid]).filter((p) => p !== undefined);
  const free = sorted(planes(world)).filter((p) => p.airlineId === PLAYER && p.routeId !== id);
  const pick = free.some((p) => p.id === plane) ? plane : (free[0]?.id ?? "");
  const modelName = (m: string) => t(catalog?.planes.find((x) => x.id === m)?.nameKey ?? m);

  return (
    <div class="panel-body">
      <h2>
        {airportName(t, data, r.from)} – {airportName(t, data, r.to)}
      </h2>
      <Facts
        rows={[
          [t("panel.route.distance"), t("panel.route.km", { km: number(r.km, locale) })],
          [t("panel.route.today"), t("panel.route.today_detail", { pax: r.today.pax, seats: r.today.seats, flights: r.today.flights })],
          ...((r.today.paxConn ?? 0) > 0 ? ([[t("panel.route.connecting"), number(r.today.paxConn ?? 0, locale)]] as [string, string][]) : []),
          [t("panel.route.load"), r.today.seats > 0 ? percent(r.today.pax / r.today.seats, locale) : "–"],
          [t("panel.route.revenue_today"), formatMoney(r.today.revenueCents, locale)],
        ]}
      />
      <Section title={t("panel.route.price")}>
        <FareSlider label={t("panel.forecast.eco")} refCents={fc?.forecast?.refEcoCents ?? r.priceEcoCents} dollars={ecoDollars} onInput={setEco} testId="fare-eco" />
        <FareSlider label={t("panel.forecast.biz")} refCents={fc?.forecast?.refBizCents ?? r.priceBizCents} dollars={bizDollars} onInput={setBiz} testId="fare-biz" />
        <h3>{t("panel.forecast.title")}</h3>
        {fc?.forecast ? <ForecastFacts f={fc.forecast} /> : <p class="hint">{t("app.loading.sim")}</p>}
        <Action
          cmd={{ type: "setPrice", route: id, priceCents: ecoDollars * 100, priceBizCents: bizDollars * 100 }}
          label={t("panel.route.set_price")}
          onDone={() => {
            setEco(undefined);
            setBiz(undefined);
          }}
        />
      </Section>
      <Section title={t("panel.route.planes")}>
        {assigned.length === 0 && <p class="hint">{t("panel.route.no_planes")}</p>}
        <ul class="list">
          {assigned.map((p) => (
            <li key={p.id}>
              <button type="button" class="link" onClick={() => select({ kind: "plane", id: p.id })}>
                {modelName(p.modelId)} · {p.id}
              </button>
              <span class="tag">{t(`panel.plane.state_${p.state}`)}</span>
            </li>
          ))}
        </ul>
        {free.length > 0 && (
          <>
            <label class="field">
              {t("panel.route.add_plane")}
              <select value={pick} onChange={(e) => setPlane(e.currentTarget.value)}>
                {free.map((p) => (
                  <option key={p.id} value={p.id}>
                    {modelName(p.modelId)} · {p.id}
                  </option>
                ))}
              </select>
            </label>
            <Action cmd={{ type: "assignPlane", plane: pick, route: id }} label={t("panel.route.assign")} primary />
          </>
        )}
      </Section>
      {fc?.outlook && <OutlookBars months={fc.outlook} />}
      {fc?.competitors && <Competitors list={fc.competitors} />}
      <Action cmd={{ type: "closeRoute", route: id }} label={t("panel.route.close")} />
    </div>
  );
}
