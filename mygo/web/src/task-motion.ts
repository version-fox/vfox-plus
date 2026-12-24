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

// The motion of the tasks (docs/en/dev/design-system.md#the-tasks-and-the-dock), as numbers: what the wave of a task, the row of its stages and
// its mark move by. They are pure functions of the progress of a task, of the stage that it has reached and of the seconds since something
// happened to it, number for number those of the desktop and the phone app (mygo/ui/pages/taskmotion.go); a table of values that both test
// (taskmotion_test.go, task-motion.test.ts) keeps them alike, and a test of the Go side reads the constants of this file, which is why each is
// one line, `export const NAME = number;`, with a plain decimal and no digit in its name. Durations are in milliseconds.
//
// Every curve that is not a plain shape of the progress is a spring of the motion scheme: the check that draws itself, the ring of light that
// goes out from it and the shake of a failure are what such a spring does t seconds after it was let go.

import type { TaskStatus } from "./api";
import { position } from "./motion";
import { SPRINGS, step } from "./spring";

// The metrics of the wave of a task, in pixels (the dp of the desktop).

/** The length of one wave. */
export const WAVE_LENGTH = 36;
/** How thick the line is. */
export const WAVE_STROKE = 4;
/** How high the largest wave is from the middle of the line. */
export const WAVE_AMPLITUDE = 3.5;
/** The room between the end of the wave and the start of the track that it has yet to cover. */
export const WAVE_GAP = 5;
/** The height of the element of the wave: the stroke, the amplitude above and below, and the room that the bead and its light have, which goes dim before the edge. */
export const WAVE_HEIGHT = 26;
/** The radius of the light of the bead at rest. */
export const WAVE_GLOW = 6;
/** How much more light the bead has at full energy. */
export const WAVE_GLOW_SWELL = 3.5;
/** The share of the amplitude below which the wave of a task that still runs does not flatten: an installation that has downloaded all of its archive still unpacks it. */
export const WAVE_FLOOR = 0.15;
/** How wide the row of the stages and the wave are in a row of the list of the tasks, where its room does not say. */
export const TASK_WAVE_WIDTH = 360;

// The row of the stages of an installation: a shape for each of the first four stages that vfox says, and the end of the last is the check of the mark.

/** The number of shapes in the row. */
export const STAGE_COUNT = 4;
/** The side of a shape. */
export const STAGE_SIZE = 14;
/** The room between two shapes. */
export const STAGE_GAP = 6;
/** The width of the row: its shapes and the gaps between them. */
export const STAGES_WIDTH = 74;
/** The height of the row, which has room for the shape that overshoots. */
export const STAGES_HEIGHT = 18;
/** How long after the shape before it a shape sets off to its fill, in milliseconds, so that a row that fills at once, as on a task that ends, fills in turn. */
export const STAGE_STEP = 45;

// The time of the ring of light and of the check of a task that succeeded, and of the shake of one that failed, in seconds since it did. The
// numbers are what a spring does t seconds after it began, and begin with the first frame after the task changed.

/** How long the check waits for the disc to have come, before it draws itself. */
export const CHECK_DELAY = 0.08;
/** How long the second ring of light waits for the first. */
export const RING_DELAY = 0.14;
/** How long the rings take to go out: all that the slow spatial spring needs to settle. */
export const RING_SPAN = 0.75;
/** How much slower than the slow spatial spring itself the rings go out: at seven tenths of its speed, which lets them be seen go. */
export const RING_SLOW = 0.7;
/** How far the mark of a task that failed is pulled to the side by its first swing (ShakeReachOf of the desktop). */
export const TASK_SHAKE_REACH = 5;

// What a row of a task does as its task comes, ends and fails, in milliseconds and pixels.

/** How long what shows how far a task has come stays after the task ended, in milliseconds, its mark ringing the check, before it folds away. */
export const AFTERGLOW = 1400;
/** How far below its place a row rises from as it comes. */
export const ROW_RISE = 12;
/** How large a row is as it begins to come, as a share of its size. */
export const ROW_SCALE = 0.96;
/** How far the row of a task that failed is pulled to the side by the first kick of its shake. */
export const ROW_SHAKE = 3;
/** How long each kick of the shake of a row lasts before the next one, in milliseconds (RowShakeStep of the desktop). */
export const SHAKE_STEP = 70;
/** The targets of the shake of a row, in shares of ROW_SHAKE, one for each SHAKE_STEP (RowShakeKicks of the desktop): pulled to one side, the other, and a little less each time. */
export const SHAKE_KICKS: readonly number[] = [1, -0.8, 0.5, -0.25, 0];

/** How many frames a second the mark asks for while something happens to its task: a swing of the shake lasts a tenth of a second. */
export const EVENT_RATE = 60;
/** The most that the springs of a drawn part take as one step, in milliseconds: a frame that comes after a long rest moves them by no more than this, so that they do not jump. */
export const LONGEST_STEP = 50;
/** The step of the first frame of a part and of the frames after its springs have come to rest, in milliseconds. */
export const FIRST_STEP = 16;

/** The stages of an installation, in the order that vfox says them. */
export const STAGE_RESOLVE = "resolve";
export const STAGE_DOWNLOAD = "download";
export const STAGE_VERIFY = "verify";
export const STAGE_UNPACK = "unpack";
export const STAGE_DONE = "done";

/** Limits `value` to the range from 0 to 1 (the progress of a task, and a share of a way). */
export function unit(value: number): number {
  return Math.min(1, Math.max(0, value));
}

/**
 * The share of WAVE_AMPLITUDE that the wave of a task has at `progress`: it is flat where the work begins, swells to its largest half way, and
 * flattens again as the work comes to its end, so that a task that is done lies as straight as the track that it has covered. Work that does
 * not say how far it has come (a negative progress) has a wave of seven tenths.
 */
