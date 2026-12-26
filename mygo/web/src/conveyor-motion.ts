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

// The numbers that the conveyor moves by, the same as the desktop's (mygo/ui/picture/conveyor_motion.go, which a test holds to the
// numbers of conveyor-motion.test.ts): what the conveyor does by itself is a function of the energy and the phase of its clock
// (awake.ts), sin(2π·phase·hertz)·amplitude·energy, so that the picture at rest is exactly the composition with nothing moving;
// what a blow starts (a stamp, a press, a part that arrives) is the answer of a spring to it, a function of the time since, which
// asks for nothing and cannot drift.

import { smooth } from "./activity-model";
import { SPRINGS, type Spring } from "./spring";

export const TWO_PI = 2 * Math.PI;

/** The part of x after its point: 0 to 1. */
export const fract = (x: number): number => x - Math.floor(x);

/**
 * A number from 0 to 1 that `i` and `salt` make, the same in every frame and as the desktop's: what each of the many small movers
 * has of its own (its lane, its phase, its size).
 */
export function hash01(i: number, salt: number): number {
  let x = (Math.imul(i, 2654435761) ^ Math.imul(salt, 2246822519)) >>> 0;
  x = (x ^ (x >>> 16)) >>> 0;
  x = Math.imul(x, 0x7feb352d) >>> 0;
  x = (x ^ (x >>> 15)) >>> 0;
  x = Math.imul(x, 0x846ca68b) >>> 0;
  x = (x ^ (x >>> 16)) >>> 0;
  return (x >>> 8) / 16777216;
}

/**
 * How a spring answers a blow: it swings away, to 1 at the most, and back, and settles, as `t` seconds pass since the blow. It is
 * the speed that the spring is given, in the unit that makes its first swing 1: a hop of 12 % of a parcel is 0.12·impulse(...).
 * Before the blow it is 0, and long after it is 0 again.
 */
export function impulse(spring: Spring, t: number): number {
  if (t <= 0) return 0;
  const w = Math.sqrt(spring.stiffness);
  const z = spring.damping;
  // Critically damped, or over it: t·e^(-ωt), which is at its peak at 1/ω, as it is where the damping is a little higher.
  if (z >= 1) return t * w * Math.E * Math.exp(-w * t);
  const wd = w * Math.sqrt(1 - z * z);
  const peak = Math.atan(wd / (z * w)) / wd;
  return (Math.exp(-z * w * t) * Math.sin(wd * t)) / (Math.exp(-z * w * peak) * Math.sin(wd * peak));
}

/**
 * How a spring that is driven from 0 to 1 answers, `t` seconds on: 0 before, 1 once it rests and, where it bounces, a little over 1
 * on the way.
 */
export function springStep(spring: Spring, t: number): number {
  if (t <= 0) return 0;
  const w = Math.sqrt(spring.stiffness);
  const z = spring.damping;
  if (z >= 1) return 1 - Math.exp(-w * t) * (1 + w * t);
  const wd = w * Math.sqrt(1 - z * z);
  return 1 - Math.exp(-z * w * t) * (Math.cos(wd * t) + ((z * w) / wd) * Math.sin(wd * t));
}

/**
 * How long the room takes to come into place when its picture is first drawn, in seconds: what is not in its place by then is, and
 * nothing of the entrance moves after it, so that a picture at rest is the composition whatever came before.
 */
export const ENTRANCE_SPAN = 1.3;

/**
 * How far a part that comes in `delay` seconds into the entrance has come into place, `age` seconds after the picture was first
 * drawn: 0 before its turn, 1 once it has settled, and on a spring that bounces, a little over 1 on the way, as a lamp that flares as
 * it is lit and a sign that overshoots its size.
 */
export function entry(spring: Spring, age: number, delay: number): number {
  if (age >= ENTRANCE_SPAN) return 1;
  return springStep(spring, age - delay);
}

/**
 * The answer of a spring to the blow that sets a part of the room moving as it comes in, `delay` seconds into the entrance: the swing
 * of an arm that settles, a lamp that sways on its cord. It is 0 before its turn and once the entrance is over.
 */
export function entryImpulse(spring: Spring, age: number, delay: number): number {
  if (age >= ENTRANCE_SPAN) return 0;
  return impulse(spring, age - delay);
}

/**
 * The time after which the light of the room is back, whatever it did: what a blow made of it at the end of an installation is nothing
 * then, not a small thing that is hard to see.
 */
export const ROOM_PULSE_END = 1.6;

/**
 * How far the light of the room has changed `t` seconds after a blow, from 0 to 1 and a little over: it takes a spring of its own
 * (`attack`) to the change, holds it for `hold` seconds and lets it go on another (`release`). Before the blow and after
 * ROOM_PULSE_END it is 0, as the picture at rest has no trace of it.
 */
export function roomPulse(attack: Spring, release: Spring, hold: number, t: number): number {
  if (t <= 0 || t >= ROOM_PULSE_END) return 0;
  return springStep(attack, t) - springStep(release, t - hold);
}

/** The swell of the light of the room where a version lands, `t` seconds after it: up on the fast spring, held for 0.12 s and down on the slow one. */
export const roomSwell = (t: number): number => roomPulse(SPRINGS.fastSpatial, SPRINGS.slowSpatial, 0.12, t);

/** How far the lights of the room are out, from 0 to 1, `t` seconds after an installation failed: they go out three times, 0.3 s apart. */
export function roomFlicker(t: number): number {
  const dip = (at: number) => roomPulse(SPRINGS.fastSpatial, SPRINGS.fastSpatial, 0.07, t - at);
  return Math.min(Math.max(dip(0), dip(0.3), 0.8 * dip(0.6)), 1);
}

