import type { TFunction } from "i18next";
import { useEffect, useMemo, useRef, useState } from "preact/hooks";

import { formatMoney, type Locale } from "../i18n/locale";
import type { ErrorReporter } from "../platform/sentry";
import type { Lifecycle, SaveStore } from "../platform/types";
import { SaveSession } from "../saves/session";
import type { FromWorker, HomeOption, NewGameParams, SimView, Speed, ToWorker } from "../worker/protocol";
import { applyWorld, type World } from "../world";
import { NewGame } from "./NewGame";

const SPEEDS: Speed[] = [0, 1, 2, 4];

export interface AppProps {
  t: TFunction;
  locale: Locale;
  lifecycle: Lifecycle;
  reporter: ErrorReporter;
  saves: SaveStore;
}

type Screen = "loading" | "newGame" | "game";

export function App({ t, locale, lifecycle, reporter, saves }: AppProps) {
  const [view, setView] = useState<SimView | undefined>();
  const [errorKey, setErrorKey] = useState<string | undefined>();
  const [screen, setScreen] = useState<Screen>("loading");
  const [options, setOptions] = useState<HomeOption[] | undefined>();
  // Entity state for the panels and map (M3+), kept in step with the Worker.
  const world = useRef<World | undefined>(undefined);
  const worker = useMemo(
    () => new Worker(new URL("../worker/sim.worker.ts", import.meta.url), { type: "module" }),
    [],
  );
  const session = useMemo(() => new SaveSession(saves), [saves]);
  const post = (msg: ToWorker, transfer: Transferable[] = []) => worker.postMessage(msg, transfer);

  const showNewGame = () => {
    setScreen("newGame");
    post({ kind: "homeOptions" });
  };

  useEffect(() => {
    const loadOrNew = (data: Uint8Array | undefined, tried: boolean) => {
      if (data !== undefined) {
        post({ kind: "load", data }, [data.buffer]);
        return;
      }
      if (tried) {
        setErrorKey("errors.save.unreadable");
      }
      showNewGame();
    };
    const storeFailed = (err: unknown) => {
      reporter.simError({ message: `save store: ${String(err)}`, seed: undefined, tick: undefined, recentCommands: [] });
      showNewGame();
    };

    worker.onmessage = (e: MessageEvent<FromWorker>) => {
      const msg = e.data;
      switch (msg.kind) {
        case "save":
          session.persist(msg.view, msg.buf).catch(() => setErrorKey("errors.save.write_failed"));
          return;
        case "loadFailed":
          session.nextLoad().then((d) => loadOrNew(d, true), storeFailed);
          return;
        case "homeOptions":
          setOptions(msg.options);
          return;
        case "error":
          setErrorKey(msg.errorKey);
          if (msg.report) {
            reporter.simError(msg.report);
          }
          return;
        case "simReports":
          reporter.simReports(msg.reports);
          return;
        case "init":
          session.onInit();
          setScreen("game");
          setErrorKey(undefined);
          break;
        case "update":
          break;
      }
      const res = applyWorld(world.current, msg);
      if (res.ok) {
        world.current = res.world;
      } else if (world.current !== undefined) {
        // Ask once; updates are ignored until the fresh init arrives.
        world.current = undefined;
        post({ kind: "resync" });
      }
      setView(msg.view);
    };
    // Continue the newest save (falling back to older copies), or show the new-game screen.
    session.firstLoad().then((d) => loadOrNew(d, false), storeFailed);
    // The game pauses when the app goes to the background (there is no idle
    // progress) and saves at once: the OS may suspend the app soon after.
    const offBackground = lifecycle.onBackground(() => {
      post({ kind: "setSpeed", speed: 0 });
      post({ kind: "save" });
    });
    return () => {
      offBackground();
      worker.terminate();
    };
  }, [worker, lifecycle, reporter, session]);

  const start = (params: NewGameParams) => {
    setErrorKey(undefined);
    session.startNew();
    post({ kind: "start", ...params });
  };

  return (
    <main>
      <h1>{t("app.title.main")}</h1>
      {errorKey && <p role="alert">{t(errorKey)}</p>}
      {screen === "loading" && !errorKey && <p>{t("app.loading.sim")}</p>}
      {screen === "newGame" && (
        <NewGame t={t} locale={locale} options={options} onStart={start} onCancel={view ? () => setScreen("game") : undefined} />
      )}
      {screen === "game" && view && (
        <section>
          <p>{t("hud.day.current", { day: view.day })}</p>
          <p>{t("hud.cash.current", { cash: formatMoney(view.cashCents, locale) })}</p>
          <p>{t("hud.speed.current", { speed: view.speed })}</p>
          <div role="group" aria-label={t("hud.speed.label")}>
            {SPEEDS.map((s) => (
              <button key={s} type="button" aria-pressed={view.speed === s} onClick={() => post({ kind: "setSpeed", speed: s })}>
                {s === 0 ? t("hud.speed.pause") : `${s}×`}
              </button>
            ))}
          </div>
          <button
            type="button"
            onClick={() => {
              post({ kind: "setSpeed", speed: 0 });
              showNewGame();
            }}
          >
            {t("hud.newgame")}
          </button>
        </section>
      )}
    </main>
  );
}
