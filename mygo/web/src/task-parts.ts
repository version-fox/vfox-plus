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

// The parts of a task on the page (docs/en/dev/design-system.md#the-tasks-and-the-dock): the mark, the row of the stages and the wave, each an
// element that draws on a canvas of its own (task-draw.ts), awake on touch (awake.ts) as the desktop's are (mygo/ui/pages/taskkit.go).
//
//   - `PartLoop` asks for the frames of one part. It asks for none while the part is at rest and nothing is moving in it, for frames of the clock
//     (30 a second) while the part is awake, and for frames of the screen while a spring moves or something happens that wants them (the rings of
//     a mark, the shake). A page that is hidden, a window that lost the focus and a part that is out of the window stop it at once; a person who
//     asks for less motion gets the part drawn once, still, each time that it changes.
//   - `RowTouches` has what touches a row (the pointer over it, a key, the wheel, the keyboard focus that comes into it) touch every part of it
//     together, and `touchesOf` keeps one for each row, which a part finds by the row that it is in.
//   - `Part` is one part as a whole: its look, its box, its loop and its canvas. It knows no page, so that a test can drive it on a recording
//     context; the elements below give it the page. Its canvas holds pixels only where they are seen: a part that is out of the window gives them
//     back, and a mark that rests (nearly every mark of a list) has a canvas that is as large as its shadow needs, and takes the room for its
//     light only for the less than a second that light goes out of it, so that a list of a hundred tasks holds a few hundred kilobytes.
//   - `<vfox-task-mark>`, `<vfox-task-stages>` and `<vfox-task-wave>` are the elements: what a task is goes by their attributes, and the
//     templates that make them (`taskMark`, `taskStages`, `taskWave`) say it. The mark and the stages are pictures, hidden from assistive
//     technology: the words of the row say what they show. The wave is the progress bar of the task, and keeps its role and its name.
//
// Everything that this file loads is safe where there is no page (the tests of the pages that import it run in Node): the elements extend the
// element of the page where there is one, and are defined only where the page can define them.

import { html, nothing } from "lit-html";
import { ifDefined } from "lit-html/directives/if-defined.js";
import type { Task } from "./api";
import { Awake, browserHost, touches, WEB_TAIL, type AwakeHost, type Pulse, type Touch, type Touchable } from "./awake";
import { readPalette } from "./color";
import { SPRINGS } from "./spring";
import { px, springFrames, timeOf } from "./spring-frames";
import { Brush, Colours, markRoom, MARK_REST_ROOM, MarkDraw, StagesDraw, STAGES_ROOM, WAVE_ROOM, WaveDraw, type Frame, type Look } from "./task-draw";
import { AFTERGLOW, reachOf, rowShakeAt, SHAKE_KICKS, SHAKE_STEP, STAGES_HEIGHT, STAGES_WIDTH, unit, WAVE_HEIGHT } from "./task-motion";
import { motionChoice, onThemeChange } from "./theme";
import { lessMotion } from "./transition";

// ---------------------------------------------------------------------------------------------------------------------
// The frames of a part

/** What a part says after it has drawn a frame: whether something moves in it that wants the frames of the screen, and not those of the clock. */
export type Paint = (pulse: Pulse, now: number, still: boolean) => boolean;

/**
 * Asks for the frames of one part, of the clock `clock` that says how awake it is. The frames come at the rate of the clock while the part is
 * awake, and at the rate of the screen while the last of them said that something moves; none comes at rest, and none while the part is not seen.
 */
export class PartLoop implements Touchable {
  /** How many frames were painted, which the tests count. */
  frames = 0;
  private frame: number | null = null;
  private lastPainted = -Infinity;
  /** Whether the last frame said that something moves. */
  private fast = false;
  /** Whether something changed since the last frame, which the next one shows. */
  private dirty = true;
  private seen = true;
  private watching: (() => void) | null = null;
  private readonly onFrame = (now: number): void => this.tick(now);

