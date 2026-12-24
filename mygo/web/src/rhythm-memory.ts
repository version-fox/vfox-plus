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

// What the rhythm of one picture remembers between its frames (mygo/ui/picture/rhythm_stage.go, rhythmMemory): when it first
// appeared, how it was touched when it last drew and when that began, how far a press that is held has the pads down, where the
// pointer is, and the phase of the clock at which the piece that it shows ended. A frame is built anew; this is what carries a wave
// of the pointer from the frame that began it to those that follow, and what stops at the end of a piece where it was, so that the
// picture at rest is the same whatever touched it.

import { WEB_TAIL } from "./awake";
import { SPRING, rhythmStep, unitOf } from "./rhythm-motion";
import { SPRINGS, step } from "./spring";

/** The most that a frame that comes late moves the spring of a press, in seconds: the toolkit's. */
const LONGEST_STEP = 0.05;
/**
 * How long a picture that draws no frame is away, in milliseconds: it rested (its clock asks for no frame after its tail), or it
 * was another picture, which is shown again with its entrance, as the desktop does with the picture that it builds anew.
 */
export const AWAY = WEB_TAIL;

/** The precision of a spring at rest (spring.ts). */
const REST = 0.001;
const REST_SPEED = REST * Math.sqrt(SPRINGS.fastSpatial.stiffness);

/** What a frame is told of the touches that began in it. */
export interface Touches {
  /** The pointer came over the picture, or a press went down on it, since the frame before. */
  entered: boolean;
  pressed: boolean;
}

export class RhythmMemory {
  /** When the picture appeared, and when it last drew a frame, in milliseconds; null before the first. */
  born: number | null = null;
  last: number | null = null;
  /** What the picture was touched by when it last drew, and when that began. */
  over = false;
  pressed = false;
  overAt: number | null = null;
  pressedAt: number | null = null;
  /** The pads that the pointer was nearest as that began, from which the wave goes out. */
  overPad = 0;
  pressPad = 0;
  /**
   * The end that `frozen` is the phase of: the bars that stick, the baton that stops and the beams that hold lie where they were
   * as the piece failed or was cancelled.
   */
  frozenFor: number | null = null;
  frozen = 0;
  /**
   * The move of the share of the groove that the stage plays (see `groove`): from where it was as the removal at the middle began to
   * play or went back to waiting, to where it is going, on a spring since that moment, in milliseconds. `grooveSet` says that the
   * first frame has seen what the share is.
   */
  grooveFrom = 1;
  grooveTo = 1;
  grooveAt = 0;
  grooveSet = false;
  /** How far a press that is held has the pads down, on a spring, and how fast it goes. */
  down = 0;
  downVelocity = 0;
  /** Where the pointer was last seen over the picture, in px from its top left corner, and whether it is. */
  px = 0;
  py = 0;
  seen = false;
  /** What the pointer does, as the page tells it (watchPointer): over the picture, and pressing it. */
  hovering = false;
  holding = false;

  /** The pointer is at (x, y), in px from the top left corner of the picture, over it. */
  point(x: number, y: number): void {
    this.px = x;
    this.py = y;
    this.seen = true;
    this.hovering = true;
  }

  /** The pointer left the picture: it is forgotten, and a press that it held is over. */
  leave(): void {
    this.hovering = false;
    this.holding = false;
  }

  /**
   * Moves the memory on to the frame at `now` (milliseconds): a picture that is touched by the pointer or a press where it was
   * not starts a wave of its own (the frame says from which pad it goes out), a pointer that left is forgotten, and a press that
   * is held has the pads down on the spring of the fast spatial. A picture that was away begins again, with its entrance. With
   * less motion nothing is touched and nothing is down.
   */
  step(now: number, over: boolean, pressed: boolean, still: boolean): Touches {
    if (this.born === null || this.last === null) {
      this.born = this.last = now;
    } else if (now - this.last > AWAY && !over && !pressed) {
      this.born = now;
    }
    const dt = Math.min(Math.max(now - this.last, 0) / 1000, LONGEST_STEP);
    this.last = now;
    if (still) {
      this.over = this.pressed = this.seen = false;
      this.down = this.downVelocity = 0;
      return { entered: false, pressed: false };
    }
    const entered = over && !this.over;
    const pressedNow = pressed && !this.pressed;
    if (entered) this.overAt = now;
    if (pressedNow) this.pressedAt = now;
    this.over = over;
    this.pressed = pressed;
    if (!over && !pressed) this.seen = false;
    const target = pressed ? 1 : 0;
    const [x, v] = step(SPRINGS.fastSpatial, this.down - target, this.downVelocity, dt);
    if (Math.abs(x) <= REST && Math.abs(v) <= REST_SPEED) {
      this.down = target;
      this.downVelocity = 0;
    } else {
      this.down = target + x;
      this.downVelocity = v;
    }
    return { entered, pressed: pressedNow };
  }

