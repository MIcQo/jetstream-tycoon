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
  creditScore?: number;
  restructuringsLeft?: number;
  restructureTick?: number;
  negativeDays?: number;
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

/** An event or investment waiting for a choice, or for its outcome (sim/state.PendingEvent). */
export interface PendingEvent {
  id: string;
  eventId: string;
  airline: string;
  params?: Record<string, string>;
  expiresTick: number;
  chosen?: string;
  revealTick?: number;
}

/** A mission on the board (offered) or accepted (active). */
export interface Mission {
  id: string;
  templateId: string;
  params: Record<string, string> | null;
  deadlineTick: number;
  expiresTick?: number;
  status: "offered" | "active";
}

/** A loan (sim/state.Loan). */
export interface Loan {
  id: string;
  airlineId: string;
  principalCents: number;
  balanceCents: number;
  annualRate: number;
  weeksLeft: number;
  instalmentCents: number;
  missedPayments: number;
  nextDueTick: number;
}

/** A news feed item: an i18n key with raw params. */
export interface NewsItem {
  tick: number;
  airline?: string;
  key: string;
  params?: Record<string, string>;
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
export const pending = (w: World | undefined) => coll<PendingEvent>(w, "pending");
export const missions = (w: World | undefined) => coll<Mission>(w, "missions");
export const loans = (w: World | undefined) => coll<Loan>(w, "loans");
/** Reached milestones: ID → the tick it was reached. */
export const milestonesReached = (w: World | undefined) => coll<{ tick: number }>(w, "milestones");
/** The player's tutorial progress (sim/state.Tutorial). */
export interface TutorialState {
  active?: boolean;
  step: number;
  skipped?: boolean;
  doneTick?: number;
}
export const tutorialState = (w: World | undefined): TutorialState | undefined => coll<TutorialState>(w, "tutorial").tutorial;
export const news = (w: World | undefined): NewsItem[] => coll<{ items: NewsItem[] | null }>(w, "news").news?.items ?? [];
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
