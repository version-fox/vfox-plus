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

// What one loom remembers between its frames (mygo/ui/picture/loom_state.go, with the sizes and the scene of loom.go): the springs of the
// parts that have a motion of their own, where the pointer is and when it pressed, the texts that it has measured and the strings that are
// built from what the parcel is. Everything that is not a spring is worked out afresh from the clock of the picture (awake.ts), so that
// the loom at rest is the loom that was drawn, whatever touched it. The small functions that every other file of the loom needs, and
// where the parts of the scene stand, are here too, so that loom-parts.ts, loom-cloth.ts and loom-draw.ts import from one another in one
// direction only. Each function is a function of the module, with the scene as its first parameter, where the desktop has a method of it,
// and is named as the desktop names it (loom-draw.test.ts and loom_web_test.go hold the two to the same numbers).

import type { ActivityFrame } from "./activity-model";
import type { Painting } from "./activity-paint";
import type { Color, Palette } from "./color";
import { shorten } from "./dom";
import type { Painter, Rect, TextSize } from "./paint";
import type { Parcel } from "./scene";
import { shapeOf } from "./shapes";
import { step, type Spring } from "./spring";

/** How far in pixels the threads of the warp stand apart in the cloth, and the height of a stripe. */
export const THREAD_PITCH = 4;
export const ROW_HEIGHT = 26;
/** The room of the names of the stripes beside the cloth, where the picture is wide, and how wide a picture has to be to be wide. */
export const NAME_COLUMN = 104;
export const NARROW_PICTURE = 560;
/** The room over and under a line of a picture, before its text scales it (the pictures of the installations have it too). */
export const LABEL_ROOM = 18;
/** The height of the beam, how many stripes the cloth has at the most, and the least length of the loose warp under it. */
export const BEAM_HEIGHT = 12;
export const LOOM_MAX_ROWS = 8;
export const MIN_LOOSE = 44;
/** How many of those that wait have a place in the loose warp, and the height of such a place. */
export const MAX_GHOSTS = 3;
export const GHOST_HEIGHT = 14;
/** The length of the cords of the weights and their size, and how many weights hang under the cloth at the most. */
export const CORD_LENGTH = 8;
export const WEIGHT_SIZE = 26;
export const MAX_WEIGHTS = 12;
/** How many times a second the shuttle crosses the cloth while it weaves, and the beater strikes at the end of each. */
export const PASS_RATE = 0.72;
/**
 * What a part is kicked with, which is the speed that its spring is given: the weights are thrown up by a success (CHEER_KICK, in pixels
 * a second: some 6 pixels at the highest), the beater is struck by a press (STRIKE_KICK) and drops where a task fails (RECOIL_KICK), both
 * in the units of the spring of the beater, which are 3.5 pixels each, and the weights near a press are thrown away from it (THROW_KICK,
 * in radians a second: some 0.3 radian at the farthest). Each is what takes its part as far as it is seen.
 */
export const CHEER_KICK = 300;
export const STRIKE_KICK = 45;
export const RECOIL_KICK = 55;
export const THROW_KICK = 10;
/** How far in pixels the weight that a failure lets go of hangs lower, and how fast it swings as it drops. */
export const FALL_DROP = 6;
export const FALL_KICK = 9;
/** How long in seconds a success lights the cloth before the light goes, and how long a failure darkens it. */
export const GLOW_HOLD = 0.32;
export const DIM_HOLD = 0.3;
/** How wide in pixels the break of a stripe is. */
export const SNAP_GAP = 34;
/**
 * What the longest and the first step of the springs of a frame are, in seconds: a picture that paints slowly takes at most the first
 * (the frame after one that had nothing on its way).
 */
export const LONGEST_STEP = 0.05;
export const FIRST_STEP = 0.016;
/** How many milliseconds a second has: the clock of the page is in milliseconds, and the springs and the holds are in seconds. */
export const SECOND = 1000;

