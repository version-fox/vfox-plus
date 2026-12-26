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

// The sky of the orbit (mygo/ui/picture/orbit_sky.go, whose numbers these are: orbit-sky.test.ts and orbit_golden_test.go hold the two to
// the same ones): the numbers of what it draws that do not depend on the painter. What an orbit remembers between its frames is in
// orbit-state.ts.
//
// Whatever moves by itself moves by the energy and the phase of the clock of the picture: by as far as the energy lets it, so that the
// picture at rest is exactly the picture that was composed, whatever touched it before. What answers a touch or an event has a spring of
// its own (the pointer's mass, the journey of the bead of the task, the moons), which settles on the place that the state of the task
// gives it, so that the picture at rest depends on what became of the task and on nothing else. All lengths are in pixels for a ring of
// radius 108, which the unit of the ring scales to the ring that is drawn.

import { seeded } from "./activity-model";
import type { Point } from "./camera";
import type { Color } from "./color";
import { position } from "./motion";
import { SPRINGS, step, type Spring } from "./spring";

/**
 * The stars come in three depths, the nearest of which are the largest, the brightest and the most moved by the pointer and by the time.
 * For each depth: how many there are, how large they are and how much more, how bright, how far, in pixels, a pointer a ring's radius
 * from the middle moves them, how far they drift, and how much of their light they lose as they twinkle.
 */
export const DEPTHS = [
  { count: 24, size: 1.5, spread: 0.6, alpha: 0.42, parallax: 3, drift: 1.2, twinkle: 0.55 },
  { count: 14, size: 2.1, spread: 0.7, alpha: 0.58, parallax: 7, drift: 2.6, twinkle: 0.45 },
  { count: 8, size: 3.0, spread: 1.0, alpha: 0.85, parallax: 14, drift: 4.2, twinkle: 0.35 },
] as const;

/** A star: where it is, from 0 to 1 across the picture and over its sky, how large, how far on in its twinkle, its depth and its tone. */
export interface Star {
  x: number;
  y: number;
  size: number;
  phase: number;
  depth: number;
  tone: number;
}

/** The seeds of the generators that place the stars and the dust: the same everywhere (seeded). */
export const STAR_SEED = 2718;
export const DUST_SEED = 3141;

/**
 * The kinds of detail of the orbit, each of which moves by a phase of its own, in the order of the desktop's (orbitKind): the lights
 * behind the orbit and the light of the pointer on the ground, the clouds that spread the sky across the picture, the stars at three
 * depths and the crosses that the nearest flare with, the rings of dust, the beaded rings of the sky and the moons that go round them,
 * the other versions that are beads of the ring, the dotted track of the tasks that wait and those that go round on it, the older tasks
 * that ended, the bead that the task is about (its pulse, its orbit and its wake), the scope in the sky, the flare of the version that
 * comes in, the bloom of the whole sky and the shock of a press, the light round the middle and the highlight of its shape, the rays of
 * the sun, and the beads round the shape that waits where nothing is in use.
 */
export const KINDS = [
  "nebula",
  "pointer",
  "clouds",
  "stars",
  "glints",
  "dust",
  "rings",
  "moons",
  "beads",
  "track",
  "satellites",
  "echoes",
  "traveller",
  "scope",
  "flare",
  "bloom",
  "halo",
  "corona",
  "seed",
] as const;
export type Kind = (typeof KINDS)[number];

const BITS = Object.fromEntries(KINDS.map((kind, i) => [kind, 1 << i])) as Record<Kind, number>;

/** The kinds of detail that the orbit leaves out, as bits: none, but in a test. */
let off = 0;

/** Has the orbit leave out the kind of detail `kind`, or none again without one: for a test, which sees what each adds. */
export function leaveOut(kind?: Kind): void {
  off = kind === undefined ? 0 : BITS[kind];
}

/** Whether the orbit draws the kind of detail `kind`. */
export function drawn(kind: Kind): boolean {
  return (off & BITS[kind]) === 0;
}

