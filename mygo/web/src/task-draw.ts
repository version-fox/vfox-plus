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

// What is drawn of a task (docs/en/dev/design-system.md#the-tasks-and-the-dock), on a 2D canvas, as the desktop and the phone app draw it
// (mygo/ui/pages: taskwave.go, taskstages.go, taskmark.go):
//
//   - the wave: a wavy line whose amplitude and speed follow how far the task has come, with a bead that rides it at its head in a light of its own,
//     and small motes that leave the bead and drift back along the line;
//   - the row of the stages of an installation: a shape of Material 3 Expressive for each stage, which fill in turn, the one that the installation is at
//     breathing, the one where it failed in the colour of the failure;
//   - the mark: a disc that says how the task stands in a face of its own, and sends two rings of light out of it as the task succeeds and shakes as it fails.
//
// Each part is a class that keeps what it moves between frames (springs, the clock of what it turns) and draws one frame of it: draw() takes the
// frame (the canvas, the colours, the time and the clock of the part) and what the task is, and says whether anything still moves, which the
// element that hosts it answers with the frames that it needs. They know no page: a test draws them on a recording context.
//
// A frame allocates nothing while the part is at rest or in its steady motion: it builds its paths on the context itself, reuses its buffers, and
// asks for the style of a colour or a gradient that was made before. (A spring that moves allocates the two numbers that it steps to, as does the
// clock of awake.ts for its pulse: both end with the motion.) The light of the bead and of the rings is a radial gradient of a unit radius,
// scaled by a transform, and so is made once for each colour.

import type { TaskStatus } from "./api";
import type { Pulse } from "./awake";
import { type Color, type Palette } from "./color";
import { position } from "./motion";
import { SPRINGS, step, type Spring } from "./spring";
import {
  checkDrawn,
  failedAt,
  FIRST_STEP,
  LONGEST_STEP,
  markPop,
  reachOf,
  RING_DELAY,
  RING_SPAN,
  ringAt,
  shakeAt,
  STAGE_COUNT,
  STAGE_GAP,
  STAGE_SIZE,
  STAGE_STEP,
  stageFill,
  stageIndex,
  TASK_SHAKE_REACH,
  unit,
  WAVE_AMPLITUDE,
  WAVE_FLOOR,
  WAVE_GAP,
  WAVE_GLOW,
  WAVE_GLOW_SWELL,
  WAVE_LENGTH,
  WAVE_STROKE,
  waveAmplitudeOf,
  waveSpeedOf,
  type Ring,
} from "./task-motion";
import { FITTED_OUTLINES, STAGE_MORPHS, STAGE_OUTLINES } from "./task-shapes";

const TAU = 2 * Math.PI;

// ---------------------------------------------------------------------------------------------------------------------
// What a task is, to what is drawn of it

/** What the parts draw of a task: how it stands, the stage that an installation said it reached, and how far its download has come (negative where it does not say). */
export interface Look {
  status: TaskStatus;
  stage?: string;
  progress: number;
}

// ---------------------------------------------------------------------------------------------------------------------
// Colours

/** A colour as 0xRRGGBB: what is mixed and kept by the frames, which no object stands for. */
export type Rgb = number;

export const pack = (color: Color): Rgb => ((color.r & 255) << 16) | ((color.g & 255) << 8) | (color.b & 255);

/** The colour between `a` and `b`, with `t` from 0 (a) to 1 (b): each channel rounded, as mixColor of the desktop does. */
export function mixRgb(a: Rgb, b: Rgb, t: number): Rgb {
  const k = t < 0 ? 0 : t > 1 ? 1 : t;
  const red = Math.floor((a >> 16) + (((b >> 16) & 255) - ((a >> 16) & 255)) * k + 0.5);
  const green = Math.floor(((a >> 8) & 255) + (((b >> 8) & 255) - ((a >> 8) & 255)) * k + 0.5);
  const blue = Math.floor((a & 255) + ((b & 255) - (a & 255)) * k + 0.5);
  return (red << 16) | (green << 8) | blue;
}

/** Whether the colours of a palette are those of a dark theme: the surface is dark. */
export function darkOf(cs: Palette): boolean {
  const { r, g, b } = cs.surface;
  return 0.299 * r + 0.587 * g + 0.114 * b < 128;
}

/** The roles of the colours of the page that the parts draw with. */
export class Colours {
  readonly primary: Rgb;
  readonly error: Rgb;
  readonly secondaryContainer: Rgb;
  readonly errorContainer: Rgb;
  readonly outlineVariant: Rgb;
  readonly surfaceContainerHighest: Rgb;
  readonly primaryContainer: Rgb;
  readonly onSurfaceVariant: Rgb;
  readonly onPrimary: Rgb;
  readonly onErrorContainer: Rgb;
  readonly tertiary: Rgb;
  /** The page is dark: its light is less bright. */
  readonly dark: boolean;

  constructor(cs: Palette) {
    this.primary = pack(cs.primary);
    this.error = pack(cs.error);
    this.secondaryContainer = pack(cs.secondaryContainer);
    this.errorContainer = pack(cs.errorContainer);
    this.outlineVariant = pack(cs.outlineVariant);
    this.surfaceContainerHighest = pack(cs.surfaceContainerHighest);
    this.primaryContainer = pack(cs.primaryContainer);
    this.onSurfaceVariant = pack(cs.onSurfaceVariant);
    this.onPrimary = pack(cs.onPrimary);
    this.onErrorContainer = pack(cs.onErrorContainer);
    this.tertiary = pack(cs.tertiary);
    this.dark = darkOf(cs);
  }
}

const BLACK: Rgb = 0x000000;
const WHITE: Rgb = 0xffffff;

// ---------------------------------------------------------------------------------------------------------------------
// The brush

