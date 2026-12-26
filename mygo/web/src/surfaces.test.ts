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

// The surfaces of the web interface (surfaces.ts and theme.css), held to the springs and to the numbers of the desktop (mygo/ui/kit:
// surfaces.go, overlay.go, switch.go, press_life.go). The page has no browser here: its elements are the little that the surfaces
// read and write, whose `animate` keeps what it was asked to play, and a motion is read as the browser plays it, by the value of
// its keyframes at 0, 50, 100, 200 and 400 ms. What the style sheet moves (the chevron, the thumb of a switch, the ring of the
// keyboard, the label and the outline of a field) is read as the browser draws it: by the curve of its spring, which the sheet
// gives as linear(), at the same times. And what lives while a region is awake (the breath of a button that the pointer is over,
// the avatars) is read frame after frame from a screen that counts the frames that it is asked for.

import { readFileSync } from "node:fs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { type AwakeHost, WEB_TAIL } from "./awake";
import { BREATH_SCALE, BREATH_TURN, position, settleTime, STAGGER_MAX, STAGGER_STEP } from "./motion";
import { SPRINGS, step, type Spring } from "./spring";
import { cssRules, declarations } from "./style-sheet";
import * as surfaces from "./surfaces";
import {
  arrival,
  arrivalTime,
  arrive,
  AVATAR_ENTRANCE,
  CONTAIN_FROM_LEAST,
  CONTAIN_FROM_MOST,
  containFrom,
  depart,
  departure,
  DIALOG_FADE_DAMPING,
  DIALOG_FADE_STIFFNESS,
  DIALOG_FROM,
  FOCUS_RING_OFFSET,
  FOCUS_RING_WIDTH,
  glide,
  GLOW_RADIUS,
  GLOW_STRENGTH,
  glowAlpha,
  HOVER_BREATH,
  install,
  type Installed,
  Life,
  lookAt,
  lookFrames,
  MENU_FADE_DAMPING,
  MENU_FADE_STIFFNESS,
  MENU_FROM,
  type Opener,
  popIn,
  popOut,
  PULSE_DELAY,
  PULSE_HOLD,
  PULSE_SCALE,
  pulseTime,
  pulsing,
  RIPPLE_ALPHA,
  ripple,
  letGo,
  LOADING_ENTRANCE,
  OUTLINE_OVERSHOOT,
  pivot,
  roll,
  settled,
  SNACK_RISE,
  SWITCH_CHECK_FROM,
  SWITCH_CHECK_TURN,
  SWITCH_STRETCH,
  SWITCH_THUMB_OFF,
  SWITCH_THUMB_ON,
  SWITCH_THUMB_PRESSED,
  takeOpener,
  unroll,
} from "./surfaces";
import { icon } from "./ui";

// What the person asks of the motion, which the tests turn: the surfaces read it as they play.
const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
}));

// ---------------------------------------------------------------------------------------------------------------------
// What the tests read: a page of elements that keep the animations that they were asked to play

interface Rect {
  left: number;
  top: number;
  width: number;
  height: number;
}

class FakeAnimation {
  currentTime: number | null = 0;
  playState: "running" | "finished" | "idle" = "running";
  onfinish: (() => void) | null = null;
  oncancel: (() => void) | null = null;

  constructor(
    readonly node: FakeNode,
    readonly keyframes: Keyframe[],
    readonly options: KeyframeAnimationOptions,
  ) {}

  get duration(): number {
    return Number(this.options.duration);
  }

  /** Stops it where it is and takes its effect away, as `cancel` does. */
  cancel(): void {
    if (this.playState === "idle") return;
    this.playState = "idle";
    this.node.playing = this.node.playing.filter((animation) => animation !== this);
    this.oncancel?.();
  }

  /** Lets it run to its end, as the browser does when its time is over. */
  finish(): void {
    if (this.playState !== "running") return;
    this.playState = "finished";
    this.currentTime = (this.options.delay ?? 0) + this.duration;
    this.node.playing = this.node.playing.filter((animation) => animation !== this);
    this.onfinish?.();
  }
}

/** The inline style of an element: what is set is a property of it, and what is removed is gone. */
class FakeStyle {
  [name: string]: unknown;

  setProperty(name: string, value: string): void {
    this[name] = value;
  }

  removeProperty(name: string): string {
    const old = String(this[name] ?? "");
    delete this[name];
    return old;
  }
}

