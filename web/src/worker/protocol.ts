import type { Command, SimQuery } from "../game/commands";

// Messages between the UI thread and the simulation Worker (TECH_DESIGN §3).
// `init` and `update` carry a small JSON view plus a MessagePack buffer of entity
// state (a full snapshot or a delta, see src/world.ts), transferred without a copy.

export type Speed = 0 | 1 | 2 | 4;

export interface SimView {
  tick: number;
  day: number;
  speed: Speed;
  cashCents: number;
  airlineName?: string;
  homeCountry?: string;
  /** Version of the content compiled into sim.wasm (e.g. "c79fa5ed651d9"). */
  contentVersion?: string;
  /** Save schema of the running game (state.SchemaVersion). */
  schemaVersion?: number;
}

export interface SimNotification {
  key: string;
  params?: Record<string, string>;
}

/** A problem the simulation recovered from (e.g. a clamped NaN in a release build). */
export interface SimReport {
  kind: string;
  context: string;
  detail: string;
  tick: number;
}

/**
 * Context attached to a simulation failure. The simulation is deterministic, so
 * the seed plus the recent commands are enough to reproduce most bugs (ADR-0014).
 */
export interface SimErrorReport {
  message: string;
  seed: number | undefined;
  tick: number | undefined;
  recentCommands: string[];
}

export type Difficulty = "easy" | "normal" | "hard";

/** The player's choices for a new game (sim.NewGameParams). */
export interface NewGameParams {
  seed: number;
  airlineName: string;
  homeCountry: string;
  difficulty: Difficulty;
}

/** A country a new game can start in (sim.HomeOption). */
export interface HomeOption {
  iso2: string;
  /** i18n key of the country name, in the `world` namespace. */
  nameKey: string;
  hub: string; // IATA
  /** i18n key of the hub's city name, in the `world` namespace. */
  hubCityKey: string;
  startCashCents: number;
}

export type ToWorker =
  | ({ kind: "start" } & NewGameParams)
  /** Countries for the new-game screen; works before a game is running. */
  | { kind: "homeOptions" }
  | { kind: "setSpeed"; speed: Speed }
  /** The UI saw a sequence gap and needs a fresh full snapshot. */
  | { kind: "resync" }
  /** Replace the running game with a save from the SaveStore. */
  | { kind: "load"; data: Uint8Array }
  /** Save now (the app is going to the background). */
  | { kind: "save" }
  /** A player command; answered with commandResult (validation only, it applies at the next tick). */
  | { kind: "command"; id: number; cmd: Command }
  /** A read-only query; answered with queryResult. */
  | { kind: "query"; id: number; query: SimQuery };

export type FromWorker =
  | { kind: "init"; seq: number; view: SimView; buf: Uint8Array }
  | { kind: "update"; seq: number; view: SimView; notifications: SimNotification[]; buf: Uint8Array }
  | { kind: "error"; errorKey: string; report?: SimErrorReport }
  /** Save bytes (gzip MessagePack) for the SaveStore, with the view they were taken at. */
  | { kind: "save"; view: SimView; buf: Uint8Array }
  /** A `load` failed; the previous game, if any, keeps running. */
  | { kind: "loadFailed"; message: string }
  | { kind: "homeOptions"; options: HomeOption[] }
  | { kind: "commandResult"; id: number; ok: boolean; errorKey?: string }
  | { kind: "queryResult"; id: number; result?: unknown; error?: string }
  | { kind: "simReports"; reports: SimReport[] };
