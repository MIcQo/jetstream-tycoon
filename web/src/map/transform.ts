// Pan and zoom of the map, in viewBox units: a point p on the map is drawn at
// p · k + (x, y). Pure functions, so they are easy to test.
import { MAP_HEIGHT, MAP_WIDTH } from "./projection";

export interface View {
  k: number;
  x: number;
  y: number;
}

export const MIN_ZOOM = 1;
export const MAX_ZOOM = 40;
export const IDENTITY: View = { k: 1, x: 0, y: 0 };

/** Keeps the zoom in range and the map covering the frame (no empty edges). */
export function clamp(v: View): View {
  const k = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, v.k));
  const minX = MAP_WIDTH - MAP_WIDTH * k;
  const minY = MAP_HEIGHT - MAP_HEIGHT * k;
  return { k, x: Math.min(0, Math.max(minX, v.x)), y: Math.min(0, Math.max(minY, v.y)) };
}

/** Zooms by factor around a point (viewBox units), keeping that point still. */
export function zoomAt(v: View, factor: number, px: number, py: number): View {
  const k = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, v.k * factor));
  const f = k / v.k;
  return clamp({ k, x: px - (px - v.x) * f, y: py - (py - v.y) * f });
}

/** Moves the map by (dx, dy) viewBox units. */
export function pan(v: View, dx: number, dy: number): View {
  return clamp({ k: v.k, x: v.x + dx, y: v.y + dy });
}

/** The map point under a frame point. */
export function toMap(v: View, px: number, py: number): [number, number] {
  return [(px - v.x) / v.k, (py - v.y) / v.k];
}

/** Centres the view on a map point at a zoom level. */
export function centreOn(mx: number, my: number, k: number): View {
  return clamp({ k, x: MAP_WIDTH / 2 - mx * k, y: MAP_HEIGHT / 2 - my * k });
}
