/*
 * Copyright 2026 Han Li and contributors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// The work of the locks, which goes round for as long as the task runs, and claims nothing of how far it has come
// (mygo/ui/picture/locks_cycle.go). A boat goes from the upper basin to the lower one in hops, one for each body of water that it
// enters: it waits at a gate while the chamber after it fills (the first fifth of a hop), the gate is lowered (to the middle), the boat
// glides over it, the gate rises, and the chamber, with the boat in it, drains to the level of the next (the last fifth). The lap is one
// hop for each chamber and one for the lower basin, and one before them in which the boat sails in; the two boats are half a lap apart,
// so that no chamber is asked for by both. All of it is a function of the phase of the clock, and the picture shows it by as much as
// the task runs (LockState, LK.run): the others show where the boats lie.
//
// POSES, how many boats are drawn at most (the desktop's lockPoses: the two at work, the two that lie in each basin, and the one that
// is stuck), is a constant of locks-scene.ts, where BOATS is: it is read only as `place` runs, and not as this module is loaded.

import type { Color } from "./color";
import { BOATS, GATES, HOP, LK, MAX_N, POSES, smooth, START, type LockScene } from "./locks-scene";
import { SPRINGS } from "./spring";

/** Where a boat is in the cycle. */
export interface LockFlight {
  /** The middle of the boat, how far it is from the first body of water that it is between to the second, and how opaque it is. */
  x: number;
  t: number;
  alpha: number;
  /** How fast it goes, from 0 to 1. */
  wake: number;
  /** The bodies of water that it is between: a and b. */
  a: number;
  b: number;
}

/** The cycle at a moment: how full each chamber is, how far each gate is lowered and where the boats are. */
export interface LockCycle {
  /** MAX_N + 1 entries (from 1), GATES entries and BOATS entries: those of newCycle. */
  fill: number[];
  open: number[];
  boat: LockFlight[];
}

/** A cycle with nothing in it, as the desktop's zero `lockCycle` is: no chamber is full, no gate is lowered, no boat has gone anywhere. */
export function newCycle(): LockCycle {
  return {
    fill: Array.from({ length: MAX_N + 1 }, () => 0),
    open: Array.from({ length: GATES }, () => 0),
    boat: Array.from({ length: BOATS }, () => ({ x: 0, t: 0, alpha: 0, wake: 0, a: 0, b: 0 })),
  };
}

/** Eases from 0 to 1 as u goes from a to b. */
export function lockStep(u: number, a: number, b: number): number {
  return smooth((u - a) / (b - a));
}

/** Works out the cycle at the phase of the clock, in the cycle that the scene holds. */
export function cycle(l: LockScene, phase: number): void {
  const g = l.g;
  const c = l.cyc;
  // The cycle is made anew in each frame (the desktop's `*c = lockCycle{}`).
  c.fill.fill(0);
  c.open.fill(0);
  for (const flight of c.boat) {
    flight.x = 0;
    flight.t = 0;
    flight.alpha = 0;
    flight.wake = 0;
    flight.a = 0;
    flight.b = 0;
  }
  const laps = g.n + 2;
  const away = g.r.x + g.r.w - g.spot[g.n + 1] + g.boat * 0.4;
  for (let b = 0; b < BOATS; b++) {
    const pos = (phase / HOP + START + (b * laps) / 2) % laps;
    const h = Math.trunc(pos);
    const u = pos - h;
    const fl = c.boat[b];
    if (h === 0) {
      // The boat sails in from the side and comes to the first gate.
      const start = g.r.x + g.boat * 0.1;
      fl.x = start + (g.spot[0] - start) * smooth(u);
      fl.alpha = lockStep(u, 0, 0.45);
      fl.wake = Math.sin(Math.PI * smooth(u));
      continue;
    }
    if (h <= g.n) {
      c.fill[h] = Math.max(c.fill[h], lockStep(u, 0, 0.22) * (1 - lockStep(u, 0.8, 1)));
    }
    c.open[h - 1] = Math.max(c.open[h - 1], lockStep(u, 0.22, 0.36) * (1 - lockStep(u, 0.7, 0.8)));
    const glide = lockStep(u, 0.36, 0.7);
    fl.a = h - 1;
    fl.b = h;
    fl.t = glide;
    fl.x = g.spot[h - 1] + (g.spot[h] - g.spot[h - 1]) * glide;
    fl.alpha = 1;
    fl.wake = Math.sin(Math.PI * glide);
    if (h === g.n + 1 && u > 0.8) {
      // Out of the last gate the boat sails on, out of the picture.
      const leave = lockStep(u, 0.8, 1);
      fl.x += away * leave;
      fl.alpha = 1 - lockStep(u, 0.82, 0.98);
      fl.wake = Math.sin(Math.PI * leave);
    }
  }
}

