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

// The locks as one frame draws them (mygo/ui/picture/locks.go, locks_state.go): where everything stands, what the pointer did, what
// answers it on its springs, and the colours. The constants and the formulas are those of the desktop, which locks_web_test.go keeps.
// What moves by itself moves by sway(): amplitude · energy · sin(2π · phase · hz + offset), which is nothing at rest and with less
// motion; what answers a touch is on the springs of LockState, which are put where they rest as the picture rests.

import type { ActivityFrame } from "./activity-model";
import type { Painting } from "./activity-paint";
import type { Size } from "./camera";
import { alpha, BLACK, mix, shade, WHITE, type Color, type Palette } from "./color";
import type { LockCycle, LockPose } from "./locks-cycle";
import { houseAt, houseScale } from "./locks-world";
import type { Painter, Rect } from "./paint";
import { SPRINGS, step, type Spring } from "./spring";

/** How wide a tower is, and how wide the leaf of a gate that stands in it. */
export const PIER = 22;
export const LEAF = 10;
/** How far the coping of the walls stands over the highest water. */
export const MARGIN = 12;
/** The most chambers that a flight has, the most gates, the most bodies of water (the two basins and the chambers) and the boats at work. */
export const MAX_N = 3;
export const GATES = 4;
export const BODIES = 5;
export const BOATS = 2;
/** The width under which a flight has two chambers, and not three. */
export const NARROW = 560;
/** How long a boat takes to go from one body of water to the next, in seconds, and how many hops of its lap the cycle is at when the clock begins. */
export const HOP = 2.4;
export const START = 1.55;
/** How long a ripple lasts, in seconds of the phase of the clock. */
export const LIFE = 1.4;
/** The room of a line of text. */
export const LABEL_ROOM = 18;
/** The clumps of reeds, the birds on the towers, the fish and the ducks that swim, the lamps and the ripples that the pointer makes at most. */
export const CLUMPS = 7;
export const BIRDS = 3;
export const FISHES = 3;
export const DUCKS = 4;
export const LAMPS = 5;
export const DROPS = 14;
/** How many boats are drawn at most: the two at work, the two that lie in each basin, and the one that is stuck. */
export const POSES = 7;
/** The most time that the springs take as one step, in seconds, and the first step of springs that were at rest. */
const LONGEST_STEP = 0.05;
const FIRST_STEP = 0.016;

/** The springs of the locks, by number: a spring of its own for each part, so that no two move as one. */
export const LK = {
  run: 0,
  done: 1,
  fail: 2,
  halt: 3,
  queue: 4,
  flag: 5,
  fill: 6,
  open: 9,
  swell: 13,
  reed: 15,
  bird: 22,
  fish: 25,
  duck: 28,
  knock: 32,
  lamp: 36,
  lift: 41,
  heel: 43,
  sag: 45,
  sign: 47,
  house: 48,
  parX: 49,
  parY: 50,
  wispX: 51,
  wispY: 52,
  glow: 53,
  glowX: 54,
  glowY: 55,
  count: 56,
} as const;

/** How much of the colour of the horizon each of the bands of the sky has, from the top of the picture to the bank. */
export const SKY = [0, 0.03, 0.07, 0.12, 0.18, 0.25, 0.33, 0.42, 0.52, 0.63] as const;

/** The kinds of small detail of the locks, in the order of their bits, which a test can leave out one at a time to see that each is in the picture. */
export const KINDS = [
  "crest",
  "glint",
  "shaft",
  "fish",
  "duck",
  "lily",
  "reed",
  "bird",
  "smoke",
  "drip",
  "moss",
  "rope",
  "lamp",
  "mote",
  "cloud",
  "star",
  "flag",
  "foam",
  "tree",
  "mirror",
  "wisp",
  "tuft",
  "flower",
  "iron",
  "halo",
] as const;
export type Kind = (typeof KINDS)[number];

/** The bit of each kind of detail. */
export const KIND = Object.fromEntries(KINDS.map((kind, i) => [kind, 1 << i])) as Readonly<Record<Kind, number>>;

let off = 0;

/** Whether the locks draw the kind of detail `kind` (one of KIND). */
export const drawn = (kind: number) => (off & kind) === 0;

