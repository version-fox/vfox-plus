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

// The primitives of motion of the web interface, held to the springs and to the numbers of the desktop (mygo/ui/kit: breath_test.go,
// counter_test.go, stagger_test.go, lift_test.go, reorder_test.go). The page has no browser here: elements are the little that the
// primitives read and write, whose `animate` keeps what it was asked to play, and a motion is read as the browser plays it, by
// the value of its keyframes frame after frame.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SPRINGS, step, type Spring } from "./spring";
import { cssRules, declarations } from "./style-sheet";
import {
  BREATH_SCALE,
  BREATH_TURN,
  breath,
  breathPhase,
  Counter,
  count,
  enter,
  flip,
  LIFT_RISE,
  lift,
  numberGrows,
  position,
  ROLL_STEP,
  roll,
  rollDuration,
  settleTime,
  STAGGER_MAX,
  STAGGER_RISE,
  STAGGER_STEP,
  staggerDelay,
} from "./motion";

// ---------------------------------------------------------------------------------------------------------------------
// What the tests read: a page of elements that keep the animations that they were asked to play.

class FakeAnimation {
  currentTime: number | null = 0;
  onfinish: (() => void) | null = null;
  cancelled = false;

  constructor(
    readonly node: FakeNode,
    readonly keyframes: Keyframe[],
    readonly options: KeyframeAnimationOptions,
  ) {}

  cancel(): void {
    this.cancelled = true;
    this.node.playing = this.node.playing.filter((animation) => animation !== this);
  }

  /** Lets the animation run to its end, as the browser does when its time is over. */
  finish(): void {
    this.currentTime = (this.options.delay ?? 0) + (this.options.duration as number);
    this.node.playing = this.node.playing.filter((animation) => animation !== this);
    this.onfinish?.();
  }
}

type FakeDocument = { createElement(tag: string): FakeNode };

class FakeNode {
  style: Record<string, string> = {};
  attributes = new Map<string, string>();
  children: FakeNode[] = [];
  parent: FakeNode | undefined;
  text = "";
  /** Everything that was asked of it to play, and what is playing. */
  animations: FakeAnimation[] = [];
  playing: FakeAnimation[] = [];
  listeners = new Map<string, Array<(event: Event) => void>>();
  rect = { left: 0, top: 0 };
  /** How far what plays on it moves it, which the box that it is measured in has. */
  shift = { x: 0, y: 0 };
  dataset: Record<string, string> = {};
  focusVisible = false;

  constructor(
    readonly ownerDocument: FakeDocument,
    readonly tag = "span",
  ) {}

  get textContent(): string {
    return this.children.length > 0 ? this.children.map((child) => child.textContent).join("") : this.text;
  }

  set textContent(value: string) {
    for (const child of this.children) child.parent = undefined;
    this.children = [];
    this.text = value;
  }

  append(...nodes: FakeNode[]): void {
    for (const node of nodes) {
      node.remove();
      node.parent = this;
      this.children.push(node);
    }
  }