  constructor(
    readonly clock: Awake,
    private readonly paint: Paint,
    private readonly host: AwakeHost,
  ) {}

  /** Whether the loop follows the page: a part that is not connected asks for no frame. */
  get connected(): boolean {
    return this.watching !== null;
  }

  /** Whether a frame is asked for and not yet painted. */
  get scheduled(): boolean {
    return this.frame !== null;
  }

  /** Starts to follow the page: its visibility and focus, and how it moves. */
  connect(): void {
    if (this.watching) return;
    this.watching = this.host.watch(() => this.changed());
    this.changed();
  }

  /** Stops following the page and asks for no frame. */
  disconnect(): void {
    this.watching?.();
    this.watching = null;
    this.cancel();
  }

  poke(kind: Touch): void {
    this.clock.poke(kind, this.host.now());
    this.wake();
  }

  hold(kind: Touch, on: boolean): void {
    this.clock.hold(kind, on, this.host.now());
    this.wake();
  }

  /** What the part shows changed: it is drawn again at the next frame of the screen. */
  invalidate(): void {
    this.dirty = true;
    this.wake();
  }

  /** Says whether the part is in the window; one that is not draws nothing, and is drawn again when it is back. */
  show(on: boolean): void {
    if (on === this.seen) return;
    this.seen = on;
    if (on) this.invalidate();
    else this.cancel();
  }

  /** Asks for the next frame if the part needs one, and for none otherwise. */
  wake(): void {
    if (this.frame !== null || !this.watching || !this.seen || this.host.away()) return;
    if (this.dirty || this.fast || (!this.host.reduced() && this.clock.awake(this.host.now()))) this.ask();
  }

  // The page was hidden or shown, the window lost the focus or got it, or the person changed how the page moves or what colours it has.
  private changed(): void {
    const away = this.host.away();
    this.clock.pause(away, this.host.now());
    if (away) {
      this.cancel();
      return;
    }
    this.dirty = true;
    this.wake();
  }

  private ask(): void {
    this.frame = this.host.requestFrame(this.onFrame);
  }

  private cancel(): void {
    if (this.frame !== null) this.host.cancelFrame(this.frame);
    this.frame = null;
  }

  private tick(now: number): void {
    this.frame = null;
    if (!this.seen || this.host.away()) return;
    const still = this.host.reduced();
    if (!still && !this.dirty && !this.fast && now - this.lastPainted < 1000 / this.clock.rate - 4) {
      // The screen draws more often than the clock asks: this frame goes by.
      this.ask();
      return;
    }
    // With less motion the part is drawn as a finished composition, and asks for no frame after it.
    const pulse = this.clock.advance(now, still);
    this.dirty = false;
    this.lastPainted = now;
    this.frames++;
    // Nothing moves where the person asks for less motion, whatever the part says.
    this.fast = this.paint(pulse, now, still) && !still;
    if (this.fast || (!still && pulse.awake)) this.ask();
  }
}

// ---------------------------------------------------------------------------------------------------------------------
// What touches a row

/** The parts of one row (or of the card of the dock), which what touches it wakes together. */
export class RowTouches implements Touchable {
  private readonly parts = new Set<Touchable>();

  /** Has a part touched with the row; returns what takes it away. */
  add(part: Touchable): () => void {
    this.parts.add(part);
    return () => void this.parts.delete(part);
  }

  /** How many parts the row has. */
  get size(): number {
    return this.parts.size;
  }

  poke(kind: Touch): void {
    for (const part of this.parts) part.poke(kind);
  }

  hold(kind: Touch, on: boolean): void {
    for (const part of this.parts) part.hold(kind, on);
  }

  /**
   * Has what touches `row` touch its parts: the pointer that is over it or moves over it, a key, the wheel, and the keyboard focus that comes
   * to what it holds (`focusin`, as `focus` does not rise from a button to its row). Returns what takes the handlers away.
   */
  attach(row: HTMLElement): () => void {
    const stop = touches(row, this);
    const focus = () => this.poke("key");
    row.addEventListener("focusin", focus, { passive: true });
    return () => {
      stop();
      row.removeEventListener("focusin", focus);
    };
  }
}

