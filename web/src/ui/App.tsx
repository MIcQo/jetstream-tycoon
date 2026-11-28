import type { TFunction } from "i18next";
import { useEffect, useMemo, useRef, useState } from "preact/hooks";

import { formatMoney, type Locale } from "../i18n/locale";
import type { ErrorReporter } from "../platform/sentry";
import type { Lifecycle, SaveStore } from "../platform/types";
import { SaveSession } from "../saves/session";
import type { FromWorker, SimView, Speed, ToWorker } from "../worker/protocol";
import { applyWorld, type World } from "../world";

const SPEEDS: Speed[] = [0, 1, 2, 4];

export interface AppProps {
  t: TFunction;
  locale: Locale;
  lifecycle: Lifecycle;
  reporter: ErrorReporter;
  saves: SaveStore;
}

// Until the new-game screen exists (M2.7), a new game uses default choices.
const DEFAULT_GAME = { seed: 42, airlineName: "Jetstream Air", homeCountry: "GB", difficulty: "normal" } as const;

export function App({ t, locale, lifecycle, reporter, saves }: AppProps) {
  const [view, setView] = useState<SimView | undefined>();
  // Entity state for the panels and map (M3+), kept in step with the Worker.
  const world = useRef<World | undefined>(undefined);
  const [errorKey, setErrorKey] = useState<string | undefined>();
  const worker = useMemo(
    () => new Worker(new URL("../worker/sim.worker.ts", import.meta.url), { type: "module" }),
    [],
  );

  useEffect(() => {
    const session = new SaveSession(saves);
    const post = (msg: ToWorker, transfer: Transferable[] = []) => worker.postMessage(msg, transfer);
    const startNew = () => {
      session.startNew();
      post({ kind: "start", ...DEFAULT_GAME });
    };
    const loadOrStart = (data: Uint8Array | undefined, tried: boolean) => {
      if (data !== undefined) {
        post({ kind: "load", data }, [data.buffer]);
        return;
      }
      if (tried) {
        setErrorKey("errors.save.unreadable");
      }
      startNew();
    };
    const fail = (err: unknown) => {
      reporter.simError({ message: `save store: ${String(err)}`, seed: undefined, tick: undefined, recentCommands: [] });
      startNew();
    };

    worker.onmessage = (e: MessageEvent<FromWorker>) => {
      const msg = e.data;
      if (msg.kind === "save") {
        session.persist(msg.view, msg.buf).catch(() => setErrorKey("errors.save.write_failed"));
      } else if (msg.kind === "loadFailed") {
        session.nextLoad().then((d) => loadOrStart(d, true), fail);
      } else if (msg.kind === "error") {
        setErrorKey(msg.errorKey);
        if (msg.report) {
          reporter.simError(msg.report);
        }
      } else if (msg.kind === "simReports") {
        reporter.simReports(msg.reports);
      } else {
        if (msg.kind === "init" && session.isLoading) {
          session.loaded();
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
      }
    };
    // Continue the newest save (falling back to older copies), or start a new game.
    session.firstLoad().then((d) => loadOrStart(d, false), fail);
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
  }, [worker, lifecycle, reporter, saves]);

  const send = (msg: ToWorker) => worker.postMessage(msg);

  return (
    <main>
      <h1>{t("app.title.main")}</h1>
      {errorKey && <p role="alert">{t(errorKey)}</p>}
      {!view && !errorKey && <p>{t("app.loading.sim")}</p>}
      {view && (
        <section>
          <p>{t("hud.day.current", { day: view.day })}</p>
          <p>{t("hud.cash.current", { cash: formatMoney(view.cashCents, locale) })}</p>
          <p>{t("hud.speed.current", { speed: view.speed })}</p>
          <div role="group" aria-label={t("hud.speed.label")}>
            {SPEEDS.map((s) => (
              <button
                key={s}
                type="button"
                aria-pressed={view.speed === s}
                onClick={() => send({ kind: "setSpeed", speed: s })}
              >
                {s === 0 ? t("hud.speed.pause") : `${s}×`}
              </button>
            ))}
          </div>
        </section>
      )}
    </main>
  );
}