export function waveAmplitudeOf(progress: number): number {
  if (progress < 0) return 0.7;
  return Math.pow(Math.sin(Math.PI * unit(progress)), 0.6);
}

/**
 * How many wavelengths a second the wave runs at full energy at `progress`: it runs faster as the work comes nearer to its end, from 0.8 to 2.2,
 * and 1.3 where the work does not say how far it has come.
 */
export function waveSpeedOf(progress: number): number {
  if (progress < 0) return 1.3;
  return 0.8 + 1.4 * unit(progress);
}

/**
 * How far along the row of the stages an installation has come, from 0 to STAGE_COUNT, which fills the shapes in turn: the stage that vfox said
 * it reached, and for the download how much of it is done (negative where it does not say). A task that vfox has said nothing of yet has come a
 * quarter of the first shape, one that has ended has filled them all.
 */
export function stageReach(stage: string | undefined, progress: number): number {
  switch (stage) {
    case STAGE_RESOLVE:
      return 0.5;
    case STAGE_DOWNLOAD:
      return progress < 0 ? 1.5 : 1 + unit(progress);
    case STAGE_VERIFY:
      return 2.5;
    case STAGE_UNPACK:
      return 3.5;
    case STAGE_DONE:
      return STAGE_COUNT;
  }
  return 0.25;
}

/** How full the shape of the stage with the index is when the installation has come to `reach`: it is empty before the stage, and full after it. */
export function stageFill(index: number, reach: number): number {
  return unit(reach - index);
}

/**
 * How far along the row a task has come as the row shows it: all of it where the task succeeded, none where it waits, else where the stage that
 * it said it reached is (stageReach).
 */
export function reachOf(status: TaskStatus, stage: string | undefined, progress: number): number {
  if (status === "succeeded") return STAGE_COUNT;
  if (status === "queued") return 0;
  return stageReach(stage, progress);
}

/** The shape that a task that failed failed at: the stage that it was at, which is never past the last shape. */
export function failedAt(reach: number): number {
  return Math.min(Math.trunc(reach), STAGE_COUNT - 1);
}

/** The shape that the mark of a task at `stage` has: the shape of the first stage before the task has said any. */
export function stageIndex(stage: string | undefined): number {
  switch (stage) {
    case STAGE_DOWNLOAD:
      return 1;
    case STAGE_VERIFY:
      return 2;
    case STAGE_UNPACK:
    case STAGE_DONE:
      return 3;
  }
  return 0;
}

/**
 * How large the mark of a task is, as a share of its size, `t` seconds after the task changed state: it comes in from half its size on the
 * fast spatial spring, which overshoots by a tenth.
 */
export function markPop(t: number): number {
  if (t <= 0) return 0.5;
  return 0.5 + 0.5 * position(SPRINGS.fastSpatial, t);
}

/** How much of the check is drawn, from 0 to 1, `t` seconds after the task succeeded: it draws itself on the default spatial spring, a moment after the disc has come. */
export function checkDrawn(t: number): number {
  if (t <= CHECK_DELAY) return 0;
  return unit(position(SPRINGS.defaultSpatial, t - CHECK_DELAY));
}

/** A ring of light: how far it has gone, as a multiple of the radius of the mark, and how bright it is, from 0 to 1. */
export interface Ring {
  radius: number;
  alpha: number;
}

/**
 * The ring of light that goes out of a mark `t` seconds after its task succeeded, the first of two when `later` is false and the second, which
 * follows it by RING_DELAY, when it is true. It goes out on the slow spatial spring, played at seven tenths of its speed, and goes dim as it
 * goes: the share of its way that it has left. It is written into `into`, so that a frame allocates nothing, and returned.
 */
export function ringAt(t: number, later: boolean, into: Ring = { radius: 1, alpha: 0 }): Ring {
  const at = later ? t - RING_DELAY : t;
  if (at <= 0 || at >= RING_SPAN) {
    into.radius = 1;
    into.alpha = 0;
    return into;
  }
  const way = position(SPRINGS.slowSpatial, at * RING_SLOW);
  into.radius = 1 + 0.85 * way;
  into.alpha = unit(1 - way);
  return into;
}

/** How far a mark that failed is pulled to the side, from -1 to 1, `t` seconds after it did: a swing at the pace of ten a second, which the slow spatial spring lets die out. */
export function shakeAt(t: number): number {
  if (t <= 0) return 0;
  return Math.sin(2 * Math.PI * 10 * t) * Math.max(0, 1 - position(SPRINGS.slowSpatial, t));
}

/**
 * How far the row of a task that failed is pulled to the side, in pixels, `t` seconds after it failed (pages.Live of the desktop): the first kick pulls it
 * ROW_SHAKE to one side, the next to the other, each a new target of the fast spatial spring SHAKE_STEP after the one before it and a little less each time,
 * and it comes to rest. It is the exact solution of the spring from where each kick finds it, at the speed that it had.
 */
export function rowShakeAt(t: number): number {
  let x = 0;
  let v = 0;
  for (let kick = 0; kick < SHAKE_KICKS.length; kick++) {
    const begin = (kick * SHAKE_STEP) / 1000;
    if (t <= begin) break;
    // Each kick but the last is the target for a step; the last, which lets the row come to rest, is it for as long as the row is asked about.
    const end = kick + 1 < SHAKE_KICKS.length ? Math.min(t, ((kick + 1) * SHAKE_STEP) / 1000) : t;
    const target = SHAKE_KICKS[kick] * ROW_SHAKE;
    const [distance, velocity] = step(SPRINGS.fastSpatial, x - target, v, end - begin);
    x = target + distance;
    v = velocity;
  }
  return x;
}
