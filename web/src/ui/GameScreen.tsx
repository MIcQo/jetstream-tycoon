import { useEffect, useMemo, useState } from "preact/hooks";

import { pending, player, PLAYER, sorted } from "../game/entities";
import type { Selection } from "../game/selection";
import { useStore } from "../game/store";
import { MapView } from "../map/MapView";
import type { Speed } from "../worker/protocol";
import { Ui, useUi } from "./context";
import { airportName, countryName, formatMoney } from "./format";
import { AirportPanel } from "./panels/AirportPanel";
import { CountryPanel } from "./panels/CountryPanel";
import { EventPrompts, MissionsTab } from "./panels/Events";
import { PlanePanel } from "./panels/PlanePanel";
import { RoutePanel } from "./panels/RoutePanel";
import { FinanceTab } from "./panels/Finance";
import { FleetTab, RoutesTab } from "./panels/Tabs";
import { BankruptScreen, RestructuringDialog, StatusBanner } from "./Status";
import { TutorialCard } from "./Tutorial";

type Tab = "map" | "fleet" | "routes" | "missions" | "finance";

/** Phones: the panel is a bottom sheet covering this share of the map (styles.css). */
const SHEET_SHARE = 0.58;
const narrow = () => window.matchMedia("(max-width: 800px)").matches;
const TABS: Tab[] = ["map", "fleet", "routes", "missions", "finance"];
const SPEEDS: Speed[] = [0, 1, 2, 4];

/** The game: top bar, map, side panel (desktop) or bottom sheet (phone), tab bar. */
export function GameScreen() {
  const ui = useUi();
  const { t, locale, game, data } = ui;
  const view = useStore(game.store, (s) => s.view);
  const world = useStore(game.store, (s) => s.world);
  const updatedAt = useStore(game.store, (s) => s.updatedAt);
  const errorKey = useStore(game.store, (s) => s.errorKey);
  const [tab, setTab] = useState<Tab>("map");
  const [selection, setSelection] = useState<Selection | undefined>();
  const [sheetOpen, setSheetOpen] = useState(false);
  const me = player(world);
  const hub = me?.hubs?.[0];
  const decisions = sorted(pending(world)).filter((p) => p.airline === PLAYER && !p.chosen).length;

  // Start over the player's hub.
  const [focus, setFocus] = useState<{ iata: string; zoom: number } | undefined>();
  useEffect(() => {
    if (hub) setFocus({ iata: hub, zoom: 4 });
  }, [hub]);

  const select = (s: Selection) => {
    setSelection(s);
    setTab("map");
    setSheetOpen(true);
    if (s.kind === "airport") setFocus({ iata: s.iata, zoom: 4 });
  };
  const ctx = useMemo(() => ({ ...ui, select }), [ui]);
  if (!view) return null;

  return (
    <Ui.Provider value={ctx}>
      <div class={`game ${sheetOpen ? "sheet-open" : ""}`}>
        <header class="topbar">
          <strong class="airline">{me?.name}</strong>
          <span>{t("hud.day.current", { day: view.day })}</span>
          <span class={view.cashCents < 0 ? "neg" : undefined}>{formatMoney(view.cashCents, locale)}</span>
          <div class="speeds" role="group" aria-label={t("hud.speed.label")} data-tutorial="speed">
            {SPEEDS.map((s) => (
              <button key={s} type="button" aria-pressed={view.speed === s} onClick={() => game.setSpeed(s)}>
                {s === 0 ? "❚❚" : `${s}×`}
                <span class="sr-only">{s === 0 ? t("hud.speed.pause") : t("hud.speed.current", { speed: s })}</span>
              </button>
            ))}
          </div>
          {decisions > 0 && (
            <button type="button" class="decision" onClick={() => setSheetOpen(true)}>
              {t("hud.decisions", { count: decisions })}
            </button>
          )}
          <button
            type="button"
            class="menu"
            onClick={() => {
              game.setSpeed(0);
              game.showNewGame();
            }}
          >
            {t("hud.newgame")}
          </button>
        </header>
        <div class="body">
          <StatusBanner />
          <div class="map-area" data-tutorial="map">
            <MapView
              t={t}
              data={data}
              world={world}
              tick={view.tick}
              speed={view.speed}
              updatedAt={updatedAt}
              selection={selection}
              onSelect={select}
              focus={focus}
              bottomInset={sheetOpen && narrow() ? SHEET_SHARE : 0}
            />
          </div>
          <aside class="panel" aria-label={t(`tab.${tab}`)} data-tutorial="panel">
            <button type="button" class="sheet-handle" onClick={() => setSheetOpen((o) => !o)} aria-expanded={sheetOpen}>
              {t(sheetOpen ? "panel.collapse" : "panel.expand")}
            </button>
            <div class="panel-scroll">
              <EventPrompts />
              {tab === "map" && <SelectionPanel selection={selection} />}
              {tab === "fleet" && <FleetTab />}
              {tab === "routes" && <RoutesTab />}
              {tab === "missions" && <MissionsTab />}
              {tab === "finance" && (
                <>
                  <FinanceTab />
                  <div class="panel-body game-menu">
                    <button type="button" onClick={() => void game.command({ type: "tutorial", action: "restart" })}>
                      {t("tutorial.replay")}
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        game.setSpeed(0);
                        game.showNewGame();
                      }}
                    >
                      {t("hud.newgame")}
                    </button>
                  </div>
                </>
              )}
            </div>
          </aside>
        </div>
        <nav class="tabbar" aria-label={t("tab.label")}>
          {TABS.map((x) => (
            <button
              key={x}
              type="button"
              data-tutorial={`tab-${x}`}
              aria-current={tab === x ? "page" : undefined}
              onClick={() => {
                setTab(x);
                setSheetOpen(true);
              }}
            >
              {t(`tab.${x}`)}
            </button>
          ))}
        </nav>
        <RestructuringDialog />
        <BankruptScreen />
        <TutorialCard onHighlight={(id) => id === "panel" && setSheetOpen(true)} />
        {errorKey && (
          <div class="toast" role="alert">
            <span>{t(errorKey)}</span>
            <button type="button" onClick={() => game.dismissError()} aria-label={t("toast.dismiss")}>
              ×
            </button>
          </div>
        )}
      </div>
    </Ui.Provider>
  );
}

function SelectionPanel({ selection }: { selection: Selection | undefined }) {
  const { t, game, data, select } = useUi();
  const me = useStore(game.store, (s) => player(s.world));
  switch (selection?.kind) {
    case "country":
      return <CountryPanel iso2={selection.iso2} />;
    case "airport":
      return <AirportPanel iata={selection.iata} />;
    case "route":
      return <RoutePanel id={selection.id} />;
    case "plane":
      return <PlanePanel id={selection.id} />;
    default:
      return (
        <div class="panel-body">
          <h2>{t("panel.welcome.title")}</h2>
          <p class="hint">{t("panel.welcome.body")}</p>
          {/* Keyboard and screen-reader users reach everything from these links, without the map. */}
          {me && (
            <ul class="list">
              <li>
                <button type="button" class="link" onClick={() => select({ kind: "country", iso2: me.home })}>
                  {t("panel.welcome.home", { country: countryName(t, me.home) })}
                </button>
              </li>
              {(me.hubs ?? []).map((h) => (
                <li key={h}>
                  <button type="button" class="link" onClick={() => select({ kind: "airport", iata: h })}>
                    {t("panel.welcome.hub", { airport: airportName(t, data, h) })}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      );
  }
}
