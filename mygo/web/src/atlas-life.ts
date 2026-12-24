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

// The life of the map (mygo/ui/picture/atlas_life.go, docs/en/dev/design-system.md#awake-on-touch): the small movers that make its
// landscape look lived in while the map is awake, each with a phase of its own, and that are parked in a calm composition when it
// is not. All of them are a function of what the clock of the map gives (its energy, from 0 to 1, and its phase in seconds), of the
// springs of the map (the pointer that leans an island, leads the fireflies and lights the land, the lineage that glows) and of a few
// events with a birth time (a press, a state that changed). Nothing here asks for a frame of its own: the map asks for them while it is
// awake. The numbers are those of the desktop's file by the same names, which a test of it holds to these.

import type { LandCamera } from "./atlas-model";
import type { Touch } from "./atlas-touch";
import type { Point } from "./camera";
import { alpha, BLACK, css, mix, WHITE, type Color, type Palette } from "./color";
import { stableHash } from "./dom";
import { breath, breathPhase } from "./motion";
import type { Painter } from "./paint";
import type { Ground, Water as RiverWater } from "./river";
import { RIVER_RISE, RIVER_STEPS } from "./river";
import type { Hues } from "./river-draw";
import type { Cubic } from "./shapes";
import { SPRINGS, step, type Spring } from "./spring";
import type { MapNode, NodeState } from "./scene";

/**
 * How far from the pointer, in pixels, an island, a firefly and the light of the pointer feel it; how far an island leans towards it at
 * the most; and how far an island floats up and down over its place at full energy.
 */
export const LIFE_REACH = 170;
export const LIFE_LEAN = 3.2;
export const LIFE_BOB = 2.2;
/** How long an island takes to float up and down, in seconds of the phase. */
export const BOB_PERIOD = 3.1;
/** How much larger an island grows as its state changes, at the most, before it settles. */
export const POP_LIFT = 0.3;
/** How far along its river a lantern drifts in a second of the phase, as a part of the river, and how many drift on a river. */
export const LANTERN_RATE = 0.045;
export const LANTERNS = 2;
/** How many glints a river has, and how many times a second of the phase each twinkles. */
export const GLINTS = 3;
export const GLINT_RATE = 0.4;
/** How many fireflies hover over the land, and over a crowded one. */
export const FLIES = 12;
export const CROWD_FLIES = 9;
/** How many pebbles and tufts the land has, and a crowded one. */
export const SPECKS = 56;
export const CROWD_SPECKS = 60;
/** How far, in pixels, the tip of a tuft swings at full energy. */
export const TUFT_SWAY = 1.7;
/** How many dots a ring of the water has, in the rings of the mouths of the rivers. */
export const RIPPLES = 10;
/** How many rings of events the map keeps, how long one lasts in seconds, how far one spreads in pixels, and the stiffness of its spring. */
export const RING_SLOTS = 12;
export const RING_SPAN = 0.9;
export const RING_REACH = 72;
export const RING_OMEGA = 8;
/** How far, in pixels, the dashed outline of a missing version trembles at full energy. */
export const SHIVER_REACH = 0.8;
/** How many cloud shadows cross the land, followed by one patch of light. */
export const CLOUD_SHADOWS = 2;
export const CLOUD_COUNT = CLOUD_SHADOWS + 1;
/**
 * How dark the middle of one of the soft discs that a shadow is made of is, how light the middle of one of the patch of light, and how much of
 * the primary role the shadows take on a light ground (a shadow of grey on warm ground reads as dirt, one of the colour of the ground a little
 * darker as shade).
 */
export const CLOUD_SHADE = 0.075;
export const CLOUD_LIGHT = 0.07;
export const CLOUD_TINT = 0.5;
/**
 * How thin a cloud is at the thinnest, as a part of its length: a view that is nearly level with the land makes an ellipse of it that is longer
 * than the discs of the chain reach, which would be a string of dots, so it is as thick as the discs need.
 */
export const CLOUD_ROUND = 0.23;
/** The energy of the map from which the clouds are there in full: below it they fade, and at rest they are gone. */
export const CLOUD_AWAKE = 0.4;
/** How many layers the light of the pointer is drawn in, and how far, in pixels, the widest of them spreads. */
export const LIGHT_LAYERS = 8;
export const LIGHT_REACH = 64;
/**
 * The soft discs that a cloud is made of, one after the other along the longer side of its ellipse: where each is from the middle of the cloud,
 * as parts of its half length (x) and of its half breadth (y), and how large it is, as a part of the half breadth (r). They are larger in the
 * middle than at the ends, and a little off the line, so that the outline of a cloud is uneven.
 */
export const CLOUD_PUFFS = [
  { x: -0.8, y: 0.1, r: 0.825 },
  { x: -0.54, y: -0.12, r: 1.2 },
  { x: -0.22, y: 0.15, r: 1.5 },
  { x: 0.08, y: -0.1, r: 1.65 },
  { x: 0.38, y: 0.12, r: 1.425 },
  { x: 0.66, y: -0.14, r: 1.125 },
  { x: 0.88, y: 0.06, r: 0.75 },
] as const;
/**
 * How strong a disc of a cloud is from its middle (at 0) to its edge (at 1), as parts of its strength in the middle: the smooth step from 1
 * down to 0, which leaves no edge to show where a layer of a lower strength would leave a step.
 */