/** The kinds of the soft light, each a radial gradient of the unit radius whose centre is the colour of the light. */
type Light = 0 | 1 | 2;
/** The light of the bead of the wave, a glow that is dimmer at its edge and has none beyond. */
export const GLOW: Light = 0;
/** The ring of light that goes out of a mark that succeeded: nothing inside, a bright edge, nothing beyond. */
export const RING: Light = 1;
/** The glow of a mark that failed. */
export const FLASH: Light = 2;

/** The most colours that a brush keeps the style of: more than a colour that fades makes in a task. */
const KEPT = 256;

/**
 * What draws on a context: the styles of the colours, the soft lights and the shapes. It keeps what it made, so that the frames of a part that rests make
 * nothing new, and sets what it draws with before each stroke or fill, because the state of a context is not what the last stroke left it as.
 */
export class Brush {
  /** The pixels of the canvas for each pixel of what is drawn, and where the box of the part is on the canvas, in pixels of the canvas. */
  scale = 1;
  left = 0;
  top = 0;
  private readonly names = new Map<number, string>();
  private readonly lights = new Map<number, CanvasGradient>();
  private readonly shadows: string[] = [];
  /** How many gradients and styles were made, which the tests count to see that a frame at rest makes none. */
  made = 0;

  constructor(readonly ctx: CanvasRenderingContext2D) {}

  /** Clears the canvas, which is `width` by `height` pixels, and puts what is drawn on it: the box of the part at (left, top) of it, in the pixels of the page, `scale` times. */
  begin(width: number, height: number, scale: number, left: number, top: number): void {
    const { ctx } = this;
    this.scale = scale;
    this.left = left;
    this.top = top;
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.globalAlpha = 1;
    ctx.clearRect(0, 0, width, height);
    this.home();
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
  }

  /** Puts the transform back to that of the box of the part. */
  private home(): void {
    this.ctx.setTransform(this.scale, 0, 0, this.scale, this.left * this.scale, this.top * this.scale);
  }

  /** The style of a colour. */
  style(rgb: Rgb): string {
    let text = this.names.get(rgb);
    if (text === undefined) {
      if (this.names.size >= KEPT) this.names.clear();
      text = "#" + (rgb | 0x1000000).toString(16).slice(1);
      this.names.set(rgb, text);
      this.made++;
    }
    return text;
  }

  /** What a shadow of `alpha` is, as the colour of the shadow of the context: in hundredths, which are all that the eye tells apart. */
  private tint(alpha: number): string {
    const at = Math.round(unit(alpha) * 100);
    return (this.shadows[at] ??= `rgba(0,0,0,${at / 100})`);
  }

  fill(rgb: Rgb, alpha: number): void {
    this.ctx.globalAlpha = alpha;
    this.ctx.fillStyle = this.style(rgb);
  }

  stroke(rgb: Rgb, alpha: number, width: number): void {
    const { ctx } = this;
    ctx.globalAlpha = alpha;
    ctx.strokeStyle = this.style(rgb);
    ctx.lineWidth = width;
  }

  /** A disc of `radius` at (x, y). */
  disc(x: number, y: number, radius: number, rgb: Rgb, alpha: number): void {
    if (!(radius > 0) || !(alpha > 0)) return;
    const { ctx } = this;
    this.fill(rgb, alpha);
    ctx.beginPath();
    ctx.arc(x, y, radius, 0, TAU);
    ctx.fill();
  }

  /** A rectangle with corners of `radius`, as far as they fit it. */
  round(x: number, y: number, w: number, h: number, radius: number, rgb: Rgb, alpha: number): void {
    if (!(w > 0) || !(h > 0) || !(alpha > 0)) return;
    const { ctx } = this;
    const k = Math.min(Math.max(radius, 0), w / 2, h / 2);
    this.fill(rgb, alpha);
    ctx.beginPath();
    ctx.moveTo(x + k, y);
    ctx.arcTo(x + w, y, x + w, y + h, k);
    ctx.arcTo(x + w, y + h, x, y + h, k);
    ctx.arcTo(x, y + h, x, y, k);
    ctx.arcTo(x, y, x + w, y, k);
    ctx.closePath();
    ctx.fill();
  }

  /** A line with round ends, of the width and colour given. */
  line(x1: number, y1: number, x2: number, y2: number, width: number, rgb: Rgb, alpha: number): void {
    if (!(alpha > 0)) return;
    const { ctx } = this;
    this.stroke(rgb, alpha, width);
    ctx.beginPath();
    ctx.moveTo(x1, y1);
    ctx.lineTo(x2, y2);
    ctx.stroke();
  }

  /**
   * The soft light of kind `light` and colour `rgb` out of (x, y), as far as `radius`, as bright as `alpha` at its brightest. It is a gradient of the unit
   * radius, which the transform puts where it is and makes as large as it is, so that a gradient is made once for each colour and kind.
   */
  glow(light: Light, rgb: Rgb, x: number, y: number, radius: number, alpha: number): void {
    if (!(radius > 0) || !(alpha > 0)) return;
    const { ctx } = this;
    const key = light * 0x1000000 + rgb;
    let gradient = this.lights.get(key);
    if (gradient === undefined) {
      gradient = this.makeLight(light, rgb);
      this.lights.set(key, gradient);
      this.made++;
    }
    ctx.globalAlpha = alpha;
    ctx.fillStyle = gradient;
    const s = this.scale;
    ctx.setTransform(s * radius, 0, 0, s * radius, (this.left + x) * s, (this.top + y) * s);
    ctx.fillRect(-1, -1, 2, 2);
    this.home();
  }

  private makeLight(light: Light, rgb: Rgb): CanvasGradient {
    const gradient = this.ctx.createRadialGradient(0, 0, 0, 0, 0, 1);
    const red = (rgb >> 16) & 255;
    const green = (rgb >> 8) & 255;
    const blue = rgb & 255;
    const at = (alpha: number) => `rgba(${red},${green},${blue},${alpha})`;
    if (light === RING) {
      // Nothing inside of seven tenths of the way out, a bright edge at nine tenths, and nothing beyond (taskmark.go: light).
      gradient.addColorStop(0, at(0));
      gradient.addColorStop(0.7, at(0));
      gradient.addColorStop(0.9, at(1));
      gradient.addColorStop(1, at(0));
    } else if (light === FLASH) {
      gradient.addColorStop(0, at(1));
      gradient.addColorStop(1, at(0));
    } else {
      // The light of the bead: as bright as it is at its middle, and a soft falloff that is nothing at its edge, in the steps of a bell.
      for (const [offset, alpha] of GLOW_PROFILE) gradient.addColorStop(offset, at(alpha));
    }
    return gradient;
  }