/**
 * The places of the end of what failed and of what was cancelled in a stripe, as shares of its length, by what the task does (OP_ADD,
 * OP_REMOVE, OP_UPDATE, OP_UPDATE_ALL): where the thread broke, and where it was cut. They are the places of a picture and say nothing
 * of how far a task had come.
 */
export const SNAP_AT = [0.56, 0.4, 0.62, 0.5];
export const CUT_AT = [0.44, 0.55, 0.36, 0.5];

/**
 * The springs of the light of the loom, which are effects springs of their own: the light of a success comes and goes in about half a
 * second (0.4 to 0.5 s above a third of its peak), and the bead that a line of vfox sends along the thread takes about a second to
 * reach the shuttle. The others are those of the motion scheme (SPRINGS, spring.ts).
 */
export const GLOW_SPRING = { damping: 1, stiffness: 100 };
export const PULSE_SPRING = { damping: 1, stiffness: 24 };

/** What a task does to its plugin, which is the story of its stripe. */
export const OP_ADD = 0;
export const OP_REMOVE = 1;
export const OP_UPDATE = 2;
export const OP_UPDATE_ALL = 3;

/**
 * The springs of the loom, by number. Each belongs to one part, so that the parts move apart from one another: the pointer's light and
 * its lean, the press, the beater, the shuttle that leaves its place, the height of the stripe that is woven, the cheer of a success and
 * the light that it brings, the wash of a failure, the stamp that it leaves and the weight that falls, the bead that a line of vfox
 * sends along the thread, and the weights, one spring each from weight0 on.
 */
export const L = {
  presence: 0,
  gazeX: 1,
  gazeY: 2,
  press: 3,
  beat: 4,
  fly: 5,
  row: 6,
  cheer: 7,
  glow: 8,
  dim: 9,
  stamp: 10,
  fall: 11,
  pulse: 12,
  weight0: 13,
} as const;

/** How many springs there are: those of the parts, and a spring for each weight that there can be. */
export const L_COUNT = L.weight0 + MAX_WEIGHTS;

/**
 * The kinds of small detail that the loom draws, which a test counts and leaves out, one at a time (leaveOut): each is in the picture, and
 * the ones that move do so on a phase of their own while the picture is awake. The loom at rest draws those that do not move.
 */
export const DETAIL = {
  wood: 0,
  texture: 1,
  folds: 2,
  sheen: 3,
  shaft: 4,
  motes: 5,
  sway: 6,
  beater: 7,
  weights: 8,
  fray: 9,
  spools: 10,
  trail: 11,
  shed: 12,
  light: 13,
  ripple: 14,
  selvedge: 15,
  tie: 16,
  lease: 17,
  badge: 18,
  seam: 19,
  fibres: 20,
  pulse: 21,
  sweep: 22,
  shimmer: 23,
  twinkle: 24,
  glow: 25,
  wash: 26,
  motif: 27,
  hem: 28,
  emblem: 29,
} as const;
export const DETAIL_COUNT = 30;

/** A value on its spring: where it is and how fast it goes. */
export interface LoomSpring {
  x: number;
  v: number;
}

/** What the events of the pointer tell the loom (watchLoom). */
export interface Look {
  /** Where the pointer was last over the picture, in pixels from its top left corner; `set` says that it was. */
  x: number;
  y: number;
  set: boolean;
  /** Whether the pointer is over the picture. */
  over: boolean;
  /**
   * Whether it presses the picture; `pressPhase` is the phase of the clock of the picture when a frame saw it press, and `pressX` and
   * `pressY` where it pressed. `seen` says that `pressPhase` is the phase of a press.
   */
  pressed: boolean;
  pressPhase: number;
  pressX: number;
  pressY: number;
  seen: boolean;
}

/** What the line under the picture says, which is built again only where what it is made of changes. */
export interface LoomFoot {
  task: number;
  operation: string;
  sdk: string;
  status: string;
  word: string;
  text: string;
  ok: boolean;
}

/** What the chip of those that wait says, built again only where how many wait, or the language, changes. */
export interface LoomChip {
  count: number;
  lang: string;
  text: string;
}

