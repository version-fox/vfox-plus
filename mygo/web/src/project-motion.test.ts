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

// The motion of the projects (project-motion.ts), held to the numbers of the desktop and the phone (mygo/ui/pages/living_test.go,
// mygo/ui/projects_motion_test.go, mygo/phone/screens/projects_motion_test.go). The page has no browser here: elements are the little
// that the code reads and writes, whose `animate` keeps what it was asked to play, and the clock is a screen whose frames the test
// draws one after the other, 16 ms apart.

import type { Directive, ElementPart, PartInfo } from "lit-html/directive.js";
import { PartType } from "lit-html/directive.js";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ENTRANCE_BURST, WEB_TAIL, type AwakeHost } from "./awake";
import { count, LIFT_RISE, settleTime, STAGGER_MAX, STAGGER_RISE, STAGGER_STEP } from "./motion";
import {
  DROP_EXPIRY,
  DROP_RISE,
  DROP_SCALE,
  dropFrom,
  dropRow,
  forgetDrop,
  installProjects,
  rolled,
  SHAKE_KICKS,
  SHAKE_REACH,
  SHAKE_STEP,
  SHAKE_TURN,
  shake,
  shakeAt,
  shakeDuration,
  takeDrop,
  TILE_LEAN_SCALE,
  TILE_PRESS_SCALE,
  TILE_PRESS_TURN,
  type Installed,
} from "./project-motion";
import { SPRINGS } from "./spring";
import { AVATAR_ENTRANCE } from "./surfaces";

// ---------------------------------------------------------------------------------------------------------------------
// What the tests read: a page of elements that keep the animations that they were asked to play, and a screen of frames.

class FakeAnimation {
  /** Settles as the animation ends (`end`), or is cancelled (`cancel`), as the `finished` of an animation does. */
  readonly finished: Promise<FakeAnimation>;
  private settle!: { end: () => void; cancel: () => void };

  constructor(
    readonly node: FakeNode,
    readonly keyframes: Keyframe[],
    readonly options: KeyframeAnimationOptions,
  ) {
    this.finished = new Promise((resolve, reject) => {
      this.settle = { end: () => resolve(this), cancel: () => reject(new Error("The animation was cancelled.")) };
    });
    // Nothing waits for the end of most of them.
    this.finished.catch(() => undefined);
  }

  end(): void {
    this.settle.end();
  }

  cancel(): void {
    this.settle.cancel();
  }
}

class FakeStyle {
  scale = "";
  rotate = "";
  translate = "";
  [name: string]: unknown;

  removeProperty(name: string): string {
    this[name] = "";
    return "";
  }
}

const compound = (node: FakeNode, text: string): boolean => {
  let any = false;
  for (const [, id, name, attribute, state] of text.trim().matchAll(/#([\w-]+)|\.([\w-]+)|\[([\w-]+)\]|:([\w-]+)/g)) {
    any = true;
    if (id !== undefined && node.id !== id) return false;
    if (name !== undefined && !node.classes.has(name)) return false;
    if (attribute !== undefined && !node.attributes.has(attribute)) return false;
    if (state === "hover" && !node.hover) return false;
    if (state === "focus-visible" && !node.focusVisible) return false;
  }
  return any;
};

class FakeNode {
  readonly nodeType = 1;
  readonly style = new FakeStyle();
  readonly classes = new Set<string>();
  readonly attributes = new Map<string, string>();
  readonly classList = {
    contains: (name: string) => this.classes.has(name),
    add: (...names: string[]) => names.forEach((name) => this.classes.add(name)),
    remove: (...names: string[]) => names.forEach((name) => this.classes.delete(name)),
  };
  children: FakeNode[] = [];
  parent: FakeNode | undefined;
  id = "";
  text = "";
  hover = false;
  focusVisible = false;
  box = { left: 0, top: 0, width: 0, height: 0 };
  animations: FakeAnimation[] = [];

  constructor(
    readonly ownerDocument: FakeDocument,
    readonly tag = "div",
  ) {}

  get animate(): ((keyframes: Keyframe[], options: KeyframeAnimationOptions) => FakeAnimation) | undefined {
    return this.ownerDocument.animates
      ? (keyframes, options) => {
          const animation = new FakeAnimation(this, keyframes, options);
          this.animations.push(animation);
          return animation;
        }
      : undefined;
  }

  get className(): string {
    return [...this.classes].join(" ");
  }

  set className(value: string) {
    this.classes.clear();
    for (const name of value.split(/\s+/).filter(Boolean)) this.classes.add(name);
  }

  get dataset(): Record<string, string> {
    const found: Record<string, string> = {};
    for (const [name, value] of this.attributes) {
      if (name.startsWith("data-")) found[name.slice(5).replace(/-(\w)/g, (_, letter: string) => letter.toUpperCase())] = value;
    }
    return found;
  }

  get textContent(): string {
    return this.children.length > 0 ? this.children.map((child) => child.textContent).join("") : this.text;
  }

  set textContent(value: string) {
    for (const child of this.children) child.parent = undefined;
    this.children = [];
    this.text = value;
  }

  get parentElement(): FakeNode | null {
    return this.parent ?? null;
  }

  get parentNode(): FakeNode | null {
    return this.parent ?? null;
  }

  get isConnected(): boolean {
    let top: FakeNode = this;
    while (top.parent) top = top.parent;
    return top === this.ownerDocument.body;
  }

  append(...nodes: FakeNode[]): void {
    for (const node of nodes) {
      node.remove();
      node.parent = this;
      this.children.push(node);
    }
  }

  insertBefore(node: FakeNode, reference: FakeNode | null): FakeNode {
    node.remove();
    node.parent = this;
    const at = reference ? this.children.indexOf(reference) : -1;
    if (at < 0) this.children.push(node);
    else this.children.splice(at, 0, node);
    return node;
  }

  cloneNode(deep = false): FakeNode {
    const copy = new FakeNode(this.ownerDocument, this.tag);
    copy.className = this.className;
    for (const [name, value] of this.attributes) copy.attributes.set(name, value);
    copy.id = this.id;
    copy.text = this.text;
    copy.box = { ...this.box };
    if (deep) for (const child of this.children) copy.append(child.cloneNode(true));
    return copy;
  }

  prepend(...nodes: FakeNode[]): void {
    for (const node of [...nodes].reverse()) {
      node.remove();
      node.parent = this;
      this.children.unshift(node);
    }
  }

  remove(): void {
    if (this.parent) this.parent.children = this.parent.children.filter((child) => child !== this);
    this.parent = undefined;
  }

  setAttribute(name: string, value: string): void {
    this.attributes.set(name, value);
  }

  hasAttribute(name: string): boolean {
    return this.attributes.has(name);
  }

  contains(other: FakeNode | null): boolean {
    for (let node = other; node; node = node.parent ?? null) if (node === this) return true;
    return false;
  }

  matches(selector: string): boolean {
    return selector.split(",").some((one) => compound(this, one));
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

class FakeMutations extends FakeObserver {
  static override made: FakeMutations[] = [];
  constructor(tell: (records: never) => void) {
    super(tell);
    FakeMutations.made.push(this);
  }
}

class FakeIntersections extends FakeObserver {
  static override made: FakeIntersections[] = [];
  constructor(tell: (records: never) => void) {
    super(tell);
    FakeIntersections.made.push(this);
  }
}

class FakeWindow extends FakeTarget {
  MutationObserver?: typeof FakeMutations = FakeMutations;
  IntersectionObserver?: typeof FakeIntersections;
}

class FakeDocument extends FakeTarget {
  readonly defaultView = new FakeWindow();
  readyState = "complete";
  animates = true;
  readonly body = new FakeNode(this, "body");
  readonly documentElement = new FakeNode(this, "html");

  createElement(tag: string): FakeNode {
    return new FakeNode(this, tag);
  }
}

/** The screen: the frames that the page asks for, which the test draws 16 ms apart, and the page, which is shown or hidden. */
class Screen {
  time = 1000;
  hidden = false;
  blurred = false;
  reduce = false;
  requested = 0;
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
    cancelFrame: (id) => void this.pending.delete(id),
    away: () => this.hidden || this.blurred,
    reduced: () => this.reduce,
    watch: (changed) => {
      this.watchers.push(changed);
      return () => void (this.watchers = this.watchers.filter((watcher) => watcher !== changed));
    },
  };

  /** Whether a frame is waiting for the screen. */
  get waiting(): boolean {
    return this.pending.size > 0;
  }

  /** The page was hidden or shown, or the window lost the focus or got it back. */
  change(): void {
    for (const watcher of [...this.watchers]) watcher();
  }

  /** Lets `ms` milliseconds pass, a frame of 16 ms at a time, and draws the frames that are asked for. Gives how many were drawn. */
  advance(ms: number): number {
    let drawn = 0;
    const end = this.time + ms;
    while (this.time < end) {
      this.time = Math.min(this.time + 16, end);
      const callbacks = [...this.pending.values()];
      this.pending.clear();
      for (const callback of callbacks) {
        callback(this.time);
        drawn++;
      }
    }
    return drawn;
  }

  /** How long it takes the page to rest, in milliseconds, or null where it is still asking for frames after `limit`. */
  restsIn(limit = 30_000): number | null {
    const from = this.time;
    while (this.time - from < limit) {
      if (!this.waiting) return this.time - from;
      this.advance(16);
    }
    return this.waiting ? null : this.time - from;
  }
}

// ---------------------------------------------------------------------------------------------------------------------
// The page: rows with tiles, in lists, as the page of the projects draws them.

const asElement = (node: FakeNode | null) => node as unknown as HTMLElement;

class Page {
  readonly doc = new FakeDocument();
  readonly win = this.doc.defaultView;
  readonly screen = new Screen();
  installed!: Installed;

  constructor(options: { intersections?: boolean } = {}) {
    FakeMutations.made = [];
    FakeIntersections.made = [];
    if (options.intersections) this.win.IntersectionObserver = FakeIntersections;
    this.installed = installProjects(this.doc as unknown as Document, { host: this.screen.host });
  }

  get life() {
    return this.installed.life;
  }

  node(tag: string, classes: string, parent: FakeNode = this.doc.body, attributes: Record<string, string> = {}): FakeNode {
    const made = this.doc.createElement(tag);
    made.className = classes;
    for (const [name, value] of Object.entries(attributes)) made.setAttribute(name, value);
    parent.append(made);
    return made;
  }

  /** A list that a page draws, and its id. */
  list(id: string): FakeNode {
    const list = this.node("div", "list nlist");
    list.id = id;
    return list;
  }

  /** A row of a list of the projects: the wrapper of the style sheet, and the row in it, with the tile that it is alive for. */
  row(list: FakeNode, name: string, extra: { classes?: string; missing?: boolean; project?: boolean; member?: boolean; alive?: boolean } = {}) {
    const wrapper = this.node("div", "nrow" + (extra.classes ? " " + extra.classes : ""), list);
    const clip = this.node("div", "nclip", wrapper);
    const item = this.node("div", "item linkrow", clip, {
      ...(extra.alive === false ? {} : { "data-living": "" }),
      ...(extra.missing ? { "data-missing": "true" } : {}),
      ...(extra.member ? { "data-member": "/work/" + name } : { "data-project": "/work/" + name }),
    });
    item.box = { left: 100, top: 50, width: 300, height: 64 };
    const tile = this.node("span", "ptile av-p", item);
    tile.text = name.slice(0, 1).toUpperCase();
    return { wrapper, clip, item, tile };
  }

  /** What the observer of the page is told: nodes were added to it. */
  added(...nodes: FakeNode[]): void {
    const observer = FakeMutations.made[FakeMutations.made.length - 1];
    observer.tell([{ type: "childList", addedNodes: nodes, removedNodes: [] }] as never);
  }

  /** What the observer of the page is told: rows were added to a list that was there. */
  came(list: FakeNode, ...nodes: FakeNode[]): void {
    const observer = FakeMutations.made[FakeMutations.made.length - 1];
    observer.tell([{ type: "childList", target: list, addedNodes: nodes, removedNodes: [] }] as never);
  }

  /** What the observer of the page is told: a row went from a list, and `next` was the row after it. */
  went(list: FakeNode, node: FakeNode, next: FakeNode | null = null): void {
    const observer = FakeMutations.made[FakeMutations.made.length - 1];
    observer.tell([{ type: "childList", target: list, addedNodes: [], removedNodes: [node], nextSibling: next }] as never);
  }

  /** What the observer of the page is told: several changes at once. */
  batch(records: object[]): void {
    const observer = FakeMutations.made[FakeMutations.made.length - 1];
    observer.tell(records as never);
  }

  /** What the observer of the page is told: an attribute of a row has come or gone. */
  attribute(row: FakeNode, name: string, was: string | null): void {
    const observer = FakeMutations.made[FakeMutations.made.length - 1];
    observer.tell([{ type: "attributes", target: row, attributeName: name, oldValue: was }] as never);
  }

  /** The tiles come into view, or leave it. */
  seen(tile: FakeNode, isIntersecting: boolean): void {
    const observer = FakeIntersections.made[FakeIntersections.made.length - 1];
    observer.tell([{ target: tile, isIntersecting }] as never);
  }

  /** An event at a target: the capture of the window and of the document, the bubble of both. */
  fire(type: string, event: Record<string, unknown>): void {
    this.win.call(type, event, true);
    this.doc.call(type, event, true);
    this.doc.call(type, event, false);
    this.win.call(type, event, false);
  }

  over(row: FakeNode, extra: Record<string, unknown> = {}): void {
    row.hover = true;
    this.fire("pointerover", { target: row, relatedTarget: null, pointerType: "mouse", ...extra });
  }

  /** The pointer moves over the row, which touches its tile for a moment. */
  move(row: FakeNode, extra: Record<string, unknown> = {}): void {
    this.fire("pointermove", { target: row, relatedTarget: null, pointerType: "mouse", ...extra });
  }

  out(row: FakeNode, extra: Record<string, unknown> = {}): void {
    row.hover = false;
    this.fire("pointerout", { target: row, relatedTarget: null, pointerType: "mouse", ...extra });
  }

  uninstall(): void {
    this.installed.uninstall();
  }
}

let page: Page;
let reduced = false;

/** Whether the person asks for less motion: the screen says it for the loops, and the page for the Web Animations. */
function reduce(on: boolean): void {
  reduced = on;
  vi.stubGlobal("matchMedia", () => ({ matches: reduced }));
  if (page) page.screen.reduce = on;
}

const number = (text: string): number => parseFloat(text);

beforeEach(() => {
  reduced = false;
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: () => "" }));
  page = new Page();
});