  /** Has what is filled next cast a soft shadow of `alpha`, `dy` lower than it and blurred by `blur`, as the disc of the mark does; `shadowOff` ends it. */
  shadowOn(alpha: number, dy: number, blur: number): void {
    const { ctx } = this;
    ctx.shadowColor = this.tint(alpha);
    ctx.shadowOffsetX = 0;
    ctx.shadowOffsetY = dy * this.scale;
    ctx.shadowBlur = blur * this.scale;
  }

  shadowOff(): void {
    const { ctx } = this;
    ctx.shadowColor = "rgba(0,0,0,0)";
    ctx.shadowBlur = 0;
    ctx.shadowOffsetY = 0;
  }

  /**
   * Fills the shape of the unit square that `flat` holds the `count` curves of, `side` pixels wide at its middle (x, y) and turned by `rotation`
   * (kit.AppendShape of the desktop: the same arithmetic).
   */
  shape(flat: ArrayLike<number>, count: number, x: number, y: number, side: number, rotation: number, rgb: Rgb, alpha: number): void {
    if (!(side > 0) || !(alpha > 0)) return;
    const { ctx } = this;
    const a = side * Math.cos(rotation);
    const b = side * Math.sin(rotation);
    this.fill(rgb, alpha);
    ctx.beginPath();
    for (let i = 0; i < count; i++) {
      const o = i * 8;
      if (i === 0) ctx.moveTo(x + (flat[o] - 0.5) * a - (flat[o + 1] - 0.5) * b, y + (flat[o] - 0.5) * b + (flat[o + 1] - 0.5) * a);
      ctx.bezierCurveTo(
        x + (flat[o + 2] - 0.5) * a - (flat[o + 3] - 0.5) * b,
        y + (flat[o + 2] - 0.5) * b + (flat[o + 3] - 0.5) * a,
        x + (flat[o + 4] - 0.5) * a - (flat[o + 5] - 0.5) * b,
        y + (flat[o + 4] - 0.5) * b + (flat[o + 5] - 0.5) * a,
        x + (flat[o + 6] - 0.5) * a - (flat[o + 7] - 0.5) * b,
        y + (flat[o + 6] - 0.5) * b + (flat[o + 7] - 0.5) * a,
      );
    }
    ctx.closePath();
    ctx.fill();
  }
}

/**
 * The falloff of the light of the bead, from its middle (0) to its edge (1), as offsets and shares of its brightness: the half of a bell, a tenth of the way
 * from the middle to the edge as wide as the light is, which has gone to nothing at the edge so that nothing of it is cut off.
 */
const GLOW_PROFILE: readonly (readonly [number, number])[] = [
  [0, 1],
  [0.2, 0.9],
  [0.4, 0.64],
  [0.6, 0.36],
  [0.8, 0.13],
  [1, 0],
];

// ---------------------------------------------------------------------------------------------------------------------
// The shapes of the stages, as flat lists of curves

/** A shape, or a morph between two, as the numbers of its curves in a row: eight for each. */
export interface Flat {
  readonly count: number;
  readonly numbers: Float64Array;
}

interface Table {
  outlines: Flat[];
  fitted: Flat[];
  morphs: ({ start: Flat; end: Flat } | null)[][];
  /** The most curves that a morph has. */
  widest: number;
}

function flatOf(cubics: readonly (readonly number[])[]): Flat {
  const numbers = new Float64Array(cubics.length * 8);
  cubics.forEach((cubic, index) => numbers.set(cubic, index * 8));
  return { count: cubics.length, numbers };
}

let table: Table | null = null;

/** The shapes of the stages as flat lists of curves, made once. */
export function shapeTable(): Table {
  if (table) return table;
  const morphs = STAGE_MORPHS.map((row) => row.map((morph) => (morph ? { start: flatOf(morph.start), end: flatOf(morph.end) } : null)));
  table = {
    outlines: STAGE_OUTLINES.map(flatOf),
    fitted: FITTED_OUTLINES.map(flatOf),
    morphs,
    widest: Math.max(...morphs.flat().map((morph) => morph?.start.count ?? 0)),
  };
  return table;
}

/** The curves of a morph at `progress`, from 0 (its start) to 1 (its end), in `into`: shapes.Morph.AsCubics, with no list made. */
export function blend(start: Flat, end: Flat, progress: number, into: Float64Array): void {
  const k = unit(progress);
  const n = start.count * 8;
  for (let i = 0; i < n; i++) into[i] = (1 - k) * start.numbers[i] + k * end.numbers[i];
}

// ---------------------------------------------------------------------------------------------------------------------
// The springs of a part, frame by frame

/** A value on its spring: where it is, how fast it goes, and whether it was given a place yet (the first target is where it starts). */
export class Sprung {
  constructor(
    public x = 0,
    public v = 0,
    public set = false,
  ) {}
}

/** A spring is at rest within a thousandth of its target moving slower than a hundredth (kit.Spring.Step of the desktop). */
const REST_DISTANCE = 0.001;
const REST_VELOCITY = 0.01;

/**
 * Steps the springs of a drawing, frame by frame: `begin` starts a frame, `to` moves a value one step towards its target on a spring. A frame that
 * comes after a long rest, or from a display that paints slowly, moves them by no more than the frame of a display (50 ms where they were moving, 16 ms
 * where they were not), so that they do not jump.
 */
