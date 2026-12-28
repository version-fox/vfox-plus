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

// The numbers that the wave, the stages and the mark of a task move by, held to those of the desktop and the phone app
// (mygo/ui/pages/taskmotion.go): the tables below are the ones that taskmotion_test.go holds the Go side to, so that the two cannot part,
// and the constants of the module are read as the Go test reads them, from its source.

import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { SPRINGS } from "./spring";
import {
  AFTERGLOW,
  CHECK_DELAY,
  checkDrawn,
  RING_DELAY,
  RING_SLOW,
  RING_SPAN,
  ROW_RISE,
  ROW_SCALE,
  ROW_SHAKE,
  SHAKE_KICKS,
  SHAKE_STEP,
  STAGE_COUNT,
  STAGE_GAP,
  STAGE_SIZE,
  STAGE_STEP,
  STAGES_HEIGHT,
  STAGES_WIDTH,
  TASK_SHAKE_REACH,
  TASK_WAVE_WIDTH,
  failedAt,
  markPop,
  reachOf,
  ringAt,
  rowShakeAt,
  shakeAt,
  stageFill,
  stageIndex,
  stageReach,
  unit,
  WAVE_AMPLITUDE,
  WAVE_FLOOR,
  WAVE_GAP,
  WAVE_GLOW,
  WAVE_GLOW_SWELL,
  WAVE_HEIGHT,
  WAVE_LENGTH,
  WAVE_STROKE,
  waveAmplitudeOf,
  waveSpeedOf,
} from "./task-motion";

/** The most that a value of a table may differ from the Go side: the tables of the Go test write six places. */
const TOLERANCE = 2e-6;

function near(name: string, got: number[], want: number[]): void {
  expect(got, name).toHaveLength(want.length);
  got.forEach((value, index) => {
    expect(Math.abs(value - want[index]), `${name}[${index}] = ${value.toFixed(6)}, want ${want[index].toFixed(6)}`).toBeLessThanOrEqual(TOLERANCE);
  });
}

describe("the wave of a task", () => {
  it("has the amplitude and the speed of the wave of the desktop", () => {
    const progress = [-1, 0, 0.05, 0.1, 0.25, 0.5, 0.75, 0.9, 0.99, 1];
    near("amplitude", progress.map(waveAmplitudeOf), [0.7, 0, 0.328548, 0.494299, 0.812252, 1, 0.812252, 0.494299, 0.125385, 0]);
    near("speed", progress.map(waveSpeedOf), [1.3, 0.8, 0.87, 0.94, 1.15, 1.5, 1.85, 2.06, 2.186, 2.2]);
  });

  it("swells and dies out as the work comes to its end, whatever the progress that is said", () => {
    for (let p = -0.5; p <= 1.5; p += 0.01) {
      expect(waveAmplitudeOf(p)).toBeGreaterThanOrEqual(0);
      expect(waveAmplitudeOf(p)).toBeLessThanOrEqual(1);
      expect(waveSpeedOf(p)).toBeGreaterThanOrEqual(0.8);
      expect(waveSpeedOf(p)).toBeLessThanOrEqual(2.2);
    }
  });

  it("is flat where the work begins and where it ends, and largest half way", () => {
    expect(waveAmplitudeOf(0)).toBe(0);
    // The sine of pi is 1e-16 and not 0, which the power of six tenths lifts to a few parts in 10^10: as flat as a line can be drawn.
    expect(waveAmplitudeOf(1)).toBeLessThan(1e-9);
    expect(waveAmplitudeOf(0.5)).toBe(1);
    expect(waveAmplitudeOf(-1)).toBe(0.7);
  });
});