afterEach(() => {
  page.uninstall();
  vi.unstubAllGlobals();
});

/** The value of a property of a keyframe as a number, from a transform such as `translate(1px,2px) scale(0.5)`. */
function numbersOf(keyframe: Keyframe, property = "transform"): number[] {
  return String(keyframe[property]).match(/-?\d+(\.\d+)?(e-?\d+)?/g)?.map(Number) ?? [];
}

// ---------------------------------------------------------------------------------------------------------------------

describe("the numbers of the motion of the projects", () => {
  it("are those of the desktop and the phone, which the Go tests read from this file", () => {
    expect([TILE_LEAN_SCALE, TILE_PRESS_SCALE, TILE_PRESS_TURN, SHAKE_REACH, SHAKE_TURN, SHAKE_STEP, DROP_SCALE, DROP_RISE]).toEqual([0.04, 0.92, 12, 4, 6, 70, 0.6, 12]);
    expect(SHAKE_KICKS).toEqual([1, -0.8, 0.5, -0.25, 0]);
  });

  it("make a tile that grows and sinks by a little: the shake never pulls it past a third of its size", () => {
    expect(SHAKE_REACH).toBeLessThan(40 / 3);
    expect(TILE_PRESS_SCALE).toBeGreaterThan(0.9);
    expect(1 + TILE_LEAN_SCALE).toBeLessThan(1.1);
  });
});

describe("the shake of a tile", () => {
  const along = (from: number, to: number, by = 0.004) => {
    const found: number[] = [];
    for (let t = from; t <= to; t += by) found.push(shakeAt(t));
    return found;
  };

  it("pulls it to one side, to the other and back, a little less each time, and then it rests exactly where it was", () => {
    const place = along(0, shakeDuration() / 1000);
    const peak = Math.max(...place.map(Math.abs));
    expect(peak).toBeGreaterThan(0.4);
    expect(peak).toBeLessThan(1.3);
    // To one side first, with the sign of the first kick.
    expect(place.find((at) => Math.abs(at) > 0.05)).toBeGreaterThan(0);
    // It crosses its place twice or more: to the other side, and back.
    let crossings = 0;
    place.forEach((at, index) => {
      if (index > 0 && Math.sign(at) * Math.sign(place[index - 1]) < 0) crossings++;
    });
    expect(crossings).toBeGreaterThanOrEqual(2);
    // A little less each time: what it goes past its place on the other side is less than the first pull.
    const first = Math.max(...along(0, 0.07).map(Math.abs));
    const later = Math.max(...along(0.21, shakeDuration() / 1000).map(Math.abs));
    expect(later).toBeLessThan(Math.max(...place.map(Math.abs)));
    expect(first).toBeGreaterThan(0.3);
    expect(shakeAt(0)).toBe(0);
    expect(shakeAt(-1)).toBe(0);
    expect(shakeAt(shakeDuration() / 1000)).toBe(0);
    expect(shakeAt(10)).toBe(0);
  });

  it("lasts the kicks and the time that the spring needs to settle after the last, less than a second and a half", () => {
    expect(shakeDuration()).toBeCloseTo((SHAKE_KICKS.length - 1) * SHAKE_STEP + settleTime(SPRINGS.fastSpatial) * 1000, 6);
    expect(shakeDuration()).toBeLessThan(1500);
  });

  it("is a Web Animation of the transform alone that waits for the row to settle, and that ends where it began", () => {
    const { tile } = page.row(page.list("projectList"), "app");
    const animation = shake(asElement(tile), 2) as unknown as FakeAnimation;
    expect(tile.animations).toEqual([animation]);
    expect(animation.options.duration).toBeCloseTo(shakeDuration(), 6);
    // After the row has settled (the default spatial spring) and the rows before it have set off.
    expect(animation.options.delay).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000 + 2 * STAGGER_STEP, 6);
    const frames = animation.keyframes;
    expect(frames[0].offset).toBe(0);
    expect(frames[frames.length - 1].offset).toBe(1);
    expect(frames.every((frame) => Object.keys(frame).every((key) => key === "transform" || key === "offset"))).toBe(true);
    expect(numbersOf(frames[0])).toEqual([0, 0]);
    expect(numbersOf(frames[frames.length - 1])).toEqual([0, 0]);
    // It is pulled at most SHAKE_REACH pixels and SHAKE_TURN degrees by the first kick, and never much past it.
    const reach = Math.max(...frames.map((frame) => Math.abs(numbersOf(frame)[0])));
    const turn = Math.max(...frames.map((frame) => Math.abs(numbersOf(frame)[1])));
    expect(reach).toBeLessThanOrEqual(1.3 * SHAKE_REACH);
    expect(reach).toBeGreaterThan(0.4 * SHAKE_REACH);
    expect(turn).toBeLessThanOrEqual(1.3 * SHAKE_TURN);
    // The frames are those of a display of 60 Hz.
    expect(frames.length).toBeGreaterThan(shakeDuration() / (1000 / 60));
  });

  it("is not played for a person who asks for less motion, nor in a browser that does not animate", () => {
    const { tile } = page.row(page.list("projectList"), "app");
    reduce(true);
    expect(shake(asElement(tile))).toBeUndefined();
    reduce(false);
    page.doc.animates = false;
    expect(shake(asElement(tile))).toBeUndefined();
    expect(tile.animations).toHaveLength(0);
  });
});