export class Ticker {
  /** The time of the last frame, in milliseconds; none before the first. */
  last = Number.NaN;
  /** The seconds that this frame steps the springs by. */
  dt = 0;
  /** Everything goes to its target at once, as with less motion, and `moving` says that a value moved in this frame. */
  still = false;
  moving = false;

  begin(now: number, still: boolean): void {
    this.dt = 0;
    if (!Number.isNaN(this.last)) this.dt = Math.min(Math.max(now - this.last, 0), this.moving ? LONGEST_STEP : FIRST_STEP) / 1000;
    this.last = now;
    this.still = still;
    this.moving = false;
  }

  /** Moves `value` towards `target` on `spring`, as far as the frame takes it, and gives where it is. */
  to(value: Sprung, target: number, spring: Spring): number {
    if (!value.set) {
      value.x = target;
      value.v = 0;
      value.set = true;
      return target;
    }
    if (value.x === target && value.v === 0) return target;
    if (this.still) {
      value.x = target;
      value.v = 0;
      return target;
    }
    const [distance, velocity] = step(spring, value.x - target, value.v, this.dt);
    if (Math.abs(distance) < REST_DISTANCE && Math.abs(velocity) < REST_VELOCITY) {
      value.x = target;
      value.v = 0;
    } else {
      value.x = target + distance;
      value.v = velocity;
      this.moving = true;
    }
    return value.x;
  }
}

/** The scale and the turn of a shape that breathes, which `breathe` writes: kit.Breath of the desktop, with no object made. */
export interface Breathing {
  scale: number;
  turn: number;
}

const SWELL = 3.6;
const FLUTTER = 1.37;
const DRIFT = 5.3;
const WOBBLE = 2.1;
const BREATH_SCALE = 0.06;
const BREATH_TURN = (3 * Math.PI) / 180;

/** How large and how turned a shape that breathes is, at `energy` from 0 to 1 and `phase` seconds: the numbers of breath() of motion.ts, written into `into`. */
export function breathe(energy: number, phase: number, into: Breathing): Breathing {
  const e = Math.min(Math.max(energy, 0), 1);
  if (!(e > 0)) {
    into.scale = 1;
    into.turn = 0;
    return into;
  }
  const swell = 0.5 + 0.5 * (0.78 * Math.sin((TAU * phase) / SWELL) + 0.22 * Math.sin((TAU * phase) / FLUTTER + 1.1));
  const drift = 0.7 * Math.sin((TAU * phase) / DRIFT + 0.8) + 0.3 * Math.sin((TAU * phase) / WOBBLE);
  into.scale = 1 + BREATH_SCALE * e * swell;
  into.turn = BREATH_TURN * e * drift;
  return into;
}

// ---------------------------------------------------------------------------------------------------------------------
// A frame

/** What a part draws a frame with. */
export interface Frame {
  brush: Brush;
  colours: Colours;
  /** The box of the part, in pixels of the page: what it draws is placed in it, and its light goes beyond. */
  width: number;
  height: number;
  /** Nothing moves: the person asks for less motion. */
  still: boolean;
  /** The time of the frame, in milliseconds. */
  now: number;
  /** The clock of the part: how awake it is, and the time that its motion runs by. */
  pulse: Pulse;
}

// ---------------------------------------------------------------------------------------------------------------------
// The wave

/** The motes that leave the bead: how far each drifts back along the line, at what pace (the share of the clock of the wave) and how far into its way it is as the clock begins. */
const MOTES: readonly { reach: number; pace: number; seed: number }[] = [
  { reach: 46, pace: 0.31, seed: 0.0 },
  { reach: 62, pace: 0.23, seed: 0.37 },
  { reach: 78, pace: 0.17, seed: 0.64 },
  { reach: 54, pace: 0.27, seed: 0.86 },
];

/** How far apart the points of the line are, and how much lower and higher the line of its shadow and of its light are. */
const LINE_STEP = 2;
const LOWER = 1.5;
const UPPER = -0.95;
/** The light on the line, in the light and in the dark. */
const GLINT_LIGHT = 0.34;
const GLINT_DARK = 0.22;

/** How far from the middle of the line the wave is at x: a sine of the wavelength, run along by `phase`. A wave of no fixed length dies out at both its ends. */
function wavy(height: number, x: number, begin: number, end: number, taper: boolean, phase: number): number {
  const y = height * Math.sin((TAU * x) / WAVE_LENGTH - phase);
  if (!taper || end <= begin) return y;
  const u = (x - begin) / (end - begin);
  return y * Math.sin(Math.PI * Math.min(Math.max(u, 0), 1));
}

/** The wave of a task, and the bead and motes that ride it. */
export class WaveDraw {
  /** How far the line is covered (from 0 to 1), the share of the amplitude that it has, how much of it is the colour of a failure, and how bright the light of the bead is. */
  readonly head = new Sprung(0, 0, true);
  readonly share = new Sprung(0, 0, true);
  readonly bad = new Sprung();
  readonly glow = new Sprung();
  readonly ticker = new Ticker();
  /** How many wavelengths the wave has run, and the clock that it was stepped to. */
  offset = 0;
  was = 0;
  private ys = new Float64Array(0);

