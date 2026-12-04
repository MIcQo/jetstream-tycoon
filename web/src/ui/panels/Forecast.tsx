import { useEffect, useState } from "preact/hooks";

import type { Competitor, Forecast, MonthOutlook, RouteForecast, SimQuery } from "../../game/commands";
import { airlines } from "../../game/entities";
import { useStore } from "../../game/store";
import { useUi } from "../context";
import { formatMoney, monthName, number, percent, signedMoney } from "../format";
import { Facts, Section } from "./common";

type ForecastQuery = Extract<SimQuery, { type: "routeForecast" }>;

/**
 * Asks for a route forecast; asked again when the query changes (a slider
 * moves), each new game day and after one of the player's commands applied.
 * The last answer stays shown while the next one is on its way.
 */
export function useForecast(q: ForecastQuery | undefined): RouteForecast | undefined {
  const { game } = useUi();
  const day = useStore(game.store, (s) => s.view?.day);
  const version = useStore(game.store, (s) => s.version);
  const key = q ? JSON.stringify(q) : "";
  const [f, setF] = useState<RouteForecast | undefined>();
  useEffect(() => {
    if (!q) {
      setF(undefined);
      return;
    }
    let live = true;
    game.query(q).then(
      (r) => live && setF(r),
      () => live && setF(undefined),
    );
    return () => {
      live = false;
    };
    // `key` stands for `q`'s contents.
  }, [game, key, day, version]);
  return f;
}

/** The forecast day: passengers and load per class, then money. */
export function ForecastFacts({ f }: { f: Forecast }) {
  const { t, locale } = useUi();
  const cls = (c: Forecast["eco"]) =>
    c.seats > 0 ? t("panel.forecast.pax_load", { pax: number(c.pax, locale), load: percent(c.loadFactor, locale) }) : t("panel.forecast.no_seats");
  return (
    <div data-testid="forecast">
      <Facts
        rows={[
          [t("panel.forecast.eco"), cls(f.eco)],
          [t("panel.forecast.biz"), cls(f.biz)],
          [t("panel.forecast.revenue"), formatMoney(f.revenueCents, locale)],
          [t("panel.forecast.fuel"), signedMoney(-f.fuelCents, locale)],
          [t("panel.forecast.fees"), signedMoney(-f.feesCents, locale)],
          [t("panel.forecast.upkeep"), signedMoney(-f.upkeepCents, locale)],
          [t("panel.forecast.profit"), <strong data-testid="forecast-profit">{signedMoney(f.profitCents, locale)}</strong>],
        ]}
      />
    </div>
  );
}

/** 12 bars of seasonal demand, the current month first. */
export function OutlookBars({ months }: { months: MonthOutlook[] }) {
  const { t, locale } = useUi();
  const max = Math.max(1, ...months.map((m) => m.demand));
  return (
    <Section title={t("panel.forecast.outlook")}>
      <div class="bars outlook" role="list" aria-label={t("panel.forecast.outlook")}>
        {months.map((m) => (
          <div
            key={`${m.year}-${m.month}`}
            role="listitem"
            class="bar pos"
            style={{ height: `${Math.max(4, (m.demand / max) * 100)}%` }}
            title={t("panel.forecast.month_demand", { month: monthName(m.month, locale), pax: number(m.demand, locale) })}
            aria-label={t("panel.forecast.month_demand", { month: monthName(m.month, locale), pax: number(m.demand, locale) })}
          />
        ))}
      </div>
      <div class="bar-labels" aria-hidden="true">
        {months.map((m) => (
          <span key={`${m.year}-${m.month}`}>{monthName(m.month, locale).slice(0, 1)}</span>
        ))}
      </div>
    </Section>
  );
}

/** Other airlines and background carriers on the market, by share. */
export function Competitors({ list }: { list: Competitor[] }) {
  const { t, locale, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const name = (c: Competitor) =>
    c.airline ? (airlines(world)[c.airline]?.name ?? c.airline) : t("panel.forecast.carrier", { n: c.carrier?.replace(/^bg/, "") ?? "" });
  const byShare = [...list].sort((a, b) => b.share - a.share);
  return (
    <Section title={t("panel.forecast.competitors")}>
      {byShare.length === 0 ? (
        <p class="hint">{t("panel.forecast.no_competitors")}</p>
      ) : (
        <ul class="list" data-testid="competitors">
          {byShare.map((c) => (
            <li key={c.airline ?? c.carrier}>
              <span>{name(c)}</span>
              <span class="tag">
                {t("panel.forecast.competitor", { eco: formatMoney(c.priceEcoCents, locale), share: percent(c.share, locale) })}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

/** A fare slider from half to 2.5× the usual fare, in dollars. */
export function FareSlider(props: { label: string; refCents: number; dollars: number; onInput: (d: number) => void; testId: string }) {
  const { t, locale } = useUi();
  const ref = Math.max(1, Math.round(props.refCents / 100));
  const min = Math.max(1, Math.round(ref * 0.5));
  const max = Math.max(min + 1, Math.round(ref * 2.5));
  return (
    <label class="field">
      <span>
        {props.label}: <strong>{formatMoney(props.dollars * 100, locale)}</strong>{" "}
        <span class="hint">{t("panel.forecast.usual", { fare: formatMoney(ref * 100, locale) })}</span>
      </span>
      <input
        type="range"
        data-testid={props.testId}
        min={min}
        max={max}
        step={1}
        value={Math.min(max, Math.max(min, props.dollars))}
        onInput={(e) => props.onInput(Number(e.currentTarget.value))}
      />
    </label>
  );
}