export const CLOUD_FALLOFF = [
  { at: 0, strength: 1 },
  { at: 0.33, strength: 0.745 },
  { at: 0.66, strength: 0.268 },
  { at: 1, strength: 0 },
] as const;

/** The seeds of the series that lay the land out. */
const SPECKS_SEED = stableHash("atlas specks");
const FLIES_SEED = stableHash("atlas flies");
const CLOUDS_SEED = stableHash("atlas clouds");

/** The part of x after its point, from 0 to 1. */
const frac = (x: number) => x - Math.floor(x);

/** The number i of the series of a seed, from 0 up to 1: the same on every run and in every implementation. */
export function lifeUnit(seed: number, i: number): number {
  let x = (seed + Math.imul(i, 0x9e3779b9)) >>> 0;
  x ^= x >>> 16;
  x = Math.imul(x, 0x7feb352d) >>> 0;
  x ^= x >>> 15;
  x = Math.imul(x, 0x846ca68b) >>> 0;
  x ^= x >>> 16;
  return (x >>> 0) / 4294967296;
}

/** How bright a glint is at a phase, from 0 to 1: a quick flash, rare, as a cube of a slow wave is. */
export function twinkle(phase: number, rate: number, offset: number): number {
  const s = 0.5 + 0.5 * Math.sin(2 * Math.PI * (phase * rate + offset));
  return s * s * s;
}

/**
 * How far a ring that spreads on a critically damped spring of stiffness `omega` has gone after `age` seconds, from 0 to 1: slowly as
 * it starts, then fast, then more and more slowly as it settles, never at an even pace and never past its end.
 */
export function settle(age: number, omega: number): number {
  if (age <= 0) return 0;
  const u = omega * age;
  return 1 - (1 + u) * Math.exp(-u);
}

/** How much of a ring that lasts `span` seconds is left after `age` seconds, from 1 to 0, on a curve that goes slower at the end. */
export function fadeOut(age: number, span: number): number {
  if (age <= 0) return 1;
  if (age >= span) return 0;
  const u = 1 - age / span;
  return u * u;
}

/** Where something that drifts is at a phase, from -1 to 1 in each of two directions, with a seed from 0 to 1 of its own. */
export function roam(seed: number, phase: number): { x: number; y: number } {
  return {
    x: (Math.sin(phase * 0.31 + seed * 2 * Math.PI) + 0.5 * Math.sin(phase * 0.77 + seed * 3.1)) / 1.5,
    y: (Math.cos(phase * 0.27 + seed * 4.2) + 0.5 * Math.cos(phase * 0.69 + seed * 2.3)) / 1.5,
  };
}

/** `v` brought into the span from -half to half by going round, as a cloud that leaves the land at one side comes back at the other. */
export function wrap(v: number, half: number): number {
  const span = 2 * half;
  return ((((v + half) % span) + span) % span) - half;
}

/**
 * How far an island at (dx, dy) from the pointer leans, towards it: none beyond LIFE_REACH, and as the square of how near it is within,
 * up to LIFE_LEAN.
 */
export function leanOf(dx: number, dy: number): { x: number; y: number } {
  const d = Math.hypot(dx, dy);
  if (d >= LIFE_REACH || d < 0.001) return { x: 0, y: 0 };
  const near = 1 - d / LIFE_REACH;
  const w = (near * near * LIFE_LEAN) / d;
  return { x: dx * w, y: dy * w };
}

/**
 * `v` rounded to a quarter, halves away from 0 as the desktop's rounding does: the grain of the masks that a canvas, like the toolkit of
 * the desktop, keeps of what it draws.
 */
export function quarter(v: number): number {
  const rounded = (Math.sign(v) * Math.round(Math.abs(v) * 4)) / 4;
  return rounded === 0 ? 0 : rounded;
}

/** The distance of a point of the ground from the segment between two others. */
export function apart(at: Ground, p: Ground, q: Ground): number {
  const dx = q.x - p.x;
  const dz = q.z - p.z;
  const length = dx * dx + dz * dz;
  const t = length > 0 ? Math.min(Math.max(((at.x - p.x) * dx + (at.z - p.z) * dz) / length, 0), 1) : 0;
  return Math.hypot(at.x - (p.x + t * dx), at.z - (p.z + t * dz));
}

/** The point of the ground that the point (x, y) of the picture shows: the inverse of `camera.at` for the ground. */
export function groundAt(camera: LandCamera, x: number, y: number): Ground {
  const u = (x - camera.cx) / camera.scale;
  const v = (y - camera.cy) / camera.scale;
  const z1 = -v / camera.sinP;
  return { x: u * camera.cosYaw - z1 * camera.sinYaw, z: u * camera.sinYaw + z1 * camera.cosYaw };
}

/** Whether a palette is of a dark theme: its surface is as dark as that, so that the small detail of the map is drawn in the colours that show. */
export function isDark(cs: Palette): boolean {
  return cs.surface.r + cs.surface.g + cs.surface.b < 330;
}

/** A value on its spring: where it is and how fast it goes. */
export interface Sprung {
  x: number;
  v: number;
}

const sprung = (): Sprung => ({ x: 0, v: 0 });

/** The most that a step of the springs of the map takes, and the first one, in seconds. */
const LONGEST_STEP = 0.05;
const FIRST_STEP = 0.016;
/** A spring at rest is as near to its target and as slow as this (the precision of the toolkit of the desktop). */
const REST = 0.001;