let stars: Star[] | null = null;

/** The stars of the orbit, which are the same in every picture of every size. */
export function skyStars(): readonly Star[] {
  if (stars) return stars;
  const random = seeded(STAR_SEED);
  const made: Star[] = [];
  DEPTHS.forEach((kind, depth) => {
    for (let i = 0; i < kind.count; i++) {
      // The order of the draws is that of the desktop's literal.
      const x = random();
      const y = random();
      const size = kind.size + random() * kind.spread;
      const phase = random() * 2 * Math.PI;
      const tone = Math.trunc(random() * 3);
      made.push({ x, y, size, phase, depth, tone });
    }
  });
  stars = made;
  return made;
}

/**
 * The rings of dust around the middle of the orbit: how far across and how far up their ellipses reach, as shares of the radius of the
 * ring, how many specks they hold, how far, in radians, they sway, and how much each tilts.
 */
export const DUST_RINGS = [
  { rx: 1.32, ry: 0.28, count: 44, sway: 0.05, tilt: -0.1 },
  { rx: 2.45, ry: 0.52, count: 30, sway: 0.035, tilt: 0.07 },
  { rx: 0.78, ry: 0.15, count: 46, sway: 0.03, tilt: -0.05 },
] as const;

/** A speck of dust: where it is round its ring, how large, how far on in its shimmer, and its tone. */
export interface Speck {
  angle: number;
  size: number;
  phase: number;
  tone: number;
}

let specks: Speck[][] | null = null;

/** The specks of each ring of dust. */
export function dust(): readonly (readonly Speck[])[] {
  if (specks) return specks;
  const random = seeded(DUST_SEED);
  const made: Speck[][] = DUST_RINGS.map(() => []);
  DUST_RINGS.forEach((kind, ring) => {
    for (let j = 0; j < kind.count; j++) {
      const angle = ((j + (random() - 0.5) * 0.8) / kind.count) * 2 * Math.PI;
      const size = 1.1 + random() * 1.2;
      const phase = random() * 2 * Math.PI;
      const tone = Math.trunc(random() * 3);
      made[ring].push({ angle, size, phase, tone });
    }
  });
  specks = made;
  return made;
}

/**
 * A cloud of light of the sky: where its middle is across the picture (from 0 to 1) and up from the middle of the ring (in radii of it),
 * how far its light reaches (px), how strong it is at its middle, how fast it drifts and how far on in its drift it is, which light it
 * is (0 the primary's, 1 the tertiary's, 2 the secondary's) and in which plane (0 behind the ring, 1 the foreground nebula, in front of
 * it, which the pointer moves more).
 */
export interface Cloud {
  x: number;
  up: number;
  reach: number;
  alpha: number;
  rate: number;
  phase: number;
  tone: number;
  plane: number;
}

const cloud = (x: number, up: number, reach: number, alpha: number, rate: number, phase: number, tone: number, plane: number): Cloud => ({
  x,
  up,
  reach,
  alpha,
  rate,
  phase,
  tone,
  plane,
});

/** The clouds spread the sky across the picture, whatever its width: the sides of a wide picture are sky, too. */
export const CLOUDS: readonly Cloud[] = [
  cloud(0.07, 0.2, 78, 0.3, 0.21, 0.4, 1, 0),
  cloud(0.19, -0.34, 66, 0.24, 0.17, 2.1, 0, 0),
  cloud(0.31, 0.38, 58, 0.2, 0.25, 4.0, 2, 0),
  cloud(0.69, -0.36, 60, 0.2, 0.23, 1.3, 2, 0),
  cloud(0.81, 0.32, 70, 0.26, 0.19, 5.2, 0, 0),
  cloud(0.93, -0.22, 80, 0.3, 0.15, 3.3, 1, 0),
  cloud(0.03, -0.05, 96, 0.13, 0.12, 0.9, 0, 1),
  cloud(0.5, -0.46, 110, 0.07, 0.1, 3.9, 2, 1),
  cloud(0.97, 0.12, 96, 0.13, 0.13, 2.7, 1, 1),
];

