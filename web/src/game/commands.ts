// Simulation commands the UI can issue (sim/command; the wire names never change).
// The acting airline is always the player: the bridge adds it.

export type Command =
  | { type: "setSpeed"; speed: 0 | 1 | 2 | 4 }
  | { type: "buyCountry"; country: string }
  | { type: "activateAirport"; airport: string }
  | { type: "upgradeAirport"; airport: string }
  | { type: "leaseLandingRights"; airport: string }
  | { type: "endLandingRights"; airport: string }
  | { type: "buyPlane"; model: string }
  | { type: "sellPlane"; plane: string }
  | { type: "assignPlane"; plane: string; route: string }
  | { type: "unassignPlane"; plane: string }
  | { type: "openRoute"; from: string; to: string; priceCents?: number; priceBizCents?: number }
  | { type: "closeRoute"; route: string }
  | { type: "setPrice"; route: string; priceCents?: number; priceBizCents?: number }
  | { type: "configureSeats"; plane: string; biz: number };

/** Read-only requests answered by sim.wasm (sim/bridge/query.go). */
export type SimQuery =
  | { type: "catalog" }
  | { type: "quote"; command: Command }
  | { type: "routeForecast"; from: string; to: string; priceCents?: number };

export interface PlaneModel {
  id: string;
  tier: number;
  nameKey: string;
  seatUnits: number;
  rangeKm: number;
  speedKmh: number;
  minRunwayFt: number;
  minAirportLevel: number;
  priceCents: number;
  upkeepDayCents: number;
  burnPerKm: number;
  reliability: number;
  maxAgeDays: number;
}

export interface AirportLevel {
  level: number;
  paxPerDay: number;
  routeSlots: number;
  maxPlaneTier: number;
  upgradeCostCents: number;
  activateCostCents: number;
  upkeepDayCents: number;
  feePerPaxCents: number;
  feePerLandingCents: number;
  leasedDeparturesCap: number;
}

export interface Catalog {
  planes: PlaneModel[];
  airportLevels: AirportLevel[];
}

export interface Quote {
  ok: boolean;
  errorKey?: string;
  cashDeltaCents: number;
}

export interface RouteForecast {
  ok: boolean;
  km: number;
  refPriceCents: number;
  priceCents: number;
  demandPerDay: number;
  share: number;
}

export interface QueryResults {
  catalog: Catalog;
  quote: Quote;
  routeForecast: RouteForecast;
}
