// Static world data for the map, loaded once as separate chunks: country
// outlines (content/world/map) and airports (content/world/airports.json).
import { toView } from "./projection";

export interface MapAirport {
  iata: string;
  iso2: string;
  cityId: string;
  size: "large" | "medium";
  baseLevel: number;
  runwayFt: number;
  /** Position in viewBox units. */
  x: number;
  y: number;
}

export interface WorldData {
  /** ISO2 → SVG path in viewBox units. */
  countries: Record<string, string>;
  airports: MapAirport[];
  byIata: Map<string, MapAirport>;
}

interface RawAirport {
  iata: string;
  iso2: string;
  cityId: string;
  lat: number;
  lon: number;
  size: "large" | "medium";
  baseLevel: number;
  runwayFt: number;
}

let cache: Promise<WorldData> | undefined;

/** Loads the map outlines and airports (once). */
export function loadWorldData(): Promise<WorldData> {
  cache ??= Promise.all([
    import("../../../content/world/map/world-110m.json"),
    import("../../../content/world/airports.json"),
  ]).then(([map, ap]) => {
    const raw = ap.default as RawAirport[];
    const airports = raw.map((a) => {
      const [x, y] = toView(a.lon, a.lat);
      return { iata: a.iata, iso2: a.iso2, cityId: a.cityId, size: a.size, baseLevel: a.baseLevel, runwayFt: a.runwayFt, x, y };
    });
    return {
      countries: map.default.countries as Record<string, string>,
      airports,
      byIata: new Map(airports.map((a) => [a.iata, a])),
    };
  });
  return cache;
}