/** Where a boat is, and how it lies. */
export interface LockPose {
  /** The middle of the boat and the water under it, in dp of the picture; which of the boats it is and the body of water that it floats in. */
  x: number;
  surface: number;
  b: number;
  body: number;
  /** How opaque it is, how far its bow is over its stern, in dp at its ends, and how fast it goes, from 0 to 1. */
  alpha: number;
  tilt: number;
  wake: number;
  /** It lies at a mooring, which holds it by a rope, and the gate in front of it jammed. */
  moored: boolean;
  stuck: boolean;
}

/** A boat that is nowhere and does not show: one of the POSES that the scene holds, which `place` fills in. */
export function newPose(): LockPose {
  return { x: 0, surface: 0, b: 0, body: 0, alpha: 0, tilt: 0, wake: 0, moored: false, stuck: false };
}

/** Adds a boat to those that are drawn, if it shows. What `p` leaves out is nothing: 0, and not moored or stuck. */
export function place(l: LockScene, p: Partial<LockPose>): void {
  if ((p.alpha ?? 0) < 0.02 || l.boats >= POSES) {
    return;
  }
  const at = l.poses[l.boats];
  at.x = p.x ?? 0;
  at.surface = p.surface ?? 0;
  at.b = p.b ?? 0;
  at.body = p.body ?? 0;
  at.alpha = p.alpha ?? 0;
  at.tilt = p.tilt ?? 0;
  at.wake = p.wake ?? 0;
  at.moored = p.moored ?? false;
  at.stuck = p.stuck ?? false;
  l.boats++;
}

/**
 * Works out the boats that are drawn: the two at work as far as the task runs, and where it does not, the boats at the place that the
 * story says (the upper basin; stuck in the chamber before the gate that jammed; the lower basin). Where the story changes the boats
 * are in both for a moment, one fading as the other comes.
 */
export function fleet(l: LockScene): void {
  const { g, st } = l;
  l.boats = 0;
  for (let b = 0; b < BOATS; b++) {
    const fl = l.cyc.boat[b];
    const surface = l.surf[fl.a] + (l.surf[fl.b] - l.surf[fl.a]) * fl.t;
    let body = fl.a;
    if (fl.t > 0.5) {
      body = fl.b;
    }
    place(l, { x: fl.x, surface, b, body, alpha: l.run * fl.alpha, wake: fl.wake });
  }
  const rest = 1 - l.run;
  const home = rest * (1 - l.done);
  place(l, { x: g.homeB, surface: l.surf[0], b: 1, body: 0, alpha: home, moored: true });
  place(l, { x: g.spot[0], surface: l.surf[0], b: 0, body: 0, alpha: home * (1 - l.fail), moored: true });
  place(l, { x: g.spot[g.jam], surface: l.surf[g.jam], b: 0, body: g.jam, alpha: rest * l.fail * (1 - l.done), stuck: true });
  place(l, { x: g.dockB, surface: l.surf[g.n + 1], b: 1, body: g.n + 1, alpha: rest * l.done, moored: true });
  place(l, { x: g.spot[g.n + 1], surface: l.surf[g.n + 1], b: 0, body: g.n + 1, alpha: rest * l.done, moored: true });
  // Each boat leans to the pointer, dips where a press lands and swings its rope, on springs of its own, as the boat that shows
  // most of it does.
  for (let b = 0; b < BOATS; b++) {
    let x = 0;
    let most = 0;
    for (let i = 0; i < l.boats; i++) {
      const p = l.poses[i];
      if (p.b === b && p.alpha > most) {
        x = p.x;
        most = p.alpha;
      }
    }
    let heel = 0;
    if (most > 0 && l.look.known && Math.abs(l.look.x - x) < 170) {
      heel = Math.min(Math.max((l.look.x - x) / 170, -1), 1) * 3;
    }
    heel = st.ease(LK.heel + b, heel, SPRINGS.defaultSpatial);
    const lift = st.ease(LK.lift + b, 0, SPRINGS.fastSpatial);
    st.ease(LK.sag + b, 0, SPRINGS.defaultSpatial);
    for (let i = 0; i < l.boats; i++) {
      const p = l.poses[i];
      if (p.b !== b) {
        continue;
      }
      p.tilt = heel + l.sway(1.4, 0.31 + 0.06 * b, 2.1 + b);
      p.surface += lift;
      if (p.stuck) {
        p.tilt = 5 * l.fail + l.sway(0.8, 0.4, 0.3);
      }
    }
  }
}

/** The colour of the hull of boat b. */
export function boatColour(l: LockScene, b: number): Color {
  if (b === 0) {
    return l.c.hullA;
  }
  return l.c.hullB;
}