describe("the place that a button was pressed at", () => {
  const button = (page: Page, box = { left: 500, top: 400, width: 80, height: 40 }) => {
    const made = page.node("button", "btn");
    made.box = box;
    return asElement(made);
  };

  it("is kept for the row that the button adds, once", () => {
    dropFrom("project:/work/docs", button(page), 1000);
    expect(takeDrop("project:/work/docs", 2000)).toEqual({ left: 500, top: 400, width: 80, height: 40 });
    expect(takeDrop("project:/work/docs", 2000)).toBeNull();
  });

  it("is old after a while: a row that comes much later is not the one that the button added", () => {
    dropFrom("project:/work/docs", button(page), 1000);
    expect(takeDrop("project:/work/docs", 1000 + DROP_EXPIRY + 1)).toBeNull();
  });

  it("is forgotten where the item goes, and none is kept for a button that is not drawn", () => {
    dropFrom("project:/work/docs", button(page), 1000);
    forgetDrop("project:/work/docs");
    expect(takeDrop("project:/work/docs", 1001)).toBeNull();
    dropFrom("project:/work/gone", button(page, { left: 0, top: 0, width: 0, height: 0 }), 1000);
    expect(takeDrop("project:/work/gone", 1001)).toBeNull();
    dropFrom("project:/work/none", null, 1000);
    dropFrom("project:/work/none", undefined, 1000);
    expect(takeDrop("project:/work/none", 1001)).toBeNull();
  });
});

describe("the row that drops in from its button", () => {
  const from = { left: 500, top: 400, width: 80, height: 40 };

  it("sets off as small as DROP_SCALE of its size with its middle on the middle of the button, and ends in its place, a little past it at the most", () => {
    const { wrapper, item } = page.row(page.list("projectList"), "docs", { classes: "arriving" });
    const animation = dropRow(asElement(wrapper), from) as unknown as FakeAnimation;
    const frames = animation.keyframes;
    expect(animation.options).toMatchObject({ fill: "backwards" });
    const [x0, y0, scale0] = numbersOf(frames[0]);
    expect(scale0).toBe(DROP_SCALE);
    // The middle of the row, scaled from its corner, is the middle of the button.
    expect(item.box.left + x0 + (scale0 * item.box.width) / 2).toBeCloseTo(from.left + from.width / 2, 1);
    expect(item.box.top + y0 + (scale0 * item.box.height) / 2).toBeCloseTo(from.top + from.height / 2, 1);
    expect(frames[0]).toMatchObject({ opacity: 0, transformOrigin: "0 0" });
    const last = frames[frames.length - 1];
    expect(numbersOf(last)).toEqual([0, 0, 1]);
    expect(last.opacity).toBe(1);
    // It goes to its place and a little past it on the spring that overshoots by 2 % of the way, and not more.
    const way = Math.hypot(x0, y0);
    let farthest = 0;
    let sizeMost = 0;
    for (const frame of frames) {
      const [x, y, scale] = numbersOf(frame);
      farthest = Math.max(farthest, Math.hypot(x, y) * Math.sign(x * x0 + y * y0));
      // Past its place: on the other side of it.
      if (x * x0 + y * y0 < 0) expect(Math.hypot(x, y)).toBeLessThan(0.04 * way);
      sizeMost = Math.max(sizeMost, scale);
    }
    expect(farthest).toBeGreaterThan(0.99 * way);
    expect(sizeMost).toBeLessThan(1.02);
    // The fade is on the spring of effects, which does not overshoot.
    for (const frame of frames) expect(frame.opacity as number).toBeLessThanOrEqual(1);
    // It never moves away from the button first: the way to the place is taken in one direction.
    let before = Infinity;
    for (const frame of frames) {
      const [x, y] = numbersOf(frame);
      const now = Math.hypot(x, y) * Math.sign(x * x0 + y * y0 || 1);
      if (now > 0) expect(now).toBeLessThanOrEqual(before + 1e-6);
      before = now > 0 ? now : before;
    }
  });

  // The style sheet clips a row to the room that it grows into (.nclip), a strip at the start: the row that flies is to be seen whole.
  it("is seen outside the room that it grows into while it flies, and clipped as before once it has come", async () => {
    const { wrapper, clip } = page.row(page.list("projectList"), "docs", { classes: "arriving" });
    const animation = dropRow(asElement(wrapper), from) as unknown as FakeAnimation;
    expect(clip.style.overflow).toBe("visible");
    animation.end();
    await animation.finished;
    expect(clip.style.overflow).toBe("");
  });

  it("is clipped as before where its flight is cancelled", async () => {
    const { wrapper, clip } = page.row(page.list("projectList"), "docs", { classes: "arriving" });
    const animation = dropRow(asElement(wrapper), from) as unknown as FakeAnimation;
    expect(clip.style.overflow).toBe("visible");
    animation.cancel();
    await animation.finished.catch(() => undefined);
    expect(clip.style.overflow).toBe("");
  });

  it("keeps the clip of a row that rises from below, which stays within its room", () => {
    const { wrapper, clip } = page.row(page.list("projectList"), "docs", { classes: "arriving" });
    dropRow(asElement(wrapper), null);
    expect(clip.style.overflow).toBeUndefined();
  });

  it("rises DROP_RISE pixels where no button added it, and leaves the fade to the style sheet", () => {
    const { wrapper } = page.row(page.list("projectList"), "docs", { classes: "arriving" });
    const animation = dropRow(asElement(wrapper), null) as unknown as FakeAnimation;
    const frames = animation.keyframes;
    expect(numbersOf(frames[0])).toEqual([DROP_RISE]);
    expect(numbersOf(frames[frames.length - 1])).toEqual([0]);
    expect(frames.every((frame) => frame.opacity === undefined)).toBe(true);
    // It goes up past its place by the overshoot of the spring, and not more.
    expect(Math.min(...frames.map((frame) => numbersOf(frame)[0]))).toBeGreaterThan(-0.04 * DROP_RISE);
  });

  it("plays nothing for a person who asks for less motion", () => {
    const { wrapper } = page.row(page.list("projectList"), "docs", { classes: "arriving" });
    reduce(true);
    expect(dropRow(asElement(wrapper), from)).toBeUndefined();
    expect(dropRow(asElement(wrapper), null)).toBeUndefined();
    expect(wrapper.animations).toHaveLength(0);
  });
});

describe("the rows that come into the lists of the page", () => {
  it("enter one after the other, the first eight, as a list that comes whole is drawn, STAGGER_STEP apart and STAGGER_RISE below their places", () => {
    const list = page.list("projectList");
    const rows = Array.from({ length: 10 }, (_, index) => page.row(list, "p" + index));
    page.added(list);
    rows.forEach(({ wrapper }, index) => {
      if (index >= STAGGER_MAX) {
        expect(wrapper.animations).toHaveLength(0);
        return;
      }
      expect(wrapper.animations).toHaveLength(1);
      const [animation] = wrapper.animations;
      expect(animation.options.delay).toBe(index * STAGGER_STEP);
      expect(numbersOf(animation.keyframes[0])).toEqual([STAGGER_RISE]);
      expect(numbersOf(animation.keyframes[animation.keyframes.length - 1])).toEqual([0]);
    });
  });

  it("enter by the page where a page comes: the frame has the page enter, and the lists add nothing to it", () => {
    page.doc.documentElement.setAttribute("data-motion", "forward");
    const list = page.list("projectList");
    const { wrapper } = page.row(list, "app");
    page.added(list);
    expect(wrapper.animations).toHaveLength(0);
  });

  it("enter once, where a list that a page draws again moves its rows", () => {
    const list = page.list("projectList");
    const { wrapper } = page.row(list, "app");
    page.added(list);
    page.added(wrapper);
    page.added(list);
    expect(wrapper.animations).toHaveLength(1);
  });

  it("are the rows of the lists that the page knows, and no others", () => {
    const other = page.list("taskList");
    const { wrapper } = page.row(other, "app");
    page.added(other);
    expect(wrapper.animations).toHaveLength(0);
    // Nor does a row that is leaving, or one that comes later, enter as the rows of a list that came whole do.
    const list = page.list("groupList");
    const leaving = page.row(list, "a", { classes: "leaving" });
    const arriving = page.row(list, "b", { classes: "arriving" });
    page.added(list);
    expect(leaving.wrapper.animations).toHaveLength(0);
    // It rises, since no button added it.
    expect(arriving.wrapper.animations).toHaveLength(1);
    expect(numbersOf(arriving.wrapper.animations[0].keyframes[0])).toEqual([DROP_RISE]);
  });

  it("drop in from the button that added them, a row that comes to a list that is shown, once", () => {
    const list = page.list("projectList");
    page.row(list, "app");
    page.added(list);
    const button = page.node("button", "btn");
    button.box = { left: 500, top: 400, width: 80, height: 40 };
    dropFrom("project:/work/docs", asElement(button));
    const { wrapper } = page.row(list, "docs", { classes: "arriving" });
    page.added(wrapper);
    expect(wrapper.animations).toHaveLength(1);
    expect(wrapper.animations[0].keyframes[0]).toMatchObject({ opacity: 0, transformOrigin: "0 0" });
    expect(numbersOf(wrapper.animations[0].keyframes[0])[2]).toBe(DROP_SCALE);
    // It does not drop again where the list moves it, and the button is not asked about it twice.
    page.added(wrapper);
    expect(wrapper.animations).toHaveLength(1);
    expect(takeDrop("project:/work/docs")).toBeNull();
  });

  it("drop in as the member of a group, from the button that opened the menu that added it", () => {
    const list = page.list("groupMembers");
    page.row(list, "a", { member: true });
    page.added(list);
    const button = page.node("button", "btn");
    button.box = { left: 20, top: 10, width: 120, height: 40 };
    dropFrom("member:/work/b", asElement(button));
    const { wrapper } = page.row(list, "b", { member: true, classes: "arriving" });
    page.added(wrapper);
    expect(numbersOf(wrapper.animations[0].keyframes[0])[2]).toBe(DROP_SCALE);
  });

  it("rise into their places where nothing added them, as the project that Undo puts back does", () => {
    const list = page.list("projectList");
    page.row(list, "app");
    page.added(list);
    dropFrom("project:/work/docs", asElement(page.node("button", "btn")), 0);
    forgetDrop("project:/work/docs");
    const { wrapper } = page.row(list, "docs", { classes: "arriving" });
    page.added(wrapper);
    expect(numbersOf(wrapper.animations[0].keyframes[0])).toEqual([DROP_RISE]);
  });

  it("plays nothing for a person who asks for less motion", () => {
    reduce(true);
    const list = page.list("projectList");
    const rows = [page.row(list, "a"), page.row(list, "b", { classes: "arriving" })];
    page.added(list);
    for (const { wrapper } of rows) expect(wrapper.animations).toHaveLength(0);
  });
});

