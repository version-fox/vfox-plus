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

// What moves by itself on the stage of the rhythm (mygo/ui/picture/rhythm_motion.go and rhythm_stage.go, which these functions are the
// numbers of, held to the same values by a table in rhythm-motion.test.ts): each mover is a function of the phase and the energy of
// the clock of the picture (docs/en/dev/design-system.md#awake-on-touch) and of what it has of its own, which comes from a hash. Its
// swing is amplitude · energy · sin(2π · phase · rate + offset), so that it lies at its middle at rest, whatever the phase was that
// the clock stopped at. What the end of a piece does is a function of the time since it ended and of springs that are solved exactly
// (rhythmStep), so that it is over at a time that is known and rests where it began to. What a hit does to a part of the stage is the
// answer of the spring of that part (Blow), in closed form, so that nothing about a hit is kept from frame to frame.

import { SPRINGS, type Spring } from "./spring";

/** The pads of the main lane. */
export const PADS = 4;

/**
 * The rates of what moves by itself, in turns for a second of the phase of the clock. No two of the movers that have a rate of their
 * own share one, but the baton, which beats with the body of the conductor that holds it, and those that come from a hash (a bar, a
 * mote, a lamp) each have a rate that lies within its range: so that the stage does not sway as a whole, but each part of it by a beat
 * of its own.
 */
export const RATE = {
  /** The conductor sways at `sway` and swells at `swell`, which is twice as fast; its baton beats at `baton`. */
  sway: 0.8,
  swell: 1.6,
  baton: 0.8,
  /** The woofers of the speakers pump at `pump` and the tweeters shiver at `shiver`. */
  pump: 1.15,
  shiver: 7.3,
  /** The motes twinkle at `twinkle` and drift at rates of their own, from `driftX` and `driftY` upwards by `driftRange` at most. */
  twinkle: 0.6,
  driftX: 0.18,
  driftY: 0.14,
  driftRange: 0.3,
  /** The folds of the curtains sway at `curtain`, the lamps of the rig sweep at `sweep` and up to `sweepRange` more. */
  curtain: 0.31,
  sweep: 0.21,
  sweepRange: 0.16,
  /** How many steps of the pattern of the pads there are in a second of the phase. */
  pad: 2.4,
} as const;

/**
 * How much of its groove a stage keeps while the removal at its middle only waits, as far as the picture is awake: nothing is played
 * yet, so the bars, the beams, the lamps and the baton murmur, and do not dance as they do for a removal that runs.
 */
export const WAITING_GROOVE = 0.4;

/** The sine of a number of turns. */
export const turns = (t: number): number => Math.sin(2 * Math.PI * t);

/** `v` held between 0 and 1. */
export const unitOf = (v: number): number => Math.min(Math.max(v, 0), 1);

/** `v` held between `lo` and `hi`. */
export const clampf = (v: number, lo: number, hi: number): number => Math.min(Math.max(v, lo), hi);

/**
 * Mixes two numbers into a third, by integer arithmetic that Go and TypeScript do alike: what each bar, mote and spark of the stage
 * has of its own (its phase, its speed, where it stands) comes from it, so that it is the same in every frame and on every client.
 * Both are unsigned 32-bit numbers.
 */
export function rhythmHash(a: number, b: number): number {
  let h = (Math.imul(a, 0x9e3779b1) ^ Math.imul((b + 0x7f4a7c15) >>> 0, 0x85ebca6b)) >>> 0;
  h = (h ^ (h >>> 15)) >>> 0;
  h = Math.imul(h, 0x2c1b3c6d) >>> 0;
  h = (h ^ (h >>> 12)) >>> 0;
  h = Math.imul(h, 0x297a2d39) >>> 0;
  return (h ^ (h >>> 15)) >>> 0;
}

/** The k-th number from 0 to 1 that the seed `h` has, so that the several things that a bar has of its own do not go together. */
export const rhythmUnit = (h: number, k: number): number => (rhythmHash(h, k) & 0xffff) / 65536;

/** A smooth hill of width `w` around 0: 1 at 0 and 0.37 at `w`. */
export function rhythmBump(dx: number, w: number): number {
  const u = dx / Math.max(w, 0.001);
  return Math.exp(-u * u);
}

/** Eases from 0 to 1 and stays: fast first, then slow. */
export function rhythmOut(u: number): number {
  const k = unitOf(u);
  return 1 - (1 - k) ** 3;
}

