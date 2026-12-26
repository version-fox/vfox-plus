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

// Awake on touch (docs/en/dev/design-system.md#awake-on-touch), as the web interface has it: the same clock as the desktop's
// (mygo/ui/kit/awake.go), which the pictures and the regions of the page move by. A region moves with all its detail
// while it is touched, and asks for no frame at all once it has settled.
//
// `Awake` is the clock of one region. From the times of its touches it gives:
//
//   - `energy`, from 0 to 1: 1 while the region is touched, and then, on a spring, across the tail, down to 0, so that the
//     amplitude of what moves decays and does not cut off;
//   - `phase`, in seconds: the integral of the energy, a clock for ambient motion that advances only while the region is
//     awake, at full speed while it is touched and slower and slower as it settles, so that a wheel that turns slows down
//     and stops, and a wave that sways shrinks as it slows;
//   - `awake`: whether a frame is still needed. At rest it is false, and the region asks for no frame and sets no timer.
//
// A region is touched when its page has just been shown (an entrance), while the pointer is over it or moves over it,
// while the keyboard or the scroll touches it, and when its state changes or while something runs in it. A momentary touch
// is a `poke`; a touch that lasts, such as the pointer being over the region, is a `hold`, let go when it ends. With less
// motion (`prefers-reduced-motion`, or the choice of the page) nothing moves and the region is never awake; a region
// whose page is hidden or whose window has lost the focus is paused, which stops it at once.
//
// The entrance is the page's, not a touch of a person, and it is shorter than the tail of one: it lasts `ENTRANCE_DEFAULT` (`ENTRANCE_BURST`
// at the most, for a region that moves by its age), from the first frame of the region to the last that it asks for, which is a burst of full energy and, in its last
// `ENTRANCE_RELEASE`, the energy easing to zero on a quick spring. What touches the region
// while the burst goes on joins the entrance: the region is touched already, and a pointer that is where the window opened under it,
// which the browser reports as it comes, is not a person whose touch has the tail follow. A region that settles by itself after a
// touch, as the pictures of the modes do, names a short `arrival` (`ENTRANCE_ARRIVAL`), in which what touches it is the window
// arriving; what touches it after that has the tail follow as it does any touch. What touches a region after its burst, such as the
// pointer moving over it, has the tail follow as well; so does what changes in it after the entrance (a change of its state while
// the entrance goes on, even in its release, is the page arriving, and joins it too).
//
// A picture is drawn by `Picture`, which asks for its frames as the draw says that the picture goes on: it takes `advance`
// in its draw and answers `pulse.awake`. A region that is no picture is driven by `AwakeLoop`, which asks for
// `requestAnimationFrame` only while the region is awake.

import { SPRINGS, step, type Spring } from "./spring";

/** How long a region keeps moving after its last touch, with the energy easing to zero: the web interface's, in milliseconds. */
export const WEB_TAIL = 8000;
/** The longest entrance that a region has as its page is shown, in milliseconds: a burst of full energy and the release that ends it. */
export const ENTRANCE_BURST = 1400;
/**
 * The entrance of a region that says nothing of its own, in milliseconds: as long as the avatars and the parts of a page that come in
 * one after another take to settle. Only a region that moves by its age, as the map has its water flow in over `ENTRANCE_BURST`, asks
 * for longer, and says so.
 */
export const ENTRANCE_DEFAULT = 600;
/** How long the energy of a region takes to ease to zero at the end of its entrance, when nothing touched it since, in milliseconds. */
export const ENTRANCE_RELEASE = 250;
/**
 * How long after the first frame of a region what touches it is still the window arriving, for a region that names it (`arrival`):
 * the pointer that is where the window opened is reported in the first frames, and it is not a touch that has the tail follow.
 */
export const ENTRANCE_ARRIVAL = 250;
/**
 * How long a momentary touch holds the energy at 1 before the tail begins: as long as it takes the energy to rise, so that a
 * touch always reaches full energy, and longer than two frames, so that a pointer that moves does not make the energy sag.
 */
export const GRACE = 200;
/** The frames a second that a region asks for while it is awake. */
export const AWAKE_RATE = 30;
/** The energy below which a region that is not touched is at rest: it is 0 from then on, and asks for no more frames. */
export const AWAKE_REST = 0.01;
/** Where a critically damped spring has `AWAKE_REST` of its way left, in units of 1/ω: the tail is calibrated to end there. */
const RELEASE_SETTLE = 6.638352067993813;
/** The most that the phase advances in one frame: a frame that comes late moves what turns on by a tenth of a second at most. */
const MAX_PHASE_STEP = 0.1;

