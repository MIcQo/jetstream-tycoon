import { useState } from "preact/hooks";

import { PLAYER, planes, routes, sorted } from "../../game/entities";
import { useStore } from "../../game/store";
import { Action } from "../Action";
import { useUi } from "../context";
import { airportName, number, percent } from "../format";
import { Facts, Section } from "./common";

export function PlanePanel({ id }: { id: string }) {
  const { t, locale, game, data, select } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const catalog = useStore(game.store, (s) => s.catalog);
  const p = planes(world)[id];
  const [target, setTarget] = useState("");
  if (!p || p.airlineId !== PLAYER) return <p class="hint">{t("panel.plane.gone")}</p>;
  const m = catalog?.planes.find((x) => x.id === p.modelId);
  const myRoutes = sorted(routes(world)).filter((r) => r.airlineId === PLAYER && r.id !== p.routeId);
  const pick = myRoutes.some((r) => r.id === target) ? target : (myRoutes[0]?.id ?? "");
  const where =
    p.state === "flying" && p.flightFrom && p.flightTo
      ? t("panel.plane.flying", { from: airportName(t, data, p.flightFrom), to: airportName(t, data, p.flightTo) })
      : p.at
        ? t("panel.plane.at", { airport: airportName(t, data, p.at) })
        : t(`panel.plane.state_${p.state}`);
  const route = p.routeId ? routes(world)[p.routeId] : undefined;

  return (
    <div class="panel-body">
      <h2>
        {t(m?.nameKey ?? p.modelId)} · {p.id}
      </h2>
      <Facts
        rows={[
          [t("panel.plane.status"), where],
          [t("panel.plane.seats"), p.seatsEco + p.seatsBiz],
          [t("panel.plane.range"), m ? t("panel.route.km", { km: number(m.rangeKm, locale) }) : "–"],
          [t("panel.plane.condition"), percent(p.condition, locale)],
          [t("panel.plane.age"), t("panel.plane.age_days", { days: p.ageDays })],
        ]}
      />
      <Section title={t("panel.plane.route")}>
        {route ? (
          <button type="button" class="link" onClick={() => select({ kind: "route", id: route.id })}>
            {airportName(t, data, route.from)} – {airportName(t, data, route.to)}
          </button>
        ) : (
          <p class="hint">{t("panel.plane.unassigned")}</p>
        )}
        {myRoutes.length > 0 && (
          <>
            <label class="field">
              {t("panel.plane.move_to")}
              <select value={pick} onChange={(e) => setTarget(e.currentTarget.value)}>
                {myRoutes.map((r) => (
                  <option key={r.id} value={r.id}>
                    {airportName(t, data, r.from)} – {airportName(t, data, r.to)}
                  </option>
                ))}
              </select>
            </label>
            <Action cmd={{ type: "assignPlane", plane: id, route: pick }} label={t("panel.route.assign")} primary />
          </>
        )}
        {p.routeId && <Action cmd={{ type: "unassignPlane", plane: id }} label={t("panel.plane.unassign")} />}
      </Section>
      <Action cmd={{ type: "sellPlane", plane: id }} label={t("panel.plane.sell")} />
    </div>
  );
}
