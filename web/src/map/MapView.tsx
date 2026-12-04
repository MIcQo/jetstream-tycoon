import type { TFunction } from "i18next";
import { useEffect, useMemo, useRef, useState } from "preact/hooks";

import { airlines, airportStates, countries, landingRights, PLAYER, planes, routes, sorted } from "../game/entities";
import type { Selection } from "../game/selection";
import type { World } from "../world";
import { progress, smoothTick } from "./flight";
import { MAP_HEIGHT, MAP_WIDTH } from "./projection";
import { type Bounds, centreOn, clamp, IDENTITY, pan, type View, zoomAt } from "./transform";
import type { MapAirport, WorldData } from "./worlddata";

export interface MapViewProps {
  t: TFunction;
  data: WorldData;
  world: World | undefined;
  tick: number;
  speed: number;
  updatedAt: number;
  selection: Selection | undefined;
  onSelect: (s: Selection) => void;
  /** An airport to centre on; the map moves when this changes. */
  focus?: { iata: string; zoom: number } | undefined;
  /** Share of the map's height covered by a bottom sheet (phones), for centring. */
  bottomInset?: number;
}

/** Below this zoom only airports the player uses (and large ones) are drawn. */
const ALL_AIRPORTS_ZOOM = 3;
const TURNAROUND = 1;
/** A pointer that moved less than this (CSS px) is a click, not a drag. */
const CLICK_SLOP = 6;
/** A tap selects the nearest drawn airport within this distance (CSS px). */
const HIT_PX = 12;

interface Frame {
  s: number; // CSS px per viewBox unit
  ox: number;
  oy: number;
}

/** How the 1000×520 viewBox covers the element (like preserveAspectRatio="xMidYMid slice"). */
function fit(w: number, h: number): Frame {
  const s = Math.max(w / MAP_WIDTH, h / MAP_HEIGHT);
  return { s, ox: (w - MAP_WIDTH * s) / 2, oy: (h - MAP_HEIGHT * s) / 2 };
}

/** The part of the viewBox the element shows. */
function visible(f: Frame, w: number, h: number): Bounds {
  return { x0: -f.ox / f.s, y0: -f.oy / f.s, x1: (w - f.ox) / f.s, y1: (h - f.oy) / f.s };
}

/**
 * The world map: countries and airports in SVG (clickable), routes and planes
 * on a canvas above it, both under one pan/zoom transform. Mouse: drag and
 * wheel; touch: drag and pinch.
 */