/** A size and a weight of the font of the interface. */
export interface LoomFace {
  size: number;
  weight: number;
}

/** The face of a size and a weight. */
export const loomFace = (size: number, weight: number): LoomFace => ({ size, weight });

/**
 * The icons that the loom draws, by the name that the desktop gives them (shared/icons.json), as the sprite of the page names them:
 * the filled ones, as the desktop draws every icon of its pictures (mygo/ui/picture/camera.go, `icon`). The set draws add, update and
 * refresh alike outlined and filled, so that their filled symbols are the drawings of the outlined ones, named as the desktop's files are.
 */
const ICONS: Readonly<Record<string, string>> = {
  add: "#i-add-fill",
  removePlugin: "#i-extension-off-fill",
  update: "#i-update-fill",
  refresh: "#i-refresh-fill",
  plugins: "#i-extension-fill",
  error: "#i-error-fill",
};

/**
 * The texts of the loom, measured once: for each size and weight the widths of the lines that were measured, which are dropped when
 * they would pile up (or when the font of the page is another).
 */
export class LoomTexts {
  private readonly faces: { size: number; weight: number; widths: Map<string, TextSize> }[] = [];
  private entries = 0;
  private font = "";

  /** The width and the height of `text` in `face`, remembered. */
  measure(p: Painter, text: string, face: LoomFace): TextSize {
    if (this.entries > 96 || this.faces.length > 16 || this.font !== p.res.font) {
      this.faces.length = 0;
      this.entries = 0;
      this.font = p.res.font;
    }
    let widths: Map<string, TextSize> | undefined;
    for (const known of this.faces) {
      if (known.size === face.size && known.weight === face.weight) {
        widths = known.widths;
        break;
      }
    }
    if (!widths) {
      widths = new Map();
      this.faces.push({ size: face.size, weight: face.weight, widths });
    }
    let found = widths.get(text);
    if (!found) {
      found = p.measure(text, face.size, face.weight);
      widths.set(text, found);
      this.entries++;
    }
    return found;
  }

  /** Writes `text` in `face` with its top left corner at (x, y). */
  write(p: Painter, text: string, face: LoomFace, x: number, y: number, col: Color): void {
    p.text(text, x, y, face.size, face.weight, col);
  }
}

/** What there is of a task where a stripe has none. */
export const NO_PARCEL = { task: 0, environment: "", sdk: "", version: "", status: "" } as unknown as Parcel;
const NO_COLOR: Color = { r: 0, g: 0, b: 0, a: 0 };

/** A stripe of the cloth: a task, what it does and how it stands, and the colours of its threads; or, with no task, the cloth that was woven before. */
export interface LoomRow {
  parcel: Parcel;
  known: boolean;
  shown: boolean;
  op: number;
  /** How high the stripe is, as a share of a whole one: a stripe that is woven is slim, and one that was taken out a seam. */
  h: number;
  /** The colours: the weft, with its light and its shade, and the paler tone of what was there before. */
  tone: Color;
  light: Color;
  dark: Color;
  pale: Color;
}

/** A stripe of nothing. */
export function newRow(): LoomRow {
  return { parcel: NO_PARCEL, known: false, shown: false, op: OP_ADD, h: 0, tone: NO_COLOR, light: NO_COLOR, dark: NO_COLOR, pale: NO_COLOR };
}

/** Makes `rw` a stripe of nothing again, where the stripes of the frame are put. */
export function clearRow(rw: LoomRow): void {
  rw.parcel = NO_PARCEL;
  rw.known = false;
  rw.shown = false;
  rw.op = OP_ADD;
  rw.h = 0;
  rw.tone = rw.light = rw.dark = rw.pale = NO_COLOR;
}

/** The colours of the loom in one frame, mixed from the roles of the theme once (paint). */
export interface LoomInk {
  ground: Color;
  hollow: Color;
  wood: Color;
  woodLight: Color;
  woodDark: Color;
  warp: Color;
  warpAlt: Color;
  lamp: Color;
  bright: boolean;
  stripe: Color[];
  motif: Color[];
  thread: Color;
  shadow: Color;
  weightFill: Color[];
  weightLight: Color[];
  weightShade: Color[];
}