  /** Draws a frame of the wave; whether any spring of it still moves. */
  draw(frame: Frame, look: Look): boolean {
    const { brush, colours, pulse, still } = frame;
    const { ctx } = brush;
    const tk = this.ticker;
    tk.begin(frame.now, still);

    const running = look.status === "running";
    const known = look.progress >= 0;
    const progress = look.status === "succeeded" ? 1 : look.progress;
    // Where the line is covered to, how high its waves are, and how much of it is the colour of a failure.
    let covered = 0;
    let share = 0;
    switch (look.status) {
      case "running":
      case "failed":
      case "cancelled":
        if (known) covered = unit(progress);
        share = waveAmplitudeOf(progress);
        share = running ? Math.max(share, WAVE_FLOOR) : share * 0.5;
        break;
      case "succeeded":
        covered = 1;
        break;
    }
    const head = tk.to(this.head, covered, SPRINGS.defaultSpatial);
    const amplitude = tk.to(this.share, share, SPRINGS.defaultEffects);
    const failure = tk.to(this.bad, look.status === "failed" ? 1 : 0, SPRINGS.defaultEffects);
    const light = tk.to(this.glow, running ? 1 : 0, SPRINGS.slowEffects);
    // With less motion the clock of the part says nothing moves, whatever it was given.
    const energy = still ? 0 : pulse.energy;
    const clock = still ? 0 : pulse.phase;

    // The wave runs along the line with the clock of the part, as fast as the progress says: the offset adds up what the clock moved since the last frame.
    if (still) {
      this.offset = 0;
      this.was = clock;
    } else {
      this.offset += (clock - this.was) * waveSpeedOf(progress);
      this.was = clock;
    }
    this.offset -= Math.floor(this.offset);

    const primary = mixRgb(colours.primary, colours.error, failure);
    const track = mixRgb(colours.secondaryContainer, colours.errorContainer, failure);
    const glint = colours.dark ? GLINT_DARK : GLINT_LIGHT;

    const round = WAVE_STROKE / 2;
    const width = frame.width;
    const cy = frame.height / 2;
    const height = WAVE_AMPLITUDE * amplitude * (1 + 0.25 * energy);
    const taper = running && !known;

    let from = 0;
    let to = width * head;
    if (taper) {
      // Work that does not say how far it has come is a stretch of wave that sweeps the line to and fro, and swells and dies at its ends.
      const centre = 0.5 + 0.34 * Math.sin(TAU * clock * 0.2);
      from = width * (centre - 0.18);
      to = width * (centre + 0.18);
      if (still) {
        from = width * 0.32;
        to = width * 0.68;
      }
    }
    const has = to - from > round;

    // The track that the wave has yet to cover, and the stop at its end. The stretch of wave of work that does not say how far it has come has track on both its sides.
    if (look.status !== "succeeded") {
      if (taper && from - WAVE_GAP > WAVE_STROKE) brush.line(round, cy, from - WAVE_GAP - round, cy, WAVE_STROKE, track, 1);
      const after = has ? to + WAVE_GAP : 0;
      if (width - after > WAVE_STROKE) brush.line(after + round, cy, width - round, cy, WAVE_STROKE, track, 1);
      brush.disc(width - round, cy, 1, primary, 1);
    }
    if (!has) return tk.moving;

    // The line, with the shadow under it and the light on its upper edge, which are the same line a little lower and higher.
    const phase = this.offset * TAU;
    const begin = from + round;
    const end = Math.max(begin, to - round);
    const points = Math.ceil((end - begin) / LINE_STEP) + 1;
    if (this.ys.length < points) this.ys = new Float64Array(Math.max(points, this.ys.length * 2));
    const ys = this.ys;
    for (let i = 0; i < points; i++) ys[i] = wavy(height, Math.min(begin + LINE_STEP * i, end), begin, end, taper, phase);
    this.trace(ctx, ys, points, begin, end, cy + LOWER);
    brush.stroke(BLACK, 0.09 + 0.07 * energy, WAVE_STROKE + 1);
    ctx.stroke();
    this.trace(ctx, ys, points, begin, end, cy);
    brush.stroke(primary, 1, WAVE_STROKE);
    ctx.stroke();
    if (amplitude > 0.02 || energy > 0.02) {
      this.trace(ctx, ys, points, begin, end, cy + UPPER);
      brush.stroke(WHITE, glint, 1.1);
      ctx.stroke();
    }

    // The motes leave the bead one after the other, and drift back along the line, rising a little and going dim, each on a clock of its own.
    if (!still && light > 0.01 && energy > 0.02) {
      for (const mote of MOTES) {
        let u = mote.seed + clock * mote.pace;
        u -= Math.floor(u);
        const x = to - round - u * mote.reach;
        if (x < from + round) continue;
        const rise = 4 * u * (1 - u) * 5;
        const y = cy + wavy(height, x, begin, end, taper, phase) - rise - 1;
        const size = 1.3 + 1.1 * (1 - u);
        brush.disc(x, y, size, primary, Math.pow(1 - u, 1.4) * 0.85 * energy * light);
      }
    }

    // The bead that rides the wave at its head, in its light: a glow, and the bead on a shadow of its own.
    if (light > 0.01) {
      const hx = to - round;
      const hy = cy + wavy(height, to - round, begin, end, taper, phase);
      const glow = WAVE_GLOW + WAVE_GLOW_SWELL * energy;
      const bead = 4.2 + 0.8 * energy;
      brush.glow(GLOW, primary, hx, hy, bead + beadReach(glow), 0.5 * light * beadLight(bead, glow));
      brush.disc(hx, hy + 1.6, bead + 1, BLACK, 0.18 * light);
      brush.disc(hx, hy, bead, primary, 1);
      brush.round(hx - bead * 0.5, hy - bead * 0.62, bead * 0.7, bead * 0.5, bead * 0.25, WHITE, glint);
    }
    return tk.moving;
  }

  /** Begins the path of the line at the height `y`: its points are those of `ys`, from `begin` to `end` as far apart as LINE_STEP. */
  private trace(ctx: CanvasRenderingContext2D, ys: Float64Array, points: number, begin: number, end: number, y: number): void {
    ctx.beginPath();
    for (let i = 0; i < points; i++) {
      const x = Math.min(begin + LINE_STEP * i, end);
      if (i === 0) ctx.moveTo(x, y + ys[i]);
      else ctx.lineTo(x, y + ys[i]);
    }
    // A line of no length is a dot, which its round ends draw.
    if (end === begin) ctx.lineTo(end + 0.01, y);
  }
}

/**
 * How far the light of the bead goes out past the bead, in pixels, where `glow` is the radius of its light: the desktop makes it a shadow of no offset that is blurred
 * by twice that radius, a bell that is as wide as the radius, and the light of it that is left beyond 1.6 of the radius is less than a fiftieth.
 */
