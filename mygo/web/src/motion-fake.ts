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

// A page of elements for the tests of the motion of the frame, which have no browser: elements that keep the animations that they
// were asked to play, with the little of the DOM that the motions read and write (the selectors of the rail, the page and the
// palette, boxes that a test sets, listeners that a test fires), and helpers that read the keyframes of an animation as the
// browser draws them, frame after frame. Only tests import it.

import type { AwakeHost } from "./awake";

export const FRAME = 1000 / 60;

/** What the browser would play, as the fake element kept it: the animation that a motion gave back, read by its keyframes. */
export const played = (animation: Animation | undefined): FakeAnimation => animation as unknown as FakeAnimation;

export class FakeAnimation {
  currentTime: number | null = 0;
  onfinish: (() => void) | null = null;
  oncancel: (() => void) | null = null;
  playState: "running" | "finished" | "idle" = "running";

  constructor(
    readonly node: FakeNode,
    readonly keyframes: Keyframe[],
    readonly options: KeyframeAnimationOptions,
  ) {}

  cancel(): void {
    if (this.playState !== "running") return;
    this.playState = "idle";
    this.node.playing = this.node.playing.filter((animation) => animation !== this);
    this.oncancel?.();
  }

  /** Lets the animation run to its end, as the browser does when its time is over. */
  finish(): void {
    if (this.playState !== "running") return;
    this.playState = "finished";
    this.currentTime = (this.options.delay ?? 0) + (this.options.duration as number);
    this.node.playing = this.node.playing.filter((animation) => animation !== this);
    this.onfinish?.();
  }
}

type Listener = (event: unknown) => void;

interface Part {
  combinator: " " | ">" | "";
  tag: string;
  id: string;
  classes: string[];
  attributes: [string, string | null][];
  scope: boolean;
  any: boolean;
}