/** Has the locks leave out the kind of detail named, or none: for the tests. */
export function leaveOut(kind?: Kind): void {
  off = kind === undefined ? 0 : 1 << KINDS.indexOf(kind);
}

/** 1 for a number that is not below 0, and -1 for one that is: Go's Copysign(1, v), which the desktop pushes with. */
export const sign = (v: number) => (v < 0 || Object.is(v, -0) ? -1 : 1);

/** A number from 0 to 1 that i and salt make, the same in every frame and as the desktop's (lockNoise). */
export function noise(i: number, salt: number): number {
  let h = (Math.imul(i, 2654435761) + Math.imul(salt, 40503) + 0x9e3779b9) >>> 0;
  h = (h ^ (h >>> 15)) >>> 0;
  h = Math.imul(h, 2246822519) >>> 0;
  h = (h ^ (h >>> 13)) >>> 0;
  h = Math.imul(h, 3266489917) >>> 0;
  h = (h ^ (h >>> 16)) >>> 0;
  return (h & 0xffffff) / 16777216;
}

/** `v` held between 0 and 1. */
export const unit = (v: number) => Math.min(Math.max(v, 0), 1);

/** Eases from 0 to 1 as `u` goes from 0 to 1. */
export function smooth(u: number): number {
  u = Math.min(Math.max(u, 0), 1);
  return u * u * (3 - 2 * u);
}

/** Fills the circle of radius `r` at (x, y). */
export function dot(p: Painter, x: number, y: number, r: number, color: Color): void {
  p.fill({ x: x - r, y: y - r, w: 2 * r, h: 2 * r }, color, r);
}

/** A ripple that the pointer made: where it fell, when (the phase of the clock), how far it reaches and how it was made. */
interface Drop {
  x: number;
  y: number;
  reach: number;
  born: number;
  splash: boolean;
  live: boolean;
}

/** What one picture of the locks remembers between its frames: see the top of locks_state.go. */
export class LockState {
  /** Where the pointer was last over the picture, in pixels from its top left corner, and whether it is over it. */
  x = 0;
  y = 0;
  seen = false;
  inside = false;
  /** A press came by the pointer, at (pressX, pressY). */
  pressX = 0;
  pressY = 0;
  pressed = false;
  last: number | null = null;
  dt = 0;
  t = 0;
  rest = true;
  fresh = true;
  moving = false;
  begun = false;
  readonly v = Array.from({ length: LK.count }, () => ({ x: 0, v: 0 }));
  held = false;
  readonly near: boolean[] = Array(BIRDS).fill(false);
  readonly from: number[] = Array(BIRDS).fill(0);
  readonly until: number[] = Array(BIRDS).fill(0);
  /** What the frame before saw of the story, by which the frame tells that the water sloshed. */
  failed = false;
  done = false;
  readonly drops: Drop[] = Array.from({ length: DROPS }, () => ({ x: 0, y: 0, reach: 0, born: 0, splash: false, live: false }));
  next = 0;
  dropX = 0;
  dropY = 0;
  dropSet = false;

  /** Starts a frame at `now` (milliseconds): the springs move as far as the time since the last frame takes them, or are put where they rest. */
  begin(now: number, still: boolean, energy: number): void {
    this.dt = 0;
    if (this.last !== null) this.dt = Math.min(Math.max((now - this.last) / 1000, 0), this.moving ? LONGEST_STEP : FIRST_STEP);
    this.fresh = !this.begun;
    this.begun = true;
    this.last = now;
    this.moving = false;
    this.rest = still || energy <= 0;
    this.t += this.dt;
    if (this.rest) {
      // What answers a touch has nothing to answer at rest: it is where it rests, and what it remembered is forgotten.
      this.near.fill(false);
      this.from.fill(0);
      this.until.fill(0);
      for (const d of this.drops) d.live = false;
      this.dropSet = false;
      this.held = false;
      this.pressed = false;
      this.t = 0;
      // What was pushed and is not eased by this frame stands still, as what is eased does.
      for (const spring of this.v) spring.v = 0;
    }
  }

