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

// The keyframes of a spring, for the motions of the frame of the page (rail-motion.ts, palette-motion.ts, stretch.ts): one keyframe
// at each frame of 60 Hz, from the exact solution of spring.ts, so that the browser draws a motion with no script of the page, and
// a motion that ends is exactly where it goes. They are what motion.ts and surfaces.ts do for their own, on the same springs, with
// no easing of their own.

import { position, settleTime } from "./motion";
import { step, type Spring } from "./spring";
import { settled } from "./surfaces";

/** How long a frame of a display of 60 Hz is, in milliseconds: the keyframes of a spring are this far apart. */
export const FRAME = 1000 / 60;

/** `value` rounded to `places` decimals. */
export const round = (value: number, places: number): number => {
  const unit = 10 ** places;
  return Math.round(value * unit) / unit;
};

/** A length in pixels, to a thousandth of one. */
export const px = (value: number): string => `${round(value, 3)}px`;

/** `value` kept from 0 to 1. */
export const clamp01 = (value: number): number => Math.min(Math.max(value, 0), 1);

/** How long the slowest of the springs takes to come to rest, in milliseconds: how long a motion that is on all of them lasts. */
export function timeOf(...springs: Spring[]): number {
  return Math.max(...springs.map(settleTime)) * 1000;
}

/**
 * The keyframes of a motion, one at each frame of 60 Hz up to `duration` milliseconds and one at its end, which `at` gives from the
 * time in seconds. The last is exactly where the motion goes: the one that `at` gives at the very end of it.
 */
export function springFrames(duration: number, at: (seconds: number) => Keyframe): Keyframe[] {
  const keyframes: Keyframe[] = [];
  for (let t = 0; t < duration; t += FRAME) keyframes.push({ ...at(t / 1000), offset: t / duration });
  keyframes.push({ ...at(duration / 1000), offset: 1 });
  return keyframes;
}

/** The curve of a spring that is drawn from rest at 0 to 1: its position, and exactly 1 once it is at rest. */
export function eased(spring: Spring, seconds: number): number {
  return seconds >= settleTime(spring) ? 1 : position(spring, seconds);
}

/** Where a value that a spring pulls from `from` to `to` is `seconds` after it was let go at rest: exactly `to` once the spring is at rest. */
export function along(spring: Spring, from: number, to: number, seconds: number): number {
  return settled(spring, from, to, 0, seconds);
}

/** A box in pixels: where an element is, and how large. */
export interface Rect {
  left: number;
  top: number;
  width: number;
  height: number;
}

/** The box of an element, relative to the box of `parent` (both as the window draws them). */
export function within(element: Element, parent: Element): Rect {
  const a = element.getBoundingClientRect();
  const b = parent.getBoundingClientRect();
  return { left: a.left - b.left, top: a.top - b.top, width: a.width, height: a.height };
}

/** Whether two boxes are the same to half a pixel. */
export function sameBox(a: Rect, b: Rect): boolean {
  return Math.abs(a.left - b.left) < 0.5 && Math.abs(a.top - b.top) < 0.5 && Math.abs(a.width - b.width) < 0.5 && Math.abs(a.height - b.height) < 0.5;
}

/** The four edges of a box, in pixels from the same origin. */
export interface Edges {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

const EDGES: (keyof Edges)[] = ["left", "top", "right", "bottom"];

export const edgesOf = (box: Rect): Edges => ({ left: box.left, top: box.top, right: box.left + box.width, bottom: box.top + box.height });

/** The box of four edges; an edge that has passed its opposite makes a box of no size, not a negative one. */
export const rectOf = (edges: Edges): Rect => ({
  left: edges.left,
  top: edges.top,
  width: Math.max(edges.right - edges.left, 0),
  height: Math.max(edges.bottom - edges.top, 0),
});

/** The springs that the edges of a box that moves are on: the edge that leads is on `lead`, the others on `follow` (the slower one). */
export interface Stretch {
  lead: Spring;
  follow: Spring;
}

/** A box that goes to another: each edge on a spring of its own, from where it was let go and at the speed that it had (pixels a second). */
export interface Flight {
  from: Edges;
  speed: Edges;
  to: Edges;
  springs: Record<keyof Edges, Spring>;
}

/**
 * The flight of a box from `from`, moving at `speed`, to `to`. On an axis that it moves along, the edge that leads (the far one in the
 * direction that it goes) is on `stretch.lead` and the other on `stretch.follow`, which is the slower, so that the box stretches as it
 * goes and draws together as it arrives, like a drop; on an axis that it does not move along, every edge is on `follow`.
 */
export function flight(from: Edges, speed: Edges, to: Edges, stretch: Stretch): Flight {
  const axis = (a0: number, a1: number, b0: number, b1: number): [Spring, Spring] => {
    const forward = b0 > a0 + 0.001 || b1 > a1 + 0.001;
    const backward = b0 < a0 - 0.001 || b1 < a1 - 0.001;
    if (forward === backward) return [stretch.follow, stretch.follow];
    return forward ? [stretch.follow, stretch.lead] : [stretch.lead, stretch.follow];
  };
  const [left, right] = axis(from.left, from.right, to.left, to.right);
  const [top, bottom] = axis(from.top, from.bottom, to.top, to.bottom);
  return { from, speed, to, springs: { left, top, right, bottom } };
}

/** Where the edges of a flight are `seconds` after it was let go, and how fast they move: exactly where they go once their springs are at rest. */
export function flightAt(f: Flight, seconds: number): { at: Edges; speed: Edges } {
  const at = { ...f.to };
  const speed: Edges = { left: 0, top: 0, right: 0, bottom: 0 };
  for (const edge of EDGES) {
    if (seconds <= 0) {
      at[edge] = f.from[edge];
      speed[edge] = f.speed[edge];
    } else if (seconds < settleTime(f.springs[edge])) {
      const [x, v] = step(f.springs[edge], f.from[edge] - f.to[edge], f.speed[edge], seconds);
      at[edge] = f.to[edge] + x;
      speed[edge] = v;
    }
  }
  return { at, speed };
}

/** How long a flight takes, in milliseconds: until the slowest of its springs is at rest. */
export function flightTime(f: Flight): number {
  return timeOf(...EDGES.map((edge) => f.springs[edge]));
}

/** The keyframes of a flight, as the `left`, `top`, `width` and `height` of the element that is the box, and the stretch of it (how far it is drawn out, 0 to 1) for `extra`. */
export function flightFrames(f: Flight, duration: number, extra?: (box: Rect, stretched: number) => Keyframe): Keyframe[] {
  const base = rectOf(f.to);
  return springFrames(duration, (seconds) => {
    const box = seconds * 1000 >= duration - 1e-6 ? base : rectOf(flightAt(f, seconds).at);
    const stretched = Math.min(Math.max((Math.max(box.width - base.width, 0) + Math.max(box.height - base.height, 0)) / 48, 0), 1);
    return { left: px(box.left), top: px(box.top), width: px(box.width), height: px(box.height), ...extra?.(box, stretched) };
  });
}
