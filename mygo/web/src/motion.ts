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

// The primitives of motion (docs/en/dev/design-system.md#the-primitives-of-motion): the entrance of a group of items, the counter
// that rolls its digits, the lift of an element that the pointer is over, the breath of a shape and the glide of rows that change
// place. They are those of the desktop (mygo/ui/kit: stagger.go, counter.go, lift.go, breath.go, reorder.go), on the same springs
// and with the same numbers, which mygo/web/src/motion.test.ts holds to the tables of the Go tests.
//
// Nothing here runs at rest. A motion is a Web Animation of the browser, whose keyframes are the spring itself, sampled once a
// frame of 60 Hz from the exact solution of spring.ts, so that the compositor draws it with no script: there is no timer and no
// requestAnimationFrame, nothing is left running after the end of a motion, and a motion moves only `transform` and `opacity`.
// For a person who asks for less motion (lessMotion) each of them is in place at once and plays nothing. The springs are those of
// SPRINGS, with no easing of its own.

import { SPRINGS, step, type Spring } from "./spring";
import { lessMotion } from "./transition";

/** How long a frame of a display of 60 Hz is, in milliseconds: the keyframes of a spring are this far apart. */
const FRAME = 1000 / 60;

/** How many items of a group take part in its entrance, how long one sets off after the one before, in milliseconds, and how far below its place it starts, in pixels. */
export const STAGGER_MAX = 8;
export const STAGGER_STEP = 30;
export const STAGGER_RISE = 12;

/** How far an element that the pointer is over rises, in pixels, and by how many levels of the scale of elevation its shadow grows. */
export const LIFT_RISE = 2;
export const LIFT_LEVELS = 2;

/** How much larger a shape that breathes gets at the most (6 %), and how far it turns to either side of the way it was drawn (3°, in radians). */
export const BREATH_SCALE = 0.06;
export const BREATH_TURN = (3 * Math.PI) / 180;

/** How long after a place of a number that rolls the place to its left sets off, in milliseconds. */
export const ROLL_STEP = 25;

// ---------------------------------------------------------------------------------------------------------------------
// Springs

/** Where a spring is `seconds` after it set off from rest at 0 for 1: its curve, with its overshoot; 0 before it set off. */
export function position(spring: Spring, seconds: number): number {
  return seconds > 0 ? 1 + step(spring, -1, 0, seconds)[0] : 0;
}

const settleTimes = new Map<string, number>();

/**
 * How long a spring takes to come to rest, in seconds, as kit.Spring.SettleTime has it: the first of the steps of 1/240 s at which
 * it is within 0.001 of its target and moves no faster than 0.01. The style sheet says it in `--sp-<name>-t`, which the tests keep equal.
 */
export function settleTime(spring: Spring): number {
  const key = spring.damping + "/" + spring.stiffness;
  let time = settleTimes.get(key);
  if (time === undefined) {
    time = 5;
    for (let t = 0; t < 5; t += 1 / 240) {
      const [x, v] = step(spring, -1, 0, t);
      if (Math.abs(x) < 0.001 && Math.abs(v) < 0.01) {
        time = t;
        break;
      }
    }
    settleTimes.set(key, time);
  }
  return time;
}

/** The curve of a spring that is drawn: the position of `position`, and exactly at its target once the spring is at rest. */
function eased(spring: Spring, seconds: number): number {
  return seconds >= settleTime(spring) ? 1 : position(spring, seconds);
}

/**
 * The keyframes of a motion, one at each frame of 60 Hz up to `duration` milliseconds, and one at its end, which `at` gives from the
 * time in seconds. Frames this close, linear between them, are the curve of the spring to a hundredth of a pixel.
 */
function frames(duration: number, at: (seconds: number) => Keyframe): Keyframe[] {
  const keyframes: Keyframe[] = [];
  for (let t = 0; t < duration; t += FRAME) keyframes.push({ ...at(t / 1000), offset: t / duration });
  keyframes.push({ ...at(duration / 1000), offset: 1 });
  return keyframes;
}