  /** Moves spring i towards `target` on `spring`, and says where it is: at its target at once where the picture rests, and at the first frame. */
  ease(i: number, target: number, spring: Spring): number {
    const v = this.v[i];
    if (this.rest || this.fresh) {
      v.x = target;
      v.v = 0;
      return target;
    }
    if (v.x === target && v.v === 0) return target;
    const [dx, velocity] = step(spring, v.x - target, v.v, this.dt);
    if (Math.abs(dx) < 0.001 && Math.abs(velocity) < 0.01) {
      v.x = target;
      v.v = 0;
      return target;
    }
    v.x = target + dx;
    v.v = velocity;
    this.moving = true;
    return v.x;
  }

  /** Gives spring i a push of `dv`, in its units a second, which it answers as the spring does: it overshoots and comes back. */
  kick(i: number, dv: number): void {
    if (this.rest) return;
    this.v[i].v += dv;
    this.moving = true;
  }

  /** Makes a ripple at (x, y) that reaches as far as `reach`, at `phase`, in the place of the oldest. */
  drop(x: number, y: number, reach: number, phase: number, splash: boolean): void {
    this.drops[this.next] = { x, y, reach, born: phase, splash, live: true };
    this.next = (this.next + 1) % DROPS;
  }
}

const states = new WeakMap<object, LockState>();

/**
 * The memory of the locks that are drawn on `painter`: made at the first frame, and let go of with it. The pointer that moves over
 * the canvas, that leaves it and that presses it tells the memory where it is (the desktop's watchLocks), where the canvas can
 * listen: the clock of the picture knows that the pointer is over it, and this where.
 */
export function stateOf(painter: Painter): LockState {
  const key: object = painter.ctx;
  let state = states.get(key);
  if (!state) {
    state = new LockState();
    states.set(key, state);
    watch(painter.ctx.canvas, state);
  }
  return state;
}

/** Has the pointer over `canvas` tell `state` where it is and that it pressed. */
function watch(canvas: HTMLCanvasElement | undefined, state: LockState): void {
  if (!canvas || typeof canvas.addEventListener !== "function") return;
  const at = (ev: PointerEvent) => {
    const box = canvas.getBoundingClientRect();
    state.x = ev.clientX - box.left;
    state.y = ev.clientY - box.top;
    state.seen = true;
  };
  canvas.addEventListener("pointerenter", (ev) => {
    state.inside = true;
    at(ev as PointerEvent);
  });
  canvas.addEventListener("pointermove", (ev) => {
    state.inside = true;
    at(ev as PointerEvent);
  });
  canvas.addEventListener("pointerdown", (ev) => {
    at(ev as PointerEvent);
    state.inside = true;
    state.pressX = state.x;
    state.pressY = state.y;
    state.pressed = true;
  });
  for (const type of ["pointerleave", "pointercancel"]) canvas.addEventListener(type, () => (state.inside = false));
}

/** Where the parts of the locks stand, in pixels of the picture. */
export class LockGeom {
  /** How many chambers the flight has; whether the picture is a narrow one. */
  n = 0;
  narrow = false;
  /** The room over the picture for its chips, the room under the water for the ground, where the water ends, where the walls end, and how deep the highest water is. */
  top = 0;
  soil = 0;
  floor = 0;
  coping = 0;
  highest = 0;
  /** How deep the water stands where a gate holds it. */
  readonly level: number[] = Array(MAX_N + 1).fill(0);
  /** Where the tower of each gate stands, how wide the water of each basin is, how wide that of a chamber is, and how wide a boat is. */
  readonly pier: number[] = Array(GATES).fill(0);
  basin = 0;
  chamber = 0;
  boat = 0;
  /** Where a boat waits in each body of water, where the second boat lies in the upper basin and in the lower. */
  readonly spot: number[] = Array(BODIES).fill(0);
  homeB = 0;
  dockB = 0;
  /** The gate that jams where the task failed: the boat is in the chamber before it. */
  jam = 0;

  constructor(readonly r: Rect) {}

  /** Where the water of body i lies, from the left to the right: the upper basin is 0, the chambers follow, and the lower basin is n+1. */
  edge(i: number): [number, number] {
    let x0 = this.r.x;
    let x1 = this.r.x + this.r.w;
    if (i > 0) x0 = this.pier[i - 1] + PIER / 2 - 1;
    if (i <= this.n) x1 = this.pier[i] - PIER / 2 + 1;
    return [x0, x1];
  }
}

