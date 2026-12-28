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

// Elements for the tests of what the overview does when it is drawn (overview-motion.ts, calm.ts, icon-turn.ts), which have no browser:
// they keep the animations that they were asked to play, the listeners that were put on them and the styles that were set, with the
// little of the DOM that these read; and a screen that gives the frames and the visibility of the page. Only tests import it.

import type { AwakeHost } from "./awake";

type Listener = (event: unknown) => void;

export class FakeAnimation {
  currentTime: number | null = 0;
  onfinish: (() => void) | null = null;
  state: "running" | "finished" | "cancelled" = "running";
  /** What a page of a browser says of the effect of an animation, for the animations that something else played. */
  effect: unknown = null;

  constructor(
    readonly node: FakeEl,
    readonly keyframes: Keyframe[],
    readonly options: KeyframeAnimationOptions,
  ) {}

  cancel(): void {
    if (this.state !== "running") return;
    this.state = "cancelled";
    this.node.playing = this.node.playing.filter((animation) => animation !== this);
  }

  /** Lets the animation run to its end, as the browser does when its time is over. */
  finish(): void {
    if (this.state !== "running") return;
    this.state = "finished";
    this.currentTime = (this.options.delay ?? 0) + (this.options.duration as number);
    this.node.playing = this.node.playing.filter((animation) => animation !== this);
    this.onfinish?.();
  }
}

/** The selectors that the code under test asks an element about: a list of `#id`, `.class` and tag names, which an element matches if it is any of them. */
function matching(element: FakeEl, selector: string): boolean {
  return selector.split(",").some((one) => {
    const name = one.trim();
    if (name.startsWith("#")) return element.id === name.slice(1);
    if (name.startsWith(".")) return element.classes.has(name.slice(1));
    return name !== "" && element.tag === name;
  });
}

export class FakeEl {
  id = "";
  readonly classes = new Set<string>();
  dataset: Record<string, string> = {};
  attributes = new Map<string, string>();
  style: Record<string, string> & { setProperty(name: string, value: string): void; removeProperty(name: string): void } = Object.assign({} as Record<string, string>, {
    setProperty: (name: string, value: string) => void (this.style[name] = value),
    removeProperty: (name: string) => void delete this.style[name],
  });
  children: FakeEl[] = [];
  parent: FakeEl | null = null;
  /** Whether it is in the document, and whether a style draws it (a page that is left stays in the document, hidden). */
  attached = true;
  shown = true;
  box = { left: 0, top: 0, width: 100, height: 40 };
  /** Everything that was asked of it to play, and what is playing. */
  animations: FakeAnimation[] = [];
  playing: FakeAnimation[] = [];
  /** What an element that holds others answers to the selectors that it is asked: what the test sets. */
  found = new Map<string, FakeEl[]>();
  /** The animations that a page of a browser says that the subtree plays. */
  running: FakeAnimation[] = [];
  listeners = new Map<string, Set<Listener>>();
  /** The window and the document that it is in, where it has them. */
  ownerDocument: FakeDoc;

  constructor(
    page: FakeDoc,
    readonly tag = "div",
  ) {
    this.ownerDocument = page;
  }

  get isConnected(): boolean {
    return this.attached;
  }

  get parentElement(): FakeEl | null {
    return this.parent;
  }

  get className(): string {
    return [...this.classes].join(" ");
  }

  set className(value: string) {
    this.classes.clear();
    for (const name of value.split(/\s+/).filter(Boolean)) this.classes.add(name);
  }

  get classList() {
    return { contains: (name: string) => this.classes.has(name), add: (name: string) => void this.classes.add(name), remove: (name: string) => void this.classes.delete(name) };
  }

  get firstElementChild(): FakeEl | null {
    return this.children[0] ?? null;
  }

  append(...nodes: FakeEl[]): void {
    for (const node of nodes) {
      node.parent = this;
      this.children.push(node);
    }
  }

  matches(selector: string): boolean {
    return matching(this, selector);
  }

  querySelectorAll(selector: string): FakeEl[] {
    return this.found.get(selector) ?? [];
  }

