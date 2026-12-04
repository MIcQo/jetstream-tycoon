import { describe, expect, it } from "vitest";

import { type AdvanceResult, type CommandResult, type SimBridge, SimError } from "./bridge";
import { MS_PER_TICK_AT_1X, TickClock } from "./clock";
import { createController, RECENT_COMMANDS } from "./controller";
import type { FromWorker, SimView, ToWorker } from "./protocol";

const start = (seed: number): ToWorker => ({
  kind: "start",
  seed,
  airlineName: "Test Air",
  homeCountry: "GB",
  difficulty: "normal",
});

function fakeBridge(commandResult: CommandResult = { ok: true }) {
  const advanced: number[] = [];
  const commands: unknown[] = [];
  let view: SimView = { tick: 0, day: 0, speed: 1, cashCents: 0 };
  const bridge: SimBridge = {
    query: (q) => ({ echo: q }),
    homeOptions: () => [{ iso2: "GB", hub: "LHR", nameKey: "country.gb.name", hubCityKey: "city.c1.name", startCashCents: 5 }],
    newGame: (params) => {
      view = { ...view, cashCents: params.seed };
      return view;
    },
    advance: (ticks): AdvanceResult => {
      advanced.push(ticks);
      view = { ...view, tick: view.tick + ticks };
      return { view, notifications: [], rejected: [], reports: [] };
    },
    command: (cmd) => {
      commands.push(cmd);
      return commandResult;
    },
    save: () => new Uint8Array(),
    load: () => view,
    snapshot: () => new Uint8Array([1]),
    delta: () => new Uint8Array([2]),
  };
  return { bridge, advanced, commands };
}