/** Where everything stands in a picture of `size`. */
export function geometry(f: ActivityFrame, size: Size): LockGeom {
  const r: Rect = { x: 0, y: 0, w: size.w, h: size.h };
  const g = new LockGeom(r);
  g.n = 3;
  g.narrow = r.w < NARROW;
  if (g.narrow) g.n = 2;
  g.top = (LABEL_ROOM + 16) * f.text;
  g.soil = 26 * f.text;
  g.floor = r.y + r.h - g.soil;
  g.highest = Math.min(Math.max(r.h - g.top - g.soil - MARGIN - 100, 70), 130);
  g.coping = g.floor - g.highest - MARGIN;
  const low = Math.min(Math.max(g.highest * 0.28, 24), 38);
  for (let k = 0; k <= g.n; k++) g.level[k] = low + (g.highest - low) * (1 - k / g.n);
  g.basin = Math.min(Math.max(r.w * 0.19, 52), 250);
  g.chamber = (r.w - 2 * g.basin - (g.n + 1) * PIER) / g.n;
  g.boat = Math.min(Math.max(g.chamber * 0.34, 40), 62);
  const first = r.x + g.basin + PIER / 2;
  for (let j = 0; j <= g.n; j++) g.pier[j] = first + j * (g.chamber + PIER);
  g.spot[0] = g.pier[0] - PIER / 2 - g.boat * 0.62 - 6;
  for (let i = 1; i <= g.n; i++) g.spot[i] = (g.pier[i - 1] + g.pier[i]) / 2;
  g.spot[g.n + 1] = g.pier[g.n] + PIER / 2 + g.boat * 0.62 + 6;
  g.homeB = Math.max(g.spot[0] - g.boat, r.x + g.boat * 0.55);
  g.dockB = Math.min(g.spot[g.n + 1] + g.boat, r.x + r.w - g.boat * 0.55 - 4);
  g.jam = Math.trunc((g.n + 1) / 2);
  return g;
}

/** Where the pointer is, as a frame of the locks sees it. */
export interface LockLook {
  held: boolean;
  known: boolean;
  press: boolean;
  x: number;
  y: number;
  px: number;
  py: number;
}

/** The colours that the parts of the locks are drawn in, by the roles of the theme. */
export interface LockColours {
  page: Color;
  horizon: Color;
  light: Color;
  hillFar: Color;
  hillMid: Color;
  hillNear: Color;
  tree: Color;
  leaf: Color;
  grass: Color;
  grassLit: Color;
  soil: Color;
  stone: Color;
  stoneLit: Color;
  stoneDark: Color;
  mortar: Color;
  coping: Color;
  damp: Color;
  moss: Color;
  mossLit: Color;
  houseWall: Color;
  roof: Color;
  door: Color;
  window: Color;
  bird: Color;
  wing: Color;
  beak: Color;
  reed: Color;
  reedLit: Color;
  reedHead: Color;
  lampOff: Color;
  sun: Color;
  wood: Color;
  woodLit: Color;
  hullA: Color;
  hullB: Color;
  cool: Color;
  bush: Color;
}

/** The blue of water, which a theme without a blue of its own is drawn towards. */
const BLUE: Color = { r: 0x2f, g: 0x86, b: 0xb4, a: 1 };

/** The hue of `c` in degrees, and -1 for a colour that has none. */
export function hue(c: Color): number {
  const r = c.r / 255;
  const g = c.g / 255;
  const b = c.b / 255;
  const hi = Math.max(r, Math.max(g, b));
  const lo = Math.min(r, Math.min(g, b));
  const d = hi - lo;
  if (d < 0.04) return -1;
  let h: number;
  switch (hi) {
    case r:
      h = ((g - b) / d) % 6;
      break;
    case g:
      h = (b - r) / d + 2;
      break;
    default:
      h = (r - g) / d + 4;
  }
  h *= 60;
  if (h < 0) h += 360;
  return h;
}

/**
 * The colour of the theme that is nearest to the blue of water: the primary, the secondary or the tertiary colour, by their hues. A
 * theme of blues has its own; a theme of oranges has the green of its tertiary colour.
 */
export function cool(cs: Palette): Color {
  let best = cs.primary;
  let nearest = 360;
  for (const c of [cs.primary, cs.secondary, cs.tertiary]) {
    const h = hue(c);
    if (h < 0) continue;
    let d = Math.abs(h - 215);
    if (d > 180) d = 360 - d;
    if (d < nearest) {
      best = c;
      nearest = d;
    }
  }
  // Water is blue where the theme has none: the colour is drawn towards it by how far the nearest hue is from it.
  return mix(best, BLUE, Math.min(nearest / 50, 1) * 0.65);
}