interface Speck {
  at: Ground;
  size: number;
  tuft: boolean;
  phase: number;
}

interface Fly {
  home: Ground;
  seed: number;
  follow: Sprung;
}

interface Cloud {
  x: number;
  z: number;
  rx: number;
  rz: number;
  speed: number;
}

interface LifeNode {
  seed: number;
  phase: number;
  lean: [Sprung, Sprung];
  pop: Sprung;
  state: NodeState | "";
  body: Point;
}

interface LifeLink {
  glow: Sprung;
  boost: number;
}

interface Ring {
  at: Ground;
  born: number;
  state: NodeState;
  live: boolean;
}

/** How an island is posed: how much larger than itself, how far turned in degrees, and how far moved, in pixels. */
export interface Pose {
  k: number;
  turn: number;
  dx: number;
  dy: number;
}

/** A river of the map as it was drawn, and the place of its link among those of the map. */
export interface Drawn {
  index: number;
  water: RiverWater;
  hues: Hues;
  state: NodeState;
  front: number;
  quiet: boolean;
  related: boolean;
  seed: number;
}

/** What one frame of the life of the map needs of the frame of the map. */
export interface LifeFrame {
  camera: LandCamera;
  map: { nodes: readonly MapNode[]; links: readonly { from: string; to: string }[] };
  now: number;
  energy: number;
  phase: number;
  reveal: number;
  still: boolean;
  /** The nodes that are lit and the lineage of it, and how far each node faded. */
  lit: string;
  lineage: ReadonlySet<string>;
  fade: (id: string) => number;
  /** Whether the map is crowded, which draws less of what it can. */
  crowded: boolean;
  /** What the pointer did. */
  touch: Touch | null;
}

/** What the life of a map keeps between its frames. */
export class Life {
  private signature = "";
  specks: Speck[] = [];
  flies: Fly[] = [];
  sky: Cloud[] = [];
  private readonly nodes = new Map<string, LifeNode>();
  private links: LifeLink[] = [];
  readonly rings: Ring[] = Array.from({ length: RING_SLOTS }, () => ({ at: { x: 0, z: 0 }, born: 0, state: "ready" as NodeState, live: false }));
  private next = 0;
  private lightSpring = sprung();
  private lean: [Sprung, Sprung] = [sprung(), sprung()];
  private last = -1;
  private dt = FIRST_STEP;
  private seenPresses = 0;
  /** Whether a spring of the frame is on its way. */
  moving = false;

  // The frame being drawn.
  e = 0;
  phase = 0;
  touched = false;
  pointer: Point = { x: 0, y: 0 };
  lead: Ground = { x: 0, z: 0 };
  private still = false;

  /** How far the pointer pulls the clouds, from -1 to 1 along each of the two directions of the ground. */
  cloudLean(i: 0 | 1): number {
    return this.lean[i].x;
  }

  /** How far the pointer lights the land, from 0 to 1. */
  get lightValue(): number {
    return this.lightSpring.x;
  }

  /** The state of the node with an id, which the map makes as the node is first seen. */
  node(id: string): LifeNode {
    let node = this.nodes.get(id);
    if (!node) {
      const seed = stableHash(id);
      node = { seed, phase: breathPhase(seed), lean: [sprung(), sprung()], pop: sprung(), state: "", body: { x: 0, y: 0 } };
      this.nodes.set(id, node);
    }
    return node;
  }

  /** The glow of the river of the link i (from 0 to 1) and the seconds that its lanterns were hurried by. */
  link(i: number): LifeLink {
    while (this.links.length <= i) this.links.push({ glow: sprung(), boost: 0 });
    return this.links[i];
  }

  /** Moves `v` on `spring` to `target`, as the springs of the toolkit do, and notes that something moves while it does. */
  approach(v: Sprung, target: number, spring: Spring): number {
    if (v.x === target && v.v === 0) return target;
    if (this.still) {
      v.x = target;
      v.v = 0;
      return target;
    }
    const [dx, vel] = step(spring, v.x - target, v.v, this.dt);
    if (Math.abs(dx) < REST && Math.abs(vel) < REST) {
      v.x = target;
      v.v = 0;
      return target;
    }
    v.x = target + dx;
    v.v = vel;
    this.moving = true;
    return v.x;
  }

  /** Sends a ring out over the water at a place of the ground, in the colour of a state, born at `now`. */
  send(at: Ground, state: NodeState, now: number): void {
    this.rings[this.next] = { at: { ...at }, born: now, state, live: true };
    this.next = (this.next + 1) % RING_SLOTS;
  }