/** What a row of the list or the card of the dock says that it is, for the parts that it holds. */
export const TOUCH_ROW = "[data-touch]";

const rows = new WeakMap<Element, RowTouches>();

/** The touches of `row`, which have what touches it attached the first time that they are asked for, and never again. */
export function touchesOf(row: HTMLElement): RowTouches {
  let own = rows.get(row);
  if (!own) {
    own = new RowTouches();
    own.attach(row);
    rows.set(row, own);
  }
  return own;
}

// ---------------------------------------------------------------------------------------------------------------------
// A part

/** What a part is drawn by. */
export interface Drawn {
  draw(frame: Frame, look: Look): boolean;
  /** Whether something happens to the part that wants the frames of the screen, such as the rings of a mark. */
  readonly happening?: boolean;
}

/** The canvas that a part draws on. */
export interface Surface {
  /** How many pixels the canvas has, across and down. */
  readonly width: number;
  readonly height: number;
  context(): CanvasRenderingContext2D | null;
  /** Gives the canvas the pixels of a box of `width` by `height` pixels of the page with `room` around it, at `density` of them to one. */
  fit(width: number, height: number, room: number, density: number): void;
  /** Gives the pixels back, and keeps where the canvas lies on the page: the next `fit` takes them again. */
  release(): void;
}

/** What a part needs of its page. */
export interface PartEnv {
  host: AwakeHost;
  /** The colours of the page now. */
  colours(): Colours;
  /** How many pixels of the screen there are to a pixel of the page. */
  density(): number;
}

/** The looks of a task that two are the same of. */
const sameLook = (a: Look, b: Look): boolean => a.status === b.status && a.stage === b.stage && a.progress === b.progress;

/** One part of a task, whole: what a task looks like, the box that it is drawn in, the clock that wakes it and the canvas that it is drawn on. */
export class Part {
  readonly loop: PartLoop;
  look: Look = { status: "queued", progress: -1 };
  width = 0;
  height = 0;
  /** What is done where the task fails: the row of a task that fails shakes. A part that is made in the state of failure has no failure to answer. */
  failed: (() => void) | null = null;
  private brush: Brush | null = null;
  private started = false;
  /** What every frame is drawn with, which one object keeps so that a frame makes none. */
  private frame: Frame | null = null;
  /** Whether the last frame had something move in it, and whether something happened in it that puts light out of its box (the last of which has the canvas its wide room). */
  private moving = false;
  private lit = false;

  /**
   * `room` says how much of the canvas lies beyond each side of the box for the light of the part, and `signature` what of the look of the task
   * touches the part when it changes: its status, or for the stages how far the installation has come. `rest`, where the part has it, is the room
   * that the canvas needs while the part rests: what is drawn then goes less far out of the box than its light does.
   */
  constructor(
    readonly drawn: Drawn,
    private readonly room: (width: number, height: number) => number,
    private readonly signature: (look: Look) => string | number,
    private readonly surface: Surface,
    private readonly env: PartEnv,
    private readonly rest: ((width: number, height: number) => number) | null = null,
  ) {
    this.loop = new PartLoop(new Awake({ tail: WEB_TAIL, entrance: 0 }), (pulse, now, still) => this.paint(pulse, now, still), env.host);
  }

  /** Begins to follow the page, and wakes for its entrance. */
  start(): void {
    if (this.started) return;
    this.started = true;
    this.loop.connect();
    this.loop.hold("state", this.look.status === "running");
    this.loop.poke("entrance");
  }

  /** Stops at once, asks for no frame, and holds no pixels. */
  stop(): void {
    this.started = false;
    this.loop.disconnect();
    this.surface.release();
  }

