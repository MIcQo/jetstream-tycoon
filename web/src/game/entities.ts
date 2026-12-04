// Typed views of the entities the simulation sends (sim/state, JSON names).
import type { World } from "../world";

export interface Airline {
  id: string;
  name: string;
  color: string;
  controller: string;
  home: string;
  cashCents: number;
  reputation: number;
  status: string;
  hubs: string[] | null;
  today?: Record<string, number>;
  ops?: { flights: number; onTime: number; delayed: number; cancelled: number };
  history?: DaySummary[];
  hubFlows?: HubFlow[];
}

/** Today's connecting passengers between two airports through a hub. */
export interface HubFlow {
  hub: string;
  from: string;
  to: string;
  pax: number;
}

export interface DaySummary {
  day: number;
  flows: Record<string, number>;
  operatingCents: number;
  cashCents: number;
  netWorthCents: number;
}

export interface Country {
  iso2: string;
  ownerId: string;
  purchasedTick: number;
}

export interface AirportState {
  iata: string;
  level: number;
  active?: boolean;
}

export interface LandingRight {
  airlineId: string;
  iata: string;
  yearlyLeaseCents: number;
  expiresTick: number;
  departuresCap: number;
}

export interface Plane {
  id: string;
  airlineId: string;
  modelId: string;
  level: number;
  ageDays: number;
  condition: number;
  seatsEco: number;
  seatsBiz: number;
  routeId?: string;
  state: string;
  busyUntil: number;
  flightFrom?: string;
  flightTo?: string;
  departTick?: number;
  at?: string;
}

export interface RouteDay {
  pax: number;
  paxConn?: number;
  seats: number;
  flights: number;
  revenueCents: number;
}

export interface Route {
  id: string;
  airlineId: string;
  from: string;
  to: string;
  priceEcoCents: number;
  priceBizCents: number;
  planeIds: string[] | null;
  openedTick: number;
  km: number;
  today: RouteDay;
}

export interface WorldMarket {
  fuel: { meanCents: number; factor: number; history: number[] | null };
  usedMarket?: { refreshTick: number; offers: PlaneOffer[] | null };
}

/** A second-hand plane for sale (sim/state.PlaneOffer). */
export interface PlaneOffer {
  id: string;
  modelId: string;
  level: number;
  ageDays: number;
  condition: number;
  priceCents: number;
}

function coll<T>(w: World | undefined, name: string): Record<string, T> {
  return (w?.collections[name] ?? {}) as unknown as Record<string, T>;
}

export const airlines = (w: World | undefined) => coll<Airline>(w, "airlines");
export const countries = (w: World | undefined) => coll<Country>(w, "countries");
export const airportStates = (w: World | undefined) => coll<AirportState>(w, "airports");
export const landingRights = (w: World | undefined) => coll<LandingRight>(w, "landingRights");
export const planes = (w: World | undefined) => coll<Plane>(w, "planes");
export const routes = (w: World | undefined) => coll<Route>(w, "routes");
export const worldMarket = (w: World | undefined) => coll<WorldMarket>(w, "world").world;

export const PLAYER = "P";

/** The player's airline, if the world has arrived. */
export const player = (w: World | undefined): Airline | undefined => airlines(w)[PLAYER];

/** Values of an entity map, sorted by key (stable lists in the UI). */
export function sorted<T>(m: Record<string, T>): T[] {
  return Object.keys(m)
    .sort()
    .map((k) => m[k] as T);
}