  /**
   * Places the pebbles, the tufts, the fireflies and the clouds on the land, for the nodes that stand on it and its size, once: a map
   * of the same nodes lays them where they were.
   */
  lay(f: LifeFrame): void {
    const { camera, map } = f;
    const half = camera.halfWidth;
    const depth = camera.halfDepth;
    const signature = `${map.nodes.map((n) => n.id).join("|")}/${half}/${depth}/${f.crowded}`;
    if (signature === this.signature) return;
    this.signature = signature;
    const count = f.crowded ? CROWD_SPECKS : SPECKS;
    const many = f.crowded ? CROWD_FLIES : FLIES;
    const feet = new Map(map.nodes.map((n) => [n.id, camera.foot(n)]));
    // Where a pebble may not lie: near a node or near a river, which would show under the water.
    const free = (at: Ground) => {
      for (const foot of feet.values()) if (Math.hypot(foot.x - at.x, (foot.z - at.z) * 1.6) < 0.55) return false;
      for (const link of map.links) {
        const p = feet.get(link.to);
        const q = feet.get(link.from);
        if (p && q && apart(at, p, q) < 0.2) return false;
      }
      return true;
    };
    this.specks = [];
    for (let i = 0; this.specks.length < count && i < count * 6; i++) {
      const at = { x: (lifeUnit(SPECKS_SEED, i * 5) - 0.5) * 1.84 * half, z: (lifeUnit(SPECKS_SEED, i * 5 + 1) - 0.5) * 1.84 * depth };
      if (!free(at)) continue;
      this.specks.push({ at, size: 1.5 + 1.1 * lifeUnit(SPECKS_SEED, i * 5 + 2), tuft: lifeUnit(SPECKS_SEED, i * 5 + 3) < 0.3, phase: lifeUnit(SPECKS_SEED, i * 5 + 4) * 2 * Math.PI });
    }
    this.flies = Array.from({ length: many }, (_, i) => ({
      home: { x: (lifeUnit(FLIES_SEED, i * 2) - 0.5) * 1.7 * half, z: (lifeUnit(FLIES_SEED, i * 2 + 1) - 0.5) * 1.6 * depth },
      seed: lifeUnit(FLIES_SEED, i + 97),
      follow: sprung(),
    }));
    this.sky = Array.from({ length: CLOUD_COUNT }, (_, i) => {
      const u = i * 5;
      return {
        x: (lifeUnit(CLOUDS_SEED, u) - 0.5) * 2 * half,
        z: (lifeUnit(CLOUDS_SEED, u + 1) - 0.5) * depth,
        rx: 0.6 + 0.35 * lifeUnit(CLOUDS_SEED, u + 2),
        rz: 0.3 + 0.14 * lifeUnit(CLOUDS_SEED, u + 3),
        speed: 0.035 + 0.03 * lifeUnit(CLOUDS_SEED, u + 4),
      };
    });
  }

  /** Steps the springs of the life of the map for a frame, with the clock of the map, and notes what changed since the last. */
  begin(f: LifeFrame): void {
    const { camera, map, now } = f;
    this.dt = this.last < 0 ? FIRST_STEP : Math.min(Math.max((now - this.last) / 1000, 0), this.moving ? LONGEST_STEP : FIRST_STEP);
    this.last = now;
    this.moving = false;
    this.still = f.still;
    this.e = f.energy;
    this.phase = f.phase;
    this.lay(f);
    const touch = f.touch;
    // The pointer leads where it is over the map, and the map is not crowded: a crowded map rests as soon as what wakes it is over.
    this.touched = !!touch?.over && !f.crowded && !f.still;
    this.pointer = touch ? { x: touch.x, y: touch.y } : { x: 0, y: 0 };
    this.lead = groundAt(camera, this.pointer.x, this.pointer.y);
    if (touch && touch.presses !== this.seenPresses) {
      this.seenPresses = touch.presses;
      if (!f.still && !f.crowded) this.send(groundAt(camera, touch.pressX, touch.pressY), "ready", touch.pressedAt);
    }
    this.approach(this.lightSpring, this.touched ? 1 : 0, SPRINGS.defaultEffects);
    let px = 0;
    let pz = 0;
    if (this.touched) {
      px = Math.min(Math.max((this.pointer.x - camera.cx) / (camera.scale * camera.halfWidth), -1), 1);
      pz = Math.min(Math.max((this.pointer.y - camera.cy) / (camera.scale * 2), -1), 1);
    }
    this.approach(this.lean[0], px, SPRINGS.slowSpatial);
    this.approach(this.lean[1], pz, SPRINGS.slowSpatial);
    const reach = LIFE_REACH / camera.scale;
    for (const fly of this.flies) {
      let w = 0;
      if (this.touched) w = Math.max(0, 1 - Math.hypot(fly.home.x - this.lead.x, (fly.home.z - this.lead.z) * 1.6) / (reach * 1.5));
      this.approach(fly.follow, w, SPRINGS.defaultSpatial);
    }
    for (const n of map.nodes) {
      const node = this.node(n.id);
      if (node.state && node.state !== n.state && !f.still) {
        this.send(camera.foot(n), n.state, now);
        node.pop.x = 1;
        node.pop.v = 0;
        this.moving = true;
      }
      node.state = n.state;
      let tx = 0;
      let ty = 0;
      if (this.touched) ({ x: tx, y: ty } = leanOf(this.pointer.x - node.body.x, this.pointer.y - node.body.y));
      this.approach(node.lean[0], tx, SPRINGS.fastSpatial);
      this.approach(node.lean[1], ty, SPRINGS.fastSpatial);
      this.approach(node.pop, 0, SPRINGS.fastSpatial);
    }
    // The nodes that the map has no more (a plugin that was removed, a project that went) are forgotten, with their springs; those that it has
    // keep theirs. The map draws only what it has, in the frame that it gave, so that no node that is drawn is made again.
    if (this.nodes.size > map.nodes.length) {
      const held = new Set(map.nodes.map((n) => n.id));
      for (const id of this.nodes.keys()) if (!held.has(id)) this.nodes.delete(id);
    }
    map.links.forEach((link, i) => {
      const lit = !!f.lit && f.lineage.has(link.from) && f.lineage.has(link.to);
      const state = this.link(i);
      const glow = this.approach(state.glow, lit ? 1 : 0, SPRINGS.defaultEffects);
      state.boost += this.dt * this.e * glow * 1.4;
    });
  }