/** The colours of the parts, by the roles of the theme. */
export function palette(cs: Palette): LockColours {
  const page = cs.surfaceContainerLow;
  const horizon = mix(cs.secondaryContainer, cs.tertiaryContainer, 0.35);
  const light = mix(cs.surface, WHITE, 0.5);
  const water = cool(cs);
  const hillNear = mix(page, cs.tertiary, 0.48);
  const tree = shade(mix(hillNear, cs.tertiary, 0.55), 0.1);
  const grass = mix(page, cs.tertiary, 0.6);
  const stone = mix(cs.surfaceContainerHighest, cs.outlineVariant, 0.5);
  const moss = mix(cs.tertiary, cs.secondary, 0.35);
  const bird = mix(cs.onSurface, cs.secondary, 0.35);
  const reed = shade(mix(cs.tertiary, cs.secondary, 0.45), 0.08);
  const wood = shade(mix(cs.secondary, cs.tertiary, 0.3), 0.2);
  return {
    page,
    horizon,
    light,
    cool: water,
    hillFar: mix(horizon, water, 0.34),
    hillMid: mix(page, cs.tertiary, 0.3),
    hillNear,
    tree,
    leaf: mix(tree, light, 0.2),
    bush: shade(mix(hillNear, cs.tertiary, 0.7), 0.04),
    grass,
    grassLit: mix(grass, light, 0.3),
    soil: shade(mix(cs.surfaceContainerHigh, cs.secondary, 0.25), 0.1),
    stone,
    stoneLit: mix(stone, light, 0.35),
    stoneDark: shade(stone, 0.22),
    mortar: shade(stone, 0.34),
    coping: mix(stone, light, 0.2),
    damp: shade(mix(cs.outlineVariant, water, 0.3), 0.3),
    moss,
    mossLit: mix(moss, light, 0.3),
    houseWall: mix(cs.surfaceContainerHighest, cs.tertiaryContainer, 0.5),
    roof: shade(mix(cs.secondary, cs.error, 0.35), 0.1),
    door: shade(mix(cs.secondary, cs.tertiary, 0.3), 0.3),
    window: cs.primaryFixedDim,
    bird,
    wing: mix(bird, light, 0.3),
    beak: cs.tertiary,
    reed,
    reedLit: mix(reed, light, 0.25),
    reedHead: shade(cs.secondary, 0.35),
    lampOff: mix(cs.outline, cs.surfaceContainerHigh, 0.5),
    sun: cs.primaryFixedDim,
    wood,
    woodLit: mix(wood, light, 0.25),
    hullA: mix(mix(cs.onPrimaryContainer, cs.primary, 0.3), page, 0.1),
    hullB: mix(mix(cs.onSecondaryContainer, cs.secondary, 0.3), page, 0.1),
  };
}

/** Whether the colours of the page are the dark ones. */
const isDark = (cs: Palette) => 0.2126 * cs.surface.r + 0.7152 * cs.surface.g + 0.0722 * cs.surface.b < 115;

/** One frame of the locks. */
export class LockScene {
  readonly f: ActivityFrame;
  readonly p: Painter;
  readonly cs: Palette;
  readonly g: LockGeom;
  readonly st: LockState;
  readonly c: LockColours;
  readonly night: boolean;
  /** The phase of the clock in radians. */
  readonly tau: number;
  look: LockLook = { held: false, known: false, press: false, x: 0, y: 0, px: 0, py: 0 };
  /** How far the task runs, succeeded, failed and was cancelled, how far tasks wait and how high the flag stands: the springs of the story. */
  run = 0;
  done = 0;
  fail = 0;
  halt = 0;
  queue = 0;
  flag = 0;
  /** How far the plaque swung and how much smoke the chimney puffed, which are knocked whether or not they are drawn. */
  sign = 0;
  puff = 0;
  /** How brightly the pointer shines, and where its light is. */
  glow = 0;
  glowX = 0;
  glowY = 0;
  /** How full each chamber is (from 1), how far each gate is lowered, how far the water of the two basins was lifted, where the surface of each body of water is and its colour. */
  readonly fill: number[] = Array(MAX_N + 1).fill(0);
  readonly open: number[] = Array(GATES).fill(0);
  readonly swell: number[] = [0, 0];
  readonly surf: number[] = Array(BODIES).fill(0);
  readonly water: Color[] = Array(BODIES).fill(BLACK);
  /** Where the pointer leans the far layers of the landscape, from -1 to 1, and where the insect that follows it is. */
  parX = 0;
  parY = 0;
  wispX = 0;
  wispY = 0;
  /** How brightly each lamp shines, from 0, and the colour of its light. */
  readonly lamp: number[] = Array(LAMPS).fill(0);
  readonly colour: Color[] = Array(LAMPS).fill(BLACK);
  /** The cycle of the locks as it stands at this moment of the clock, the boats that are drawn and how many. */
  cyc!: LockCycle;
  poses!: LockPose[];
  boats = 0;