/** What touches a region. */
export type Touch = "entrance" | "pointer" | "key" | "scroll" | "state";

const BITS: Record<Touch, number> = { entrance: 1, pointer: 2, key: 4, scroll: 8, state: 16 };

/** What the clock of a region says in a frame. */
export interface Pulse {
  /** 1 while the region is touched, and easing to 0 across the tail, from 0 to 1. */
  energy: number;
  /** The clock of ambient motion, in seconds: the integral of the energy since the region was first drawn. */
  phase: number;
  /** Seconds since the region was first drawn, which stops growing at an hour. */
  age: number;
  /** Whether the region asks for another frame: false at rest, with less motion and while the window is paused. */
  awake: boolean;
  /** Whether the region is being touched: something holds it, or its last touch was a moment ago and the tail has not begun. */
  touched: boolean;
}

/** How a clock keeps its region awake. */
export interface AwakeSpec {
  /** How long the region keeps moving after its last touch, in milliseconds; the first `GRACE` of it is at full energy. */
  tail?: number;
  /**
   * How long the entrance of the first frame lasts, at most `ENTRANCE_BURST` (`ENTRANCE_DEFAULT` by default; a negative value has
   * none): the energy is at full for the burst, which is all of it but the last `entranceRelease`, and then eases to zero. A region
   * that moves by its age, as the map has its water flow in and the pictures of the modes have what comes in, names the time that
   * its motion takes.
   */
  entrance?: number;
  /**
   * How long the energy takes to ease to zero at the end of the entrance (`ENTRANCE_RELEASE` by default, and at most half of the
   * entrance); a negative value has the entrance hold its full energy for all of it, and the tail follow it, as it follows a touch.
   */
  entranceRelease?: number;
  /**
   * How long from the first frame what touches the region joins its entrance, and does not have the tail of a touch follow: all of
   * the burst by default, which is for a region that only moves with the energy that the clock gives it. A region that settles by
   * itself after a touch, as the pictures of the modes do, names `ENTRANCE_ARRIVAL`: a touch after that is a person's, and has the
   * tail follow it, and so has a change of its state.
   */
  arrival?: number;
  /** How many frames a second the region asks for while it is awake. */
  rate?: number;
}

const ATTACK: Spring = SPRINGS.fastEffects;

/** The clock of one region (see the top of this file). Every time is in milliseconds, of one clock, such as `performance.now()`. */
export class Awake {
  readonly tail: number;
  readonly rate: number;
  private readonly entrance: number;
  private readonly release: Spring;
  /** The release at the end of an entrance that nothing touched since (`easy`), and how long the energy is held at full from the first frame. */
  private readonly quick: Spring;
  private readonly burst: number;
  /** How long from the first frame a touch joins the entrance, or 0 where it joins the whole burst. */
  private readonly arrival: number;
  private holds = 0;
  /** The time that the springs are stepped to, the end of the touch of the last poke or hold that was let go, and the first frame. */
  private last: number | null = null;
  private until = -Infinity;
  /**
   * When the window has arrived, which a touch before it joins (the whole burst of the entrance unless the spec names a shorter
   * arrival), and when what changes in the region has, which a change of state before it joins (the whole entrance, release and all,
   * unless the spec names an arrival).
   */
  private arrivalEnd = -Infinity;
  private changeEnd = -Infinity;
  /** Whether the energy is that of the entrance, which nothing touched since: it eases off on the quick spring. */
  private easy = false;
  private born: number | null = null;
  private energyValue = 0;
  private velocity = 0;
  private phaseValue = 0;
  private entered = false;
  private stopped = false;
  private stoppedAt = 0;

