import { describe, expect, it } from "vitest";

import { progress, smoothTick } from "./flight";
import { MAP_HEIGHT, MAP_WIDTH, toView } from "./projection";
import { centreOn, clamp, IDENTITY, MAX_ZOOM, pan, toMap, zoomAt } from "./transform";

describe("projection", () => {
  it("matches tools/datagen's frame", () => {
    expect(MAP_WIDTH).toBe(1000);
    expect(MAP_HEIGHT).toBe(520); // content/world/map/*.json viewBox
    expect(toView(0, 0)).toEqual([500, 260]);
    const [x180] = toView(180, 0);
    expect(x180).toBeCloseTo(1000, 9);
    const [, yNorth] = toView(0, 90);
    expect(yNorth).toBeCloseTo(0, 0);
    // London lies right of centre and above the equator.
    const [lx, ly] = toView(-0.46, 51.47);
    expect(lx).toBeLessThan(500);
    expect(lx).toBeGreaterThan(490);
    expect(ly).toBeLessThan(260);
  });
});

describe("transform", () => {
  it("zooms around a fixed point and clamps", () => {
    const v = zoomAt(IDENTITY, 2, 500, 260);
    expect(v).toEqual({ k: 2, x: -500, y: -260 });
    expect(toMap(v, 500, 260)).toEqual([500, 260]);
    expect(zoomAt(IDENTITY, 0.5, 0, 0)).toEqual(IDENTITY); // never below 1
    expect(zoomAt(IDENTITY, 1000, 0, 0).k).toBe(MAX_ZOOM);
  });

  it("pans within the map", () => {
    const v = zoomAt(IDENTITY, 4, 0, 0);
    expect(pan(v, 100, 0).x).toBe(0); // can't pull the left edge in
    expect(pan(v, -100, -50)).toEqual({ k: 4, x: -100, y: -50 });
    expect(pan(v, -1e6, -1e6)).toEqual({ k: 4, x: -3000, y: -1560 });
    expect(clamp({ k: 0.1, x: 5, y: 5 })).toEqual(IDENTITY);
  });

  it("limits panning to the visible rectangle", () => {
    // A portrait element shows only the middle 200 units of the width at zoom 1.
    const b = { x0: 400, y0: 0, x1: 600, y1: 520 };
    expect(pan(IDENTITY, 300, 0, b).x).toBe(300);
    expect(pan(IDENTITY, 500, 0, b).x).toBe(400); // the left map edge stops at the left of the view
    expect(pan(IDENTITY, -500, 0, b).x).toBe(-400);
    // Wider than the map: centred.
    expect(clamp(IDENTITY, { x0: -100, y0: 0, x1: 1100, y1: 520 }).x).toBe(0);
    const c = centreOn(250, 130, 2, b, 0.5);
    expect(toMap(c, 500, 130)).toEqual([250, 130]); // middle of the top half
  });

  it("centres on a point", () => {
    const v = centreOn(250, 130, 2);
    expect(toMap(v, 500, 260)).toEqual([250, 130]);
  });
});

describe("flight", () => {
  it("advances smoothly between updates, at most one tick", () => {
    expect(smoothTick(10, 0, 0, 5000)).toBe(10);
    expect(smoothTick(10, 1, 0, 1250)).toBe(10.5);
    expect(smoothTick(10, 4, 0, 625)).toBe(11);
    expect(smoothTick(10, 4, 0, 99999)).toBe(11);
    expect(smoothTick(10, 1, 100, 0)).toBe(10);
  });

  it("measures progress along a leg", () => {
    expect(progress(10, 14, 1, 10)).toBe(0);
    expect(progress(10, 14, 1, 11.5)).toBe(0.5);
    expect(progress(10, 14, 1, 13)).toBe(1);
    expect(progress(10, 14, 1, 20)).toBe(1);
    expect(progress(10, 11, 1, 10)).toBe(1);
  });
});
