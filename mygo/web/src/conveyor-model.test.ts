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

import { describe, expect, it } from "vitest";
import { newMemory, remember, type ActivityMemory } from "./activity-model";
import { BAY_PITCH, binSlide, conveyorCamera, conveyorFrame, QUEUE_X, queueAt, restart, SHELF_X, shelfAt, spreadOf, STATION_X, stationAt, YAW } from "./conveyor-model";
import type { Parcel, Pipeline } from "./scene";
import { Motions } from "./spring";

const parcel = (over: Partial<Parcel> = {}): Parcel => ({ task: 2, environment: "local", sdk: "java", version: "21-tem", status: "running", ...over });
const current = (over: Partial<Parcel> = {}): Pipeline => ({ current: parcel(over), queue: [], ended: [] });
const ended = (over: Partial<Parcel>): Pipeline => ({ queue: [], ended: [parcel(over)] });

/** The frame of a pipeline that has just appeared, at `now`. */
function frame(pipeline: Pipeline, now = 0, still = false, memory: ActivityMemory = newMemory()) {
  remember(memory, pipeline.current ?? pipeline.ended[0] ?? null, now);
  return conveyorFrame(pipeline, memory, new Motions(() => still), now, { yaw: 0, text: 1, still });
}

describe("another parcel", () => {
  it("starts at the queue, closed and empty, rather than where the one before it ended", () => {
    const motions = new Motions();
    const memory = newMemory();
    const options = { yaw: 0, text: 1, still: false };
    const before = ended({ status: "succeeded", stage: "done" });
    expect(remember(memory, before.ended[0], 0)).toBe(false);
    conveyorFrame(before, memory, motions, 0, options);
    const next = current({ task: 3, stage: "download", progress: 0.2 });
    expect(remember(memory, next.current!, 1000)).toBe(true);
    restart(motions, 1000);
    const first = conveyorFrame(next, memory, motions, 1000, options);
    expect([first.x, first.lid, first.gone, first.fill, first.at]).toEqual([QUEUE_X, 0, 0, 0, 0]);
    const later = conveyorFrame(next, memory, motions, 1100, options);
    expect(later.x).toBeGreaterThan(QUEUE_X);
    expect(later.at).toBeGreaterThan(0);
    expect(remember(memory, next.current!, 1100)).toBe(false);
  });
});

describe("the frame of the conveyor", () => {
  it("puts the parcel at its station, filled as far as it downloaded", () => {
    const f = frame(current({ stage: "download", progress: 0.42 }));
    expect(f.x).toBeCloseTo(STATION_X[1]);
    expect(f.fill).toBeCloseTo(0.42);
    expect(f.mode).toBe("conveyor");
    expect(f.on).toEqual([0, 1, 0, 0, 0]);
    expect(f.over).toEqual([1, 0, 0, 0, 0]);
    expect(f.lid).toBe(0);
  });

  it("opens it while it unpacks, and lands it on the shelf once installed", () => {
    const unpacking = frame(current({ stage: "unpack" }));
    expect([unpacking.fill, unpacking.lid, unpacking.gone]).toEqual([1, 1, 0]);
    const done = frame(ended({ status: "succeeded", stage: "done" }));
    expect([done.x, done.gone, done.tile]).toEqual([STATION_X[3], 1, 1]);
    expect(done.over).toEqual([1, 1, 1, 1, 1]);
    expect(done.on).toEqual([0, 0, 0, 0, 0]);
  });

  it("marks where it failed, where it stays with what it had downloaded", () => {
    const f = frame(ended({ status: "failed", stage: "download", progress: 0.2 }));
    expect(f.x).toBeCloseTo(STATION_X[1]);
    expect(f.fill).toBeCloseTo(0.2);
    expect(f.bad).toEqual([0, 1, 0, 0, 0]);
    expect([f.errored, f.lid, f.gone]).toEqual([1, 0, 0]);
  });

  it("waits at the start without a parcel", () => {
    const f = frame({ queue: [parcel({ status: "queued" })], ended: [] });
    expect([f.x, f.fill, f.parcel]).toEqual([QUEUE_X, 0, null]);
  });
});

describe("the bin of what failed", () => {
  it("slides the parcel of a failure into the bin after a moment, at once while nothing moves", () => {
    const memory = newMemory();
    remember(memory, parcel(), 0);
    const failed = ended({ status: "failed", stage: "download" });
    expect(binSlide(frame(failed, 0, false, memory))).toBe(0);
    expect(binSlide(frame(failed, 1250, false, memory))).toBeCloseTo(0.5);
    expect(binSlide(frame(failed, 5000, false, memory))).toBe(1);
    expect(binSlide(frame(failed, 0, true))).toBe(1);
    expect(binSlide(frame(current()))).toBe(0);
  });
});