  constructor(spec: AwakeSpec = {}) {
    this.tail = Math.max(spec.tail && spec.tail > 0 ? spec.tail : WEB_TAIL, 2 * GRACE);
    const entrance = spec.entrance ?? 0;
    this.entrance = entrance < 0 ? 0 : entrance === 0 ? ENTRANCE_DEFAULT : Math.min(entrance, ENTRANCE_BURST);
    this.rate = spec.rate && spec.rate > 0 ? spec.rate : AWAKE_RATE;
    this.arrival = spec.arrival && spec.arrival > 0 ? spec.arrival : 0;
    const omega = RELEASE_SETTLE / ((this.tail - GRACE) / 1000);
    this.release = { damping: 1, stiffness: omega * omega };
    // The entrance holds its full energy until the release that ends it begins, which is quick where nothing touched the region.
    this.quick = this.release;
    this.burst = this.entrance;
    if (this.entrance > 0 && (spec.entranceRelease ?? 0) >= 0) {
      const release = Math.min(spec.entranceRelease || ENTRANCE_RELEASE, this.entrance / 2);
      const quick = RELEASE_SETTLE / (release / 1000);
      this.quick = { damping: 1, stiffness: quick * quick };
      this.burst = this.entrance - release;
    }
  }

  /**
   * Touches the region at `now` as a momentary touch: of the kind that the event is, or the entrance, which holds the full
   * energy for the burst and lets it go on the quick release of an entrance. The energy rises on a spring, and the tail begins
   * `GRACE` after the last poke.
   *
   * A touch while the burst of the entrance goes on (the arrival of the spec, where it names one) joins it, whatever it is: the
   * region is at full energy already, and what touches it then is the page arriving (a pointer that is where the window opened,
   * which the browser reports as the pointer comes, a change of state as what the page shows loads), not a person, whose touch has
   * the tail follow. A change of state joins the entrance for its release as well, unless the spec names an arrival. Any other
   * touch after that ends the entrance for good: the energy rises, the whole entrance is held, and the tail of a touch follows it, or the
   * touch, if that is later. It draws nothing: the handler of the event asks for the next frame, which asks for the ones after it.
   */
  poke(kind: Touch, now: number): void {
    const at = this.touchTime(now);
    this.advanceTo(at);
    let hold = GRACE;
    if (kind === "entrance") {
      if (!this.entered) {
        this.entered = true;
        this.born = at;
      }
      hold = this.burst;
      const arrival = this.arrival > 0 ? Math.min(this.arrival, this.burst) : this.burst;
      this.arrivalEnd = at + arrival;
      this.changeEnd = at + (this.arrival > 0 ? arrival : this.entrance);
      this.easy = this.quick !== this.release;
    } else if (this.easy) {
      if (at < (kind === "state" ? this.changeEnd : this.arrivalEnd)) return;
      this.endEntrance();
    }
    this.touch(at, hold);
  }

  /**
   * What a touch of a person does to an entrance that nothing touched since: its quick release is gone, and the whole entrance is
   * held at full energy, so that the tail follows the end of the entrance (and not the touch alone, which may be as early as the end
   * of the arrival), as it did before the release was quick.
   */
  private endEntrance(): void {
    this.easy = false;
    if (this.born !== null) this.touch(this.born, this.entrance);
  }

  /**
   * Begins a touch that lasts, or ends it: the pointer is over the region, the keyboard is on it, something runs in it. Each
   * kind holds on its own; the region is touched while any is held, and its tail begins when the last one is let go. A touch
   * that lasts to the end of the arrival (the burst of the entrance, unless the spec names a shorter one) has the tail of a touch
   * follow when it ends; one that ends before joins the entrance.
   */
  hold(kind: Touch, on: boolean, now: number): void {
    const at = this.touchTime(now);
    this.advanceTo(at);
    const bit = BITS[kind];
    if (on) {
      this.holds |= bit;
    } else if (this.holds & bit) {
      this.holds &= ~bit;
      if (this.easy) {
        if (at < this.arrivalEnd) return;
        this.endEntrance();
      }
      this.touch(at, GRACE);
    }
  }

  /** Whether a touch of this kind is held. */
  held(kind: Touch): boolean {
    return (this.holds & BITS[kind]) !== 0;
  }

  /**
   * Stops the region at once while the page is hidden or the window has lost the focus (`on`), and lets it go on from where
   * it stopped when they are back: the time that it was stopped is not counted, so that what was settling goes on settling.
   */
  pause(on: boolean, now: number): void {
    if (on === this.stopped) return;
    const at = this.at(now);
    if (on) {
      this.advanceTo(at);
      this.stopped = true;
      this.stoppedAt = at;
      return;
    }
    this.stopped = false;
    if (Number.isFinite(this.until)) this.until += at - this.stoppedAt;
    if (Number.isFinite(this.changeEnd)) {
      this.arrivalEnd += at - this.stoppedAt;
      this.changeEnd += at - this.stoppedAt;
    }
    // The age that the pulse reports is counted from the entrance, and the time that the region was stopped is not counted in it: a
    // window that lost the focus during the entrance would else come back with the age of the end of it, and a reveal that goes by the
    // age (the water of the map) would jump to its end.
    if (this.born !== null) this.born += at - this.stoppedAt;
    this.last = at;
  }