  /**
   * The pose of the island of the node `n`, grown by `k` as the node appears and is pointed at; the node breathes if it is a shape of the
   * library. It is where the node was drawn that the pointer leans it from.
   */
  poseOf(still: boolean, n: MapNode, at: Point, k: number, breathes: boolean): Pose {
    const node = this.node(n.id);
    node.body = at;
    const out: Pose = { k, turn: 0, dx: 0, dy: 0 };
    if (still) return out;
    out.dx = quarter(node.lean[0].x);
    out.dy = quarter(quarter(node.lean[1].x) - Math.sin(2 * Math.PI * (this.phase / BOB_PERIOD + node.phase / 6)) * LIFE_BOB * this.e);
    if (breathes) {
      const b = breath(this.e, this.phase + node.phase);
      out.k = k * b.scale;
      out.turn = (b.turn * 180) / Math.PI;
    }
    out.k *= 1 + POP_LIFT * node.pop.x;
    return out;
  }

  /** How far, from -1 to 1, the island of a node is over its rest, which its contact shadow answers. */
  floated(still: boolean, n: MapNode): number {
    if (still) return 0;
    return Math.sin(2 * Math.PI * (this.phase / BOB_PERIOD + this.node(n.id).phase / 6)) * this.e;
  }

  /** How much larger than itself the pool of a node is: it swells with the water, a little, and a little behind its island. */
  swell(n: MapNode): number {
    if (this.e <= 0) return 1;
    return 1 + (breath(this.e, this.phase + this.node(n.id).phase + 2.1).scale - 1) * 0.5;
  }

  /** How much of the colour of the primary role the contour i of the land takes, from 0 to 0.35: they glimmer one after another. */
  glimmer(i: number): number {
    if (this.e <= 0) return 0;
    return 0.35 * this.e * (0.5 + 0.5 * Math.sin(2 * Math.PI * (this.phase * 0.12 - i * 0.22)));
  }

  /** How much larger than itself the badge of a missing project is, which pulses while the map is awake. */
  beat(at: Point): number {
    if (this.e <= 0) return 1;
    return 1 + 0.14 * this.e * Math.sin(this.phase * 6 + at.x * 0.1);
  }

  /** How far the dashed outline of a missing version is off the pill at a phase: it trembles, quickly, and at rest it is still. */
  shiver(at: Point): { x: number; y: number } {
    if (this.e <= 0) return { x: 0, y: 0 };
    const seed = at.x * 0.37 + at.y * 0.53;
    return { x: Math.sin(this.phase * 47 + seed) * SHIVER_REACH * this.e, y: Math.cos(this.phase * 39 + seed * 1.7) * SHIVER_REACH * 0.6 * this.e };
  }
}

/** A disc of diameter `d` around `c`. */
function disc(p: Painter, c: Point, d: number, color: Color): void {
  p.fill({ x: c.x - d / 2, y: c.y - d / 2, w: d, h: d }, color, d / 2);
}

/** Draws the pebbles and the tufts of the land, which sway where the water flows. */
export function texture(p: Painter, life: Life, camera: LandCamera, cs: Palette, land: Color): void {
  const pebble = mix(land, cs.outlineVariant, 0.5);
  const blade = mix(land, cs.tertiary, 0.55);
  const tip = mix(land, cs.tertiary, 0.8);
  for (const s of life.specks) {
    const at = camera.at(s.at.x, 0, s.at.z);
    if (!s.tuft) {
      p.fill({ x: at.x - s.size / 2, y: at.y - s.size * 0.35, w: s.size, h: s.size * 0.7 }, pebble, s.size * 0.35);
      continue;
    }
    // Three blades, whose tips swing, each as the others do not.
    [3.4, 5, 3.8].forEach((h, k) => {
      const sway = life.e * Math.sin(life.phase * 1.3 + s.phase + k * 0.9) * TUFT_SWAY;
      const x = at.x + (k - 1) * 1.7;
      p.fill({ x: x - 0.55, y: at.y - h, w: 1.1, h }, blade, 0.55);
      disc(p, { x: x + sway, y: at.y - h }, 1.5, tip);
    });
  }
}