/** Splits a selector into its compound parts and the combinators between them. */
function parse(selector: string): Part[] {
  const parts: Part[] = [];
  const text = selector.trim().replace(/\s*>\s*/g, " > ");
  let combinator: Part["combinator"] = "";
  for (const token of text.split(/\s+/)) {
    if (token === ">") {
      combinator = ">";
      continue;
    }
    const part: Part = { combinator: parts.length === 0 ? "" : combinator || " ", tag: "", id: "", classes: [], attributes: [], scope: false, any: false };
    let rest = token;
    if (rest.startsWith(":scope")) {
      part.scope = true;
      rest = rest.slice(6);
    }
    const attribute = /\[([\w-]+)(?:="([^"]*)")?\]/g;
    let found: RegExpExecArray | null;
    while ((found = attribute.exec(rest))) part.attributes.push([found[1], found[2] ?? null]);
    rest = rest.replace(attribute, "");
    if (rest === "*") part.any = true;
    else {
      const head = /^[\w-]+/.exec(rest);
      if (head) part.tag = head[0];
      for (const id of rest.matchAll(/#([\w-]+)/g)) part.id = id[1];
      for (const name of rest.matchAll(/\.([\w-]+)/g)) part.classes.push(name[1]);
    }
    parts.push(part);
    combinator = "";
  }
  return parts;
}

export class FakeNode {
  nodeType = 1;
  id = "";
  classes = new Set<string>();
  attributes = new Map<string, string>();
  style: Record<string, string> & { setProperty(name: string, value: string): void; removeProperty(name: string): void } = Object.assign({} as Record<string, string>, {
    setProperty: (name: string, value: string) => void (this.style[name] = value),
    removeProperty: (name: string) => void delete this.style[name],
  });
  dataset: Record<string, string> = {};
  children: FakeNode[] = [];
  parentElement: FakeNode | null = null;
  text = "";
  value = "";
  hidden = false;
  inert = false;
  box = { left: 0, top: 0, width: 0, height: 0 };
  scrollTop = 0;
  clientHeight = 0;
  scrollHeight = 0;
  /** Everything that was asked of it to play, and what is playing. */
  animations: FakeAnimation[] = [];
  playing: FakeAnimation[] = [];
  listeners = new Map<string, Listener[]>();
  /** What querySelector cannot say for itself: the selector that it matches that no class or id says (`:hover`). */
  hover = false;
  detached = false;

  constructor(
    readonly ownerDocument: FakeDocument,
    readonly tag = "div",
  ) {}

  get isConnected(): boolean {
    for (let at: FakeNode | null = this; at; at = at.parentElement) if (at === this.ownerDocument.root) return !this.detached;
    return false;
  }

  get className(): string {
    return [...this.classes].join(" ");
  }

  set className(value: string) {
    this.classes = new Set(value.split(/\s+/).filter(Boolean));
  }

  get classList() {
    return {
      add: (...names: string[]) => names.forEach((name) => this.classes.add(name)),
      remove: (...names: string[]) => names.forEach((name) => this.classes.delete(name)),
      contains: (name: string) => this.classes.has(name),
      toggle: (name: string, force?: boolean) => {
        const on = force ?? !this.classes.has(name);
        if (on) this.classes.add(name);
        else this.classes.delete(name);
        return on;
      },
    };
  }

  get textContent(): string {
    return this.children.length > 0 ? this.children.map((child) => child.textContent).join("") : this.text;
  }

  set textContent(value: string) {
    for (const child of this.children) child.parentElement = null;
    this.children = [];
    this.text = value;
  }

  setAttribute(name: string, value: string): void {
    this.attributes.set(name, value);
    if (name === "id") this.id = value;
    if (name === "class") this.className = value;
  }

  getAttribute(name: string): string | null {
    return this.attributes.get(name) ?? null;
  }

  append(...nodes: FakeNode[]): void {
    for (const node of nodes) {
      node.remove();
      node.parentElement = this;
      this.children.push(node);
    }
  }

  appendChild(node: FakeNode): void {
    this.append(node);
  }

  prepend(...nodes: FakeNode[]): void {
    for (const node of [...nodes].reverse()) {
      node.remove();
      node.parentElement = this;
      this.children.unshift(node);
    }
  }

  after(node: FakeNode): void {
    const parent = this.parentElement;
    if (!parent) return;
    node.remove();
    node.parentElement = parent;
    parent.children.splice(parent.children.indexOf(this) + 1, 0, node);
  }

  remove(): void {
    if (this.parentElement) this.parentElement.children = this.parentElement.children.filter((child) => child !== this);
    this.parentElement = null;
  }

  get firstElementChild(): FakeNode | null {
    return this.children[0] ?? null;
  }

  cloneNode(deep = false): FakeNode {
    const copy = new FakeNode(this.ownerDocument, this.tag);
    copy.id = this.id;
    copy.classes = new Set(this.classes);
    copy.attributes = new Map(this.attributes);
    copy.dataset = { ...this.dataset };
    copy.box = { ...this.box };
    copy.text = this.text;
    copy.value = this.value;
    if (deep) for (const child of this.children) copy.append(child.cloneNode(true));
    return copy;
  }

  addEventListener(type: string, listener: Listener): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }

  removeEventListener(type: string, listener: Listener): void {
    this.listeners.set(type, (this.listeners.get(type) ?? []).filter((other) => other !== listener));
  }

  dispatch(type: string, event: Record<string, unknown> = {}): void {
    for (const listener of [...(this.listeners.get(type) ?? [])]) listener({ target: this, currentTarget: this, ...event });
  }

  listenerCount(): number {
    let count = 0;
    for (const list of this.listeners.values()) count += list.length;
    return count;
  }

  animate(keyframes: Keyframe[], options: KeyframeAnimationOptions): FakeAnimation {
    const animation = new FakeAnimation(this, keyframes, options);
    this.animations.push(animation);
    this.playing.push(animation);
    return animation;
  }

  getBoundingClientRect(): DOMRect {
    const { left, top, width, height } = this.box;
    return { left, top, width, height, right: left + width, bottom: top + height, x: left, y: top } as DOMRect;
  }

  private matchesPart(part: Part, scope: FakeNode | null): boolean {
    if (part.scope) return this === scope;
    if (part.tag && this.tag !== part.tag) return false;
    if (part.id && this.id !== part.id) return false;
    for (const name of part.classes) if (!this.classes.has(name)) return false;
    for (const [name, value] of part.attributes) {
      const have = name === "hidden" ? (this.hidden ? "" : null) : this.attributes.get(name);
      if (value === null ? have === null || have === undefined : have !== value) return false;
    }
    return true;
  }

  private matchesFrom(parts: Part[], index: number, scope: FakeNode | null): boolean {
    if (!this.matchesPart(parts[index], scope) && !parts[index].any) return false;
    if (index === 0) return true;
    const combinator = parts[index].combinator;
    if (combinator === ">") return !!this.parentElement && this.parentElement.matchesFrom(parts, index - 1, scope);
    for (let at = this.parentElement; at; at = at.parentElement) if (at.matchesFrom(parts, index - 1, scope)) return true;
    return false;
  }

  matches(selector: string, scope: FakeNode | null = null): boolean {
    return selector.split(",").some((one) => {
      const parts = parse(one);
      return parts.length > 0 && this.matchesFrom(parts, parts.length - 1, scope);
    });
  }

  closest(selector: string): FakeNode | null {
    for (let at: FakeNode | null = this; at; at = at.parentElement) if (at.matches(selector)) return at;
    return null;
  }

  private descend(): FakeNode[] {
    return this.children.flatMap((child) => [child, ...child.descend()]);
  }

  querySelectorAll(selector: string): FakeNode[] {
    return this.descend().filter((node) => node.matches(selector, this));
  }

  querySelector(selector: string): FakeNode | null {
    return this.querySelectorAll(selector)[0] ?? null;
  }

  focus(): void {}
}

export class FakeDocument {
  readonly root = new FakeNode(this, "html");
  readonly body = new FakeNode(this, "body");
  readonly documentElement = this.root;
  private listeners = new Map<string, Listener[]>();

  constructor() {
    this.root.append(this.body);
  }

  createElement(tag: string): FakeNode {
    return new FakeNode(this, tag);
  }

  getElementById(id: string): FakeNode | null {
    return this.root.querySelectorAll("#" + id)[0] ?? null;
  }

  addEventListener(type: string, listener: Listener): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }

  removeEventListener(type: string, listener: Listener): void {
    this.listeners.set(type, (this.listeners.get(type) ?? []).filter((other) => other !== listener));
  }

  fire(type: string, event: Record<string, unknown> = {}): void {
    for (const listener of [...(this.listeners.get(type) ?? [])]) listener(event);
  }
}