/**
 * Where a spring that is set from 0 to 1 at t = 0 is `t` seconds after, 0 before: the exact solution that a value that the spring
 * moves goes by (spring.ts solves it alike). A spring that bounces (a spatial one) goes past 1 and back. The value is held to 32
 * bits, as the desktop's is, so that a spring that is over is exactly at 1, and what it moved is where it was set to be and not a
 * hair from it.
 */
export function rhythmStep(spring: Spring, t: number): number {
  if (t <= 0) return 0;
  const omega = Math.sqrt(spring.stiffness);
  if (spring.damping < 1) {
    const omegaD = omega * Math.sqrt(1 - spring.damping * spring.damping);
    return Math.fround(1 - Math.exp(-spring.damping * omega * t) * (Math.cos(omegaD * t) + ((spring.damping * omega) / omegaD) * Math.sin(omegaD * t)));
  }
  return Math.fround(1 - Math.exp(-omega * t) * (1 + omega * t));
}

/**
 * The springs that the end of a piece moves on, which are those of the design system: the bars sink on the default spatial spring,
 * the curtains and the conductor settle on the slow one, the lamps go out on a quick spring of effects and the afterglow comes up on a
 * slow one.
 */
export const SPRING = {
  sink: SPRINGS.defaultSpatial,
  settle: SPRINGS.slowSpatial,
  hit: SPRINGS.fastSpatial,
  lamp: SPRINGS.fastEffects,
  tone: SPRINGS.defaultEffects,
  afterglow: SPRINGS.slowEffects,
} as const;

/**
 * How a spring answers a blow that lands at t = 0: from 0 at the blow up to 1 at its peak and, on a spring that bounces, a
 * little past 0 on the way back. What a hit does to a part of the stage is this on the spring of that part, so that the pads,
 * the bars and the conductor each have a spring of their own, and a part whose spring does not bounce (those of effects) does
 * not. It is e^(-ζωt)·sin(ω_d t) for a spring that bounces and t·e^(-ωt) for one that is critically damped, scaled to a peak of 1.
 */
export class Blow {
  private readonly omega: number;
  private readonly zeta: number;
  private readonly omegaD: number;
  private readonly peak: number;

  constructor(spring: Spring) {
    this.omega = Math.sqrt(spring.stiffness);
    this.zeta = spring.damping;
    if (this.zeta < 1) {
      this.omegaD = this.omega * Math.sqrt(1 - this.zeta * this.zeta);
      const peakAt = Math.atan2(this.omegaD, this.zeta * this.omega) / this.omegaD;
      this.peak = Math.exp(-this.zeta * this.omega * peakAt) * Math.sin(this.omegaD * peakAt);
    } else {
      this.omegaD = 0;
      this.peak = Math.exp(-1) / this.omega;
    }
  }

  /** Where the part is `t` seconds after the blow: 0 before it, 1 at the peak and a little under 0 where the spring bounces back. */
  at(t: number): number {
    if (t <= 0) return 0;
    if (this.zeta < 1) return (Math.exp(-this.zeta * this.omega * t) * Math.sin(this.omegaD * t)) / this.peak;
    return (t * Math.exp(-this.omega * t)) / this.peak;
  }

  /** Whether `other` answers a blow differently. */
  differs(other: Blow): boolean {
    return this.omega !== other.omega || this.zeta !== other.zeta;
  }
}

/**
 * The springs of the parts of the stage, each answering a blow of its own: a pad goes down quickly and bounces back past where
 * it was (fast spatial), the bars jump and settle (default spatial), the conductor, heavier, swells and settles slowly (slow
 * spatial), and a flash of light fades without a bounce, as colours do (slow effects).
 */
export const padBlow = new Blow(SPRINGS.fastSpatial);
export const barBlow = new Blow(SPRINGS.defaultSpatial);
export const beatBlow = new Blow(SPRINGS.slowSpatial);
export const flashBlow = new Blow(SPRINGS.slowEffects);

/** How long a hit lasts, in milliseconds: as long as the sparks that it throws fly. */
export const BURST = 700;
/** How many hits a frame follows: more than the lines that are held and the waves that can be in flight at once. */
export const MAX_HITS = 40;

/**
 * A blow that landed on a pad of the main lane a moment ago: a line that vfox said, or a wave that the entrance of the picture,
 * the pointer, a press or the end of the piece sent along the pads. Each part answers it by its own spring.
 */
export interface RhythmHit {
  pad: number;
  /** How long ago it landed, in seconds. */
  since: number;
  /** How hard it fell, from 0 to 1. */
  strength: number;
  /** Makes the sparks that it throws its own. */
  seed: number;
  /** Whether it throws sparks and a ring, as a line that vfox said and a press do, and a wave of the entrance does not. */
  sparks: boolean;
  /** What the pad, the bars near it, the conductor and the light of the pad answer, at `since`. */
  dip: number;
  bar: number;
  beat: number;
  flash: number;
}