/** Draws the shadows of the clouds that cross the land, and a patch of light, which the pointer pulls the other way. */
export function clouds(p: Painter, life: Life, camera: LandCamera, cs: Palette, reveal: number): void {
  // The clouds come with the land: they are not there as the map is made, which they would blot, and they are gone as the map rests,
  // which they would leave with a smudge.
  const rise = Math.min(Math.max((reveal - 0.3) / 0.7, 0), 1) * Math.min(life.e / CLOUD_AWAKE, 1);
  if (rise <= 0) return;
  const half = camera.halfWidth;
  // On a dark ground the shadows and the light need more to show, the shadows are black, and the light is warm, of the colour of the
  // primary role, not grey.
  const dark = isDark(cs);
  const dim = dark ? 1.7 : 1;
  const shade = dark ? BLACK : mix(BLACK, cs.primary, CLOUD_TINT);
  const light = dark ? mix(cs.primary, WHITE, 0.5) : WHITE;
  life.sky.forEach((c, i) => {
    const x = wrap(c.x + life.phase * c.speed * (1 + 0.4 * i) - life.cloudLean(0) * 0.5 * (1 + i), half + c.rx);
    const z = c.z + life.cloudLean(1) * 0.25 * (1 + i);
    // A cloud thins as it nears the edge of the land and is gone at it, so that none lies over the surface beside the land.
    let fade = Math.min(Math.max((half - 0.3 * c.rx - Math.abs(x)) / c.rx, 0), 1);
    fade *= fade * (3 - 2 * fade);
    const at = camera.at(x, 0, z);
    const hx = camera.scale * Math.hypot(c.rx * camera.cosYaw, c.rz * camera.sinYaw);
    const hy = camera.scale * camera.sinP * Math.hypot(c.rx * camera.sinYaw, c.rz * camera.cosYaw);
    const [colour, a] = i >= CLOUD_SHADOWS ? [light, CLOUD_LIGHT * dim * fade * rise] : [shade, CLOUD_SHADE * dim * fade * rise];
    if (a < 0.002) return;
    cloud(p, at, hx, hy, colour, a);
  });
}

/**
 * Draws a cloud of the half length `hx` and the half breadth `hy` around `at` in a chain of soft discs, each as strong as `a` in its middle and
 * none at its edge: the middle of the cloud is deeper than its ends, there is no edge of it to show, and its outline is uneven.
 */
export function cloud(p: Painter, at: Point, hx: number, hy: number, colour: Color, a: number): void {
  // The chain lies along the longer side of the ellipse that the cloud shows, which a view from the side of the land can make the vertical one.
  const upright = hy > hx;
  const long = upright ? hy : hx;
  const short = Math.max(upright ? hx : hy, CLOUD_ROUND * long);
  if (short < 1) return;
  const { ctx } = p;
  for (const puff of CLOUD_PUFFS) {
    const x = upright ? at.x + puff.y * short : at.x + puff.x * long;
    const y = upright ? at.y + puff.x * long : at.y + puff.y * short;
    const r = puff.r * short;
    const paint = ctx.createRadialGradient(x, y, 0, x, y, r);
    // A canvas that has no gradients, as a recording of a test, is filled with the middle of them.
    if (typeof paint?.addColorStop === "function") {
      for (const f of CLOUD_FALLOFF) paint.addColorStop(f.at, css(alpha(colour, a * f.strength)));
      ctx.fillStyle = paint;
    } else ctx.fillStyle = css(alpha(colour, a));
    ctx.beginPath();
    ctx.arc(x, y, r, 0, 2 * Math.PI);
    ctx.fill();
  }
}

/** Draws the shadow that each island throws on its pool: smaller and paler as the island floats up. */
export function contact(p: Painter, life: Life, f: LifeFrame, n: MapNode, appearing: number, size: number): void {
  if (n.kind === "version" || appearing <= 0) return;
  const grown = Math.min(appearing, 1);
  const { camera } = f;
  const at = camera.foot(n);
  const c = camera.at(at.x, RIVER_RISE, at.z);
  const lift = life.floated(f.still, n);
  const w = size * 0.56 * grown * (1 - 0.1 * lift);
  const h = w * 0.46;
  const a = 0.2 * (1 - 0.6 * f.fade(n.id)) * (1 - 0.3 * lift) * grown;
  p.fill({ x: c.x - w * 0.7, y: c.y - h * 0.7, w: w * 1.4, h: h * 1.4 }, alpha(BLACK, a * 0.4), h * 0.7);
  p.fill({ x: c.x - w / 2, y: c.y - h / 2, w, h }, alpha(BLACK, a), h / 2);
}

/** Draws a ring of dots on the ground around `c`, at `radius` pixels, with the ellipse that the view makes of a circle of the ground. */
export function ring(p: Painter, camera: LandCamera, c: Point, radius: number, a: number, color: Color, dots: number): void {
  if (a < 0.02 || radius <= 0) return;
  const d = 1.6 + 0.9 * a;
  for (let i = 0; i < dots; i++) {
    const angle = (2 * Math.PI * i) / dots;
    disc(p, { x: c.x + radius * Math.cos(angle), y: c.y + radius * Math.sin(angle) * camera.sinP }, d, alpha(color, a));
  }
}

/** Draws the rings that a press and a change of state sent out, which spread on a spring and fade. */
export function events(p: Painter, life: Life, camera: LandCamera, cs: Palette, now: number): void {
  for (const r of life.rings) {
    if (!r.live) continue;
    const age = (now - r.born) / 1000;
    if (age >= RING_SPAN) {
      r.live = false;
      continue;
    }
    const color = r.state === "installing" ? cs.tertiary : r.state === "missing" ? cs.error : cs.primary;
    const c = camera.at(r.at.x, RIVER_RISE, r.at.z);
    for (let k = 0; k < 2; k++) {
      const delay = k * 0.12;
      ring(p, camera, c, settle(age - delay, RING_OMEGA) * RING_REACH * (1 - 0.35 * k), fadeOut(age - delay, RING_SPAN) * 0.9, color, 14);
    }
  }
}