  /**
   * Says whether the part is in the window, or near it. One that is not draws nothing and holds no pixels: a list of a hundred tasks has a canvas for each
   * row, and only those that are in or near the window have a picture in it. It is drawn again, from the state that it is in, where it is back.
   */
  show(on: boolean): void {
    this.loop.show(on);
    if (!on) this.surface.release();
  }

  /** What the task looks like now. A task that runs holds the part awake, and a change of its state touches it. */
  set(look: Look): void {
    const before = this.look;
    if (sameLook(look, before)) return;
    this.look = look;
    this.loop.hold("state", look.status === "running");
    if (this.started && this.signature(look) !== this.signature(before)) this.loop.poke("state");
    this.loop.invalidate();
    if (this.started && before.status !== "failed" && look.status === "failed") this.failed?.();
  }

  /** The size of the box that the part is drawn in, in pixels of the page. */
  resize(width: number, height: number): void {
    if (width === this.width && height === this.height) return;
    this.width = width;
    this.height = height;
    this.loop.invalidate();
  }

  private paint(pulse: Pulse, now: number, still: boolean): boolean {
    const { width, height } = this;
    if (!(width > 0 && height > 0)) return false;
    const wide = this.room(width, height);
    const near = this.rest?.(width, height) ?? wide;
    // What a part draws beyond the room that it has at rest is its light, and it goes out of the box only while something happens in the part: the rings of a mark that
    // succeeded, the flash and the shake of one that failed. Awake or not, the rest of the time what it draws lies close around the box, and so does its canvas, which is what
    // a list of a hundred tasks has a hundred of. A frame that turns out to need the other room than the one that it was drawn in is drawn again in that, before anything is
    // shown: no time passes between the two, so the springs stand where they stood, and the canvas never shows light that was cut off, or no picture at all.
    const room = !still && this.lit ? wide : near;
    if (!this.render(pulse, now, still, room)) return false;
    const right = !still && this.lit ? wide : near;
    if (right !== room) this.render(pulse, now, still, right);
    return this.moving || this.lit;
  }

  /** Draws a frame on a canvas with `room` around the box of the part, and notes what moves and what happens in it; false where the canvas gives no context. */
  private render(pulse: Pulse, now: number, still: boolean, room: number): boolean {
    const { width, height, surface } = this;
    const density = this.env.density();
    // The canvas has its size before it has a context, so that it never holds the pixels of the 300 by 150 that a canvas is made with.
    surface.fit(width, height, room, density);
    const ctx = surface.context();
    if (!ctx) return false;
    const brush = (this.brush ??= new Brush(ctx));
    const colours = this.env.colours();
    const frame = (this.frame ??= { brush, colours, width, height, still, now, pulse });
    frame.brush = brush;
    frame.colours = colours;
    frame.width = width;
    frame.height = height;
    frame.still = still;
    frame.now = now;
    frame.pulse = pulse;
    brush.begin(surface.width, surface.height, density, room, room);
    this.moving = this.drawn.draw(frame, this.look);
    this.lit = this.drawn.happening === true;
    return true;
  }
}

/** The mark of a task: a disc `size` pixels across, in the light that rings out of it as the task ends well. */
export function markPart(surface: Surface, env: PartEnv): Part {
  return new Part(new MarkDraw(), (width, height) => markRoom(Math.min(width, height)), (look) => look.status, surface, env, () => MARK_REST_ROOM);
}

/** The row of the stages of an installation, which a stage that the installation reaches touches. */
export function stagesPart(surface: Surface, env: PartEnv): Part {
  return new Part(new StagesDraw(), () => STAGES_ROOM, (look) => reachOf(look.status, look.stage, look.progress), surface, env);
}

/** The wave of a task. */
export function wavePart(surface: Surface, env: PartEnv): Part {
  return new Part(new WaveDraw(), () => WAVE_ROOM, (look) => look.status, surface, env);
}

// ---------------------------------------------------------------------------------------------------------------------
// What stays for a moment

/** What a timer is to a `Linger`: the page's, or that of a test. */
export interface Clock {
  set(run: () => void, ms: number): unknown;
  clear(timer: unknown): void;
}

