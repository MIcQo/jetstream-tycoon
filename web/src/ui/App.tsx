import type { TFunction } from "i18next";
import { useEffect, useMemo, useState } from "preact/hooks";

import { GameSession } from "../game/session";
import { useStore } from "../game/store";
import type { Locale } from "../i18n/locale";
import { loadWorldData, type WorldData } from "../map/worlddata";
import type { ErrorReporter } from "../platform/sentry";
import type { Lifecycle, SaveStore } from "../platform/types";
import { Ui } from "./context";
import { GameScreen } from "./GameScreen";
import { NewGame } from "./NewGame";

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

  const [data, setData] = useState<WorldData | undefined>();
  useEffect(() => {
    loadWorldData().then(setData, () => game.store.set({ errorKey: "errors.sim.load_failed" }));
  }, [game]);

  const screen = useStore(game.store, (s) => s.screen);
  const view = useStore(game.store, (s) => s.view);
  const errorKey = useStore(game.store, (s) => s.errorKey);
  const options = useStore(game.store, (s) => s.options);
  const ui = useMemo(() => (data ? { t, locale, game, data, select: () => {} } : undefined), [t, locale, game, data]);

  if (screen === "game" && ui) {
    return (
      <Ui.Provider value={ui}>
        <GameScreen />
      </Ui.Provider>
    );
  }
  return (
    <main class="start">
      <h1>{t("app.title.main")}</h1>
      {errorKey && <p role="alert">{t(errorKey)}</p>}
      {(screen === "loading" || (screen === "game" && !ui)) && !errorKey && <p>{t("app.loading.sim")}</p>}
      {screen === "newGame" && (
        <NewGame t={t} locale={locale} options={options} onStart={(p) => game.newGame(p)} onCancel={view ? () => game.backToGame() : undefined} />
      )}
    </main>
  );
}
