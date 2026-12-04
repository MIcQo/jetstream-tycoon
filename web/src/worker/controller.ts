import { type SimBridge, SimError } from "./bridge";
import { TickClock } from "./clock";
import type { FromWorker, SimView, ToWorker } from "./protocol";
import { Recent } from "./recent";

/** How many recent commands are attached to an error report (TECH_DESIGN §20). */
export const RECENT_COMMANDS = 200;

/** Error keys that describe a player mistake rather than a bug (not sent to Sentry). */
const USER_ERROR = /^errors\.(newgame|cmd)\.[a-z_]+$/;

export interface Controller {
  handle(msg: ToWorker): void;
  /**
   * Called on a timer (~4×/s, the UI update rate); advances due ticks and posts
   * one update with the entities changed since the previous one.
   */
  pulse(nowMs: number): void;
}

/** Posts a message; `transfer` lists buffers handed over without a copy. */
export type Post = (msg: FromWorker, transfer?: Transferable[]) => void;

/** Runs a function in a later macrotask, after pending messages are handled. */
export type Defer = (fn: () => void) => void;

/**
 * Owns the simulation inside the Worker and numbers every message (seq).
 *
 * Autosave (TECH_DESIGN §9): at each new game day and when the game becomes
 * paused, a save is encoded in a later macrotask, after the update has been
 * posted, and sent to the UI as `{kind: "save"}` for the SaveStore. A `save`
 * request (the app going to the background) saves at once.
 */
export function createController(
  bridge: SimBridge,
  post: Post,
  clock: TickClock = new TickClock(),
  defer: Defer = (fn) => void setTimeout(fn, 0),
): Controller {
  let seq = 0;
  let seed: number | undefined;
  let view: SimView | undefined;
  const recent = new Recent<string>(RECENT_COMMANDS);

  // Any failure inside the simulation is reported to the UI, with the context
  // needed to reproduce it, instead of throwing out of a message handler or timer.
  const guarded =
    <A extends unknown[]>(fn: (...args: A) => void) =>
    (...args: A) => {
      try {
        fn(...args);
      } catch (err) {
        // Validation errors from sim.wasm carry their own i18n key (e.g. errors.newgame.*).
        if (err instanceof SimError && USER_ERROR.test(err.message)) {
          post({ kind: "error", errorKey: err.message });
          return;
        }
        post({
          kind: "error",
          errorKey: "errors.sim.internal",
          report: {
            message: err instanceof Error ? err.message : String(err),
            seed,
            tick: view?.tick,
            recentCommands: recent.toArray(),
          },
        });
      }
    };

  const sendCommand = (cmd: { type: string } & Record<string, unknown>) => {
    recent.push(JSON.stringify({ atTick: view?.tick, ...cmd }));
    return bridge.command(cmd);
  };

  let lastSavedTick: number | undefined;
  let saveScheduled = false;

  const saveNow = () => {
    if (view === undefined || view.tick === lastSavedTick) {
      return;
    }
    const buf = bridge.save();
    lastSavedTick = view.tick;
    post({ kind: "save", view, buf }, [buf.buffer]);
  };

  const scheduleSave = () => {
    if (saveScheduled) {
      return;
    }
    saveScheduled = true;
    defer(
      guarded(() => {
        saveScheduled = false;
        saveNow();
      }),
    );
  };

  const sendInit = (v: SimView) => {
    const buf = bridge.snapshot();
    seq += 1;
    post({ kind: "init", seq, view: v, buf }, [buf.buffer]);
  };

  const controller: Controller = {
    handle(msg) {
      if (msg.kind === "homeOptions") {
        post({ kind: "homeOptions", options: bridge.homeOptions() });
        return;
      }
      if (msg.kind === "start") {
        seed = msg.seed;
        view = bridge.newGame({
          seed: msg.seed,
          airlineName: msg.airlineName,
          homeCountry: msg.homeCountry,
          difficulty: msg.difficulty,
        });
        lastSavedTick = undefined;
        sendInit(view);
        scheduleSave(); // the new game exists on disk from the start
        return;
      }
      if (msg.kind === "load") {
        let loaded: SimView;
        try {
          loaded = bridge.load(msg.data);
        } catch (err) {
          // The UI falls back to an older rolling copy; the running game, if any, is kept.
          post({ kind: "loadFailed", message: err instanceof Error ? err.message : String(err) });
          return;
        }
        seed = undefined;
        view = loaded;
        lastSavedTick = view.tick;
        sendInit(view);
        return;
      }
      if (view === undefined) {
        post({ kind: "error", errorKey: "errors.sim.not_started" });
        return;
      }
      if (msg.kind === "resync") {
        sendInit(view);
        return;
      }
      if (msg.kind === "save") {
        saveNow();
        return;
      }
      if (msg.kind === "command") {
        const res = sendCommand(msg.cmd);
        post({ kind: "commandResult", id: msg.id, ok: res.ok, ...(res.errorKey ? { errorKey: res.errorKey } : {}) });
        return;
      }
      if (msg.kind === "query") {
        try {
          post({ kind: "queryResult", id: msg.id, result: bridge.query(msg.query) });
        } catch (err) {
          post({ kind: "queryResult", id: msg.id, error: err instanceof Error ? err.message : String(err) });
        }
        return;
      }
      const res = sendCommand({ type: "setSpeed", speed: msg.speed });
      if (!res.ok) {
        post({ kind: "error", errorKey: res.errorKey ?? "errors.cmd.unknown" });
      }
    },
    pulse(nowMs) {
      if (view === undefined) {
        return;
      }
      const before = view;
      // advance(0) still applies queued commands, so a paused game reacts to the player.
      const res = bridge.advance(clock.due(nowMs, view.speed));
      view = res.view;
      if (view.day !== before.day || (view.speed === 0 && before.speed !== 0)) {
        scheduleSave();
      }
      const buf = bridge.delta();
      seq += 1;
      post({ kind: "update", seq, view, notifications: res.notifications, buf }, [buf.buffer]);
      // A command accepted earlier can still fail when applied (e.g. the cash
      // was spent in between): tell the player.
      for (const r of res.rejected) {
        if (r.airline === "P") {
          post({ kind: "error", errorKey: r.errorKey });
        }
      }
      if (res.reports.length > 0) {
        post({ kind: "simReports", reports: res.reports });
      }
    },
  };
  return { handle: guarded(controller.handle), pulse: guarded(controller.pulse) };
}
