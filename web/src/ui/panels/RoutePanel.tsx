import { useState } from "preact/hooks";

import { PLAYER, planes, routes, sorted } from "../../game/entities";
import { useStore } from "../../game/store";
import { Action } from "../Action";
import { useUi } from "../context";
import { airportName, formatMoney, number, percent } from "../format";
import { Facts, Section } from "./common";

export function RoutePanel({ id }: { id: string }) {
  const { t, locale, game, data, select } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const catalog = useStore(game.store, (s) => s.catalog);
  const r = routes(world)[id];
  const [price, setPrice] = useState<number | undefined>();
  const [plane, setPlane] = useState("");
  if (!r || r.airlineId !== PLAYER) return <p class="hint">{t("panel.route.gone")}</p>;
  const assigned = (r.planeIds ?? []).map((pid) => planes(world)[pid]).filter((p) => p !== undefined);
  const free = sorted(planes(world)).filter((p) => p.airlineId === PLAYER && p.routeId !== id);
  const pick = free.some((p) => p.id === plane) ? plane : (free[0]?.id ?? "");
  const dollars = price ?? Math.round(r.priceEcoCents / 100);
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
          [t("panel.route.load"), r.today.seats > 0 ? percent(r.today.pax / r.today.seats, locale) : "–"],
          [t("panel.route.revenue_today"), formatMoney(r.today.revenueCents, locale)],
        ]}
      />
      <Section title={t("panel.route.price")}>
        <div class="row">
          <button type="button" onClick={() => setPrice(Math.max(1, Math.round(dollars * 0.9)))} aria-label={t("panel.route.cheaper")}>
            −10%
          </button>
          <label class="field inline">
            <span class="sr-only">{t("panel.route.price")}</span>
            <input type="number" min={1} value={dollars} onInput={(e) => setPrice(Number(e.currentTarget.value) || 1)} />
          </label>
          <button type="button" onClick={() => setPrice(Math.round(dollars * 1.1))} aria-label={t("panel.route.dearer")}>
            +10%
          </button>
        </div>
        <Action cmd={{ type: "setPrice", route: id, priceCents: dollars * 100 }} label={t("panel.route.set_price")} onDone={() => setPrice(undefined)} />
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
      <Action cmd={{ type: "closeRoute", route: id }} label={t("panel.route.close")} />
    </div>
  );
}