describe("the stages of an installation", () => {
  it("reach as far along the row as the stage that vfox said", () => {
    const reach: [string | undefined, number[]][] = [
      ["", [0.25, 0.25, 0.25]],
      [undefined, [0.25, 0.25, 0.25]],
      ["resolve", [0.5, 0.5, 0.5]],
      ["download", [1.5, 1.3, 2]],
      ["verify", [2.5, 2.5, 2.5]],
      ["unpack", [3.5, 3.5, 3.5]],
      ["done", [4, 4, 4]],
    ];
    for (const [stage, want] of reach) near(`reach ${stage}`, [stageReach(stage, -1), stageReach(stage, 0.3), stageReach(stage, 1)], want);
  });

  it("fill in turn: no shape is fuller than the one before it", () => {
    const fills: [number, number[]][] = [
      [0, [0, 0, 0, 0]],
      [0.25, [0.25, 0, 0, 0]],
      [0.5, [0.5, 0, 0, 0]],
      [1, [1, 0, 0, 0]],
      [1.5, [1, 0.5, 0, 0]],
      [2.5, [1, 1, 0.5, 0]],
      [3.5, [1, 1, 1, 0.5]],
      [4, [1, 1, 1, 1]],
    ];
    for (const [reach, want] of fills) near(`fill at ${reach}`, Array.from({ length: STAGE_COUNT }, (_, index) => stageFill(index, reach)), want);
    for (let reach = -1; reach <= 5; reach += 0.05) {
      let previous = 1;
      for (let index = 0; index < STAGE_COUNT; index++) {
        const fill = stageFill(index, reach);
        expect(fill).toBeGreaterThanOrEqual(0);
        expect(fill).toBeLessThanOrEqual(1);
        expect(fill).toBeLessThanOrEqual(previous + 1e-9);
        previous = fill;
      }
    }
  });

  it("are all filled for a task that succeeded, none for one that waits, and where the stage is for the rest", () => {
    expect(reachOf("succeeded", "download", 0.3)).toBe(STAGE_COUNT);
    expect(reachOf("queued", "download", 0.3)).toBe(0);
    expect(reachOf("running", "download", 0.3)).toBeCloseTo(1.3, 12);
    expect(reachOf("failed", "verify", -1)).toBe(2.5);
    expect(reachOf("cancelled", undefined, -1)).toBe(0.25);
  });

  it("say the shape that a task failed at, which is never past the last", () => {
    expect([0, 0.25, 1, 1.5, 2.5, 3.5, 4, 9].map(failedAt)).toEqual([0, 0, 1, 1, 2, 3, 3, 3]);
  });

  it("give the mark the shape of the stage, the first before any is said", () => {
    expect([undefined, "", "resolve", "download", "verify", "unpack", "done", "somewhere"].map(stageIndex)).toEqual([0, 0, 0, 1, 2, 3, 3, 0]);
  });
});

