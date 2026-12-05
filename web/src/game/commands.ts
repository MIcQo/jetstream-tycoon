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
  | { type: "configureSeats"; plane: string; biz: number }
  | { type: "designateHub"; airport: string }
  | { type: "removeHub"; airport: string }
  | { type: "overhaulPlane"; plane: string }
  | { type: "buyUsedPlane"; offer: string }
  | { type: "resolveEvent"; pending: string; choice: string }
  | { type: "acceptMission"; mission: string }
  | { type: "takeLoan"; amountCents: number; weeks: number }
  | { type: "repayLoan"; loan: string; amountCents?: number }
  | { type: "answerRestructuring"; accept: boolean }
  | { type: "tutorial"; action: "next" | "skip" | "restart" };

/** Read-only requests answered by sim.wasm (sim/bridge/query.go). */
export type SimQuery =
  | { type: "catalog" }
  | { type: "quote"; command: Command }
  | { type: "routeForecast"; from?: string; to?: string; route?: string; priceCents?: number; priceBizCents?: number }
  | { type: "loanOffer"; amountCents?: number; weeks?: number };

/** What the bank offers the player now (sim/bridge LoanOffer). */
export interface LoanOffer {
  ok: boolean;
  creditScore: number;
  annualRate: number;
  minCents: number;
  maxCents: number;
  minWeeks: number;
  maxWeeks: number;
  instalmentCents: number;
}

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
  events?: EventInfo[];
  /** Milestone IDs in content order. */
  milestones?: string[];
  tutorial?: TutorialStep[];
}

/** A tutorial step (content/tutorial.yaml); without completeWhen it waits for Next. */
export interface TutorialStep {
  id: string;
  highlight?: string;
  completeWhen?: string;
}

/** An event's choices, in order (outcomes stay hidden). */
export interface EventInfo {
  id: string;
  kind: string;
  choices: string[];
}

export interface Quote {
  ok: boolean;
  errorKey?: string;
  cashDeltaCents: number;
}

/** One fare class of a forecast (sim/econ/forecast.go). */
export interface ClassForecast {
  demand: number;
  share: number;
  pax: number;
  seats: number;
  loadFactor: number;
  revenueCents: number;
}

/** A route's next full day at the tried fares. */
export interface Forecast {
  km: number;
  refEcoCents: number;
  refBizCents: number;
  priceEcoCents: number;
  priceBizCents: number;
  eco: ClassForecast;
  biz: ClassForecast;
  flights: number;
  revenueCents: number;
  fuelCents: number;
  feesCents: number;
  upkeepCents: number;
  profitCents: number;
}

/** Another seller on the market: an airline's route or a background carrier. */
export interface Competitor {
  airline?: string;
  carrier?: string;
  priceEcoCents: number;
  priceBizCents: number;
  seatsPerDay: number;
  share: number;
}

export interface MonthOutlook {
  year: number;
  month: number;
  demand: number;
}

export interface RouteForecast {
  ok: boolean;
  km: number;
  refPriceCents: number;
  priceCents: number;
  demandPerDay: number;
  share: number;
  forecast?: Forecast;
  competitors?: Competitor[];
  outlook?: MonthOutlook[];
}

export interface QueryResults {
  catalog: Catalog;
  quote: Quote;
  routeForecast: RouteForecast;
  loanOffer: LoanOffer;
}