describe("createController", () => {
  it("starts a game and numbers messages", () => {
    const { bridge, advanced } = fakeBridge();
    const posted: FromWorker[] = [];
    const c = createController(bridge, (m) => posted.push(m));

    c.pulse(0); // not started yet: nothing happens
    expect(posted).toEqual([]);

    c.handle(start(99));
    c.pulse(0);
    c.pulse(MS_PER_TICK_AT_1X * 2);

    expect(posted.map((m) => m.kind)).toEqual(["init", "update", "update"]);
    expect(posted.map((m) => ("seq" in m ? m.seq : -1))).toEqual([1, 2, 3]);
    expect(advanced).toEqual([0, 2]);
    const last = posted.at(-1);
    expect(last?.kind === "update" && last.view.tick).toBe(2);
  });

  it("sends speed changes as commands and reports rejections", () => {
    const ok = fakeBridge();
    const posted: FromWorker[] = [];
    const c = createController(ok.bridge, (m) => posted.push(m), new TickClock());
    c.handle(start(1));
    c.handle({ kind: "setSpeed", speed: 4 });
    expect(ok.commands).toEqual([{ type: "setSpeed", speed: 4 }]);
    expect(posted.map((m) => m.kind)).toEqual(["init"]);

    const rejected = fakeBridge({ ok: false, errorKey: "errors.cmd.invalid_speed" });
    const posted2: FromWorker[] = [];
    const c2 = createController(rejected.bridge, (m) => posted2.push(m));
    c2.handle(start(1));
    c2.handle({ kind: "setSpeed", speed: 2 });
    expect(posted2.at(-1)).toEqual({ kind: "error", errorKey: "errors.cmd.invalid_speed" });

    const noKey = fakeBridge({ ok: false });
    const posted3: FromWorker[] = [];
    const c3 = createController(noKey.bridge, (m) => posted3.push(m));
    c3.handle(start(1));
    c3.handle({ kind: "setSpeed", speed: 2 });
    expect(posted3.at(-1)).toEqual({ kind: "error", errorKey: "errors.cmd.unknown" });
  });

  it("sends state buffers as transferables and resyncs on request", () => {
    const { bridge } = fakeBridge();
    const posted: { msg: FromWorker; transfer: Transferable[] | undefined }[] = [];
    const c = createController(bridge, (msg, transfer) => posted.push({ msg, transfer }));
    c.handle(start(1));
    c.pulse(0);
    c.handle({ kind: "resync" });
    expect(posted.map((p) => [p.msg.kind, "buf" in p.msg ? [...p.msg.buf] : []])).toEqual([
      ["init", [1]],
      ["update", [2]],
      ["init", [1]],
    ]);
    for (const p of posted) {
      expect(p.transfer).toEqual(["buf" in p.msg ? p.msg.buf.buffer : undefined]);
    }
    expect(posted.map((p) => ("seq" in p.msg ? p.msg.seq : -1))).toEqual([1, 2, 3]);
  });

  it("answers homeOptions before a game is running", () => {
    const { bridge } = fakeBridge();
    const posted: FromWorker[] = [];
    createController(bridge, (m) => posted.push(m)).handle({ kind: "homeOptions" });
    expect(posted).toEqual([{ kind: "homeOptions", options: [{ iso2: "GB", hub: "LHR", nameKey: "country.gb.name", hubCityKey: "city.c1.name", startCashCents: 5 }] }]);
  });

  it("answers commands and queries with their id", () => {
    const { bridge, commands } = fakeBridge({ ok: false, errorKey: "errors.cmd.country_owned" });
    const posted: FromWorker[] = [];
    const c = createController({ ...bridge, query: (q) => { if ((q as { type: string }).type === "boom") throw new Error("bad"); return { echo: q }; } }, (m) => posted.push(m));
    c.handle(start(1));
    c.handle({ kind: "command", id: 7, cmd: { type: "buyCountry", country: "GB" } });
    c.handle({ kind: "query", id: 8, query: { type: "catalog" } });
    c.handle({ kind: "query", id: 9, query: { type: "boom" } as never });
    expect(commands).toEqual([{ type: "buyCountry", country: "GB" }]);
    expect(posted.slice(-3)).toEqual([
      { kind: "commandResult", id: 7, ok: false, errorKey: "errors.cmd.country_owned" },
      { kind: "queryResult", id: 8, result: { echo: { type: "catalog" } } },
      { kind: "queryResult", id: 9, error: "bad" },
    ]);
    const okc = fakeBridge();
    const p2: FromWorker[] = [];
    const c2 = createController(okc.bridge, (m) => p2.push(m));
    c2.handle(start(1));
    c2.handle({ kind: "command", id: 1, cmd: { type: "setSpeed", speed: 2 } });
    expect(p2.at(-1)).toEqual({ kind: "commandResult", id: 1, ok: true });
  });

  it("reports the player's rejected commands from advance", () => {
    const { bridge } = fakeBridge();
    const posted: FromWorker[] = [];
    const b = {
      ...bridge,
      advance: (n: number) => ({
        ...bridge.advance(n),
        rejected: [
          { airline: "P", type: "buyPlane", errorKey: "errors.cmd.insufficient_cash" },
          { airline: "A1", type: "buyPlane", errorKey: "errors.cmd.insufficient_cash" },
        ],
      }),
    };
    const c = createController(b, (m) => posted.push(m));
    c.handle(start(1));
    c.pulse(0);
    expect(posted.filter((m) => m.kind === "error")).toEqual([{ kind: "error", errorKey: "errors.cmd.insufficient_cash" }]);
  });

  it("rejects a resync before the game starts", () => {
    const { bridge } = fakeBridge();
    const posted: FromWorker[] = [];
    createController(bridge, (m) => posted.push(m)).handle({ kind: "resync" });
    expect(posted).toEqual([{ kind: "error", errorKey: "errors.sim.not_started" }]);
  });

  it("rejects commands before the game starts", () => {
    const { bridge, commands } = fakeBridge();
    const posted: FromWorker[] = [];
    createController(bridge, (m) => posted.push(m)).handle({ kind: "setSpeed", speed: 2 });
    expect(commands).toEqual([]);
    expect(posted).toEqual([{ kind: "error", errorKey: "errors.sim.not_started" }]);
  });
});