  constructor(
    readonly s: Painting,
    state: LockState,
  ) {
    this.f = s.f;
    this.p = s.p;
    this.cs = s.p.cs;
    this.st = state;
    this.night = isDark(this.cs);
    this.tau = 2 * Math.PI * s.spin;
    this.g = geometry(this.f, s.size);
    this.c = palette(this.cs);
  }

  /** How far a part that moves by itself is from where it rests: amplitude · energy · sin(2π · phase · hz + offset), nothing at rest. */
  sway(amplitude: number, hz: number, offset: number): number {
    if (this.f.still || this.f.energy <= 0) return 0;
    return amplitude * this.f.energy * Math.sin(this.tau * hz + offset);
  }

  /** Works out where the surface of the water of each body is, and its colour. */
  levels(): void {
    const { g, cs } = this;
    this.surf[0] = g.floor - g.level[0] - this.swell[0];
    for (let i = 1; i <= g.n; i++) {
      const depth = g.level[i] + (g.level[i - 1] - g.level[i]) * this.fill[i];
      this.surf[i] = g.floor - Math.max(depth, 10);
    }
    this.surf[g.n + 1] = g.floor - g.level[g.n] - this.swell[1];
    const ground = cs.surfaceContainerLow;
    for (let i = 0; i < g.n + 2; i++) {
      let colour = mix(ground, this.c.cool, 0.5 + 0.12 * this.run);
      colour = mix(colour, mix(ground, cs.tertiary, 0.55), 0.35 * this.done);
      if (i === g.jam) colour = mix(colour, mix(ground, cs.error, 0.24), this.fail);
      else if (i === g.jam + 1) colour = mix(colour, mix(ground, cs.error, 0.1), this.fail);
      this.water[i] = colour;
    }
  }