  get paused(): boolean {
    return this.stopped;
  }

  /**
   * Ends the tail of the region at once: its energy is 0 from `now`, and it asks for no frame until the next touch. A region
   * that is touched does not rest. It is for a region whose frames cost more than a tail is worth, such as the map of every
   * plugin of vfox, which rests as soon as nothing touches it.
   */
  rest(now: number): void {
    const at = this.at(now);
    this.advanceTo(at);
    if (this.touchedAt(at)) return;
    this.energyValue = 0;
    this.velocity = 0;
  }

  /**
   * Starts the region anew, as one that was never drawn: nothing touches it, and its first frame starts its entrance. What
   * pauses it, a page that is hidden or a window that lost the focus, goes on.
   */
  restart(): void {
    this.holds = 0;
    this.last = null;
    this.until = -Infinity;
    this.arrivalEnd = -Infinity;
    this.changeEnd = -Infinity;
    this.easy = false;
    this.born = null;
    this.energyValue = 0;
    this.velocity = 0;
    this.phaseValue = 0;
    this.entered = false;
  }

  energy(now: number): number {
    this.advanceTo(this.at(now));
    return this.energyNow();
  }

  phase(now: number): number {
    this.advanceTo(this.at(now));
    return this.phaseValue;
  }

  /** Whether the region needs a frame at `now`: it is touched, or its energy has not yet settled to 0. A paused one is not awake. */
  awake(now: number): boolean {
    this.advanceTo(this.at(now));
    return this.awakeNow();
  }

  /**
   * Steps the clock to `now` and says what it is then; where `still` is set (the person asks for less motion) it says that
   * nothing moves, and the region is not awake. The first call of a region that moves starts the entrance burst.
   */
  advance(now: number, still = false): Pulse {
    if (still) {
      // Nothing moves: the energy and the tail are gone, what is held stays.
      this.energyValue = 0;
      this.velocity = 0;
      this.until = -Infinity;
      this.last = this.at(now);
      return { energy: 0, phase: 0, age: 0, awake: false, touched: false };
    }
    if (this.stopped) return this.pulseAt(this.stoppedAt);
    const at = this.at(now);
    if (!this.entered && this.entrance > 0) this.poke("entrance", at);
    this.advanceTo(at);
    return this.pulseAt(at);
  }

  private at(now: number): number {
    return this.last !== null && now < this.last ? this.last : now;
  }

  /**
   * The time that a touch is made at: that of the event, and, where the region is stopped, the time that it stopped at, since the time
   * that it is stopped is not counted (`pause`) and a touch inside it lasts from the time that the page is back, and not from the time
   * that it was away: it would last as long as the pause is long, as well, if it were made at the time of the event, which `pause`
   * shifts by the whole of the pause.
   */
  private touchTime(now: number): number {
    return this.stopped ? this.stoppedAt : this.at(now);
  }

  private touch(at: number, hold: number): void {
    this.until = Math.max(this.until, at + hold);
  }

  private touchedAt(now: number): boolean {
    return this.holds !== 0 || now < this.until;
  }

  private awakeNow(): boolean {
    return !this.stopped && (this.energyValue > 0 || (this.last !== null && this.touchedAt(this.last)));
  }

  private energyNow(): number {
    return Math.min(Math.max(this.energyValue, 0), 1);
  }

  private pulseAt(now: number): Pulse {
    const age = this.born === null ? 0 : Math.max(Math.min((now - this.born) / 1000, 3600), 0);
    return {
      energy: this.energyNow(),
      phase: this.phaseValue,
      age,
      awake: this.awakeNow(),
      touched: this.last !== null && this.touchedAt(this.last),
    };
  }