  querySelector(selector: string): FakeEl | null {
    return this.querySelectorAll(selector)[0] ?? null;
  }

  getClientRects(): unknown[] {
    return this.shown ? [{}] : [];
  }

  getBoundingClientRect(): DOMRect {
    const { left, top, width, height } = this.box;
    return { left, top, width, height, right: left + width, bottom: top + height, x: left, y: top } as DOMRect;
  }

  getAnimations(): FakeAnimation[] {
    return this.running;
  }

  animate(keyframes: Keyframe[], options: KeyframeAnimationOptions): FakeAnimation {
    const animation = new FakeAnimation(this, keyframes, options);
    this.animations.push(animation);
    this.playing.push(animation);
    return animation;
  }

  addEventListener(type: string, listener: Listener): void {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type)!.add(listener);
  }

  removeEventListener(type: string, listener: Listener): void {
    this.listeners.get(type)?.delete(listener);
  }

  dispatch(type: string, event: Record<string, unknown> = {}): void {
    for (const listener of [...(this.listeners.get(type) ?? [])]) listener({ target: this, currentTarget: this, ...event });
  }

  listenerCount(): number {
    let count = 0;
    for (const set of this.listeners.values()) count += set.size;
    return count;
  }
}

/** A document and its window, which have the listeners that the keyboard and the wheel are heard by. */
export class FakeDoc {
  readonly defaultView: FakeEl = new FakeEl(this, "window");

  /** The listeners of the document itself. */
  readonly self = new FakeEl(this, "document");

  addEventListener(type: string, listener: Listener): void {
    this.self.addEventListener(type, listener);
  }

  removeEventListener(type: string, listener: Listener): void {
    this.self.removeEventListener(type, listener);
  }

  /** How many listeners the document and its window have. */
  listenerCount(): number {
    return this.self.listenerCount() + this.defaultView.listenerCount();
  }

  fire(type: string): void {
    this.self.dispatch(type);
  }
}

/** The screen: the frames that the page asks for, the page that is shown or hidden, and the motion that the person asks for. */
export class Screen {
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

  get watching(): number {
    return this.watchers.length;
  }

  /** Whether a frame is waiting for the screen. */
  get waiting(): boolean {
    return this.pending.size > 0;
  }

  /** Runs the screen for `ms` at 60 frames a second: each frame calls what was asked for. */
  run(ms: number): void {
    for (const end = this.time + ms; this.time < end; ) {
      this.time += 1000 / 60;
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

export const FRAME = 1000 / 60;

const numbers = (value: unknown): number[] => (String(value).match(/-?\d+(?:\.\d+)?(?:e-?\d+)?/g) ?? []).map(Number);

/** The numbers of a property of a keyframe, in order: such as the angle of `rotate(90deg)` or the y of `translateY(12px)`. */
export const numbersOf = (keyframe: Keyframe, property: string): number[] => numbers((keyframe as Record<string, unknown>)[property]);

/** The value that a number of a property has `ms` milliseconds after the animation set off (its delay not counted), as the browser draws it: linear between keyframes. */
export function at(animation: FakeAnimation, property: string, ms: number, part = 0): number {
  const duration = animation.options.duration as number;
  const offset = Math.min(Math.max(ms / duration, 0), 1);
  const read = (keyframe: Keyframe): number => numbersOf(keyframe, property)[part];
  const keyframes = animation.keyframes;
  for (let i = 1; i < keyframes.length; i++) {
    const from = keyframes[i - 1].offset as number;
    const to = keyframes[i].offset as number;
    if (offset <= to) return read(keyframes[i - 1]) + (read(keyframes[i]) - read(keyframes[i - 1])) * ((offset - from) / (to - from || 1));
  }
  return read(keyframes[keyframes.length - 1]);
}

/** The values that a number of a property has frame after frame, from the frame that the animation sets off in to its end. */
export function walk(animation: FakeAnimation, property: string, part = 0): number[] {
  const duration = animation.options.duration as number;
  const values: number[] = [];
  for (let ms = 0; ms < duration + FRAME; ms += FRAME) values.push(at(animation, property, ms, part));
  return values;
}