  /**
   * Tells what the pointer did since the last frame, and has what answers it answer: the reeds and the gates are knocked, the birds
   * hop, the lamps shine and the water rings. Where the picture rests, there is nothing to tell.
   */
  touch(): void {
    const { f, st, g } = this;
    const held = !st.rest && st.inside;
    const pressed = st.pressed;
    st.pressed = false;
    const look: LockLook = { held, known: held && st.seen, press: held && pressed, x: 0, y: 0, px: 0, py: 0 };
    if (look.known) [look.x, look.y] = [g.r.x + st.x, g.r.y + st.y];
    if (look.press) {
      if (pressed) [look.px, look.py] = [g.r.x + st.pressX, g.r.y + st.pressY];
      else if (look.known) [look.px, look.py] = [look.x, look.y];
      else [look.px, look.py] = [g.r.x + g.r.w / 2, g.floor - 12];
    }
    this.look = look;
    const enter = held && !st.held;
    st.held = held;
    // The far layers lean with the pointer, and the insect comes to it.
    let [parX, parY, wispX, wispY] = [0, 0, 0, 0];
    if (look.known) {
      parX = Math.min(Math.max(((look.x - g.r.x) / g.r.w) * 2 - 1, -1), 1);
      parY = Math.min(Math.max(((look.y - g.r.y) / g.r.h) * 2 - 1, -1), 1);
      const [hx, hy] = this.wispHome();
      wispX = look.x - hx - 14;
      wispY = look.y - hy - 16;
    }
    this.parX = st.ease(LK.parX, parX, SPRINGS.defaultSpatial);
    this.parY = st.ease(LK.parY, parY, SPRINGS.defaultSpatial);
    this.wispX = st.ease(LK.wispX, wispX, SPRINGS.fastSpatial);
    this.wispY = st.ease(LK.wispY, wispY, SPRINGS.fastSpatial);
    // The light that it carries comes to where it is, at once where it was not shining, and goes out where it was.
    if (look.known && st.v[LK.glow].x < 0.03) {
      st.v[LK.glowX] = { x: look.x, v: 0 };
      st.v[LK.glowY] = { x: look.y, v: 0 };
    }
    let [gx, gy] = [st.v[LK.glowX].x, st.v[LK.glowY].x];
    if (look.known) [gx, gy] = [look.x, look.y];
    this.glow = st.ease(LK.glow, look.known ? 1 : 0, SPRINGS.defaultEffects);
    this.glowX = st.ease(LK.glowX, gx, SPRINGS.fastSpatial);
    this.glowY = st.ease(LK.glowY, gy, SPRINGS.fastSpatial);
    // The birds hop as the pointer comes near them, as a gate beside them moves, and, where it is not known where the pointer is,
    // one after the other as it comes.
    for (let i = 0; i < BIRDS; i++) {
      const [bx, by] = this.birdAt(i);
      const near = look.known && Math.hypot(look.x - bx, look.y - by + 6) < 58;
      let hop = near && !st.near[i];
      st.near[i] = near;
      if (enter && !look.known) {
        st.from[i] = st.t + 0.07 * i;
        st.until[i] = st.t + 0.07 * i + 0.24;
      }
      if (look.press && Math.hypot(look.px - bx, look.py - by) < 170) hop = true;
      if (hop && st.t >= st.until[i]) {
        st.from[i] = st.t;
        st.until[i] = st.t + 0.24;
      }
    }
    // The pointer rings the water where it passes.
    if (look.known) {
      for (let i = 0; i < g.n + 2; i++) {
        const [x0, x1] = g.edge(i);
        if (
          look.x > x0 &&
          look.x < x1 &&
          look.y > this.surf[i] - 14 &&
          look.y < g.floor &&
          (!st.dropSet || Math.hypot(look.x - st.dropX, look.y - st.dropY) > 18)
        ) {
          st.drop(look.x, this.surf[i], 16, f.phase, false);
          st.dropX = look.x;
          st.dropY = look.y;
          st.dropSet = true;
        }
      }
    }
    if (!look.press) return;
    // A press splashes in the water that it lands in, and its shock goes through all the water: the chambers slosh, the reeds lean
    // away, the gates swing, the lamps flash, the boats dip, the plaque swings and the chimney puffs.
    for (let i = 0; i < g.n + 2; i++) {
      const [x0, x1] = g.edge(i);
      if (look.px > x0 && look.px < x1 && look.py > this.surf[i] - 14 && look.py < g.floor) {
        st.drop(look.px, this.surf[i], 64, f.phase, true);
        st.drop(look.px, this.surf[i], 36, f.phase + 0.18, false);
      }
    }
    for (let i = 1; i <= g.n; i++) {
      const dx = Math.abs(g.spot[i] - look.px);
      st.kick(LK.fill + i - 1, Math.max(0, 1 - dx / 420) * 5);
    }
    for (let k = 0; k < 2; k++) st.kick(LK.swell + k, Math.max(0, 1 - Math.abs(g.spot[k * (g.n + 1)] - look.px) / 420) * 160);
    for (let c = 0; c < CLUMPS; c++) {
      const dx = this.reedAt(c)[0] - look.px;
      if (Math.abs(dx) < 150) st.kick(LK.reed + c, sign(dx) * (1 - Math.abs(dx) / 150) * 520);
    }
    for (let j = 0; j <= g.n; j++) {
      const dx = g.pier[j] - look.px;
      if (Math.abs(dx) < 110) st.kick(LK.knock + j, sign(dx) * (1 - Math.abs(dx) / 110) * 150);
    }
    for (let k = 0; k < LAMPS; k++) {
      const dx = Math.abs(this.lampAt(k)[0] - look.px);
      if (dx < 170) st.kick(LK.lamp + k, (1 - dx / 170) * 170);
    }
    for (let b = 0; b < BOATS; b++) {
      const bx = b === 1 ? g.homeB : g.spot[0];
      if (Math.abs(look.px - bx) < 360) {
        st.kick(LK.lift + b, 200);
        st.kick(LK.sag + b, 320);
      }
    }
    st.kick(LK.sign, 160 * sign(look.px - g.r.x - g.r.w / 2));
    st.kick(LK.house, 90);
  }