/**
 * Keeps what a task shows while it runs (how far it has come) for `hold` milliseconds after it stopped (Linger of the desktop's mygo/ui/pages): the
 * wave and the stages are there as the task ends, while its mark rings the check or shakes, and fold away after. `follow` says how the task stands
 * each time that its row is drawn; `holds` says whether what it shows is still there; `changed` is called when the time is up, to draw the row
 * again. A task that was never seen to run does not linger, and with less motion what the task shows goes at once. No timer runs at rest.
 */
export class Linger {
  private readonly running = new Set<number>();
  private readonly timers = new Map<number, unknown>();

  constructor(
    private readonly clock: Clock,
    private readonly changed: () => void,
    private readonly still: () => boolean,
    readonly hold = AFTERGLOW,
  ) {}

  /** Notes that the task `id` runs, or does not. */
  follow(id: number, running: boolean): void {
    if (running) {
      this.running.add(id);
      this.release(id);
      return;
    }
    if (!this.running.delete(id)) return;
    if (this.still()) return;
    this.release(id);
    this.timers.set(
      id,
      this.clock.set(() => {
        this.timers.delete(id);
        this.changed();
      }, this.hold),
    );
  }

  /** Whether what the task shows is still there after it stopped. */
  holds(id: number): boolean {
    return this.timers.has(id);
  }

  /** Forgets a task that is gone, and its timer. */
  forget(id: number): void {
    this.running.delete(id);
    this.release(id);
  }

  /** How many tasks are kept for a moment: the timers that run. */
  get size(): number {
    return this.timers.size;
  }

  private release(id: number): void {
    if (!this.timers.has(id)) return;
    this.clock.clear(this.timers.get(id));
    this.timers.delete(id);
  }
}

// ---------------------------------------------------------------------------------------------------------------------
// The page

const DENSITY_LIMIT = 3;
const REDUCE = "(prefers-reduced-motion: reduce)";

let reduceQuery: MediaQueryList | null | undefined;

/** Whether the person asks for less motion, as `lessMotion` of transition.ts says it, with the query kept so that a frame makes none. */
function reduced(): boolean {
  const chosen = motionChoice();
  if (chosen !== "system") return chosen === "reduced";
  if (reduceQuery === undefined) reduceQuery = globalThis.matchMedia?.(REDUCE) ?? null;
  return reduceQuery?.matches ?? false;
}

let shared: AwakeHost | null = null;

/**
 * The host that the parts of the page share: one set of listeners for the visibility of the page, the focus of the window and what the person
 * asks of the motion and the colours, which tell every part, whatever their number.
 */
export function pageHost(): AwakeHost {
  if (shared) return shared;
  const base = browserHost(reduced);
  const listeners = new Set<() => void>();
  let stops: (() => void)[] = [];
  const notify = () => {
    for (const listener of [...listeners]) listener();
  };
  shared = {
    ...base,
    watch(changed) {
      listeners.add(changed);
      if (!stops.length) {
        const query = globalThis.matchMedia?.(REDUCE);
        query?.addEventListener?.("change", notify);
        stops = [base.watch(notify), onThemeChange(notify), () => query?.removeEventListener?.("change", notify)];
      }
      return () => {
        listeners.delete(changed);
        if (listeners.size) return;
        for (const stop of stops) stop();
        stops = [];
      };
    },
  };
  return shared;
}

let colours: Colours | null = null;
// The colours of the page are read again when they change, which comes before the parts are told (they are told by a listener made after this one).
onThemeChange(() => (colours = null));

/** The colours that the parts draw with: those of the page, in the light, the dark or the tint that it has. */
export function pageColours(): Colours {
  if (!colours) {
    const style = getComputedStyle(document.documentElement);
    colours = new Colours(readPalette((property) => style.getPropertyValue(property)));
  }
  return colours;
}

let own: PartEnv | null = null;
let injected: PartEnv | null = null;

