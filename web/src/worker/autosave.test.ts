import { describe, expect, it } from "vitest";

import type { SimBridge } from "./bridge";
import { TickClock } from "./clock";
import { createController } from "./controller";
import type { FromWorker, SimView } from "./protocol";

/** A bridge whose day follows the tick and whose speed follows setSpeed commands. */
function sim(loadFails = false) {
  let view: SimView = { tick: 0, day: 0, speed: 1, cashCents: 0 };
  let queuedSpeed: SimView["speed"] | undefined;
  const loads: number[] = [];
  let saves = 0;
  const bridge: SimBridge = {
    query: (q) => ({ echo: q }),
    homeOptions: () => [{ iso2: "GB", hub: "LHR", nameKey: "country.gb.name", hubCityKey: "city.c1.name", startCashCents: 5 }],
    newGame: () => (view = { tick: 0, day: 0, speed: 1, cashCents: 0 }),
    advance: (ticks) => {
      const tick = view.tick + ticks;
      view = { ...view, tick, day: Math.floor(tick / 24), speed: queuedSpeed ?? view.speed };
      queuedSpeed = undefined;
      return { view, notifications: [], rejected: [], reports: [] };
    },
    command: (cmd) => {
      queuedSpeed = cmd.speed as SimView["speed"];
      return { ok: true };
    },
    save: () => new Uint8Array([++saves]),
    load: (data) => {
      loads.push(data.length);
      if (loadFails) throw new Error("save: not a save");
      return (view = { tick: 50, day: 2, speed: 0, cashCents: 7 });
    },
    snapshot: () => new Uint8Array([1]),
    delta: () => new Uint8Array([2]),
  };
  return { bridge, loads };
}

/** A clock that always reports a fixed number of due ticks. */
class Ticks extends TickClock {
  constructor(public n = 0) {
    super();
  }
  override due(): number {
    return this.n;
  }
}

function setup(loadFails = false) {
  const { bridge, loads } = sim(loadFails);
  const posted: FromWorker[] = [];
  const deferred: (() => void)[] = [];
  const clock = new Ticks();
  const c = createController(bridge, (m) => posted.push(m), clock, (fn) => deferred.push(fn));
  const flush = () => deferred.splice(0).forEach((fn) => fn());
  const saved = () => posted.filter((m) => m.kind === "save").map((m) => (m.kind === "save" ? m.view.tick : -1));
  return { c, posted, clock, flush, saved, loads };
}

describe("autosave", () => {
  it("saves a new game, then at each new day, after the update", () => {
    const { c, posted, clock, flush, saved } = setup();
    c.handle({ kind: "start", seed: 1, airlineName: "A", homeCountry: "GB", difficulty: "normal" });
    expect(saved()).toEqual([]); // deferred, not inside the handler
    flush();
    expect(saved()).toEqual([0]);

    clock.n = 10;
    c.pulse(0); // tick 10, same day
    flush();
    clock.n = 20;
    c.pulse(0); // tick 30, day 1
    expect(posted.at(-1)?.kind).toBe("update");
    flush();
    expect(saved()).toEqual([0, 30]);
    const last = posted.at(-1);
    expect(last?.kind === "save" && [...last.buf]).toEqual([2]);
  });

  it("saves when the game becomes paused, once", () => {
    const { c, clock, flush, saved } = setup();
    c.handle({ kind: "start", seed: 1, airlineName: "A", homeCountry: "GB", difficulty: "normal" });
    flush();
    clock.n = 3;
    c.pulse(0);
    c.handle({ kind: "setSpeed", speed: 0 });
    c.pulse(0); // the pause applies here
    clock.n = 0; // paused: no ticks are due
    c.pulse(0);
    flush();
    flush();
    expect(saved()).toEqual([0, 6]);
  });

  it("coalesces save triggers and skips unchanged ticks", () => {
    const { c, clock, flush, saved } = setup();
    c.handle({ kind: "start", seed: 1, airlineName: "A", homeCountry: "GB", difficulty: "normal" });
    clock.n = 24;
    c.pulse(0); // day 1 while the first save is still pending
    flush();
    expect(saved()).toEqual([24]);
    c.handle({ kind: "save" }); // nothing new since the last save
    expect(saved()).toEqual([24]);
  });

  it("saves at once on request", () => {
    const { c, clock, saved } = setup();
    c.handle({ kind: "start", seed: 1, airlineName: "A", homeCountry: "GB", difficulty: "normal" });
    clock.n = 5;
    c.pulse(0);
    c.handle({ kind: "save" });
    expect(saved()).toEqual([5]);
  });
});

describe("load", () => {
  it("loads a save, sends init and does not save it again", () => {
    const { c, posted, flush, saved, loads } = setup();
    c.handle({ kind: "load", data: new Uint8Array(3) });
    flush();
    expect(loads).toEqual([3]);
    expect(posted.map((m) => m.kind)).toEqual(["init"]);
    c.handle({ kind: "save" });
    expect(saved()).toEqual([]);
  });

  it("reports a failed load without a crash report", () => {
    const { c, posted } = setup(true);
    c.handle({ kind: "load", data: new Uint8Array(1) });
    expect(posted).toEqual([{ kind: "loadFailed", message: "save: not a save" }]);
    c.handle({ kind: "save" });
    expect(posted.at(-1)).toEqual({ kind: "error", errorKey: "errors.sim.not_started" });
  });
});