/**
 * The rings of the sky: beaded ellipses round the middle, which spread with the picture. How far across each reaches as a share of the
 * half of the picture, and, at the least, in radii of the ring; how flat it is, how much it tilts, and how many beads it has.
 */
export const SKY_RINGS = [
  { share: 0.42, floor: 1.75, flat: 0.2, tilt: 0.05, beads: 56 },
  { share: 0.62, floor: 2.15, flat: 0.19, tilt: -0.04, beads: 80 },
  { share: 0.82, floor: 2.55, flat: 0.18, tilt: 0.03, beads: 104 },
] as const;

/**
 * A mover of the sky: the ring that it goes round, where it rests on it (radians round the ellipse, 0 at its right end and positive
 * towards the front), how large it is (px), how fast and how far it drifts along its ring while the picture is awake (radians a
 * second, radians), how far on in its drift it is, its shape of the library and its tone.
 */
export interface Moon {
  ring: number;
  angle: number;
  size: number;
  rate: number;
  reach: number;
  phase: number;
  shape: number;
  tone: number;
}

/** The movers that make the picture at rest more than a ring: they go round their rings while the picture is awake. */
export const MOONS: readonly Moon[] = [
  { ring: 0, angle: 0.9, size: 12, rate: 0.55, reach: 0.34, phase: 0.5, shape: 0, tone: 0 },
  { ring: 1, angle: -2.55, size: 14, rate: 0.42, reach: 0.4, phase: 2.2, shape: 1, tone: 1 },
  { ring: 2, angle: 2.5, size: 11, rate: 0.33, reach: 0.3, phase: 4.1, shape: 2, tone: 2 },
];

/** The speed, in radians a second, that a use that came in throws each moon along its ring with: the one way and the other. */
export const KICK = [9, -11, 8] as const;

/** Where the tasks of the family that ended before the one that is shown rest: on which ring, and at which angle. */
export const ECHO_SLOTS = [
  { ring: 1, angle: 0.35 },
  { ring: 1, angle: 2.85 },
  { ring: 1, angle: -0.6 },
] as const;

/** The shapes of the moons, of the library of the avatars (SHAPE.cookie9, SHAPE.clover4, and the pentagon, which is the seventh). */
export const MOON_SHAPES = [0, 1, 6] as const;

/**
 * One of the other versions, a bead on the ring that carries nothing: where it rests (radians round the ring), how large it is (px), and
 * how fast it goes round the small ellipse that it sways on, how far along the ring and across it (px), how far on it is, and its tone.
 */
export interface RingBead {
  angle: number;
  size: number;
  rate: number;
  reach: number;
  phase: number;
  tone: number;
}

const bead = (angle: number, size: number, rate: number, reach: number, phase: number, tone: number): RingBead => ({ angle, size, rate, reach, phase, tone });

/** The beads of the ring; none rests where the bead of the task or the seat waits (PORT, SEAT). */
export const RING_BEADS: readonly RingBead[] = [
  bead(-3.05, 8, 1.15, 5, 0.2, 0),
  bead(-1.95, 12, 1.55, 4, 1.4, 1),
  bead(-1.45, 7, 1.9, 5, 2.6, 2),
  bead(-0.95, 14, 1.3, 4.5, 3.1, 0),
  bead(-0.35, 8.5, 1.7, 5.5, 4.4, 1),
  bead(0.2, 11, 1.25, 4, 5.3, 2),
  bead(1.3, 7, 1.8, 5, 0.9, 1),
  bead(1.75, 13, 1.35, 4, 2.0, 0),
  bead(2.35, 8, 1.6, 5, 3.6, 2),
  bead(2.8, 10, 1.45, 4.5, 4.9, 1),
];

/** The places of the story on the ring: where the bead of the task waits, which the middle seat trades with on the opposite side. */
export const PORT = -2.35;
export const SEAT = PORT + Math.PI;

