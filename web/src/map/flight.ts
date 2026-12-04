import { MS_PER_TICK_AT_1X } from "../worker/clock";

/**
 * The fractional tick "now", between two updates from the Worker: the last
 * view's tick plus the real time since it arrived, at the game speed. It never
 * runs more than one pulse's worth ahead, so a stalled Worker freezes planes
 * instead of letting them fly off.
 */
export function smoothTick(tick: number, speed: number, updatedAt: number, now: number): number {
  if (speed === 0) return tick;
  const ahead = ((now - updatedAt) * speed) / MS_PER_TICK_AT_1X;
  return tick + Math.max(0, Math.min(ahead, 1));
}

/**
 * How far along its leg a plane is, from 0 at departure to 1 on arrival. The
 * leg ends at busyUntil − turnaround (the plane waits on the ground after).
 */
export function progress(departTick: number, busyUntil: number, turnaround: number, now: number): number {
  const arrive = busyUntil - turnaround;
  if (arrive <= departTick) return 1;
  return Math.max(0, Math.min(1, (now - departTick) / (arrive - departTick)));
}
