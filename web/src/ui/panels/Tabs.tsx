import { player, PLAYER, planes, routes, sorted, worldMarket } from "../../game/entities";
import { useStore } from "../../game/store";
import { Action } from "../Action";
import { useUi } from "../context";
import { airportName, formatMoney, number, percent, signedMoney } from "../format";
import { Facts, Section } from "./common";

export function FleetTab() {
  const { t, locale, game, select } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const catalog = useStore(game.store, (s) => s.catalog);
  const mine = sorted(planes(world)).filter((p) => p.airlineId === PLAYER);
  const used = worldMarket(world)?.usedMarket?.offers ?? [];
  const name = (id: string) => t(catalog?.planes.find((m) => m.id === id)?.nameKey ?? id);
  return (
    <div class="panel-body">
      <h2>{t("tab.fleet")}</h2>
      {mine.length === 0 && <p class="hint">{t("panel.fleet.empty")}</p>}
      <ul class="list">
        {mine.map((p) => (
          <li key={p.id}>
            <button type="button" class="link" onClick={() => select({ kind: "plane", id: p.id })}>
              {name(p.modelId)} · {p.id}
            </button>
            <span class="tag">
              {p.routeId && routes(world)[p.routeId] ? `${routes(world)[p.routeId]?.from}–${routes(world)[p.routeId]?.to}` : t("panel.plane.unassigned")}
            </span>
          </li>
        ))}
      </ul>
      <Section title={t("panel.fleet.buy")}>
        <ul class="cards">
          {(catalog?.planes ?? []).map((m) => (
            <li key={m.id} class="card">
              <strong>{t(m.nameKey)}</strong>
              <small>
                {t("panel.fleet.model_detail", {
                  seats: m.seatUnits,
                  range: number(m.rangeKm, locale),
                  tier: m.tier,
                  upkeep: formatMoney(m.upkeepDayCents, locale),
                })}
              </small>
              <Action cmd={{ type: "buyPlane", model: m.id }} label={t("panel.fleet.buy_model")} />
            </li>
          ))}
        </ul>
      </Section>
      <Section title={t("panel.fleet.used")}>
        {used.length === 0 ? (
          <p class="hint">{t("panel.fleet.used_empty")}</p>
        ) : (
          <ul class="cards" data-testid="used-market">
            {used.map((o) => (
              <li key={o.id} class="card">
                <strong>{name(o.modelId)}</strong>
                <small>
                  {t("panel.fleet.used_detail", {
                    days: o.ageDays,
                    condition: percent(o.condition, locale),
                    price: formatMoney(o.priceCents, locale),
                  })}
                </small>
                <Action cmd={{ type: "buyUsedPlane", offer: o.id }} label={t("panel.fleet.buy_model")} />
              </li>
            ))}
          </ul>
        )}
      </Section>
    </div>
  );
}

export function RoutesTab() {
  const { t, locale, game, data, select } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const mine = sorted(routes(world)).filter((r) => r.airlineId === PLAYER);
  return (
    <div class="panel-body">
      <h2>{t("tab.routes")}</h2>
      {mine.length === 0 && <p class="hint">{t("panel.routes.empty")}</p>}
      <ul class="list">
        {mine.map((r) => (
          <li key={r.id}>
            <button type="button" class="link" onClick={() => select({ kind: "route", id: r.id })}>
              {airportName(t, data, r.from)} – {airportName(t, data, r.to)}
            </button>
            <span class="tag">
              {(r.planeIds ?? []).length} ✈ · {r.today.seats > 0 ? percent(r.today.pax / r.today.seats, locale) : "–"}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Order of the ledger categories in the finance table. */
const CATEGORIES = ["tickets", "feeShare", "fuel", "fees", "planes", "airports", "countries", "leases", "interest", "invest", "events", "financing"];

export function FinanceTab() {
  const { t, locale, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const p = player(world);
  if (!p) return null;
  const today = p.today ?? {};
  const history = (p.history ?? []).slice(-14);
  const last = p.history?.at(-1);
  const scale = Math.max(1, ...history.map((d) => Math.abs(d.operatingCents)));
  const cats = [...CATEGORIES, ...Object.keys(today).filter((c) => !CATEGORIES.includes(c)).sort()].filter((c) => today[c]);
  return (
    <div class="panel-body">
      <h2>{t("tab.finance")}</h2>
      <Facts
        rows={[
          [t("panel.finance.cash"), formatMoney(p.cashCents, locale)],
          [t("panel.finance.net_worth"), last ? formatMoney(last.netWorthCents, locale) : "–"],
          [t("panel.finance.reputation"), number(p.reputation, locale)],
        ]}
      />
      <Section title={t("panel.finance.today")}>
        {cats.length === 0 && <p class="hint">{t("panel.finance.nothing_yet")}</p>}
        <table class="ledger">
          <tbody>
            {cats.map((c) => (
              <tr key={c}>
                <th scope="row">{t(`ledger.${c.replace(/[A-Z]/g, (m) => `_${m.toLowerCase()}`)}`)}</th>
                <td class={(today[c] ?? 0) < 0 ? "neg" : "pos"}>{signedMoney(today[c] ?? 0, locale)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Section>
      <Section title={t("panel.finance.days")}>
        {history.length === 0 && <p class="hint">{t("panel.finance.no_history")}</p>}
        <div class="bars" role="list" aria-label={t("panel.finance.days")}>
          {history.map((d) => (
            <div
              key={d.day}
              role="listitem"
              class={d.operatingCents < 0 ? "bar neg" : "bar pos"}
              style={{ height: `${Math.max(2, (Math.abs(d.operatingCents) / scale) * 100)}%` }}
              title={t("panel.finance.day_result", { day: d.day, amount: signedMoney(d.operatingCents, locale) })}
            >
              <span class="sr-only">{t("panel.finance.day_result", { day: d.day, amount: signedMoney(d.operatingCents, locale) })}</span>
            </div>
          ))}
        </div>
      </Section>
    </div>
  );
}