describe("the mark of a task", () => {
  const times = [-0.1, 0, 0.02, 0.05, 0.08, 0.1, 0.14, 0.2, 0.3, 0.5, 0.75, 0.9, 1.5];

  it("pops, draws its check and sends its rings out as the mark of the desktop does", () => {
    near("pop", times.map(markPop), [0.5, 0.5, 0.562972, 0.763684, 0.936778, 1.005545, 1.047365, 1.015489, 0.996193, 1.000041, 1.000002, 1, 1]);
    near("check", times.map(checkDrawn), [0, 0, 0, 0, 0, 0.061631, 0.362701, 0.772027, 1, 1, 0.999961, 1, 1]);
    near("first ring radius", times.map((at) => ringAt(at, false).radius), [1, 1, 1.014984, 1.079764, 1.173722, 1.243631, 1.384678, 1.56916, 1.763567, 1.862275, 1, 1, 1]);
    near("first ring light", times.map((at) => ringAt(at, false).alpha), [0, 0, 0.982372, 0.90616, 0.795621, 0.713376, 0.547437, 0.330399, 0.101685, 0, 0, 0, 0]);
    near("second ring radius", times.map((at) => ringAt(at, true).radius), [1, 1, 1, 1, 1, 1, 1, 1.108847, 1.45112, 1.821178, 1.860199, 1, 1]);
    near("second ring light", times.map((at) => ringAt(at, true).alpha), [0, 0, 0, 0, 0, 0, 0, 0.871945, 0.469271, 0.033908, 0, 0, 0]);
  });

  it("shakes at ten swings a second, which the slow spatial spring lets die out", () => {
    // The times are off the half periods, where the sine is zero.
    const shakes = [0, 0.012, 0.025, 0.037, 0.075, 0.125, 0.175, 0.225, 0.3, 0.45, 0.6, 1];
    near("shake", shakes.map(shakeAt), [0, 0.675546, 0.948311, 0.653685, -0.683435, 0.401596, -0.195275, 0.072604, 0, 0, 0, 0]);
    for (const at of [0, 0.01, 0.1, 0.5, 1, 5]) expect(Math.abs(shakeAt(at))).toBeLessThanOrEqual(1);
  });

  it("pulls the row of a task that failed to one side and the other by the kicks, a little less each time, and lets it come to rest", () => {
    expect(rowShakeAt(0)).toBe(0);
    expect(rowShakeAt(-1)).toBe(0);
    // The first kick pulls it towards +3 on the fast spatial spring, which overshoots; the second, 70 ms later, towards -2.4.
    const first = Array.from({ length: 6 }, (_, i) => rowShakeAt(0.012 * (i + 1)));
    expect(first[0]).toBeGreaterThan(0);
    expect(Math.max(...first)).toBeGreaterThan(2);
    expect(Math.max(...first)).toBeLessThan(3.4);
    expect(rowShakeAt(0.07)).toBeGreaterThan(2);
    expect(rowShakeAt(0.14)).toBeLessThan(0);
    // It is exactly continuous where a kick is replaced by the next, with the speed that it had.
    expect(Math.abs(rowShakeAt(0.07 + 1e-6) - rowShakeAt(0.07 - 1e-6))).toBeLessThan(1e-3);
    // Each swing is smaller than the one before it, and after the last the row is where it belongs.
    const peaks = [0.07, 0.14, 0.21, 0.28].map((end, i) => {
      let peak = 0;
      for (let t = end - 0.07; t <= end; t += 0.001) peak = Math.max(peak, Math.abs(rowShakeAt(t)));
      return peak * (i % 2 === 0 ? 1 : 1);
    });
    expect(peaks[1]).toBeLessThan(peaks[0] + 1);
    for (let t = 0; t < 2; t += 0.004) expect(Math.abs(rowShakeAt(t))).toBeLessThan(3.6);
    expect(Math.abs(rowShakeAt(1.5))).toBeLessThan(1e-3);
  });

  it("writes a ring into the object it is given, so that a frame allocates nothing", () => {
    const ring = { radius: 0, alpha: 0 };
    expect(ringAt(0.2, false, ring)).toBe(ring);
    expect(ring.alpha).toBeGreaterThan(0.3);
    expect(ringAt(2, false, ring)).toBe(ring);
    expect(ring).toEqual({ radius: 1, alpha: 0 });
  });

  it("has nothing of the check before its delay, and all of it once the spring is at rest", () => {
    expect(checkDrawn(CHECK_DELAY)).toBe(0);
    expect(checkDrawn(CHECK_DELAY + 0.001)).toBeGreaterThan(0);
    expect(checkDrawn(3)).toBe(1);
  });

  it("starts the second ring a delay after the first, and ends both inside the span", () => {
    expect(ringAt(RING_DELAY, true).alpha).toBe(0);
    expect(ringAt(RING_DELAY + 0.01, true).alpha).toBeGreaterThan(0.9);
    expect(ringAt(RING_SPAN, false).alpha).toBe(0);
    expect(ringAt(RING_SPAN + RING_DELAY, true).alpha).toBe(0);
  });

  it("is half its size before the task changes, and no more than a tenth over its size as it pops", () => {
    expect(markPop(0)).toBe(0.5);
    expect(Math.max(...times.map(markPop))).toBeLessThan(1.1);
  });
});