export function MapView({ t, data, world, tick, speed, updatedAt, selection, onSelect, focus, bottomInset = 0 }: MapViewProps) {
  const box = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const [view, setView] = useState<View>(IDENTITY);
  const [size, setSize] = useState({ w: 1, h: 1 });
  const frame = fit(size.w, size.h);
  const bounds = visible(frame, size.w, size.h);

  // Keep the canvas loop's inputs in a ref: it runs every frame without re-rendering.
  const live = useRef({ view, frame, bounds, world, tick, speed, updatedAt, data });
  live.current = { view, frame, bounds, world, tick, speed, updatedAt, data };

  useEffect(() => {
    const a = focus && data.byIata.get(focus.iata);
    if (a && focus) setView(centreOn(a.x, a.y, focus.zoom, live.current.bounds, bottomInset));
    // Re-centre when the target changes or the element first gets its size.
  }, [focus, data, size.w > 1]);

  // Keep the view valid when the element is resized.
  useEffect(() => setView((v) => clamp(v, bounds)), [size.w, size.h]);

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setSize({ w: el.clientWidth || 1, h: el.clientHeight || 1 }));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  // Canvas: routes and planes, redrawn each animation frame.
  useEffect(() => {
    let raf = 0;
    const draw = () => {
      raf = requestAnimationFrame(draw);
      const c = canvas.current;
      if (!c) return;
      drawRoutesAndPlanes(c, live.current);
    };
    raf = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(raf);
  }, []);

  // Pointer input: drag to pan, two pointers to pinch, wheel to zoom.
  const pointers = useRef(new Map<number, { x: number; y: number }>());
  const shownRef = useRef<MapAirport[]>([]);
  const usedRef = useRef<Map<string, string>>(new Map());
  const moved = useRef(0);
  const toBox = (e: { clientX: number; clientY: number }): [number, number] => {
    const r = box.current?.getBoundingClientRect();
    const f = live.current.frame;
    return [(e.clientX - (r?.left ?? 0) - f.ox) / f.s, (e.clientY - (r?.top ?? 0) - f.oy) / f.s];
  };
  const onPointerDown = (e: PointerEvent) => {
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (pointers.current.size === 1) moved.current = 0;
  };
  const onPointerMove = (e: PointerEvent) => {
    const ps = pointers.current;
    const prev = ps.get(e.pointerId);
    if (!prev) return;
    const f = live.current.frame;
    if (ps.size === 1) {
      const dx = e.clientX - prev.x;
      const dy = e.clientY - prev.y;
      moved.current += Math.abs(dx) + Math.abs(dy);
      if (moved.current > CLICK_SLOP) {
        (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
        setView((v) => pan(v, dx / f.s, dy / f.s, live.current.bounds));
      }
    } else if (ps.size === 2) {
      const [a, b] = [...ps.values()];
      const other = a === prev ? b : a;
      if (other) {
        const before = Math.hypot(prev.x - other.x, prev.y - other.y);
        const after = Math.hypot(e.clientX - other.x, e.clientY - other.y);
        const [mx, my] = toBox({ clientX: (e.clientX + other.x) / 2, clientY: (e.clientY + other.y) / 2 });
        if (before > 0) setView((v) => zoomAt(v, after / before, mx, my, live.current.bounds));
      }
      moved.current = CLICK_SLOP + 1;
    }
    ps.set(e.pointerId, { x: e.clientX, y: e.clientY });
  };
  const onPointerUp = (e: PointerEvent) => {
    pointers.current.delete(e.pointerId);
  };
  const onWheel = (e: WheelEvent) => {
    e.preventDefault();
    const [mx, my] = toBox(e);
    setView((v) => zoomAt(v, Math.exp(-e.deltaY * 0.0015), mx, my, live.current.bounds));
  };
  useEffect(() => {
    const el = box.current;
    el?.addEventListener("wheel", onWheel, { passive: false });
    return () => el?.removeEventListener("wheel", onWheel);
  });

  const onClick = (e: MouseEvent) => {
    if (moved.current > CLICK_SLOP) return; // the end of a drag
    // Airports first: the nearest one drawn, so close airports (LHR, LTN) can
    // both be picked, and the player's own win ties.
    const [bx, by] = toBox(e);
    const { view: v, frame: f } = live.current;
    const mx = (bx - v.x) / v.k;
    const my = (by - v.y) / v.k;
    const limit = HIT_PX / (f.s * v.k);
    let best: string | undefined;
    let bestD = limit * limit;
    for (const a of shownRef.current) {
      const d = (a.x - mx) ** 2 + (a.y - my) ** 2 - (usedRef.current.has(a.iata) ? limit * limit * 0.25 : 0);
      if (d < bestD) {
        bestD = d;
        best = a.iata;
      }
    }
    if (best) {
      onSelect({ kind: "airport", iata: best });
      return;
    }
    const iso2 = (e.target as Element).getAttribute("data-iso2");
    if (iso2) onSelect({ kind: "country", iso2 });
  };

  const zoomButton = (factor: number) =>
    setView((v) => zoomAt(v, factor, (bounds.x0 + bounds.x1) / 2, (bounds.y0 + bounds.y1) / 2, bounds));

  // Static layers memoised on their real inputs.
  const owners = countries(world);
  const airlineColors = useMemo(() => {
    const out: Record<string, string> = {};
    for (const a of sorted(airlines(world))) out[a.id] = a.color;
    return out;
  }, [world?.collections.airlines]);
  const countryLayer = useMemo(
    () =>
      Object.keys(data.countries)
        .sort()
        .map((iso2) => {
          const owner = owners[iso2]?.ownerId ?? "";
          const cls = owner === PLAYER ? "country own" : owner ? "country rival" : "country";
          const d = data.countries[iso2];
          return (
            <g key={iso2}>
              <path
                d={d}
                data-iso2={iso2}
                class={selection?.kind === "country" && selection.iso2 === iso2 ? `${cls} selected` : cls}
                style={owner ? { fill: airlineColors[owner] } : undefined}
                fill-rule="evenodd"
              >
                <title>{t(`country.${iso2.toLowerCase()}.name`, { ns: "world" })}</title>
              </path>
              {owner && <path d={d} fill={owner === PLAYER ? "url(#own-hatch)" : "url(#rival-dots)"} fill-rule="evenodd" class="pattern" />}
            </g>
          );
        }),
    [data, world?.collections.countries, airlineColors, selection, t],
  );

  const used = useMemo(
    () => usedAirports(world, data),
    [data, world?.collections.airports, world?.collections.routes, world?.collections.landingRights, world?.collections.airlines, world?.collections.countries],
  );
  const r = 2.2 / view.k;
  // Only airports inside the visible area (plus a margin) are drawn.
  const margin = 20 / view.k;
  const vx0 = (bounds.x0 - view.x) / view.k - margin;
  const vx1 = (bounds.x1 - view.x) / view.k + margin;
  const vy0 = (bounds.y0 - view.y) / view.k - margin;
  const vy1 = (bounds.y1 - view.y) / view.k + margin;
  const shown = data.airports.filter(
    (a) =>
      a.x >= vx0 && a.x <= vx1 && a.y >= vy0 && a.y <= vy1 &&
      (view.k >= ALL_AIRPORTS_ZOOM || used.has(a.iata) || (view.k >= 1.6 && a.size === "large")),
  );
  shownRef.current = shown;
  usedRef.current = used;
  // The player's airports are drawn last, on top.
  const ordered = [...shown.filter((a) => !used.has(a.iata)), ...shown.filter((a) => used.has(a.iata))];
  const airportLayer = ordered.map((a) => {
    const mine = used.get(a.iata);
    const sel = selection?.kind === "airport" && selection.iata === a.iata;
    return (
      <circle key={a.iata} cx={a.x} cy={a.y} r={(mine === "hub" ? 1.8 : 1) * r} class={`airport ${mine ?? ""} ${sel ? "selected" : ""}`} data-iata={a.iata}>
        <title>{a.iata}</title>
      </circle>
    );
  });

  return (
    <div class="map" ref={box} onPointerDown={onPointerDown} onPointerMove={onPointerMove} onPointerUp={onPointerUp} onPointerCancel={onPointerUp} onClick={onClick}>
      <svg viewBox={`0 0 ${MAP_WIDTH} ${MAP_HEIGHT}`} preserveAspectRatio="xMidYMid slice" role="img" aria-label={t("map.label")}>
        <defs>
          {/* Patterns make ownership visible without relying on colour. */}
          <pattern id="own-hatch" width="3" height="3" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <line x1="0" y1="0" x2="0" y2="3" class="hatch" />
          </pattern>
          <pattern id="rival-dots" width="3" height="3" patternUnits="userSpaceOnUse">
            <circle cx="1.5" cy="1.5" r="0.5" class="dots" />
          </pattern>
        </defs>
        <g transform={`translate(${view.x} ${view.y}) scale(${view.k})`} style={{ "--k": view.k }}>
          <rect x={-MAP_WIDTH} y={-MAP_HEIGHT} width={MAP_WIDTH * 3} height={MAP_HEIGHT * 3} class="sea" />
          <g class="countries">{countryLayer}</g>
          <g class="airports">{airportLayer}</g>
        </g>
      </svg>
      <canvas ref={canvas} class="overlay" aria-hidden="true" />
      <div class="zoom" role="group" aria-label={t("map.zoom")}>
        <button type="button" onClick={() => zoomButton(1.6)} aria-label={t("map.zoom_in")}>
          +
        </button>
        <button type="button" onClick={() => zoomButton(1 / 1.6)} aria-label={t("map.zoom_out")}>
          −
        </button>
      </div>
    </div>
  );
}