/** How many tones the weights have. */
const WEIGHT_TONES = 4;

/** The colours of nothing, which paint mixes. */
export function newInk(): LoomInk {
  const tones = () => Array.from({ length: WEIGHT_TONES }, () => NO_COLOR);
  return {
    ground: NO_COLOR,
    hollow: NO_COLOR,
    wood: NO_COLOR,
    woodLight: NO_COLOR,
    woodDark: NO_COLOR,
    warp: NO_COLOR,
    warpAlt: NO_COLOR,
    lamp: NO_COLOR,
    bright: false,
    stripe: [],
    motif: [],
    thread: NO_COLOR,
    shadow: NO_COLOR,
    weightFill: tones(),
    weightLight: tones(),
    weightShade: tones(),
  };
}

/** One frame of the loom: where everything is and where each part that moves has come to. */
export interface LoomScene {
  s: Painting;
  st: LoomState;
  f: ActivityFrame;
  p: Painter;
  cs: Palette;
  r: Rect;
  /** The scale of the text, the energy of the picture and its clock. */
  t: number;
  e: number;
  phase: number;
  named: boolean;
  cols: number;
  x0: number;
  xEnd: number;
  cw: number;
  beamY: number;
  hangY: number;
  fellY: number;
  floorY: number;
  tieY: number;
  beaterY: number;
  rowsN: number;
  ghosts: number;
  rows: LoomRow[];
  weights: number;
  lampX: number;
  shake: number;
  grow: number;
  ink: LoomInk;
  op: number;
  pos: number;
  dir: number;
  /** The pointer: how much it is there, how hard it presses, where its light is, where it pressed, and how long ago. */
  presence: number;
  press: number;
  gazeX: number;
  gazeY: number;
  pressX: number;
  pressAge: number;
  /**
   * How far the beater is struck, how far the weights are thrown up by a success, how far the shuttle has left its place, the light of
   * a success and the wash of a failure, how far the error is stamped, how far the weight that was let go of has dropped, and how far
   * the bead has come back from the shuttle.
   */
  beat: number;
  cheer: number;
  fly: number;
  glow: number;
  dim: number;
  stamp: number;
  fall: number;
  pulse: number;
}

export class LoomState {
  readonly look: Look = { x: 0, y: 0, set: false, over: false, pressed: false, pressPhase: 0, pressX: 0, pressY: 0, seen: false };
  readonly v: LoomSpring[] = Array.from({ length: L_COUNT }, () => ({ x: 0, v: 0 }));
  /**
   * The seconds that this frame steps the springs by, the time of the frame before, whether nothing moves (less motion), whether the
   * picture is at rest (its energy is 0), and whether a spring has not come to rest. `fresh` is the set of the springs that were set going
   * in this frame, by `put` or `kick`: a picture at rest takes all the others to their targets at once, so that the last frame that it
   * draws is the same whatever touched it (the picture that falls asleep has its energy at 0 in that frame, and no frame follows it), and
   * asks for no frame for them; but what is set going in the first frame of a touch, which has no energy yet, goes on.
   */
  dt = 0;
  last: number | null = null;
  still = false;
  resting = false;
  moving = false;
  fresh = 0;
  /** The task that was shown last, whose stripe grows when another takes its place; what became of it, so that a change to a success or a failure is seen once; the last line of vfox that was seen of it. */
  task = 0;
  seenTask = false;
  failed = false;
  done = false;
  line = "";
  /** Where the shuttle was last along the stripe that it wove, and which way it went: where it leaves from when its task ends. */
  pos = 0;
  dir = 1;
  /** Whether the pointer was not over the loom in the last frame, and whether it pressed it. */
  presenceOff = false;
  pressing = false;
  /** The set of the kinds of detail that the last frame drew (DETAIL): what a test counts. */
  drawn = 0;
  /** The texts, measured once, and the strings that are built from what the parcel is, which are built when it changes. */
  readonly texts = new LoomTexts();
  readonly foot: LoomFoot = { task: 0, operation: "", sdk: "", status: "", word: "", text: "", ok: false };
  readonly chip: LoomChip = { count: 0, lang: "", text: "" };
  private readonly sdkPaths = new Map<string, number>();
  private readonly names = new Map<string, string>();
  /** The colours of the loom, mixed from the roles of the palette that `inked` is (paint). */
  ink: LoomInk = newInk();
  inked: Palette | null = null;
  /** The stripes of the cloth, which each frame puts again (collect). */
  readonly rows: LoomRow[] = Array.from({ length: LOOM_MAX_ROWS }, () => newRow());
  /** Asks for the next frame of the screen, which a spring that has not come to rest does: the element of the picture, where there is one. */
  repaint: (() => void) | null = null;