describe("createController failures", () => {
  it("reports simulation errors instead of throwing", () => {
    const { bridge } = fakeBridge();
    const failing = {
      ...bridge,
      advance: () => {
        throw new Error("boom");
      },
      newGame: () => {
        throw new Error("boom");
      },
    };
    const posted: FromWorker[] = [];
    const c = createController(failing, (m) => posted.push(m));
    expect(() => c.handle(start(1))).not.toThrow();
    expect(posted).toEqual([
      {
        kind: "error",
        errorKey: "errors.sim.internal",
        report: { message: "boom", seed: 1, tick: undefined, recentCommands: [] },
      },
    ]);

    const ok = createController({ ...bridge, advance: failing.advance }, (m) => posted.push(m));
    ok.handle(start(7));
    ok.handle({ kind: "setSpeed", speed: 2 });
    expect(() => ok.pulse(10)).not.toThrow();
    expect(posted.at(-1)).toEqual({
      kind: "error",
      errorKey: "errors.sim.internal",
      report: {
        message: "boom",
        seed: 7,
        tick: 0,
        recentCommands: ['{"atTick":0,"type":"setSpeed","speed":2}'],
      },
    });
  });

  it("reports non-Error throws as strings", () => {
    const { bridge } = fakeBridge();
    const posted: FromWorker[] = [];
    const c = createController(
      {
        ...bridge,
        newGame: () => {
          throw "plain";
        },
      },
      (m) => posted.push(m),
    );
    c.handle(start(1));
    expect(posted[0]?.kind === "error" && posted[0].report?.message).toBe("plain");
  });

  it("keeps only the last RECENT_COMMANDS commands", () => {
    const { bridge } = fakeBridge();
    const posted: FromWorker[] = [];
    const failingAdvance = {
      ...bridge,
      advance: () => {
        throw new Error("x");
      },
    };
    const c = createController(failingAdvance, (m) => posted.push(m));
    c.handle(start(1));
    for (let i = 0; i < RECENT_COMMANDS + 5; i++) {
      c.handle({ kind: "setSpeed", speed: 1 });
    }
    c.pulse(0);
    const last = posted.at(-1);
    expect(last?.kind === "error" && last.report?.recentCommands.length).toBe(RECENT_COMMANDS);
  });
});

describe("simulation reports", () => {
  it("forwards recovered-problem reports after the update", () => {
    const { bridge } = fakeBridge();
    const report = { kind: "nonFinite", context: "fuel_price", detail: "+Inf", tick: 3 };
    let withReport = true;
    const b = {
      ...bridge,
      advance: (ticks: number) => {
        const r = bridge.advance(ticks);
        const reports = withReport ? [report] : [];
        withReport = false;
        return { ...r, reports };
      },
    };
    const posted: FromWorker[] = [];
    const c = createController(b, (m) => posted.push(m));
    c.handle(start(1));
    c.pulse(0);
    c.pulse(0);
    expect(posted.map((m) => m.kind)).toEqual(["init", "update", "simReports", "update"]);
    expect(posted[2]).toEqual({ kind: "simReports", reports: [report] });
  });
});

describe("validation errors from sim.wasm", () => {
  it("passes player-facing error keys through without a crash report", () => {
    const { bridge } = fakeBridge();
    const posted: FromWorker[] = [];
    const c = createController(
      {
        ...bridge,
        newGame: () => {
          throw new SimError("errors.newgame.home_country");
        },
      },
      (m) => posted.push(m),
    );
    c.handle(start(1));
    expect(posted).toEqual([{ kind: "error", errorKey: "errors.newgame.home_country" }]);
  });

  it("treats other SimErrors as internal failures", () => {
    const { bridge } = fakeBridge();
    const posted: FromWorker[] = [];
    const c = createController(
      {
        ...bridge,
        newGame: () => {
          throw new SimError("panic: index out of range");
        },
      },
      (m) => posted.push(m),
    );
    c.handle(start(1));
    expect(posted[0]?.kind === "error" && posted[0].errorKey).toBe("errors.sim.internal");
  });
});