  /**
   * The share of the groove that the stage plays at `now`, which is 1 where the removal at its middle plays and `WAITING_GROOVE` where
   * it waits: `target` says which. A removal that begins to play, or goes back to waiting, moves the share to its new value on the slow
   * spatial spring from where it was as that began, and never past it, so that the bars do not jump as a removal that waited starts.
   * The first frame, and a picture with less motion, have the share where the target says.
   */
  groove(target: number, now: number, still: boolean): number {
    if (still || !this.grooveSet) {
      this.grooveFrom = this.grooveTo = target;
      this.grooveAt = now;
      this.grooveSet = !still;
      return target;
    }
    if (target !== this.grooveTo) {
      this.grooveFrom = this.grooveValue(now);
      this.grooveTo = target;
      this.grooveAt = now;
    }
    return this.grooveValue(now);
  }

  /** Where the share of the groove is at `now`, on its way from `grooveFrom` to `grooveTo`. */
  grooveValue(now: number): number {
    return this.grooveFrom + (this.grooveTo - this.grooveFrom) * unitOf(rhythmStep(SPRING.settle, (now - this.grooveAt) / 1000));
  }

  /**
   * The phase of the clock as the piece that ended at `ended` (milliseconds) ended: the first frame that saw that end keeps it, so
   * that what stops at it stops where it was, and the later frames of the same end find it again. A piece that ended before the
   * picture was drawn (`ended` is null) has no moment to stop at, and the phase is the one that is given.
   */
  frozenPhase(ended: number | null, phase: number): number {
    if (ended === null) return phase;
    if (this.frozenFor !== ended) {
      this.frozenFor = ended;
      this.frozen = phase;
    }
    return this.frozen;
  }
}

/** The clientX and clientY of a pointer event, which is all that the memory takes of it. */
interface PointerLike {
  clientX: number;
  clientY: number;
}

/**
 * Has the pointer that moves over `target`, and that presses it, tell `memory` where it is: `rect` gives the top left corner of
 * the picture, from which the position is. It adds to what the picture does with the pointer already (awake.ts touches), which
 * wakes it. Returns what takes the listeners away.
 */
export function watchPointer(target: EventTarget, rect: () => { left: number; top: number }, memory: RhythmMemory): () => void {
  const at = (event: Event) => {
    const { clientX, clientY } = event as unknown as PointerLike;
    const corner = rect();
    memory.point(clientX - corner.left, clientY - corner.top);
  };
  const listeners: [string, (event: Event) => void][] = [
    ["pointerenter", at],
    ["pointermove", at],
    [
      "pointerdown",
      (event) => {
        at(event);
        memory.holding = true;
      },
    ],
    [
      "pointerup",
      (event) => {
        at(event);
        memory.holding = false;
      },
    ],
    ["pointerleave", () => memory.leave()],
    ["pointercancel", () => memory.leave()],
  ];
  for (const [type, listener] of listeners) target.addEventListener(type, listener, { passive: true });
  return () => {
    for (const [type, listener] of listeners) target.removeEventListener(type, listener);
  };
}

const memories = new WeakMap<object, RhythmMemory>();

/**
 * The memory of the rhythm that draws on `ctx`: one for each canvas, made at its first frame and let go of with it. Where the
 * canvas is in a page, the pointer over the picture that holds it is watched (a canvas has the picture for its parent).
 */
export function memoryOf(ctx: CanvasRenderingContext2D): RhythmMemory {
  let memory = memories.get(ctx);
  if (!memory) {
    memory = new RhythmMemory();
    memories.set(ctx, memory);
    const canvas: unknown = ctx.canvas;
    if (typeof HTMLElement !== "undefined" && canvas instanceof HTMLElement) {
      watchPointer(canvas.parentElement ?? canvas, () => canvas.getBoundingClientRect(), memory);
    }
  }
  return memory;
}