/** How far, in radians, a bead of the ring swings along the ring, and how much shorter the ellipse that it goes round is across it than along it. */
export const SWING = 0.06;
export const ACROSS = 0.55;

/**
 * How far bead `i` is from its place on the ring at the phase `ph` of a clock whose energy is `e`: along the ring and across it,
 * outwards, in px, and how far it swung round the middle, in radians. At energy 0 it is where it rests.
 */
export function beadSway(i: number, e: number, ph: number): { along: number; across: number; swing: number } {
  const b = RING_BEADS[i];
  const a = b.rate * ph + b.phase;
  return {
    along: e * b.reach * Math.cos(a),
    across: e * b.reach * ACROSS * Math.sin(a),
    swing: e * SWING * Math.sin(0.37 * a + b.phase),
  };
}

/**
 * Where a thing of the ring is at the phase `ph`, when it rests at the angle `m` of the ring of radius `radius` around `c`, and sways by
 * `along`, `across` and `swing` (beadSway): its place on the ring, moved by its sway.
 */
export function spot(c: Point, radius: number, m: number, along: number, across: number, swing: number): Point {
  const u = radius / 108;
  const sin = Math.sin(m + swing);
  const cos = Math.cos(m + swing);
  const r = radius + across * u;
  return { x: c.x + r * cos - along * u * sin, y: c.y + r * sin + along * u * cos };
}

/** How much the light of the middle of the orbit has swelled at the phase `ph`, from 0 to 1: a slow wave. */
export function swell(ph: number): number {
  return 0.5 + 0.5 * Math.sin(ph * 1.75);
}

/**
 * Whether a scheme is a dark one, by how light the ground of the pictures is: the stars of a dark sky are light, and those of a light one
 * are of the colours of the scheme.
 */
export function isDark(ground: Color): boolean {
  return 0.299 * ground.r + 0.587 * ground.g + 0.114 * ground.b < 128;
}

/**
 * How far, towards (qx, qy), a mass there draws what is at (x, y): `strength` of the way to it at its nearest, less as the distance
 * grows (a bell of the width `sigma`), and none where `weight` is 0.
 */
export function pull(x: number, y: number, qx: number, qy: number, weight: number, strength: number, sigma: number): Point {
  if (weight <= 0) return { x: 0, y: 0 };
  const vx = qx - x;
  const vy = qy - y;
  const k = strength * weight * Math.exp(-(vx * vx + vy * vy) / (2 * sigma * sigma));
  return { x: vx * k, y: vy * k };
}

/**
 * The point at the angle `a` of the ellipse of radii `rx` and `ry` around `c`, tilted by the angle whose sine and cosine are `tiltSin`
 * and `tiltCos`, and how far to the front it is (the sine of `a`: the half under the middle is the front).
 */
export function ellipse(c: Point, rx: number, ry: number, a: number, tiltSin: number, tiltCos: number): { x: number; y: number; depth: number } {
  const sin = Math.sin(a);
  const cos = Math.cos(a);
  const px = rx * cos;
  const py = ry * sin;
  return { x: c.x + px * tiltCos - py * tiltSin, y: c.y + px * tiltSin + py * tiltCos, depth: sin };
}

/**
 * The point at `t` of the arc from `a` to `b` that bulges to one side by `bulge` of the length of its chord (to the left of the way as
 * the eye sees it, with y downwards, for a positive bulge): a curve of the second degree, which at 0 is `a` and at 1 is `b`, and goes on
 * past them as `t` does, as a spring that overshoots makes it. It is how the bead of the task and the seat trade places.
 */
export function arc(a: Point, b: Point, bulge: number, t: number): Point {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  const cx = a.x + dx / 2 + dy * bulge;
  const cy = a.y + dy / 2 - dx * bulge;
  const u = 1 - t;
  return { x: u * u * a.x + 2 * u * t * cx + t * t * b.x, y: u * u * a.y + 2 * u * t * cy + t * t * b.y };
}