  // Steps the springs from the time they were stepped to, to `now`: the energy rises on the attack spring while the region is
  // touched and eases to 0 on the release spring afterwards, each step exact; the end of a touch inside the interval splits it.
  private advanceTo(now: number): void {
    if (this.stopped) return;
    if (this.last === null) {
      this.last = now;
      return;
    }
    const phase = this.phaseValue;
    while (this.last < now) {
      let end = now;
      const touched = this.touchedAt(this.last);
      if (touched && this.holds === 0 && this.until < end) end = this.until;
      if (this.energyValue === 0 && !touched) {
        // At rest, and nothing touches it for the whole interval: nothing to step.
        this.last = now;
        break;
      }
      this.stepBy((end - this.last) / 1000, touched);
      this.last = end;
    }
    this.phaseValue = phase + Math.min(this.phaseValue - phase, MAX_PHASE_STEP);
  }

  private stepBy(dt: number, touched: boolean): void {
    const spring = touched ? ATTACK : this.easy ? this.quick : this.release;
    const target = touched ? 1 : 0;
    const [dx, v] = step(spring, this.energyValue - target, this.velocity, dt);
    let energy = target + dx;
    let velocity = v;
    if (!touched && Math.abs(energy) < AWAKE_REST) {
      // The tail is over: the energy is 0, which nothing will move again until the next touch. The phase has it so too, so
      // that a frame that comes long after the tail leaves the phase where one that comes sooner does.
      energy = 0;
      velocity = 0;
    }
    this.phaseValue += ((this.energyValue + energy) / 2) * dt;
    this.energyValue = energy;
    this.velocity = velocity;
  }
}

/** What a loop needs of the page: the clock, the frames, whether the page shows and whether the person asks for less motion. */
export interface AwakeHost {
  now(): number;
  requestFrame(callback: (now: number) => void): number;
  cancelFrame(id: number): void;
  /** Whether the document is hidden, or the window has lost the focus. */
  away(): boolean;
  /** Whether the person asks for less motion. */
  reduced(): boolean;
  /** Calls `changed` when the page is hidden or shown, or the window loses or gains the focus, or the motion setting changes; returns what stops it. */
  watch(changed: () => void): () => void;
}

/**
 * Whether the window has lost the focus and not got it back, as the events of the window say. It is not `document.hasFocus()`, which
 * is false in a window that was never given the focus, such as a tab that a person opened beside the one that they are in, or a
 * browser that an automated check drives: such a window shows its pictures as any does, and one that lost the focus stops them
 * (the desktop's window is as active as it starts, until the system says that it is not: Context.WindowActive).
 */
let blurred = false;
if (typeof window !== "undefined") {
  // These come before the handlers of the pictures, which read the flag as they run.
  window.addEventListener("blur", () => (blurred = true));
  window.addEventListener("focus", () => (blurred = false));
}

/** The host of the browser: `performance.now`, `requestAnimationFrame`, the visibility of the document and the focus of the window. */
export function browserHost(reduced: () => boolean): AwakeHost {
  return {
    now: () => performance.now(),
    requestFrame: (callback) => requestAnimationFrame(callback),
    cancelFrame: (id) => cancelAnimationFrame(id),
    away: () => document.hidden || blurred,
    reduced,
    watch(changed) {
      document.addEventListener("visibilitychange", changed);
      window.addEventListener("blur", changed);
      window.addEventListener("focus", changed);
      return () => {
        document.removeEventListener("visibilitychange", changed);
        window.removeEventListener("blur", changed);
        window.removeEventListener("focus", changed);
      };
    },
  };
}

/**
 * Drives a region that is no picture: it asks for `requestAnimationFrame` only while the clock says that the region is
 * awake, paints each frame with the pulse of the clock, and asks for none once the region rests. A page that is hidden, a
 * window that lost the focus and a person who asks for less motion stop it at once; it goes on when they are back. The frames
 * come at the rate of the clock, not at that of the screen: a frame that the screen asks for too soon is skipped.
 */
export class AwakeLoop {
  /** How many frames were asked of the screen and painted, which the tests count: the still state that less motion draws is not one. */
  frames = 0;
  private frame: number | null = null;
  private lastPainted = -Infinity;
  private stopWatching: (() => void) | null = null;

  constructor(
    readonly clock: Awake,
    private readonly paint: (pulse: Pulse, now: number) => void,
    private readonly host: AwakeHost,
  ) {}

  /** Starts to follow the page: its visibility and focus, and the motion that the person asks for. */
  connect(): void {
    this.stopWatching ??= this.host.watch(() => this.changed());
    this.changed();
  }

  /** Stops following the page and asks for no frame. */
  disconnect(): void {
    this.stopWatching?.();
    this.stopWatching = null;
    this.cancel();
  }