  constructor() {
    this.v[L.row].x = 1;
  }

  /**
   * Starts a frame at `now` (milliseconds): the springs move as far as the time since the last frame takes them, or go to their targets
   * at once where nothing moves (`still`) or the picture is at rest (`resting`, where its energy is 0: the loom at rest is the loom that
   * was drawn, whatever touched it).
   */
  begin(now: number, still: boolean, resting: boolean): void {
    this.dt = 0;
    if (this.last !== null) this.dt = Math.min(Math.max((now - this.last) / SECOND, 0), this.moving ? LONGEST_STEP : FIRST_STEP);
    this.last = now;
    this.still = still;
    this.resting = resting;
    this.moving = false;
    this.drawn = 0;
    this.fresh = 0;
    // The ripple of a press that is over does not stay where the clock stopped; one that is held, whose frame is the first of the
    // touch, is kept.
    if (resting && !this.look.pressed) this.look.seen = false;
  }

  /** Where spring `i` is: the spring moves towards `target` on `sp`. */
  ease(i: number, target: number, sp: Spring): number {
    const v = this.v[i];
    if (this.still || (this.resting && (this.fresh & (1 << i)) === 0)) {
      v.x = target;
      v.v = 0;
      return target;
    }
    if (v.x === target && v.v === 0) return target;
    const [x, speed] = step(sp, v.x - target, v.v, this.dt);
    if (Math.abs(x) < REST_DISTANCE && Math.abs(speed) < REST_SPEED) {
      v.x = target;
      v.v = 0;
      return target;
    }
    v.x = target + x;
    v.v = speed;
    this.moving = true;
    return v.x;
  }

  /** Sets spring `i` going from `x`, at rest, towards a target that is not `x`. */
  put(i: number, x: number): void {
    this.v[i].x = x;
    this.v[i].v = 0;
    this.fresh |= 1 << i;
  }

  /** Gives spring `i` a push of speed `v`, which it comes back from on its own spring. */
  kick(i: number, v: number): void {
    this.v[i].v += v;
    this.fresh |= 1 << i;
  }

  /** The shape of the plugin `sdk`, as the index of its avatar's outline (the shape that the shuttle carries), found once. */
  sdkPath(sdk: string): number {
    let found = this.sdkPaths.get(sdk);
    if (found !== undefined) return found;
    if (this.sdkPaths.size > MAX_SDK_PATHS) this.sdkPaths.clear();
    found = shapeOf(sdk);
    this.sdkPaths.set(sdk, found);
    return found;
  }

  /** The name of a stripe, which is cut to fit its column: built when the stripe first shows it, then kept. */
  nameOf(sdk: string): string {
    let name = this.names.get(sdk);
    if (name !== undefined) return name;
    if (this.names.size > MAX_NAMES) this.names.clear();
    name = shorten(sdk, NAME_LETTERS);
    this.names.set(sdk, name);
    return name;
  }
}

/** A spring at rest is as near to its target and as slow as this (the precision of the springs of the pictures, spring.ts). */
const REST_DISTANCE = 0.001;
const REST_SPEED = 0.01;
/** How many shapes of plugins and how many names the state keeps before it lets them go, and how many letters of a name a stripe has room for. */
const MAX_SDK_PATHS = 32;
const MAX_NAMES = 64;
const NAME_LETTERS = 16;