const px = (value: number): string => `${Math.round(value * 1000) / 1000}px`;

// ---------------------------------------------------------------------------------------------------------------------
// Breath

/**
 * How large and how turned a shape that breathes is, as the ratio of its size, from 1 to 1 + BREATH_SCALE, and the angle in radians
 * that it is turned by, from -BREATH_TURN to BREATH_TURN, at a time of `phase` seconds with `energy` from 0 to 1 of how awake it is.
 * At no energy it is exactly (1, 0), whatever the phase is; an energy outside 0 to 1 is the nearest of them. It is kit.Breath of the
 * desktop, number for number.
 */
export function breath(energy: number, phase: number): { scale: number; turn: number } {
  const e = Math.min(Math.max(energy, 0), 1);
  if (!(e > 0)) return { scale: 1, turn: 0 }; // Also an energy that is not a number.
  const swell = 0.5 + 0.5 * (0.78 * Math.sin((2 * Math.PI * phase) / 3.6) + 0.22 * Math.sin((2 * Math.PI * phase) / 1.37 + 1.1));
  const drift = 0.7 * Math.sin((2 * Math.PI * phase) / 5.3 + 0.8) + 0.3 * Math.sin((2 * Math.PI * phase) / 2.1);
  return { scale: 1 + BREATH_SCALE * e * swell, turn: BREATH_TURN * e * drift };
}

/** The time in seconds, from 0 to 6, that a shape is ahead of the clock by, from a number that is its own (stableHash of its name): shapes that breathe at once are not in step. */
export function breathPhase(seed: number): number {
  return (seed % 6000) / 1000;
}

// ---------------------------------------------------------------------------------------------------------------------
// Entrance

/** How long after the entrance begins the item with the index (from 0) sets off, in milliseconds, and none if it takes no part: the first STAGGER_MAX do. */
export function staggerDelay(index: number): number | undefined {
  return Number.isInteger(index) && index >= 0 && index < STAGGER_MAX ? index * STAGGER_STEP : undefined;
}

/**
 * Has the item with the index in a group come in on its turn: STAGGER_RISE pixels below its place and transparent, it sets off
 * STAGGER_STEP after the item before it, settles in its place on the default spatial spring while it fades in on the default effects
 * spring, which does not overshoot. Call it once for each item that comes, as it is drawn: a call plays one entrance, so not at each
 * render of a page that keeps its nodes (lit-html does), but for the nodes that are new, or when the page is shown. It plays nothing,
 * and gives none, for an item that takes no part and for a person who asks for less motion: the item is in its place from the start.
 */
export function enter(element: HTMLElement, index: number): Animation | undefined {
  const delay = staggerDelay(index);
  if (delay === undefined || lessMotion()) return undefined;
  const spatial = SPRINGS.defaultSpatial;
  const effects = SPRINGS.defaultEffects;
  const duration = Math.max(settleTime(spatial), settleTime(effects)) * 1000;
  const keyframes = frames(duration, (seconds) => ({
    transform: `translateY(${px(STAGGER_RISE * (1 - eased(spatial, seconds)))})`,
    opacity: Math.round(eased(effects, seconds) * 10000) / 10000,
  }));
  // It holds where it starts while it waits for its turn.
  return element.animate(keyframes, { duration, delay, fill: "backwards" });
}

// ---------------------------------------------------------------------------------------------------------------------
// Counter

/** A place of a number that rolls, as it is some time after the roll set off: what it shows before and after ('' for none), how far the old character has gone along its way of one line and the new one has come (from 0 to 1, past 1 while the spring overshoots), and how far the new one is in and the old one out (from 0 to 1, with no overshoot). */
export interface RollPlace {
  old: string;
  new: string;
  travel: number;
  fade: number;
}

/**
 * The places of a number that rolls from the characters of `from` to those of `to`, `seconds` after it set off, from the left to the
 * right: each place waits ROLL_STEP for each place to its right, and then follows `spatial` (its travel) and `effects` (its fade) from
 * 0 to 1. The numbers are right aligned, whatever their lengths, and a place that does not change is at its end. It is kit.Roll.
 */