export function beadReach(glow: number): number {
  return 1.6 * glow;
}

/** How bright the light of the bead is at its middle, as a share of the colour: the bell that the blur of the desktop makes of a disc of the radius of the bead, by the radius of the light. */
export function beadLight(bead: number, glow: number): number {
  return 1 - Math.exp(-(bead * bead) / (2 * glow * glow));
}

/** How far the light of the bead of the wave goes out of the box of the wave at most, at full energy, in pixels. */
export const WAVE_LIGHT_REACH = Math.ceil(4.2 + 0.8 + beadReach(WAVE_GLOW + WAVE_GLOW_SWELL));

/**
 * The room that a canvas has around the box of the part that it draws, in pixels, for the light that goes beyond it: that of the bead of the wave (which the box
 * of the wave, with the room that the desktop gives it, would cut off), and that of the rings and the motes of the mark, which go out to twice its radius.
 */
export const WAVE_ROOM = 24;
export const STAGES_ROOM = 4;
export const markRoom = (size: number): number => Math.ceil(size * 0.65);

/** How much lower than the disc of the mark its shadow falls, and how far it is blurred, in pixels of the page (the shadow of an elevated surface, as the desktop has it). */
export const MARK_SHADOW_DY = 1.2;
export const MARK_SHADOW_BLUR = 2.6;

/**
 * The room that the canvas of a mark needs while it rests, and nothing moves or goes out of it: its shadow is all that it has beyond its box, as far as it can be seen
 * (three deviations of the blur, which is twice the deviation, and the offset), where `markRoom` is for the rings and the motes. A list of a hundred tasks has a mark for
 * each, at rest nearly all of them, so a mark that rests has a canvas of this room, and one that is touched, or that moves, has that of `markRoom` while it does.
 */
export const MARK_REST_ROOM = Math.ceil(MARK_SHADOW_DY + 1.5 * MARK_SHADOW_BLUR);

// ---------------------------------------------------------------------------------------------------------------------
// The row of the stages

/** The row of the stages of an installation. */
export class StagesDraw {
  readonly fill: Sprung[] = Array.from({ length: STAGE_COUNT }, () => new Sprung());
  readonly held = new Float64Array(STAGE_COUNT);
  readonly ticker = new Ticker();
  private readonly breathing: Breathing = { scale: 1, turn: 0 };
  /** Where the row aims at, and when it began to, in milliseconds. */
  reach = -1;
  changed = 0;

  /** Draws a frame of the row; whether any shape of it still moves. */
  draw(frame: Frame, look: Look): boolean {
    const { brush, colours, pulse, still } = frame;
    const tk = this.ticker;
    tk.begin(frame.now, still);
    const shapes = shapeTable();

    const reach = reachOf(look.status, look.stage, look.progress);
    if (reach !== this.reach) {
      // Each shape keeps aiming at where it was until its turn comes.
      for (let i = 0; i < STAGE_COUNT; i++) this.held[i] = stageFill(i, Math.max(this.reach, 0));
      this.reach = reach;
      this.changed = frame.now;
    }
    const since = frame.now - this.changed;
    if (since < STAGE_STEP * STAGE_COUNT && !still) tk.moving = true;
    const failed = look.status === "failed";
    const active = look.status === "running" && reach < STAGE_COUNT ? Math.trunc(reach) : -1;

    const cy = frame.height / 2;
    const energy = still ? 0 : pulse.energy;
    const clock = still ? 0 : pulse.phase;
    for (let i = 0; i < STAGE_COUNT; i++) {
      let target = stageFill(i, reach);
      if (since < i * STAGE_STEP && !still) target = this.held[i];
      let fill = tk.to(this.fill[i], target, SPRINGS.fastSpatial);
      const x = i * (STAGE_SIZE + STAGE_GAP) + STAGE_SIZE / 2;
      const y = cy;
      const outline = shapes.outlines[i];
      // The shape sways while the row is touched, each on a clock of its own.
      const sway = 0.14 * energy * Math.sin(TAU * (clock * 0.55 + i * 0.29));
      brush.shape(outline.numbers, outline.count, x, y, STAGE_SIZE, sway, colours.outlineVariant, 0.5);
      if (fill <= 0.01) continue;
      let colour = colours.primary;
      if (failed && i === failedAt(reach)) {
        colour = colours.error;
        fill = 1;
      }
      // A shape that has begun to fill is already a shape: it grows from a third of its size.
      let scale = 0.3 + 0.7 * fill;
      let turnBy = sway;
      if (i === active && !still) {
        // The stage that the installation is at breathes.
        const breath = breathe(energy, clock + i * 0.7, this.breathing);
        scale *= breath.scale;
        turnBy = sway + breath.turn;
      }
      const filled = Math.min(fill, 1);
      brush.shape(outline.numbers, outline.count, x, y + 1.1, STAGE_SIZE * scale, turnBy, BLACK, 0.2 * filled);
      brush.shape(outline.numbers, outline.count, x, y, STAGE_SIZE * scale, turnBy, colour, 1);
      // The light on its upper edge.
      if (fill > 0.3) {
        const side = STAGE_SIZE * 0.3 * filled;
        brush.round(x - side * 1.25, y - side * 1.5, side, side * 0.75, side * 0.3, WHITE, 0.4 * filled);
      }
    }
    return tk.moving;
  }
}

// ---------------------------------------------------------------------------------------------------------------------
// The mark

/** The share of the clock of the mark that the shape in its ring turns by. */
const TURN_RATE = 1.1;