const states = new WeakMap<object, LoomState>();

/**
 * The state of the loom that draws on `ctx`: made at the first frame, and let go of with the canvas. The pointer that moves over the
 * picture tells it where it is, and when it presses (watchLoom).
 */
export function loomStateOf(ctx: object): LoomState {
  let state = states.get(ctx);
  if (!state) {
    state = new LoomState();
    states.set(ctx, state);
    watchLoom(ctx, state);
  }
  return state;
}

/**
 * Has the pointer that moves over the element that holds the canvas, and that presses it, tell the loom where it is and that it
 * pressed: the light follows it, the threads near it lean away from it and the weights towards it, and a press makes the beater strike
 * and a ripple go through the threads. Without an element the loom still draws, with a breeze that passes along the loose warp.
 */
export function watchLoom(ctx: object, state: LoomState): void {
  const canvas = (ctx as { canvas?: HTMLCanvasElement }).canvas;
  if (!canvas || typeof canvas.addEventListener !== "function") return;
  // The element of the picture holds the canvas, and it is that which takes the pointer when a press begins (Picture captures it), so
  // that the end of a press is heard there and not on the canvas.
  const host = canvas.parentElement ?? canvas;
  state.repaint = () => (host as Partial<{ invalidate(): void }>).invalidate?.();
  const at = (event: PointerEvent) => {
    const box = host.getBoundingClientRect();
    state.look.x = event.clientX - box.left;
    state.look.y = event.clientY - box.top;
    state.look.set = true;
  };
  host.addEventListener("pointermove", (event) => {
    if (!(event as PointerEvent).isPrimary) return;
    at(event as PointerEvent);
    state.look.over = true;
  });
  host.addEventListener("pointerenter", (event) => {
    at(event as PointerEvent);
    state.look.over = true;
  });
  // The light stays where the pointer left it while it fades.
  host.addEventListener("pointerleave", () => {
    state.look.over = false;
  });
  host.addEventListener("pointerdown", (event) => {
    const pointer = event as PointerEvent;
    if (!pointer.isPrimary || pointer.button !== 0) return;
    at(pointer);
    state.look.over = true;
    state.look.pressed = true;
    state.look.pressX = state.look.x;
    state.look.pressY = state.look.y;
  });
  const up = () => {
    state.look.pressed = false;
  };
  host.addEventListener("pointerup", up);
  host.addEventListener("pointercancel", up);
  host.addEventListener("lostpointercapture", up);
}

/** The kinds of detail that the loom leaves out, as bits of 1 << DETAIL.kind: none, but in a test. */
export const loomOff = { mask: 0 };

/** Has the loom leave out the kinds of detail of `mask` (bits of 1 << DETAIL.kind), or none again without one: for a test, which sees what each adds. */
export function leaveOut(mask = 0): void {
  loomOff.mask = mask;
}

/** Says whether the loom draws the kind of detail `k`. */
export function loomDrawn(k: number): boolean {
  return (loomOff.mask & (1 << k)) === 0;
}

/** Says whether the loom draws the kind of detail `k`, and notes that this frame does. */
export function has(sc: LoomScene, k: number): boolean {
  if (!loomDrawn(k)) return false;
  sc.st.drawn |= 1 << k;
  return true;
}

/** sin(2π · phase · hz + offset): where a thing that sways by the clock of the picture is. */
export function sine(phase: number, hz: number, offset: number): number {
  return Math.sin(2 * Math.PI * phase * hz + offset);
}

/** A number from 0 to 1 that `i` and `salt` make, the same in every frame and on the desktop: what each of the many threads has of its own (its strength, its place, its length). */
export function hash(i: number, salt: number): number {
  let x = (Math.imul(i, 2654435761) ^ Math.imul(salt, 2246822519)) >>> 0;
  x = (x ^ (x >>> 16)) >>> 0;
  x = Math.imul(x, 0x7feb352d) >>> 0;
  x = (x ^ (x >>> 15)) >>> 0;
  x = Math.imul(x, 0x846ca68b) >>> 0;
  x = (x ^ (x >>> 16)) >>> 0;
  return (x >>> 8) / (1 << 24);
}