export function roll(from: string, to: string, seconds: number, spatial: Spring = SPRINGS.fastSpatial, effects: Spring = SPRINGS.fastEffects): RollPlace[] {
  const before = Array.from(from);
  const after = Array.from(to);
  const count = Math.max(before.length, after.length);
  const places: RollPlace[] = [];
  for (let i = 0; i < count; i++) {
    const right = count - 1 - i;
    const old = before[before.length - 1 - right] ?? "";
    const now = after[after.length - 1 - right] ?? "";
    const since = seconds - (right * ROLL_STEP) / 1000;
    if (old === now) places.push({ old, new: now, travel: 1, fade: 1 });
    else if (since > 0) places.push({ old, new: now, travel: position(spatial, since), fade: position(effects, since) });
    else places.push({ old, new: now, travel: 0, fade: 0 });
  }
  return places;
}

/** How long a number of this many places takes to roll, in milliseconds, from the moment it sets off to the moment its last place has settled. */
export function rollDuration(places: number, spatial: Spring = SPRINGS.fastSpatial): number {
  return settleTime(spatial) * 1000 + (Math.max(places, 1) - 1) * ROLL_STEP;
}

// The style of what a counter is made of: the box of a digit is as wide as a digit, so that the number keeps its width while its
// digits change, and it cuts off what rolls out of it only while it rolls.
const isDigit = (char: string): boolean => /\d/.test(char);

/** A place of a counter: its box, the character that shows in it, and the one that goes out of it while it rolls. */
interface Cell {
  box: HTMLElement;
  /** What the place shows, or shows once it has rolled: '' for a place that goes. */
  char: string;
  /** The character that shows, in the flow of the box, and the one that goes out of it while it rolls: over it where another comes into the place, in the flow where none does. */
  glyph?: HTMLElement;
  gone?: HTMLElement;
  /** While it rolls: the character that it comes from, how long it waits before it sets off, in seconds, and what plays in it. */
  from: string;
  wait: number;
  playing: Animation[];
}

/**
 * Whether the number that `next` writes is beyond the one that `last` writes, whatever separates their digits: it has more digits, or as
 * many and comes after in the order of the digits (kit.numberGrows, mygo/ui/kit/counted.go). It is what has the digits of a number that
 * rolls travel upwards, and downwards for one that falls: `1,000` is beyond `999`, and `999` is not beyond `1,000`, which no `Number()` of
 * either text says, as it has no separators in it. A text that is no count, such as a version, goes by its digits in the same way.
 */
export function numberGrows(next: string, last: string): boolean {
  const [now, was] = [next.replace(/\D/g, ""), last.replace(/\D/g, "")];
  return now.length !== was.length ? now.length > was.length : now > was;
}

/**
 * A number that rolls its digits when it changes, as kit.Counter does: each place that changes sends its old digit up and out, fading,
 * while the new one comes in from below, on the fast spatial spring (which overshoots a little, so that it settles) and the fast effects
 * spring (which does not); a number that goes down rolls the other way, and the places roll from the right, ROLL_STEP apart. The
 * places that do not change do not move. The number is named for assistive technology whole, in a text that is not seen, and the
 * digits that are seen are hidden from it. A person who asks for less motion sees the number change at once.
 *
 * A character that is no digit, such as the separator of a thousand in `1,234`, is a place of its own: it stays where it is while the digits
 * around it change, comes in with the digit of the thousand that it belongs to, and goes with it, keeping its room until it has gone.
 *
 *     const counter = new Counter(span, "41");
 *     counter.set("42"); // the 1 rolls up and out, the 2 comes in from below
 */
export class Counter {
  private cells: Cell[] = [];
  private shown = "";
  private readonly spoken: HTMLElement;
  private readonly digits: HTMLElement;