/** Has the parts that are made from now on use `env` in place of the page's own, as the tests that have no page do; none gives the page's back. */
export function usePartEnv(env: PartEnv | null): void {
  injected = env;
}

/** What the parts of the page draw by. */
function partEnv(): PartEnv {
  return (injected ??
    (own ??= {
      host: pageHost(),
      colours: pageColours,
      density: () => Math.min(window.devicePixelRatio || 1, DENSITY_LIMIT),
    }));
}

/** The pixels of a page that a canvas has, and the place where its element finds them. */
export class CanvasSurface implements Surface {
  private ctx: CanvasRenderingContext2D | null = null;
  private room = Number.NaN;
  private across = Number.NaN;
  private down = Number.NaN;

  constructor(readonly canvas: HTMLCanvasElement) {}

  get width(): number {
    return this.canvas.width;
  }

  get height(): number {
    return this.canvas.height;
  }

  context(): CanvasRenderingContext2D | null {
    return (this.ctx ??= this.canvas.getContext("2d"));
  }

  release(): void {
    // A canvas that was never drawn on holds nothing. One that was keeps its place and its size on the page (the style of its element), and has no pixels
    // of its own until it is fitted again: the context is the same, and what it was set to is set again by every frame.
    if (!this.ctx) return;
    if (this.canvas.width !== 0) this.canvas.width = 0;
    if (this.canvas.height !== 0) this.canvas.height = 0;
  }

  fit(width: number, height: number, room: number, density: number): void {
    const pixelsAcross = Math.max(Math.round((width + 2 * room) * density), 1);
    const pixelsDown = Math.max(Math.round((height + 2 * room) * density), 1);
    if (this.canvas.width !== pixelsAcross) this.canvas.width = pixelsAcross;
    if (this.canvas.height !== pixelsDown) this.canvas.height = pixelsDown;
    // The canvas is as large as its pixels say, and lies over the box of its element with the room around it, which the light goes into.
    if (width !== this.across || height !== this.down || room !== this.room) {
      this.across = width;
      this.down = height;
      this.room = room;
      const { style } = this.canvas;
      style.left = style.top = -room + "px";
      style.width = width + 2 * room + "px";
      style.height = height + 2 * room + "px";
    }
  }
}

// What the elements extend: the element of the page where there is one, and a bare class where there is none.
const Base = (typeof HTMLElement === "undefined" ? class {} : HTMLElement) as unknown as typeof HTMLElement;

/** The statuses that a task has, which `status` of an element says. */
const STATUSES: readonly string[] = ["queued", "running", "succeeded", "failed", "cancelled"];

/** What the attributes of an element say that the task looks like. */
export function lookOf(element: Pick<Element, "getAttribute">): Look {
  const status = element.getAttribute("status") ?? "";
  const progress = Number.parseFloat(element.getAttribute("progress") ?? "");
  return {
    status: (STATUSES.includes(status) ? status : "queued") as Look["status"],
    stage: element.getAttribute("stage") || undefined,
    progress: Number.isFinite(progress) ? progress : -1,
  };
}

/** What a task looks like to its parts: how it stands, the stage that an installation says it is at, and how far its download has come (none is negative). */
export function lookOfTask(task: Pick<Task, "status" | "progress"> & { stage?: string }): Look {
  return { status: task.status, stage: task.stage || undefined, progress: task.progress ?? -1 };
}

/** Whether a task installs a version, which has stages that its row shows. */
export const isInstall = (task: Pick<Task, "operation">): boolean => task.operation === "install" || task.operation === "installUse";

/** How large a mark is where its element says nothing, in pixels. */
export const MARK_SIZE = 32;

// One observer tells every part whether it is in the window, and one every wave how wide it is: a list of tasks has a part for each row.
const inWindow = new WeakMap<Element, (visible: boolean) => void>();
let windowObserver: IntersectionObserver | null = null;