/** Lights the land around the pointer, in layers that are each smaller and as bright again. */
export function pointerLight(p: Painter, life: Life, camera: LandCamera, cs: Palette): void {
  const light = life.lightValue;
  if (light < 0.02) return;
  const color = mix(cs.primary, cs.tertiary, 0.3);
  for (let k = 0; k < LIGHT_LAYERS; k++) {
    const radius = LIGHT_REACH * (1 - (0.8 * k) / LIGHT_LAYERS);
    const h = radius * (camera.sinP + 0.25);
    p.fill({ x: life.pointer.x - radius, y: life.pointer.y - h, w: 2 * radius, h: 2 * h }, alpha(color, light * (0.014 + 0.0045 * k)), h);
  }
}

/** Draws the fireflies that hover over the land, glowing as the map is awake, and that gather around the pointer as it leads them. */
export function fireflies(p: Painter, life: Life, f: LifeFrame, cs: Palette): void {
  const e = life.e;
  if (e < 0.02 || f.reveal < 0.7) return;
  // On a light ground a pale core would not show: it is the darker colour of the role there.
  const core = isDark(cs) ? mix(cs.tertiary, WHITE, 0.55) : mix(cs.tertiary, BLACK, 0.15);
  for (const fly of life.flies) {
    const w = roam(fly.seed, life.phase);
    const home = { x: fly.home.x + w.x * 0.35, z: fly.home.z + w.y * 0.3 };
    // Round the pointer, on a loop of its own, as a flock round its leader.
    const turn = 2 * Math.PI * fly.seed + life.phase * (0.7 + 0.5 * fly.seed);
    const round = { x: life.lead.x + Math.cos(turn) * 0.55 * (0.6 + fly.seed), z: life.lead.z + Math.sin(turn) * 0.4 * (0.6 + fly.seed) };
    const k = fly.follow.x;
    const at = f.camera.at(home.x + (round.x - home.x) * k, 0.28 + 0.08 * Math.sin(life.phase * 1.1 + fly.seed * 6), home.z + (round.z - home.z) * k);
    const b = e * (0.55 + 0.45 * twinkle(life.phase, 0.3, fly.seed));
    disc(p, at, 8, alpha(cs.tertiary, 0.1 * b));
    disc(p, at, 4.4, alpha(cs.tertiary, 0.18 * b));
    disc(p, at, 1.9, alpha(core, 0.95 * b));
  }
}

/** Draws what is on the water of the rivers: lanterns, glints, rings at the mouths, sparks at the front of an installation, heat over a dry bed. */
export function water(p: Painter, life: Life, f: LifeFrame, cs: Palette, drawn: readonly Drawn[]): void {
  if (f.reveal < 0.5) return;
  for (const s of drawn) {
    if (s.state === "missing") {
      heat(p, life, s, cs);
    } else if (s.front > 0.02 && (!s.quiet || s.related)) {
      glints(p, life, s);
      mouth(p, life, f.camera, s);
      lanterns(p, life, f, s, cs);
      if (s.state === "installing" && s.front < 1) spark(p, life, s, cs);
    }
  }
}

/** Draws the lanterns on a river, a little apart, each drifting at its own pace with a wake behind it, glowing more where it is lit. */
function lanterns(p: Painter, life: Life, f: LifeFrame, s: Drawn, cs: Palette): void {
  const count = f.crowded ? 1 : LANTERNS;
  const link = life.link(s.index);
  const glow = link.glow.x;
  const hull = s.hues.deep;
  const wake = s.hues.light;
  const lamp = mix(cs.tertiary, WHITE, 0.7);
  for (let k = 0; k < count; k++) {
    const speed = LANTERN_RATE * (1 + 0.21 * k);
    const t = frac(s.seed * 0.37 + k / count + (life.phase + link.boost) * speed) * s.front;
    const { at, normal, half } = s.water.span(t);
    const ahead = s.water.span(Math.min(t + 0.03, 1)).at;
    let dx = ahead.x - at.x;
    let dy = ahead.y - at.y;
    const along = Math.hypot(dx, dy);
    if (along < 0.001) continue;
    dx /= along;
    dy /= along;
    const lane = 0.3 * (1 - 2 * (k % 2));
    const bob = Math.sin(life.phase * 2.1 + s.seed + k) * 0.5 * life.e;
    const c = { x: at.x + normal.x * half * lane, y: at.y + normal.y * half * lane + bob };
    const size = Math.min(Math.max((half * 2) / 9, 0.55), 1);
    if (f.crowded) {
      disc(p, c, 7 * size, alpha(cs.tertiary, 0.2 + 0.2 * glow));
      disc(p, c, 3 * size, lamp);
      continue;
    }
    // A wake of light behind it, its reflection under it, a glow round it, and the lantern: a warm body with a bright core.
    disc(p, { x: c.x - dx * 4.4 * size, y: c.y - dy * 4.4 * size }, 2.6 * size, alpha(wake, 0.5));
    disc(p, { x: c.x - dx * 8.4 * size, y: c.y - dy * 8.4 * size }, 1.8 * size, alpha(wake, 0.3));
    p.fill({ x: c.x - 3.4 * size, y: c.y + 2.2 * size, w: 6.8 * size, h: 2 * size }, alpha(hull, 0.3), size);
    disc(p, c, 13 * size, alpha(cs.tertiary, 0.07 + 0.13 * glow + 0.07 * life.e));
    p.fill({ x: c.x - 3.2 * size, y: c.y - 2 * size, w: 6.4 * size, h: 4.6 * size }, cs.tertiary, 2.2 * size);
    disc(p, { x: c.x, y: c.y - 0.5 * size }, 2.6 * size, lamp);
  }
}

