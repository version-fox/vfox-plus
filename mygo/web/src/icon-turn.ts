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

// The icon that turns while its work runs and comes to rest upright when it ends, as the refresh button of the overview does
// (iconTurn of mygo/ui/overview_motion.go, and the same numbers on the phone): a turn each second while the work runs, and, as it
// ends, the icon goes on from where it is and settles on the next whole turn that is at least TURN_LEAD degrees ahead, on the fast
// spatial spring (which goes a little past its end) and at the speed that it had, so that nothing jumps. The turn is a Web Animation,
// not a class of the style sheet that goes on for ever and is taken away (which jumps back to upright where it is taken away): the
// browser draws it with no script, and once the icon is at rest nothing plays. For a person who asks for less motion it does not turn.

import { SPRINGS, step, type Spring } from "./spring";
import { lessMotion } from "./transition";

/** How long a turn takes while the work runs, in milliseconds. */
export const TURN_PERIOD = 1000;
/** How far ahead of where it is, in degrees, the icon comes to rest at the least: a spring that sets off near its end would show nothing. */
export const TURN_LEAD = 45;
/** How many turns the work may take before the icon stops turning of itself: two minutes. */
export const TURN_LIMIT = 120;
/** How fast the icon turns while the work runs, in degrees a second, which the spring takes over as the work ends. */
export const TURN_SPEED = (360 * 1000) / TURN_PERIOD;

/** How long a frame of a display of 60 Hz is, in milliseconds: the keyframes of the settling are this far apart. */
const FRAME = 1000 / 60;
/** How near its end, in degrees, and how slow, in degrees a second, the icon is once it has come to rest. */
const NEAR = 0.05;
const SLOW = 0.5;
/** The longest that the settling may last, in milliseconds. */
const LONGEST = 2000;

/** `angle` as the angle of a turn, from 0 up to but not including 360. */
export function wrapped(angle: number): number {
  return ((angle % 360) + 360) % 360;
}

/** The angle that an icon at `angle` (from 0 up to 360) comes to rest at: the next whole turn that is at least TURN_LEAD degrees on. */
export function restAngle(angle: number): number {
  return Math.ceil((wrapped(angle) + TURN_LEAD) / 360) * 360;
}

/** The angle of a turn at a time, in degrees, which is where the spring that comes to rest at `to` is `seconds` after it was let go at `from`, at `speed` degrees a second. */
export function settledAngle(spring: Spring, from: number, to: number, speed: number, seconds: number): number {
  return to + step(spring, from - to, speed, Math.max(seconds, 0))[0];
}

const round = (value: number): number => Math.round(value * 1000) / 1000;

/**
 * The keyframes of an icon that comes to rest: one at each frame of 60 Hz from where it is, at `speed` degrees a second, to the
 * whole turn that it settles on, and one at its end, which is exactly that turn; and how long that takes, in milliseconds.
 */
export function settling(from: number, speed: number = TURN_SPEED, spring: Spring = SPRINGS.fastSpatial): { keyframes: Keyframe[]; duration: number; to: number } {
  const start = wrapped(from);
  const to = restAngle(start);
  let duration = FRAME;
  for (; duration < LONGEST; duration += FRAME) {
    const [x, v] = step(spring, start - to, speed, duration / 1000);
    if (Math.abs(x) < NEAR && Math.abs(v) < SLOW) break;
  }
  const keyframes: Keyframe[] = [];
  for (let t = 0; t < duration; t += FRAME) keyframes.push({ transform: `rotate(${round(settledAngle(spring, start, to, speed, t / 1000))}deg)`, offset: t / duration });
  keyframes.push({ transform: `rotate(${to}deg)`, offset: 1 });
  return { keyframes, duration, to };
}

/** What turns an icon: it turns while `set(true)` holds, and comes to rest, upright, once `set(false)` says that the work is over. */
export class Turner {
  private turning: Animation | null = null;
  private settle: Animation | null = null;
  /** The angle that the turn began at, in degrees, and the angle that the settling began at and its speed, for where the icon is when the work changes again. */
  private began = 0;
  private from = 0;
  private speed = 0;

  constructor(private readonly element: HTMLElement) {}

  /** Whether the icon turns, or comes to rest. */
  get busy(): boolean {
    return this.turning !== null || this.settle !== null;
  }

  /** Whether the work is going on, so that the icon turns. */
  get working(): boolean {
    return this.turning !== null;
  }

  /** The angle that the icon is drawn at now, in degrees from 0 up to 360. */
  angle(): number {
    if (this.turning) return wrapped(this.began + (((this.turning.currentTime as number | null) ?? 0) * 360) / TURN_PERIOD);
    if (this.settle) return wrapped(settledAngle(SPRINGS.fastSpatial, this.from, restAngle(this.from), this.speed, (((this.settle.currentTime as number | null) ?? 0) as number) / 1000));
    return 0;
  }

  /** Turns the icon while the work runs, and has it come to rest where the work ends. Nothing turns for a person who asks for less motion. */
  set(working: boolean): void {
    if (lessMotion() || typeof this.element.animate !== "function") {
      this.stop();
      return;
    }
    if (working === (this.turning !== null)) return;
    if (working) this.start();
    else this.finish();
  }

  /** Takes everything away, and leaves the icon upright. */
  stop(): void {
    this.turning?.cancel();
    this.settle?.cancel();
    this.turning = null;
    this.settle = null;
  }

  private start(): void {
    // A settling that is on its way hands the icon over where it is, at the speed that it has.
    const from = this.settle ? this.angle() : 0;
    this.settle?.cancel();
    this.settle = null;
    this.began = from;
    this.turning = this.element.animate([{ transform: `rotate(${from}deg)` }, { transform: `rotate(${from + 360}deg)` }], {
      duration: TURN_PERIOD,
      iterations: TURN_LIMIT,
      easing: "linear",
    });
    const mine = this.turning;
    // A work that goes on for longer than the limit leaves the icon upright.
    mine.onfinish = () => {
      if (this.turning === mine) this.turning = null;
    };
  }

  private finish(): void {
    const at = this.angle();
    this.turning?.cancel();
    this.turning = null;
    const { keyframes, duration } = settling(at, TURN_SPEED);
    this.from = wrapped(at);
    this.speed = TURN_SPEED;
    const mine = this.element.animate(keyframes, { duration });
    this.settle = mine;
    mine.onfinish = () => {
      // At rest the icon is upright, and nothing plays.
      mine.cancel();
      if (this.settle === mine) this.settle = null;
    };
  }
}

const turners = new WeakMap<HTMLElement, Turner>();

/** Has the icon turn while `working` holds and come to rest when it does not: the one `Turner` that the element has, which a page that renders again asks again. */
export function turning(element: HTMLElement, working: boolean): Turner {
  let turner = turners.get(element);
  if (!turner) {
    turner = new Turner(element);
    turners.set(element, turner);
  }
  turner.set(working);
  return turner;
}
