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

// The end of a scroll that stretches (docs/en/dev/design-system.md#the-motion-of-the-frame): where the wheel pushes a list that is at
// its end, what it holds moves on with the wheel, as far as a band that resists allows (a rubber band: the farther, the harder), and
// the rows are drawn apart as they go, the one that is farthest from the edge that is pushed the most and the one at it the least, so
// that the list stretches and is not only shifted. When the wheel stops it goes back on a spring that goes a little past its place and
// settles. Where the browser has an overscroll of its own (macOS, iOS and Android: the style sheet keeps `overscroll-behavior:
// contain`, which leaves it) this does nothing. The only thing that runs between the first push and the end of the spring is one timer
// that sees the wheel stop, and nothing runs after.

import { SPRINGS } from "./spring";
import { eased, px, springFrames, timeOf } from "./spring-frames";
import { lessMotion } from "./transition";

/** The scrollers that stretch: the results of the palette, the rail and the menus. */
export const SCROLLERS = ".paletteresults, .rail, .menu";

/** How far what a scroller holds moves at the most, in pixels, for the row that is farthest from the edge that is pushed: the stretch approaches this, and never reaches it. */
export const STRETCH_MOST = 28;
/** How much of that the row at the edge that is pushed moves, as a share of it: the rows between go from this to all of it, so that they are drawn apart. */
export const STRETCH_FLOOR = 0.3;
/** How much of what the wheel moves the stretch follows at first, as a share of it (the rest is the resistance of the band). */
export const STRETCH_GRIP = 0.5;
/** How long the wheel has to stop for, in milliseconds, before what is stretched goes back. */
export const STRETCH_QUIET = 90;

/** What a scroller has of a stretch: what the wheel has asked for, unreduced (the stretch is a function of it), and the timer that sees the wheel stop. */
interface Held {
  asked: number;
  timer: number | null;
  back: Animation[];
}

const held = new WeakMap<HTMLElement, Held>();

/** The timers that see the wheel stop, which a test replaces. */
export interface Timers {
  set(run: () => void, ms: number): number;
  clear(id: number): void;
}

const browserTimers: Timers = {
  set: (run, ms) => window.setTimeout(run, ms),
  clear: (id) => window.clearTimeout(id),
};

/** Whether the browser has an overscroll of its own, which the style sheet leaves it: the platforms of the touch and of the trackpad that bounces. */
export function overscrolls(userAgent = typeof navigator !== "undefined" ? navigator.userAgent : ""): boolean {
  return /Macintosh|Mac OS X|iPhone|iPad|iPod|Android/i.test(userAgent);
}

/** How far `asked` pixels of wheel draw what the scroller holds out: a rubber band, which follows STRETCH_GRIP of the wheel at first and approaches STRETCH_MOST. */
export function band(asked: number): number {
  const reach = Math.abs(asked) * STRETCH_GRIP;
  return Math.sign(asked) * STRETCH_MOST * (1 - Math.exp(-reach / STRETCH_MOST));
}

/** What a scroller holds, which the stretch moves: its children. */
const contents = (scroller: HTMLElement): HTMLElement[] => Array.from(scroller.children) as HTMLElement[];

/** The share of the movement that each of `count` rows has, in their order, for the `edge` that is pushed: the row farthest from it moves all of it, and the one at it STRETCH_FLOOR of it. */
export function shares(count: number, edge: "start" | "end"): number[] {
  if (count <= 1) return Array.from({ length: count }, () => 1);
  return Array.from({ length: count }, (_, at) => {
    const away = edge === "end" ? (count - 1 - at) / (count - 1) : at / (count - 1);
    return STRETCH_FLOOR + (1 - STRETCH_FLOOR) * away;
  });
}

/** Where the row at `at` of the rows of a scroller is, in pixels, for a pull of `pull` (positive for the end, negative for the start): it goes with the wheel, which moves what is held the other way. */
const offsetOf = (pull: number, share: number): number => -pull * share;

/** Draws what the scroller holds moved by `pull` pixels, positive where the end is pushed and negative where the start is, and cleared where it is 0. */
function draw(scroller: HTMLElement, pull: number): void {
  const children = contents(scroller);
  const share = shares(children.length, pull > 0 ? "end" : "start");
  children.forEach((child, at) => {
    child.style.transform = pull === 0 ? "" : `translateY(${px(offsetOf(pull, share[at]))})`;
  });
}