/** The mark of a task: a disc that says how the task stands, a face for each state. */
export class MarkDraw {
  readonly queue = new Sprung();
  readonly run = new Sprung();
  readonly ok = new Sprung();
  readonly bad = new Sprung();
  readonly cancel = new Sprung();
  readonly ring = new Sprung();
  /** How far the shape has morphed to that of its stage, on its spring. */
  readonly morph = new Sprung();
  readonly ticker = new Ticker();
  private readonly breathing: Breathing = { scale: 1, turn: 0 };
  private readonly rings: Ring = { radius: 1, alpha: 0 };
  private blended = new Float64Array(0);
  /** How the task stood in the last frame, the time that it began to (none for a mark that was made so, which is at rest in it), the shape that the mark has and the one it morphs from. */
  status: TaskStatus | null = null;
  changed = Number.NaN;
  stage = 0;
  from = 0;
  /** How far the shape has turned, in radians, and the clock that it was stepped to. */
  turn = 0;
  was = 0;
  /** Seconds since the task changed, as the last frame had them: 1e6 for a mark that is at rest. */
  since = 1e6;

  /** Whether something happens to the mark that wants the frames of the screen: what the rings and the shake need. */
  get happening(): boolean {
    return this.since < RING_SPAN + RING_DELAY;
  }

  /** Draws a frame of the mark; whether any spring of it still moves. */
  draw(frame: Frame, look: Look): boolean {
    const { brush, colours, pulse, still } = frame;
    const tk = this.ticker;
    tk.begin(frame.now, still);

    // What happened to the task, and how long ago: a task that was made in its state has nothing that happened.
    if (this.status === null) {
      this.status = look.status;
      this.stage = this.from = stageIndex(look.stage);
      this.morph.x = 1;
      this.morph.set = true;
    } else if (look.status !== this.status) {
      this.status = look.status;
      this.changed = frame.now;
    }
    this.since = 1e6;
    if (!Number.isNaN(this.changed) && !still) this.since = (frame.now - this.changed) / 1000;
    const stage = stageIndex(look.stage);
    if (stage !== this.stage) {
      this.from = this.stage;
      this.stage = stage;
      this.morph.x = 0;
      this.morph.v = 0;
      this.morph.set = true;
    }
    const morphed = tk.to(this.morph, 1, SPRINGS.fastSpatial);

    const queue = tk.to(this.queue, look.status === "queued" ? 1 : 0, SPRINGS.defaultEffects);
    const run = tk.to(this.run, look.status === "running" ? 1 : 0, SPRINGS.defaultEffects);
    const ok = tk.to(this.ok, look.status === "succeeded" ? 1 : 0, SPRINGS.defaultEffects);
    const bad = tk.to(this.bad, look.status === "failed" ? 1 : 0, SPRINGS.defaultEffects);
    const cancel = tk.to(this.cancel, look.status === "cancelled" ? 1 : 0, SPRINGS.defaultEffects);
    const filled = tk.to(this.ring, look.progress >= 0 ? unit(look.progress) : 0, SPRINGS.defaultSpatial);
    const energy = still ? 0 : pulse.energy;
    const clock = still ? 0 : pulse.phase;
    if (still) {
      this.turn = 0;
      this.was = clock;
    } else {
      this.turn += (clock - this.was) * TURN_RATE;
      this.was = clock;
    }

    let disc = mixRgb(colours.surfaceContainerHighest, colours.primaryContainer, run);
    disc = mixRgb(disc, colours.primary, ok);
    disc = mixRgb(disc, colours.errorContainer, bad);

    const since = this.since;
    // Once what happened to the task is over the mark is as large as it is and its check is whole, which the springs say within a hundred thousandth.
    const over = since >= RING_SPAN + RING_DELAY;
    const radius = (Math.min(frame.width, frame.height) / 2) * (over ? 1 : markPop(since));
    let dx = 0;
    if (look.status === "failed" && since < 1) dx = TASK_SHAKE_REACH * shakeAt(since);
    const cx = frame.width / 2 + dx;
    const cy = frame.height / 2;

    // The light that goes out of a task that succeeded, under the disc: a glow, then two rings that set off one after the other, and the motes.
    if (since < RING_SPAN + RING_DELAY) {
      if (look.status === "succeeded") this.light(brush, colours, cx, cy, radius, since);
      else if (look.status === "failed") this.flash(brush, colours, cx, cy, radius, since);
    }

    const raised = Math.min(ok + bad + 0.6 * run, 1);
    if (raised > 0.001) brush.shadowOn(0.24 * raised, MARK_SHADOW_DY, MARK_SHADOW_BLUR);
    brush.disc(cx, cy, radius, disc, 1);
    if (raised > 0.001) brush.shadowOff();
    // The light on the upper edge of the disc: two soft fills, one inside the other.
    if (raised > 0.01) {
      const light = 0.11 * raised;
      brush.round(cx - radius * 0.74, cy - radius * 0.9, radius * 1.1, radius * 0.78, radius * 0.38, WHITE, light);
      brush.round(cx - radius * 0.6, cy - radius * 0.8, radius * 0.72, radius * 0.46, radius * 0.23, WHITE, light);
    }

    const swayed = 0.1 * energy * Math.sin(TAU * clock * 0.6);
    if (queue > 0.01) this.hourglass(brush, cx, cy, radius, swayed, colours.onSurfaceVariant, queue);
    if (cancel > 0.01) this.slashed(brush, cx, cy, radius, colours.onSurfaceVariant, cancel);
    if (run > 0.01) this.running(brush, colours, cx, cy, radius, morphed, filled, look.progress >= 0, energy, clock, run);
    if (ok > 0.01) this.check(brush, cx, cy, radius, over ? 1 : checkDrawn(since), colours.onPrimary, ok);
    if (bad > 0.01) this.exclamation(brush, cx, cy, radius, colours.onErrorContainer, bad);
    return tk.moving;
  }

  /** What goes out of a mark that succeeded: two rings that follow one another, and six motes, each on a delay of its own. */
  private light(brush: Brush, colours: Colours, cx: number, cy: number, radius: number, since: number): void {
    for (let i = 0; i < 2; i++) {
      const ring = ringAt(since, i === 1, this.rings);
      if (ring.alpha <= 0.01) continue;
      brush.glow(RING, colours.primary, cx, cy, radius * ring.radius * 1.12, ring.alpha * (0.62 - 0.22 * i));
    }
    for (let i = 0; i < 6; i++) {
      const t = since - 0.03 * i;
      if (t <= 0 || t >= RING_SPAN) continue;
      const way = position(SPRINGS.slowSpatial, t);
      const angle = (i * Math.PI) / 3 + 0.35;
      const distance = radius * (1.1 + 0.9 * way * (0.82 + 0.12 * (i % 3)));
      brush.disc(cx + distance * Math.cos(angle), cy + distance * Math.sin(angle), 1.9 * (1 - way), i % 2 === 1 ? colours.tertiary : colours.primary, 1 - way);
    }
  }

