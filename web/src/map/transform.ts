// Pan and zoom of the map, in viewBox units: a point p on the map is drawn at
// p · k + (x, y). The visible part of the viewBox can be larger or smaller than
// the map (the SVG covers its element, cropping the longer side), so limits are
// given as the visible rectangle. Pure functions, so they are easy to test.
import { MAP_HEIGHT, MAP_WIDTH } from "./projection";

export interface View {
  k: number;
  x: number;
  y: number;
}

/** The visible rectangle, in viewBox units. */
export interface Bounds {
  x0: number;
  y0: number;
  x1: number;
  y1: number;
}

export const MIN_ZOOM = 1;
export const MAX_ZOOM = 40;
export const IDENTITY: View = { k: 1, x: 0, y: 0 };
export const FULL: Bounds = { x0: 0, y0: 0, x1: MAP_WIDTH, y1: MAP_HEIGHT };

function clampAxis(t: number, size: number, lo: number, hi: number): number {
  // The map spans [t, t + size]; keep the visible [lo, hi] covered, or centre
  // the map when it is smaller than the visible span.
  if (size <= hi - lo) return lo + (hi - lo - size) / 2;
  return Math.min(lo, Math.max(hi - size, t));
}

/** Keeps the zoom in range and the visible area covered by the map. */
export function clamp(v: View, b: Bounds = FULL): View {
  const k = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, v.k));
  return { k, x: clampAxis(v.x, MAP_WIDTH * k, b.x0, b.x1), y: clampAxis(v.y, MAP_HEIGHT * k, b.y0, b.y1) };
}

/** Zooms by factor around a point (viewBox units), keeping that point still. */
export function zoomAt(v: View, factor: number, px: number, py: number, b: Bounds = FULL): View {
  const k = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, v.k * factor));
  const f = k / v.k;
  return clamp({ k, x: px - (px - v.x) * f, y: py - (py - v.y) * f }, b);
}

/** Moves the map by (dx, dy) viewBox units. */
export function pan(v: View, dx: number, dy: number, b: Bounds = FULL): View {
  return clamp({ k: v.k, x: v.x + dx, y: v.y + dy }, b);
}

/** The map point under a frame point. */
export function toMap(v: View, px: number, py: number): [number, number] {
  return [(px - v.x) / v.k, (py - v.y) / v.k];
}

/**
 * Centres the view on a map point at a zoom level. The target is the middle of
 * the visible rectangle above `bottomInset` (the share hidden by a bottom sheet).
 */
export function centreOn(mx: number, my: number, k: number, b: Bounds = FULL, bottomInset = 0): View {
  const cx = (b.x0 + b.x1) / 2;
  const cy = b.y0 + ((b.y1 - b.y0) * (1 - bottomInset)) / 2;
  return clamp({ k, x: cx - mx * k, y: cy - my * k }, b);
}