  constructor(
    private readonly host: HTMLElement,
    text = "",
  ) {
    const doc = host.ownerDocument;
    this.spoken = doc.createElement("span");
    Object.assign(this.spoken.style, { position: "absolute", width: "1px", height: "1px", overflow: "hidden", clipPath: "inset(50%)", whiteSpace: "nowrap" });
    this.digits = doc.createElement("span");
    this.digits.setAttribute("aria-hidden", "true");
    Object.assign(this.digits.style, { display: "inline-flex", fontVariantNumeric: "tabular-nums" });
    host.textContent = "";
    host.append(this.spoken, this.digits);
    this.put(text);
  }

  /** The number that the counter shows, or rolls to. */
  get text(): string {
    return this.shown;
  }

  /** Shows the number: it rolls from the one that shows (while it rolls, the digits that are nearer to coming than to going) to it. */
  set(text: string): void {
    if (text === this.shown) return;
    if (this.shown === "" || lessMotion()) this.put(text);
    else this.roll(text);
  }

  /** Puts the number there at once, with no roll: the one that the counter is made with, and what a person who asks for less motion sees. */
  private put(text: string): void {
    this.halt();
    for (const cell of this.cells) cell.box.remove();
    this.cells = Array.from(text).map((char) => this.cell(char));
    this.digits.append(...this.cells.map((cell) => cell.box));
    this.name(text);
  }

  private name(text: string): void {
    this.shown = text;
    this.spoken.textContent = text;
  }

  /** A place that shows the character (none for a place that its glyph comes to). */
  private cell(char: string): Cell {
    const box = this.host.ownerDocument.createElement("span");
    Object.assign(box.style, { position: "relative", display: "inline-block", textAlign: "center", width: isDigit(char) ? "1ch" : "" });
    const cell: Cell = { box, char, from: "", wait: 0, playing: [] };
    if (char !== "") {
      cell.glyph = this.glyph(char);
      box.append(cell.glyph);
    }
    return cell;
  }

  private glyph(char: string, over = false): HTMLElement {
    const glyph = this.host.ownerDocument.createElement("span");
    Object.assign(glyph.style, { display: "block" }, over ? { position: "absolute", left: "0", right: "0", top: "0" } : {});
    glyph.textContent = char;
    return glyph;
  }

  /** Stops what rolls, where it is: each place keeps the character that it is nearer to, and those that are gone are taken away. */
  private halt(): void {
    for (const cell of this.cells) {
      if (cell.playing.length === 0) continue;
      // How far it is along its way tells which of its two characters is nearer: the old one, as long as the new has not come half way.
      const time = cell.playing[0].currentTime as number | null;
      const seconds = time === null ? Infinity : time / 1000 - cell.wait;
      const char = eased(SPRINGS.fastSpatial, seconds) < 0.5 ? cell.from : cell.char;
      this.rest(cell, char);
    }
    this.cells = this.cells.filter((cell) => cell.char !== "");
  }

  /** Puts a place at rest, showing the character; a place that shows none is taken away. */
  private rest(cell: Cell, char: string): void {
    for (const animation of cell.playing.splice(0)) animation.cancel();
    cell.gone?.remove();
    cell.gone = undefined;
    cell.from = "";
    cell.char = char;
    if (char === "") {
      cell.box.remove();
      cell.glyph = undefined;
      return;
    }
    Object.assign(cell.box.style, { overflow: "", width: isDigit(char) ? "1ch" : "" });
    if (cell.glyph) {
      cell.glyph.textContent = char;
    } else {
      cell.glyph = this.glyph(char);
      cell.box.append(cell.glyph);
    }
  }