  /** The red glow of a task that failed, which goes dim as its mark shakes. */
  private flash(brush: Brush, colours: Colours, cx: number, cy: number, radius: number, since: number): void {
    const ring = ringAt(since, false, this.rings);
    if (ring.alpha <= 0.01) return;
    brush.glow(FLASH, colours.error, cx, cy, radius * ring.radius * 1.05, 0.42 * ring.alpha);
  }

  /** The glyph of a task that waits: an hourglass, which sways while the mark is touched. */
  private hourglass(brush: Brush, cx: number, cy: number, radius: number, sway: number, rgb: Rgb, alpha: number): void {
    const { ctx } = brush;
    const sin = Math.sin(sway);
    const cos = Math.cos(sway);
    const u = radius * 0.36;
    brush.stroke(rgb, alpha, 1.7);
    ctx.beginPath();
    for (let i = 0; i < HOURGLASS.length; i += 2) {
      const px = HOURGLASS[i];
      const py = HOURGLASS[i + 1];
      const x = cx + (px * cos - py * sin) * u;
      const y = cy + (px * sin + py * cos) * u;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.closePath();
    ctx.stroke();
  }

  /** The glyph of a task that was cancelled: a circle with a slash. */
  private slashed(brush: Brush, cx: number, cy: number, radius: number, rgb: Rgb, alpha: number): void {
    const { ctx } = brush;
    const r = radius * 0.42;
    brush.stroke(rgb, alpha, 1.7);
    ctx.beginPath();
    ctx.arc(cx, cy, r, 0, TAU);
    ctx.moveTo(cx - r * 0.7, cy + r * 0.7);
    ctx.lineTo(cx + r * 0.7, cy - r * 0.7);
    ctx.stroke();
  }

  /** The check of a task that succeeded, as much of it as `drawn` says, from 0 to 1, of its length. */
  private check(brush: Brush, cx: number, cy: number, u: number, drawn: number, rgb: Rgb, alpha: number): void {
    if (!(drawn > 0)) return;
    const { ctx } = brush;
    const ax = CHECK[0];
    const ay = CHECK[1];
    const bx = CHECK[2];
    const by = CHECK[3];
    const ex = CHECK[4];
    const ey = CHECK[5];
    const first = Math.hypot(bx - ax, by - ay);
    const second = Math.hypot(ex - bx, ey - by);
    const reach = Math.min(drawn, 1) * (first + second);
    brush.stroke(rgb, alpha, 2.5);
    ctx.beginPath();
    ctx.moveTo(cx + ax * u, cy + ay * u);
    if (reach <= first) {
      const k = reach / first;
      ctx.lineTo(cx + (ax + (bx - ax) * k) * u, cy + (ay + (by - ay) * k) * u);
    } else {
      const k = (reach - first) / second;
      ctx.lineTo(cx + bx * u, cy + by * u);
      ctx.lineTo(cx + (bx + (ex - bx) * k) * u, cy + (by + (ey - by) * k) * u);
    }
    ctx.stroke();
  }

  /** The glyph of a task that failed: an exclamation mark. */
  private exclamation(brush: Brush, cx: number, cy: number, u: number, rgb: Rgb, alpha: number): void {
    brush.line(cx, cy - 0.42 * u, cx, cy + 0.08 * u, 2.5, rgb, alpha);
    brush.disc(cx, cy + 0.4 * u, 1.4, rgb, alpha);
  }

  /**
   * The face of a task that runs: the ring that fills as the download comes, or a stretch of it that turns where it does not say how far it has come, and in it
   * the shape of the stage, turning, breathing and morphing into the next.
   */
  private running(brush: Brush, colours: Colours, cx: number, cy: number, radius: number, morphed: number, filled: number, known: boolean, energy: number, phase: number, alpha: number): void {
    const { ctx } = brush;
    const ring = radius - 2.2;
    let from = -Math.PI / 2;
    let sweep = TAU * filled;
    if (!known) {
      from = -Math.PI / 2 + this.turn * 1.3;
      sweep = Math.PI * 0.62;
    }
    if (sweep > 0.02) {
      brush.stroke(colours.primary, alpha, 2.2);
      ctx.beginPath();
      ctx.arc(cx, cy, ring, from, from + sweep);
      ctx.stroke();
    }
    const breath = breathe(energy, phase, this.breathing);
    const shapes = shapeTable();
    const side = radius * 1.02 * breath.scale;
    let shape: Flat = shapes.fitted[this.stage];
    let numbers: ArrayLike<number> = shape.numbers;
    if (this.from !== this.stage && morphed < 0.999) {
      const morph = shapes.morphs[this.from][this.stage]!;
      if (this.blended.length < shapes.widest * 8) this.blended = new Float64Array(shapes.widest * 8);
      blend(morph.start, morph.end, morphed, this.blended);
      shape = morph.start;
      numbers = this.blended;
    }
    brush.shape(numbers, shape.count, cx, cy, side, this.turn + breath.turn, colours.primary, alpha);
  }
}

/** The points of the hourglass, in units of its glyph: the corners of its two triangles, which meet at its waist. */
const HOURGLASS: readonly number[] = [-0.62, -1, 0.62, -1, 0.12, 0, 0.62, 1, -0.62, 1, -0.12, 0];
/** The points of the check, in the radius of the mark: where it begins, its corner and its end. */
const CHECK: readonly number[] = [-0.36, 0.02, -0.12, 0.27, 0.38, -0.25];
