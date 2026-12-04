import type { ErrorReporter } from "../platform/sentry";
import type { SaveStore } from "../platform/types";
import { SaveSession } from "../saves/session";
import type { FromWorker, HomeOption, NewGameParams, SimNotification, SimView, Speed, ToWorker } from "../worker/protocol";
import { applyWorld, type World } from "../world";
import type { Catalog, Command, QueryResults, SimQuery } from "./commands";
import { Store } from "./store";

export type Screen = "loading" | "newGame" | "game";

/** Everything the UI renders, kept up to date by the session. */
export interface GameState {
  screen: Screen;
  view: SimView | undefined;
  world: World | undefined;
  errorKey: string | undefined;
  options: HomeOption[] | undefined;
  catalog: Catalog | undefined;
  /** The newest notifications, newest last (at most MAX_NOTIFICATIONS). */
  notifications: SimNotification[];
  /** performance.now() of the last update, for smooth plane motion between updates. */
  updatedAt: number;
  /** Increases once a command the player issued has been applied (quotes refresh). */
  version: number;
}

export const MAX_NOTIFICATIONS = 20;

/** The part of a Worker the session uses (a fake in tests). */
export interface WorkerPort {
  postMessage(msg: ToWorker, transfer?: Transferable[]): void;
  onmessage: ((e: MessageEvent<FromWorker>) => void) | null;
  terminate(): void;
}

export interface CommandResult {
  ok: boolean;
  errorKey?: string;
}

/**
 * Connects the UI to the simulation Worker and the SaveStore: starts or loads a
 * game, keeps the world in step with the Worker's deltas, sends commands and
 * queries and resolves their answers.
 */
export class GameSession {
  readonly store = new Store<GameState>({
    screen: "loading",
    view: undefined,
    world: undefined,
    errorKey: undefined,
    options: undefined,
    catalog: undefined,
    notifications: [],
    updatedAt: 0,
    version: 0,
  });

  private readonly saves: SaveSession;
  private nextId = 1;
  private readonly pending = new Map<number, (msg: FromWorker) => void>();
  /** A command was accepted: it applies at the next tick boundary, i.e. by the next update. */
  private applied = false;

  constructor(
    private readonly worker: WorkerPort,
    saveStore: SaveStore,
    private readonly reporter: ErrorReporter,
    private readonly now: () => number = () => performance.now(),
  ) {
    this.saves = new SaveSession(saveStore);
    worker.onmessage = (e) => this.receive(e.data);
  }

  /** Continues the newest save (falling back to older copies) or shows the new-game screen. */
  start(): void {
    this.saves.firstLoad().then(
      (d) => this.loadOrNew(d, false),
      (err: unknown) => this.storeFailed(err),
    );
  }

  showNewGame(): void {
    this.store.set({ screen: "newGame" });
    this.post({ kind: "homeOptions" });
  }

  backToGame(): void {
    if (this.store.get().view) this.store.set({ screen: "game" });
  }

  newGame(params: NewGameParams): void {
    this.store.set({ errorKey: undefined });
    this.saves.startNew();
    this.post({ kind: "start", ...params });
  }

  setSpeed(speed: Speed): void {
    this.post({ kind: "setSpeed", speed });
  }

  /** The app goes to the background: pause and save at once. */
  background(): void {
    this.post({ kind: "setSpeed", speed: 0 });
    this.post({ kind: "save" });
  }

  dismissError(): void {
    this.store.set({ errorKey: undefined });
  }

  /** Validates and queues a command; it applies at the next tick boundary. */
  command(cmd: Command): Promise<CommandResult> {
    return new Promise((resolve) => {
      const id = this.nextId++;
      this.pending.set(id, (msg) => {
        if (msg.kind === "commandResult") {
          const res: CommandResult = { ok: msg.ok, ...(msg.errorKey ? { errorKey: msg.errorKey } : {}) };
          if (res.ok) this.applied = true;
          if (!res.ok && res.errorKey) this.store.set({ errorKey: res.errorKey });
          resolve(res);
        }
      });
      this.post({ kind: "command", id, cmd });
    });
  }

  /** Asks sim.wasm a read-only question. */
  query<Q extends SimQuery>(query: Q): Promise<QueryResults[Q["type"]]> {
    return new Promise((resolve, reject) => {
      const id = this.nextId++;
      this.pending.set(id, (msg) => {
        if (msg.kind !== "queryResult") return;
        if (msg.error !== undefined) reject(new Error(msg.error));
        else resolve(msg.result as QueryResults[Q["type"]]);
      });
      this.post({ kind: "query", id, query });
    });
  }

  dispose(): void {
    this.worker.terminate();
  }

  private post(msg: ToWorker, transfer: Transferable[] = []): void {
    this.worker.postMessage(msg, transfer);
  }

  private loadOrNew(data: Uint8Array | undefined, tried: boolean): void {
    if (data !== undefined) {
      this.post({ kind: "load", data }, [data.buffer]);
      return;
    }
    if (tried) this.store.set({ errorKey: "errors.save.unreadable" });
    this.showNewGame();
  }

  private storeFailed(err: unknown): void {
    this.reporter.simError({ message: `save store: ${String(err)}`, seed: undefined, tick: undefined, recentCommands: [] });
    this.showNewGame();
  }

  private receive(msg: FromWorker): void {
    const s = this.store;
    switch (msg.kind) {
      case "commandResult":
      case "queryResult": {
        const handler = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        handler?.(msg);
        return;
      }
      case "save":
        this.saves.persist(msg.view, msg.buf).catch(() => s.set({ errorKey: "errors.save.write_failed" }));
        return;
      case "loadFailed":
        this.saves.nextLoad().then(
          (d) => this.loadOrNew(d, true),
          (err: unknown) => this.storeFailed(err),
        );
        return;
      case "homeOptions":
        s.set({ options: msg.options });
        return;
      case "error":
        s.set({ errorKey: msg.errorKey });
        if (msg.report) this.reporter.simError(msg.report);
        return;
      case "simReports":
        this.reporter.simReports(msg.reports);
        return;
      case "init":
        this.saves.onInit();
        s.set({ screen: "game", errorKey: undefined });
        if (!s.get().catalog) {
          this.query({ type: "catalog" }).then(
            (catalog) => s.set({ catalog }),
            () => {},
          );
        }
        break;
      case "update":
        if (msg.notifications.length > 0) {
          s.set({ notifications: [...s.get().notifications, ...msg.notifications].slice(-MAX_NOTIFICATIONS) });
        }
        break;
    }
    if (this.applied) {
      this.applied = false;
      s.set({ version: s.get().version + 1 });
    }
    const res = applyWorld(s.get().world, msg);
    if (res.ok) {
      s.set({ world: res.world, view: msg.view, updatedAt: this.now() });
    } else {
      if (s.get().world !== undefined) {
        // Ask once; updates are ignored until the fresh init arrives.
        this.post({ kind: "resync" });
      }
      s.set({ world: undefined, view: msg.view, updatedAt: this.now() });
    }
  }
}