/**
 * The times of what happens once, in seconds after the task ended: the bead that crosses reaches the middle when its spring first does
 * (LOCK), the sky blooms for BLOOM_LEN of it, and a flare, a scope that spreads and the pieces of the burst go on from there.
 */
export const LOCK = 0.3;
export const BLOOM_LEN = 0.55;
export const FLARE_LEN = 0.5;
export const BURST_LEN = 1.1;
export const SHAKE_LEN = 0.6;

/** How long after the lock the bloom holds before it falls away. */
export const BLOOM_FALL = 0.26;

/**
 * How much the sky has bloomed `t` seconds after the version came in, from 0 to 1 and back to 0: its light rises on the default effects
 * spring, holds a moment, and falls on the slow one, which is a bloom of about four tenths of a second above a twentieth of its light,
 * on a spring of its own, whatever the sky is made of.
 */
export function bloomAt(t: number): number {
  t -= LOCK;
  if (t <= 0 || t >= BLOOM_LEN) return 0;
  return position(SPRINGS.defaultEffects, t) * (1 - position(SPRINGS.slowEffects, Math.max(t - BLOOM_FALL, 0)));
}

/** How bright the flare of the lock-in is `t` seconds after the version came in, from 0 to 1: a sudden light that falls away on the slow effects spring. */
export function flareAt(t: number): number {
  t -= LOCK;
  if (t <= 0 || t >= FLARE_LEN) return 0;
  return position(SPRINGS.fastEffects, t * 1.6) * (1 - position(SPRINGS.slowEffects, t));
}

/** How far the scope has spread `t` seconds after the version came in, from 0 at the middle to 1 where it rests, on the slow spatial spring. */
export function spreadAt(t: number): number {
  t -= LOCK;
  if (t <= 0) return 0;
  return position(SPRINGS.slowSpatial, t);
}

/**
 * The springs of the orbit, all of the motion scheme of the toolkit (SPRINGS): the pointer's mass follows the pointer a little late and
 * past it, and how near it is rises and falls with the pointer's coming and going; the bead of the task crosses and the scope follows
 * it, the bead gathers itself while the task runs, the moons are drawn by the pointer and sent off by a version that comes in, a shock
 * spreads and settles, and a press makes the middle of the orbit swell and settle.
 */
export const FOLLOW: Spring = SPRINGS.slowSpatial;
export const NEAR: Spring = SPRINGS.defaultSpatial;
export const SHOCK: Spring = SPRINGS.slowSpatial;
export const POP: Spring = SPRINGS.fastSpatial;
export const CROSS: Spring = SPRINGS.slowSpatial;
export const REACH: Spring = SPRINGS.slowSpatial;
export const GATHER: Spring = SPRINGS.defaultSpatial;
export const MOON_SPRING: Spring = SPRINGS.slowSpatial;
export const HOME: Spring = SPRINGS.defaultSpatial;

/**
 * How long a shock spreads before it is gone, how much slower its spring goes than the scheme's (a shock is a slow event: it spreads for
 * most of the time that it lives), and how long the middle swells at a press: in milliseconds, but for the pace.
 */
export const SHOCK_TIME = 900;
export const SHOCK_PACE = 0.6;
export const POP_TIME = 700;

/** A value on a spring: where it is and how fast it goes. */
export class OrbitSpring {
  x = 0;
  v = 0;

  /**
   * Moves the value towards `target` on `spring` as far as `dt` seconds take it, and says whether it rests there: a spring that rests is
   * where it was going, to the pixel, so that the picture at rest is the one that the state of its task composes.
   */
  step(spring: Spring, target: number, dt: number): boolean {
    const [dx, velocity] = step(spring, this.x - target, this.v, dt);
    if (Math.abs(dx) < 0.001 && Math.abs(velocity) < 0.01) {
      [this.x, this.v] = [target, 0];
      return true;
    }
    [this.x, this.v] = [target + dx, velocity];
    return false;
  }

  /** Puts the value at `x`, at rest. */
  jump(x: number): void {
    [this.x, this.v] = [x, 0];
  }
}