  private roll(text: string): void {
    // What shows now is what it rolls from: a roll that is going on is stopped where it is.
    this.halt();
    const before = this.cells.map((cell) => cell.char);
    const after = Array.from(text);
    const direction = numberGrows(text, before.join("")) ? 1 : -1;
    const spatial = SPRINGS.fastSpatial;
    const effects = SPRINGS.fastEffects;
    const duration = settleTime(spatial) * 1000;
    const count = Math.max(before.length, after.length);
    const places: Cell[] = [];
    const gained: Cell[] = [];
    for (let i = 0; i < count; i++) {
      const right = count - 1 - i;
      const at = before.length - 1 - right;
      const old = at >= 0 ? before[at] : "";
      const char = after[after.length - 1 - right] ?? "";
      let cell = at >= 0 ? this.cells[at] : undefined;
      if (!cell) {
        // A place that the number gains, to the left of the others: it is put there with the others that it gains, in the order of the number.
        cell = this.cell("");
        gained.push(cell);
      }
      places.push(cell);
      if (old === char) continue;
      const wait = (right * ROLL_STEP) / 1000;
      const timing = { duration, delay: wait * 1000, fill: "both" as const };
      Object.assign(cell.box.style, { overflow: "hidden", width: isDigit(old) || isDigit(char) ? "1ch" : "" });
      cell.from = old;
      cell.char = char;
      cell.wait = wait;
      if (cell.glyph) {
        // What is in the place goes out. Where another comes into the place it goes over it, and the new one is in the flow, which gives the place its size;
        // where none does it stays in the flow, so that the place keeps the width that it has until it is gone, as kit.Counter holds each place as wide as the
        // wider of its two characters. A digit's place has its width set (1ch), and a separator's has none but that of the comma that it holds.
        cell.gone = cell.glyph;
        if (char !== "") Object.assign(cell.gone.style, { position: "absolute", left: "0", right: "0", top: "0" });
        cell.playing.push(
          cell.gone.animate(
            frames(duration, (seconds) => ({
              transform: `translateY(${Math.round(-direction * eased(spatial, seconds) * 10000) / 100}%)`,
              opacity: Math.round((1 - eased(effects, seconds)) * 10000) / 10000,
            })),
            timing,
          ),
        );
        cell.glyph = undefined;
      }
      if (char !== "") {
        cell.glyph = this.glyph(char);
        cell.box.append(cell.glyph);
        cell.playing.push(
          cell.glyph.animate(
            frames(duration, (seconds) => ({
              transform: `translateY(${Math.round(direction * (1 - eased(spatial, seconds)) * 10000) / 100}%)`,
              opacity: Math.round(eased(effects, seconds) * 10000) / 10000,
            })),
            timing,
          ),
        );
      }
      // The place is at rest when what plays in it is over.
      let left = cell.playing.length;
      for (const animation of cell.playing) {
        animation.onfinish = () => {
          if (--left > 0) return;
          const rested = cell;
          this.rest(rested, rested.char);
          if (rested.char === "") this.cells = this.cells.filter((other) => other !== rested);
        };
      }
    }
    this.digits.prepend(...gained.map((cell) => cell.box));
    this.cells = places;
    this.name(text);
  }
}

const counters = new WeakMap<HTMLElement, Counter>();

/**
 * Shows the number in the host through the counter that the host has, which is made the first time and kept: the way for a page that
 * renders again to show a number, as the page keeps the host (lit-html keeps the nodes of a template that it renders again), so that
 * the number rolls from the one that was there and no second counter takes its place. The host holds nothing else.
 *
 *     count(span, String(plugins.length));
 */
export function count(host: HTMLElement, text: string): Counter {
  const kept = counters.get(host);
  if (kept) {
    kept.set(text);
    return kept;
  }
  const counter = new Counter(host, text);
  counters.set(host, counter);
  return counter;
}

// ---------------------------------------------------------------------------------------------------------------------
// Lift

/** A value that follows a spring, as the lift has it: where it is, how fast, where it goes and since when (milliseconds), so that a new target takes over from where it is, at the speed that it has. */
interface Track {
  value: number;
  velocity: number;
  target: number;
  at: number;
  spring: Spring;
}

/** Where a track is at a time, and how fast it goes. */
function trackAt(track: Track, now: number): [number, number] {
  const [x, v] = step(track.spring, track.value - track.target, track.velocity, Math.max(now - track.at, 0) / 1000);
  return [track.target + x, v];
}