// The page forgets what its lists drew each time that its route changes (main.ts), and a project that is added is opened as it is added, one
// that is removed leaves its page: the row that comes or goes is drawn by what knows of no change, and is seen as it is made in the document.
describe("the rows that come and go while the list of the projects is shown", () => {
  // The fold of a row that goes ends on a timer.
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  /** A list of the projects that is shown, with the rows that it holds. */
  function shown(...names: string[]) {
    const list = page.list("projectList");
    const rows = names.map((name) => page.row(list, name));
    page.added(list);
    return { list, rows };
  }

  it("arrive where the page drew them as no arrival, and drop in from the button that added them", () => {
    const { list } = shown("app", "web");
    const button = page.node("button", "btn");
    button.box = { left: 500, top: 400, width: 80, height: 40 };
    dropFrom("project:/work/docs", asElement(button));
    const { wrapper } = page.row(list, "docs");
    page.came(list, wrapper);
    expect(wrapper.classList.contains("arriving")).toBe(true);
    expect(wrapper.animations).toHaveLength(1);
    expect(wrapper.animations[0].keyframes[0]).toMatchObject({ opacity: 0, transformOrigin: "0 0" });
    expect(numbersOf(wrapper.animations[0].keyframes[0])[2]).toBe(DROP_SCALE);
  });

  it("rise where no button added them, as the project that Undo puts back does", () => {
    const { list } = shown("app");
    const { wrapper } = page.row(list, "docs");
    page.came(list, wrapper);
    expect(wrapper.classList.contains("arriving")).toBe(true);
    expect(numbersOf(wrapper.animations[0].keyframes[0])).toEqual([DROP_RISE]);
  });

  it("are no arrivals where the list held no rows, or is drawn whole: its rows enter, one after the other", () => {
    const list = page.list("projectList");
    const rows = ["a", "b", "c"].map((name) => page.row(list, name));
    page.came(list, ...rows.map(({ wrapper }) => wrapper));
    for (const { wrapper } of rows) expect(wrapper.classList.contains("arriving")).toBe(false);
    // The rows of a list that the page drew as arriving are left as they were drawn, once.
    const { list: other } = shown("x");
    const drawn = page.row(other, "y", { classes: "arriving" });
    page.came(other, drawn.wrapper);
    expect(drawn.wrapper.animations).toHaveLength(1);
  });

  it("arrive in the list of the projects and in no other: the lists that remember their rows draw their own", () => {
    const list = page.list("toolList");
    page.row(list, "a");
    page.added(list);
    const { wrapper } = page.row(list, "b");
    page.came(list, wrapper);
    expect(wrapper.classList.contains("arriving")).toBe(false);
  });

  it("fold away where they were when a row goes from a list that keeps others, and are gone once the fold is over", () => {
    const { list, rows } = shown("app", "web", "docs");
    const gone = rows[1].wrapper;
    gone.remove();
    page.went(list, gone, rows[2].wrapper);
    // A copy of the row takes its place, drawn as the row was and then left, which the style sheet folds away.
    expect(list.children).toHaveLength(3);
    const copy = list.children[1];
    expect(copy).not.toBe(gone);
    expect(copy.textContent).toBe(gone.textContent);
    expect(copy.classes.has("leaving")).toBe(true);
    expect(copy.attributes.get("inert")).toBe("");
    expect(copy.attributes.get("aria-hidden")).toBe("true");
    // Nothing that is alive is in it, and none that the page knows: it is a picture of the row.
    const picture = copy.querySelector(".ptile");
    const alive = page.life.tiles;
    page.came(list, copy);
    expect(page.life.tiles).toBe(alive);
    expect(page.life.knows(asElement(picture))).toBe(false);
    expect(copy.animations).toHaveLength(0);
    expect(picture?.animations).toHaveLength(0);
    // It stays for the time that the default spatial spring takes to settle, which is the fold, and not for a moment longer.
    const fold = settleTime(SPRINGS.defaultSpatial) * 1000;
    vi.advanceTimersByTime(fold - 50);
    expect(list.children).toHaveLength(3);
    vi.advanceTimersByTime(100);
    expect(list.children).toEqual([rows[0].wrapper, rows[2].wrapper]);
    // Its going is no row that goes, and the page rests once the tiles have: the copy asks for no frame of its own.
    page.went(list, copy, rows[2].wrapper);
    expect(list.children).toHaveLength(2);
    expect(page.screen.restsIn()).not.toBeNull();
  });

  // The copy was taken away by the frames of the screen, which a page that is hidden is not given: it stayed in the list until the page was shown.
  it("are gone once the fold is over on a page that is hidden, which draws no frame, and ask for no frame of their own", () => {
    const { list, rows } = shown("app", "web");
    page.screen.hidden = true;
    page.screen.change();
    const asked = page.screen.requested;
    rows[1].wrapper.remove();
    page.went(list, rows[1].wrapper);
    expect(list.children).toHaveLength(2);
    expect(page.screen.requested).toBe(asked);
    vi.advanceTimersByTime(settleTime(SPRINGS.defaultSpatial) * 1000);
    expect(list.children).toEqual([rows[0].wrapper]);
    expect(page.screen.requested).toBe(asked);
  });

  it("are not taken away before the fold is over on a page that is shown, whatever the frames that are drawn", () => {
    const { list, rows } = shown("app", "web");
    rows[1].wrapper.remove();
    page.went(list, rows[1].wrapper);
    // The frames of the screen end nothing: its clock is the screen's, and the fold goes by the time of the timer.
    page.screen.advance(5000);
    expect(list.children).toHaveLength(2);
    vi.advanceTimersByTime(settleTime(SPRINGS.defaultSpatial) * 1000);
    expect(list.children).toHaveLength(1);
  });

  it("fold the last of the rows of the list that goes from it, in its place, as the rows after it follow", () => {
    const { list, rows } = shown("app", "web");
    rows[1].wrapper.remove();
    page.went(list, rows[1].wrapper, null);
    // It is the last: its copy is after the rows that stay.
    expect(list.children).toHaveLength(2);
    expect(list.children[0]).toBe(rows[0].wrapper);
    expect(list.children[1].classes.has("leaving")).toBe(true);
  });

  it("fold nothing where the list is emptied, replaced or drawn anew, and where the row is only moved", () => {
    // The last row goes: the list goes with it, and has no rows to fold in.
    const only = shown("app");
    only.rows[0].wrapper.remove();
    page.went(only.list, only.rows[0].wrapper);
    expect(only.list.children).toHaveLength(0);
    // Rows that come as rows go: the list is drawn anew, as another environment is shown.
    const { list, rows } = shown("a", "b");
    const [first] = rows;
    first.wrapper.remove();
    const fresh = page.row(list, "c");
    page.batch([
      { type: "childList", target: list, addedNodes: [], removedNodes: [first.wrapper], nextSibling: rows[1].wrapper },
      { type: "childList", target: list, addedNodes: [fresh.wrapper], removedNodes: [] },
    ]);
    expect(list.children).toEqual([rows[1].wrapper, fresh.wrapper]);
    // A row that is moved goes and comes in one change.
    const moved = shown("x", "y");
    const [x] = moved.rows;
    x.wrapper.remove();
    moved.list.append(x.wrapper);
    page.batch([
      { type: "childList", target: moved.list, addedNodes: [], removedNodes: [x.wrapper], nextSibling: moved.rows[1].wrapper },
      { type: "childList", target: moved.list, addedNodes: [x.wrapper], removedNodes: [] },
    ]);
    expect(moved.list.children).toEqual([moved.rows[1].wrapper, x.wrapper]);
  });

  it("fold nothing for a row that is folding already, which the page keeps for its fold and then takes away", () => {
    const { list, rows } = shown("app", "web");
    rows[1].wrapper.classList.add("leaving");
    rows[1].wrapper.remove();
    page.went(list, rows[1].wrapper);
    expect(list.children).toEqual([rows[0].wrapper]);
  });

  it("fold nothing for a list that is not that of the projects, and nothing for a person who asks for less motion", () => {
    const other = page.list("groupList");
    const rows = [page.row(other, "a"), page.row(other, "b")];
    page.added(other);
    rows[1].wrapper.remove();
    page.went(other, rows[1].wrapper);
    expect(other.children).toHaveLength(1);
    reduce(true);
    const { list, rows: mine } = shown("app", "web");
    mine[1].wrapper.remove();
    page.went(list, mine[1].wrapper);
    expect(list.children).toHaveLength(1);
  });

  it("are put away with the page: the copy of a row that folds does not outlive it", () => {
    const { list, rows } = shown("app", "web");
    rows[1].wrapper.remove();
    page.went(list, rows[1].wrapper);
    expect(list.children).toHaveLength(2);
    page.uninstall();
    expect(list.children).toHaveLength(1);
    // Its timer is gone with it: nothing is left to run once the fold would have been over.
    expect(vi.getTimerCount()).toBe(0);
    page.installed = installProjects(page.doc as unknown as Document, { host: page.screen.host });
  });
});

