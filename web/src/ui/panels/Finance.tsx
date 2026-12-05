import { useEffect, useState } from "preact/hooks";

import type { LoanOffer } from "../../game/commands";
import { loans, milestonesReached, player, PLAYER, sorted, type DaySummary } from "../../game/entities";
import { useStore } from "../../game/store";
import { Action } from "../Action";
import { useUi } from "../context";
import { formatMoney, number, percent, signedMoney } from "../format";
import { Facts, Section } from "./common";

/** Order of the ledger categories in the finance tables. */
const CATEGORIES = ["tickets", "feeShare", "fuel", "fees", "planes", "airports", "countries", "leases", "interest", "invest", "events", "financing"];

/** Loan terms offered in the form (weeks), filtered to the bank's limits. */
const TERMS = [4, 13, 26, 52, 104, 260, 520];

/** Days shown in the charts. */
const DAYS = 60;

const ledgerKey = (c: string) => `ledger.${c.replace(/[A-Z]/g, (m) => `_${m.toLowerCase()}`)}`;

function orderCats(keys: string[]): string[] {
  return [...CATEGORIES, ...keys.filter((c) => !CATEGORIES.includes(c)).sort()];
}

export function FinanceTab() {
  const { t, locale, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const p = player(world);
  if (!p) return null;
  const today = p.today ?? {};
  const all = p.history ?? [];
  const history = all.slice(-DAYS);
  const last = all.at(-1);
  const mine = sorted(loans(world)).filter((l) => l.airlineId === PLAYER);
  const debt = mine.reduce((sum, l) => sum + l.balanceCents, 0) + Math.max(0, -p.cashCents);
  const cats = orderCats(Object.keys(today)).filter((c) => today[c]);
  return (
    <div class="panel-body">
      <h2>{t("tab.finance")}</h2>
      <Facts
        rows={[
          [t("panel.finance.cash"), formatMoney(p.cashCents, locale)],
          [t("panel.finance.net_worth"), last ? formatMoney(last.netWorthCents, locale) : "–"],
          [t("panel.finance.debt"), formatMoney(debt, locale)],
          [t("panel.finance.credit_score"), number(p.creditScore ?? 0, locale)],
          [t("panel.finance.reputation"), number(p.reputation, locale)],
        ]}
      />
      <Section title={t("panel.finance.today")}>
        {cats.length === 0 && <p class="hint">{t("panel.finance.nothing_yet")}</p>}
        <Ledger values={today} cats={cats} />
      </Section>
      <Section title={t("panel.finance.chart")}>
        {history.length < 2 ? <p class="hint">{t("panel.finance.no_history")}</p> : <LineChart days={history} />}
      </Section>
      <Section title={t("panel.finance.days")}>
        {history.length === 0 ? <p class="hint">{t("panel.finance.no_history")}</p> : <DayBars days={history.slice(-14)} />}
      </Section>
      <Section title={t("panel.finance.flows", { days: Math.min(30, all.length) })}>
        {all.length === 0 ? <p class="hint">{t("panel.finance.no_history")}</p> : <Flows days={all.slice(-30)} />}
      </Section>
      <Section title={t("panel.finance.loans")}>
        {mine.length === 0 && <p class="hint">{t("panel.finance.no_loans")}</p>}
        <ul class="list" data-testid="loans">
          {mine.map((l) => (
            <li key={l.id} class="card">
              <strong>{formatMoney(l.balanceCents, locale)}</strong>
              <small>
                {t("panel.finance.loan_detail", {
                  rate: percent(l.annualRate, locale),
                  weeks: l.weeksLeft,
                  instalment: formatMoney(l.instalmentCents, locale),
                  missed: l.missedPayments,
                })}
              </small>
              <Action cmd={{ type: "repayLoan", loan: l.id }} label={t("panel.finance.repay")} />
            </li>
          ))}
        </ul>
        <LoanForm />
      </Section>
      <Milestones />
    </div>
  );
}

function Ledger({ values, cats }: { values: Record<string, number>; cats: string[] }) {
  const { t, locale } = useUi();
  return (
    <table class="ledger">
      <tbody>
        {cats.map((c) => (
          <tr key={c}>
            <th scope="row">{t(ledgerKey(c))}</th>
            <td class={(values[c] ?? 0) < 0 ? "neg" : "pos"}>{signedMoney(values[c] ?? 0, locale)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** Cash and net worth at the end of each day: one small chart each, own scale. */
export function LineChart({ days }: { days: DaySummary[] }) {
  const { t } = useUi();
  const first = days[0] as DaySummary;
  const end = days.at(-1) as DaySummary;
  return (
    <figure class="chart" data-testid="finance-chart">
      <Spark days={days} pick={(d) => d.cashCents} label={t("panel.finance.cash")} cls="cash" />
      <Spark days={days} pick={(d) => d.netWorthCents} label={t("panel.finance.net_worth_short")} cls="networth" />
      <figcaption class="muted">{t("panel.finance.day_range", { from: first.day, to: end.day })}</figcaption>
    </figure>
  );
}

function Spark({ days, pick, label, cls }: { days: DaySummary[]; pick: (d: DaySummary) => number; label: string; cls: string }) {
  const { t, locale } = useUi();
  const w = 300;
  const h = 56;
  const vals = days.map(pick);
  let lo = Math.min(...vals);
  let hi = Math.max(...vals);
  if (hi - lo < Math.max(1, Math.abs(hi) * 0.001)) {
    const pad = Math.max(100_00, Math.abs(hi) * 0.01); // a flat line sits in the middle
    lo -= pad;
    hi += pad;
  }
  const x = (i: number) => (i / (vals.length - 1)) * w;
  const y = (v: number) => h - 2 - ((v - lo) / (hi - lo)) * (h - 4);
  const d = vals.map((v, i) => `${i ? "L" : "M"}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join("");
  const last = vals.at(-1) ?? 0;
  const change = last - (vals[0] ?? 0);
  const text = t("panel.finance.chart_label", { series: label, value: formatMoney(last, locale), change: signedMoney(change, locale) });
  return (
    <div class="spark">
      <div class="spark-head">
        <span class={`key ${cls}`}>{label}</span>
        <span>
          {formatMoney(last, locale)} <small class={change < 0 ? "neg" : "pos"}>{signedMoney(change, locale)}</small>
        </span>
      </div>
      <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" role="img" aria-label={text}>
        {lo < 0 && hi > 0 && <line class="zero" x1={0} x2={w} y1={y(0)} y2={y(0)} />}
        <path class={`line ${cls}`} d={d} />
      </svg>
    </div>
  );
}

function DayBars({ days }: { days: DaySummary[] }) {
  const { t, locale } = useUi();
  const scale = Math.max(1, ...days.map((d) => Math.abs(d.operatingCents)));
  return (
    <div class="bars" role="list" aria-label={t("panel.finance.days")}>
      {days.map((d) => (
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
  );
}

/** Money in and out by category over the given days, as diverging bars. */
function Flows({ days }: { days: DaySummary[] }) {
  const { t, locale } = useUi();
  const sums: Record<string, number> = {};
  for (const d of days) for (const [c, v] of Object.entries(d.flows ?? {})) sums[c] = (sums[c] ?? 0) + v;
  const cats = orderCats(Object.keys(sums)).filter((c) => sums[c]);
  const scale = Math.max(1, ...cats.map((c) => Math.abs(sums[c] ?? 0)));
  if (cats.length === 0) return <p class="hint">{t("panel.finance.nothing_yet")}</p>;
  return (
    <table class="ledger flows" data-testid="flows">
      <tbody>
        {cats.map((c) => {
          const v = sums[c] ?? 0;
          return (
            <tr key={c}>
              <th scope="row">{t(ledgerKey(c))}</th>
              <td class="flow">
                <span class={v < 0 ? "fbar neg" : "fbar pos"} style={{ width: `${Math.max(1, (Math.abs(v) / scale) * 100)}%` }} />
              </td>
              <td class={v < 0 ? "neg" : "pos"}>{signedMoney(v, locale)}</td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

function LoanForm() {
  const { t, locale, game } = useUi();
  const day = useStore(game.store, (s) => s.view?.day);
  const version = useStore(game.store, (s) => s.version);
  const [dollars, setDollars] = useState(1_000_000);
  const [weeks, setWeeks] = useState(52);
  const [offer, setOffer] = useState<LoanOffer | undefined>();
  const amountCents = Math.round(dollars) * 100;
  useEffect(() => {
    let live = true;
    game.query({ type: "loanOffer", amountCents, weeks }).then(
      (o) => live && setOffer(o),
      () => live && setOffer(undefined),
    );
    return () => {
      live = false;
    };
  }, [game, amountCents, weeks, day, version]);
  if (!offer) return null;
  if (!offer.ok) return <p class="hint">{t("panel.finance.no_credit", { score: offer.creditScore })}</p>;
  const terms = TERMS.filter((w) => w >= offer.minWeeks && w <= offer.maxWeeks);
  return (
    <form class="loan-form" onSubmit={(e) => e.preventDefault()} data-testid="loan-form">
      <h4>{t("panel.finance.take_loan")}</h4>
      <label>
        {t("panel.finance.amount")}
        <input
          type="number"
          inputMode="numeric"
          min={offer.minCents / 100}
          step={100_000}
          value={dollars}
          onInput={(e) => setDollars(Number((e.target as HTMLInputElement).value) || 0)}
        />
      </label>
      <label>
        {t("panel.finance.term")}
        <select value={weeks} onChange={(e) => setWeeks(Number((e.target as HTMLSelectElement).value))}>
          {terms.map((w) => (
            <option key={w} value={w}>
              {t("panel.finance.weeks", { weeks: w })}
            </option>
          ))}
        </select>
      </label>
      <p class="hint">
        {t("panel.finance.offer", {
          rate: percent(offer.annualRate, locale),
          instalment: formatMoney(offer.instalmentCents, locale),
          max: formatMoney(offer.maxCents, locale),
        })}
      </p>
      <Action cmd={{ type: "takeLoan", amountCents, weeks }} label={t("panel.finance.borrow")} />
    </form>
  );
}

function Milestones() {
  const { t, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const catalog = useStore(game.store, (s) => s.catalog);
  const reached = milestonesReached(world);
  const ids = catalog?.milestones ?? [];
  if (ids.length === 0) return null;
  const done = ids.filter((id) => reached[id]).length;
  return (
    <Section title={t("panel.milestones.title", { done, total: ids.length })}>
      <ul class="list milestones" data-testid="milestones">
        {ids.map((id) => {
          const r = reached[id];
          return (
            <li key={id} class={r ? "reached" : undefined}>
              <span aria-hidden="true">{r ? "★" : "☆"}</span>
              <span>
                <strong>{t(`milestones.${id}.title`)}</strong>
                <small>
                  {t(`milestones.${id}.body`)}
                  {r && ` · ${t("panel.milestones.reached_on", { day: Math.floor(r.tick / 24) })}`}
                </small>
              </span>
            </li>
          );
        })}
      </ul>
    </Section>
  );
}
