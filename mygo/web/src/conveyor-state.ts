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

// What one conveyor remembers between its frames, beside the clock of its picture (awake.ts), as the desktop's does
// (mygo/ui/picture/conveyor_state.go): where the pointer is and what it did, the turn of its gears, the springs of what leans, hops
// and follows (the picture's own `Motions`, one key for each part that moves, so that no two move as one) and the numbers of the
// frame that the parts of the scene share. It is found by the `Motions` of the picture, which lives as long as the picture does.

import { Gears } from "./conveyor-motion";
import type { Point } from "./camera";
import type { Motions, Spring } from "./spring";

/** What the events of the pointer tell the conveyor: where it is and when it pressed. */
export interface PointerLook {
  /** Where the pointer was last over the picture, in pixels from its top left corner; `set` says that it was. */
  x: number;
  y: number;
  set: boolean;
  /** Whether the pointer is over the picture now. */
  over: boolean;
  /** When the pointer last pressed the picture (milliseconds), and where; null before the first press. */
  pressedAt: number | null;
  pressX: number;
  pressY: number;
}

/**
 * The numbers of one frame of the conveyor that its parts share: they are made once, at the start of the frame, by `prepare`
 * (conveyor-scene.ts), and read by each part that draws.
 */
export interface Nums {
  /** The energy and the phase of the clock: what moves by itself moves by sin(ph) and as far as e lets it. */
  e: number;
  ph: number;
  /** How near the pointer is, and where it looks, in pixels; and how much the picture is looked at, which needs no position. */
  pres: number;
  attn: number;
  gaze: Point;
  /** The seconds since the parcel changed what it is doing, since the pointer pressed the picture and since it ended; each a long time for none. */
  since: number;
  tPress: number;
  tEnded: number;
  /** The pose of the parcel: its centre x, its bottom y, its z, its size, its lean and how far it has gone into the bin. */
  x: number;
  y: number;
  z: number;
  w: number;
  h: number;
  d: number;
  lean: number;
  slide: number;
  /** How high a press has thrown the parcel, in units. */
  hop: number;
  /** Where the stamp is in its cycle, 0 to 1 (-1 where it does not run), and the seconds since it struck (-1 before its strike). */
  stamp: number;
  hit: number;
  /** Where the beam that scans the parcel is, 0 to 1 along its way (-1 where it does not run). */
  beam: number;
  /** How far the gears have turned, in teeth. */
  drive: number;
  /** How glad the helper is, from 0 to 1; how sad. */
  cheer: number;
  sad: number;
  /** Whether the parcel is there to be seen. */
  shown: boolean;
  /** Seconds since the picture was first drawn, a long time for one that has no clock or none that moves (entry). */
  age: number;
  /**
   * How far the light of the room has swelled for a version that landed, and dip how far its lights are out for one that failed, each
   * from 0 to 1 and 0 at rest (roomSwell, roomFlicker); jolt is how far the room is shaken for it, in pixels.
   */
  flash: number;
  dip: number;
  jolt: Point;
}

/** The numbers of a frame that has not been prepared. */
export function emptyNums(): Nums {
  return {
    e: 0, ph: 0, pres: 0, attn: 0, gaze: { x: 0, y: 0 }, since: 1e3, tPress: 1e3, tEnded: 1e3,
    x: 0, y: 0, z: 0, w: 0, h: 0, d: 0, lean: 0, slide: 0, hop: 0, stamp: -1, hit: -1, beam: -1, drive: 0, cheer: 0, sad: 0, shown: false,
    age: 1e3, flash: 0, dip: 0, jolt: { x: 0, y: 0 },
  };
}

/** What one conveyor remembers: see the top of the file. */
export class ConveyorState {
  readonly look: PointerLook = { x: 0, y: 0, set: false, over: false, pressedAt: null, pressX: 0, pressY: 0 };
  readonly gears = new Gears();
  n: Nums = emptyNums();
  /** The springs that have begun to move: a spring begins at the place that it is given the first time, as those of the desktop begin at 0. */
  private readonly started = new Set<string>();
  private element: HTMLElement | null = null;
  private stop: (() => void) | null = null;

  /** Lets the springs begin anew, as for a parcel that comes to the queue. */
  forget(): void {
    this.started.clear();
  }

  /** Whether the spring `key` has begun. */
  has(key: string): boolean {
    return this.started.has(key);
  }

  begin(key: string): void {
    this.started.add(key);
  }

  /** Has the events of the pointer over `element` tell the conveyor where it is and when it pressed; the same element once is enough. */
  watch(element: HTMLElement | null | undefined, now: () => number = () => performance.now()): void {
    if (!element || element === this.element) return;
    this.stop?.();
    this.element = element;
    this.stop = watchPointer(element, this.look, now);
  }

  /** Lets go of the element that it watches. */
  unwatch(): void {
    this.stop?.();
    this.stop = null;
    this.element = null;
  }
}

/**
 * Has the pointer that moves over `element`, and that presses it, tell `look` where it is and when it pressed: the helper looks at
 * it, what is near it leans, and a press makes a ring and has the parcel hop. It adds to what the picture does with the pointer
 * already (the turn of the view, the clock). Returns what lets go of it.
 */
export function watchPointer(element: HTMLElement, look: PointerLook, now: () => number = () => performance.now()): () => void {
  const place = (event: PointerEvent) => {
    const box = element.getBoundingClientRect();
    look.x = event.clientX - box.left;
    look.y = event.clientY - box.top;
    look.set = true;
  };
  const listeners: [string, (event: PointerEvent) => void][] = [
    ["pointerenter", (event) => { look.over = true; place(event); }],
    ["pointermove", place],
    [
      "pointerdown",
      (event) => {
        look.over = true;
        place(event);
        look.pressedAt = now();
        look.pressX = look.x;
        look.pressY = look.y;
      },
    ],
    ["pointerleave", () => { look.over = false; }],
    ["pointercancel", () => { look.over = false; }],
  ];
  for (const [type, listener] of listeners) element.addEventListener(type, listener as EventListener, { passive: true });
  return () => {
    for (const [type, listener] of listeners) element.removeEventListener(type, listener as EventListener);
  };
}

const states = new WeakMap<object, ConveyorState>();

/** The state of the conveyor whose springs are `motions`: made at its first frame, and let go of with it. */
export function stateOf(motions: Motions): ConveyorState {
  let state = states.get(motions);
  if (!state) {
    state = new ConveyorState();
    states.set(motions, state);
  }
  return state;
}

/**
 * Moves the spring `key` of the conveyor towards `target` on `spring`, and says where it is. A spring begins where `from` says
 * (0, as those of the desktop do) the first time, and goes from there to its target; with less motion it is at its target at once.
 */
export function ease(motions: Motions, state: ConveyorState, key: string, target: number, spring: Spring, now: number, from = 0): number {
  if (!state.has(key)) {
    motions.set(key, from, now);
    state.begin(key);
  }
  return motions.to(key, target, spring, now);
}

/** Puts the spring `key` of the conveyor at `value`, at rest. */
export function put(motions: Motions, state: ConveyorState, key: string, value: number, now: number): void {
  motions.set(key, value, now);
  state.begin(key);
}