/** The player's airports: "hub", "active" (owned and open) or "leased", plus route ends. */
function usedAirports(world: World | undefined, data: WorldData): Map<string, string> {
  const out = new Map<string, string>();
  for (const r of sorted(routes(world))) {
    if (r.airlineId !== PLAYER) continue;
    out.set(r.from, "route");
    out.set(r.to, "route");
  }
  for (const lr of sorted(landingRights(world))) if (lr.airlineId === PLAYER) out.set(lr.iata, "leased");
  const owned = countries(world);
  for (const ap of sorted(airportStates(world))) {
    const iso2 = data.byIata.get(ap.iata)?.iso2 ?? "";
    if (ap.active && owned[iso2]?.ownerId === PLAYER) out.set(ap.iata, out.get(ap.iata) ?? "active");
  }
  for (const h of airlines(world)[PLAYER]?.hubs ?? []) out.set(h, "hub");
  return out;
}

interface Live {
  view: View;
  frame: Frame;
  bounds: Bounds;
  world: World | undefined;
  tick: number;
  speed: number;
  updatedAt: number;
  data: WorldData;
}

let colourCache: { at: number; own: string; rival: string } | undefined;

/** Route colours from the theme, read at most once a second (getComputedStyle is slow). */
function colours(c: HTMLCanvasElement): { own: string; rival: string } {
  const now = performance.now();
  if (!colourCache || now - colourCache.at > 1000) {
    const style = getComputedStyle(c);
    colourCache = {
      at: now,
      own: style.getPropertyValue("--route-own").trim() || "#2563eb",
      rival: style.getPropertyValue("--route-rival").trim() || "#9a3412",
    };
  }
  return colourCache;
}