/** The hit that landed `since` seconds ago on `pad`, with what each part of the stage answers. */
export function newRhythmHit(pad: number, since: number, strength: number, seed: number, sparks: boolean): RhythmHit {
  return {
    pad,
    since,
    strength,
    seed,
    sparks,
    dip: strength * padBlow.at(since),
    bar: strength * barBlow.at(since),
    beat: strength * beatBlow.at(since),
    flash: strength * flashBlow.at(since),
  };
}

/** The waves that touch the stage: how long apart, in milliseconds, the pads feel one, how hard it falls, and its seed. */
export const WAVES = {
  entrance: { step: 70, strength: 0.55, seed: 0xe17a },
  hover: { step: 55, strength: 0.4, seed: 0x0fe2 },
  press: { step: 38, strength: 0.9, seed: 0x9e55 },
  /** How long apart the pads bloom as a piece ends well. */
  success: { step: 80, strength: 0.8, seed: 0xd0ae },
} as const;

/**
 * Adds to `dst` the hits of a wave that began at `at` (milliseconds; none where null), from the pad `origin` outwards: a pad feels it
 * `step` milliseconds for each pad that it is away, and a hit stays for as long as a burst lasts.
 */
export function rhythmWave(
  dst: RhythmHit[],
  now: number,
  at: number | null,
  origin: number,
  wave: { step: number; strength: number; seed: number },
  sparks: boolean,
): RhythmHit[] {
  if (at === null) return dst;
  for (let pad = 0; pad < PADS; pad++) {
    const away = Math.max(pad - origin, origin - pad);
    const since = now - (at + away * wave.step);
    if (since >= 0 && since < BURST && dst.length < MAX_HITS) dst.push(newRhythmHit(pad, since / 1000, wave.strength, rhythmHash(wave.seed, pad), sparks));
  }
  return dst;
}

/**
 * What one bar of the skyline has of its own, in parts of the tallest bar: how tall it lies when nothing dances, how far it dances at
 * the most, where it comes to rest once a piece ended well, once it failed and once it was cancelled, the two rates and the phases that
 * it dances by, and when it sinks after a piece that ended well.
 */
export class RhythmBar {
  constructor(
    /** Where it stands across the stage (0 at the left, 1 at the right) and how high the stage is there (1 in the middle). */
    readonly u: number,
    readonly arch: number,
    /** Its height with no dance, how far it dances, and where it comes to rest after a success, a failure and a cancel. */
    readonly run: number,
    readonly amp: number,
    readonly calm: number,
    readonly stuck: number,
    readonly paused: number,
    /** Whether it is one of the bars that stick up once the piece failed. */
    readonly jam: boolean,
    /** The two rates of its dance, in turns a second, the phases that they and its cap start from, and when it sinks, in seconds. */
    readonly a: number,
    readonly b: number,
    readonly offA: number,
    readonly offB: number,
    readonly offGap: number,
    readonly delay: number,
  ) {}

  /** How far through its dance the bar is at a phase, from 0 to 1. */
  wave(phase: number): number {
    return 0.5 + 0.5 * (0.62 * turns(phase * this.a + this.offA) + 0.38 * turns(phase * this.b + this.offB));
  }

  /** How tall the bar stands, in parts of the tallest, as it dances: its height with no dance and as much of the dance as the picture is awake. */
  live(phase: number, energy: number): number {
    return this.run + this.amp * energy * this.wave(phase);
  }

  /** How far above the bar its cap floats, in px: close at rest, and bobbing as far as the picture is awake. */
  gap(phase: number, energy: number): number {
    return 3 + 5 * energy * (0.5 + 0.5 * turns(phase * this.b * 0.7 + this.offGap));
  }
}

/** Bar `i` of `n`: a calm low arch at rest, a dance that is the larger the nearer to the middle, and a sink that sweeps from the left to the right with a little chance in it. */
export function newRhythmBar(i: number, n: number): RhythmBar {
  const h = rhythmHash(i, 0xba5);
  const u = i / Math.max(n - 1, 1);
  const arch = 1 - Math.abs(2 * u - 1) ** 1.6;
  const jam = (rhythmHash(h, 9) & 3) === 0;
  return new RhythmBar(
    u,
    arch,
    0.05 + 0.06 * arch + 0.03 * (rhythmUnit(h, 1) - 0.5),
    (0.3 + 0.66 * arch) * (0.55 + 0.45 * rhythmUnit(h, 2)),
    0.05 + 0.11 * arch + 0.035 * (rhythmUnit(h, 1) - 0.5),
    jam ? 0.3 + 0.36 * rhythmUnit(h, 11) : 0.035 + 0.04 * rhythmUnit(h, 10),
    0.1 + 0.06 * arch,
    jam,
    0.9 + 1.3 * rhythmUnit(h, 3),
    1.7 + 1.8 * rhythmUnit(h, 4),
    rhythmUnit(h, 5),
    rhythmUnit(h, 6),
    rhythmUnit(h, 7),
    0.16 + 0.62 * (0.75 * u + 0.25 * rhythmUnit(h, 8)),
  );
}