/** Draws the glints on a river: a cross of light that flashes at a phase of its own. A river that rests keeps one of three, dim. */
function glints(p: Painter, life: Life, s: Drawn): void {
  const spark = mix(WHITE, s.hues.light, 0.2);
  const seed = Math.trunc(s.seed * 100);
  for (let k = 0; k < GLINTS; k++) {
    const u = (k + 0.15 + 0.7 * lifeUnit(seed, k)) / GLINTS;
    const { at, normal, half } = s.water.span(u * s.front);
    const off = (lifeUnit(seed, k + 9) - 0.5) * 1.2 * half;
    const rest = k === 0 ? 0.3 : 0;
    const b = rest + (twinkle(life.phase, GLINT_RATE, lifeUnit(seed, k + 5)) - rest) * life.e;
    if (b < 0.06) continue;
    const c = { x: at.x + normal.x * off, y: at.y + normal.y * off };
    const arm = 1.4 + 1.9 * b;
    disc(p, c, 5.5, alpha(s.hues.deep, 0.14 * b));
    p.fill({ x: c.x - arm, y: c.y - 0.5, w: 2 * arm, h: 1 }, alpha(spark, 0.95 * b), 0.5);
    p.fill({ x: c.x - 0.5, y: c.y - arm, w: 1, h: 2 * arm }, alpha(spark, 0.95 * b), 0.5);
  }
}

/** Draws the rings that spread where a river reaches its pool, one after another. */
function mouth(p: Painter, life: Life, camera: LandCamera, s: Drawn): void {
  if (life.e < 0.05 || s.front < 0.98) return;
  const age = frac(life.phase * 0.28 + s.seed * 0.1);
  ring(p, camera, s.water.span(1).at, settle(age, 5) * 20, fadeOut(age, 1) * 0.5 * life.e, s.hues.deep, 8);
}

/** Draws the bright point at the front of the water of an installation, which pulses. */
function spark(p: Painter, life: Life, s: Drawn, cs: Palette): void {
  const { at } = s.water.span(s.front);
  const pulse = 0.5 + 0.5 * Math.sin(life.phase * 5 + s.seed);
  disc(p, at, 9 + 4 * pulse, alpha(cs.tertiary, 0.2));
  disc(p, at, 3.6, mix(cs.tertiary, WHITE, 0.5));
}

/** Draws the haze that rises over a dry bed: motes of the colour of the error that go up and fade, a few of them. */
function heat(p: Painter, life: Life, s: Drawn, cs: Palette): void {
  if (life.e < 0.05) return;
  for (let k = 0; k < 3; k++) {
    const { at } = s.water.span(0.2 + 0.28 * k);
    const rise = frac(life.phase * 0.22 + s.seed * 0.3 + k / 3);
    const a = Math.sin(Math.PI * rise) * 0.5 * life.e;
    const sway = Math.sin(rise * 7 + k + s.seed) * 2;
    disc(p, { x: at.x + sway, y: at.y - rise * 16 }, 2.2 + 1.4 * rise, alpha(cs.error, a));
  }
}

/** Draws the bubbles that rise from the pool of a node that installs. */
export function bubbles(p: Painter, life: Life, camera: LandCamera, cs: Palette, n: MapNode): void {
  if (n.state !== "installing" || n.kind === "project" || n.kind === "global") return;
  const f = camera.foot(n);
  const at = camera.at(f.x, RIVER_RISE, f.z);
  const seed = (life.node(n.id).seed % 1000) / 1000;
  for (let k = 0; k < 4; k++) {
    const age = frac(life.phase * 0.55 + k / 4 + seed);
    const x = at.x + Math.sin(age * 6 + seed * 9 + k) * 4;
    disc(p, { x, y: at.y - age * 22 }, 1.8 + 1.4 * age, alpha(mix(cs.tertiary, WHITE, 0.5), (1 - age) * 0.8 * (0.3 + 0.7 * life.e)));
  }
}

/** The part of the course that the steps of a river cover; kept here so that a river of no steps draws nothing. */
export const COURSE_STEPS = RIVER_STEPS;

/** Draws an island of a shape of the library posed as it leans, floats and breathes, with a rim of light at its top left if `rimmed`. */
export function island(p: Painter, cubics: readonly Cubic[], at: Point, size: number, color: Color, pose: Pose, rimmed: boolean): void {
  const { ctx } = p;
  const identity = pose.k === 1 && pose.turn === 0 && pose.dx === 0 && pose.dy === 0;
  const draw = (x: number, y: number, c: Color) => p.shape(cubics, x, y, size, 0, c);
  const paint = () => {
    if (rimmed) {
      draw(at.x, at.y, mix(color, WHITE, 0.4));
      draw(at.x + 0.9, at.y + 1, color);
    } else {
      draw(at.x, at.y, color);
    }
  };
  if (identity) {
    paint();
    return;
  }
  ctx.save();
  ctx.translate(at.x + pose.dx, at.y + pose.dy);
  ctx.rotate((pose.turn * Math.PI) / 180);
  ctx.scale(pose.k, pose.k);
  ctx.translate(-at.x, -at.y);
  paint();
  ctx.restore();
}