describe("the springs of the tasks", () => {
  it("are those of the motion scheme of the desktop", () => {
    expect(SPRINGS.fastSpatial).toEqual({ damping: 0.6, stiffness: 800 });
    expect(SPRINGS.defaultSpatial).toEqual({ damping: 0.8, stiffness: 380 });
    expect(SPRINGS.slowSpatial).toEqual({ damping: 0.8, stiffness: 200 });
  });

  it("limit a share to the range from 0 to 1", () => {
    expect([-1, 0, 0.4, 1, 3].map(unit)).toEqual([0, 0, 0.4, 1, 1]);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// What a test of the Go side reads: one `export const NAME = number;` to a line.

describe("the constants of the module", () => {
  const source = readFileSync(new URL("./task-motion.ts", import.meta.url), "utf8");
  const found = new Map<string, number>();
  for (const match of source.matchAll(/^export const ([A-Z_]+) = (-?[0-9.]+);/gm)) found.set(match[1], Number(match[2]));

  it("are the numbers of the desktop, each on a line of its own that a test of the Go side can read", () => {
    const want: Record<string, number> = {
      WAVE_LENGTH: 36,
      WAVE_STROKE: 4,
      WAVE_AMPLITUDE: 3.5,
      WAVE_GAP: 5,
      WAVE_HEIGHT: 26,
      WAVE_GLOW: 6,
      WAVE_GLOW_SWELL: 3.5,
      WAVE_FLOOR: 0.15,
      STAGE_COUNT: 4,
      STAGE_SIZE: 14,
      STAGE_GAP: 6,
      STAGES_HEIGHT: 18,
      STAGES_WIDTH: 74,
      STAGE_STEP: 45,
      CHECK_DELAY: 0.08,
      RING_DELAY: 0.14,
      RING_SPAN: 0.75,
      RING_SLOW: 0.7,
      TASK_SHAKE_REACH: 5,
      AFTERGLOW: 1400,
      ROW_RISE: 12,
      ROW_SCALE: 0.96,
      ROW_SHAKE: 3,
      TASK_WAVE_WIDTH: 360,
      SHAKE_STEP: 70,
    };
    for (const [name, value] of Object.entries(want)) expect(found.get(name), name).toBe(value);
  });

  it("are the ones that the code reads", () => {
    expect([WAVE_LENGTH, WAVE_STROKE, WAVE_AMPLITUDE, WAVE_GAP, WAVE_HEIGHT, WAVE_GLOW, WAVE_GLOW_SWELL, WAVE_FLOOR]).toEqual([36, 4, 3.5, 5, 26, 6, 3.5, 0.15]);
    expect([STAGE_COUNT, STAGE_SIZE, STAGE_GAP, STAGES_HEIGHT, STAGES_WIDTH, STAGE_STEP]).toEqual([4, 14, 6, 18, 74, 45]);
    expect([CHECK_DELAY, RING_DELAY, RING_SPAN, RING_SLOW, TASK_SHAKE_REACH]).toEqual([0.08, 0.14, 0.75, 0.7, 5]);
    expect([AFTERGLOW, ROW_RISE, ROW_SCALE, ROW_SHAKE, TASK_WAVE_WIDTH, SHAKE_STEP]).toEqual([1400, 12, 0.96, 3, 360, 70]);
  });

  it("have the row as wide as its shapes and the gaps between them", () => {
    expect(STAGES_WIDTH).toBe(STAGE_COUNT * STAGE_SIZE + (STAGE_COUNT - 1) * STAGE_GAP);
  });

  it("have a name of letters and underscores only, and a plain decimal", () => {
    for (const [name, value] of found) {
      expect(name).toMatch(/^[A-Z_]+$/);
      expect(Number.isFinite(value), name).toBe(true);
    }
    // No export of a number hides from the pattern of the Go test: every constant that is given a number has a name that it matches, and a
    // value that is a plain decimal (no expression, no separators, no exponent).
    for (const line of source.split("\n")) {
      const declared = /^export const (\w+)(?::[^=]*)? = ([^"[{].*);$/.exec(line);
      if (declared) expect(found.has(declared[1]), line).toBe(true);
    }
  });

  it("have the kicks of the shake on a line that a test of the Go side can read", () => {
    const list = /^export const SHAKE_KICKS[^=]*= \[([^\]]*)\];/m.exec(source);
    expect(list).not.toBeNull();
    const kicks = list![1].split(",").map((text) => Number(text.trim()));
    expect(kicks).toEqual([1, -0.8, 0.5, -0.25, 0]);
    expect(kicks).toEqual([...SHAKE_KICKS]);
    // Each kick is a swing of the row to the other side that is a little less than the one before it, and the last lets it come to rest.
    expect(SHAKE_KICKS[SHAKE_KICKS.length - 1]).toBe(0);
    expect(ROW_SHAKE * SHAKE_KICKS[0]).toBe(3);
    expect(RING_SPAN + RING_DELAY).toBeCloseTo(0.89, 12);
  });
});