describe("the tile of a project that misses tools", () => {
  it("shakes once as it is first seen, after its row has come in, and not where its project misses nothing", () => {
    const list = page.list("projectList");
    const bad = page.row(list, "app", { missing: true });
    const fine = page.row(list, "web");
    page.added(list);
    expect(bad.tile.animations).toHaveLength(1);
    // The first row sets off at once and the shake waits for it: its place in the list is its turn.
    expect(bad.tile.animations[0].options.delay).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000, 6);
    expect(fine.tile.animations).toHaveLength(0);
    page.added(list);
    expect(bad.tile.animations).toHaveLength(1);
  });

  it("waits for the rows before it, which the row that it is in comes after", () => {
    const list = page.list("projectList");
    page.row(list, "a");
    page.row(list, "b");
    const bad = page.row(list, "c", { missing: true });
    page.added(list);
    expect(bad.tile.animations[0].options.delay).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000 + 2 * STAGGER_STEP, 6);
  });

  it("shakes as a project begins to miss tools while its row is shown, and not again for one that went on missing them", () => {
    const list = page.list("projectList");
    const row = page.row(list, "app");
    page.added(list);
    expect(row.tile.animations).toHaveLength(0);
    row.item.setAttribute("data-missing", "true");
    page.attribute(row.item, "data-missing", null);
    expect(row.tile.animations).toHaveLength(1);
    // The attribute was there, and its value changed.
    page.attribute(row.item, "data-missing", "true");
    expect(row.tile.animations).toHaveLength(1);
  });

  it("shakes once for a tile, as it comes into view, and not again as it is scrolled out of view and back", () => {
    page.uninstall();
    page = new Page({ intersections: true });
    const list = page.list("projectList");
    const row = page.row(list, "app", { missing: true });
    page.added(list);
    // Nothing is seen before the browser says that the tile is: a page that is shown has its tiles in view.
    expect(row.tile.animations).toHaveLength(0);
    page.seen(row.tile, true);
    expect(row.tile.animations).toHaveLength(1);
    page.seen(row.tile, false);
    page.seen(row.tile, true);
    expect(row.tile.animations).toHaveLength(1);
  });

  it("does not shake for a person who asks for less motion", () => {
    reduce(true);
    const list = page.list("projectList");
    const row = page.row(list, "app", { missing: true });
    page.added(list);
    expect(row.tile.animations).toHaveLength(0);
  });
});

