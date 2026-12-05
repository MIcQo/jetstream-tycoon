import { missions, news, pending, PLAYER, sorted, type NewsItem, type PendingEvent } from "../../game/entities";
import { useStore } from "../../game/store";
import { Action } from "../Action";
import { useUi } from "../context";
import { airportName, countryName, formatMoney } from "../format";
import { Section } from "./common";

const TICKS_PER_DAY = 24;

/** Days left until a tick, at least 0 (rounded up: "1 day" until it passes). */
const daysUntil = (tick: number, now: number) => Math.max(0, Math.ceil((tick - now) / TICKS_PER_DAY));

/**
 * Turns the simulation's raw params into display values: airport codes into
 * names, countries into names, plane models into names, money params (target)
 * into money. Everything else stays as sent.
 */
export function useParams() {
  const { t, data, locale, game } = useUi();
  const catalog = useStore(game.store, (s) => s.catalog);
  return (params: Record<string, string> | null | undefined): Record<string, string> => {
    const out: Record<string, string> = {};
    for (const [k, v] of Object.entries(params ?? {})) {
      if (k === "from" || k === "to" || k === "airport") out[k] = airportName(t, data, v);
      else if (k === "country") out[k] = countryName(t, v);
      else if (k === "model") out[k] = t(catalog?.planes.find((m) => m.id === v)?.nameKey ?? v);
      else if (k === "target") out[k] = formatMoney(Number(v), locale);
      else if (k === "status" || k === "previous") out[k] = t(`status.${v}`);
      else out[k] = v;
    }
    return out;
  };
}

/** The player's open decisions: one card per event, with a button per choice. */
export function EventPrompts() {
  const { t, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const tick = useStore(game.store, (s) => s.view?.tick ?? 0);
  const catalog = useStore(game.store, (s) => s.catalog);
  const fmt = useParams();
  const open = sorted(pending(world)).filter((p) => p.airline === PLAYER && !p.chosen);
  if (open.length === 0) return null;
  return (
    <div class="prompts">
      {open.map((p) => (
        <section key={p.id} class="prompt" role="dialog" aria-labelledby={`prompt-${p.id}`} data-testid="event-prompt">
          <h2 id={`prompt-${p.id}`}>{t(`events.${p.eventId}.title`)}</h2>
          <p>{t(`events.${p.eventId}.body`, fmt(p.params))}</p>
          <small class="hint">{t("panel.event.expires", { days: daysUntil(p.expiresTick, tick) })}</small>
          <div class="choices">
            {(catalog?.events?.find((e) => e.id === p.eventId)?.choices ?? []).map((c) => (
              <Action
                key={c}
                cmd={{ type: "resolveEvent", pending: p.id, choice: c }}
                label={t(`events.${p.eventId}.choice.${c}`)}
              />
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}

/** Missions board, accepted missions, events awaiting their outcome, and the news. */
export function MissionsTab() {
  const { t, game } = useUi();
  const world = useStore(game.store, (s) => s.world);
  const tick = useStore(game.store, (s) => s.view?.tick ?? 0);
  const fmt = useParams();
  const all = sorted(missions(world));
  const active = all.filter((m) => m.status === "active");
  const offered = all.filter((m) => m.status === "offered");
  const waiting = sorted(pending(world)).filter((p) => p.airline === PLAYER && p.chosen);
  const feed = news(world).filter((n) => !n.airline || n.airline === PLAYER).slice().reverse();
  return (
    <div class="panel-body">
      <h2>{t("tab.missions")}</h2>
      <Section title={t("panel.missions.active")}>
        {active.length === 0 && <p class="hint">{t("panel.missions.none_active")}</p>}
        <ul class="cards" data-testid="missions-active">
          {active.map((m) => (
            <li key={m.id} class="card">
              <strong>{t(`missions.${m.templateId}.title`, fmt(m.params))}</strong>
              <small>{t(`missions.${m.templateId}.body`, fmt(m.params))}</small>
              <small class="tag">{t("panel.missions.days_left", { days: daysUntil(m.deadlineTick, tick) })}</small>
            </li>
          ))}
        </ul>
      </Section>
      <Section title={t("panel.missions.board")}>
        {offered.length === 0 && <p class="hint">{t("panel.missions.board_empty")}</p>}
        <ul class="cards" data-testid="missions-board">
          {offered.map((m) => (
            <li key={m.id} class="card">
              <strong>{t(`missions.${m.templateId}.title`, fmt(m.params))}</strong>
              <small>{t(`missions.${m.templateId}.body`, fmt(m.params))}</small>
              <Action cmd={{ type: "acceptMission", mission: m.id }} label={t("panel.missions.accept")} />
            </li>
          ))}
        </ul>
      </Section>
      {waiting.length > 0 && (
        <Section title={t("panel.event.waiting")}>
          <ul class="list">
            {waiting.map((p: PendingEvent) => (
              <li key={p.id}>
                <span>{t(`events.${p.eventId}.title`)}</span>
                <span class="tag">{t("panel.event.reveal", { days: daysUntil(p.revealTick ?? 0, tick) })}</span>
              </li>
            ))}
          </ul>
        </Section>
      )}
      <Section title={t("panel.news.title")}>
        {feed.length === 0 && <p class="hint">{t("panel.news.empty")}</p>}
        <ul class="list news" data-testid="news">
          {feed.map((n: NewsItem, i) => (
            <li key={`${n.tick}-${i}`}>
              <span class="tag">{t("hud.day.current", { day: Math.floor(n.tick / TICKS_PER_DAY) })}</span>
              <span>
                {n.params?.mission && <strong>{t(`missions.${n.params.mission}.title`, fmt(n.params))} · </strong>}
                {n.params?.milestone && <strong>{t(`milestones.${n.params.milestone}.title`)} · </strong>}
                {t(n.key, fmt(n.params))}
              </span>
            </li>
          ))}
        </ul>
      </Section>
    </div>
  );
}