/** How far up the ladder of lights of a lane with the seed lights, from 0 to 1, as it dances at a phase and an energy: a low level with no dance, and the dance of the beat on it. */
export function rhythmLevel(seed: number, phase: number, energy: number): number {
  const h = rhythmHash(seed, 0x1add);
  const wave = 0.5 + 0.5 * (0.6 * turns(phase * (1.1 + 1.6 * rhythmUnit(h, 1)) + rhythmUnit(h, 2)) + 0.4 * turns(phase * (2.3 + 1.9 * rhythmUnit(h, 3)) + rhythmUnit(h, 4)));
  return 0.16 + 0.12 * rhythmUnit(h, 5) + (0.52 + 0.32 * rhythmUnit(h, 6)) * energy * wave;
}

/** How many lights above the level of a ladder its cap floats, from 1 to 3, as the picture is awake. */
export function rhythmCap(seed: number, phase: number, energy: number): number {
  const h = rhythmHash(seed, 0xca9);
  return 1 + 2 * energy * (0.5 + 0.5 * turns(phase * (1.3 + 1.1 * rhythmUnit(h, 1)) + rhythmUnit(h, 2)));
}

/** The pattern that the pads of the main lane light by: a step of it for each 1/RATE.pad seconds of the phase, each pad three steps on from the one before. */
export const PAD_MASK = [1, 0, 1, 0, 1, 0, 0, 0] as const;

/** How brightly pad `p` lights at a phase and an energy, from 0 to 1: on each of its steps of the pattern a flash that settles into a glow that lasts to the end of the step, none at rest. */
export function rhythmPad(phase: number, energy: number, p: number): number {
  const s = phase * RATE.pad;
  const k = Math.floor(s);
  if (PAD_MASK[(k + 3 * p) & 7] === 0) return 0;
  return energy * (0.3 + 0.7 * Math.exp(-3.2 * (s - k)));
}

/** The angle of lamp `i` of `n` of the rig from the upright, in radians: the fan that they stand in, and the sweep of each, by as much as the picture is awake. */
export function rhythmAim(i: number, n: number, phase: number, energy: number): number {
  const h = rhythmHash(i, 0x1167);
  const splay = (i - (n - 1) / 2) * 0.04;
  return splay + 0.24 * energy * turns(phase * (RATE.sweep + RATE.sweepRange * rhythmUnit(h, 1)) + rhythmUnit(h, 2));
}

/** How brightly lamp `i` burns when it is lit, from 0.75 to 1: a breath of its own, as far as the picture is awake. */
export function rhythmLamp(i: number, phase: number, energy: number): number {
  const h = rhythmHash(i, 0x1167);
  return 0.88 + 0.12 * energy * turns(phase * 0.5 + rhythmUnit(h, 3));
}

/**
 * How a light that fails burns `t` seconds after the failure: it goes on and off by chance, ever more of the time on, and burns
 * steadily from 0.9 s on. It is 1 for a light that is on and 0.3 for one that is off.
 */
export function rhythmFlicker(t: number, seed: number): number {
  if (t >= 0.9 || t < 0) return 1;
  const step = Math.trunc(t * 14);
  const threshold = 2 + Math.trunc((6 * t) / 0.9);
  return (rhythmHash(seed, step) & 7) < threshold ? 1 : 0.3;
}

/** How far the fold `k` of the curtain at `side` (0 or 1) sways, from -1 to 1, as the picture is awake. */
export const rhythmFold = (phase: number, energy: number, k: number, side: number): number => energy * turns(phase * RATE.curtain + 0.19 * k + 0.5 * side);

/** One speck that drifts in the light of the stage: where it stands at rest, how large it is, how far it has drifted and how brightly it twinkles (0 to 1). */
export interface RhythmMote {
  x: number;
  y: number;
  size: number;
  dx: number;
  dy: number;
  twinkle: number;
}

/** How many motes drift in the light of the stage. */
export const MOTES = 18;