describe("the tile of a project that is awake", () => {
  const living = (extra: Parameters<Page["row"]>[2] = {}) => {
    const list = page.list("projectList");
    const row = page.row(list, "app", extra);
    page.added(list);
    return row;
  };
  const scale = (tile: FakeNode) => number(tile.style.scale);
  const rotate = (tile: FakeNode) => number(tile.style.rotate);

  it("breathes as its page shows it, for its entrance, which has no tail after it, and then asks for no frame at all", () => {
    const { tile } = living();
    expect(page.screen.waiting).toBe(true);
    page.screen.advance(300);
    // At full energy it is larger than it was drawn, by the breath of motion.ts at the most, and a little turned.
    expect(scale(tile)).toBeGreaterThan(1);
    expect(scale(tile)).toBeLessThanOrEqual(1.06 + 1e-9);
    expect(tile.style.rotate).toMatch(/^-?\d+(\.\d+)?deg$/);
    expect(Math.abs(rotate(tile))).toBeLessThanOrEqual(3 + 1e-6);
    const rested = page.screen.restsIn()!;
    // The burst of the entrance is held, and the release that ends it is quick: it rests as the entrance does, and not for the tail of a
    // touch after it (the 300 ms that it was drawn for are part of the entrance).
    const wanted = AVATAR_ENTRANCE - 300;
    expect(rested).toBeGreaterThan(wanted - 100);
    expect(rested).toBeLessThan(wanted + 100);
    // Then it is as it was drawn, and nothing is asked for: no frame, whatever time passes.
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    expect(page.life.tiles).toBe(0);
    expect(page.life.scheduled).toBe(false);
    const frames = page.life.frames;
    const asked = page.screen.requested;
    expect(page.screen.advance(120_000)).toBe(0);
    expect(page.life.frames).toBe(frames);
    expect(page.screen.requested).toBe(asked);
  });

  it("is awake as the pointer comes onto its row and while it moves over it, and leans out of it: it rises by LIFT_RISE and grows by TILE_LEAN_SCALE", () => {
    const { item, tile } = living();
    page.screen.restsIn();
    page.over(item);
    page.screen.advance(1000);
    expect(tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    expect(scale(tile)).toBeGreaterThanOrEqual(1 + TILE_LEAN_SCALE - 1e-9);
    expect(scale(tile)).toBeLessThanOrEqual((1 + TILE_LEAN_SCALE) * 1.06 + 1e-9);
    // A pointer that moves over it keeps it awake for as long as it moves, which a minute is not too long for, and asks for frames of the tile
    // at the rate of 60 a second.
    let drawn = 0;
    for (let moved = 0; moved < 60_000; moved += 100) {
      page.move(item);
      drawn += page.screen.advance(100);
    }
    expect(drawn).toBeGreaterThan(3000);
    expect(page.screen.waiting).toBe(true);
    // The pointer is let go of at its last move: it goes back as it leaves, and rests after the tail.
    page.out(item);
    page.screen.advance(1000);
    expect(tile.style.translate).toBe("0 0px");
    const rested = page.screen.restsIn()!;
    expect(rested).toBeLessThan(WEB_TAIL + 500);
    expect(tile.style.scale).toBe("");
    expect(page.life.scheduled).toBe(false);
  });

  // The desktop's tile is poked as the pointer comes onto its row, and rests after the tail of that touch (pages/living_test.go), with the
  // pointer where it is: a pointer that rests is no touch, and the tile, leaned out, is as still as a tile that nothing touches.
  it("rests after the tail with the pointer still over its row, leaned out and still, and asks for no frame, whatever the time that passes", () => {
    const { item, tile } = living();
    page.screen.restsIn();
    page.over(item);
    page.screen.advance(1000);
    expect(page.screen.waiting).toBe(true);
    const rested = page.screen.restsIn()!;
    // The tail of one touch, and not a moment longer: the pointer is where it came, and no pointerout is told.
    expect(rested).toBeGreaterThan(WEB_TAIL - 2000);
    expect(rested).toBeLessThan(WEB_TAIL + 500);
    expect(item.hover).toBe(true);
    // It stays as it leans: the breath is gone, and the lean is not.
    expect(tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    expect(tile.style.scale).toBe(String(1 + TILE_LEAN_SCALE));
    expect(page.life.tiles).toBe(1);
    expect(page.life.scheduled).toBe(false);
    const frames = page.life.frames;
    const asked = page.screen.requested;
    expect(page.screen.advance(120_000)).toBe(0);
    expect(page.life.frames).toBe(frames);
    expect(page.screen.requested).toBe(asked);
    // A move over the row touches it again, and it rests again after a tail of its own, leaned out as before.
    page.move(item);
    expect(page.screen.waiting).toBe(true);
    page.screen.advance(500);
    expect(scale(tile)).toBeGreaterThan(1 + TILE_LEAN_SCALE - 0.06);
    expect(page.screen.restsIn()).toBeLessThan(WEB_TAIL + 500);
    expect(tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    expect(page.screen.advance(60_000)).toBe(0);
  });

  it("goes back where the pointer leaves its row after the tail, though nothing touches it and its clock is at rest, and rests again as it is back", () => {
    const { item, tile } = living();
    page.screen.restsIn();
    page.over(item);
    page.screen.restsIn();
    expect(page.life.scheduled).toBe(false);
    expect(tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    // The pointer leaves a minute later: the lean goes back on its spring, which asks for its frames until it is where it goes, and not longer.
    page.screen.advance(60_000);
    page.out(item);
    expect(page.screen.waiting).toBe(true);
    const back = page.screen.restsIn()!;
    // The tail of a touch is no part of it: the spring of the lean settles in a second.
    expect(back).toBeLessThan(2000);
    expect(back).toBeGreaterThan(0);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    expect(page.life.tiles).toBe(0);
    expect(page.life.scheduled).toBe(false);
    expect(page.screen.advance(60_000)).toBe(0);
  });

  it("is touched by a pointer that moves over its row, which leans nothing out where it has not come onto it, and not by a finger", () => {
    const { item, tile } = living();
    page.screen.restsIn();
    page.move(item, { pointerType: "touch" });
    page.screen.advance(1000);
    expect(tile.style.scale).toBe("");
    expect(page.screen.waiting).toBe(false);
    page.move(item);
    expect(page.screen.waiting).toBe(true);
    page.screen.advance(500);
    expect(scale(tile)).toBeGreaterThan(1);
    expect(tile.style.translate).toBe("0 0px");
    expect(page.screen.restsIn()).toBeLessThan(WEB_TAIL + 500);
    expect(tile.style.scale).toBe("");
  });

  it("is leant out by the pointer that comes onto the row, and not by a finger, which touches without hovering", () => {
    const { item, tile } = living();
    page.screen.restsIn();
    page.over(item, { pointerType: "touch" });
    page.screen.advance(1000);
    expect(tile.style.translate).toBe("");
    expect(page.screen.waiting).toBe(false);
  });

  it("is touched once as the pointer comes onto the row, and not again as it goes over what the row holds", () => {
    const { item, tile } = living();
    page.screen.restsIn();
    page.over(item);
    const inner = page.node("span", "grow", item);
    // From the row to what it holds: the pointer has not come onto the row, nor left it.
    page.fire("pointerout", { target: item, relatedTarget: inner, pointerType: "mouse" });
    page.fire("pointerover", { target: inner, relatedTarget: item, pointerType: "mouse" });
    page.screen.advance(1000);
    expect(tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    expect(page.life.tiles).toBe(1);
  });

  it("sinks to TILE_PRESS_SCALE and turns by TILE_PRESS_TURN degrees while its row is pressed, and goes back as it is let go", () => {
    const { item, tile } = living();
    page.screen.restsIn();
    page.fire("pointerdown", { target: item, button: 0, isPrimary: true, pointerType: "touch" });
    page.screen.advance(1000);
    // The breath adds to the turn by 3° at the most, and to the size by 6 %.
    expect(rotate(tile)).toBeGreaterThanOrEqual(TILE_PRESS_TURN - 3 - 1e-6);
    expect(rotate(tile)).toBeLessThanOrEqual(TILE_PRESS_TURN + 3 + 1e-6);
    expect(scale(tile)).toBeGreaterThanOrEqual(TILE_PRESS_SCALE - 1e-9);
    expect(scale(tile)).toBeLessThanOrEqual(TILE_PRESS_SCALE * 1.06 + 1e-9);
    page.fire("pointerup", { target: item, button: 0, isPrimary: true, pointerType: "touch" });
    page.screen.advance(1000);
    expect(Math.abs(rotate(tile))).toBeLessThanOrEqual(3 + 1e-6);
    expect(scale(tile)).toBeGreaterThanOrEqual(1 - 1e-9);
    // A press that is taken from the pointer lets it go too.
    page.fire("pointerdown", { target: item, button: 0, isPrimary: true, pointerType: "mouse" });
    page.screen.advance(1000);
    expect(scale(tile)).toBeLessThan(1);
    page.fire("pointercancel", { target: item, pointerType: "mouse" });
    page.screen.advance(1000);
    expect(scale(tile)).toBeGreaterThanOrEqual(1 - 1e-9);
    // No press of the other buttons, nor of a pointer that is not the primary one.
    page.fire("pointerdown", { target: item, button: 2, isPrimary: true, pointerType: "mouse" });
    page.fire("pointerdown", { target: item, button: 0, isPrimary: false, pointerType: "touch" });
    page.screen.advance(1000);
    expect(scale(tile)).toBeGreaterThanOrEqual(1 - 1e-9);
    page.screen.restsIn();
    expect(tile.style.scale).toBe("");
  });

  it("is awake for a moment as the keyboard comes to its row or presses a key on it", () => {
    const { item, tile } = living();
    page.screen.restsIn();
    expect(page.screen.waiting).toBe(false);
    // A focus that the pointer gave is no touch of the keyboard.
    page.fire("focusin", { target: item });
    expect(page.screen.waiting).toBe(false);
    item.focusVisible = true;
    page.fire("focusin", { target: item });
    expect(page.screen.waiting).toBe(true);
    page.screen.advance(300);
    expect(scale(tile)).toBeGreaterThan(1);
    page.screen.restsIn();
    page.fire("keydown", { target: item, key: "Enter" });
    expect(page.screen.waiting).toBe(true);
    expect(page.screen.restsIn()).toBeLessThan(WEB_TAIL + 500);
  });

  it("is touched again by the page that is scrolled while it is awake, and not woken by it where it is at rest", () => {
    const { item, tile } = living();
    // Its entrance is over, and a key touches it: it is awake for the tail of a touch.
    page.screen.advance(AVATAR_ENTRANCE + 400);
    item.focusVisible = true;
    page.fire("focusin", { target: item });
    expect(page.screen.waiting).toBe(true);
    page.screen.advance(2000);
    page.fire("wheel", { target: page.doc.body });
    page.screen.advance(100);
    const before = page.screen.restsIn()!;
    // The tail began again with the scroll: it lasts as long as a tail does, from there.
    expect(before).toBeGreaterThan(WEB_TAIL - 1500);
    expect(tile.style.scale).toBe("");
    page.fire("wheel", { target: page.doc.body });
    page.fire("scroll", { target: page.doc.body });
    expect(page.screen.waiting).toBe(false);
  });

  it("stops at once where the page is hidden or the window loses the focus, and goes on from where it was", () => {
    const { tile } = living();
    page.screen.advance(200);
    expect(page.screen.waiting).toBe(true);
    page.screen.hidden = true;
    page.screen.change();
    expect(page.screen.waiting).toBe(false);
    const frames = page.life.frames;
    expect(page.screen.advance(60_000)).toBe(0);
    expect(page.life.frames).toBe(frames);
    // The window comes back: what was settling goes on settling, and the time that it was away does not count.
    page.screen.hidden = false;
    page.screen.change();
    expect(page.screen.waiting).toBe(true);
    page.screen.advance(100);
    expect(scale(tile)).toBeGreaterThan(1);
    page.screen.blurred = true;
    page.screen.change();
    expect(page.screen.waiting).toBe(false);
    page.screen.blurred = false;
    page.screen.change();
    expect(page.screen.restsIn()).toBeLessThan(WEB_TAIL + 500);
  });

  it("is still for a person who asks for less motion: nothing moves, nothing is asked for, and what was drawn is as it was drawn", () => {
    const { item, tile } = living();
    page.screen.advance(400);
    expect(tile.style.scale).not.toBe("");
    reduce(true);
    page.screen.change();
    expect(page.screen.waiting).toBe(false);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    page.over(item);
    page.fire("pointerdown", { target: item, button: 0, isPrimary: true, pointerType: "mouse" });
    item.focusVisible = true;
    page.fire("focusin", { target: item });
    expect(page.screen.advance(5000)).toBe(0);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
  });

  it("is alive in the rows that say so, and in no other", () => {
    const list = page.list("projectList");
    const plain = page.row(list, "app", { alive: false });
    page.added(list);
    page.over(plain.item);
    page.fire("pointerdown", { target: plain.item, button: 0, isPrimary: true, pointerType: "mouse" });
    expect(page.life.tiles).toBe(0);
    expect(page.screen.waiting).toBe(false);
  });

  it("breathes in step with the others only where its name is the same: each tile is ahead of the clock by what its name makes it", () => {
    const list = page.list("projectList");
    const rows = [page.row(list, "app"), page.row(list, "docs"), page.row(list, "web")];
    page.added(list);
    page.screen.advance(300);
    const scales = rows.map(({ tile }) => scale(tile));
    expect(new Set(scales).size).toBeGreaterThan(1);
  });

  it("is put back as it was drawn where it leaves the view, and is awake again where it comes back", () => {
    page.uninstall();
    page = new Page({ intersections: true });
    const list = page.list("projectList");
    const { tile } = page.row(list, "app");
    page.added(list);
    expect(page.screen.waiting).toBe(false);
    page.seen(tile, true);
    page.screen.advance(300);
    expect(tile.style.scale).not.toBe("");
    page.seen(tile, false);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    expect(page.life.tiles).toBe(0);
    page.seen(tile, true);
    page.screen.advance(300);
    expect(tile.style.scale).not.toBe("");
  });

  it("is let go of where its row goes: the page does not hold what it no longer shows", () => {
    const { wrapper, item, tile } = living();
    page.over(item);
    page.screen.advance(300);
    expect(page.life.tiles).toBe(1);
    wrapper.remove();
    page.screen.advance(100);
    expect(page.life.tiles).toBe(0);
    expect(page.screen.restsIn()).not.toBeNull();
    expect(tile.isConnected).toBe(false);
  });

  // A tile that rests leaned out asks for no frame, and the frame is what finds that its row is gone (`paint`): the page kept the tile, and the
  // row that it holds, until the next touch. The observer of the page is told that the row went, and lets the tile go then.
  describe("where it rests leaned out", () => {
    const resting = () => {
      const list = page.list("projectList");
      const row = page.row(list, "app");
      page.added(list);
      page.screen.restsIn();
      page.over(row.item);
      // The tail of the touch is over: the tile is leaned out and still, and no frame is asked for.
      page.screen.restsIn();
      expect(page.life.tiles).toBe(1);
      expect(page.screen.waiting).toBe(false);
      expect(row.tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
      return { list, ...row };
    };

    it("is let go of at once where its row goes with no pointerout, though no frame is asked for to find it", () => {
      const { list, wrapper, tile } = resting();
      wrapper.remove();
      page.went(list, wrapper);
      expect(page.life.tiles).toBe(0);
      expect(page.life.knows(asElement(tile))).toBe(false);
      expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
      expect(page.screen.waiting).toBe(false);
    });

    it("is let go of where what holds its row goes, with every other row that it holds: the list is taken from the page", () => {
      const list = page.list("projectList");
      const rows = [page.row(list, "app"), page.row(list, "docs"), page.row(list, "web")];
      page.added(list);
      page.screen.restsIn();
      for (const { item } of rows) page.over(item);
      page.screen.restsIn();
      expect(page.life.tiles).toBe(3);
      list.remove();
      page.went(page.doc.body, list);
      expect(rows.map(({ tile }) => page.life.knows(asElement(tile)))).toEqual([false, false, false]);
      expect(page.life.tiles).toBe(0);
    });

    // The page does not show the tile of a row that went, which is the tile that the browser says is in view again where it is: the shake of a
    // project that begins to miss tools is for a tile that is shown.
    it("is not a tile that is shown any more: a row that came back and began to miss tools shakes as its tile is seen, and not before", () => {
      page.uninstall();
      page = new Page({ intersections: true });
      const list = page.list("projectList");
      const row = page.row(list, "app");
      page.added(list);
      page.seen(row.tile, true);
      row.wrapper.remove();
      page.went(list, row.wrapper);
      list.append(row.wrapper);
      page.came(list, row.wrapper);
      row.item.setAttribute("data-missing", "true");
      page.attribute(row.item, "data-missing", null);
      expect(row.tile.animations).toHaveLength(0);
      page.seen(row.tile, true);
      expect(row.tile.animations).toHaveLength(1);
    });

    it("is kept where its row only moved in the list, which the observer tells as a removal and an addition together", () => {
      const list = page.list("projectList");
      const first = page.row(list, "app");
      const second = page.row(list, "docs");
      page.added(list);
      page.screen.restsIn();
      page.over(first.item);
      page.screen.restsIn();
      expect(page.life.knows(asElement(first.tile))).toBe(true);
      // The first row goes after the second: it is in the page again when the observer is told.
      list.append(first.wrapper);
      page.batch([
        { type: "childList", target: list, addedNodes: [], removedNodes: [first.wrapper], nextSibling: second.wrapper },
        { type: "childList", target: list, addedNodes: [first.wrapper], removedNodes: [] },
      ]);
      expect(page.life.knows(asElement(first.tile))).toBe(true);
      expect(first.tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    });

    it("leaves the tiles of the rows that stay as they are", () => {
      const list = page.list("projectList");
      const gone = page.row(list, "app");
      const stays = page.row(list, "docs");
      page.added(list);
      page.screen.restsIn();
      page.over(gone.item);
      page.over(stays.item);
      page.screen.restsIn();
      expect(page.life.tiles).toBe(2);
      gone.wrapper.remove();
      page.went(list, gone.wrapper, stays.wrapper);
      expect(page.life.knows(asElement(gone.tile))).toBe(false);
      expect(page.life.knows(asElement(stays.tile))).toBe(true);
      expect(stays.tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    });
  });

  it("is let go of by a pointer that is no longer over its row, which the row did not say as it was drawn again", () => {
    const { item, tile } = living();
    page.screen.restsIn();
    page.over(item);
    page.screen.advance(1000);
    expect(tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    // The row is drawn again under a pointer that has gone: no pointerout is told, and the style says that nothing is hovered.
    item.hover = false;
    page.screen.advance(1500);
    expect(tile.style.translate).toBe("0 0px");
    expect(page.screen.restsIn()).toBeLessThan(WEB_TAIL + 500);
  });

  it("asks for no more than one frame at a time, and none that the screen draws too soon", () => {
    living();
    const asked = page.screen.requested;
    // The entrance, which is all that it is awake for, and a little more.
    page.screen.advance(AVATAR_ENTRANCE + 400);
    // A frame is asked for as one is drawn: sixty a second at most, with no timer of its own.
    expect(page.screen.requested - asked).toBeLessThanOrEqual(64);
    expect(page.life.frames).toBeGreaterThan(30);
  });
});

// The large tile at the head of the page of a project is alive by itself (headTile of ui.ts): the desktop's tile that is in no row follows the pointer
// over itself (pages/living.go, Tile), is awake for its entrance, leans out while the pointer is over it and rests after the tail of its last touch.
// It has no row to be pressed or to be touched by the keyboard, and where its project misses tools it does not shake.
describe("the tile at the head of the page of a project", () => {
  /** The head of a page: the tile, which is alive by itself, what is beside it (the name and the buttons), drawn in the page. */
  const head = (name = "app") => {
    const detail = page.node("div", "detail");
    const bar = page.node("div", "detailhead", detail);
    const tile = page.node("span", "ptile av-p lg", bar, { "data-living": "" });
    tile.text = name.slice(0, 1).toUpperCase();
    const title = page.node("div", "headtext", bar);
    const refresh = page.node("button", "iconbtn", bar);
    page.added(detail);
    return { detail, bar, tile, title, refresh };
  };
  const scale = (tile: FakeNode) => number(tile.style.scale);

  it("breathes as its page shows it, for its entrance, which has no tail after it, and then asks for no frame at all", () => {
    const { tile } = head();
    expect(page.screen.waiting).toBe(true);
    page.screen.advance(300);
    expect(scale(tile)).toBeGreaterThan(1);
    expect(scale(tile)).toBeLessThanOrEqual(1.06 + 1e-9);
    const rested = page.screen.restsIn()!;
    // As long as the entrance of an avatar, which the tile of a row has too, and not the tail of a touch after it.
    expect(rested).toBeGreaterThan(AVATAR_ENTRANCE - 300 - 100);
    expect(rested).toBeLessThan(AVATAR_ENTRANCE - 300 + 100);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    expect(page.life.tiles).toBe(0);
    expect(page.life.scheduled).toBe(false);
    const frames = page.life.frames;
    const asked = page.screen.requested;
    expect(page.screen.advance(120_000)).toBe(0);
    expect(page.life.frames).toBe(frames);
    expect(page.screen.requested).toBe(asked);
  });

  it("is awake as the pointer comes onto the tile and while it moves over it, and leans out: it rises by LIFT_RISE and grows by TILE_LEAN_SCALE", () => {
    const { tile } = head();
    page.screen.restsIn();
    page.over(tile);
    page.screen.advance(1000);
    expect(tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    expect(scale(tile)).toBeGreaterThanOrEqual(1 + TILE_LEAN_SCALE - 1e-9);
    expect(scale(tile)).toBeLessThanOrEqual((1 + TILE_LEAN_SCALE) * 1.06 + 1e-9);
    // A pointer that moves over it keeps it awake for as long as it moves, at the rate of 60 frames a second.
    let drawn = 0;
    for (let moved = 0; moved < 30_000; moved += 100) {
      page.move(tile);
      drawn += page.screen.advance(100);
    }
    expect(drawn).toBeGreaterThan(1500);
    expect(page.screen.waiting).toBe(true);
    // The pointer leaves: it goes back, and rests after the tail.
    page.out(tile);
    page.screen.advance(1000);
    expect(tile.style.translate).toBe("0 0px");
    expect(page.screen.restsIn()).toBeLessThan(WEB_TAIL + 500);
    expect(tile.style.scale).toBe("");
    expect(page.life.scheduled).toBe(false);
  });

  it("rests after the tail with the pointer still over it, leaned out and still, and asks for no frame, whatever the time that passes", () => {
    const { tile } = head();
    page.screen.restsIn();
    page.over(tile);
    page.screen.advance(1000);
    expect(page.screen.waiting).toBe(true);
    const rested = page.screen.restsIn()!;
    // The tail of one touch, and not a moment longer: the pointer is where it came, and no pointerout is told.
    expect(rested).toBeGreaterThan(WEB_TAIL - 2000);
    expect(rested).toBeLessThan(WEB_TAIL + 500);
    expect(tile.hover).toBe(true);
    expect(tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    expect(tile.style.scale).toBe(String(1 + TILE_LEAN_SCALE));
    expect(page.life.tiles).toBe(1);
    expect(page.life.scheduled).toBe(false);
    const frames = page.life.frames;
    const asked = page.screen.requested;
    expect(page.screen.advance(120_000)).toBe(0);
    expect(page.life.frames).toBe(frames);
    expect(page.screen.requested).toBe(asked);
    // A move over it touches it again, and it rests again after a tail of its own, leaned out as before.
    page.move(tile);
    expect(page.screen.waiting).toBe(true);
    expect(page.screen.restsIn()).toBeLessThan(WEB_TAIL + 500);
    expect(tile.style.translate).toBe(`0 ${-LIFT_RISE}px`);
    expect(page.screen.advance(60_000)).toBe(0);
  });

  it("goes back where the pointer leaves it after the tail, and rests again as it is back", () => {
    const { tile } = head();
    page.screen.restsIn();
    page.over(tile);
    page.screen.restsIn();
    expect(page.life.scheduled).toBe(false);
    page.screen.advance(60_000);
    page.out(tile);
    expect(page.screen.waiting).toBe(true);
    const back = page.screen.restsIn()!;
    expect(back).toBeLessThan(2000);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    expect(page.life.tiles).toBe(0);
    expect(page.screen.advance(60_000)).toBe(0);
  });

  it("is touched by the pointer that is over the tile and by none that is over what is beside it in the head, nor by a finger", () => {
    const { tile, title, refresh } = head();
    page.screen.restsIn();
    page.over(title);
    page.move(title);
    page.over(refresh);
    page.move(refresh);
    page.over(tile, { pointerType: "touch" });
    page.move(tile, { pointerType: "touch" });
    page.screen.advance(1000);
    expect(page.screen.waiting).toBe(false);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    expect(page.life.tiles).toBe(0);
  });

  it("is not pressed with a row, for it has none: a press on it neither sinks it nor wakes it", () => {
    const { tile } = head();
    page.screen.restsIn();
    page.fire("pointerdown", { target: tile, button: 0, isPrimary: true, pointerType: "mouse" });
    page.screen.advance(1000);
    expect(page.screen.waiting).toBe(false);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    page.fire("pointerup", { target: tile, button: 0, isPrimary: true, pointerType: "mouse" });
    page.screen.advance(1000);
    expect(page.screen.waiting).toBe(false);
  });

  it("is not touched by the keyboard, which is never on a tile that is no control, and not by the keys that are pressed on what is beside it", () => {
    const { tile, refresh } = head();
    page.screen.restsIn();
    refresh.focusVisible = true;
    page.fire("focusin", { target: refresh });
    page.fire("keydown", { target: refresh, key: "Enter" });
    page.screen.advance(1000);
    expect(page.screen.waiting).toBe(false);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
  });

  it("does not shake, whatever its project misses: the page says that in words, and the tile is alive for its touch alone", () => {
    const { tile } = head();
    page.screen.restsIn();
    expect(tile.animations).toHaveLength(0);
  });

  it("stops at once where the page is hidden or the window loses the focus, and goes on from where it was", () => {
    const { tile } = head();
    page.screen.advance(200);
    expect(page.screen.waiting).toBe(true);
    page.screen.hidden = true;
    page.screen.change();
    expect(page.screen.waiting).toBe(false);
    const frames = page.life.frames;
    expect(page.screen.advance(60_000)).toBe(0);
    expect(page.life.frames).toBe(frames);
    page.screen.hidden = false;
    page.screen.change();
    expect(page.screen.waiting).toBe(true);
    page.screen.advance(100);
    expect(scale(tile)).toBeGreaterThan(1);
    page.screen.blurred = true;
    page.screen.change();
    expect(page.screen.waiting).toBe(false);
    page.screen.blurred = false;
    page.screen.change();
    expect(page.screen.restsIn()).toBeLessThan(WEB_TAIL + 500);
  });

  it("is still for a person who asks for less motion: nothing moves, nothing is asked for, and what was drawn is as it was drawn", () => {
    const { tile } = head();
    page.screen.advance(400);
    expect(tile.style.scale).not.toBe("");
    reduce(true);
    page.screen.change();
    expect(page.screen.waiting).toBe(false);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    page.over(tile);
    page.move(tile);
    expect(page.screen.advance(5000)).toBe(0);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
  });

  it("is not alive for a person who asked for less motion before the page was drawn: it comes still", () => {
    reduce(true);
    const { tile } = head();
    expect(page.screen.waiting).toBe(false);
    page.over(tile);
    expect(page.screen.advance(5000)).toBe(0);
    expect(page.life.tiles).toBe(0);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
  });

  it("is awake for its entrance again for the tile of another project, which the page draws anew for each project", () => {
    const first = head("app");
    page.screen.restsIn();
    expect(first.tile.style.scale).toBe("");
    // The page of another project: its tile is a new element, which the page sees come.
    first.detail.remove();
    const second = head("web");
    expect(page.screen.waiting).toBe(true);
    page.screen.advance(300);
    expect(scale(second.tile)).toBeGreaterThan(1);
    expect(page.screen.restsIn()).not.toBeNull();
    expect(second.tile.style.scale).toBe("");
  });

  it("is put back as it was drawn where it leaves the view, and is awake again where it comes back", () => {
    page.uninstall();
    page = new Page({ intersections: true });
    const { tile } = head();
    expect(page.screen.waiting).toBe(false);
    page.seen(tile, true);
    page.screen.advance(300);
    expect(tile.style.scale).not.toBe("");
    page.seen(tile, false);
    expect([tile.style.scale, tile.style.rotate, tile.style.translate]).toEqual(["", "", ""]);
    expect(page.life.tiles).toBe(0);
    page.seen(tile, true);
    page.screen.advance(300);
    expect(tile.style.scale).not.toBe("");
  });

  it("is let go of where its page goes: the page does not hold what it no longer shows", () => {
    const { detail, tile } = head();
    page.over(tile);
    page.screen.advance(300);
    expect(page.life.tiles).toBe(1);
    detail.remove();
    page.screen.advance(100);
    expect(page.life.tiles).toBe(0);
    expect(page.screen.restsIn()).not.toBeNull();
  });
});

describe("the version of a tool", () => {
  type Made = { _$litDirective$: new (info: PartInfo) => Directive; values: unknown[] };
  const update = (host: FakeNode, text: string) => {
    const made = rolled(text) as unknown as Made;
    const one = new made._$litDirective$({ type: PartType.ELEMENT } as PartInfo);
    return one.update({ element: host } as unknown as ElementPart, made.values as never);
  };
  const played = (node: FakeNode): number => node.animations.length + node.children.reduce((sum, child) => sum + played(child), 0);

  it("rolls to the one that replaces it, the places that change and no other, and holds nothing else", () => {
    const host = page.node("span", "ver");
    update(host, "22.21.0");
    expect(count(asElement(host), "22.21.0").text).toBe("22.21.0");
    expect(played(host)).toBe(0);
    update(host, "22.21.1");
    expect(count(asElement(host), "22.21.1").text).toBe("22.21.1");
    // One place changes, so that one rolls: the old digit goes out and the new one comes in.
    expect(played(host)).toBe(2);
    // A version that is drawn again as it was does not roll.
    update(host, "22.21.1");
    expect(played(host)).toBe(2);
  });

  it("is in place at once for a person who asks for less motion", () => {
    const host = page.node("span", "ver");
    update(host, "20");
    reduce(true);
    update(host, "22");
    expect(count(asElement(host), "22").text).toBe("22");
    expect(played(host)).toBe(0);
  });

  it("belongs on an element, which is where the page binds it", () => {
    const made = rolled("22") as unknown as Made;
    expect(() => new made._$litDirective$({ type: PartType.CHILD } as PartInfo)).toThrow(/element/);
  });
});

describe("the page of the projects", () => {
  it("installs once, and puts everything away as it is taken apart", () => {
    const attached = page.doc.listeners.length + page.win.listeners.length;
    expect(attached).toBeGreaterThan(0);
    expect(FakeMutations.made[0].watched.size).toBe(1);
    page.uninstall();
    expect(page.doc.listeners).toHaveLength(0);
    expect(page.win.listeners).toHaveLength(0);
    expect(FakeMutations.made[0].disconnected).toBe(true);
    // A new one is made for the next test, and the one that was taken apart is left as it is.
    page = new Page();
  });

  it("finds what is on the page as it is installed, as a page that is built before the script is", () => {
    page.uninstall();
    const late = new FakeDocument();
    const wrapper = late.createElement("div");
    wrapper.className = "nrow";
    const list = late.createElement("div");
    list.id = "projectList";
    list.append(wrapper);
    late.body.append(list);
    const clip = late.createElement("div");
    wrapper.append(clip);
    const item = late.createElement("div");
    item.setAttribute("data-living", "");
    clip.append(item);
    const tile = late.createElement("span");
    tile.className = "ptile";
    item.append(tile);
    const screen = new Screen();
    FakeMutations.made = [];
    const installed = installProjects(late as unknown as Document, { host: screen.host });
    expect(screen.waiting).toBe(true);
    screen.advance(300);
    expect(tile.style.scale).not.toBe("");
    expect(wrapper.animations).toHaveLength(1);
    installed.uninstall();
    page = new Page();
  });

  it("waits for the document to load before it looks at it", () => {
    page.uninstall();
    const loading = new FakeDocument();
    loading.readyState = "loading";
    FakeMutations.made = [];
    const installed = installProjects(loading as unknown as Document, { host: new Screen().host });
    expect(FakeMutations.made).toHaveLength(1);
    expect(FakeMutations.made[0].watched.size).toBe(0);
    loading.call("DOMContentLoaded", {}, false);
    expect(FakeMutations.made[0].watched.size).toBe(1);
    installed.uninstall();
    page = new Page();
  });

  it("is made with the clock of the page where none is given, and with the observers that the window has", () => {
    page.uninstall();
    const bare = new FakeDocument();
    bare.defaultView.MutationObserver = undefined;
    const installed = installProjects(bare as unknown as Document);
    expect(installed.life.tiles).toBe(0);
    installed.uninstall();
    page = new Page();
  });
});

describe("the constants of the motion", () => {
  it("are the sizes of the entrance that the page has: the burst of an avatar, and the burst that a region has at most", () => {
    expect(AVATAR_ENTRANCE).toBeLessThanOrEqual(ENTRANCE_BURST);
    expect(WEB_TAIL).toBe(8000);
  });
});
