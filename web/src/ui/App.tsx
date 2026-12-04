import type { TFunction } from "i18next";
import { useEffect, useMemo, useState } from "preact/hooks";

import { GameSession } from "../game/session";
import { useStore } from "../game/store";
import { formatMoney, type Locale } from "../i18n/locale";
import type { ErrorReporter } from "../platform/sentry";
import type { Lifecycle, SaveStore } from "../platform/types";
import type { Speed } from "../worker/protocol";
import type { Selection } from "../game/selection";
import { MapView } from "../map/MapView";
import { loadWorldData, type WorldData } from "../map/worlddata";
import { NewGame } from "./NewGame";

const SPEEDS: Speed[] = [0, 1, 2, 4];

export interface AppProps {
  t: TFunction;
  locale: Locale;
  lifecycle: Lifecycle;
  reporter: ErrorReporter;
  saves: SaveStore;
}

export function App({ t, locale, lifecycle, reporter, saves }: AppProps) {
  const game = useMemo(
    () => new GameSession(new Worker(new URL("../worker/sim.worker.ts", import.meta.url), { type: "module" }), saves, reporter),
    [saves, reporter],
  );
  useEffect(() => {
    game.start();
    // The game pauses when the app goes to the background (there is no idle
    // progress) and saves at once: the OS may suspend the app soon after.
    const off = lifecycle.onBackground(() => game.background());
    return () => {
      off();
      game.dispose();
    };
  }, [game, lifecycle]);

  const screen = useStore(game.store, (s) => s.screen);
  const view = useStore(game.store, (s) => s.view);
  const errorKey = useStore(game.store, (s) => s.errorKey);
  const options = useStore(game.store, (s) => s.options);
  const world = useStore(game.store, (s) => s.world);
  const updatedAt = useStore(game.store, (s) => s.updatedAt);
  const [data, setData] = useState<WorldData | undefined>();
  const [selection, setSelection] = useState<Selection | undefined>();
  useEffect(() => {
    loadWorldData().then(setData, () => game.store.set({ errorKey: "errors.sim.load_failed" }));
  }, [game]);

  return (
    <main>
      <h1>{t("app.title.main")}</h1>
      {errorKey && <p role="alert">{t(errorKey)}</p>}
      {screen === "loading" && !errorKey && <p>{t("app.loading.sim")}</p>}
      {screen === "newGame" && (
        <NewGame
          t={t}
          locale={locale}
          options={options}
          onStart={(p) => game.newGame(p)}
          onCancel={view ? () => game.backToGame() : undefined}
        />
      )}
      {screen === "game" && view && data && (
        <div class="map-frame">
          <MapView t={t} data={data} world={world} tick={view.tick} speed={view.speed} updatedAt={updatedAt} selection={selection} onSelect={setSelection} />
        </div>
      )}
      {screen === "game" && view && (
        <section>
          <p>{t("hud.day.current", { day: view.day })}</p>
          <p>{t("hud.cash.current", { cash: formatMoney(view.cashCents, locale) })}</p>
          <p>{t("hud.speed.current", { speed: view.speed })}</p>
          <div role="group" aria-label={t("hud.speed.label")}>
            {SPEEDS.map((s) => (
              <button key={s} type="button" aria-pressed={view.speed === s} onClick={() => game.setSpeed(s)}>
                {s === 0 ? t("hud.speed.pause") : `${s}×`}
              </button>
            ))}
          </div>
          <button
            type="button"
            onClick={() => {
              game.setSpeed(0);
              game.showNewGame();
            }}
          >
            {t("hud.newgame")}
          </button>
        </section>
      )}
    </main>
  );
}