/** The keyframes of a track from the time it set off to the time it comes to rest, and how long that is, in milliseconds. */
function trackFrames(track: Track, key: (value: number) => Keyframe): { keyframes: Keyframe[]; duration: number } {
  const unit = Math.max(Math.abs(track.target - track.value), Math.abs(track.velocity) / 10, 1e-6);
  let duration = FRAME;
  for (; duration < 2000; duration += FRAME) {
    const [x, v] = step(track.spring, track.value - track.target, track.velocity, duration / 1000);
    if (Math.abs(x) < 0.001 * unit && Math.abs(v) < 0.01 * unit) break;
  }
  const keyframes: Keyframe[] = [];
  for (let t = 0; t < duration; t += FRAME) keyframes.push({ ...key(trackAt(track, track.at + t)[0]), offset: t / duration });
  keyframes.push({ ...key(track.target), offset: 1 });
  return { keyframes, duration };
}

/** What takes the lift away from each element that has one. */
const lifted = new WeakMap<HTMLElement, () => void>();

/** The shadow of a surface at a level of the scale of elevation, as kit.shadowsAt casts it: a sharp one under the edge and a soft one around. */
function shadowAt(level: number): string {
  return `0 ${level}px ${level * 2}px rgba(0,0,0,.3),0 ${level / 2}px ${level}px rgba(0,0,0,.15)`;
}

/**
 * Has the element rise LIFT_RISE pixels and its shadow grow by LIFT_LEVELS levels of the scale of elevation, from the `level` that it
 * has at rest (1 by default), while the pointer is over it or the keyboard has the focus on it: the rise on the fast spatial spring,
 * which overshoots a little, so that it settles as a thing does, and the shadow on the fast effects spring, which does not. A pointer
 * that leaves while the element is on its way up turns it round from where it is, at the speed that it has. The element must have no
 * `transform` of its own. The shadow is a layer inside the element that fades in, so that the rise and the fade are all that moves and
 * the compositor draws them; the function returns what takes the layer away and the listeners with it. An element is lifted once,
 * whatever number of times a page that renders again asks: the second call gives what the first gave. For a person who asks for less
 * motion the element is lifted at once. `clock` tells the time in milliseconds, for a test.
 */
