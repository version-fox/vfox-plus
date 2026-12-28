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

// The rail is awake while it is touched (docs/en/dev/design-system.md#awake-on-touch): the mark of the product breathes and turns
// to the pointer, and the icons of the destinations lean toward it, each on a spring of its own, like iron toward a magnet. The
// region has an entrance burst when the page is shown, wakes with the pointer, the keys and the wheel and with the change of the
// destination, and eases across WEB_TAIL to the composition that is still: from then on it asks for no frame, and sets no timer.
// A hidden page and a window that lost the focus stop it at once, and with less motion it is drawn once, still.

import { Awake, AwakeLoop, browserHost, ENTRANCE_BURST, followWindow, type AwakeHost, type Pulse, touches, WEB_TAIL } from "./awake";
import { breath } from "./motion";
import { SPRINGS, step, type Spring } from "./spring";
import { round } from "./spring-frames";
import { lessMotion } from "./transition";

/** How far an icon leans toward the pointer at the most, in pixels, and how near the pointer has to be for it to: the leaning is nothing beyond this. */
export const MAGNET = 3;
export const MAGNET_REACH = 96;
/** How far the mark moves toward the pointer at the most, in pixels, and how far it turns toward it, in degrees, on top of its breath. */
export const MARK_REACH = 2.5;
export const MARK_TURN = 5;

/** The spring that an icon leans on. */
const LEAN: Spring = SPRINGS.fastSpatial;

/** The longest that a frame is stepped by, in seconds: a frame that comes late does not throw an icon. */
const MAX_STEP = 0.1;

/** A value on a spring: where it is, and how fast it goes. */
interface Follow {
  x: number;
  vx: number;
  y: number;
  vy: number;
}

/** Where the pointer is over the rail, in pixels of the window, or none while it is not. */
interface Pointer {
  x: number;
  y: number;
}

/** The magnetic pull on a point at (x, y) of the window: the way it leans (a vector of at most 1) toward the pointer, and nothing beyond MAGNET_REACH. */
export function pull(pointer: Pointer | null, x: number, y: number): { x: number; y: number } {
  if (!pointer) return { x: 0, y: 0 };
  const dx = pointer.x - x;
  const dy = pointer.y - y;
  const distance = Math.hypot(dx, dy);
  if (distance < 0.001 || distance >= MAGNET_REACH) return { x: 0, y: 0 };
  // Strongest nearby, and to nothing at the edge of its reach.
  const strength = (1 - distance / MAGNET_REACH) ** 2;
  return { x: (dx / distance) * strength, y: (dy / distance) * strength };
}

/** The rail, with what is awake in it. */
export class RailLife {
  readonly clock = new Awake({ tail: WEB_TAIL, entrance: ENTRANCE_BURST });
  readonly loop: AwakeLoop;
  private pointer: Pointer | null = null;
  private readonly follows = new Map<HTMLElement, Follow>();
  private last: number | null = null;
  private stopTouches: (() => void) | null = null;
  private stopWindow: (() => void) | null = null;
  private readonly moved: EventListener;
  private readonly left: EventListener;

  constructor(
    readonly rail: HTMLElement,
    private readonly host: AwakeHost = browserHost(lessMotion),
  ) {
    this.loop = new AwakeLoop(this.clock, (pulse, now) => this.paint(pulse, now), host);
    this.moved = (event) => {
      const at = event as PointerEvent;
      if (at.pointerType === "touch") return;
      this.pointer = { x: at.clientX, y: at.clientY };
    };
    this.left = () => {
      this.pointer = null;
    };
  }

  /** The mark of the product, and the icons of the destinations that lean. */
  private mark(): HTMLElement | null {
    return this.rail.querySelector<HTMLElement>(".brand .mark");
  }

  private icons(): HTMLElement[] {
    return Array.from(this.rail.querySelectorAll<HTMLElement>(".dest .pill .ic"));
  }

  /** Starts to follow what touches the rail and the window, and has the rail come awake for its entrance. */
  start(): void {
    // The pointer touches the rail where it comes onto it and where it moves over it, and the rail rests after the tail though the pointer
    // stays: each frame of the rail reads the layout of its icons, and a pointer that rests on it must not ask for them for ever.
    this.stopTouches = touches(this.rail, this.loop, "poked");
    this.rail.addEventListener("pointermove", this.moved, { passive: true });
    this.rail.addEventListener("pointerleave", this.left, { passive: true });
    this.rail.addEventListener("pointercancel", this.left, { passive: true });
    this.stopWindow = followWindow(this.clock, this.host, () => this.loop.wake());
    this.loop.connect();
    this.loop.poke("entrance");
  }

  /** Takes every listener away, asks for no frame, and puts everything back where it rests. */
  stop(): void {
    this.stopTouches?.();
    this.stopWindow?.();
    this.stopTouches = null;
    this.stopWindow = null;
    this.rail.removeEventListener("pointermove", this.moved);
    this.rail.removeEventListener("pointerleave", this.left);
    this.rail.removeEventListener("pointercancel", this.left);
    this.loop.disconnect();
    this.rest();
  }