  prepend(...nodes: FakeNode[]): void {
    for (const node of nodes.reverse()) {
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

  addEventListener(type: string, listener: (event: Event) => void): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }

  removeEventListener(type: string, listener: (event: Event) => void): void {
    this.listeners.set(type, (this.listeners.get(type) ?? []).filter((other) => other !== listener));
  }

  dispatch(type: string, event: Record<string, unknown> = {}): void {
    for (const listener of this.listeners.get(type) ?? []) listener(event as unknown as Event);
  }

  matches(selector: string): boolean {
    return selector === ":focus-visible" && this.focusVisible;
  }

  animate(keyframes: Keyframe[], options: KeyframeAnimationOptions): FakeAnimation {
    const animation = new FakeAnimation(this, keyframes, options);
    this.animations.push(animation);
    this.playing.push(animation);
    return animation;
  }

  getBoundingClientRect(): DOMRect {
    return { left: this.rect.left + this.shift.x, top: this.rect.top + this.shift.y } as DOMRect;
  }
}

const page: FakeDocument = { createElement: (tag) => new FakeNode(page, tag) };
const element = (): FakeNode => new FakeNode(page, "div");
const asElement = (node: FakeNode): HTMLElement => node as unknown as HTMLElement;

/** Whether the person asks for less motion. */
function asks(less: boolean): void {
  vi.stubGlobal("matchMedia", () => ({ matches: less }));
}

let frames: ReturnType<typeof vi.fn>;

beforeEach(() => {
  // Nothing runs at rest, and nothing runs to make a motion: no timer and no frame is ever asked for.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  vi.stubGlobal("window", globalThis);
  asks(false);
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const FRAME = 1000 / 60;
const last = <T>(items: T[]): T => items[items.length - 1];
const numbers = (value: unknown): number[] => (String(value).match(/-?\d+(?:\.\d+)?/g) ?? []).map(Number);

/** The value that a keyframes' property has at a time, in milliseconds after the animation set off (not counting its delay), as the browser draws it: linear between keyframes. */
function valueAt(animation: FakeAnimation, property: "transform" | "opacity", ms: number, part = 0): number {
  const duration = animation.options.duration as number;
  const offset = Math.min(Math.max(ms / duration, 0), 1);
  const read = (keyframe: Keyframe): number => (property === "opacity" ? Number(keyframe.opacity) : numbers(keyframe.transform)[part]);
  const keyframes = animation.keyframes;
  for (let i = 1; i < keyframes.length; i++) {
    const from = keyframes[i - 1].offset as number;
    const to = keyframes[i].offset as number;
    if (offset <= to) return read(keyframes[i - 1]) + (read(keyframes[i]) - read(keyframes[i - 1])) * ((offset - from) / (to - from));
  }
  return read(keyframes[keyframes.length - 1]);
}

/** The values that a property has frame after frame, from the frame that it sets off in to its end. */
function walk(animation: FakeAnimation, property: "transform" | "opacity", part = 0): number[] {
  const duration = animation.options.duration as number;
  const values: number[] = [];
  for (let ms = 0; ms < duration + FRAME; ms += FRAME) values.push(valueAt(animation, property, ms, part));
  return values;
}

/** How far past 1 a spring goes: the largest of its positions, less one. */
function overshoot(spring: Spring): number {
  let farthest = 0;
  for (let t = 0; t < 3; t += 0.001) farthest = Math.max(farthest, position(spring, t) - 1);
  return farthest;
}

// ---------------------------------------------------------------------------------------------------------------------
// The springs

describe("the springs of the motions", () => {
  it("settle as long as the style sheet says of them, and the toolkit of the desktop", () => {
    const root = declarations(cssRules(), ":root");
    for (const [name, spring] of Object.entries(SPRINGS)) {
      const variable = "--sp-" + name.replace(/[A-Z]/g, (letter) => "-" + letter.toLowerCase()) + "-t";
      expect(Math.round(settleTime(spring) * 1000), name).toBe(parseFloat(root[variable]));
    }
    // The numbers of kit.Spring.SettleTime and kit.Spring.Position: motion_test.go of the desktop has them too.
    expect(settleTime(SPRINGS.fastSpatial)).toBeCloseTo(0.408333333, 6);
    expect(position(SPRINGS.fastSpatial, 0.016)).toBeCloseTo(0.084724644799, 9);
    expect(overshoot(SPRINGS.fastSpatial)).toBeCloseTo(0.09477925715938129, 3);
    expect(position(SPRINGS.fastSpatial, 0)).toBe(0);
    expect(position(SPRINGS.fastSpatial, -1)).toBe(0);
  });

  it("go past their target by what their damping says, and the springs of the effects not at all", () => {
    for (const name of ["fastEffects", "defaultEffects", "slowEffects"] as const) expect(overshoot(SPRINGS[name]), name).toBeLessThan(1e-9);
    for (const name of ["fastSpatial", "defaultSpatial", "slowSpatial"] as const) expect(overshoot(SPRINGS[name]), name).toBeGreaterThan(0.01);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The breath

// The numbers that Breath of mygo/ui/kit/breath_test.go gives: the two tables are changed together or not at all.
const breathGolden: Array<[number, number, number, number]> = [
  [1, 0, 1.035881968576406, 0.026292473960408],
  [1, 0.5, 1.046282723468086, 0.051736567684772],
  [1, 1.37, 1.051840730201868, 0.011252619677173],
  [1, 2.9, 1.014384236767035, -0.021919874570766],
  [1, 5.3, 1.035852223054154, 0.023951323517941],
  [1, 6, 1.007513680856231, 0.024307033790339],
  [1, 12.345, 1.04614780373977, -0.00097715182118],
  [0.5, 0.5, 1.023141361734043, 0.025868283842386],
  [0.25, 2.9, 1.003596059191759, -0.005479968642691],
  [0.5, 100.25, 1.008082591356486, -0.003005369351467],
  [0.75, 3.14159, 1.010891879669054, -0.026708103683245],
  [1, 0.9, 1.047656884154908, 0.041871678743438],
  [1, 1.8, 1.030458317616376, -0.004723686910341],
];

describe("the breath of a shape", () => {
  it("is the numbers of the desktop", () => {
    for (const [energy, phase, scale, turn] of breathGolden) {
      const got = breath(energy, phase);
      expect(got.scale, `scale at ${energy}, ${phase}`).toBeCloseTo(scale, 12);
      expect(got.turn, `turn at ${energy}, ${phase}`).toBeCloseTo(turn, 12);
    }
  });

  it("is exactly the shape that was drawn at no energy, whatever the time or the number is", () => {
    for (const energy of [0, -0, -1, -1e-300, Number.NaN, -Infinity]) {
      for (let phase = -10; phase < 700; phase += 0.37) expect(breath(energy, phase), `${energy} at ${phase}`).toEqual({ scale: 1, turn: 0 });
    }
  });

  it("swells by 6 % at the most, never gets smaller, turns by 3° to either side, and grows with its energy", () => {
    expect([BREATH_SCALE, BREATH_TURN]).toEqual([0.06, (3 * Math.PI) / 180]);
    let [largest, smallest, left, right] = [0, Infinity, 0, 0];
    let outside = 0;
    for (let phase = 0; phase < 600; phase += 0.001) {
      const { scale, turn } = breath(1, phase);
      [largest, smallest, left, right] = [Math.max(largest, scale), Math.min(smallest, scale), Math.min(left, turn), Math.max(right, turn)];
      if (scale < 1 || scale > 1 + BREATH_SCALE + 1e-12 || Math.abs(turn) > BREATH_TURN + 1e-12) outside++;
    }
    expect(outside, "times at which it is outside 1 to 1.06 and ±3°").toBe(0);
    expect(largest).toBeGreaterThan(1 + BREATH_SCALE * 0.99);
    expect(smallest).toBeLessThan(1.001);
    expect([left < -BREATH_TURN * 0.95, right > BREATH_TURN * 0.95]).toEqual([true, true]);
    const full = breath(1, 2.9);
    for (const energy of [0.1, 0.5, 0.9]) {
      const got = breath(energy, 2.9);
      expect(got.scale - 1).toBeCloseTo((full.scale - 1) * energy, 12);
      expect(got.turn).toBeCloseTo(full.turn * energy, 12);
    }
    expect(breath(7, 2.9)).toEqual(full);
  });

  it("puts shapes out of step by a phase of their own, from 0 to 6 seconds", () => {
    expect([breathPhase(0), breathPhase(5999), breathPhase(6000)]).toEqual([0, 5.999, 0]);
    const seen = new Set<number>();
    for (let seed = 0; seed < 1000; seed++) {
      const phase = breathPhase(Math.imul(seed, 2654435761) >>> 0);
      expect(phase).toBeGreaterThanOrEqual(0);
      expect(phase).toBeLessThan(6);
      seen.add(phase);
    }
    expect(seen.size).toBeGreaterThan(500);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The entrance

describe("the entrance of a group of items", () => {
  it("takes the first STAGGER_MAX items, STAGGER_STEP apart", () => {
    expect([STAGGER_MAX, STAGGER_STEP, STAGGER_RISE]).toEqual([8, 30, 12]);
    for (let index = 0; index < STAGGER_MAX; index++) expect(staggerDelay(index)).toBe(index * 30);
    for (const index of [8, 9, 100, -1, 1.5, Number.NaN]) expect(staggerDelay(index), String(index)).toBeUndefined();
  });

  it("sets each item off a step after the one before, from 12 px below and transparent, and settles it on its springs", () => {
    const spatial = SPRINGS.defaultSpatial;
    const effects = SPRINGS.defaultEffects;
    const duration = Math.max(settleTime(spatial), settleTime(effects)) * 1000;
    const past = STAGGER_RISE * overshoot(spatial);
    for (let index = 0; index < STAGGER_MAX; index++) {
      const item = element();
      const animation = enter(asElement(item), index) as unknown as FakeAnimation;
      expect(item.animations).toEqual([animation]);
      // It holds where it starts while it waits for its turn, and leaves nothing when it ends.
      expect(animation.options).toEqual({ duration, delay: index * STAGGER_STEP, fill: "backwards" });
      const first = animation.keyframes[0];
      const last = animation.keyframes[animation.keyframes.length - 1];
      expect([first.transform, first.opacity, first.offset]).toEqual(["translateY(12px)", 0, 0]);
      expect([last.transform, last.opacity, last.offset]).toEqual(["translateY(0px)", 1, 1]);
      // The keyframes are the springs, a frame apart: each is the curve of its spring, to the thousandth of a pixel.
      for (const keyframe of animation.keyframes.slice(0, -1)) {
        const seconds = ((keyframe.offset as number) * duration) / 1000;
        expect(numbers(keyframe.transform)[0]).toBeCloseTo(STAGGER_RISE * (1 - position(spatial, seconds)), 2);
        expect(keyframe.opacity as number).toBeCloseTo(position(effects, seconds), 3);
      }
      // As the frames show it: it goes up and no further than its spring goes past its place, and it comes to it and stays;
      // it fades in without ever being more than whole.
      const rises = walk(animation, "transform");
      const fades = walk(animation, "opacity");
      expect(Math.min(...rises)).toBeGreaterThanOrEqual(-past - 0.01);
      expect(Math.min(...rises)).toBeLessThan(-past * 0.9);
      let crossed = false;
      rises.forEach((rise, f) => {
        if (rise <= 0) crossed = true;
        if (!crossed && f > 0) expect(rise, `item ${index}, frame ${f}`).toBeLessThanOrEqual(rises[f - 1] + 1e-9);
        if (f > 0) expect(fades[f], `item ${index}, frame ${f}`).toBeGreaterThanOrEqual(fades[f - 1] - 1e-9);
        expect(fades[f]).toBeLessThanOrEqual(1);
      });
      expect(rises[rises.length - 1]).toBe(0);
      expect(fades[fades.length - 1]).toBe(1);
    }
    // The whole entrance is within the 1.4 s that a page that was just shown is awake for.
    expect(7 * STAGGER_STEP + duration).toBeLessThan(1400);
  });

  it("is none for an item that takes no part, and for a person who asks for less motion: the item is in its place from the start", () => {
    const late = element();
    expect(enter(asElement(late), STAGGER_MAX)).toBeUndefined();
    expect(late.animations).toEqual([]);
    asks(true);
    const first = element();
    expect(enter(asElement(first), 0)).toBeUndefined();
    expect(first.animations).toEqual([]);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The counter

// The places that Roll of mygo/ui/kit/counter_test.go gives for the fast springs: the two tables are changed together or not at all.
type Gold = [string, string, number, Array<[string, string, number, number]>];
const rollGolden: Gold[] = [
  ["41", "42", 0, [["4", "4", 1, 1], ["1", "2", 0, 0]]],
  ["41", "42", 0.016, [["4", "4", 1, 1], ["1", "2", 0.084724644799, 0.259203623581]]],
  ["41", "42", 0.05, [["4", "4", 1, 1], ["1", "2", 0.527367499516, 0.81279841116]]],
  ["41", "42", 0.12, [["4", "4", 1, 1], ["1", "2", 1.078341652592, 0.994853235214]]],
  ["99", "100", 0.03, [["", "1", 0, 0], ["9", "0", 0.009441951029, 0.038780732771], ["9", "0", 0.249185950382, 0.551677463124]]],
  ["99", "100", 0.07, [["", "1", 0.125944206688, 0.349223695623], ["9", "0", 0.457979573895, 0.764455278689], ["9", "0", 0.775383467259, 0.928961968787]]],
  ["99", "100", 0.2, [["", "1", 1.090635925475, 0.999011846997], ["9", "0", 1.063162533449, 0.999756566271], ["9", "0", 1.030977267074, 0.999941054590]]],
  ["100", "9", 0.1, [["1", "", 0.527367499516, 0.81279841116], ["0", "", 0.826900548382, 0.944777784636], ["0", "9", 1.011090734725, 0.984933593235]]],
  ["7", "12", 0.045, [["", "1", 0.125944206688, 0.349223695623], ["7", "2", 0.457979573895, 0.764455278689]]],
];

describe("the places of a number that rolls", () => {
  it("are the places that the desktop has, at the same times", () => {
    for (const [from, to, seconds, places] of rollGolden) {
      const got = roll(from, to, seconds);
      expect(got.length, `${from} to ${to}`).toBe(places.length);
      places.forEach(([old, now, travel, fade], i) => {
        expect([got[i].old, got[i].new], `${from} to ${to} at ${seconds}, place ${i}`).toEqual([old, now]);
        expect(got[i].travel, `travel of place ${i}`).toBeCloseTo(travel, 9);
        expect(got[i].fade, `fade of place ${i}`).toBeCloseTo(fade, 9);
      });
    }
  });

  it("set off one ROLL_STEP after the place to their right, each on its two springs, and the places that do not change do not move", () => {
    const spatial = SPRINGS.fastSpatial;
    const effects = SPRINGS.fastEffects;
    expect(ROLL_STEP).toBe(25);
    for (let ms = -20; ms <= 700; ms += 7) {
      const seconds = ms / 1000;
      const places = roll("1234", "1299", seconds);
      expect([places[0], places[1]]).toEqual([
        { old: "1", new: "1", travel: 1, fade: 1 },
        { old: "2", new: "2", travel: 1, fade: 1 },
      ]);
      places.slice(2).forEach((place, i) => {
        const since = seconds - ((1 - i) * ROLL_STEP) / 1000;
        expect([place.travel, place.fade]).toEqual(since > 0 ? [position(spatial, since), position(effects, since)] : [0, 0]);
      });
    }
  });

  it("go past their place by what their spring goes and no more, fade without overshoot, and last for rollDuration", () => {
    const past = overshoot(SPRINGS.fastSpatial);
    for (const [from, to] of [["41", "42"], ["99", "100"], ["100", "9"], ["0", "88888"]]) {
      let [furthest, fade] = [0, 0];
      for (let ms = 0; ms < 1500; ms++) {
        for (const place of roll(from, to, ms / 1000)) [furthest, fade] = [Math.max(furthest, place.travel), Math.max(fade, place.fade)];
      }
      expect(furthest, `${from} to ${to}`).toBeLessThanOrEqual(1 + past + 1e-9);
      expect(furthest, `${from} to ${to}`).toBeGreaterThan(1 + past * 0.99);
      expect(fade, `${from} to ${to}`).toBeLessThanOrEqual(1 + 1e-9);
      for (const place of roll(from, to, rollDuration(Math.max(from.length, to.length)) / 1000)) {
        expect(Math.abs(place.travel - 1), `${from} to ${to}`).toBeLessThan(0.002);
        expect(Math.abs(place.fade - 1), `${from} to ${to}`).toBeLessThan(0.002);
      }
    }
    expect([rollDuration(1), rollDuration(4), rollDuration(0)]).toEqual([settleTime(SPRINGS.fastSpatial) * 1000, settleTime(SPRINGS.fastSpatial) * 1000 + 75, settleTime(SPRINGS.fastSpatial) * 1000]);
  });
});

/** A counter in a host, whose cells and their characters the tests read. */
function counterOf(text: string): { host: FakeNode; counter: Counter; cells: () => FakeNode[] } {
  const host = element();
  const counter = new Counter(asElement(host), text);
  return { host, counter, cells: () => host.children[1].children };
}

/** The characters that show, in the flow of each cell; and those that go out of it, over it. */
const showing = (cells: FakeNode[]): string => cells.map((cell) => cell.children.filter((glyph) => glyph.style.position !== "absolute").map((glyph) => glyph.textContent).join("")).join("");
const going = (cell: FakeNode): FakeNode[] => cell.children.filter((glyph) => glyph.style.position === "absolute");
/** The animation that plays on a glyph, the one of which there is one. */
const played = (glyph: FakeNode): FakeAnimation => glyph.animations[glyph.animations.length - 1];

describe("the counter", () => {
  it("shows its number whole, as a text that assistive technology reads, and its digits one to a place, which it does not", () => {
    const { host, cells } = counterOf("41");
    expect(host.children.map((child) => child.textContent)).toEqual(["41", "41"]);
    expect(host.children[0].style.clipPath).toBe("inset(50%)");
    expect(host.children[1].attributes.get("aria-hidden")).toBe("true");
    expect(cells().map((cell) => cell.textContent)).toEqual(["4", "1"]);
    expect(cells().map((cell) => cell.style.width)).toEqual(["1ch", "1ch"]);
    expect(cells().every((cell) => cell.children.every((glyph) => glyph.animations.length === 0))).toBe(true);
  });

  it("sends the old digit up and out and brings the new one in from below, on the fast springs, and the place before it does not move", () => {
    const { host, counter, cells } = counterOf("41");
    const [four, one] = cells();
    const spatial = SPRINGS.fastSpatial;
    const effects = SPRINGS.fastEffects;
    const duration = settleTime(spatial) * 1000;
    counter.set("42");
    // The number is the new one for assistive technology at once.
    expect([host.children[0].textContent, counter.text]).toEqual(["42", "42"]);
    expect(cells()).toEqual([four, one]);
    expect(four.children.map((glyph) => glyph.animations.length)).toEqual([0]);
    expect(four.style.overflow).toBeFalsy();
    const out = one.children[0];
    const incoming = one.children[1];
    expect([out.textContent, out.style.position, incoming.textContent, incoming.style.position]).toEqual(["1", "absolute", "2", undefined]);
    expect(one.style.overflow).toBe("hidden");
    const leaving = played(out);
    const coming = played(incoming);
    for (const animation of [leaving, coming]) expect(animation.options).toEqual({ duration, delay: 0, fill: "both" });
    // The old digit starts where it is and goes up a line while it fades; the new one starts a line below and transparent.
    expect([numbers(leaving.keyframes[0].transform)[0], leaving.keyframes[0].opacity]).toEqual([0, 1]);
    expect([numbers(coming.keyframes[0].transform)[0], coming.keyframes[0].opacity]).toEqual([100, 0]);
    expect([numbers(last(leaving.keyframes).transform)[0], last(leaving.keyframes).opacity]).toEqual([-100, 0]);
    expect([numbers(last(coming.keyframes).transform)[0], last(coming.keyframes).opacity]).toEqual([0, 1]);
    // Frame after frame they are the places of roll(), and no frame has a digit go back or past its spring.
    for (let ms = 0; ms < duration; ms += FRAME) {
      const place = roll("41", "42", ms / 1000)[1];
      expect(valueAt(leaving, "transform", ms), `old at ${ms}`).toBeCloseTo(-100 * place.travel, 0);
      expect(valueAt(leaving, "opacity", ms), `old fade at ${ms}`).toBeCloseTo(1 - place.fade, 1);
      expect(valueAt(coming, "transform", ms), `new at ${ms}`).toBeCloseTo(100 * (1 - place.travel), 0);
      expect(valueAt(coming, "opacity", ms), `new fade at ${ms}`).toBeCloseTo(place.fade, 1);
    }
    const lowest = Math.min(...walk(coming, "transform"));
    expect(lowest).toBeGreaterThanOrEqual(-100 * overshoot(spatial) - 0.5);
    expect(Math.max(...walk(coming, "opacity"))).toBeLessThanOrEqual(1);
    expect(effects.damping).toBe(1);
    // When they are over the place is at rest: the old digit is gone, nothing is cut off, and nothing plays.
    leaving.finish();
    expect(going(one)).toHaveLength(1);
    coming.finish();
    expect(going(one)).toHaveLength(0);
    expect([showing(cells()), one.style.overflow, one.playing, incoming.playing]).toEqual(["42", "", [], []]);
    expect(one.children.every((glyph) => glyph.style.position !== "absolute")).toBe(true);
  });

  it("rolls a number that goes down the other way", () => {
    const { counter, cells } = counterOf("42");
    counter.set("41");
    const [, two] = cells();
    expect(numbers(last(played(two.children[0]).keyframes).transform)[0]).toBe(100);
    expect(numbers(played(two.children[1]).keyframes[0].transform)[0]).toBe(-100);
  });

  it("rolls a number with separators the way that it goes, by its digits: the thousand is beyond 999, and 999 is not beyond the thousand", () => {
    for (const [from, to, side] of [["999", "1,000", 1], ["1,000", "999", -1], ["1,234", "1,235", 1], ["1,235", "1,234", -1], ["12", "1,234", 1], ["1,234", "12", -1]] as const) {
      const { counter, cells } = counterOf(from);
      counter.set(to);
      // The digit that comes in the place of the units starts a line away on the side that the number goes from, and the one that goes ends on the other.
      const units = cells()[cells().length - 1];
      expect(numbers(played(units.children[units.children.length - 1]).keyframes[0].transform)[0], `${from} to ${to}`).toBe(100 * side);
      expect(numbers(last(played(units.children[0]).keyframes).transform)[0], `${from} to ${to}`).toBe(-100 * side);
    }
  });

  it("puts the places that the number gains to the left of the others, in the order of the number, however many it gains", () => {
    for (const [from, to] of [["9", "100"], ["99", "1,000"], ["999", "1,000"], ["7", "1,234,567"], ["12", "1,234"]]) {
      const { host, counter, cells } = counterOf(from);
      counter.set(to);
      expect(showing(cells()), `${from} to ${to}`).toBe(to);
      expect(cells(), `${from} to ${to}`).toHaveLength(to.length);
      // The new places come in from the first character on, in the order of the number, not the one that the loop has them in.
      expect(cells().map((cell) => cell.children[cell.children.length - 1].textContent), `${from} to ${to}`).toEqual(Array.from(to));
      for (const cell of cells()) for (const glyph of cell.children) glyph.animations.forEach((animation) => animation.finish());
      expect([showing(cells()), host.children[0].textContent], `${from} to ${to} at rest`).toEqual([to, to]);
    }
  });

  it("keeps the width of a place that its separator goes from until it has gone, as the place of a digit does, and makes none for a separator that comes", () => {
    const { counter, cells } = counterOf("1,000");
    counter.set("999");
    const comma = cells()[1];
    // The place of a separator has the width of what is in it, and the glyph that is in it stays in the flow until it is gone: it is not over the place.
    expect([comma.style.width, comma.children.map((glyph) => glyph.style.position)]).toEqual(["", [undefined]]);
    for (const cell of cells()) for (const glyph of cell.children) glyph.animations.forEach((animation) => animation.finish());
    expect(cells()).toHaveLength(3);
    const gains = counterOf("999");
    gains.counter.set("1,000");
    const came = gains.cells()[1];
    expect([came.style.width, came.children.map((glyph) => glyph.textContent)]).toEqual(["", [","]]);
  });

  it("rolls the places from the right, a step apart, and brings in a place that the number gains", () => {
    const { host, counter, cells } = counterOf("99");
    const [tens] = cells();
    counter.set("100");
    expect(showing(cells())).toBe("100");
    const [gained, middle, last] = cells();
    expect(middle).toBe(tens);
    expect(gained.children.map((glyph) => [glyph.textContent, glyph.animations.length])).toEqual([["1", 1]]);
    expect([last.children[1].textContent, middle.children[1].textContent]).toEqual(["0", "0"]);
    const delays = [gained, middle, last].map((cell) => played(cell.children[cell.children.length - 1]).options.delay);
    expect(delays).toEqual([2 * ROLL_STEP, ROLL_STEP, 0]);
    // The glyph that comes in is the place of roll() at the times of the frames, after its own wait.
    const coming = played(gained.children[0]);
    for (let ms = 0; ms < settleTime(SPRINGS.fastSpatial) * 1000; ms += FRAME) {
      const place = roll("99", "100", (ms + 2 * ROLL_STEP) / 1000)[0];
      expect(valueAt(coming, "transform", ms), `at ${ms}`).toBeCloseTo(100 * (1 - place.travel), 0);
    }
    expect(host.children[0].textContent).toBe("100");
    for (const cell of [gained, middle, last]) for (const glyph of cell.children) glyph.animations.forEach((animation) => animation.finish());
    expect([showing(cells()), cells().map((cell) => cell.style.overflow)]).toEqual(["100", ["", "", ""]]);
  });

  it("takes away the places that the number loses once they have rolled out", () => {
    const { counter, cells } = counterOf("100");
    counter.set("9");
    expect(cells().map((cell) => cell.textContent.length)).toEqual([1, 1, 2]);
    const [one, zero] = cells();
    // What goes with nothing to come into its place stays in the flow of it (which holds the width that the place has until it has gone), and fades out.
    for (const lost of [one, zero]) expect(lost.children.map((glyph) => [glyph.style.position, glyph.animations.length])).toEqual([[undefined, 1]]);
    for (const lost of [one, zero]) expect([lost.style.overflow, lost.style.width]).toEqual(["hidden", "1ch"]);
    for (const cell of cells()) for (const glyph of cell.children) glyph.animations.forEach((animation) => animation.finish());
    expect([showing(cells()), cells()]).toEqual(["9", cells()]);
    expect(cells()).toHaveLength(1);
    expect([one.parent, zero.parent]).toEqual([undefined, undefined]);
  });

  it("goes on from what shows when the number changes while it rolls: each place is at the digit that it is nearer to", () => {
    for (const [ms, from] of [[20, "41"], [50, "42"]] as const) {
      const { host, counter, cells } = counterOf("41");
      counter.set("42");
      const [, one] = cells();
      for (const glyph of one.children) glyph.animations.forEach((animation) => (animation.currentTime = ms));
      counter.set("43");
      // What was rolling stopped where it was; and the new roll is from the digit that showed.
      expect(one.children.flatMap((glyph) => glyph.animations).filter((animation) => !animation.cancelled)).toHaveLength(2);
      expect(one.children.map((glyph) => [glyph.textContent, glyph.style.position])).toEqual([[from.slice(-1), "absolute"], ["3", undefined]]);
      expect(host.children[0].textContent).toBe("43");
      for (const glyph of one.children) glyph.animations.filter((animation) => !animation.cancelled).forEach((animation) => animation.finish());
      expect(showing(cells())).toBe("43");
    }
  });

  it("is the one that the host has, for a page that renders again: the number rolls from the one that was there", () => {
    const host = element();
    const first = count(asElement(host), "41");
    const cells = (): FakeNode[] => host.children[1].children;
    expect([showing(cells()), cells().flatMap((cell) => cell.children.flatMap((glyph) => glyph.animations))]).toEqual(["41", []]);
    // Asking for the same number again changes nothing, and for another one rolls the one that shows: no second counter is made.
    expect(count(asElement(host), "41")).toBe(first);
    expect(cells().flatMap((cell) => cell.children.flatMap((glyph) => glyph.animations))).toEqual([]);
    expect(count(asElement(host), "42")).toBe(first);
    expect(host.children).toHaveLength(2);
    expect([host.children[0].textContent, showing(cells())]).toEqual(["42", "42"]);
    expect(cells()[1].children.flatMap((glyph) => glyph.animations)).toHaveLength(2);
    // Another host has a counter of its own.
    const other = element();
    expect(count(asElement(other), "7")).not.toBe(first);
  });

  it("changes at once for a person who asks for less motion, and plays nothing for its first number", () => {
    const { counter, cells } = counterOf("41");
    expect(cells().flatMap((cell) => cell.children.flatMap((glyph) => glyph.animations))).toEqual([]);
    asks(true);
    counter.set("42");
    expect([showing(cells()), cells().flatMap((cell) => cell.children.flatMap((glyph) => glyph.animations))]).toEqual(["42", []]);
    counter.set("1000");
    expect(showing(cells())).toBe("1000");
    asks(false);
    const none = counterOf("");
    expect(none.cells()).toEqual([]);
    none.counter.set("7");
    expect([showing(none.cells()), none.cells().flatMap((cell) => cell.children.flatMap((glyph) => glyph.animations))]).toEqual(["7", []]);
  });
});

// The order of the numbers that a counter rolls by is that of kit.numberGrows (mygo/ui/kit/counted.go), whatever separates the digits.
describe("the order of the numbers of a counter", () => {
  it.each<[next: string, last: string, grows: boolean]>([
    ["1,234", "12", true],
    ["12", "1,234", false],
    ["1,000", "999", true],
    ["999", "1,000", false],
    ["1,235", "1,234", true],
    ["1,234", "1,235", false],
    ["5,234", "1,299", true],
    ["1,234", "1,234", false],
    ["10,000", "9,999", true],
    ["1.000", "999", true],
    ["1\u202f000", "999", true],
    ["12", "9", true],
    ["9", "12", false],
    ["1234", "1,235", false],
  ])("has %s beyond %s: %s", (next, last, grows) => {
    expect(numberGrows(next, last)).toBe(grows);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The lift

/** An element that lifts, and a clock that the test moves. */
function liftable(options: { level?: number } = {}): { card: FakeNode; shade: FakeNode; dispose: () => void; time: { now: number } } {
  const card = element();
  const time = { now: 1000 };
  const dispose = lift(asElement(card), { ...options, clock: () => time.now });
  return { card, shade: card.children[0], dispose, time };
}

describe("the lift of an element", () => {
  it("raises it LIFT_RISE px on the fast spatial spring while the pointer is over it, and grows its shadow on the fast effects spring", () => {
    const { card, shade } = liftable();
    expect([LIFT_RISE, shade.attributes.get("aria-hidden"), shade.style.opacity, shade.style.pointerEvents]).toEqual([2, "true", "0", "none"]);
    // The shadow that fades in is that of 2 levels more than the element has: two sizes of the same shadow.
    expect(shade.style.boxShadow).toBe("0 3px 6px rgba(0,0,0,.3),0 1.5px 3px rgba(0,0,0,.15)");
    card.dispatch("pointerenter", { pointerType: "mouse" });
    const [rise] = card.animations;
    const [glow] = shade.animations;
    const spatial = SPRINGS.fastSpatial;
    expect([rise.options.fill, glow.options.fill]).toEqual(["both", "both"]);
    // Each keyframe is the curve of its spring.
    for (const keyframe of rise.keyframes) {
      const seconds = ((keyframe.offset as number) * (rise.options.duration as number)) / 1000;
      if ((keyframe.offset as number) < 1) expect(numbers(keyframe.transform)[0]).toBeCloseTo(-LIFT_RISE * position(spatial, seconds), 2);
    }
    // It goes up by 2 px and past it by what its spring does, one way until it has come to it; the shadow does not go past its size.
    const rises = walk(rise, "transform");
    const past = LIFT_RISE * overshoot(spatial);
    expect(Math.min(...rises)).toBeGreaterThanOrEqual(-LIFT_RISE - past - 0.01);
    expect(Math.min(...rises)).toBeLessThan(-LIFT_RISE - past * 0.9);
    const glows = walk(glow, "opacity");
    glows.forEach((value, f) => {
      expect(value).toBeLessThanOrEqual(1);
      if (f > 0) expect(value).toBeGreaterThanOrEqual(glows[f - 1] - 1e-9);
    });
    expect([rises[0], glows[0]]).toEqual([0, 0]);
    // At its end it holds where it is and nothing plays: the shadow, which settles first, is whole before the rise is.
    glow.finish();
    expect([shade.style.opacity, glow.cancelled, card.style.transform]).toEqual(["1", true, undefined]);
    rise.finish();
    expect([card.style.transform, rise.cancelled, card.playing, shade.playing]).toEqual(["translateY(-2px)", true, [], []]);
  });

  it("lowers it as the pointer leaves, to where it was, and the shadow to its size", () => {
    const { card, shade, time } = liftable();
    card.dispatch("pointerenter", { pointerType: "mouse" });
    card.animations[0].finish();
    shade.animations[0].finish();
    time.now += 1000;
    card.dispatch("pointerleave");
    const [, fall] = card.animations;
    const [, fade] = shade.animations;
    expect([numbers(fall.keyframes[0].transform)[0], fade.keyframes[0].opacity]).toEqual([-2, 1]);
    expect([numbers(last(fall.keyframes).transform)[0], last(fade.keyframes).opacity]).toEqual([0, 0]);
    const lowest = Math.max(...walk(fall, "transform"));
    expect(lowest).toBeLessThanOrEqual(LIFT_RISE * overshoot(SPRINGS.fastSpatial) + 0.01);
    fall.finish();
    fade.finish();
    expect([card.style.transform, shade.style.opacity]).toEqual(["", "0"]);
  });

  it("turns round from where it is, at the speed that it has, when the pointer leaves while it is on its way up", () => {
    const { card, time } = liftable();
    card.dispatch("pointerenter", { pointerType: "mouse" });
    const [rise] = card.animations;
    time.now += 40;
    card.dispatch("pointerleave");
    expect(rise.cancelled).toBe(true);
    const [, fall] = card.animations;
    const spatial = SPRINGS.fastSpatial;
    // The place and the speed that the rise had at 40 ms are the start of the fall: it is the exact motion of a spring that takes over.
    const [x, v] = step(spatial, -LIFT_RISE - 0, 0, 0.04).map((value, i) => (i === 0 ? value : value));
    const value = -LIFT_RISE - x;
    const speed = -v;
    expect(numbers(fall.keyframes[0].transform)[0]).toBeCloseTo(value, 2);
    for (const keyframe of fall.keyframes.slice(0, -1)) {
      const seconds = ((keyframe.offset as number) * (fall.options.duration as number)) / 1000;
      const [dx] = step(spatial, value, speed, seconds);
      expect(numbers(keyframe.transform)[0]).toBeCloseTo(dx, 2);
    }
    // No jump: it was going up at 40 ms, and it goes on up for a moment, at the speed that it had, before it turns round and falls.
    const [k0, k1] = fall.keyframes.map((keyframe) => numbers(keyframe.transform)[0]);
    expect(speed).toBeLessThan(-5);
    expect(k1).toBeLessThan(k0);
    expect(Math.min(...walk(fall, "transform"))).toBeLessThan(k0 - 0.1);
  });

  it("is not lifted by a finger, is by the keyboard that focuses it, and goes away with what it made", () => {
    const { card, shade, dispose } = liftable();
    card.dispatch("pointerenter", { pointerType: "touch" });
    expect(card.animations).toEqual([]);
    card.dispatch("focusin");
    expect(card.animations).toEqual([]);
    card.focusVisible = true;
    card.dispatch("focusin");
    expect(card.animations).toHaveLength(1);
    card.dispatch("focusout");
    expect(card.animations).toHaveLength(2);
    dispose();
    expect([card.children, card.listeners.get("pointerenter"), card.listeners.get("focusin"), card.playing, shade.parent]).toEqual([[], [], [], [], undefined]);
    card.dispatch("pointerenter", { pointerType: "mouse" });
    expect(card.animations).toHaveLength(2);
  });

  it("is made once for an element, whatever number of times a page that renders again asks, until what it made is taken away", () => {
    const card = element();
    const first = lift(asElement(card));
    expect(lift(asElement(card), { level: 3 })).toBe(first);
    expect([card.children.length, card.listeners.get("pointerenter")?.length, card.listeners.get("focusin")?.length]).toEqual([1, 1, 1]);
    first();
    expect([card.children.length, card.listeners.get("pointerenter")?.length]).toEqual([0, 0]);
    const again = lift(asElement(card));
    expect(again).not.toBe(first);
    expect([card.children.length, card.listeners.get("pointerenter")?.length]).toEqual([1, 1]);
  });

  it("is lifted at once for a person who asks for less motion, and plays nothing", () => {
    asks(true);
    const { card, shade } = liftable();
    card.dispatch("pointerenter", { pointerType: "mouse" });
    expect([card.style.transform, shade.style.opacity, card.animations, shade.animations]).toEqual(["translateY(-2px)", "1", [], []]);
    card.dispatch("pointerleave");
    expect([card.style.transform, shade.style.opacity, card.animations]).toEqual(["", "0", []]);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The reorder

/** A list of elements at places, which a change moves, with the events of the measuring and the change kept in order. */
function listed(tops: number[]): { rows: FakeNode[]; log: string[]; move: (to: number[]) => () => void } {
  const rows = tops.map((top, i) => {
    const row = element();
    row.rect.top = top;
    row.dataset.flip = "row" + i;
    return row;
  });
  const log: string[] = [];
  for (const row of rows) {
    const measure = row.getBoundingClientRect.bind(row);
    row.getBoundingClientRect = () => (log.push("measure " + row.dataset.flip), measure());
    const cancel = row.animate.bind(row);
    row.animate = (keyframes, options) => cancel(keyframes, options);
  }
  return { rows, log, move: (to) => () => (log.push("change"), rows.forEach((row, i) => (row.rect.top = to[i]))) };
}

describe("the glide of rows that change place", () => {
  it("has a row that the change moves go from where it was to where it is, on the default spatial spring, and the others not move", () => {
    const { rows, log, move } = listed([0, 40, 80]);
    flip(() => rows.map(asElement), move([80, 40, 0]));
    // The places are measured before the change, and again after it.
    expect(log.indexOf("change")).toBe(3);
    expect(rows[1].animations).toEqual([]);
    const [a, , c] = rows;
    const spatial = SPRINGS.defaultSpatial;
    const duration = settleTime(spatial) * 1000;
    const past = 80 * overshoot(spatial);
    for (const [row, from] of [[a, -80], [c, 80]] as const) {
      const [animation] = row.animations;
      expect(animation.options).toEqual({ duration });
      expect(animation.keyframes[0].transform).toBe(`translate(0px,${from}px)`);
      expect(last(animation.keyframes).transform).toBe("translate(0px,0px)");
      // It goes from where it was to its place on its spring, and past it by no more than its spring goes.
      const way = walk(animation, "transform", 1).map((y) => 1 - y / from);
      expect(way[0]).toBe(0);
      let arrived = false;
      way.forEach((progress, f) => {
        expect(progress).toBeLessThanOrEqual(1 + past / 80 + 0.005);
        // One way, until it has come to its place.
        arrived ||= progress >= 1;
        if (f > 0 && !arrived) expect(progress).toBeGreaterThanOrEqual(way[f - 1] - 1e-9);
        expect(progress).toBeCloseTo(f * FRAME > duration ? 1 : position(spatial, (f * FRAME) / 1000), 1);
      });
      expect(way[way.length - 1]).toBe(1);
      animation.finish();
    }
    // The place is its own after it has glided: nothing plays.
    expect([a.playing, c.playing]).toEqual([[], []]);
  });

  it("takes over from where a row is drawn when it is on its way and moves again: what plays on it is over before its place is measured", () => {
    const { rows, move } = listed([0, 40]);
    flip(() => rows.map(asElement), move([40, 0]));
    const [first] = rows[0].animations;
    // Half way, the row is drawn 20 px from its place, which is what the next change measures.
    rows[0].shift.y = -20;
    rows[1].shift.y = 20;
    const lines: string[] = [];
    const cancel = first.cancel.bind(first);
    first.cancel = () => (lines.push("cancelled"), (rows[0].shift.y = 0), cancel());
    const measured = rows[0].getBoundingClientRect.bind(rows[0]);
    rows[0].getBoundingClientRect = () => (lines.push("measured"), measured());
    flip(() => rows.map(asElement), () => (lines.push("changed"), rows.forEach((row, i) => (row.rect.top = [0, 40][i]))));
    // It was measured where it was drawn, then what played was cancelled, then the page changed, and the row was measured in its place.
    expect(lines).toEqual(["measured", "cancelled", "changed", "measured"]);
    const [, second] = rows[0].animations;
    expect(second.keyframes[0].transform).toBe("translate(0px,20px)");
  });

  it("moves what was in the list and is in it still, by the node or by its data-flip, and not what comes or goes", () => {
    const { rows } = listed([0, 40, 80]);
    const fresh = rows.map((row, i) => {
      const next = element();
      next.dataset.flip = row.dataset.flip ?? "";
      next.rect.top = [80, 40, 0][i];
      return next;
    });
    const newcomer = element();
    newcomer.rect.top = 120;
    let list: FakeNode[] = rows;
    flip(() => list.map(asElement), () => (list = [...fresh, newcomer]));
    expect(rows.flatMap((row) => row.animations)).toEqual([]);
    expect(fresh.map((row) => row.animations.length)).toEqual([1, 0, 1]);
    expect(newcomer.animations).toEqual([]);
    expect(fresh[0].animations[0].keyframes[0].transform).toBe("translate(0px,-80px)");
    // A row that was only in the list before does not move either, and the gone ones are not asked about.
    const left = element();
    left.rect.top = 200;
    list = [fresh[0], left];
    flip(() => list.map(asElement), () => (list = [fresh[0]]));
    expect(left.animations).toEqual([]);
  });

  it("makes the change and no more for a person who asks for less motion, and moves a row by no less than half a pixel at the most", () => {
    asks(true);
    const still = listed([0, 40]);
    flip(() => still.rows.map(asElement), still.move([40, 0]));
    expect([still.log, still.rows.flatMap((row) => row.animations)]).toEqual([["change"], []]);
    asks(false);
    const near = listed([0, 40]);
    flip(() => near.rows.map(asElement), near.move([0.3, 40]));
    expect(near.rows.flatMap((row) => row.animations)).toEqual([]);
  });
});