const COMPOUND = /^(?:([a-z][a-z0-9]*)|\.([\w-]+)|\[([\w-]+)(?:=(?:'([^']*)'|"([^"]*)"|([^\]]*)))?\]|:not\(([^)]*)\)|:([\w-]+))/i;

/** Whether the element is what a compound selector (no spaces) says: its tag, classes, attributes, what it is not, and the few states that the surfaces ask for. */
function compound(node: FakeNode, selector: string): boolean {
  for (let rest = selector; rest !== ""; ) {
    const found = COMPOUND.exec(rest);
    if (!found) throw new Error(`the fake does not match ${selector}`);
    rest = rest.slice(found[0].length);
    const [, tag, name, attribute, single, double, bare, not, state] = found;
    if (not !== undefined && compound(node, not)) return false;
    if (tag !== undefined && node.tag !== tag) return false;
    if (name !== undefined && !node.classes.has(name)) return false;
    if (attribute !== undefined) {
      const value = node.attributes.get(attribute);
      const wanted = single ?? double ?? bare;
      if (value === undefined || (wanted !== undefined && value !== wanted)) return false;
    }
    if (state !== undefined && !node.is(state)) return false;
  }
  return true;
}

/** Whether the element is the last of the compounds of a selector, with the others among its ancestors in their order (or its parent, where `>` says so). */
function selected(node: FakeNode, compounds: string[]): boolean {
  const rest = [...compounds];
  if (!compound(node, rest.pop() as string)) return false;
  let above = node.parent;
  while (rest.length > 0) {
    let wanted = rest.pop() as string;
    if (wanted === ">") {
      wanted = rest.pop() as string;
      if (!above || !compound(above, wanted)) return false;
    } else {
      while (above && !compound(above, wanted)) above = above.parent;
      if (!above) return false;
    }
    above = above.parent;
  }
  return true;
}

class FakeNode {
  readonly style = new FakeStyle();
  readonly classes = new Set<string>();
  readonly attributes = new Map<string, string>();
  children: FakeNode[] = [];
  parent: FakeNode | undefined;
  readonly nodeType = 1;
  text = "";
  value = "";
  inert = false;
  hover = false;
  focusVisible = false;
  box: Rect = { left: 0, top: 0, width: 0, height: 0 };
  /** Everything that was asked of it to play, and what is playing. */
  animations: FakeAnimation[] = [];
  playing: FakeAnimation[] = [];
  readonly classList = {
    add: (...names: string[]) => names.forEach((name) => this.classes.add(name)),
    remove: (...names: string[]) => names.forEach((name) => this.classes.delete(name)),
    contains: (name: string) => this.classes.has(name),
  };

  constructor(
    readonly ownerDocument: FakeDocument,
    readonly tag = "div",
  ) {}

  /** A browser that does not animate has no `animate` on its elements. */
  get animate(): ((keyframes: Keyframe[], options: KeyframeAnimationOptions) => FakeAnimation) | undefined {
    return this.ownerDocument.animates ? (keyframes, options) => this.play(keyframes, options) : undefined;
  }

  private play(keyframes: Keyframe[], options: KeyframeAnimationOptions): FakeAnimation {
    const animation = new FakeAnimation(this, keyframes, options);
    this.animations.push(animation);
    this.playing.push(animation);
    return animation;
  }

  get className(): string {
    return [...this.classes].join(" ");
  }

  set className(value: string) {
    this.classes.clear();
    for (const name of value.split(/\s+/).filter(Boolean)) this.classes.add(name);
  }

  get type(): string {
    return this.attributes.get("type") ?? "text";
  }

  get textContent(): string {
    return this.children.length > 0 ? this.children.map((child) => child.textContent).join("") : this.text;
  }

  get firstElementChild(): FakeNode | null {
    return this.children[0] ?? null;
  }

  get isConnected(): boolean {
    let top: FakeNode = this;
    while (top.parent) top = top.parent;
    return top === this.ownerDocument.body;
  }

  /** The states that a selector can ask for. */
  is(state: string): boolean {
    switch (state) {
      case "hover":
        return this.hover;
      case "focus-visible":
        return this.focusVisible;
      case "disabled":
        return this.attributes.has("disabled");
      default:
        throw new Error(`the fake does not know :${state}`);
    }
  }

  appendChild(node: FakeNode): FakeNode {
    node.remove();
    node.parent = this;
    this.children.push(node);
    return node;
  }

  after(node: FakeNode): void {
    const parent = this.parent as FakeNode;
    node.remove();
    node.parent = parent;
    parent.children.splice(parent.children.indexOf(this) + 1, 0, node);
  }

  remove(): void {
    if (this.parent) this.parent.children = this.parent.children.filter((child) => child !== this);
    this.parent = undefined;
  }

  contains(other: FakeNode | null): boolean {
    for (let node = other; node; node = node.parent ?? null) if (node === this) return true;
    return false;
  }

  setAttribute(name: string, value: string): void {
    this.attributes.set(name, value);
  }

  getAttribute(name: string): string | null {
    return this.attributes.get(name) ?? null;
  }

  matches(selector: string): boolean {
    return selector.split(",").some((one) => selected(this, one.trim().replace(/\s*>\s*/g, " > ").split(/\s+/)));
  }

  closest(selector: string): FakeNode | null {
    for (let node: FakeNode | undefined = this; node; node = node.parent) if (node.matches(selector)) return node;
    return null;
  }

  querySelectorAll(selector: string): FakeNode[] {
    return this.children.flatMap((child) => [...(child.matches(selector) ? [child] : []), ...child.querySelectorAll(selector)]);
  }

  querySelector(selector: string): FakeNode | null {
    return this.querySelectorAll(selector)[0] ?? null;
  }

  getBoundingClientRect() {
    const { left, top, width, height } = this.box;
    return { left, top, width, height, right: left + width, bottom: top + height, x: left, y: top };
  }

  cloneNode(deep: boolean): FakeNode {
    const copy = new FakeNode(this.ownerDocument, this.tag);
    for (const name of this.classes) copy.classes.add(name);
    for (const [name, value] of this.attributes) copy.attributes.set(name, value);
    Object.assign(copy.style, this.style);
    copy.text = this.text;
    copy.value = this.value;
    copy.box = { ...this.box };
    copy.hover = this.hover;
    if (deep) for (const child of this.children) copy.appendChild(child.cloneNode(true));
    return copy;
  }
}

class FakeTarget {
  readonly listeners: { type: string; listener: (event: never) => void; capture: boolean }[] = [];

  addEventListener(type: string, listener: (event: never) => void, options?: boolean | { capture?: boolean }): void {
    this.listeners.push({ type, listener, capture: typeof options === "object" ? options.capture === true : options === true });
  }

  removeEventListener(type: string, listener: (event: never) => void, options?: boolean | { capture?: boolean }): void {
    const capture = typeof options === "object" ? options.capture === true : options === true;
    const at = this.listeners.findIndex((one) => one.type === type && one.listener === listener && one.capture === capture);
    if (at >= 0) this.listeners.splice(at, 1);
  }

  /** Runs the listeners of a phase of an event. */
  call(type: string, event: object, capture: boolean): void {
    for (const one of [...this.listeners]) if (one.type === type && one.capture === capture) one.listener(event as never);
  }
}

/** The observers that a window has: what an observer is told is told by the test. */
class FakeObserver {
  static made: FakeObserver[] = [];
  readonly watched = new Set<unknown>();
  disconnected = false;

  constructor(readonly tell: (records: never) => void) {
    FakeObserver.made.push(this);
  }

  observe(node: unknown): void {
    this.watched.add(node);
  }

  disconnect(): void {
    this.disconnected = true;
  }
}

class FakeWindow extends FakeTarget {
  MutationObserver?: typeof FakeObserver;
  IntersectionObserver?: typeof FakeObserver;
}

class FakeDocument extends FakeTarget {
  readonly defaultView = new FakeWindow();
  readyState = "complete";
  /** Whether the browser animates. */
  animates = true;
  readonly body = new FakeNode(this, "body");

  createElement(tag: string): FakeNode {
    return new FakeNode(this, tag);
  }
}

const element = (node: FakeNode | null) => node as unknown as HTMLElement;

/** A page: elements, and the events that it gets, which go down from the window to the target and come back up. */
class Page {
  readonly doc = new FakeDocument();
  readonly win = this.doc.defaultView;

  node(tag: string, classes: string, box: Rect | null = null, parent: FakeNode = this.doc.body, attributes: Record<string, string> = {}): FakeNode {
    const made = this.doc.createElement(tag);
    made.className = classes;
    if (box) made.box = { ...box };
    for (const [name, value] of Object.entries(attributes)) made.setAttribute(name, value);
    parent.appendChild(made);
    return made;
  }

  /** An event at a target: the capture of the window and of the document, `atTarget` (the handlers of the control), the bubble. */
  fire(type: string, event: Record<string, unknown>, atTarget?: () => void): void {
    this.win.call(type, event, true);
    this.doc.call(type, event, true);
    atTarget?.();
    this.doc.call(type, event, false);
    this.win.call(type, event, false);
  }

  /** An event of the window alone: a scroll, a wheel. */
  fireWindow(type: string, event: Record<string, unknown> = {}): void {
    this.win.call(type, event, true);
    this.win.call(type, event, false);
  }
}

/** The screen: the frames that the page asks for, and the page, which is shown or hidden. */
class Screen {
  time = 1000;
  hidden = false;
  blurred = false;
  reduce = false;
  requested = 0;
  cancelled = 0;
  private next = 1;
  private pending = new Map<number, (now: number) => void>();
  private watchers: (() => void)[] = [];

  readonly host: AwakeHost = {
    now: () => this.time,
    requestFrame: (callback) => {
      this.requested++;
      const id = this.next++;
      this.pending.set(id, callback);
      return id;
    },
    cancelFrame: (id) => {
      this.cancelled++;
      this.pending.delete(id);
    },
    away: () => this.hidden || this.blurred,
    reduced: () => this.reduce,
    watch: (changed) => {
      this.watchers.push(changed);
      return () => {
        this.watchers = this.watchers.filter((watcher) => watcher !== changed);
      };
    },
  };

  get watching(): number {
    return this.watchers.length;
  }

  /** Whether a frame is waiting for the screen. */
  get waiting(): boolean {
    return this.pending.size > 0;
  }

  /** Runs the screen for `ms` at `hertz` frames a second: each frame calls what was asked for. */
  run(ms: number, hertz = 60): void {
    for (const end = this.time + ms; this.time < end; ) {
      this.time += 1000 / hertz;
      const due = [...this.pending.values()];
      this.pending.clear();
      for (const callback of due) callback(this.time);
    }
  }

  /** The page was hidden or shown, or the window lost or gained the focus, or the motion setting changed. */
  change(): void {
    for (const watcher of [...this.watchers]) watcher();
  }
}

// ---------------------------------------------------------------------------------------------------------------------
// How a motion is read: the pose of what plays at a time, by its keyframes

interface Pose {
  x: number;
  y: number;
  scale: number;
  opacity: number;
}

const NUMBER = "(-?\\d+(?:\\.\\d+)?)";

/** The pose that a keyframe says: its translation and scale (the forms that the surfaces write), and its opacity. */
function poseOf(frame: Keyframe): Pose {
  const transform = String(frame.transform ?? "");
  const moved = new RegExp(`^translate\\(${NUMBER}px, ${NUMBER}px\\) scale\\(${NUMBER}\\)$`).exec(transform);
  const risen = new RegExp(`^translateY\\(${NUMBER}px\\)$`).exec(transform);
  const scaled = new RegExp(`^scale\\(${NUMBER}\\)$`).exec(transform);
  if (transform !== "" && !moved && !risen && !scaled) throw new Error(`a transform that the test does not read: ${transform}`);
  return {
    x: moved ? Number(moved[1]) : 0,
    y: moved ? Number(moved[2]) : risen ? Number(risen[1]) : 0,
    scale: moved ? Number(moved[3]) : scaled ? Number(scaled[1]) : 1,
    opacity: frame.opacity === undefined ? 1 : Number(frame.opacity),
  };
}

const offsetOf = (frame: Keyframe) => frame.offset as number;

/** The pose of an animation `ms` after it was asked for, as the browser draws it: between two keyframes it is a line, before the delay the first holds, after the end the last. */
function playedAt(animation: FakeAnimation, ms: number): Pose {
  const { keyframes } = animation;
  const at = Math.min(Math.max((ms - (animation.options.delay ?? 0)) / animation.duration, 0), 1);
  const next = keyframes.findIndex((frame) => offsetOf(frame) >= at - 1e-12);
  if (next <= 0) return poseOf(keyframes[0]);
  const [a, b] = [poseOf(keyframes[next - 1]), poseOf(keyframes[next])];
  const u = (at - offsetOf(keyframes[next - 1])) / (offsetOf(keyframes[next]) - offsetOf(keyframes[next - 1]));
  return { x: a.x + (b.x - a.x) * u, y: a.y + (b.y - a.y) * u, scale: a.scale + (b.scale - a.scale) * u, opacity: a.opacity + (b.opacity - a.opacity) * u };
}

/** The times that each motion is read at, in milliseconds. */
const TIMES = [0, 50, 100, 200, 400];

/** The poses of an animation at the times, and at its end. */
const readAt = (animation: FakeAnimation) => TIMES.map((ms) => ({ ms, ...playedAt(animation, ms) }));

/** Every keyframe of an animation as a pose. */
const poses = (animation: FakeAnimation) => animation.keyframes.map(poseOf);

const last = <T>(list: T[]): T => list[list.length - 1];

const nondecreasing = (values: number[]) => values.every((value, i) => i === 0 || value >= values[i - 1] - 1e-9);
const nonincreasing = (values: number[]) => values.every((value, i) => i === 0 || value <= values[i - 1] + 1e-9);

/** Whether a pose is another, to what the keyframes say of it: a length to a thousandth of a pixel, a scale to a hundred-thousandth. */
function expectPose(actual: Pose, wanted: Partial<Pose>): void {
  if (wanted.x !== undefined) expect(actual.x, "x").toBeCloseTo(wanted.x, 2);
  if (wanted.y !== undefined) expect(actual.y, "y").toBeCloseTo(wanted.y, 2);
  if (wanted.scale !== undefined) expect(actual.scale, "scale").toBeCloseTo(wanted.scale, 5);
  if (wanted.opacity !== undefined) expect(actual.opacity, "opacity").toBeCloseTo(wanted.opacity, 4);
}

/** The first keyframe of an animation says it starts at `start`, and its last that it ends where `end` says, at offsets from 0 to 1 that do not go back. */
function expectEnds(animation: FakeAnimation, start: Partial<Pose>, end: Partial<Pose>): void {
  expectPose(poseOf(animation.keyframes[0]), start);
  expectPose(poseOf(last(animation.keyframes)), end);
  expect(offsetOf(animation.keyframes[0])).toBe(0);
  expect(offsetOf(last(animation.keyframes))).toBe(1);
  expect(nondecreasing(animation.keyframes.map(offsetOf))).toBe(true);
}

/** The spring that moves a dialog and a menu. */
const POP = SPRINGS.defaultSpatial;
/** The springs that they fade on, in and out: effects springs, which do not overshoot; the dialog (and its backdrop) on the slow one, the menu on the default one. */
const DIALOG_FADE = SPRINGS.slowEffects;
const MENU_FADE = SPRINGS.defaultEffects;
const DIALOG = { move: POP, fade: DIALOG_FADE };
const MENU = { move: POP, fade: MENU_FADE };
const IDENTITY: Pose = { x: 0, y: 0, scale: 1, opacity: 1 };
/** The 60 Hz of the keyframes, in milliseconds. */
const FRAME = 1000 / 60;
/** The first keyframe after the moment that a spring settles, in milliseconds: from there an animation that is on that spring holds its end exactly. */
const settledBy = (spring: Spring) => (Math.floor((settleTime(spring) * 1000) / FRAME + 1e-6) + 1) * FRAME;

// ---------------------------------------------------------------------------------------------------------------------
// Pages

const ROOM: Rect = { left: 400, top: 300, width: 480, height: 200 };
const BUTTON: Rect = { left: 100, top: 700, width: 80, height: 40 };

/** A dialog in a scrim, the scrim over the whole window, and the control that opened it. */
function openDialog(page: Page, window: Rect = { left: 0, top: 0, width: 1280, height: 800 }, room: Rect = ROOM) {
  const scrim = page.node("div", "scrim open", window);
  const panel = page.node("div", "dialog", room, scrim);
  const control = page.node("button", "btn", BUTTON);
  const opener: Opener = { element: control as unknown as Element, box: { ...BUTTON } };
  return { scrim, panel, control, opener };
}

let page: Page;
let installed: Installed | null;
let screen: Screen;

beforeEach(() => {
  motion.reduced = false;
  page = new Page();
  screen = new Screen();
  installed = null;
  FakeObserver.made = [];
  // The timers are the test's, to count and to run; the clock of the page (performance.now) is not, which a test sets where it needs it.
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval"] });
  vi.stubGlobal("window", { setTimeout: (run: () => void, ms?: number) => setTimeout(run, ms) });
});

afterEach(() => {
  installed?.uninstall();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

// ---------------------------------------------------------------------------------------------------------------------

describe("the numbers of the surfaces", () => {
  const source = readFileSync(new URL("./surfaces.ts", import.meta.url), "utf8");
  // The test of mygo/ui/kit reads this file for them: each stands on a line of its own, `export const NAME = value;`.
  const spec: Record<string, number> = {
    DIALOG_FROM: 0.8,
    MENU_FROM: 0.6,
    CONTAIN_FROM_LEAST: 0.1,
    CONTAIN_FROM_MOST: 1,
    DIALOG_FADE_DAMPING: 1,
    DIALOG_FADE_STIFFNESS: 800,
    MENU_FADE_DAMPING: 1,
    MENU_FADE_STIFFNESS: 1600,
    SWITCH_THUMB_OFF: 16,
    SWITCH_THUMB_ON: 24,
    SWITCH_THUMB_PRESSED: 28,
    SWITCH_STRETCH: 8,
    SWITCH_CHECK_FROM: 0.4,
    SWITCH_CHECK_TURN: -90,
    OUTLINE_OVERSHOOT: 1.3,
    LOADING_ENTRANCE: 0.4,
    HOVER_BREATH: 0.5,
    RIPPLE_ALPHA: 0.12,
    GLOW_RADIUS: 120,
    GLOW_STRENGTH: 1.2,
    SNACK_RISE: 64,
    PULSE_SCALE: 1.12,
    PULSE_DELAY: 200,
    PULSE_HOLD: 120,
    FOCUS_RING_WIDTH: 3,
    FOCUS_RING_OFFSET: 2,
    AVATAR_ENTRANCE: 600,
  };

  it("are the spec's, each on a line of its own", () => {
    for (const [name, value] of Object.entries(spec)) {
      expect(surfaces[name as keyof typeof surfaces], name).toBe(value);
      expect(new RegExp(`^export const ${name} = ${String(value).replace(".", "\\.")};$`, "m").test(source), name).toBe(true);
    }
  });

  it("run on the springs of the toolkit", () => {
    expect(SPRINGS.fastSpatial).toEqual({ damping: 0.6, stiffness: 800 });
    expect(SPRINGS.defaultSpatial).toEqual({ damping: 0.8, stiffness: 380 });
    expect(SPRINGS.slowSpatial).toEqual({ damping: 0.8, stiffness: 200 });
    expect(SPRINGS.fastEffects).toEqual({ damping: 1, stiffness: 3800 });
    expect(SPRINGS.defaultEffects).toEqual({ damping: 1, stiffness: 1600 });
    expect(SPRINGS.slowEffects).toEqual({ damping: 1, stiffness: 800 });
    expect(WEB_TAIL).toBe(8000);
  });

  it("fade the dialog on the slow effects spring and the menu on the default effects spring, which are the numbers that it exports", () => {
    expect({ damping: DIALOG_FADE_DAMPING, stiffness: DIALOG_FADE_STIFFNESS }).toEqual(SPRINGS.slowEffects);
    expect({ damping: MENU_FADE_DAMPING, stiffness: MENU_FADE_STIFFNESS }).toEqual(SPRINGS.defaultEffects);
    // They settle in the time of the springs of the style sheet, which does not overshoot: 367 ms and 267 ms.
    expect(Math.round(settleTime(DIALOG_FADE) * 1000)).toBe(367);
    expect(Math.round(settleTime(MENU_FADE) * 1000)).toBe(267);
    const sheet = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
    expect(sheet).toContain("--sp-slow-effects-t:367ms");
    expect(sheet).toContain("--sp-default-effects-t:267ms");
    // And they are quicker than the spring that moves the panel (487 ms), so that the panel is whole while it is still on its way.
    expect(settleTime(DIALOG_FADE)).toBeLessThan(settleTime(POP));
    expect(settleTime(MENU_FADE)).toBeLessThan(settleTime(DIALOG_FADE));
  });
});

describe("a spring that takes over", () => {
  it("goes from where it is and at the speed that it has, and comes to rest exactly", () => {
    // No speed: the curve of the spring, from `from` to `to`.
    for (const ms of [0, 50, 100, 200, 400]) expect(glide(POP, 10, 30, 0, ms / 1000)).toBeCloseTo(10 + 20 * position(POP, ms / 1000), 9);
    // The speed is the slope where it is let go, whichever way the spring pulls.
    const h = 1e-6;
    for (const speed of [-300, 0, 80, 1200]) expect((glide(POP, 5, -5, speed, h) - glide(POP, 5, -5, speed, 0)) / h).toBeCloseTo(speed, 0);
    expect(glide(POP, 5, -5, 40, 0)).toBe(5);
    expect(glide(POP, 5, -5, 40, settleTime(POP) + 1)).toBeCloseTo(-5, 3);
  });

  it("moves each of the four of a look on its own spring: the place and the size on the one that moves, the opacity on the one that fades", () => {
    const from = { x: 10, y: -4, scale: 0.5, opacity: 0.25 };
    const to = { x: 0, y: 0, scale: 1, opacity: 1 };
    const speed = { x: 20, y: 0, scale: -1, opacity: 3 };
    const look = lookAt(DIALOG, from, to, speed, 0.05);
    expect(look.x).toBeCloseTo(glide(POP, 10, 0, 20, 0.05), 12);
    expect(look.y).toBeCloseTo(glide(POP, -4, 0, 0, 0.05), 12);
    expect(look.scale).toBeCloseTo(glide(POP, 0.5, 1, -1, 0.05), 12);
    expect(look.opacity).toBeCloseTo(glide(DIALOG_FADE, 0.25, 1, 3, 0.05), 12);
    expect(look.opacity).not.toBeCloseTo(glide(POP, 0.25, 1, 3, 0.05), 3);
    // A menu moves on the same spring and fades on the default effects spring: the same place and size, another opacity.
    const menu = lookAt(MENU, from, to, speed, 0.05);
    expect([menu.x, menu.y, menu.scale]).toEqual([look.x, look.y, look.scale]);
    expect(menu.opacity).toBeCloseTo(glide(MENU_FADE, 0.25, 1, 3, 0.05), 12);
    expect(menu.opacity).not.toBeCloseTo(look.opacity, 2);
    // The fade is exactly where it goes from the time that its spring is at rest, while the move is still on its way.
    for (const springs of [DIALOG, MENU]) {
      const late = lookAt(springs, from, to, speed, settleTime(springs.fade));
      expect(late.opacity).toBe(1);
      expect(late.scale).not.toBeCloseTo(1, 4);
    }
  });

  it("is exactly where a spring goes from the moment that the spring is at rest, and not before", () => {
    for (const spring of [DIALOG_FADE, MENU_FADE]) {
      expect(settled(spring, 0, 1, 0, settleTime(spring) - 0.002)).toBeLessThan(1);
      expect(settled(spring, 0, 1, 0, settleTime(spring) - 0.002)).toBeCloseTo(glide(spring, 0, 1, 0, settleTime(spring) - 0.002), 12);
      expect(settled(spring, 0, 1, 0, settleTime(spring))).toBe(1);
      expect(settled(spring, 1, 0, 5, settleTime(spring) + 1)).toBe(0);
      // It is a thousandth of the way from there when it was let go (the toolkit's precision), so that the step to it is not seen.
      expect(Math.abs(1 - settled(spring, 0, 1, 0, settleTime(spring) - 1e-6))).toBeLessThan(0.0011);
    }
  });

  it("is drawn in keyframes of 60 Hz, from 0 to 1, that end exactly where it is going, and where the fade is at rest before the move is", () => {
    const duration = settleTime(POP) * 1000;
    const keyframes = lookFrames(DIALOG, { x: -500, y: 320, scale: 0.2, opacity: 0 }, { x: 0, y: 0, scale: 1, opacity: 1 }, { x: 0, y: 0, scale: 0, opacity: 0 }, duration);
    // The fade is done by 367 ms, and holds 1 from there to the end of the move at 487 ms.
    const atRest = keyframes.filter((frame) => offsetOf(frame) * duration > settleTime(DIALOG_FADE) * 1000 + 1);
    expect(atRest.length).toBeGreaterThan(5);
    expect(atRest.every((frame) => Number(frame.opacity) >= 0.999)).toBe(true);
    expect(keyframes.length).toBe(Math.ceil(duration / FRAME) + 1);
    expect(keyframes.map(offsetOf).slice(0, 3)).toEqual([0, FRAME / duration, (2 * FRAME) / duration]);
    expect(last(keyframes)).toMatchObject({ offset: 1, transform: "translate(0px, 0px) scale(1)", opacity: 1 });
    expect(keyframes[0]).toMatchObject({ offset: 0, transform: "translate(-500px, 320px) scale(0.2)", opacity: 0 });
  });
});

describe("the container transform of a dialog (a confirmation, a sheet)", () => {
  it("shows a panel at the size of the control, centred on it, at most as large as itself and at least a tenth of it", () => {
    expect(containFrom(BUTTON, ROOM)).toEqual({ x: 100 + 40 - (400 + 240), y: 700 + 20 - (300 + 100), scale: 0.2, opacity: 0 });
    // It is as large as the control is, in the direction that the control is the more of: one scale, so that nothing in it is squeezed.
    expect(containFrom({ left: 0, top: 0, width: 240, height: 20 }, ROOM).scale).toBe(0.5);
    expect(containFrom({ left: 0, top: 0, width: 24, height: 90 }, ROOM).scale).toBe(0.45);
    expect(containFrom({ left: 0, top: 0, width: 4, height: 4 }, ROOM).scale).toBe(CONTAIN_FROM_LEAST);
    expect(CONTAIN_FROM_LEAST).toBe(0.1);
    // It never starts larger than it ends: from a control that is wider than the dialog (a button that fills a column) it comes from
    // the middle of it, at its own size.
    expect(CONTAIN_FROM_MOST).toBe(1);
    expect(containFrom({ left: 0, top: 0, width: 4000, height: 3000 }, ROOM).scale).toBe(1);
    const wide = containFrom({ left: 100, top: 600, width: 900, height: 44 }, ROOM);
    expect(wide).toEqual({ x: 100 + 450 - (400 + 240), y: 600 + 22 - (300 + 100), scale: 1, opacity: 0 });
    // A control that is exactly as wide is the edge of it.
    expect(containFrom({ left: 0, top: 0, width: 480, height: 10 }, ROOM).scale).toBe(1);
  });

  it("opens from the box of the control that was pressed, on the default spatial spring, and fades with its backdrop on the slow effects spring", () => {
    const { scrim, panel, opener } = openDialog(page);
    popIn(element(scrim), opener);
    // One animation for the panel (its pose and its opacity together) and one for the backdrop: nothing else is played or asked for.
    expect(panel.animations.length).toBe(1);
    expect(scrim.animations.length).toBe(1);
    expect(screen.requested).toBe(0);
    const open = panel.animations[0];
    const duration = settleTime(POP) * 1000;
    expect(open.options).toMatchObject({ duration, fill: "backwards" });
    expectEnds(open, { x: -500, y: 320, scale: 0.2, opacity: 0 }, IDENTITY);
    // It ends exactly in its place: no residue of a spring, so that what is drawn at rest is what the style sheet draws.
    expect(last(open.keyframes)).toMatchObject({ transform: "translate(0px, 0px) scale(1)", opacity: 1, offset: 1 });
    // At each time it is where the spring has it, from the pose of the control to the pose of the panel.
    for (const { ms, x, y, scale, opacity } of readAt(open)) {
      const u = position(POP, ms / 1000);
      expect(x, `x at ${ms}`).toBeCloseTo(-500 * (1 - u), 1);
      expect(y, `y at ${ms}`).toBeCloseTo(320 * (1 - u), 1);
      expect(scale, `scale at ${ms}`).toBeCloseTo(0.2 + 0.8 * u, 3);
      // The fade is on the slow effects spring, not on the one that moves the panel: it is not the same number as the scale's.
      expect(opacity, `opacity at ${ms}`).toBeCloseTo(position(DIALOG_FADE, ms / 1000), 3);
    }
    expect(playedAt(open, 50).opacity).toBeGreaterThan(position(POP, 0.05) + 0.1);
    // It overshoots a little, as the spring does, and settles: the largest it is is a little over its size.
    const scales = poses(open).map((pose) => pose.scale);
    expect(Math.max(...scales)).toBeGreaterThan(1.005);
    expect(Math.max(...scales)).toBeLessThan(1.05);
    expect(Math.min(...poses(open).map((pose) => pose.y))).toBeLessThan(0);
    // It fades in and stays in: no step back, and never past 1. And it is whole (1 to the thousandth) from 367 ms, while the panel
    // is still on its way to its place (487 ms): it is not ghostly while it grows.
    expect(nondecreasing(poses(open).map((pose) => pose.opacity))).toBe(true);
    expect(Math.max(...poses(open).map((pose) => pose.opacity))).toBe(1);
    expect(playedAt(open, settledBy(DIALOG_FADE)).opacity).toBeCloseTo(1, 9);
    expect(playedAt(open, settledBy(DIALOG_FADE)).scale).not.toBeCloseTo(1, 4);
    // The backdrop is the layer of the scrim that is behind the panel, which fades on the same spring and does not overshoot.
    const fade = scrim.animations[0];
    expect(fade.options).toMatchObject({ duration: settleTime(DIALOG_FADE) * 1000, fill: "backwards", pseudoElement: "::before" });
    expect(fade.keyframes[0]).toMatchObject({ opacity: 0, offset: 0 });
    expect(last(fade.keyframes)).toMatchObject({ opacity: 1, offset: 1 });
    expect(nondecreasing(fade.keyframes.map((frame) => Number(frame.opacity)))).toBe(true);
    for (const { ms, opacity } of readAt(fade)) expect(opacity, `backdrop at ${ms}`).toBeCloseTo(position(DIALOG_FADE, ms / 1000), 3);
  });

  it("grows from DIALOG_FROM of its size about its centre where no control opened it", () => {
    const { scrim, panel } = openDialog(page);
    popIn(element(scrim), null);
    const open = panel.animations[0];
    expectEnds(open, { x: 0, y: 0, scale: DIALOG_FROM, opacity: 0 }, IDENTITY);
    for (const { ms, x, y, scale, opacity } of readAt(open)) {
      const u = position(POP, ms / 1000);
      expect([x, y]).toEqual([0, 0]);
      expect(scale, `scale at ${ms}`).toBeCloseTo(DIALOG_FROM + (1 - DIALOG_FROM) * u, 3);
      expect(opacity, `opacity at ${ms}`).toBeCloseTo(position(DIALOG_FADE, ms / 1000), 3);
    }
    expect(panel.style.transformOrigin).toBeUndefined();
  });

  it("grows up from its foot where it is a sheet at the bottom of a phone, which keeps to the edge of the screen", () => {
    const { scrim, panel } = openDialog(page, { left: 0, top: 0, width: 360, height: 800 }, { left: 0, top: 560, width: 360, height: 240 });
    popIn(element(scrim), null);
    expect(panel.style.transformOrigin).toBe("50% 100%");
    panel.animations[0].finish();
    // The origin is the page's again once the motion is over.
    expect(panel.style.transformOrigin).toBe("");
    // A sheet that a control opened is contained by it, and is scaled about its own centre.
    const again = openDialog(page, { left: 0, top: 0, width: 360, height: 800 }, { left: 0, top: 560, width: 360, height: 240 });
    popIn(element(again.scrim), again.opener);
    expect(again.panel.style.transformOrigin).toBeUndefined();
  });

  it("is in its place at once, and plays nothing, for a person who asks for less motion", () => {
    motion.reduced = true;
    const { scrim, panel, opener } = openDialog(page);
    popIn(element(scrim), opener);
    expect(panel.animations.length + scrim.animations.length).toBe(0);
    popOut(element(scrim));
    // Nothing is left of it, and nothing waits: the scrim is the page's to close.
    expect(page.doc.body.children).toEqual([scrim, opener.element]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("plays nothing where the browser does not animate, and where the panel has no size", () => {
    const { scrim, panel, opener } = openDialog(page, undefined, { left: 0, top: 0, width: 0, height: 0 });
    popIn(element(scrim), opener);
    expect(panel.animations.length).toBe(0);
    page.doc.animates = false;
    const other = openDialog(page);
    popIn(element(other.scrim), other.opener);
    expect(other.panel.animations.length).toBe(0);
  });

  it("closes into the control where it is now, from where the panel was, and fades the panel and its backdrop out on the slow effects spring", () => {
    const { scrim, panel, control, opener } = openDialog(page);
    popIn(element(scrim), opener);
    for (const animation of [...panel.animations, ...scrim.animations]) animation.finish();
    // The control has moved since: the dialog goes where it is.
    control.box = { left: 600, top: 650, width: 100, height: 40 };
    popOut(element(scrim));
    // The element stays as it is, for the page to close; a copy of it takes its place and plays the leaving.
    const [here, copy] = page.doc.body.children;
    expect(here).toBe(scrim);
    expect(scrim.animations.length).toBe(1);
    expect(copy.classes.has("leaving")).toBe(true);
    expect(copy.classes.has("scrim")).toBe(true);
    expect(copy.attributes.get("aria-hidden")).toBe("true");
    expect(copy.inert).toBe(true);
    const going = (copy.querySelector(".dialog") as FakeNode).animations;
    const fade = copy.animations;
    // Two animations: the panel and the backdrop. A closed dialog costs the page nothing more.
    expect([going.length, fade.length]).toEqual([1, 1]);
    const to = containFrom({ left: 600, top: 650, width: 100, height: 40 }, ROOM);
    expectEnds(going[0], { x: 0, y: 0, scale: 1, opacity: 1 }, to);
    expect(going[0].options).toMatchObject({ duration: settleTime(POP) * 1000, fill: "forwards" });
    for (const { ms, x, y, scale, opacity } of readAt(going[0])) {
      const u = position(POP, ms / 1000);
      expect(x, `x at ${ms}`).toBeCloseTo(to.x * u, 1);
      expect(y, `y at ${ms}`).toBeCloseTo(to.y * u, 1);
      expect(scale, `scale at ${ms}`).toBeCloseTo(1 + (to.scale - 1) * u, 3);
      // The panel fades out as it faded in, on the slow effects spring: the same spring in both directions.
      expect(opacity, `opacity at ${ms}`).toBeCloseTo(Math.max(1 - position(DIALOG_FADE, ms / 1000), 0), 3);
    }
    expect(nonincreasing(poses(going[0]).map((pose) => pose.opacity))).toBe(true);
    // It is gone (0) from 367 ms while it is still on its way to the control (487 ms).
    expect(playedAt(going[0], settledBy(DIALOG_FADE)).opacity).toBeCloseTo(0, 9);
    expect(fade[0].options).toMatchObject({ duration: settleTime(DIALOG_FADE) * 1000, fill: "forwards", pseudoElement: "::before" });
    expect(poseOf(fade[0].keyframes[0]).opacity).toBe(1);
    expect(poseOf(last(fade[0].keyframes)).opacity).toBe(0);
    expect(nonincreasing(fade[0].keyframes.map((frame) => Number(frame.opacity)))).toBe(true);
    for (const { ms, opacity } of readAt(fade[0])) expect(opacity, `backdrop at ${ms}`).toBeCloseTo(Math.max(1 - position(DIALOG_FADE, ms / 1000), 0), 3);
    // The copy goes once both are over, and nothing remains: no timer, no animation.
    fade[0].finish();
    expect(copy.isConnected).toBe(true);
    going[0].finish();
    expect(copy.isConnected).toBe(false);
    expect(page.doc.body.children).toEqual([scrim, control]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("goes back to the pose that it came from where the control is gone, or has no size", () => {
    for (const lose of [(control: FakeNode) => control.remove(), (control: FakeNode) => (control.box = { left: 0, top: 0, width: 0, height: 0 })]) {
      const { scrim, panel, control, opener } = openDialog(page);
      popIn(element(scrim), opener);
      for (const animation of [...panel.animations, ...scrim.animations]) animation.finish();
      lose(control);
      popOut(element(scrim));
      const copy = page.doc.body.children.find((node) => node.classes.has("leaving")) as FakeNode;
      const going = (copy.querySelector(".dialog") as FakeNode).animations[0];
      expect(poseOf(last(going.keyframes))).toEqual({ x: -500, y: 320, scale: 0.2, opacity: 0 });
      copy.remove();
    }
  });

  it("goes back into its centre where no control opened it", () => {
    const { scrim, panel } = openDialog(page);
    popIn(element(scrim), null);
    for (const animation of [...panel.animations, ...scrim.animations]) animation.finish();
    popOut(element(scrim));
    const copy = page.doc.body.children[1];
    const going = (copy.querySelector(".dialog") as FakeNode).animations[0];
    expect(poseOf(last(going.keyframes))).toEqual({ x: 0, y: 0, scale: DIALOG_FROM, opacity: 0 });
  });

  it("takes over from an opening that is still under way: from where it is, and at the speed that it has", () => {
    const { scrim, panel, opener } = openDialog(page);
    popIn(element(scrim), opener);
    const opening = panel.animations[0];
    const fading = scrim.animations[0];
    // The person closes it 50 ms after it began: the panel is a fifth of the way there, and moving fast.
    opening.currentTime = 50;
    fading.currentTime = 50;
    popOut(element(scrim));
    expect(opening.playState).toBe("idle");
    expect(fading.playState).toBe("idle");
    const copy = page.doc.body.children[1];
    const going = (copy.querySelector(".dialog") as FakeNode).animations[0];
    const u = position(POP, 0.05);
    const start = poseOf(going.keyframes[0]);
    // Its place does not jump: it begins where the opening was.
    expect(start.x).toBeCloseTo(-500 * (1 - u), 1);
    expect(start.y).toBeCloseTo(320 * (1 - u), 1);
    expect(start.scale).toBeCloseTo(0.2 + 0.8 * u, 4);
    // Its opacity is where the fade spring had it (the slow effects one: not the number of its scale), and the backdrop's too.
    expect(start.opacity).toBeCloseTo(position(DIALOG_FADE, 0.05), 3);
    const dim = copy.animations[0];
    expect(poseOf(dim.keyframes[0]).opacity).toBeCloseTo(position(DIALOG_FADE, 0.05), 3);
    // Nor does its speed: the first frame is the one that a spring let go at that speed makes. The speed that the keyframes carry is
    // found from the first of them (the position after one frame is the sum of the part of the way that the spring pulls, which
    // does not depend on the speed, and the part of the speed, which does), and it is the speed of the opening at that moment.
    const h = FRAME / 1000;
    const to = containFrom(opener.box, ROOM);
    const launched = (spring: Spring, from: number, target: number, frame: number) => {
      const base = target + step(spring, from - target, 0, h)[0];
      return (frame - base) / step(spring, 0, 1, h)[0];
    };
    const slope = step(POP, -1, 0, 0.05)[1];
    const fadeSlope = step(DIALOG_FADE, -1, 0, 0.05)[1];
    expect(launched(POP, start.x, to.x, poseOf(going.keyframes[1]).x) / (500 * slope)).toBeCloseTo(1, 1);
    expect(launched(POP, start.y, to.y, poseOf(going.keyframes[1]).y) / (-320 * slope)).toBeCloseTo(1, 1);
    expect(launched(POP, start.scale, to.scale, poseOf(going.keyframes[1]).scale) / (0.8 * slope)).toBeCloseTo(1, 1);
    // The opacity goes on at the speed that the fade spring had, which is not that of the move, and so does the backdrop.
    expect(fadeSlope / slope).toBeGreaterThan(1.1);
    expect(launched(DIALOG_FADE, start.opacity, 0, poseOf(going.keyframes[1]).opacity) / fadeSlope).toBeCloseTo(1, 1);
    expect(launched(DIALOG_FADE, poseOf(dim.keyframes[0]).opacity, 0, poseOf(dim.keyframes[1]).opacity) / fadeSlope).toBeCloseTo(1, 1);
    // And it goes to the control, as it was asked.
    expectPose(poseOf(last(going.keyframes)), to);
  });

  it("leaves a copy that takes no input and is not read, with what was typed in it", () => {
    const { scrim, panel, opener } = openDialog(page);
    const input = page.node("input", "", null, panel);
    input.value = "backend";
    const file = page.node("input", "", null, panel, { type: "file" });
    popIn(element(scrim), opener);
    popOut(element(scrim));
    const copy = page.doc.body.children[1];
    expect(copy.querySelectorAll("input").map((one) => one.value)).toEqual(["backend", ""]);
    expect(copy.inert).toBe(true);
    expect(copy.attributes.get("aria-hidden")).toBe("true");
    // The ripple that was spreading as the dialog closed, and the light under the pointer that was on one of its controls, are not in the copy:
    // it is not under the pointer, and has no state layer for the light to go with.
    const ink = page.node("span", "ripple", null, panel);
    const light = page.node("span", "glow", null, panel);
    popOut(element(scrim));
    const second = page.doc.body.children[1];
    expect(second.querySelectorAll(".ripple")).toEqual([]);
    expect(second.querySelectorAll(".glow")).toEqual([]);
    expect([ink.parent, light.parent]).toEqual([panel, panel]);
    expect(file.value).toBe("");
  });

  it("takes its copy away after the spring has settled, with a timer, where the browser does not animate", () => {
    vi.useFakeTimers();
    page.doc.animates = false;
    const { scrim } = openDialog(page);
    popOut(element(scrim));
    expect(page.doc.body.children.length).toBe(3);
    const settle = settleTime(POP) * 1000;
    vi.advanceTimersByTime(settle - 1);
    expect(page.doc.body.children.length).toBe(3);
    vi.advanceTimersByTime(2);
    expect(page.doc.body.children.length).toBe(2);
    expect(vi.getTimerCount()).toBe(0);
  });
});

describe("a menu", () => {
  const ANCHOR: Rect = { left: 100, top: 90, width: 120, height: 40 };
  const items = (menu: FakeNode, count = 10) => Array.from({ length: count }, () => page.node("button", "", null, menu));
  const hangs = (box: Rect, alignEnd = false, anchor: Rect | null = ANCHOR) => {
    const menu = page.node("div", "menu", box);
    const entries = items(menu);
    unroll(element(menu), anchor && { ...anchor }, alignEnd);
    return { menu, entries, open: menu.animations[0] };
  };

  it("grows from MENU_FROM of its size about the point where its box meets that of its anchor, with no move, on the default spatial spring, while it fades in on the default effects spring", () => {
    // The anchor is at 100 to 220 across and 90 to 130 down; the menu is at 100 to 300 across and starts at 136, under it: 30 % along, at the top.
    const { menu, open } = hangs({ left: 100, top: 136, width: 200, height: 300 });
    expect(menu.style.transformOrigin).toBe("30% 0%");
    expect(open.options).toMatchObject({ duration: settleTime(POP) * 1000, fill: "backwards" });
    expectEnds(open, { x: 0, y: 0, scale: MENU_FROM, opacity: 0 }, IDENTITY);
    for (const { ms, x, y, scale, opacity } of readAt(open)) {
      const u = position(POP, ms / 1000);
      expect([x, y], `no move at ${ms}`).toEqual([0, 0]);
      expect(scale, `scale at ${ms}`).toBeCloseTo(MENU_FROM + (1 - MENU_FROM) * u, 3);
      // The fade is on the default effects spring (267 ms), which is the quicker one and does not overshoot.
      expect(opacity, `opacity at ${ms}`).toBeCloseTo(position(MENU_FADE, ms / 1000), 3);
    }
    // At 50 ms the fade is well ahead of the move (0.59 against 0.28): the menu is not ghostly while it grows.
    expect(playedAt(open, 50).opacity).toBeGreaterThan(position(POP, 0.05) + 0.2);
    expect(playedAt(open, settledBy(MENU_FADE)).opacity).toBeCloseTo(1, 9);
    expect(playedAt(open, settledBy(MENU_FADE)).scale).not.toBeCloseTo(1, 3);
    // It is one scale on both sides, and it overshoots a little.
    expect(poses(open).every((pose) => pose.x === 0 && pose.y === 0)).toBe(true);
    expect(Math.max(...poses(open).map((pose) => pose.scale))).toBeGreaterThan(1.005);
    expect(nondecreasing(poses(open).map((pose) => pose.opacity))).toBe(true);
    // Its origin is the page's again once it has opened.
    open.finish();
    expect(menu.style.transformOrigin).toBe("");
  });

  it("grows from where it meets its anchor, whichever side of it the menu lies on, and from the corner of the menu only where there is no anchor", () => {
    const origin = (box: Rect, alignEnd = false, anchor: Rect | null = ANCHOR) => hangs(box, alignEnd, anchor).menu.style.transformOrigin;
    // Under the anchor, at its start (30 % along: the middle of the 120 that they have across, from 100) and aligned with its end (70 %).
    expect(origin({ left: 100, top: 136, width: 200, height: 300 })).toBe("30% 0%");
    expect(origin({ left: 20, top: 136, width: 200, height: 300 }, true)).toBe("70% 0%");
    // Over it, from its foot; beside it, from the side that faces it, at the height of the anchor.
    expect(origin({ left: 100, top: -250, width: 200, height: 300 })).toBe("30% 100%");
    expect(origin({ left: 240, top: 80, width: 200, height: 300 })).toBe("0% 10%");
    expect(origin({ left: -120, top: 80, width: 200, height: 300 })).toBe("100% 10%");
    // The place that it grows from does not depend on whether the menu is aligned with the end: the boxes say where it is.
    expect(origin({ left: 100, top: 136, width: 200, height: 300 }, true)).toBe(origin({ left: 100, top: 136, width: 200, height: 300 }, false));
    // With no anchor it is the top corner at the start, or at the end of the menu where it is aligned with it.
    expect(origin({ left: 100, top: 136, width: 200, height: 300 }, false, null)).toBe("left top");
    expect(origin({ left: 100, top: 136, width: 200, height: 300 }, true, null)).toBe("right top");
    // And with no size to the menu, which no share can be taken of.
    expect(origin({ left: 100, top: 136, width: 0, height: 0 })).toBe("left top");
  });

  it("brings in its entries one after the other, and those past the eighth with the eighth, so that none shows before the one above it", () => {
    const { entries } = hangs({ left: 100, top: 136, width: 200, height: 300 });
    const delays = entries.map((entry) => entry.animations[0]?.options.delay);
    // Every entry of a menu of ten plays an entrance: the first eight 30 ms apart, from 0 to 210 ms, and the ninth and the tenth with the eighth.
    expect(entries.map((entry) => entry.animations.length)).toEqual(Array(10).fill(1));
    expect(delays).toEqual([0, 30, 60, 90, 120, 150, 180, 210, 210, 210]);
    expect(delays).toEqual(Array.from({ length: 10 }, (_, i) => Math.min(i, STAGGER_MAX - 1) * STAGGER_STEP));
    // The one that comes in last is the first of the rest, and what sets off later is never above what sets off earlier.
    expect(delays.every((delay, i) => i === 0 || delay! >= delays[i - 1]!)).toBe(true);
    // Those that come with the eighth come as it does: from the same rise, on the same springs, for as long.
    expect(entries[8].animations[0].keyframes).toEqual(entries[STAGGER_MAX - 1].animations[0].keyframes);
    expect(entries[9].animations[0].options).toEqual(entries[STAGGER_MAX - 1].animations[0].options);
    // Each comes from below its place and fades in, and is in its place at the end.
    for (const entry of [entries[1], entries[9]]) {
      expectEnds(entry.animations[0], { x: 0, y: 12, scale: 1, opacity: 0 }, IDENTITY);
      expect(nondecreasing(poses(entry.animations[0]).map((pose) => pose.opacity))).toBe(true);
    }
    // Each waits for its turn where it starts, hidden: the entries that wait are not there before the one above them.
    expect(entries.every((entry) => entry.animations[0].options.fill === "backwards")).toBe(true);
  });

  it("brings in every entry of a menu of any length, and a menu of eight or fewer as before", () => {
    const delaysOf = (count: number) => {
      const menu = page.node("div", "menu", { left: 100, top: 136, width: 200, height: 300 });
      const entries = items(menu, count);
      unroll(element(menu), { ...ANCHOR }, false);
      return entries.map((entry) => entry.animations.map((animation) => animation.options.delay));
    };
    expect(delaysOf(STAGGER_MAX)).toEqual(Array.from({ length: STAGGER_MAX }, (_, i) => [i * STAGGER_STEP]));
    expect(delaysOf(3)).toEqual([[0], [30], [60]]);
    expect(delaysOf(1)).toEqual([[0]]);
    const long = delaysOf(40);
    expect(long.length).toBe(40);
    expect(long.every((delays) => delays.length === 1)).toBe(true);
    expect(long.slice(STAGGER_MAX - 1).every((delays) => delays[0] === (STAGGER_MAX - 1) * STAGGER_STEP)).toBe(true);
    // And one that no longer plays (less motion) plays nothing, whatever its length.
    motion.reduced = true;
    expect(delaysOf(10).every((delays) => delays.length === 0)).toBe(true);
  });

  it("shrinks back into the point that it grew from, fading out on the default effects spring, on a copy of it that goes once it has", () => {
    const { menu, open } = hangs({ left: 20, top: 136, width: 200, height: 300 }, true);
    open.finish();
    roll(element(menu));
    const copy = page.doc.body.children.find((node) => node.classes.has("leaving")) as FakeNode;
    expect(copy.classes.has("menu")).toBe(true);
    expect(copy.inert).toBe(true);
    expect(copy.attributes.get("aria-hidden")).toBe("true");
    expect(copy.style.transformOrigin).toBe("70% 0%");
    expect(copy.animations.length).toBe(1);
    const closing = copy.animations[0];
    expectEnds(closing, { x: 0, y: 0, scale: 1, opacity: 1 }, { x: 0, y: 0, scale: MENU_FROM, opacity: 0 });
    for (const { ms, scale, opacity } of readAt(closing)) {
      const u = position(POP, ms / 1000);
      expect(scale, `scale at ${ms}`).toBeCloseTo(1 - (1 - MENU_FROM) * u, 3);
      expect(opacity, `opacity at ${ms}`).toBeCloseTo(Math.max(1 - position(MENU_FADE, ms / 1000), 0), 3);
    }
    // It is gone from 267 ms, while it is still shrinking (to 487 ms), and so it has no ghost of itself on its way back.
    expect(playedAt(closing, settledBy(MENU_FADE)).opacity).toBeCloseTo(0, 9);
    // The scale is not at rest yet: it has gone a little past MENU_FROM (the spring gives) and has not come back.
    expect(playedAt(closing, settledBy(MENU_FADE)).scale).not.toBeCloseTo(MENU_FROM, 3);
    expect(closing.options).toMatchObject({ duration: settleTime(POP) * 1000, fill: "forwards" });
    closing.finish();
    expect(copy.isConnected).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("takes over from an opening that is under way, and plays nothing for less motion", () => {
    const { menu, open } = hangs({ left: 100, top: 136, width: 200, height: 300 });
    open.currentTime = 100;
    roll(element(menu));
    const going = page.doc.body.children.find((node) => node.classes.has("leaving")) as FakeNode;
    const u = position(POP, 0.1);
    expect(poseOf(going.animations[0].keyframes[0]).scale).toBeCloseTo(MENU_FROM + (1 - MENU_FROM) * u, 4);
    // Its opacity is where the default effects spring had it at that moment (it is whole by 267 ms, so it is most of the way there).
    expect(poseOf(going.animations[0].keyframes[0]).opacity).toBeCloseTo(position(MENU_FADE, 0.1), 3);
    expect(poseOf(going.animations[0].keyframes[0]).opacity).toBeGreaterThan(u);
    expect(open.playState).toBe("idle");
    motion.reduced = true;
    const quiet = page.node("div", "menu", { left: 0, top: 0, width: 100, height: 100 });
    const entry = page.node("button", "", null, quiet);
    unroll(element(quiet), null, false);
    roll(element(quiet));
    expect(quiet.animations.length + entry.animations.length).toBe(0);
    expect(page.doc.body.children.filter((node) => node.classes.has("leaving")).length).toBe(1);
  });
});

describe("the point that a menu grows from", () => {
  // The table of the desktop (kit: pivot): the menu is at 100 to 300 across and 100 to 220 down; the anchor is {x, y, w, h}.
  const MENU = { left: 100, top: 100, width: 200, height: 120 };
  const anchor = (x: number, y: number, w: number, h: number) => ({ left: x, top: y, width: w, height: h });
  const TABLE: [string, ReturnType<typeof anchor>, [number, number]][] = [
    ["a control above the start of it", anchor(100, 60, 40, 40), [0.1, 0]],
    ["a control above the end of it", anchor(260, 60, 40, 40), [0.9, 0]],
    ["a control as wide as it is, above it", anchor(100, 60, 200, 40), [0.5, 0]],
    ["a control that begins before it, above it", anchor(60, 60, 80, 40), [0.1, 0]],
    ["a control under the start of it", anchor(100, 220, 40, 40), [0.1, 1]],
    ["a control beside it, before it", anchor(20, 120, 40, 40), [0, 1 / 3]],
    ["a control beside it, after it", anchor(340, 120, 40, 40), [1, 1 / 3]],
  ];

  it.each(TABLE)("is, for %s, where the two meet", (_, box, [x, y]) => {
    const found = pivot(box, MENU);
    expect(found.x).toBeCloseTo(x, 9);
    expect(found.y).toBeCloseTo(y, 9);
  });

  it("is 1 where the anchor is wholly beyond the menu, 0 where it is wholly before it, and the middle of what they have in common between", () => {
    // Touching is not overlapping: an anchor that ends where the menu begins is before it, one that begins where the menu ends is beyond it.
    expect(pivot(anchor(60, 60, 40, 40), MENU)).toEqual({ x: 0, y: 0 });
    expect(pivot(anchor(300, 220, 40, 40), MENU)).toEqual({ x: 1, y: 1 });
    // A point is the share of the menu that it lies at.
    expect(pivot(anchor(200, 160, 0, 0), MENU)).toEqual({ x: 0.5, y: 0.5 });
    // Whatever the boxes, it is within the menu.
    for (let ax = -60; ax <= 360; ax += 20) {
      for (let ay = -60; ay <= 260; ay += 20) {
        for (const [aw, ah] of [[0, 0], [40, 40], [400, 20]]) {
          const { x, y } = pivot(anchor(ax, ay, aw, ah), MENU);
          expect(x).toBeGreaterThanOrEqual(0);
          expect(x).toBeLessThanOrEqual(1);
          expect(y).toBeGreaterThanOrEqual(0);
          expect(y).toBeLessThanOrEqual(1);
        }
      }
    }
  });

  it("is 0 for a menu that has no size, which has no share to take", () => {
    expect(pivot(anchor(100, 60, 40, 40), { left: 100, top: 100, width: 0, height: 0 })).toEqual({ x: 0, y: 0 });
  });
});

describe("a snack bar", () => {
  it("rises from SNACK_RISE below its place on the fast spatial spring, so that it overshoots, while it fades in on the fast effects spring", () => {
    const keyframes = arrival();
    const duration = arrivalTime();
    expect(duration).toBeCloseTo(Math.max(settleTime(SPRINGS.fastSpatial), settleTime(SPRINGS.fastEffects)) * 1000, 6);
    expect(keyframes[0]).toMatchObject({ transform: `translateY(${SNACK_RISE}px)`, opacity: 0, offset: 0 });
    expect(last(keyframes)).toMatchObject({ transform: "translateY(0px)", opacity: 1, offset: 1 });
    const bar = page.node("div", "snack");
    arrive(element(bar));
    const play = bar.animations[0];
    expect(play.options).toMatchObject({ duration, fill: "backwards" });
    for (const { ms, y, opacity } of readAt(play)) {
      expect(y, `y at ${ms}`).toBeCloseTo(SNACK_RISE * (1 - position(SPRINGS.fastSpatial, ms / 1000)), 1);
      expect(opacity, `opacity at ${ms}`).toBeCloseTo(position(SPRINGS.fastEffects, ms / 1000), 3);
    }
    // It goes past its place, a little, and settles in it; it fades in and never past 1.
    expect(Math.min(...poses(play).map((pose) => pose.y))).toBeLessThan(-3);
    expect(Math.min(...poses(play).map((pose) => pose.y))).toBeGreaterThan(-10);
    expect(nondecreasing(poses(play).map((pose) => pose.opacity))).toBe(true);
    expect(Math.max(...poses(play).map((pose) => pose.opacity))).toBe(1);
    // The time that it takes is the 408 ms of the fast spatial spring of the style sheet.
    expect(Math.round(duration)).toBe(408);
  });

  it("sinks SNACK_RISE and fades out on the fast effects spring, on a copy of it that goes once it has", () => {
    const keyframes = departure();
    expect(keyframes[0]).toMatchObject({ transform: "translateY(0px)", opacity: 1, offset: 0 });
    expect(last(keyframes)).toMatchObject({ transform: `translateY(${SNACK_RISE}px)`, opacity: 0, offset: 1 });
    const bar = page.node("div", "snack");
    page.node("button", "", null, bar);
    depart(element(bar));
    const copy = page.doc.body.children[1];
    expect(copy.classes.has("leaving")).toBe(true);
    expect(copy.attributes.get("aria-hidden")).toBe("true");
    expect(copy.inert).toBe(true);
    expect(bar.animations.length).toBe(0);
    const leaving = copy.animations[0];
    expect(leaving.options).toMatchObject({ duration: settleTime(SPRINGS.fastEffects) * 1000, fill: "forwards" });
    for (const { ms, y, opacity } of readAt(leaving)) {
      const u = position(SPRINGS.fastEffects, ms / 1000);
      expect(y, `y at ${ms}`).toBeCloseTo(SNACK_RISE * u, 1);
      expect(opacity, `opacity at ${ms}`).toBeCloseTo(1 - u, 3);
    }
    // The effects spring does not bounce: it only goes down, and out.
    expect(nondecreasing(poses(leaving).map((pose) => pose.y))).toBe(true);
    expect(nonincreasing(poses(leaving).map((pose) => pose.opacity))).toBe(true);
    expect(Math.max(...poses(leaving).map((pose) => pose.y))).toBe(SNACK_RISE);
    leaving.finish();
    expect(copy.isConnected).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("pulses its action once: out to PULSE_SCALE on the fast spatial spring, and, PULSE_HOLD later, back from where it is and at the speed that it has", () => {
    const keyframes = pulsing();
    const duration = pulseTime();
    expect(duration).toBeCloseTo(PULSE_HOLD + settleTime(SPRINGS.fastSpatial) * 1000, 6);
    const bar = page.node("div", "snack");
    const action = page.node("button", "", null, bar);
    arrive(element(bar), element(action));
    // The bar and its action: two animations, and the action sets off PULSE_DELAY after the bar has come.
    expect([bar.animations.length, action.animations.length]).toEqual([1, 1]);
    const pulse = action.animations[0];
    expect(pulse.options).toMatchObject({ duration, delay: PULSE_DELAY, fill: "backwards" });
    expect(pulse.keyframes).toEqual(keyframes);
    expect(keyframes[0]).toMatchObject({ transform: "scale(1)", offset: 0 });
    expect(last(keyframes)).toMatchObject({ transform: "scale(1)", offset: 1 });
    // It waits, and then it plays: at 0 and 50 ms (with the delay of 200) it is at its size, then it grows.
    const at = (ms: number) => playedAt(pulse, PULSE_DELAY + ms).scale;
    expect(playedAt(pulse, 0).scale).toBe(1);
    expect(playedAt(pulse, 50).scale).toBe(1);
    expect(at(0)).toBe(1);
    for (const ms of [50, 100]) {
      const x = position(SPRINGS.fastSpatial, ms / 1000);
      expect(at(ms), `scale at ${ms}`).toBeCloseTo(1 + (PULSE_SCALE - 1) * x, 2);
    }
    const scales = poses(pulse).map((pose) => pose.scale);
    // It reaches PULSE_SCALE and a little more, as the spring that is let go toward it swings, and then under its size, and rests at it.
    expect(Math.max(...scales)).toBeGreaterThanOrEqual(PULSE_SCALE);
    expect(Math.max(...scales)).toBeLessThan(PULSE_SCALE + 0.03);
    expect(Math.min(...scales)).toBeLessThan(1);
    expect(Math.min(...scales)).toBeGreaterThan(0.95);
    // The turn back takes over where it was: the curve has no step, no corner that is not the change of the spring's target.
    const deltas = scales.slice(1).map((scale, i) => scale - scales[i]);
    expect(Math.max(...deltas.map((delta, i) => (i === 0 ? 0 : Math.abs(delta - deltas[i - 1]))))).toBeLessThan(0.04);
    expect(Math.max(...deltas.map(Math.abs))).toBeLessThan(0.05);
  });

  it("pulses nothing where there is no action, and plays nothing for less motion or where the browser does not animate", () => {
    const bar = page.node("div", "snack");
    arrive(element(bar));
    expect(bar.animations.length).toBe(1);
    motion.reduced = true;
    const quiet = page.node("div", "snack");
    const action = page.node("button", "", null, quiet);
    arrive(element(quiet), element(action));
    depart(element(quiet));
    expect(quiet.animations.length + action.animations.length).toBe(0);
    expect(page.doc.body.children.filter((node) => node.classes.has("leaving"))).toEqual([]);
    motion.reduced = false;
    page.doc.animates = false;
    const plain = page.node("div", "snack");
    arrive(element(plain));
    expect(plain.animations.length).toBe(0);
  });
});

describe("a ripple", () => {
  const HOST: Rect = { left: 50, top: 100, width: 200, height: 40 };
  const rippled = (host: FakeNode) => host.children.filter((child) => child.classes.has("ripple"));
  let clock = 0;
  beforeEach(() => {
    clock = 1000;
    vi.spyOn(performance, "now").mockImplementation(() => clock);
  });

  it("is one circle, of the colour of the content at RIPPLE_ALPHA, from the point that was pressed to the farthest corner, on the default spatial spring", () => {
    const host = page.node("button", "btn", HOST);
    ripple(element(host), 80, 110);
    const [shell] = rippled(host);
    expect(rippled(host).length).toBe(1);
    expect(shell.attributes.get("aria-hidden")).toBe("true");
    const circle = shell.children[0];
    // The press is 30 px from the left of the control and 10 from its top: the corner that is the farthest is the one at the bottom right.
    const radius = Math.hypot(170, 30);
    expect(circle.style).toMatchObject({ opacity: String(RIPPLE_ALPHA), width: `${Math.round(2 * radius * 1000) / 1000}px` });
    expect(circle.style.left).toBe(`${Math.round((30 - radius) * 1000) / 1000}px`);
    expect(circle.style.top).toBe(`${Math.round((10 - radius) * 1000) / 1000}px`);
    // One animation: it grows from nothing, on the spring, and covers the control.
    expect(circle.animations.length).toBe(1);
    const grow = circle.animations[0];
    expect(grow.options).toMatchObject({ duration: settleTime(SPRINGS.defaultSpatial) * 1000, fill: "both" });
    expectEnds(grow, { scale: 0 }, { x: 0, y: 0, scale: 1, opacity: 1 });
    for (const { ms, scale } of readAt(grow)) expect(scale, `scale at ${ms}`).toBeCloseTo(position(SPRINGS.defaultSpatial, ms / 1000), 3);
    // The last of it reaches the corner, and a little past.
    expect(Math.max(...poses(grow).map((pose) => pose.scale))).toBeGreaterThan(1);
    // From the centre where there is no point (the key).
    const key = page.node("button", "btn", HOST);
    ripple(element(key));
    expect(key.children[0].children[0].style.width).toBe(`${Math.round(2 * Math.hypot(100, 20) * 1000) / 1000}px`);
  });

  it("is one at a time on a control, and none for less motion", () => {
    const host = page.node("button", "btn", HOST);
    ripple(element(host), 60, 105);
    const first = rippled(host)[0];
    ripple(element(host), 200, 130);
    expect(rippled(host).length).toBe(1);
    expect(rippled(host)[0]).not.toBe(first);
    motion.reduced = true;
    const quiet = page.node("button", "btn", HOST);
    ripple(element(quiet), 60, 105);
    expect(quiet.children).toEqual([]);
  });

  it("fades on the default effects spring from the moment that the press is over, as the ripple of the desktop does, and is taken away", () => {
    const host = page.node("button", "btn", HOST);
    ripple(element(host), 80, 110);
    const circle = rippled(host)[0].children[0];
    clock = 1060;
    letGo(element(host));
    expect(circle.animations.length).toBe(2);
    const fade = circle.animations[1];
    expect(fade.options).toMatchObject({ duration: settleTime(SPRINGS.defaultEffects) * 1000, fill: "forwards" });
    expect(fade.options.duration).toBeCloseTo(267, -1);
    // It does not wait for the ripple to cover the control: it sets off at once, while the ripple goes on spreading.
    expect(fade.options.delay ?? 0).toBe(0);
    expect(fade.keyframes[0]).toMatchObject({ opacity: RIPPLE_ALPHA });
    expect(last(fade.keyframes)).toMatchObject({ opacity: 0 });
    expect(nonincreasing(fade.keyframes.map((frame) => Number(frame.opacity)))).toBe(true);
    // It is the default effects spring that takes it from RIPPLE_ALPHA to 0 (kit: 1 - DefaultEffects.Position of the time since the release).
    for (const ms of TIMES) expect(playedAt(fade, ms).opacity, `opacity at ${ms}`).toBeCloseTo(RIPPLE_ALPHA * (1 - position(SPRINGS.defaultEffects, ms / 1000)), 3);
    expect(playedAt(fade, 0).opacity).toBe(RIPPLE_ALPHA);
    // A second release changes nothing.
    letGo(element(host));
    expect(circle.animations.length).toBe(2);
    fade.finish();
    expect(rippled(host)).toEqual([]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("fades at once, however long the press was, and goes at once where the browser does not animate", () => {
    const host = page.node("button", "btn", HOST);
    ripple(element(host), 80, 110);
    clock = 3000;
    letGo(element(host));
    expect(host.children[0].children[0].animations[1].options.delay ?? 0).toBe(0);
    page.doc.animates = false;
    const still = page.node("button", "btn", HOST);
    ripple(element(still), 80, 110);
    letGo(element(still));
    expect(still.children).toEqual([]);
  });
});

describe("what the page does of its own accord", () => {
  const install_ = (): Installed => (installed = install(page.doc as unknown as Document, { host: screen.host }));
  const pointer = (target: FakeNode | null, extra: Record<string, unknown> = {}) => ({ target, button: 0, isPrimary: true, pointerType: "mouse", clientX: 0, clientY: 0, relatedTarget: null, ...extra });
  const BTN: Rect = { left: 50, top: 100, width: 200, height: 40 };
  const rippled = (host: FakeNode) => host.children.filter((child) => child.classes.has("ripple"));

  describe("the control that opened a surface", () => {
    let clock = 0;
    beforeEach(() => {
      clock = 1000;
      vi.spyOn(performance, "now").mockImplementation(() => clock);
    });

    it("is the control that the click was on, with its box at the moment that it was pressed, for the handler of that click, once", () => {
      const control = page.node("button", "btn", BUTTON);
      const glyph = page.node("span", "ic", null, control);
      install_();
      let taken: Opener | null = null;
      page.fire("click", { target: glyph }, () => (taken = takeOpener()));
      expect(taken).toEqual({ element: control, box: BUTTON, at: 1000 });
      // What opens after the click was handled (a timer, an answer of the server) grows from no control.
      page.fire("click", { target: glyph });
      expect(takeOpener()).toBeNull();
      let again: Opener | null = null;
      page.fire("click", { target: glyph }, () => {
        takeOpener();
        again = takeOpener();
      });
      expect(again).toBeNull();
    });

    it("is not the control of a click that is older than a moment, and is the row for the button that covers a row", () => {
      const control = page.node("button", "btn", BUTTON);
      install_();
      let late: Opener | null = null;
      page.fire("click", { target: control }, () => {
        clock = 1300;
        late = takeOpener();
      });
      expect(late).toBeNull();
      const row = page.node("div", "item linkrow", { left: 0, top: 200, width: 500, height: 60 });
      const cover = page.node("button", "rowopen", { left: 0, top: 200, width: 500, height: 60 }, row);
      let found: Opener | null = null;
      page.fire("click", { target: cover }, () => (found = takeOpener()));
      expect((found as Opener | null)?.element).toBe(row);
      expect((found as Opener | null)?.box).toEqual({ left: 0, top: 200, width: 500, height: 60 });
    });

    it("keeps the box that a menu entry had when it was clicked, which is gone as its menu closes before its handler runs", () => {
      const menu = page.node("div", "menu", { left: 10, top: 10, width: 200, height: 300 });
      const entry = page.node("button", "", { left: 10, top: 50, width: 200, height: 40 }, menu);
      install_();
      let taken: Opener | null = null;
      page.fire("click", { target: entry }, () => {
        menu.remove();
        taken = takeOpener();
      });
      expect((taken as Opener | null)?.box).toEqual({ left: 10, top: 50, width: 200, height: 40 });
    });

    it("is none for a control that has no size", () => {
      const hidden = page.node("button", "btn");
      install_();
      let taken: Opener | null = null;
      page.fire("click", { target: hidden }, () => (taken = takeOpener()));
      expect(taken).toBeNull();
    });
  });

  describe("the ripples of the controls", () => {
    it("spreads from the pointer as it goes down on a control, and lets go as it goes up", () => {
      const control = page.node("button", "btn", BTN);
      install_();
      page.fire("pointerdown", pointer(control, { clientX: 80, clientY: 110 }));
      expect(rippled(control).length).toBe(1);
      const circle = rippled(control)[0].children[0];
      expect(circle.animations.length).toBe(1);
      page.fire("pointerup", pointer(control));
      expect(circle.animations.length).toBe(2);
      circle.animations[1].finish();
      expect(rippled(control)).toEqual([]);
    });

    it("lets go of the ripple that it had before when another begins", () => {
      const one = page.node("button", "btn", BTN);
      const two = page.node("button", "iconbtn", { left: 300, top: 100, width: 48, height: 48 });
      install_();
      page.fire("pointerdown", pointer(one, { clientX: 80, clientY: 110 }));
      page.fire("pointerdown", pointer(two, { clientX: 320, clientY: 120 }));
      expect(rippled(one)[0].children[0].animations.length).toBe(2);
      expect(rippled(two).length).toBe(1);
    });

    it("is not for a button that is not the first, a control that is unavailable, or what is no control", () => {
      const control = page.node("button", "btn", BTN);
      const disabled = page.node("button", "btn", BTN, page.doc.body, { disabled: "" });
      const aria = page.node("button", "btn", BTN, page.doc.body, { "aria-disabled": "true" });
      const text = page.node("div", "", BTN);
      install_();
      page.fire("pointerdown", pointer(control, { button: 2 }));
      page.fire("pointerdown", pointer(control, { isPrimary: false }));
      page.fire("pointerdown", pointer(disabled));
      page.fire("pointerdown", pointer(aria));
      page.fire("pointerdown", pointer(text));
      expect([control, disabled, aria, text].map((node) => rippled(node).length)).toEqual([0, 0, 0, 0]);
    });

    it("ripples on the pill of a destination, the row for the button that covers it, and a key from the centre", () => {
      const dest = page.node("a", "dest", BTN, page.doc.body, { href: "#" });
      const pill = page.node("span", "pill", { left: 60, top: 104, width: 56, height: 32 }, dest);
      const row = page.node("div", "item linkrow", { left: 0, top: 200, width: 500, height: 60 });
      const cover = page.node("button", "rowopen", { left: 0, top: 200, width: 500, height: 60 }, row);
      const control = page.node("button", "btn", BTN);
      install_();
      page.fire("pointerdown", pointer(dest, { clientX: 70, clientY: 110 }));
      expect([rippled(pill).length, rippled(dest).length]).toEqual([1, 0]);
      page.fire("pointerdown", pointer(cover, { clientX: 70, clientY: 210 }));
      expect([rippled(row).length, rippled(cover).length]).toEqual([1, 0]);
      page.fire("keydown", { target: control, key: "Enter", repeat: false });
      expect(rippled(control).length).toBe(1);
      const circle = rippled(control)[0].children[0];
      // From the centre: the farthest corner is at the distance of half the diagonal.
      expect(circle.style.width).toBe(`${Math.round(2 * Math.hypot(100, 20) * 1000) / 1000}px`);
      page.fire("keyup", { target: control, key: "Enter" });
      expect(circle.animations.length).toBe(2);
      // A key that is held down does not begin another, and a key that is no press does not either.
      const other = page.node("button", "btn", BTN);
      page.fire("keydown", { target: other, key: "Enter", repeat: true });
      page.fire("keydown", { target: other, key: "a", repeat: false });
      expect(rippled(other)).toEqual([]);
    });
  });

  describe("the light under the pointer", () => {
    const LIT: Rect = { left: 50, top: 100, width: 200, height: 40 };
    const glowsOf = (host: FakeNode) => host.children.filter((child) => child.classes.has("glow"));
    const move = (target: FakeNode | null, x: number, y: number, extra: Record<string, unknown> = {}) =>
      page.fire("pointermove", pointer(target, { clientX: x, clientY: y, ...extra }));
    const away = (from: FakeNode, to: FakeNode | null = null) => page.fire("pointerout", pointer(from, { relatedTarget: to }));
    /** The alpha that a fade starts at, and the one that it ends at: its first and its last keyframe. */
    const startOf = (fade: FakeAnimation) => Number(fade.keyframes[0].opacity);
    const endOf = (fade: FakeAnimation) => Number(last(fade.keyframes).opacity);
    const place = (glow: FakeNode) => [glow.style["--lx"], glow.style["--ly"]];
    const FADE_MS = settleTime(SPRINGS.fastEffects) * 1000;
    /** GLOW_STRENGTH times the state layer under the pointer (8 %) and under a press (10 %). */
    const HOVER = Math.min(GLOW_STRENGTH * 0.08, 0.3);
    const PRESSED = Math.min(GLOW_STRENGTH * 0.1, 0.3);

    it("is made as the pointer first moves over a control, and not before: a page that nothing touches has none", () => {
      const control = page.node("button", "btn", LIT);
      const other = page.node("button", "btn tonal", LIT);
      install_();
      screen.run(5000);
      expect([control, other].map((node) => node.children.length)).toEqual([0, 0]);
      move(control, 80, 110);
      expect(glowsOf(control).length).toBe(1);
      expect(other.children).toEqual([]);
      const [glow] = glowsOf(control);
      expect(glow.tag).toBe("span");
      expect([...glow.classes]).toEqual(["glow"]);
      expect(glow.attributes.get("aria-hidden")).toBe("true");
      // The pointer that goes on over the control makes no other.
      move(control, 120, 115);
      move(control, 200, 130);
      expect(control.children).toEqual([glow]);
    });

    it("follows the pointer by two properties of its own, in pixels of the box of the control, and keeps to the box where the pointer is outside it", () => {
      const control = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110);
      const [glow] = glowsOf(control);
      expect(place(glow)).toEqual(["30px", "10px"]);
      move(control, 80.4376, 110.1234);
      expect(place(glow)).toEqual(["30.438px", "10.123px"]);
      // Outside the box on each side: kept in it, at the edge that is the nearest.
      move(control, -20, 500);
      expect(place(glow)).toEqual(["0px", "40px"]);
      move(control, 1000, 120);
      expect(place(glow)).toEqual(["200px", "20px"]);
      move(control, 50, 100);
      expect(place(glow)).toEqual(["0px", "0px"]);
      move(control, 250, 140);
      expect(place(glow)).toEqual(["200px", "40px"]);
      // The box is where it is now: the page has scrolled.
      control.box = { ...LIT, left: 70, top: 60 };
      move(control, 80, 110);
      expect(place(glow)).toEqual(["10px", "40px"]);
    });

    it("writes the two properties and nothing else as the pointer moves: no animation, and no write where the place is the same", () => {
      const control = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110);
      const [glow] = glowsOf(control);
      const writes = vi.spyOn(glow.style, "setProperty");
      for (let i = 0; i < 20; i++) move(control, 80 + i, 110);
      // The first of them is where the pointer was, and the height never changes.
      expect(writes.mock.calls.length).toBe(19);
      expect(writes.mock.calls.every(([name]) => name === "--lx")).toBe(true);
      move(control, 99, 110);
      expect(writes.mock.calls.length).toBe(19);
      expect(glow.animations.length).toBe(1);
    });

    it("is, at the pointer, GLOW_STRENGTH times as opaque as the state layer under it, and 0.3 at the most: 0.096 under the pointer, 0.12 pressed", () => {
      expect(GLOW_STRENGTH).toBe(1.2);
      expect(glowAlpha(0.08)).toBeCloseTo(0.096, 9);
      expect(glowAlpha(0.1)).toBeCloseTo(0.12, 9);
      expect(glowAlpha(0)).toBe(0);
      expect(glowAlpha(0.25)).toBeCloseTo(0.3, 9);
      expect(glowAlpha(0.5)).toBe(0.3);
      expect(glowAlpha(1)).toBe(0.3);
      for (const layer of [0.04, 0.08, 0.1, 0.16, 0.24, 0.3, 0.6]) expect(glowAlpha(layer)).toBeCloseTo(Math.min(GLOW_STRENGTH * layer, 0.3), 9);
      const control = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110);
      const [glow] = glowsOf(control);
      // What the control shows of it is its opacity: the page gives it where the fade goes, under the pointer and, below, pressed.
      expect(Number(glow.style.opacity)).toBeCloseTo(0.096, 9);
      expect(endOf(glow.animations[0])).toBeCloseTo(0.096, 9);
      page.fire("pointerdown", pointer(control, { clientX: 80, clientY: 110 }));
      expect(Number(glow.style.opacity)).toBeCloseTo(0.12, 9);
      expect(endOf(glow.animations[1])).toBeCloseTo(0.12, 9);
    });

    it("fades in on the fast effects spring, from nothing, as the state layer under it does: it does not pop where the pointer comes", () => {
      const control = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110);
      const [glow] = glowsOf(control);
      expect(glow.animations.length).toBe(1);
      const fade = glow.animations[0];
      expect(fade.options.duration).toBeCloseTo(FADE_MS, 6);
      expect(fade.options.duration).toBeCloseTo(183, -1);
      expect(startOf(fade)).toBe(0);
      expect(endOf(fade)).toBeCloseTo(HOVER, 9);
      expect(nondecreasing(fade.keyframes.map((frame) => Number(frame.opacity)))).toBe(true);
      // The fast effects spring does not overshoot: it never goes past where it goes.
      expect(Math.max(...fade.keyframes.map((frame) => Number(frame.opacity)))).toBeLessThanOrEqual(HOVER);
      for (const ms of TIMES) expect(playedAt(fade, ms).opacity, `opacity at ${ms}`).toBeCloseTo(HOVER * position(SPRINGS.fastEffects, ms / 1000), 3);
      expect(playedAt(fade, 50).opacity).toBeGreaterThan(HOVER * 0.4);
      expect(playedAt(fade, settledBy(SPRINGS.fastEffects)).opacity).toBeCloseTo(HOVER, 9);
    });

    it("is a little stronger while the control is pressed, from where it is, and goes back as the press is let go; a button that is not the first changes nothing", () => {
      const control = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110);
      const [glow] = glowsOf(control);
      glow.animations[0].currentTime = 100;
      const now = HOVER * position(SPRINGS.fastEffects, 0.1);
      page.fire("pointerdown", pointer(control, { clientX: 80, clientY: 110 }));
      expect(glow.animations.length).toBe(2);
      // The fade that it cancelled does not take it away.
      expect(glow.animations[0].playState).toBe("idle");
      expect(glowsOf(control)).toEqual([glow]);
      const press = glow.animations[1];
      expect(startOf(press)).toBeCloseTo(now, 3);
      expect(endOf(press)).toBeCloseTo(PRESSED, 9);
      press.finish();
      page.fire("pointerup", pointer(control, { clientX: 80, clientY: 110 }));
      expect(glow.animations.length).toBe(3);
      expect(startOf(glow.animations[2])).toBeCloseTo(PRESSED, 9);
      expect(endOf(glow.animations[2])).toBeCloseTo(HOVER, 9);
      expect(Number(glow.style.opacity)).toBeCloseTo(HOVER, 9);
      glow.animations[2].finish();
      expect(glowsOf(control)).toEqual([glow]);
      // The other button of the mouse, and a press that began elsewhere, do not light it more.
      page.fire("pointerdown", pointer(control, { button: 2 }));
      move(control, 90, 110, { buttons: 1 });
      expect(glow.animations.length).toBe(3);
    });

    it("goes out as the pointer leaves, on the same spring, from where it is, and is taken away once it has faded", () => {
      const control = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110);
      const [glow] = glowsOf(control);
      glow.animations[0].finish();
      away(control);
      expect(glow.animations.length).toBe(2);
      const out = glow.animations[1];
      expect(out.options.duration).toBeCloseTo(FADE_MS, 6);
      expect(startOf(out)).toBeCloseTo(HOVER, 9);
      expect(endOf(out)).toBe(0);
      expect(nonincreasing(out.keyframes.map((frame) => Number(frame.opacity)))).toBe(true);
      for (const ms of TIMES) expect(playedAt(out, ms).opacity, `opacity at ${ms}`).toBeCloseTo(HOVER * (1 - position(SPRINGS.fastEffects, ms / 1000)), 3);
      expect(Number(glow.style.opacity)).toBe(0);
      // It is there while it fades, and gone as it has.
      expect(glowsOf(control)).toEqual([glow]);
      screen.run(5000);
      expect(glowsOf(control)).toEqual([glow]);
      out.finish();
      expect(control.children).toEqual([]);
      expect(glow.isConnected).toBe(false);
      expect(vi.getTimerCount()).toBe(0);
    });

    it("goes out from where its fade in had it, and at once where it has not begun to show", () => {
      const early = page.node("button", "btn", LIT);
      const first = page.node("button", "btn tonal", LIT);
      install_();
      move(early, 80, 110);
      const fadeIn = glowsOf(early)[0].animations[0];
      fadeIn.currentTime = 60;
      away(early);
      const out = glowsOf(early)[0].animations[1];
      expect(startOf(out)).toBeCloseTo(HOVER * position(SPRINGS.fastEffects, 0.06), 3);
      expect(endOf(out)).toBe(0);
      expect(fadeIn.playState).toBe("idle");
      expect(glowsOf(early).length).toBe(1);
      // One that the pointer leaves before the first frame of its fade has nothing to fade: it is taken away, with its fade.
      move(first, 80, 110);
      const glow = glowsOf(first)[0];
      away(first);
      expect(first.children).toEqual([]);
      expect(glow.animations.length).toBe(1);
      expect(glow.animations[0].playState).toBe("idle");
    });

    it("comes back where the pointer comes back while it goes out, from where it is, and is not taken away by the fade that it cancelled", () => {
      const control = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110);
      const [glow] = glowsOf(control);
      glow.animations[0].finish();
      away(control);
      const out = glow.animations[1];
      out.currentTime = 50;
      move(control, 100, 120);
      expect(glow.animations.length).toBe(3);
      expect(out.playState).toBe("idle");
      const back = glow.animations[2];
      expect(startOf(back)).toBeCloseTo(HOVER * (1 - position(SPRINGS.fastEffects, 0.05)), 3);
      expect(endOf(back)).toBeCloseTo(HOVER, 9);
      expect(glowsOf(control)).toEqual([glow]);
      back.finish();
      expect(glowsOf(control)).toEqual([glow]);
      expect(place(glow)).toEqual(["50px", "20px"]);
    });

    it("goes out of the control that the pointer has left for another, as the other is lit, and out of every control where the pointer is over none", () => {
      const a = page.node("button", "btn", LIT);
      const b = page.node("button", "btn tonal", { left: 300, top: 100, width: 100, height: 40 });
      const text = page.node("p", "", { left: 0, top: 300, width: 400, height: 30 });
      install_();
      move(a, 80, 110);
      glowsOf(a)[0].animations[0].finish();
      // The pointer goes to the other control: the moves say so, with no word of its leaving the first.
      move(b, 320, 110);
      expect(endOf(glowsOf(a)[0].animations[1])).toBe(0);
      expect(Number(glowsOf(b)[0].style.opacity)).toBeCloseTo(HOVER, 9);
      glowsOf(b)[0].animations[0].finish();
      // And back, and on to what is no control.
      move(a, 90, 110);
      expect(Number(glowsOf(a)[0].style.opacity)).toBeCloseTo(HOVER, 9);
      expect(endOf(glowsOf(b)[0].animations[1])).toBe(0);
      move(text, 100, 310);
      expect(endOf(glowsOf(a)[0].animations[glowsOf(a)[0].animations.length - 1])).toBe(0);
      for (const host of [a, b]) for (const glow of glowsOf(host)) glow.playing.slice().forEach((animation) => animation.finish());
      expect([a.children.length, b.children.length]).toEqual([0, 0]);
    });

    it("is on the part of a control that ripples: the pill of a destination, and the row for the button that covers it, and stays as the pointer goes on in them", () => {
      const dest = page.node("a", "dest", LIT, page.doc.body, { href: "#" });
      const pill = page.node("span", "pill", { left: 60, top: 104, width: 56, height: 32 }, dest);
      const label = page.node("span", "lbl", { left: 60, top: 140, width: 56, height: 14 }, dest);
      const row = page.node("div", "item linkrow", { left: 0, top: 200, width: 500, height: 60 });
      const cover = page.node("button", "rowopen", { left: 0, top: 200, width: 500, height: 60 }, row);
      install_();
      move(pill, 70, 110);
      expect([glowsOf(pill).length, glowsOf(dest).length]).toEqual([1, 0]);
      const glow = glowsOf(pill)[0];
      glow.animations[0].finish();
      // To the label of the destination, which is outside the pill: the pointer has not left the destination, and the light keeps to the pill.
      away(pill, label);
      expect(glow.animations.length).toBe(1);
      move(label, 70, 150);
      expect(glow.animations.length).toBe(1);
      expect(place(glow)).toEqual(["10px", "32px"]);
      // Out of the destination.
      away(label, null);
      expect(glow.animations.length).toBe(2);
      expect(endOf(glow.animations[1])).toBe(0);
      // The row is lit for the button that covers it.
      move(cover, 300, 230);
      expect([glowsOf(row).length, glowsOf(cover).length]).toEqual([1, 0]);
      expect(place(glowsOf(row)[0])).toEqual(["300px", "30px"]);
    });

    it("stays on a row across the part of it that is no control, as the avatar that the page draws above its cover, and goes out as the pointer leaves the row", () => {
      const row = page.node("div", "item linkrow", { left: 0, top: 200, width: 500, height: 60 });
      const cover = page.node("button", "rowopen", { left: 0, top: 200, width: 500, height: 60 }, row);
      const avatar = page.node("span", "avatar", { left: 8, top: 206, width: 48, height: 48 }, row);
      const letter = page.node("span", "", { left: 20, top: 220, width: 24, height: 20 }, avatar);
      install_();
      move(cover, 300, 230);
      const [glow] = glowsOf(row);
      glow.animations[0].finish();
      // Onto the avatar and its letter: the row has not been left, the light follows the pointer across them and does not fade.
      away(cover, avatar);
      move(avatar, 30, 230);
      expect(place(glow)).toEqual(["30px", "30px"]);
      away(avatar, letter);
      move(letter, 40, 235);
      expect(place(glow)).toEqual(["40px", "35px"]);
      expect(glowsOf(row)).toEqual([glow]);
      expect(glow.animations.length).toBe(1);
      // Back onto the cover, and out of the row by the avatar: only now does it go out.
      away(letter, cover);
      move(cover, 200, 230);
      expect(glow.animations.length).toBe(1);
      away(cover, avatar);
      away(avatar, null);
      expect(glow.animations.length).toBe(2);
      expect(endOf(glow.animations[1])).toBe(0);
    });

    it("leaves a control in a row its own light, and takes a row that has no cover for no host of what is no control in it", () => {
      const row = page.node("div", "item linkrow", { left: 0, top: 200, width: 500, height: 60 });
      const cover = page.node("button", "rowopen", { left: 0, top: 200, width: 500, height: 60 }, row);
      const use = page.node("button", "btn tonal", { left: 400, top: 210, width: 80, height: 40 }, row);
      const plain = page.node("div", "item", { left: 0, top: 300, width: 500, height: 60 });
      const text = page.node("span", "", { left: 10, top: 310, width: 100, height: 20 }, plain);
      install_();
      move(cover, 300, 230);
      glowsOf(row)[0].animations[0].finish();
      // To the button in the row: the light of the row goes out, and the button is lit.
      away(cover, use);
      move(use, 420, 230);
      expect(endOf(glowsOf(row)[0].animations[1])).toBe(0);
      expect(glowsOf(use).length).toBe(1);
      expect(place(glowsOf(use)[0])).toEqual(["20px", "20px"]);
      // Over the text of a row that nothing covers, there is no light.
      away(use, text);
      move(text, 20, 320);
      expect(glowsOf(plain)).toEqual([]);
      expect(text.children).toEqual([]);
    });

    it("is for a mouse and a pen, and not for a touch, a control that is unavailable, or what is no control", () => {
      const control = page.node("button", "btn", LIT);
      const disabled = page.node("button", "btn", LIT, page.doc.body, { disabled: "" });
      const aria = page.node("button", "btn", LIT, page.doc.body, { "aria-disabled": "true" });
      const text = page.node("div", "", LIT);
      const pen = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110, { pointerType: "touch" });
      page.fire("pointerover", pointer(control, { pointerType: "touch" }));
      page.fire("pointerdown", pointer(control, { pointerType: "touch" }));
      move(disabled, 80, 110);
      move(aria, 80, 110);
      move(text, 80, 110);
      expect([control, disabled, aria, text].map((node) => glowsOf(node).length)).toEqual([0, 0, 0, 0]);
      move(pen, 80, 110, { pointerType: "pen" });
      expect(glowsOf(pen).length).toBe(1);
    });

    it("is lit by the pointer that comes over a control, before it moves on it", () => {
      const control = page.node("button", "btn", LIT);
      install_();
      page.fire("pointerover", pointer(control, { clientX: 60, clientY: 105 }));
      expect(glowsOf(control).length).toBe(1);
      expect(place(glowsOf(control)[0])).toEqual(["10px", "5px"]);
    });

    it("is none for a person who asks for less motion, and one that is lit goes at once; and none where the colours are forced", () => {
      const control = page.node("button", "btn", LIT);
      install_();
      motion.reduced = true;
      move(control, 80, 110);
      expect(control.children).toEqual([]);
      motion.reduced = false;
      move(control, 80, 110);
      const [glow] = glowsOf(control);
      expect(glow).toBeDefined();
      motion.reduced = true;
      move(control, 90, 110);
      expect(control.children).toEqual([]);
      expect(glow.animations[0].playState).toBe("idle");
      // Where the colours are forced, none is made.
      motion.reduced = false;
      vi.stubGlobal("window", { setTimeout: (run: () => void, ms?: number) => setTimeout(run, ms), matchMedia: (query: string) => ({ matches: query.includes("forced-colors") }) });
      move(control, 80, 110);
      expect(control.children).toEqual([]);
      // And where they are not, the media query is asked and answers no.
      vi.stubGlobal("window", { setTimeout: (run: () => void, ms?: number) => setTimeout(run, ms), matchMedia: () => ({ matches: false }) });
      move(control, 80, 110);
      expect(glowsOf(control).length).toBe(1);
    });

    it("asks nothing of the page for a move over what is no control while no light is lit, and asks once, for all the moves, whether the colours are forced", () => {
      const asked = vi.fn((_query: string) => ({ matches: false }));
      vi.stubGlobal("window", { setTimeout: (run: () => void, ms?: number) => setTimeout(run, ms), matchMedia: asked });
      const control = page.node("button", "btn", LIT);
      const text = page.node("div", "", LIT);
      install_();
      // Most of the moves of a pointer are over text and space: they ask for nothing, not even the media query.
      for (let i = 0; i < 20; i++) move(text, 60 + i, 105);
      expect(asked).not.toHaveBeenCalled();
      for (let i = 0; i < 20; i++) move(control, 60 + i, 105);
      expect(asked).toHaveBeenCalledTimes(1);
      expect(asked).toHaveBeenCalledWith("(forced-colors: active)");
      // The light that is lit goes out of a move over text, which is how it leaves a control that has a part that is no control.
      glowsOf(control)[0].animations[0].finish();
      move(text, 80, 105);
      expect(glowsOf(control)[0].animations.length).toBe(2);
      expect(glowsOf(control)[0].animations[1].playState).toBe("running");
      expect(endOf(glowsOf(control)[0].animations[1])).toBe(0);
    });

    it("reads the answer of the media query at each move, as a browser keeps it up to date: the colours that become forced put the light out", () => {
      const answer = { matches: false };
      vi.stubGlobal("window", { setTimeout: (run: () => void, ms?: number) => setTimeout(run, ms), matchMedia: () => answer });
      const control = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110);
      expect(glowsOf(control).length).toBe(1);
      answer.matches = true;
      move(control, 90, 110);
      expect(control.children).toEqual([]);
      answer.matches = false;
      move(control, 100, 110);
      expect(glowsOf(control).length).toBe(1);
    });

    it("asks for no frame and sets no timer: a pointer that moves over the controls, presses and leaves costs the loops nothing", () => {
      // The controls that breathe are touched by a pointer that moves over them (the breath of the controls, below): the light itself costs
      // the loops nothing, which is read on a control that has a light and no breath.
      const control = page.node("button", "paletteitem", LIT);
      const row = page.node("div", "item linkrow", { left: 0, top: 200, width: 500, height: 60 });
      const cover = page.node("button", "rowopen", { left: 0, top: 200, width: 500, height: 60 }, row);
      const timeout = vi.spyOn(globalThis, "setTimeout");
      const frame = vi.fn();
      vi.stubGlobal("requestAnimationFrame", frame);
      install_();
      for (let i = 0; i < 60; i++) move(i % 2 ? control : cover, 60 + i * 3, 105 + (i % 30));
      // The light was there, and moved from one control to the other, and none of it was a frame or a timer: the control that the
      // pointer is over now has its light, and the one that it left has none.
      expect([glowsOf(control).length, glowsOf(row).length]).toEqual([1, 0]);
      expect(glowsOf(control)[0].animations.length).toBe(1);
      page.fire("pointerdown", pointer(control, { clientX: 100, clientY: 110 }));
      page.fire("pointerup", pointer(control, { clientX: 100, clientY: 110 }));
      away(control);
      screen.run(30_000);
      expect(screen.requested).toBe(0);
      expect(screen.waiting).toBe(false);
      expect(installed?.life.frames).toEqual({ controls: 0, avatars: 0 });
      expect(installed?.life.scheduled).toBe(false);
      expect(timeout).not.toHaveBeenCalled();
      expect(frame).not.toHaveBeenCalled();
      expect(vi.getTimerCount()).toBe(0);
    });

    it("is made again where the page drew the control again, and is taken away where the control is gone", () => {
      const control = page.node("button", "btn", LIT);
      const other = page.node("button", "btn tonal", LIT);
      install_();
      move(control, 80, 110);
      const old = glowsOf(control)[0];
      // The page put other children in the control: the light is not in it any more.
      old.remove();
      move(control, 90, 110);
      const fresh = glowsOf(control)[0];
      expect(fresh).toBeDefined();
      expect(fresh).not.toBe(old);
      expect(old.animations[0].playState).toBe("idle");
      // A control that went with no word of the pointer leaving it: the next move takes its light away.
      control.remove();
      move(other, 80, 110);
      expect(fresh.isConnected).toBe(false);
      expect(fresh.animations.every((one) => one.playState !== "running")).toBe(true);
      expect(glowsOf(other).length).toBe(1);
    });

    it("has no fade where the browser does not animate: it is at its opacity at once, and goes at once", () => {
      page.doc.animates = false;
      const control = page.node("button", "btn", LIT);
      install_();
      move(control, 80, 110);
      const [glow] = glowsOf(control);
      expect(Number(glow.style.opacity)).toBeCloseTo(HOVER, 9);
      away(control);
      expect(control.children).toEqual([]);
    });

    it("is taken away with the page: a light that is lit, or goes out, is gone, and nothing answers any more", () => {
      const lit = page.node("button", "btn", LIT);
      const going = page.node("button", "btn tonal", LIT);
      const { uninstall } = install_();
      move(lit, 80, 110);
      glowsOf(lit)[0].animations[0].finish();
      // The pointer goes on to the other: the first is going out, and the second is coming in, and both are under way.
      move(going, 80, 110);
      const first = glowsOf(lit)[0];
      const second = glowsOf(going)[0];
      expect([first.animations.length, second.animations.length]).toEqual([2, 1]);
      expect([first.playing.length, second.playing.length]).toEqual([1, 1]);
      uninstall();
      expect([lit.children, going.children]).toEqual([[], []]);
      expect([first.playing.length, second.playing.length]).toEqual([0, 0]);
      move(going, 80, 110);
      expect(going.children).toEqual([]);
      expect(vi.getTimerCount()).toBe(0);
    });
  });

  describe("the fields that say nothing in their place", () => {
    it("get a placeholder of a space, so that the style sheet can tell that they are empty and float their label", () => {
      const field = page.node("div", "field");
      const bare = page.node("input", "", null, field);
      const said = page.node("input", "", null, field, { placeholder: "java" });
      const select = page.node("select", "", null, field);
      const search = page.node("input", "");
      const outside = page.node("div", "search");
      const inside = page.node("input", "", null, outside);
      install_();
      expect(bare.attributes.get("placeholder")).toBe(" ");
      expect(said.attributes.get("placeholder")).toBe("java");
      expect([select, search, inside].map((node) => node.attributes.has("placeholder"))).toEqual([false, false, false]);
    });

    it("are found as they are added to the page", () => {
      page.win.MutationObserver = FakeObserver;
      install_();
      const observer = FakeObserver.made.find((made) => made.watched.has(page.doc.body)) as FakeObserver;
      const field = page.node("div", "field");
      const input = page.node("input", "", null, field);
      observer.tell([{ addedNodes: [field] }] as never);
      expect(input.attributes.get("placeholder")).toBe(" ");
      // And a node of another kind is not what it looks at.
      observer.tell([{ addedNodes: [{ nodeType: 3 }] }] as never);
    });
  });

  describe("the breath of the controls that the pointer is over", () => {
    const hovering = (control: FakeNode, extra: Record<string, unknown> = {}) => {
      control.hover = true;
      page.fire("pointerover", pointer(control, extra));
    };
    /** The pointer moves over the control, which touches it for a moment. */
    const moving = (control: FakeNode, extra: Record<string, unknown> = {}) => page.fire("pointermove", pointer(control, extra));
    const scaleOf = (control: FakeNode) => (control.style.scale === undefined ? undefined : Number(control.style.scale));

    it("asks for no frame as the page is installed, nor for one for what no pointer touches", () => {
      page.node("button", "btn", BTN);
      install_();
      expect(screen.requested).toBe(0);
      screen.run(60_000);
      expect(screen.requested).toBe(0);
      expect(installed?.life.scheduled).toBe(false);
    });

    it("breathes while the pointer is over a button and moves over it, by half of the breath of a shape, at its own phase, and the energy does not sag", () => {
      const control = page.node("button", "btn", BTN);
      const other = page.node("button", "btn tonal", BTN);
      install_();
      hovering(control);
      hovering(other);
      const seen: number[][] = [[], []];
      for (let i = 0; i < 180; i++) {
        // A pointer that is in use moves, and each move touches the control that it is over, so that the energy stays where it is.
        moving(control);
        moving(other);
        screen.run(33);
        seen[0].push(scaleOf(control) as number);
        seen[1].push(scaleOf(other) as number);
      }
      for (const values of seen) {
        expect(values.every(Number.isFinite)).toBe(true);
        // It is never smaller than it is, and never larger than half of the swell of a shape.
        expect(Math.min(...values)).toBeGreaterThanOrEqual(1);
        expect(Math.max(...values)).toBeLessThanOrEqual(1 + HOVER_BREATH * BREATH_SCALE + 1e-5);
        expect(Math.max(...values) - Math.min(...values)).toBeGreaterThan(0.002);
      }
      // The two are not in step.
      expect(seen[0]).not.toEqual(seen[1]);
      // It is the CSS property `scale` that moves, so that the transform and the transitions of the control are not touched.
      expect(control.style.transform).toBeUndefined();
      expect(control.style.rotate).toBeUndefined();
      // At full energy for as long as the pointer moves: a minute, and more, and the frames go on.
      for (let i = 0; i < 600; i++) {
        moving(control);
        screen.run(100);
      }
      expect(installed?.life.scheduled).toBe(true);
      expect(installed?.life.controls.clockOf(element(control), screen.time).energy(screen.time)).toBeGreaterThan(0.99);
    });

    // The desktop's controls are touched as the pointer comes onto them and as it moves over them, and rest after the tail of the last touch: a pointer
    // that rests on a control is no touch, and a control that is held awake for as long as it stays asks for the frames of the screen for ever.
    it("rests after the tail of its last touch with the pointer still over it, takes the style off, and asks for nothing more", () => {
      const control = page.node("button", "btn", BTN);
      install_();
      hovering(control);
      screen.run(2000);
      expect(scaleOf(control)).toBeGreaterThan(1);
      // It still moves in the tail, with the pointer where it came, and eases down.
      screen.run(WEB_TAIL / 2);
      expect(installed?.life.scheduled).toBe(true);
      expect(installed?.life.controls.clocks.has(element(control))).toBe(true);
      // No pointerout is told, and the pointer is where it was.
      screen.run(WEB_TAIL / 2 + 600);
      expect(control.hover).toBe(true);
      expect(installed?.life.scheduled).toBe(false);
      expect(screen.waiting).toBe(false);
      expect(control.style.scale).toBeUndefined();
      expect(installed?.life.controls.clocks.size).toBe(0);
      // Then there is no frame, no timer, whatever the time that passes.
      const asked = screen.requested;
      const drawn = installed?.life.frames;
      screen.run(120_000);
      expect(screen.requested).toBe(asked);
      expect(installed?.life.frames).toEqual(drawn);
      expect(vi.getTimerCount()).toBe(0);
    });

    it("is touched again where the pointer that rested moves, for a tail of its own, and the pointer that leaves neither cuts the tail short nor makes it longer", () => {
      const control = page.node("button", "btn", BTN);
      install_();
      hovering(control);
      screen.run(WEB_TAIL + 600);
      expect(installed?.life.scheduled).toBe(false);
      moving(control);
      expect(installed?.life.scheduled).toBe(true);
      screen.run(2000);
      expect(scaleOf(control)).toBeGreaterThan(1);
      control.hover = false;
      page.fire("pointerout", pointer(control));
      // The tail is that of the move, which was 2 s ago: it ends 6 s after the leave, and not 8 s.
      screen.run(WEB_TAIL - 2000 - 600);
      expect(installed?.life.scheduled).toBe(true);
      screen.run(1200);
      expect(installed?.life.scheduled).toBe(false);
      expect(control.style.scale).toBeUndefined();
      expect(installed?.life.controls.clocks.size).toBe(0);
    });

    it("lets the control that the pointer left decay on its own tail while the one that it moves over stays at full energy", () => {
      const left = page.node("button", "btn", BTN);
      const over = page.node("button", "btn tonal", BTN);
      install_();
      hovering(left);
      screen.run(1000);
      left.hover = false;
      page.fire("pointerout", pointer(left));
      hovering(over);
      for (let i = 0; i < WEB_TAIL + 1500; i += 100) {
        moving(over);
        screen.run(100);
      }
      expect(left.style.scale).toBeUndefined();
      expect(installed?.life.controls.clocks.has(element(left))).toBe(false);
      expect(scaleOf(over)).toBeGreaterThan(1);
      expect(installed?.life.controls.clocks.has(element(over))).toBe(true);
      expect(installed?.life.scheduled).toBe(true);
      // The pointer stops where it is, and the other rests as the first did.
      screen.run(WEB_TAIL + 600);
      expect(over.style.scale).toBeUndefined();
      expect(installed?.life.controls.clocks.size).toBe(0);
      expect(installed?.life.scheduled).toBe(false);
    });

    it("takes a control that the page took away out of what it follows, and one that is back in the page is touched again", () => {
      const control = page.node("button", "btn", BTN);
      install_();
      hovering(control);
      screen.run(1000);
      // The page draws again, and the control is not in it: nothing says that the pointer left it.
      control.remove();
      screen.run(WEB_TAIL + 600);
      expect(installed?.life.controls.clocks.size).toBe(0);
      expect(installed?.life.scheduled).toBe(false);
      const drawnAgain = page.node("button", "btn", BTN);
      hovering(drawnAgain);
      expect(installed?.life.scheduled).toBe(true);
      screen.run(500);
      expect(scaleOf(drawnAgain)).toBeGreaterThan(1);
    });

    it("is touched by a key and by the focus that the keyboard gave, and not by a pointer of the touch, a control that is unavailable, or a pointer that goes from one part of the control to another", () => {
      const control = page.node("button", "btn", BTN);
      const disabled = page.node("button", "btn", BTN, page.doc.body, { disabled: "" });
      const inner = page.node("span", "ic", null, control);
      install_();
      hovering(control, { pointerType: "touch" });
      hovering(disabled);
      moving(control, { pointerType: "touch" });
      moving(disabled);
      expect(screen.requested).toBe(0);
      page.fire("pointerover", pointer(inner, { relatedTarget: control }));
      expect(installed?.life.controls.clocks.size).toBe(0);
      page.fire("focusin", { target: control });
      expect(installed?.life.controls.clocks.size).toBe(0);
      control.focusVisible = true;
      page.fire("focusin", { target: control });
      expect(installed?.life.controls.clocks.has(element(control))).toBe(true);
      screen.run(WEB_TAIL + 2000);
      expect(installed?.life.scheduled).toBe(false);
      page.fire("keydown", { target: control, key: "ArrowRight", repeat: false });
      expect(installed?.life.controls.clocks.has(element(control))).toBe(true);
      screen.run(WEB_TAIL + 2000);
      expect(control.style.scale).toBeUndefined();
      expect(installed?.life.scheduled).toBe(false);
    });

    it("stops at once where the tab is hidden or the window is blurred, and goes on where it is shown", () => {
      const control = page.node("button", "btn", BTN);
      install_();
      hovering(control);
      screen.run(1000);
      expect(installed?.life.scheduled).toBe(true);
      screen.hidden = true;
      screen.change();
      expect(installed?.life.scheduled).toBe(false);
      expect(screen.waiting).toBe(false);
      const asked = screen.requested;
      screen.run(30_000);
      expect(screen.requested).toBe(asked);
      screen.hidden = false;
      screen.change();
      expect(installed?.life.scheduled).toBe(true);
      screen.blurred = true;
      screen.change();
      expect(screen.waiting).toBe(false);
    });

    it("plays nothing for a person who asks for less motion", () => {
      const control = page.node("button", "btn", BTN);
      install_();
      motion.reduced = true;
      screen.reduce = true;
      hovering(control);
      page.fire("keydown", { target: control, key: "ArrowRight", repeat: false });
      screen.run(5000);
      expect(screen.requested).toBe(0);
      expect(control.style.scale).toBeUndefined();
      expect(installed?.life.frames).toEqual({ controls: 0, avatars: 0 });
    });
  });

  describe("the avatars", () => {
    const AVATAR: Rect = { left: 10, top: 10, width: 40, height: 40 };
    const avatarOf = (name: string, parent: FakeNode = page.doc.body) => {
      const shape = page.node("span", `avatar av-tone ${name}`, AVATAR, parent);
      const letter = page.node("span", "", null, shape);
      letter.text = name.slice(0, 2);
      return { shape, letter };
    };
    const turnOf = (shape: FakeNode) => Number(String(shape.style.rotate).replace("rad", ""));

    it("breathe as their page comes, for the burst of AVATAR_ENTRANCE, with their letters upright, at each its own phase", () => {
      const one = avatarOf("av-1");
      const two = avatarOf("av-2");
      install_();
      expect(installed?.life.avatars.size).toBe(2);
      expect(screen.waiting).toBe(true);
      screen.run(AVATAR_ENTRANCE - 100);
      for (const { shape, letter } of [one, two]) {
        const scale = Number(shape.style.scale);
        expect(scale).toBeGreaterThanOrEqual(1);
        expect(scale).toBeLessThanOrEqual(1 + BREATH_SCALE + 1e-5);
        expect(Math.abs(turnOf(shape))).toBeLessThanOrEqual(BREATH_TURN + 1e-5);
        // The shape turns and the letter turns the other way by as much.
        expect(Number(String(letter.style.rotate).replace("rad", ""))).toBeCloseTo(-turnOf(shape), 5);
        // The independent properties `scale` and `rotate` move it: the `transform` of the style sheet, which turns it under the pointer, is free.
        expect(shape.style.transform).toBeUndefined();
      }
      expect(one.shape.style.scale).not.toBe(two.shape.style.scale);
    });

    it("rest as their entrance ends, with no tail after it, with no style on any of them and no frame asked for", () => {
      const one = avatarOf("av-1");
      const two = avatarOf("av-2");
      install_();
      screen.run(AVATAR_ENTRANCE / 2);
      expect(Number(one.shape.style.scale)).toBeGreaterThan(1);
      screen.run(AVATAR_ENTRANCE / 2 + 150);
      expect(installed?.life.scheduled).toBe(false);
      expect(screen.waiting).toBe(false);
      for (const { shape, letter } of [one, two]) {
        expect([shape.style.scale, shape.style.rotate, letter.style.rotate]).toEqual([undefined, undefined, undefined]);
      }
      const asked = screen.requested;
      const drawn = installed?.life.frames;
      screen.run(120_000);
      expect(screen.requested).toBe(asked);
      expect(installed?.life.frames).toEqual(drawn);
      expect(vi.getTimerCount()).toBe(0);
    });

    // The desktop's avatars are touched as the pointer comes onto them and as it moves over them, and rest after the tail of the last touch.
    it("breathe as the pointer comes onto one and while it moves over it, rest after the tail though it stays, and are awake again on a key, a scroll and a wheel, each with its own tail", () => {
      const { shape } = avatarOf("av-3");
      install_();
      screen.run(AVATAR_ENTRANCE + WEB_TAIL + 1500);
      expect(installed?.life.scheduled).toBe(false);
      shape.hover = true;
      page.fire("pointerover", pointer(shape));
      expect(installed?.life.scheduled).toBe(true);
      // A pointer that moves over it keeps it at full energy, past the tail of one touch.
      for (let moved = 0; moved < WEB_TAIL + 3000; moved += 100) {
        page.fire("pointermove", pointer(shape));
        screen.run(100);
      }
      expect(installed?.life.scheduled).toBe(true);
      expect(Number(shape.style.scale)).toBeGreaterThan(1);
      // It stops moving, and rests after the tail of its last move with the pointer where it is: no pointerout is told, and nothing is asked for.
      screen.run(WEB_TAIL + 600);
      expect(shape.hover).toBe(true);
      expect(installed?.life.scheduled).toBe(false);
      expect(shape.style.scale).toBeUndefined();
      const asked = screen.requested;
      screen.run(120_000);
      expect(screen.requested).toBe(asked);
      // The pointer that leaves is no touch.
      shape.hover = false;
      page.fire("pointerout", pointer(shape));
      expect(installed?.life.scheduled).toBe(false);
      for (const type of ["scroll", "wheel", "keydown"]) {
        page.fireWindow(type);
        expect(installed?.life.scheduled, type).toBe(true);
        screen.run(300);
        expect(Number(shape.style.scale), type).toBeGreaterThan(1);
        screen.run(WEB_TAIL + 1500);
        expect(installed?.life.scheduled, type).toBe(false);
        expect(shape.style.scale, type).toBeUndefined();
      }
    });

    it("rest after the tail of a pointer that nothing told to leave, and leave the page that took them away", () => {
      const { shape } = avatarOf("av-4");
      const other = avatarOf("av-5");
      install_();
      // A pointer that comes while the page arrives is the window arriving, and has no tail: it comes after the entrance.
      screen.run(AVATAR_ENTRANCE + 500);
      shape.hover = true;
      page.fire("pointerover", pointer(shape));
      screen.run(5000);
      expect(installed?.life.scheduled).toBe(true);
      // The page is drawn again under a pointer that has gone, and nobody says so.
      shape.hover = false;
      screen.run(WEB_TAIL + 2000);
      expect(installed?.life.scheduled).toBe(false);
      other.shape.remove();
      page.fireWindow("scroll");
      screen.run(500);
      expect(installed?.life.avatars.has(element(other.shape))).toBe(false);
    });

    it("ask for nothing on a page that has none, however it is scrolled", () => {
      page.node("button", "btn", BTN);
      install_();
      page.fireWindow("scroll");
      page.fireWindow("wheel");
      page.fireWindow("keydown");
      expect(screen.requested).toBe(0);
    });

    it("are those that are on the screen, as an observer tells, and those that come to the page", () => {
      page.win.IntersectionObserver = FakeObserver;
      page.win.MutationObserver = FakeObserver;
      const seen = avatarOf("av-6");
      const hidden = avatarOf("av-7");
      install_();
      const watcher = FakeObserver.made.find((made) => made.watched.has(seen.shape)) as FakeObserver;
      const mutations = FakeObserver.made.find((made) => made.watched.has(page.doc.body)) as FakeObserver;
      expect([...watcher.watched]).toEqual([seen.shape, hidden.shape]);
      // None breathes before it is on the screen.
      expect(installed?.life.avatars.size).toBe(0);
      expect(screen.requested).toBe(0);
      watcher.tell([{ target: seen.shape, isIntersecting: true }, { target: hidden.shape, isIntersecting: false }] as never);
      expect([...(installed?.life.avatars ?? [])]).toEqual([seen.shape]);
      screen.run(AVATAR_ENTRANCE - 100);
      expect(Number(seen.shape.style.scale)).toBeGreaterThan(1);
      // One that goes out of the screen is clear at once.
      watcher.tell([{ target: seen.shape, isIntersecting: false }] as never);
      expect(seen.shape.style.scale).toBeUndefined();
      expect(installed?.life.avatars.size).toBe(0);
      // A page that is drawn later has its own.
      const row = page.node("div", "row");
      const later = avatarOf("av-8", row);
      mutations.tell([{ addedNodes: [row] }] as never);
      expect(watcher.watched.has(later.shape)).toBe(true);
    });

    it("stop at once where the tab is hidden, and plays nothing for less motion", () => {
      const { shape } = avatarOf("av-9");
      install_();
      screen.run(300);
      screen.hidden = true;
      screen.change();
      expect(screen.waiting).toBe(false);
      screen.hidden = false;
      screen.reduce = true;
      motion.reduced = true;
      screen.change();
      // With less motion it is drawn once, still: clear, and it asks for no frame after it.
      expect(shape.style.scale).toBeUndefined();
      expect(screen.waiting).toBe(false);
    });
  });

  describe("taking it away", () => {
    it("takes every listener and observer away, and asks for no frame", () => {
      page.win.MutationObserver = FakeObserver;
      page.win.IntersectionObserver = FakeObserver;
      const control = page.node("button", "btn", BTN);
      const { shape } = ((): { shape: FakeNode } => {
        const made = page.node("span", "avatar av-1", { left: 0, top: 0, width: 40, height: 40 });
        page.node("span", "", null, made);
        return { shape: made };
      })();
      const { uninstall, life } = install_();
      expect(page.doc.listeners.length).toBeGreaterThan(5);
      control.hover = true;
      page.fire("pointerover", pointer(control));
      screen.run(100);
      uninstall();
      expect(page.doc.listeners).toEqual([]);
      expect(page.win.listeners).toEqual([]);
      expect(FakeObserver.made.every((made) => made.disconnected)).toBe(true);
      expect(screen.watching).toBe(0);
      expect(screen.waiting).toBe(false);
      expect(life.scheduled).toBe(false);
      expect(shape.style.scale).toBeUndefined();
      // Nothing answers any more.
      page.fire("pointerdown", pointer(control));
      expect(control.children).toEqual([]);
    });
  });
});

describe("Life", () => {
  it("makes its loops as it is first touched: a page that nothing touches has none", () => {
    const life = new Life({ host: screen.host });
    expect(life.frames).toEqual({ controls: 0, avatars: 0 });
    expect(life.scheduled).toBe(false);
    expect(screen.watching).toBe(0);
    const control = page.node("button", "btn");
    life.touch(element(control), "key");
    expect(screen.watching).toBe(1);
    expect(life.scheduled).toBe(true);
    life.stop();
    expect(screen.watching).toBe(0);
    expect(life.scheduled).toBe(false);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// What the style sheet moves: the springs, as the sheet gives them, read at the same times

describe("what the style sheet moves", () => {
  const source = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
  const rules = cssRules(source);
  const of = (selector: string, media = "") => declarations(rules, selector, media);

  /** The curve of a spring of the sheet (`fast-spatial`): its steps, which `linear()` spreads evenly over the time of the spring, and a function that reads it at a fraction of that time. */
  function curve(name: string): (at: number) => number {
    const found = new RegExp(`--sp-${name}:linear\\(([^)]*)\\)`).exec(source);
    if (!found) throw new Error(`the sheet has no curve for ${name}`);
    const stops = found[1].split(",").map(Number);
    return (at) => {
      const place = Math.min(Math.max(at, 0), 1) * (stops.length - 1);
      const low = Math.floor(place);
      return low >= stops.length - 1 ? stops[stops.length - 1] : stops[low] + (stops[low + 1] - stops[low]) * (place - low);
    };
  }
  const timeOf = (name: string) => Number(new RegExp(`--sp-${name}-t:(\\d+)ms`).exec(source)?.[1]);

  /** What a property is `ms` after a transition on the spring `name` began, from `from` to `to`, as the browser draws it. */
  const transitionAt = (name: string, from: number, to: number, ms: number) => from + (to - from) * curve(name)(ms / timeOf(name));

  /** The value of a function in a declaration, for the first number in it (`scale(1.1667)`). */
  const numberIn = (value: string | undefined, fn: string) => Number(new RegExp(`${fn}\\((-?[\\d.]+)`).exec(value ?? "")?.[1]);

  it("has the springs of the toolkit, in the time that they take to settle", () => {
    expect(timeOf("fast-spatial")).toBe(Math.round(settleTime(SPRINGS.fastSpatial) * 1000));
    expect(timeOf("default-spatial")).toBe(Math.round(settleTime(SPRINGS.defaultSpatial) * 1000));
    expect(timeOf("fast-effects")).toBe(Math.round(settleTime(SPRINGS.fastEffects) * 1000));
    expect(timeOf("default-effects")).toBe(Math.round(settleTime(SPRINGS.defaultEffects) * 1000));
    // The curves, read as the browser reads them, are the springs: from rest at 0 to exactly 1, the spatial ones over it on the way.
    const spring: [string, Spring][] = [["fast-spatial", SPRINGS.fastSpatial], ["default-spatial", SPRINGS.defaultSpatial], ["fast-effects", SPRINGS.fastEffects], ["default-effects", SPRINGS.defaultEffects]];
    for (const [name, one] of spring) {
      expect(curve(name)(0), name).toBe(0);
      expect(curve(name)(1), name).toBe(1);
      for (const ms of TIMES) expect(curve(name)(ms / timeOf(name)), `${name} at ${ms}`).toBeCloseTo(position(one, ms / 1000), 1);
    }
    expect(Math.max(...[...Array(100)].map((_, i) => curve("fast-spatial")(i / 99)))).toBeGreaterThan(1.05);
    expect(Math.max(...[...Array(100)].map((_, i) => curve("fast-effects")(i / 99)))).toBeLessThanOrEqual(1);
  });

  describe("the chevron of a control that opens a menu", () => {
    it("is the one that points down, and turns over, on the fast spatial spring, while the menu is open", () => {
      expect(icon("keyboard-arrow-down").values[0]).toBe("ic chev");
      expect(icon("keyboard-arrow-down", "sm").values[0]).toBe("ic chev sm");
      expect(icon("settings").values[0]).toBe("ic");
      expect(of(".ic.chev").transition).toBe("transform var(--sp-fast-spatial-t) var(--sp-fast-spatial)");
      expect(of('[aria-haspopup="menu"][aria-expanded="true"] .ic.chev').transform).toBe("rotate(180deg)");
      // The angle at each time: it is at 0, turns past 180° (the spring gives), and is at 180° exactly in the end.
      const angles = TIMES.map((ms) => transitionAt("fast-spatial", 0, 180, ms));
      expect(angles[0]).toBe(0);
      expect(angles[1]).toBeGreaterThan(20);
      expect(angles[2]).toBeGreaterThan(100);
      expect(Math.max(...[...Array(80)].map((_, i) => transitionAt("fast-spatial", 0, 180, (i * timeOf("fast-spatial")) / 79)))).toBeGreaterThan(190);
      expect(transitionAt("fast-spatial", 0, 180, timeOf("fast-spatial"))).toBe(180);
      expect(angles[4]).toBeCloseTo(180, -1);
    });
  });

  describe("the switch", () => {
    const thumb = of(".switch::after");
    const stretch = of(".switch");

    it("has a thumb of 16, 24 and 28 high, and 36 wide while it is pressed, from one thumb of 24 that is scaled", () => {
      expect(thumb.width).toBe(`${SWITCH_THUMB_ON}px`);
      expect(thumb.height).toBe(`${SWITCH_THUMB_ON}px`);
      expect(thumb["border-radius"]).toBe(`${SWITCH_THUMB_ON / 2}px`);
      const off = numberIn(thumb.transform, "scale");
      const pressed = numberIn(of(".switch:active::after").transform, "scale");
      expect(off).toBe(Math.round((SWITCH_THUMB_OFF / SWITCH_THUMB_ON) * 1e4) / 1e4);
      expect(pressed).toBe(Math.round((SWITCH_THUMB_PRESSED / SWITCH_THUMB_ON) * 1e4) / 1e4);
      expect(thumb.transform).toBe("scale(.6667)");
      expect(of(".switch:active::after").transform).toBe("scale(1.1667)");
      expect(SWITCH_THUMB_ON * off).toBeCloseTo(SWITCH_THUMB_OFF, 2);
      expect(SWITCH_THUMB_ON * pressed).toBeCloseTo(SWITCH_THUMB_PRESSED, 2);
      // The box is longer while it is pressed, by the stretch before the scale: it is SWITCH_STRETCH longer than it is high once it is.
      expect(stretch["--st"]).toBe(`calc(${SWITCH_STRETCH}px * ${SWITCH_THUMB_ON} / ${SWITCH_THUMB_PRESSED})`);
      expect(of(".switch:active::after").width).toBe(`calc(${SWITCH_THUMB_ON}px + var(--st))`);
      const wide = (SWITCH_THUMB_ON + (SWITCH_STRETCH * SWITCH_THUMB_ON) / SWITCH_THUMB_PRESSED) * pressed;
      expect(wide).toBeCloseTo(SWITCH_THUMB_PRESSED + SWITCH_STRETCH, 2);
    });

    it("keeps the trailing edge of the thumb in its place, and stretches it toward the side that it goes to", () => {
      // Off: the box grows to the right from the origin at its start. On: it grows to the left, the origin moves with the end.
      expect(thumb["transform-origin"]).toBe("12px 50%");
      const on = of('.switch[aria-checked="true"]:active::after');
      expect(on.left).toBe("calc(2px - var(--st))");
      expect(on["transform-origin"]).toBe("calc(12px + var(--st)) 50%");
      expect(on.transform).toBe("translateX(20px) scale(1.1667)");
      expect(on.width).toBe(`calc(${SWITCH_THUMB_ON}px + var(--st))`);
      expect(of('.switch[aria-checked="true"]::after').transform).toBe("translateX(20px)");
    });

    it("moves on the fast spatial spring: the thumb scales and slides, the box stretches", () => {
      expect(thumb.transition).toContain("transform var(--sp-fast-spatial-t) var(--sp-fast-spatial)");
      expect(thumb.transition).toContain("width var(--sp-fast-spatial-t) var(--sp-fast-spatial)");
      const small = 16 / 24;
      const big = 28 / 24;
      // Pressed: the scale of the thumb at each time, past its size (the thumb gives) and at it in the end.
      const scales = TIMES.map((ms) => transitionAt("fast-spatial", small, big, ms));
      expect(scales[0]).toBeCloseTo(small, 9);
      for (let i = 1; i < scales.length; i++) expect(scales[i]).toBeGreaterThan(small);
      expect(Math.max(...[...Array(80)].map((_, i) => transitionAt("fast-spatial", small, big, (i * timeOf("fast-spatial")) / 79)))).toBeGreaterThan(big + 0.02);
      expect(transitionAt("fast-spatial", small, big, timeOf("fast-spatial"))).toBeCloseTo(big, 9);
      // Its height in pixels then: 16 at rest, 28 pressed.
      expect(SWITCH_THUMB_ON * scales[0]).toBeCloseTo(SWITCH_THUMB_OFF, 6);
      expect(SWITCH_THUMB_ON * transitionAt("fast-spatial", small, big, timeOf("fast-spatial"))).toBeCloseTo(SWITCH_THUMB_PRESSED, 6);
    });

    it("morphs the check as the thumb arrives: it fades in, grows from SWITCH_CHECK_FROM and turns in from SWITCH_CHECK_TURN degrees, with the thumb", () => {
      const check = of(".switch::before");
      // The sheet writes a number without the 0 before its point.
      const written = (value: number) => String(value).replace(/^(-?)0\./, "$1.");
      const from = `scale(${written(SWITCH_CHECK_FROM)}) rotate(${SWITCH_CHECK_TURN}deg)`;
      // Its opacity is the position of the thumb, which the browser holds to 1 where the spring goes past it.
      expect(check.transition).toBe("transform var(--sp-fast-spatial-t) var(--sp-fast-spatial),opacity var(--sp-fast-spatial-t) var(--sp-fast-spatial)");
      expect(check.opacity).toBe("0");
      expect(check.transform).toBe(`translateX(0) ${from}`);
      const on = of('.switch[aria-checked="true"]::before');
      expect(on.opacity).toBe("1");
      expect(on.transform).toBe("translateX(20px) scale(1) rotate(0deg)");
      // It travels with the thumb, and keeps to the middle of it while it is pressed (4 px toward the side that the thumb stretches to).
      expect(of('.switch[aria-checked="true"]:active::before').transform).toBe("translateX(16px) scale(1) rotate(0deg)");
      expect(of(".switch:active::before").transform).toBe(`translateX(4px) ${from}`);
      // As the spring has the thumb at a fraction of its way, the check is at that fraction of the way of its three.
      const at = (ms: number) => {
        const pos = transitionAt("fast-spatial", 0, 1, ms);
        return { opacity: Math.min(Math.max(pos, 0), 1), scale: SWITCH_CHECK_FROM + (1 - SWITCH_CHECK_FROM) * pos, turn: SWITCH_CHECK_TURN * (1 - pos) };
      };
      expect(at(0)).toEqual({ opacity: 0, scale: SWITCH_CHECK_FROM, turn: SWITCH_CHECK_TURN });
      const end = at(timeOf("fast-spatial"));
      expect([end.opacity, end.scale, Math.abs(end.turn)]).toEqual([1, 1, 0]);
      // Over the time: it fades in and is held to 1 where the spring goes past it (the spring is back within 2 % of it), and it grows
      // and turns past its end (the spring gives) and comes back.
      const seen = [...Array(80)].map((_, i) => at((i * timeOf("fast-spatial")) / 79));
      expect(Math.max(...seen.map((one) => one.opacity))).toBe(1);
      expect(Math.min(...seen.slice(30).map((one) => one.opacity))).toBeGreaterThan(0.98);
      expect(Math.max(...seen.map((one) => one.scale))).toBeGreaterThan(1.03);
      expect(Math.max(...seen.map((one) => one.turn))).toBeGreaterThan(5);
      for (const ms of TIMES.slice(1)) expect(at(ms).opacity, `opacity at ${ms}`).toBeGreaterThan(0.2);
    });

    it("keeps what a person who forces the colours reads: the track and the thumb in the colours of the system", () => {
      const forced = (selector: string) => of(selector, "@media (forced-colors:active)");
      expect(forced(".switch::after,.switch:hover::after".split(",")[0]).background).toBe("ButtonText");
      expect(forced('.switch[aria-checked="true"]').background).toBe("Highlight");
    });
  });

  describe("the ring of the keyboard", () => {
    /** A curve of the sheet written as linear(): its stops, with a place of their own (`1 24%`) or spread evenly between those that have one, read at a fraction of the time. */
    function readCurve(text: string): (at: number) => number {
      const inside = /^linear\((.*)\)$/.exec(text.trim())?.[1];
      if (inside === undefined) throw new Error(`not a linear(): ${text}`);
      const stops = inside.split(",").map((one) => {
        const [value, place] = one.trim().split(/\s+/);
        return { value: Number(value), place: place === undefined ? Number.NaN : Number(place.replace("%", "")) / 100 };
      });
      if (Number.isNaN(stops[0].place)) stops[0].place = 0;
      if (Number.isNaN(last(stops).place)) last(stops).place = 1;
      for (let i = 1; i < stops.length; i++) {
        if (!Number.isNaN(stops[i].place)) continue;
        let j = i;
        while (Number.isNaN(stops[j].place)) j++;
        for (let k = i; k < j; k++) stops[k].place = stops[i - 1].place + ((stops[j].place - stops[i - 1].place) * (k - i + 1)) / (j - i + 1);
        i = j;
      }
      return (at) => {
        const next = stops.findIndex((stop) => stop.place >= at);
        if (next <= 0) return next === 0 ? stops[0].value : last(stops).value;
        const [a, b] = [stops[next - 1], stops[next]];
        return b.place === a.place ? b.value : a.value + ((b.value - a.value) * (at - a.place)) / (b.place - a.place);
      };
    }
    const SUPPORTS = "@supports (transition-timing-function:linear(0,1))";

    it("grows out of the control, from no width at no distance to FOCUS_RING_WIDTH at FOCUS_RING_OFFSET, on the rise of the default spatial spring, as the ring of the desktop does", () => {
      const resting = of("button");
      expect(resting.outline).toBe("0 solid transparent");
      expect(resting["outline-offset"]).toBe("0");
      const ring = of("button:focus-visible");
      expect(ring["outline-width"]).toBe(`${FOCUS_RING_WIDTH}px`);
      expect(ring["outline-offset"]).toBe(`${FOCUS_RING_OFFSET}px`);
      expect(ring["outline-color"]).toBe("var(--m3-primary)");
      // The width and the distance go over the time of the default spatial spring, on its rise (below), and the colour over the same time on its own
      // curve (below); a browser without linear() has the curve of the default effects spring, which does not overshoot.
      expect(of("html")["--ring"]).toBe(
        "outline-width var(--sp-default-spatial-t) var(--ring-rise),outline-offset var(--sp-default-spatial-t) var(--ring-rise),outline-color var(--sp-default-spatial-t) var(--ring-show)",
      );
      expect(of("html")["--ring-rise"]).toBe("var(--sp-default-effects)");
      expect(of("html")["--ring-show"]).toBe("var(--sp-default-effects)");
      expect(resting.transition).toBe("var(--ring)");
      // Each control that has transitions of its own ends them with the ring.
      for (const selector of [".iconbtn", ".btn", ".seg button", ".list .item", ".chip", ".connected button", ".switch"]) {
        expect(of(selector).transition, selector).toMatch(/,var\(--ring\)$/);
      }
    });

    it("rises as the default spatial spring does, and stops where it first reaches its target, 214 ms in: the same spring without its give, as the desktop draws it", () => {
      const rise = readCurve(of("html", SUPPORTS)["--ring-rise"]);
      const settle = timeOf("default-spatial") / 1000;
      expect(settle).toBeCloseTo(settleTime(SPRINGS.defaultSpatial), 2);
      // Until it arrives it is the curve of the spring, within the 0.006 that the sheet allows of every curve that it has.
      const arrives = (() => {
        let t = 0;
        while (position(SPRINGS.defaultSpatial, t / 1000) < 1) t += 0.01;
        return t / 1000;
      })();
      expect(arrives).toBeCloseTo(0.2136, 3);
      const worst = Math.max(...[...Array(200)].map((_, i) => Math.abs(rise((i * arrives) / 199 / settle) - position(SPRINGS.defaultSpatial, (i * arrives) / 199))));
      expect(worst).toBeLessThan(0.006);
      // It is 1 from then on: no give, no dip below it (kit: grown = min(DefaultSpatial.Position(t), 1)), where the spring itself goes 1.5 % past it.
      expect(rise(arrives / settle)).toBeGreaterThan(0.999);
      expect(rise(0.4386)).toBe(1);
      expect(arrives / settle).toBeCloseTo(0.4386, 3);
      expect(Math.max(...[...Array(488)].map((_, ms) => position(SPRINGS.defaultSpatial, ms / 1000)))).toBeGreaterThan(1.015);
      const along = [...Array(488)].map((_, ms) => rise(ms / 487));
      expect(along[0]).toBe(0);
      expect(Math.max(...along)).toBe(1);
      expect(nondecreasing(along)).toBe(true);
      expect(last(along)).toBe(1);
      // The browser draws the width and the distance in whole pixels (Chrome: what is more than 0 and less than 1 is 1, the rest is rounded
      // down, as it was measured), so what the person sees is each of them at each millisecond: a ring of 1 px from the first frame, which
      // is 2 px by 110 ms and 3 px by 220 ms, at a distance of 1 px that is 2 px by 220 ms, and stays.
      const snapped = (value: number) => (value > 1e-9 && value < 1 ? 1 : Math.floor(value + 1e-9));
      const drawn = (curveAt: (ms: number) => number, target: number) => [...Array(488)].map((_, ms) => snapped(target * curveAt(ms)));
      const width = drawn((ms) => rise(ms / 487), FOCUS_RING_WIDTH);
      const distance = drawn((ms) => rise(ms / 487), FOCUS_RING_OFFSET);
      for (const [pixels, target] of [[width, FOCUS_RING_WIDTH], [distance, FOCUS_RING_OFFSET]] as const) {
        expect(nondecreasing(pixels)).toBe(true);
        expect([...new Set(pixels)]).toEqual([...Array(target + 1).keys()]);
        expect(pixels[0]).toBe(0);
        expect(pixels[30]).toBeGreaterThanOrEqual(1);
        expect(pixels[220]).toBe(target);
        expect(last(pixels)).toBe(target);
      }
      expect(width[110]).toBe(2);
      expect(width[200]).toBe(2);
    });

    it("shows as it grows: its colour is the rise at 1.6 times, whole by 95 ms, as the desktop draws it", () => {
      const show = readCurve(of("html", SUPPORTS)["--ring-show"]);
      const grown = (ms: number) => Math.min(position(SPRINGS.defaultSpatial, ms / 1000), 1);
      const alpha = (ms: number) => Math.min(1.6 * grown(ms), 1);
      const along = [...Array(488)].map((_, ms) => show(ms / 487));
      expect(Math.max(...along.map((value, ms) => Math.abs(value - alpha(ms))))).toBeLessThan(0.006);
      expect(along[0]).toBe(0);
      expect(nondecreasing(along)).toBe(true);
      expect(last(along)).toBe(1);
      // It has none of its colour at the start, 7 % of it a frame later, 42 % of it at 48 ms, and all of it once the ring has grown by 0.625: 95 ms.
      expect(along[16]).toBeGreaterThan(0.03);
      expect(along[16]).toBeLessThan(0.15);
      expect(along[48]).toBeGreaterThan(0.3);
      expect(along[48]).toBeLessThan(0.6);
      expect(along[94]).toBeLessThan(1);
      expect(along[96]).toBe(1);
      expect(show(0.1943)).toBe(1);
    });

    it("is the outline of a field where the field has one, and comes back as a ring where the colours are forced", () => {
      expect(of("input:focus-visible")["outline-width"]).toBe("0");
      expect(of("input:focus-visible", "@media (forced-colors:active)")["outline-width"]).toBe(`${FOCUS_RING_WIDTH}px`);
      expect(of("input:focus-visible", "@media (forced-colors:active)")["outline-offset"]).toBe(`${FOCUS_RING_OFFSET}px`);
      expect(of("input:focus-visible", "@media (forced-colors:active)")["outline-color"]).toBe("Highlight");
      // A field has no colour of a ring to change, so that none runs for nothing: the transition of the colour is the buttons'.
      expect(of("input:focus-visible")["outline-color"]).toBeUndefined();
      expect(of("select:focus-visible")["outline-color"]).toBeUndefined();
      expect(of("button:focus-visible")["outline-color"]).toBe("var(--m3-primary)");
    });

    it("is as wide inside a row and inside the dock, which a ring around them would be cut off from, and 2 px inside the entry of a menu where the colours are forced", () => {
      for (const selector of ['.list .item[tabindex="-1"]:focus-visible', ".list .item .rowopen:focus-visible::after", ".dockopen:focus-visible::after"]) {
        expect(of(selector).outline, selector).toBe(`${FOCUS_RING_WIDTH}px solid var(--m3-primary)`);
        expect(of(selector)["outline-offset"], selector).toBe(`-${FOCUS_RING_WIDTH}px`);
      }
      // The menu cuts off what is outside its entries, and the ring of an entry that has the focus is inside it.
      expect(of(".menu button:focus-visible", "@media (forced-colors:active)")["outline-offset"]).toBe("-2px");
      expect(of(".menu button:focus-visible", "@media (forced-colors:active)")["outline-width"]).toBe("2px");
    });
  });

  describe("a text field", () => {
    it("draws its outline from 1 px to 2 px, in the colour of the primary, the width on the fast spatial spring and the colour on the fast effects spring", () => {
      const field = of("input");
      expect(field.border).toBe("1px solid var(--m3-outline)");
      const focused = of("input:focus");
      expect(focused["border-color"]).toBe("var(--m3-primary)");
      // The 1 px of the border and 1 px that grows inside it: 2 px, with nothing around it moved.
      expect(focused["box-shadow"]).toBe("inset 0 0 0 1px var(--m3-primary)");
      expect(field["box-shadow"]).toBe("inset 0 0 0 0 var(--m3-primary)");
      expect(field.transition).toContain("border-color var(--sp-fast-effects-t) var(--sp-fast-effects)");
      expect(field.transition).toContain("box-shadow var(--sp-fast-spatial-t) var(--sp-fast-spatial)");
      // The width at each time: 1 px, then past 2 (the spring gives), and 2 px in the end; the colour does not overshoot.
      const widths = TIMES.map((ms) => 1 + transitionAt("fast-spatial", 0, 1, ms));
      expect(widths[0]).toBe(1);
      expect(Math.max(...widths)).toBeGreaterThan(1.9);
      expect(1 + transitionAt("fast-spatial", 0, 1, timeOf("fast-spatial"))).toBe(2);
      // It is at most OUTLINE_OVERSHOOT of its width as it arrives (the desktop's bound): the spring that draws it goes 9 % past its end.
      const widest = Math.max(...[...Array(200)].map((_, i) => 1 + transitionAt("fast-spatial", 0, 1, (i * timeOf("fast-spatial")) / 199)));
      expect(widest).toBeGreaterThan(2);
      expect(widest / 2).toBeLessThanOrEqual(OUTLINE_OVERSHOOT);
      const colour = TIMES.map((ms) => transitionAt("fast-effects", 0, 1, ms));
      expect(nondecreasing(colour)).toBe(true);
      expect(Math.max(...colour)).toBeLessThanOrEqual(1);
    });

    it("floats its label: at its place above the field, or lying in it at the size of the text that is typed while the field is empty and has no focus", () => {
      expect(of(".field label").transition).toBe("transform var(--sp-fast-spatial-t) var(--sp-fast-spatial),color var(--sp-fast-effects-t) var(--sp-fast-effects)");
      expect(of(".field label")["transform-origin"]).toBe("left top");
      const resting = rules.find((rule) => rule.selectors.some((selector) => selector.includes(":placeholder-shown:not(:focus))")) && rule.declarations.some(([name]) => name === "transform"));
      const transform = resting?.declarations.find(([name]) => name === "transform")?.[1] ?? "";
      // Two sizes, scaled by the transform: 14 px that is typed in the field, and 12 px of the label above it (7 over 6).
      expect(numberIn(transform.slice(transform.indexOf("scale")), "scale")).toBe(Math.round((14 / 12) * 1e4) / 1e4);
      expect(of(".field label")["font-size"]).toBe(".75rem");
      // Its way at each time: from lying in the field to above it, on the spring, so past its place and back.
      const up = TIMES.map((ms) => transitionAt("fast-spatial", 0, 1, ms));
      expect(up[0]).toBe(0);
      expect(up[2]).toBeGreaterThan(0.9);
      expect(transitionAt("fast-spatial", 0, 1, timeOf("fast-spatial"))).toBe(1);
      // The placeholder under it shows once it has gone up: after a third of the spring, and fades on the effects spring.
      expect(of(".field>input::placeholder").transition).toBe("opacity var(--sp-fast-effects-t) var(--sp-fast-effects)");
      expect(of(".field>input::placeholder")["transition-delay"]).toBe("calc(var(--sp-fast-spatial-t) / 3)");
    });
  });

  describe("a ripple and a button", () => {
    it("is clipped to the shape of its control, takes the colour of its content, and takes no input", () => {
      const shell = of(".ripple");
      expect(shell).toMatchObject({ position: "absolute", inset: "0", "border-radius": "inherit", overflow: "hidden", "pointer-events": "none" });
      expect(of(".ripple>span")).toMatchObject({ "border-radius": "50%", background: "currentColor", transform: "scale(0)" });
      // The controls that it spreads on lay it out in themselves.
      const hosts = rules.find((rule) => rule.selectors.includes(".btn") && rule.declarations.some(([name, value]) => name === "position" && value === "relative" && rule.selectors.length > 3));
      expect(hosts?.selectors).toEqual(expect.arrayContaining([".btn", ".chip", ".seg button", ".connected button", ".menu button", ".list button.item", ".list a.item", ".paletteitem"]));
      expect(of(".iconbtn").position).toBe("relative");
    });

    it("reshapes on a press and a release, on the fast spatial spring, whatever its kind", () => {
      for (const selector of [".btn", ".iconbtn", ".chip", ".seg button", ".connected button"]) {
        expect(of(selector).transition, selector).toContain("border-radius var(--sp-fast-spatial-t) var(--sp-fast-spatial)");
      }
      expect(of(".btn.tonal")["border-radius"]).toBe("20px");
      expect(of(".btn.tonal:active")["border-radius"]).toBe("8px");
      // A pill of 20 px goes to the corner of 8 px that a press asks for: the radius at each time, past 8 (the spring gives), and 8 in the end.
      const radius = TIMES.map((ms) => transitionAt("fast-spatial", 20, 8, ms));
      expect(radius[0]).toBe(20);
      expect(Math.min(...[...Array(80)].map((_, i) => transitionAt("fast-spatial", 20, 8, (i * timeOf("fast-spatial")) / 79)))).toBeLessThan(7.5);
      expect(transitionAt("fast-spatial", 20, 8, timeOf("fast-spatial"))).toBe(8);
    });
  });

  describe("the light under the pointer", () => {
    const glow = of(".glow");
    /** The controls that it is made in: those that ripple, and the pill that a destination ripples on. */
    const HOSTS = [".btn", ".iconbtn", ".chip", ".seg button", ".connected button", ".menu button", ".list button.item", ".list a.item", ".list .item:has(>.rowopen)", ".paletteitem", ".dest .pill"];

    it("is a soft round spot of the colour of the content that reaches GLOW_RADIUS from the point that the script gives, from its alpha there to nothing", () => {
      // The numbers of the gradient are those that surfaces.ts exports, in the order that the sheet writes them: the radius, the point, the colour.
      expect(glow.background).toBe(`radial-gradient(circle ${GLOW_RADIUS}px at var(--lx,50%) var(--ly,50%),currentColor,transparent)`);
      expect(GLOW_RADIUS).toBe(120);
      // Its alpha at the pointer is its opacity, which the script gives it: the colour is whole, and is nothing at the radius.
      expect(glow.opacity).toBe("0");
    });

    it("is clipped to the shape of its control, takes no input, and lays no room out", () => {
      expect(glow).toMatchObject({ position: "absolute", inset: "0", "border-radius": "inherit", overflow: "hidden", "pointer-events": "none" });
      for (const name of ["width", "height", "display", "margin", "padding", "z-index", "transform", "filter"]) expect(glow[name], name).toBeUndefined();
    });

    it("is played by the script, which fades its opacity on the spring of the state layer: the sheet has no transition or animation of it", () => {
      expect(glow.transition).toBeUndefined();
      expect(glow.animation).toBeUndefined();
      expect(glow["will-change"]).toBeUndefined();
    });

    it("is left out where the colours are forced", () => {
      expect(of(".glow", "@media (forced-colors:active)").display).toBe("none");
    });

    it("lies in controls that lay it out in themselves, and goes with a state layer of 8 % under the pointer, which is where its alpha comes from", () => {
      for (const host of HOSTS) expect(of(host).position, host).toBe("relative");
      for (const host of [".btn", ".iconbtn", ".chip", ".seg button", ".connected button", ".menu button"]) {
        expect(of(`${host}:hover`).background, host).toContain(" 8%,");
      }
      // And so it is at the pointer 1.2 times that, 0.096.
      expect(glowAlpha(0.08)).toBeCloseTo(0.096, 9);
    });
  });

  describe("dialogs, menus and snack bars", () => {
    it("have no animation of their own in the style sheet: the script plays them, and what it plays stands on the backdrop that is the scrim's own layer", () => {
      expect(of(".scrim::before")).toMatchObject({ position: "absolute", inset: "0", "z-index": "-1" });
      expect(of(".scrim::before").background).toMatch(/^rgba\(0,0,0,/);
      for (const selector of [".scrim", ".scrim.open", ".dialog", ".dialog.sheet", ".menu", ".snack", ".menu button"]) {
        expect(of(selector).animation, selector).toBeUndefined();
      }
      // The palette keeps what it had, with the backdrop that fades by itself.
      expect(of(".scrim.palettescrim.open::before").animation).toBe("fadeIn var(--sp-default-effects-t) var(--sp-default-effects)");
      expect(of(".scrim.palettescrim.open.leaving::before").animation).toBe("none");
      // What leaves takes no input.
      expect(of(".leaving")["pointer-events"]).toBe("none!important");
    });

    it("cast the shadows of the scale of elevation, and have a faint rim of light where the surface is lit", () => {
      const level = (n: number) => `0 ${n}px ${2 * n}px rgba(0,0,0,.3),0 ${n / 2}px ${n}px rgba(0,0,0,.15)`.replace(/ 0\.5px/g, " .5px");
      const root = of("html");
      expect([root["--elev-1"], root["--elev-2"], root["--elev-3"]]).toEqual([level(1), level(2), level(3)].map((value) => value.replace("0 0.5px", "0 .5px")));
      expect(of(".dialog")["box-shadow"]).toBe("var(--elev-3),inset 0 1px 0 var(--rim)");
      expect(of(".palette")["box-shadow"]).toBe("var(--elev-3),inset 0 1px 0 var(--rim)");
      expect(of(".menu")["box-shadow"]).toBe("var(--elev-2),inset 0 1px 0 var(--rim)");
      expect(of(".snack")["box-shadow"]).toBe("var(--elev-3),inset 0 1px 0 var(--rim-inverse)");
      // The rim is light on a light surface and faint on a dark one; the snack is the inverse surface of its theme, so it is the other way.
      expect(root["--rim"]).toBe("rgba(255,255,255,.55)");
      expect(of("html[data-theme=dark]")["--rim"]).toBe("rgba(255,255,255,.1)");
      expect(root["--rim-inverse"]).toBe("rgba(255,255,255,.12)");
      expect(of("html[data-theme=dark]")["--rim-inverse"]).toBe("transparent");
    });
  });

  it("has no duration or curve of its own in any transition or animation that does not go on for ever", () => {
    const timed = /(?:transition|animation):[^;}]*/g;
    const literal = /(?:^|[\s,])\d*\.?\d+m?s\b/;
    let checked = 0;
    for (const declaration of source.replace(/\/\*[\s\S]*?\*\//g, "").match(timed) ?? []) {
      if (declaration.includes("infinite")) continue;
      checked++;
      expect(declaration).not.toMatch(literal);
      expect(declaration).not.toContain("cubic-bezier");
    }
    expect(checked).toBeGreaterThan(50);
  });

  it("runs nothing at rest: what goes on for ever is the loader and the wavy progress, and nothing that these surfaces added", () => {
    const forever = rules.flatMap((rule) => rule.declarations.filter(([name, value]) => name === "animation" && value.includes("infinite")).map(() => rule.selectors.join(",")));
    expect(forever.sort()).toEqual([".loader", ".loader .blob", ".spin", ".wavy.ind .fill"].sort());
  });

  describe("an indicator that comes", () => {
    it("has the shape of a loading indicator grow from LOADING_ENTRANCE of its size on the default spatial spring, as it goes on turning and morphing", () => {
      // The two animations of the shape: the one that goes on for ever (which the rest of the sheet leaves alone), and the entrance.
      expect(of(".loader .blob").animation).toBe("morph 650ms ease-in-out infinite alternate,loaderIn var(--sp-default-spatial-t) var(--sp-default-spatial)");
      expect(of(".loader").animation).toBe("spin 4666ms linear infinite");
      const from = /@keyframes loaderIn\{from\{scale:([^}]*)\}\}/.exec(source)?.[1];
      expect(Number(from)).toBe(LOADING_ENTRANCE);
      // Its size at each time: from 0.4, quickly on its way, a little past its size (the spring gives), and its size at the end.
      const size = (ms: number) => transitionAt("default-spatial", LOADING_ENTRANCE, 1, ms);
      expect(size(0)).toBe(LOADING_ENTRANCE);
      expect(size(50)).toBeGreaterThan(0.5);
      expect(size(100)).toBeGreaterThan(0.7);
      expect(size(100)).toBeLessThan(0.9);
      expect(Math.max(...[...Array(80)].map((_, i) => size((i * timeOf("default-spatial")) / 79)))).toBeGreaterThan(1.005);
      expect(Math.max(...[...Array(80)].map((_, i) => size((i * timeOf("default-spatial")) / 79)))).toBeLessThan(1.05);
      expect(size(timeOf("default-spatial"))).toBe(1);
      // It is the size and not the turn that grows: the shape is scaled by the property `scale`, which the animation of the turn (it moves
      // `transform`, on the element around the shape) does not touch.
      expect(/@keyframes spin\{to\{([^}]*)\}\}/.exec(source)?.[1]).toBe("transform:rotate(360deg)");
    });

    it("has the waves of a progress bar swell from flat on the default effects spring, and end in the wave that the markup draws", () => {
      expect(of(".wavy .fill path").animation).toBe("swell var(--sp-default-effects-t) var(--sp-default-effects)");
      const found = /@keyframes swell\{from\{d:path\("([^"]*)"\)\}to\{d:path\("([^"]*)"\)\}\}/.exec(source);
      expect(found).not.toBeNull();
      const [, flat, waved] = found as RegExpExecArray;
      const markup = readFileSync(new URL("./ui.ts", import.meta.url), "utf8");
      // Where the animation is over the path is the one of the markup, so that nothing jumps.
      expect(/<path d="([^"]*)"/.exec(markup)?.[1]).toBe(waved);
      // It begins in the same commands, which the browser can go between, with every point on the line that the wave runs along.
      const commands = (path: string) => path.replace(/[-\d.\s]+/g, " ").trim();
      const numbers = (path: string) => (path.match(/-?\d+(?:\.\d+)?/g) ?? []).map(Number);
      expect(commands(flat)).toBe(commands(waved));
      expect(numbers(flat).filter((_, i) => i % 2 === 1).every((y) => y === 4)).toBe(true);
      expect(numbers(flat).filter((_, i) => i % 2 === 0)).toEqual(numbers(waved).filter((_, i) => i % 2 === 0));
      expect(numbers(waved).filter((_, i) => i % 2 === 1).some((y) => y !== 4)).toBe(true);
      // The amplitude at each time: from nothing to its size, on a spring that does not go past it, and quickly (most of it by 100 ms).
      const swell = (ms: number) => transitionAt("default-effects", 0, 1, ms);
      expect(swell(0)).toBe(0);
      expect(nondecreasing(TIMES.map(swell))).toBe(true);
      expect(swell(100)).toBeGreaterThan(0.85);
      expect(Math.max(...[...Array(80)].map((_, i) => swell((i * timeOf("default-effects")) / 79)))).toBeLessThanOrEqual(1);
      expect(swell(timeOf("default-effects"))).toBe(1);
    });
  });

  it("stands still, in the shape that it starts from, what goes on for ever, for a person who asks for less motion: no frame of the screen is its own", () => {
    const standing = ":is(.loader,.loader .blob,.wavy.ind .fill,.wavy .fill path,.spin)";
    // In a duration of .01 ms it would turn at each frame, and an animation that is running keeps the page awake.
    expect(of(`:root:not([data-motion-pref=full]) ${standing}`, "@media (prefers-reduced-motion:reduce)").animation).toBe("none");
    expect(of(`:root[data-motion-pref=reduced] ${standing}`).animation).toBe("none");
    // So that what stands is not a square that pops where the blob was: it is the shape that the animation begins with.
    const start = /@keyframes morph\{from\{border-radius:([^}]*)\}/.exec(source)?.[1];
    expect(start).toBeDefined();
    expect(of(":root[data-motion-pref=reduced] .loader .blob")["border-radius"]).toBe(start);
    expect(of(":root:not([data-motion-pref=full]) .loader .blob", "@media (prefers-reduced-motion:reduce)")["border-radius"]).toBe(start);
  });
});