  /** The destination changed, or something else of the state: the rail wakes for it. */
  stir(): void {
    this.loop.poke("state");
  }

  /** Puts the mark and the icons where they rest. */
  private rest(): void {
    const mark = this.mark();
    for (const property of ["scale", "rotate", "translate"]) mark?.style.removeProperty(property);
    for (const [icon] of this.follows) icon.style.removeProperty("translate");
    this.follows.clear();
    this.last = null;
  }

  private paint(pulse: Pulse, now: number): void {
    // The last frame of the awake time is the one that says so: everything is where it rests, whatever it was still following, as no frame comes after it.
    if (!pulse.awake || (pulse.energy <= 0 && this.follows.size === 0 && this.last === null)) {
      this.rest();
      return;
    }
    const dt = this.last === null ? 0 : Math.min(Math.max((now - this.last) / 1000, 0), MAX_STEP);
    this.last = now;
    const energy = pulse.energy;
    const pointer = this.pointer;

    // What is read is read before anything is written, so that the layout is asked for once in a frame and not after each write.
    const mark = this.mark();
    const markBox = mark && energy > 0 ? mark.getBoundingClientRect() : null;
    const icons = this.icons();
    const boxes = new Map<HTMLElement, DOMRect>();
    if (energy > 0 || this.follows.size > 0) {
      for (const icon of icons) {
        if (this.follows.has(icon) || (energy > 0 && pointer)) boxes.set(icon, icon.getBoundingClientRect());
      }
    }
    if (mark) this.paintMark(mark, markBox, pulse, pointer);

    let moving = false;
    for (const icon of icons) {
      let follow = this.follows.get(icon);
      if (!follow) {
        if (energy <= 0 || !pointer) continue;
        follow = { x: 0, vx: 0, y: 0, vy: 0 };
        this.follows.set(icon, follow);
      }
      const box = boxes.get(icon) ?? icon.getBoundingClientRect();
      const lean = pull(pointer, box.left + box.width / 2 - follow.x, box.top + box.height / 2 - follow.y);
      const targetX = lean.x * MAGNET * energy;
      const targetY = lean.y * MAGNET * energy;
      [follow.x, follow.vx] = this.spring(follow.x, follow.vx, targetX, dt);
      [follow.y, follow.vy] = this.spring(follow.y, follow.vy, targetY, dt);
      const settled = Math.abs(follow.x - targetX) < 0.01 && Math.abs(follow.y - targetY) < 0.01 && Math.abs(follow.vx) < 0.05 && Math.abs(follow.vy) < 0.05;
      if (settled && targetX === 0 && targetY === 0) {
        icon.style.removeProperty("translate");
        this.follows.delete(icon);
        continue;
      }
      moving ||= !settled;
      icon.style.translate = `${round(follow.x, 3)}px ${round(follow.y, 3)}px`;
    }
    if (energy <= 0 && !moving && this.follows.size === 0) this.last = null;
  }

  private spring(at: number, speed: number, target: number, dt: number): [number, number] {
    if (dt <= 0) return [at, speed];
    const [x, v] = step(LEAN, at - target, speed, dt);
    return [target + x, v];
  }

  /** The mark breathes with its energy, and turns and moves a little toward the pointer. */
  private paintMark(mark: HTMLElement, box: DOMRect | null, pulse: Pulse, pointer: Pointer | null): void {
    if (pulse.energy <= 0 || !box) {
      for (const property of ["scale", "rotate", "translate"]) mark.style.removeProperty(property);
      return;
    }
    const look = breath(pulse.energy, pulse.phase);
    const lean = pull(pointer, box.left + box.width / 2, box.top + box.height / 2);
    // The pointer is a long way off the mark most of the time: it leans toward it from anywhere on the rail, by the share of its reach that it is at.
    const toward = pointer ? Math.max(Math.min((pointer.x - (box.left + box.width / 2)) / MAGNET_REACH, 1), -1) : 0;
    mark.style.scale = String(round(look.scale, 5));
    mark.style.rotate = `${round(look.turn + ((MARK_TURN * Math.PI) / 180) * toward * pulse.energy, 5)}rad`;
    mark.style.translate = `${round(lean.x * MARK_REACH * pulse.energy, 3)}px ${round(lean.y * MARK_REACH * pulse.energy, 3)}px`;
  }
}

let life: RailLife | null = null;

/** Starts what is awake in the rail, once: the same rail gives the same, and is never started twice. */
export function startRailLife(rail: HTMLElement, host?: AwakeHost): RailLife {
  if (life && life.rail === rail) return life;
  life?.stop();
  life = new RailLife(rail, host);
  life.start();
  return life;
}

/** Wakes the rail, as its destination changed. */
export function stirRail(): void {
  life?.stir();
}
