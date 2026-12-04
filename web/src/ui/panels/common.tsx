import type { ComponentChildren } from "preact";

import { airportStates, countries, landingRights, PLAYER } from "../../game/entities";
import type { MapAirport } from "../../map/worlddata";
import type { World } from "../../world";

export function Section({ title, children }: { title: string; children: ComponentChildren }) {
  return (
    <section class="section">
      <h3>{title}</h3>
      {children}
    </section>
  );
}

export function Facts({ rows }: { rows: [string, ComponentChildren][] }) {
  return (
    <dl class="facts">
      {rows.map(([k, v]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  );
}

/** An airport's level now: its state level, or its real-world base level. */
export function airportLevel(world: World | undefined, a: MapAirport): number {
  const st = airportStates(world)[a.iata];
  return st && st.level > 0 ? st.level : a.baseLevel;
}

export type Access = "owned" | "closed" | "leased" | "none";

/** How the player may use an airport (as econ.HasAccess, plus "closed": owned, not opened). */
export function access(world: World | undefined, a: MapAirport, tick: number): Access {
  if (countries(world)[a.iso2]?.ownerId === PLAYER) return airportStates(world)[a.iata]?.active ? "owned" : "closed";
  const lr = landingRights(world)[`${PLAYER}:${a.iata}`];
  return lr && tick < lr.expiresTick ? "leased" : "none";
}