export function lift(element: HTMLElement, options: { level?: number; clock?: () => number } = {}): () => void {
  const had = lifted.get(element);
  if (had) return had;
  const clock = options.clock ?? (() => performance.now());
  const level = options.level ?? 1;
  const shade = element.ownerDocument.createElement("span");
  shade.setAttribute("aria-hidden", "true");
  Object.assign(shade.style, {
    position: "absolute",
    top: "0",
    right: "0",
    bottom: "0",
    left: "0",
    borderRadius: "inherit",
    pointerEvents: "none",
    opacity: "0",
    boxShadow: shadowAt(level + LIFT_LEVELS),
  });
  element.append(shade);
  const spatial = SPRINGS.fastSpatial;
  const effects = SPRINGS.fastEffects;
  let rise: Track = { value: 0, velocity: 0, target: 0, at: clock(), spring: spatial };
  let glow: Track = { value: 0, velocity: 0, target: 0, at: clock(), spring: effects };
  const playing: Animation[] = [];
  let hovered = false;
  let focused = false;
  let raised = false;

  const commitRise = (): void => {
    element.style.transform = rise.target === 0 ? "" : `translateY(${px(rise.target)})`;
  };
  const commitGlow = (): void => {
    shade.style.opacity = String(glow.target);
  };
  const play = (track: Track, node: HTMLElement, key: (value: number) => Keyframe, commit: () => void): void => {
    const { keyframes, duration } = trackFrames(track, key);
    const animation = node.animate(keyframes, { duration, fill: "both" });
    playing.push(animation);
    animation.onfinish = () => {
      // At rest, the element holds where it ends and nothing plays.
      commit();
      playing.splice(playing.indexOf(animation), 1);
      animation.cancel();
    };
  };
  const go = (up: boolean): void => {
    const now = clock();
    for (const animation of playing.splice(0)) animation.cancel();
    // Each takes over from where it is, at the speed that it has.
    const [riseNow, riseSpeed] = trackAt(rise, now);
    const [glowNow, glowSpeed] = trackAt(glow, now);
    const to = { rise: up ? -LIFT_RISE : 0, glow: up ? 1 : 0 };
    if (lessMotion()) {
      rise = { value: to.rise, velocity: 0, target: to.rise, at: now, spring: spatial };
      glow = { value: to.glow, velocity: 0, target: to.glow, at: now, spring: effects };
      commitRise();
      commitGlow();
      return;
    }
    rise = { value: riseNow, velocity: riseSpeed, target: to.rise, at: now, spring: spatial };
    glow = { value: glowNow, velocity: glowSpeed, target: to.glow, at: now, spring: effects };
    play(rise, element, (value) => ({ transform: `translateY(${px(value)})` }), commitRise);
    play(glow, shade, (value) => ({ opacity: Math.round(value * 10000) / 10000 }), commitGlow);
  };
  const update = (): void => {
    const want = hovered || focused;
    if (want === raised) return;
    raised = want;
    go(want);
  };
  const enter = (event: Event): void => {
    // A finger is not a pointer that rests over an element: a touch lifts nothing.
    if ((event as PointerEvent).pointerType === "touch") return;
    hovered = true;
    update();
  };
  const leave = (): void => {
    hovered = false;
    update();
  };
  const focus = (): void => {
    focused = element.matches(":focus-visible");
    update();
  };
  const blur = (): void => {
    focused = false;
    update();
  };
  element.addEventListener("pointerenter", enter);
  element.addEventListener("pointerleave", leave);
  element.addEventListener("focusin", focus);
  element.addEventListener("focusout", blur);
  const dispose = (): void => {
    element.removeEventListener("pointerenter", enter);
    element.removeEventListener("pointerleave", leave);
    element.removeEventListener("focusin", focus);
    element.removeEventListener("focusout", blur);
    for (const animation of playing.splice(0)) animation.cancel();
    shade.remove();
    element.style.transform = "";
    lifted.delete(element);
  };
  lifted.set(element, dispose);
  return dispose;
}

// ---------------------------------------------------------------------------------------------------------------------
// Reorder

// What plays on each element that glides, so that the next change takes over from it.
const gliding = new WeakMap<Element, Animation>();

/**
 * Has the elements that `change` moves glide to their new places, on the default spatial spring, and not jump there (FLIP: the layout
 * puts them where they end, and what is drawn goes from where they were). `elements` gives the elements of the list now, and is
 * called before and after `change`, which makes the page anew; an element is the same one before and after if it is the same node, or
 * has the same `data-flip` where a change makes its nodes anew. Only what was in the list and is in it still moves, and by `transform`
 * alone; an element that is on its way takes over from where it is drawn. A person who asks for less motion gets the change and no glide.
 */
export function flip(elements: () => Iterable<HTMLElement>, change: () => void): void {
  if (lessMotion()) {
    change();
    return;
  }
  const keyOf = (element: HTMLElement): unknown => element.dataset?.flip || element;
  const first = new Map<unknown, DOMRect>();
  for (const element of elements()) first.set(keyOf(element), element.getBoundingClientRect());
  // Where they are drawn is where they glide from; what plays on them is over, so that they are measured where the layout puts them.
  for (const element of elements()) gliding.get(element)?.cancel();
  change();
  const spatial = SPRINGS.defaultSpatial;
  const duration = settleTime(spatial) * 1000;
  for (const element of elements()) {
    const before = first.get(keyOf(element));
    if (!before) continue;
    const after = element.getBoundingClientRect();
    const dx = before.left - after.left;
    const dy = before.top - after.top;
    if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5) continue;
    const animation = element.animate(
      frames(duration, (seconds) => {
        const left = 1 - eased(spatial, seconds);
        return { transform: `translate(${px(dx * left)},${px(dy * left)})` };
      }),
      { duration },
    );
    gliding.set(element, animation);
    animation.onfinish = () => {
      if (gliding.get(element) === animation) gliding.delete(element);
    };
  }
}
