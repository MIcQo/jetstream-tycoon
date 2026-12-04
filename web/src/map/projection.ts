// The Natural Earth I projection into the map's viewBox, identical to
// tools/datagen/projection.go, so airports land on the country outlines.
// (UI code, not simulation: Math is fine here.)

export const MAP_WIDTH = 1000;

function naturalEarth1(lon: number, lat: number): [number, number] {
  const l = (lon * Math.PI) / 180;
  const p = (lat * Math.PI) / 180;
  const p2 = p * p;
  const p4 = p2 * p2;
  const x = l * (0.8707 - 0.131979 * p2 + p4 * (-0.013791 + p4 * (0.003971 * p2 - 0.001529 * p4)));
  const y = p * (1.007226 + p2 * (0.015085 + p4 * (-0.044475 + 0.028874 * p2 - 0.005916 * p4)));
  return [x, y];
}

const xMax = naturalEarth1(180, 0)[0];
const yMax = naturalEarth1(0, 90)[1];
const scale = MAP_WIDTH / (2 * xMax);

/** The map's height in viewBox units (520 for a 1000-wide map). */
export const MAP_HEIGHT = Math.round(2 * yMax * scale);

/** Projects (lon, lat) in degrees to viewBox coordinates (y down). */
export function toView(lon: number, lat: number): [number, number] {
  const [x, y] = naturalEarth1(lon, lat);
  return [MAP_WIDTH / 2 + x * scale, MAP_HEIGHT / 2 - y * scale];
}