/** Tells `seen` whether `element` is in the window, with a margin of 64 pixels beyond it, at once where the page cannot say. Returns what stops it. */
function observeSeen(element: Element, seen: (visible: boolean) => void): () => void {
  if (typeof IntersectionObserver !== "function") {
    seen(true);
    return () => {};
  }
  windowObserver ??= new IntersectionObserver(
    (entries) => {
      for (const entry of entries) inWindow.get(entry.target)?.(entry.isIntersecting);
    },
    { rootMargin: "64px" },
  );
  inWindow.set(element, seen);
  windowObserver.observe(element);
  return () => {
    inWindow.delete(element);
    windowObserver?.unobserve(element);
  };
}

const widths = new WeakMap<Element, (width: number) => void>();
let sizeObserver: ResizeObserver | null = null;

/** Tells `resized` how wide `element` is as it changes. Returns what stops it. */
function observeWidth(element: Element, resized: (width: number) => void): () => void {
  if (typeof ResizeObserver !== "function") {
    resized(element.getBoundingClientRect().width);
    return () => {};
  }
  sizeObserver ??= new ResizeObserver((entries) => {
    for (const entry of entries) widths.get(entry.target)?.(entry.contentRect.width);
  });
  widths.set(element, resized);
  sizeObserver.observe(element);
  return () => {
    widths.delete(element);
    sizeObserver?.unobserve(element);
  };
}

/** How long the row of a task that failed shakes: the kicks that come one after the other, and the time that the spring needs to bring the row to rest after the last. */
export const SHAKE_TIME = (SHAKE_KICKS.length - 1) * SHAKE_STEP + timeOf(SPRINGS.fastSpatial);

/**
 * Shakes the row of a task that has failed (Live of the desktop's mygo/ui/pages): a few kicks of the fast spatial spring to the one side and the other, each a little
 * less than the one before, which come to rest. It plays nothing, and gives none, for a person who asks for less motion.
 */
export function shakeRow(row: HTMLElement): Animation | undefined {
  if (lessMotion() || typeof row.animate !== "function") return undefined;
  return row.animate(
    springFrames(SHAKE_TIME, (seconds) => ({ transform: `translateX(${px(rowShakeAt(seconds))})` })),
    { duration: SHAKE_TIME },
  );
}

/** The part that an element is, drawn on a canvas that lies over its box. */
abstract class TaskPartElement extends Base {
  static observedAttributes = ["status", "stage", "progress", "size"];
  private drawing: Part | null = null;
  private canvas: HTMLCanvasElement | null = null;
  private stops: (() => void)[] = [];

  protected abstract make(surface: Surface, env: PartEnv): Part;

  /** Sizes the box of the part from what the element says of itself. */
  protected abstract size(part: Part): void;

  /** Follows the size that the layout of the page gives the element, where the element has none of its own: the wave's. Returns what stops it. */
  protected follow(part: Part): (() => void) | undefined {
    void part;
    return undefined;
  }

  /** The part, once the element has been in a page. */
  get current(): Part | null {
    return this.drawing;
  }

  connectedCallback(): void {
    if (!this.drawing) {
      const canvas = this.ownerDocument.createElement("canvas");
      canvas.setAttribute("aria-hidden", "true");
      this.canvas = canvas;
      this.drawing = this.make(new CanvasSurface(canvas), partEnv());
      this.drawing.set(lookOf(this));
      // The row of a task that fails after the list was shown shakes, where the row says that it does.
      this.drawing.failed = () => {
        const row = this.closest<HTMLElement>(TOUCH_ROW);
        if (row?.hasAttribute("data-shake")) shakeRow(row);
      };
    }
    const part = this.drawing;
    if (this.canvas && this.canvas.parentNode !== this) this.append(this.canvas);
    // Nothing is drawn, and no pixels are held, until the window says that the part is in it.
    part.show(false);
    const row = this.closest<HTMLElement>(TOUCH_ROW);
    if (row) this.stops.push(touchesOf(row).add(part.loop));
    this.size(part);
    const following = this.follow(part);
    if (following) this.stops.push(following);
    this.stops.push(observeSeen(this, (visible) => part.show(visible)));
    part.start();
  }