describe("the spread of the room", () => {
  // The desktop's (mygo/ui/picture/conveyor_pointer_test.go: TestAWideRoomSpreadsTheStationsApart).
  it("is none where the picture is narrow, and keeps the places of the stations", () => {
    for (const size of [{ w: 340, h: 260 }, { w: 360, h: 800 }, { w: 559, h: 300 }]) {
      const lay = spreadOf(size.w, size.h);
      expect([lay.k, lay.bays, lay.yaw]).toEqual([1, 0, YAW]);
      expect([queueAt(lay), shelfAt(lay), stationAt(lay, 2)]).toEqual([QUEUE_X, SHELF_X, STATION_X[2]]);
      expect([lay.from, lay.to]).toEqual([QUEUE_X + 1.1, SHELF_X - 0.8]);
    }
  });

  it("grows with the width where the picture is wide, to 1.6 times and two bays more, and keeps the slant of the belt", () => {
    const wide = spreadOf(1280, 300);
    expect(wide.k).toBeCloseTo(1.6, 12);
    expect(wide.bays).toBe(2);
    // The belt slants across the picture by the same angle on the screen, whatever it is stretched to: sin(yaw) goes as 1/k.
    expect(Math.sin(wide.yaw) * wide.k).toBeCloseTo(Math.sin(YAW), 12);
    // Between the two, it grows as the width does, and the bays come as the room does.
    const ks = [560, 700, 900, 1100, 1280].map((w) => spreadOf(w, 300).k);
    expect(ks).toEqual([...ks].sort((a, b) => a - b));
    expect(spreadOf(900, 300).k).toBeCloseTo((900 - 24) / (2.2 * 300), 12);
    expect(spreadOf(900, 300).bays).toBe(1);
    // A picture that is taller than it is wide is not stretched.
    expect(spreadOf(700, 800).k).toBe(1);
  });
});

describe("the camera of the conveyor", () => {
  const wide = { w: 900, h: 300 };
  const narrow = { w: 358, h: 260 };

  it("fits the whole belt into a wide picture, as far as the room is spread in it", () => {
    for (const size of [wide, { w: 1280, h: 300 }, { w: 1280, h: 800 }]) {
      const camera = conveyorCamera(frame(current()), size);
      const lay = spreadOf(size.w, size.h);
      for (const x of [queueAt(lay) - 0.7, shelfAt(lay) + lay.bays * BAY_PITCH + 0.75]) {
        const at = camera.at(x, 0.25, 0);
        expect(at.x, `${size.w} by ${size.h}`).toBeGreaterThan(0);
        expect(at.x, `${size.w} by ${size.h}`).toBeLessThan(size.w);
      }
      // The heads of the stations have room over them for their signs and names.
      expect(camera.at(stationAt(lay, 0), 2.04, 0).y).toBeGreaterThan(40);
    }
  });

  it("shows the part of a narrow picture where the parcel is", () => {
    for (const [stage, x] of [["download", STATION_X[1]], ["unpack", STATION_X[3]]] as const) {
      const camera = conveyorCamera(frame(current({ stage })), narrow);
      expect(camera.at(x, 0.75, -0.25).x).toBeCloseTo(narrow.w / 2, 0);
      // As large as the height or the part of the belt allows.
      expect(camera.scale).toBeLessThanOrEqual(narrow.w / 6.1);
      expect(camera.scale).toBeGreaterThan(30);
    }
    const done = conveyorCamera(frame(ended({ status: "succeeded" })), narrow);
    expect(done.at(SHELF_X - 1.4, 0.75, -0.25).x).toBeCloseTo(narrow.w / 2, 0);
  });

  it("keeps its size while it is turned", () => {
    const rest = conveyorCamera(frame(current()), wide);
    const turned = conveyorCamera({ ...frame(current()), yaw: 0.6 }, wide);
    expect(turned.scale).toBe(rest.scale);
    expect(turned.at(0, 0, 0)).toEqual(rest.at(0, 0, 0));
    expect(turned.at(3, 0, 1).x).not.toBeCloseTo(rest.at(3, 0, 1).x);
  });

  it("makes room for the bin as it is shown", () => {
    const hidden = conveyorCamera(frame(ended({ status: "failed" })), wide);
    const plain = conveyorCamera(frame(current()), wide);
    expect(hidden.scale).toBeLessThan(plain.scale);
  });
});