/** Whether the wheel pushes the scroller past its end, and which end: it is the end that it is pushed toward. */
export function pushed(scroller: HTMLElement, deltaY: number): "start" | "end" | null {
  if (scroller.scrollHeight <= scroller.clientHeight + 1 || deltaY === 0) return null;
  if (deltaY < 0 && scroller.scrollTop <= 0) return "start";
  if (deltaY > 0 && scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 1) return "end";
  return null;
}

/** Sends what is drawn out back where it was, from where it is, on the default spring of space (which goes a little past and settles). */
function release(scroller: HTMLElement): void {
  const state = held.get(scroller);
  if (!state) return;
  state.timer = null;
  const from = band(state.asked);
  const children = contents(scroller);
  state.asked = 0;
  draw(scroller, 0);
  if (lessMotion() || from === 0 || children.length === 0 || typeof children[0].animate !== "function") {
    held.delete(scroller);
    return;
  }
  const spatial = SPRINGS.defaultSpatial;
  const duration = timeOf(spatial);
  const share = shares(children.length, from > 0 ? "end" : "start");
  const batch: Animation[] = [];
  let left = children.length;
  const done = () => {
    if (--left > 0) return;
    // A wheel that came while they played has taken over: what it holds is its own.
    if (state.back === batch) state.back = [];
    if (state.back.length === 0 && state.asked === 0 && state.timer === null && held.get(scroller) === state) held.delete(scroller);
  };
  children.forEach((child, at) => {
    const animation = child.animate(springFrames(duration, (seconds) => ({ transform: `translateY(${px(offsetOf(from, share[at]) * (1 - eased(spatial, seconds)))})` })), { duration });
    animation.onfinish = done;
    animation.oncancel = done;
    batch.push(animation);
  });
  state.back = batch;
}

/**
 * Hears a push of the wheel at `scroller`: where the scroller is at its end and the wheel goes on, what it holds is drawn out from the
 * edge, and goes back once the wheel has stopped. Nothing moves where the scroller is not at an end, where there is nothing to scroll, and
 * for a person who asks for less motion; a push the other way first takes up what was drawn out. Returns whether it drew anything.
 */
export function push(scroller: HTMLElement, deltaY: number, timers: Timers = browserTimers): boolean {
  if (lessMotion()) return false;
  const end = pushed(scroller, deltaY);
  let state = held.get(scroller);
  if (!end) {
    // A push that takes up what was drawn out follows the wheel back.
    if (state && state.asked !== 0 && Math.sign(deltaY) !== Math.sign(state.asked)) {
      state.asked = Math.sign(state.asked) * Math.max(Math.abs(state.asked) - Math.abs(deltaY), 0);
      draw(scroller, band(state.asked));
      return true;
    }
    return false;
  }
  if (!state) {
    state = { asked: 0, timer: null, back: [] };
    held.set(scroller, state);
  }
  for (const animation of state.back.splice(0)) animation.cancel();
  // The cancelled ones may have been the last of the spring back, which lets the scroller go: it is held again, by this push.
  held.set(scroller, state);
  state.asked += deltaY;
  draw(scroller, band(state.asked));
  if (state.timer !== null) timers.clear(state.timer);
  state.timer = timers.set(() => release(scroller), STRETCH_QUIET);
  return true;
}

/** How far the scroller is drawn out now, in pixels, which a test reads. */
export function drawn(scroller: HTMLElement): number {
  const state = held.get(scroller);
  return state ? band(state.asked) : 0;
}

/** Starts to hear the wheel on the document, where the browser has no overscroll of its own. Returns what stops it. */
export function installStretch(doc: Document, userAgent?: string): () => void {
  if (overscrolls(userAgent)) return () => {};
  const listener = (event: Event) => {
    const wheel = event as WheelEvent;
    const target = wheel.target as HTMLElement | null;
    const scroller = target && typeof target.closest === "function" ? target.closest<HTMLElement>(SCROLLERS) : null;
    if (scroller) push(scroller, wheel.deltaMode === 1 ? wheel.deltaY * 16 : wheel.deltaY);
  };
  doc.addEventListener("wheel", listener, { passive: true });
  return () => doc.removeEventListener("wheel", listener);
}