  poke(kind: Touch): void {
    this.clock.poke(kind, this.host.now());
    this.wake();
  }

  hold(kind: Touch, on: boolean): void {
    this.clock.hold(kind, on, this.host.now());
    this.wake();
  }

  /** Whether a frame is asked for and not yet painted. */
  get scheduled(): boolean {
    return this.frame !== null;
  }

  /** Asks for the next frame, if the region is awake, and for none otherwise. */
  wake(): void {
    if (this.frame !== null) return;
    const now = this.host.now();
    if (this.host.away() || this.host.reduced()) return;
    // The first frame of a region that has not been drawn is the one that starts its entrance.
    if (!this.clock.paused && this.lastPainted === -Infinity) this.frame = this.host.requestFrame((at) => this.tick(at));
    else if (this.clock.awake(now)) this.frame = this.host.requestFrame((at) => this.tick(at));
  }

  private changed(): void {
    const now = this.host.now();
    const away = this.host.away();
    const reduced = this.host.reduced();
    if (away || reduced) this.cancel();
    this.clock.pause(away, now);
    // With less motion the region is drawn once, still, as a finished composition: it asks for no frame after it.
    if (reduced && !away) this.paint(this.clock.advance(now, true), now);
    this.wake();
  }

  private cancel(): void {
    if (this.frame !== null) this.host.cancelFrame(this.frame);
    this.frame = null;
  }

  private tick(now: number): void {
    this.frame = null;
    const reduced = this.host.reduced();
    if (this.host.away()) return;
    if (!reduced && now - this.lastPainted < 1000 / this.clock.rate - 4) {
      // The screen draws more often than the region does: this frame goes by.
      this.frame = this.host.requestFrame((at) => this.tick(at));
      return;
    }
    const pulse = this.clock.advance(now, reduced);
    this.lastPainted = now;
    this.frames++;
    this.paint(pulse, now);
    if (pulse.awake) this.frame = this.host.requestFrame((at) => this.tick(at));
  }
}

/**
 * Pauses `clock` while the page is hidden or the window has lost the focus, which stops the region at once, and lets it go on
 * from where it was when they are back; `changed` is told of each change, to draw the region again. Returns what stops it.
 */
export function followWindow(clock: Awake, host: AwakeHost, changed: () => void): () => void {
  clock.pause(host.away(), host.now());
  return host.watch(() => {
    clock.pause(host.away(), host.now());
    changed();
  });
}

/** The ways that a region is touched, which the handlers of its events say. */
export interface Touchable {
  poke(kind: Touch): void;
  hold(kind: Touch, on: boolean): void;
}

/**
 * How the pointer that is over a region touches it. A picture or a row that shows what runs is `held`: it is awake for as long as the
 * pointer is over it, which is what the desktop does with them too. Anything else, a control or a mark, is `poked`: the pointer touches
 * it for a moment where it comes onto it and where it moves over it, and the region rests after the tail of the last touch, with no
 * frame at all, though the pointer stays where it is (the desktop's: kit/press_life.go, kit/avatar.go).
 */
export type Over = "held" | "poked";

/**
 * Has what touches `target` touch its region: the pointer that moves over it and enters it (`over`: a hold, which ends as it leaves,
 * or a touch for a moment, as the others are), the keyboard that comes to it or presses a key (a touch for a moment: a focus that
 * stays is no touch), and the wheel. A scroll of the page that moves the region under the pointer is the wheel's. Returns what takes
 * the handlers away.
 */
export function touches(target: HTMLElement, region: Touchable, over: Over = "held"): () => void {
  const held = over === "held";
  const listeners: [string, EventListener][] = [
    ["pointerenter", held ? () => region.hold("pointer", true) : () => region.poke("pointer")],
    ["pointermove", () => region.poke("pointer")],
    ["pointerdown", () => region.poke("pointer")],
    ...(held
      ? ([
          ["pointerleave", () => region.hold("pointer", false)],
          ["pointercancel", () => region.hold("pointer", false)],
        ] as [string, EventListener][])
      : []),
    ["focus", () => region.poke("key")],
    ["keydown", () => region.poke("key")],
    ["wheel", () => region.poke("scroll")],
  ];
  for (const [type, listener] of listeners) target.addEventListener(type, listener, { passive: true });
  return () => {
    for (const [type, listener] of listeners) target.removeEventListener(type, listener);
  };
}