/** A new element of the page, with the classes and the box that the test gives it, in its parent if it has one. */
export function node(page: FakeDocument, tag: string, classes = "", box?: Partial<FakeNode["box"]>, parent?: FakeNode): FakeNode {
  const made = page.createElement(tag);
  made.className = classes;
  if (box) made.box = { left: 0, top: 0, width: 0, height: 0, ...box };
  parent?.append(made);
  return made;
}

// ---------------------------------------------------------------------------------------------------------------------
// Reading what plays

const numbers = (value: unknown): number[] => (String(value).match(/-?\d+(?:\.\d+)?(?:e-?\d+)?/g) ?? []).map(Number);

/** The numbers of a property of a keyframe: its first, for `left`, `opacity` and the like; those of a transform in order, such as translate(x, y) scale(s). */
export function numbersOf(keyframe: Keyframe, property: string): number[] {
  return numbers((keyframe as Record<string, unknown>)[property]);
}

/**
 * The value that a number of a property has `ms` milliseconds after the animation set off (its delay not counted), as the browser
 * draws it: linear between keyframes. `part` is the place of the number among those of the property (the y of a translate is 1).
 */
export function at(animation: FakeAnimation, property: string, ms: number, part = 0): number {
  const duration = animation.options.duration as number;
  const offset = Math.min(Math.max(ms / duration, 0), 1);
  const read = (keyframe: Keyframe) => numbersOf(keyframe, property)[part];
  const keyframes = animation.keyframes;
  for (let i = 1; i < keyframes.length; i++) {
    const from = keyframes[i - 1].offset as number;
    const to = keyframes[i].offset as number;
    if (offset <= to) return read(keyframes[i - 1]) + (read(keyframes[i]) - read(keyframes[i - 1])) * ((offset - from) / (to - from || 1));
  }
  return read(keyframes[keyframes.length - 1]);
}

/** The values that a number of a property has frame after frame, from the frame that it sets off in to its end. */
export function walk(animation: FakeAnimation, property: string, part = 0): number[] {
  const duration = animation.options.duration as number;
  const values: number[] = [];
  for (let ms = 0; ms < duration + FRAME; ms += FRAME) values.push(at(animation, property, ms, part));
  return values;
}

/** The first and the last keyframe. */
export const ends = (animation: FakeAnimation): [Keyframe, Keyframe] => [animation.keyframes[0], animation.keyframes[animation.keyframes.length - 1]];

// ---------------------------------------------------------------------------------------------------------------------
// The screen

/** The screen: the frames that the page asks for, the page that is shown or hidden, and the motion that the person asks for. */
export class Screen {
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

/** The timers of a page, which a test runs by hand: what was asked for, and nothing that was not. */
export class Timers {
  time = 0;
  private next = 1;
  private pending = new Map<number, { at: number; run: () => void }>();

  set = (run: () => void, ms: number): number => {
    const id = this.next++;
    this.pending.set(id, { at: this.time + ms, run });
    return id;
  };

  clear = (id: number): void => {
    this.pending.delete(id);
  };

  get count(): number {
    return this.pending.size;
  }

  /** Lets `ms` pass, and runs what falls due in the order of its time. */
  advance(ms: number): void {
    const end = this.time + ms;
    for (;;) {
      const due = [...this.pending.entries()].filter(([, timer]) => timer.at <= end).sort((a, b) => a[1].at - b[1].at)[0];
      if (!due) break;
      this.time = due[1].at;
      this.pending.delete(due[0]);
      due[1].run();
    }
    this.time = end;
  }
}