/** Draws routes (lines) and planes in the air (dots) for the current transform. */
function drawRoutesAndPlanes(c: HTMLCanvasElement, l: Live): void {
  const dpr = window.devicePixelRatio || 1;
  const w = c.clientWidth;
  const h = c.clientHeight;
  if (c.width !== Math.round(w * dpr) || c.height !== Math.round(h * dpr)) {
    c.width = Math.round(w * dpr);
    c.height = Math.round(h * dpr);
  }
  const ctx = c.getContext("2d");
  if (!ctx) return;
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.clearRect(0, 0, c.width, c.height);
  const { s, ox, oy } = l.frame;
  const { k, x, y } = l.view;
  // map point p → CSS px: o + s·(p·k + t), then × dpr.
  ctx.setTransform(dpr * s * k, 0, 0, dpr * s * k, dpr * (ox + s * x), dpr * (oy + s * y));
  const px = 1 / (s * k); // one CSS pixel in map units
  const { own, rival } = colours(c);

  const byIata = l.data.byIata;
  for (const r of sorted(routes(l.world))) {
    const a = byIata.get(r.from);
    const b = byIata.get(r.to);
    if (!a || !b) continue;
    ctx.strokeStyle = r.airlineId === PLAYER ? own : rival;
    ctx.lineWidth = (r.airlineId === PLAYER ? 2 : 1.2) * px;
    if (r.airlineId !== PLAYER) ctx.setLineDash([4 * px, 3 * px]); // not by colour alone
    else ctx.setLineDash([]);
    ctx.beginPath();
    ctx.moveTo(a.x, a.y);
    ctx.lineTo(b.x, b.y);
    ctx.stroke();
  }
  ctx.setLineDash([]);
  const now = smoothTick(l.tick, l.speed, l.updatedAt, performance.now());
  for (const p of sorted(planes(l.world))) {
    if (p.state !== "flying" || !p.flightFrom || !p.flightTo || p.departTick === undefined) continue;
    const a = byIata.get(p.flightFrom);
    const b = byIata.get(p.flightTo);
    if (!a || !b) continue;
    const f = progress(p.departTick, p.busyUntil, TURNAROUND, now);
    const px2 = a.x + (b.x - a.x) * f;
    const py2 = a.y + (b.y - a.y) * f;
    ctx.fillStyle = p.airlineId === PLAYER ? own : rival;
    ctx.beginPath();
    ctx.arc(px2, py2, 3.5 * px, 0, Math.PI * 2);
    ctx.fill();
    ctx.strokeStyle = "#fff";
    ctx.lineWidth = px;
    ctx.stroke();
  }
}
