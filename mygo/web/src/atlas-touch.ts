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

// Where the pointer is on the map, and when and where it last pressed it, which the small detail of the map (atlas-life.ts)
// leans, gathers and ripples by. The element of the map (atlas.ts) hands its drawing only whether the pointer is over a node;
// the pointer itself is noted here, by listeners that the drawing puts on the element that holds its canvas the first time it
// draws. They only note: the map is drawn as often as its clock asks for (awake.ts), and the clock is held while the pointer is
// over the map, so that each frame reads where the pointer is now.

/** What the pointer did on the map, in pixels of the map. */
export interface Touch {
  /** Whether the pointer is over the map, and where, as of its last move. */
  over: boolean;
  x: number;
  y: number;
  /** When the map was last pressed (milliseconds of the clock of the page, `performance.now()`), where, and how many presses so far. */
  pressedAt: number;
  pressX: number;
  pressY: number;
  presses: number;
}

const trackers = new WeakMap<Element, Touch>();

/** A touch that nothing has touched. */
export function untouched(): Touch {
  return { over: false, x: 0, y: 0, pressedAt: -Infinity, pressX: 0, pressY: 0, presses: 0 };
}

/**
 * What the pointer did on the element `host`, which holds the canvas of a map: its listeners are put on the element the first time it
 * is asked for. Nothing for no element, as in a test that draws without a page.
 */
export function trackerOf(host: Element | null | undefined): Touch | null {
  if (!host || typeof host.addEventListener !== "function") return null;
  let touch = trackers.get(host);
  if (touch) return touch;
  const fresh = untouched();
  touch = fresh;
  trackers.set(host, fresh);
  const at = (event: PointerEvent) => {
    const box = host.getBoundingClientRect();
    return { x: event.clientX - box.left, y: event.clientY - box.top };
  };
  host.addEventListener("pointermove", (event) => {
    if (!(event as PointerEvent).isPrimary) return;
    Object.assign(fresh, { over: true }, at(event as PointerEvent));
  });
  host.addEventListener("pointerleave", () => {
    fresh.over = false;
  });
  host.addEventListener("pointerdown", (event) => {
    const down = event as PointerEvent;
    if (!down.isPrimary || down.button !== 0) return;
    const place = at(down);
    Object.assign(fresh, { over: true, x: place.x, y: place.y, pressX: place.x, pressY: place.y, pressedAt: performance.now() });
    fresh.presses++;
  });
  host.addEventListener("pointercancel", () => {
    fresh.over = false;
  });
  return touch;
}