/**
 * Mote `i`, in the stage that begins at `left`, is `wide` wide, and reaches from `head` down by `high`, at a phase and an energy: it
 * drifts around the place that it stands in by as much as the picture is awake, and stands there at rest.
 */
export function newRhythmMote(i: number, phase: number, energy: number, left: number, wide: number, head: number, high: number): RhythmMote {
  const h = rhythmHash(i, 0x0707);
  return {
    x: left + rhythmUnit(h, 1) * wide,
    y: head + high * (0.08 + 0.7 * rhythmUnit(h, 2)),
    size: 2 + 1.6 * rhythmUnit(h, 3),
    dx: 9 * energy * turns(phase * (RATE.driftX + RATE.driftRange * rhythmUnit(h, 4)) + rhythmUnit(h, 6)),
    dy: 7 * energy * turns(phase * (RATE.driftY + RATE.driftRange * rhythmUnit(h, 5)) + rhythmUnit(h, 7)),
    twinkle: 0.5 + 0.5 * turns(phase * RATE.twinkle + rhythmUnit(h, 8)),
  };
}

/**
 * How the conductor stands: its turn in radians, how much it is grown (1 at its size) and how far it bobs (up is negative). It leans
 * toward the lane that the pointer is nearest to (`look`, from -1 to 1), sways and swells by the clock, and swells as the beat lands.
 */
export function rhythmPose(phase: number, energy: number, look: number, beat: number): { turn: number; grow: number; bob: number } {
  const sway = turns(phase * RATE.sway);
  return {
    turn: 0.08 * look + 0.07 * energy * sway,
    grow: 1 + 0.04 * energy * (0.5 + 0.5 * turns(phase * RATE.swell)) + 0.1 * beat,
    bob: -2 * energy * Math.abs(sway),
  };
}

/** The angle of the baton from the upright, in radians, positive to the right: it is held at the right of the conductor, which it never crosses; it rests up and to the right, and beats as far as the picture is awake, with a second, smaller beat on the upstroke. */
export const rhythmBaton = (phase: number, energy: number): number => 0.55 + 0.42 * energy * (turns(phase * RATE.baton) + 0.3 * turns(phase * RATE.baton * 2 + 0.2));

/** How far the woofers of the speakers pump, from 0 to 1, as the picture is awake. */
export const rhythmPump = (phase: number, energy: number): number => energy * (0.35 + 0.65 * (0.5 + 0.5 * turns(phase * RATE.pump)));

/** How far the tweeter of the speaker at `side` (0 or 1) shivers: a wave of its own beside those of the pump. */
export const rhythmShiver = (phase: number, energy: number, side: number): number => 0.9 * energy * turns(phase * RATE.shiver + side * 0.37);

/** How many sparks a hit of this strength (0 to 1) throws. */
export const rhythmSparks = (strength: number): number => 7 + Math.trunc(6 * strength);

/** One spark of a hit: where it lies from where the hit landed (down is positive), how large it is and how clearly it shows (0 to 1). */
export interface RhythmSpark {
  dx: number;
  dy: number;
  size: number;
  fade: number;
}

/**
 * Where spark `j` of the hit that has the `seed` lies `t` seconds after the hit; none once it is over. A spark flies up and to
 * the side, and falls back as if it were heavy.
 */
export function rhythmSpark(seed: number, j: number, strength: number, t: number): RhythmSpark | null {
  const sh = rhythmHash(seed, j + 17);
  const life = 0.5 + 0.3 * rhythmUnit(sh, 3);
  if (t < 0 || t >= life) return null;
  const k = t / life;
  const angle = -Math.PI / 2 + (rhythmUnit(sh, 1) - 0.5) * 2.5;
  const speed = (80 + 130 * rhythmUnit(sh, 2)) * (0.6 + 0.4 * strength);
  return {
    dx: speed * Math.cos(angle) * t,
    dy: speed * Math.sin(angle) * t + 220 * t * t,
    size: (3.2 + 2.6 * rhythmUnit(sh, 4)) * (1 - 0.55 * k),
    fade: (1 - k) ** 1.2,
  };
}

/** How far a note that was born `t` seconds ago has risen, from 0 to 1 over its life, and how clearly it shows (0 to 1): it comes in quickly, and goes out as it rises. */
export function rhythmRise(t: number, life: number): { rise: number; fade: number } {
  const u = unitOf(t / life);
  const fade = Math.min(u / 0.12, 1) * Math.min((1 - u) / 0.45, 1);
  return { rise: 1 - (1 - u) * (1 - u), fade: unitOf(fade) };
}
