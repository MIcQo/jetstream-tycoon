import { useEffect } from "preact/hooks";

import { player } from "../game/entities";
import { useStore } from "../game/store";
import { Action } from "./Action";
import { useUi } from "./context";
import { formatMoney } from "./format";

const TICKS_PER_DAY = 24;

/** Statuses that show the banner (sim/systems/status). */
const TROUBLE = ["warning", "distress", "liquidation"];

/** A strip under the top bar while the airline is in financial trouble. */
export function StatusBanner() {
  const { t, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const p = player(world);
  if (!p || !TROUBLE.includes(p.status)) return null;
  return (
    <div class={`status-banner ${p.status}`} role="status" data-testid="status-banner">
      <strong>{t(`status.${p.status}`)}</strong>
      <span>{t(`status.hint.${p.status}`, { days: p.negativeDays ?? 0 })}</span>
    </div>
  );
}

/**
 * The restructuring offer (TECH_DESIGN §8): what it does, accept or decline.
 * The game pauses when it opens; unanswered, it is accepted on its deadline.
 */
export function RestructuringDialog() {
  const { t, locale, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const p = player(world);
  const open = p?.status === "restructuring";
  useEffect(() => {
    if (open) game.setSpeed(0);
  }, [open]);
  if (!open || !p) return null;
  return (
    <div class="modal-backdrop">
      <section class="modal" role="alertdialog" aria-modal="true" aria-labelledby="restructure-title" data-testid="restructure-dialog">
        <h2 id="restructure-title">{t("status.restructure.title")}</h2>
        <p>{t("status.restructure.body", { cash: formatMoney(p.cashCents, locale) })}</p>
        <ul>
          {["debt", "fleet", "airports", "reputation", "kept"].map((k) => (
            <li key={k}>{t(`status.restructure.${k}`)}</li>
          ))}
        </ul>
        <p class="hint">{t("status.restructure.deadline", { day: Math.floor((p.restructureTick ?? 0) / TICKS_PER_DAY) })}</p>
        <div class="modal-actions">
          <Action cmd={{ type: "answerRestructuring", accept: true }} label={t("status.restructure.accept")} primary />
          <Action cmd={{ type: "answerRestructuring", accept: false }} label={t("status.restructure.decline")} />
        </div>
      </section>
    </div>
  );
}

/** Game over: the airline is bankrupt; the save stays, read-only. */
export function BankruptScreen() {
  const { t, locale, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const day = useStore(game.store, (s) => s.view?.day ?? 0);
  const p = player(world);
  const bankrupt = p?.status === "bankrupt";
  useEffect(() => {
    if (bankrupt) game.setSpeed(0);
  }, [bankrupt]);
  if (!bankrupt || !p) return null;
  const peak = Math.max(0, ...(p.history ?? []).map((d) => d.netWorthCents));
  return (
    <div class="modal-backdrop">
      <section class="modal" role="alertdialog" aria-modal="true" aria-labelledby="bankrupt-title" data-testid="bankrupt-screen">
        <h2 id="bankrupt-title">{t("status.bankrupt_screen.title", { airline: p.name })}</h2>
        <p>{t("status.bankrupt_screen.body", { day, peak: formatMoney(peak, locale) })}</p>
        <div class="modal-actions">
          <button type="button" class="primary" onClick={() => game.showNewGame()}>
            {t("hud.newgame")}
          </button>
        </div>
      </section>
    </div>
  );
}