  disconnectedCallback(): void {
    for (const stop of this.stops.splice(0)) stop();
    this.drawing?.stop();
  }

  attributeChangedCallback(name: string): void {
    if (!this.drawing) return;
    if (name === "size") this.size(this.drawing);
    else this.drawing.set(lookOf(this));
  }
}

class TaskMarkElement extends TaskPartElement {
  protected make(surface: Surface, env: PartEnv): Part {
    return markPart(surface, env);
  }

  protected size(part: Part): void {
    const size = Number.parseFloat(this.getAttribute("size") ?? "") || MARK_SIZE;
    part.resize(size, size);
  }
}

class TaskStagesElement extends TaskPartElement {
  protected make(surface: Surface, env: PartEnv): Part {
    return stagesPart(surface, env);
  }

  protected size(part: Part): void {
    part.resize(STAGES_WIDTH, STAGES_HEIGHT);
  }
}

class TaskWaveElement extends TaskPartElement {
  protected make(surface: Surface, env: PartEnv): Part {
    return wavePart(surface, env);
  }

  // The wave is as high as it is, and as wide as its row lets it be.
  protected size(part: Part): void {
    part.resize(part.width, WAVE_HEIGHT);
  }

  protected override follow(part: Part): (() => void) | undefined {
    return observeWidth(this, (width) => part.resize(width, WAVE_HEIGHT));
  }
}

if (typeof customElements !== "undefined") {
  const define = (name: string, element: CustomElementConstructor) => {
    if (!customElements.get(name)) customElements.define(name, element);
  };
  define("vfox-task-mark", TaskMarkElement);
  define("vfox-task-stages", TaskStagesElement);
  define("vfox-task-wave", TaskWaveElement);
}

export { TaskMarkElement, TaskStagesElement, TaskWaveElement };

// ---------------------------------------------------------------------------------------------------------------------
// What the pages draw

/** A number for an attribute, to a thousandth: where the task says none, no attribute. */
const progressAttribute = (look: Look): string | undefined => (look.progress >= 0 ? String(Math.round(unit(look.progress) * 1000) / 1000) : undefined);

/**
 * The mark of a task, `size` pixels across. It is a picture, hidden from assistive technology. A task that failed has the class that the checks
 * of the page find the failed rows by.
 */
export function taskMark(look: Look, size = MARK_SIZE) {
  return html`<vfox-task-mark
    class=${look.status === "failed" ? "taskmark tstatus failed" : "taskmark"}
    aria-hidden="true"
    status=${look.status}
    stage=${ifDefined(look.stage || undefined)}
    progress=${ifDefined(progressAttribute(look))}
    size=${size}
  ></vfox-task-mark>`;
}

/** The row of the stages of an installation: a picture, hidden from assistive technology, with no word of its own: the status line says where the task is. */
export function taskStages(look: Look) {
  return html`<vfox-task-stages
    class="taskstages"
    aria-hidden="true"
    status=${look.status}
    stage=${ifDefined(look.stage || undefined)}
    progress=${ifDefined(progressAttribute(look))}
  ></vfox-task-stages>`;
}

/** The wave of a task: its progress bar, named by `label`, with how far the task has come where it says. */
export function taskWave(look: Look, label: string) {
  const done = look.status === "succeeded";
  const percent = done ? 100 : look.progress >= 0 ? Math.round(unit(look.progress) * 100) : undefined;
  return html`<vfox-task-wave
    class="taskwave"
    role="progressbar"
    aria-label=${label}
    aria-valuemin=${percent === undefined ? nothing : "0"}
    aria-valuemax=${percent === undefined ? nothing : "100"}
    aria-valuenow=${ifDefined(percent)}
    status=${look.status}
    stage=${ifDefined(look.stage || undefined)}
    progress=${ifDefined(progressAttribute(look))}
  ></vfox-task-wave>`;
}