/** How far the room is shaken, in the units of a pixel at the most of 1, `t` seconds after an installation failed: a damped swing of 10 Hz that is gone in a second. */
export function roomJolt(t: number): [number, number] {
  if (t <= 0 || t >= 1.2) return [0, 0];
  const decay = Math.exp(-5.5 * t);
  return [decay * Math.sin(62 * t), 0.55 * decay * Math.sin(71 * t + 1.3)];
}

/** Rises from 0 at `a` to 1 at the middle of `a` and `b` and falls back to 0 at `b`: a pulse with soft ends. */
export function hump(u: number, a: number, b: number): number {
  if (u <= a || u >= b) return 0;
  return Math.sin(Math.PI * smooth((u - a) / (b - a)));
}

/** Goes from 0 at `a` to 1 at `b`, smoothly. */
export const ramp = (u: number, a: number, b: number): number => smooth((u - a) / (b - a));

/** How bright a lamp that blinks in a code is, from 0 to 1, at phase `u` of its cycle: short, short, long. */
export const blink = (u: number): number => Math.max(hump(u, 0.02, 0.12), hump(u, 0.17, 0.27), hump(u, 0.34, 0.66));

/** A mover of its own: sin(2π·(phase·hertz + offset)), which is the amplitude by the energy where it is scaled. */
export const swing = (phase: number, hertz: number, offset: number): number => Math.sin(TWO_PI * (phase * hertz + offset));

/** The value between `a` and `b`, with `t` from 0 (a) to 1 (b). */
export const lerp = (a: number, b: number, t: number): number => a + (b - a) * t;

export const clamp = (v: number, low: number, high: number): number => Math.min(Math.max(v, low), high);

// The cycle of the stamp of the third station, in seconds, and where in it the stamp is raised, strikes and is at the top.
export const STAMP_PERIOD = 1.1;
export const STAMP_RAISE = 0.3;
export const STAMP_HIT = 0.38;
export const STAMP_UP = 0.62;
/** How high the stamp is parked over the parcel where its station does not work. */
export const STAMP_REST = 0.5;

/**
 * How high the stamp is over the parcel at `u` of its cycle, in units: it rises slowly, which the parcel waits under (anticipation),
 * falls fast, strikes and bounces on the spring.
 */
export function stampLift(u: number, spring: Spring): number {
  if (u < STAMP_RAISE) return STAMP_UP * smooth(u / STAMP_RAISE);
  if (u < STAMP_HIT) {
    const k = (u - STAMP_RAISE) / (STAMP_HIT - STAMP_RAISE);
    return STAMP_UP * (1 - k * k);
  }
  return Math.max(0.17 * impulse(spring, (u - STAMP_HIT) * STAMP_PERIOD), -0.04);
}

/** How fast the gears turn at full energy, in teeth a second, and how hard the next tooth draws them as the energy goes. */
export const TOOTH_SPEED = 5.5;
export const GEAR_PULL = 14;

/**
 * The gears of the conveyor: they run by the energy, and, as the energy eases away, on to the next tooth, so that the gears of a
 * picture at rest are the gears that were drawn, whatever they went through (the pictures at rest are the same whatever touched
 * them), and they come to their place without going back.
 */
export class Gears {
  /** How far the gears have turned, in teeth. */
  drive = 0;
  private at: number | null = null;

  /** Moves the gears on to `now` (milliseconds) by the energy; they are at a tooth at once where nothing moves. Returns the teeth. */
  turn(now: number, energy: number, still: boolean): number {
    if (this.at === null || still) {
      this.at = now;
      if (still) this.drive = Math.round(this.drive);
      return this.drive;
    }
    const dt = clamp((now - this.at) / 1000, 0, 0.1);
    this.at = now;
    if (dt === 0) return this.drive;
    const next = Math.ceil(this.drive - 1e-9);
    if (energy <= 0) {
      // At rest: the tooth that it was going to.
      this.drive = next;
      return this.drive;
    }
    const pull = (1 - energy) * (1 - energy) * GEAR_PULL * (next - this.drive);
    this.drive += (energy * TOOTH_SPEED + pull) * dt;
    if (energy < 0.02 && next - this.drive < 0.08) this.drive = next;
    return this.drive;
  }
}

/**
 * The names of the details of the scene, which are the things that it does by itself or at a touch, each on a beat of its own (the
 * same as mygo/ui/picture/conveyor_export_test.go lists): the motes in the light, the sway of the decals on the wall, the glint
 * that slides along the belt, the turn of the rollers and of the gears, the blink of the lamps, the breath of the light over a
 * station, the glass that sweeps, the bits that fall into the funnel and the steam over it, the stamp with its scan and its sparks,
 * the hook that unpacks and the dust over the box, the parcels that wait in their tray, the glints on the shelf, the helper, the
 * smoke of the bin, the confetti, the ripple of a press and the light of the pointer; and of the room, the lamps on its ceiling, its
 * hatch and crates, the marks of its walk and wall, the light that swells or goes out as an installation ends, the sparks of the
 * station that jammed and the steam of its pipe.
 */
export const DETAILS = [
  "beam", "floor", "sheen", "rollers", "decals", "cogs", "lamps", "cone", "magnifier", "funnel", "stamp", "scan", "claw", "dust",
  "queue", "sparkles", "confetti", "smoke", "ripple", "strike", "ring", "mascot", "touch", "pendants", "room", "walk", "flash", "alarm", "steam",
] as const;

export type Detail = (typeof DETAILS)[number];

let off: ((name: Detail) => boolean) | null = null;

/** Sets which details are not drawn, as the tests that take them one at a time do; null draws all of them. */
export function setDetailsOff(filter: ((name: Detail) => boolean) | null): void {
  off = filter;
}

/** Whether the detail called `name` is drawn. */
export const detail = (name: Detail): boolean => off === null || !off(name);