  /** Where the insect that follows the pointer perches: on the tip of a reed. */
  wispHome(): [number, number] {
    const [x, height] = this.reedAt(2);
    return [x, this.g.floor - height - 2];
  }

  /** Where the clump c of reeds stands and how high it is. */
  reedAt(c: number): [number, number] {
    const g = this.g;
    const x = g.r.x + (g.r.w * (c + 0.5)) / CLUMPS + (noise(c, 40) - 0.5) * g.r.w * 0.04;
    return [x, Math.min(Math.max(g.highest * 0.3, 22), 42) * (0.82 + 0.3 * noise(c, 41))];
  }

  /** Where bird i stands: on its tower, on the right of its cap, as the lamp stands on the left. */
  birdAt(i: number): [number, number] {
    return [this.g.pier[Math.min(i, this.g.n)] + 8, this.g.coping - 12];
  }

  /** Where the post of lamp k stands: the lamp of a gate on the left of its tower, where the wheel of the gate leaves room, and the lamp of the keeper at his door. */
  lampAt(k: number): [number, number] {
    const g = this.g;
    if (k >= GATES) {
      const [hx] = houseAt(this);
      return [hx - 16 * houseScale(this), g.coping - 6];
    }
    return [g.pier[Math.min(k, g.n)] - 6, g.coping - 12];
  }

  /** Works out how brightly each lamp shines and in which colour: the lamp of a gate shines as its gate is open, and warns where it jammed, and the lamp of the first tower says that tasks wait. */
  lights(): void {
    const { cs, st, g } = this;
    for (let k = 0; k < LAMPS; k++) {
      let lit = 0;
      let colour = this.c.lampOff;
      let pulse = 0;
      if (k === 0) {
        colour = mix(colour, cs.secondary, this.queue);
        lit = this.queue * 0.95 + 0.25 * this.halt;
        colour = mix(colour, cs.onSurfaceVariant, this.halt * (1 - this.queue));
      } else if (k >= GATES) {
        colour = mix(colour, this.c.window, 1);
        lit = 0.55;
      } else if (k <= g.n) {
        colour = mix(mix(colour, cs.primary, unit(this.open[k])), cs.tertiary, this.done);
        lit = Math.max(unit(this.open[k]) * 0.9, this.done * 0.55);
        if (k === g.jam) {
          colour = mix(colour, cs.error, this.fail);
          lit = Math.max(lit, this.fail);
          pulse = this.sway(0.3, 1.4, k) * this.fail;
        }
      }
      let target = 0;
      const lx = this.lampAt(k)[0];
      if (this.look.known) {
        const d = Math.abs(lx - this.look.x);
        if (d < 130) target = 0.55 * (1 - d / 130);
      } else if (this.look.held) target = 0.2;
      const boost = st.ease(LK.lamp + k, target, SPRINGS.fastEffects);
      this.lamp[k] = Math.max(0.2 + 0.8 * lit + pulse + boost, 0);
      this.colour[k] = colour;
    }
  }

  /**
   * Text cut in its middle, where a folder says what it is, so that it is at most `room` wide as it is set: the start of the path and
   * its end are left, and the middle is an ellipsis.
   */
  middle(text: string, size: number, weight: number, room: number): string {
    if (this.p.measure(text, size, weight).w <= room) return text;
    const runes = Array.from(text);
    let low = 3;
    let high = runes.length - 1;
    while (low < high) {
      const keep = Math.trunc((low + high + 1) / 2);
      const head = Math.trunc((keep + 1) / 2);
      const cut = runes.slice(0, head).join("") + "…" + runes.slice(runes.length - (keep - head)).join("");
      if (this.p.measure(cut, size, weight).w <= room) low = keep;
      else high = keep - 1;
    }
    const head = Math.trunc((low + 1) / 2);
    return runes.slice(0, Math.min(head, runes.length)).join("") + "…" + runes.slice(Math.max(runes.length - (low - head), 0)).join("");
  }
}

export { alpha, BLACK, mix, shade, WHITE };