/** A bump that is 1 at 0 and 0 from `radius` on, smooth between. */
export function bell(d: number, radius: number): number {
  if (d >= radius) return 0;
  const k = 1 - (d / radius) * (d / radius);
  return k * k;
}

/** `v` held between `low` and `high`. */
export function clamp(v: number, low: number, high: number): number {
  return Math.min(Math.max(v, low), high);
}

/** The smooth step of `u`, held between 0 and 1. */
export function smooth(u: number): number {
  u = clamp(u, 0, 1);
  return u * u * (3 - 2 * u);
}

/** 1 where `on`, else 0. */
export const flag = (on: boolean): number => (on ? 1 : 0);

/** The rectangle at (x, y), w by h. */
export const loomRect = (x: number, y: number, w: number, h: number): Rect => ({ x, y, w, h });

/**
 * The shadow of a rounded rectangle, offset by (dx, dy) and blurred by `blur`, with the rectangle grown by `spread` on every side
 * first, as the glow of the pointer is the shadow of a box of 2 by 2 that is grown to a disc (the canvas has no spread of its own).
 */
export function shadow(p: Painter, r: Rect, radius: number, dx: number, dy: number, blur: number, spread: number, col: Color): void {
  if (spread === 0) {
    p.shadow(r, radius, dx, dy, blur, col);
    return;
  }
  p.shadow({ x: r.x - spread, y: r.y - spread, w: r.w + 2 * spread, h: r.h + 2 * spread }, radius + spread, dx, dy, blur, col);
}

/** Draws an icon of the interface, by the name that the desktop gives it, centred at (x, y). */
export function icon(p: Painter, name: string, x: number, y: number, size: number, col: Color): void {
  p.icon(ICONS[name], x, y, size, col);
}

/** Fills the shape of the avatars with the index `shape`, centred at (x, y), turned by `rotation` radians. */
export function shapeAt(p: Painter, shape: number, x: number, y: number, size: number, rotation: number, col: Color): void {
  p.shape(p.res.outline(shape), x, y, size, rotation, col);
}

/** Where the cell of stripe `i` begins. */
export function rowY(sc: LoomScene, i: number): number {
  return sc.hangY + i * ROW_HEIGHT;
}

/** How high stripe `i` is, as a share of a whole one: that of the stripe that is shown is on its spring. */
export function heightOf(sc: LoomScene, i: number): number {
  if (sc.rows[i].shown) return clamp(sc.grow, 0, 1.2);
  return sc.rows[i].h;
}

/** Where the weight `i` hangs, the middle of the threads that it holds. */
export function weightX(sc: LoomScene, i: number): number {
  return sc.x0 + (sc.cw * (i + 0.5)) / sc.weights;
}

/** The number of the weight that a failure lets go of: the one in the middle. */
export function fallen(sc: LoomScene): number {
  return Math.trunc(sc.weights / 2);
}

/**
 * Writes `text` in `face` with its middle at the height `y` and its x where `align` (0 starts there, 0.5 is centred, 1 ends there) puts
 * it, kept between `left` and `right` and cut to fit, as Painting.text does, without measuring the line again for each frame.
 */
export function write(sc: LoomScene, text: string, face: LoomFace, x: number, y: number, align: number, col: Color, left: number, right: number): void {
  const texts = sc.st.texts;
  let { w, h } = texts.measure(sc.p, text, face);
  while (w > right - left && Array.from(text).length > 4) {
    text = shorten(text, Array.from(text).length - 2);
    ({ w, h } = texts.measure(sc.p, text, face));
  }
  texts.write(sc.p, text, face, Math.max(Math.min(x - w * align, right - w), left), y - h / 2, col);
}
