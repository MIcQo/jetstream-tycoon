import type { SimQuery } from "../game/commands";
import type { HomeOption, NewGameParams, SimNotification, SimReport, SimView } from "./protocol";

/** The JSON string API that sim.wasm registers as `globalThis.jetstreamSim` (M0.6). */
export interface RawSimApi {
  homeOptions(): string;
  /** Read-only queries (catalog, quote, routeForecast); JSON in, JSON out. */
  query(queryJson: string): string;
  newGame(requestJson: string): string;
  advance(ticks: number): string;
  command(commandJson: string): string;
  /** gzip(MessagePack) save bytes, or a `{"error"}` JSON string. */
  save(): Uint8Array | string;
  /** Full UI state view (MessagePack); resets the delta baseline. */
  snapshot(): Uint8Array | string;
  /** Entities changed since the last snapshot or delta (MessagePack). */
  delta(): Uint8Array | string;
  /** Replaces the running game with a save; returns the view JSON or `{"error"}`. */
  load(data: Uint8Array): string;
}

export interface AdvanceResult {
  view: SimView;
  notifications: SimNotification[];
  /** Queued commands that failed validation when applied at the tick boundary. */
  rejected: Rejection[];
  reports: SimReport[];
}

export interface CommandResult {
  ok: boolean;
  errorKey?: string;
}

/** Typed simulation API used by the Worker controller. */
export interface Rejection {
  airline: string;
  type: string;
  errorKey: string;
}

export interface SimBridge {
  homeOptions(): HomeOption[];
  query(query: SimQuery): unknown;
  newGame(params: NewGameParams): SimView;
  advance(ticks: number): AdvanceResult;
  command(cmd: { type: string } & Record<string, unknown>): CommandResult;
  save(): Uint8Array;
  load(data: Uint8Array): SimView;
  snapshot(): Uint8Array;
  delta(): Uint8Array;
}

/** Thrown when sim.wasm answers `{"error": "..."}` (bad request, or a recovered panic). */
export class SimError extends Error {
  override name = "SimError";
}

function parse<T>(json: string): T {
  const value = JSON.parse(json) as T | { error: string };
  if (typeof value === "object" && value !== null && "error" in value) {
    throw new SimError(value.error);
  }
  return value as T;
}

/** Returns bytes from sim.wasm, or throws SimError for an `{"error"}` answer. */
function bytes(name: string, out: Uint8Array | string): Uint8Array {
  if (typeof out === "string") {
    parse<never>(out);
    throw new SimError(`${name}: unexpected response`);
  }
  return out;
}

/** Wraps the raw JSON API with parsing and typing. */
export function jsonBridge(raw: RawSimApi): SimBridge {
  return {
    homeOptions: () => parse<HomeOption[]>(raw.homeOptions()),
    query: (query) => parse<unknown>(raw.query(JSON.stringify(query))),
    newGame: (params) => parse<SimView>(raw.newGame(JSON.stringify(params))),
    advance: (ticks) => {
      const res = parse<Partial<AdvanceResult> & { view: SimView }>(raw.advance(ticks));
      return { view: res.view, notifications: res.notifications ?? [], rejected: res.rejected ?? [], reports: res.reports ?? [] };
    },
    command: (cmd) => parse<CommandResult>(raw.command(JSON.stringify(cmd))),
    save: () => bytes("save", raw.save()),
    snapshot: () => bytes("snapshot", raw.snapshot()),
    delta: () => bytes("delta", raw.delta()),
    load: (data) => parse<SimView>(raw.load(data)),
  };
}
