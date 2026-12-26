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

// The story of the orbit (mygo/ui/picture/orbit_story.go, orbit_story_test.go): who is in the picture, and what the bead of the task and the
// seat do as the task runs and ends. The numbers of the story are held to the desktop's by orbit-golden.test.ts.

import { describe, expect, it } from "vitest";
import { MOONS } from "./orbit-sky";
import { castOf, moonTarget, OrbitStory, SCOPE, sinceOf, wrap, type Cast } from "./orbit-story";
import { shownParcel, type Parcel, type Pipeline } from "./scene";

const parcel = (over: Partial<Parcel> = {}): Parcel => ({ task: 9, environment: "local", sdk: "java", version: "21-tem", status: "running", operation: "use", scope: "global", ...over });

/** The cast of a pipeline, as a frame has it. */
const castOfPipeline = (pipeline: Pipeline): Cast => castOf({ pipeline, parcel: shownParcel(pipeline) });

/** One parcel as the pipeline of its family has it: running is the current one, waiting is in the queue, and one that ended is the first of those that did. */
function pipelineOf(one: Parcel): Pipeline {
  if (one.status === "running") return { current: one, queue: [], ended: [] };
  if (one.status === "queued") return { queue: [one], ended: [] };
  return { queue: [], ended: [one] };
}

describe("who is in the picture", () => {
  it("is nobody where nothing runs, waits or ended", () => {
    const cast = castOfPipeline({ queue: [], ended: [] });
    expect(cast.has).toBe(false);
    expect([cast.running, cast.done, cast.failed, cast.cancelled, cast.seated]).toEqual([false, false, false, false, false]);
  });

  it("is the task that runs, or else the one that ended last, with those that wait besides it and those that ended before it", () => {
    const waiting = [parcel({ task: 10, status: "queued" }), parcel({ task: 11, status: "queued" })];
    const earlier = [parcel({ task: 8, status: "failed" }), parcel({ task: 7, status: "succeeded" })];
    const running = castOfPipeline({ current: parcel(), queue: waiting, ended: earlier });
    expect([running.has, running.waiting, running.running, running.parcel.task, running.others.length, running.echoes.length]).toEqual([true, false, true, 9, 2, 2]);
    const over = castOfPipeline({ queue: waiting, ended: [parcel({ status: "succeeded" }), ...earlier] });
    expect([over.done, over.parcel.task, over.others.length, over.echoes.length]).toEqual([true, 9, 2, 2]);
  });

  it("is the first that waits, when nothing runs or ended, and the others are those that wait besides it", () => {
    const cast = castOfPipeline({ queue: [parcel({ task: 10, status: "queued" }), parcel({ task: 11, status: "queued" }), parcel({ task: 12, status: "queued" })], ended: [] });
    expect([cast.has, cast.waiting, cast.running, cast.parcel.task, cast.others.map((other) => other.task)]).toEqual([true, true, false, 10, [11, 12]]);
  });

  it("takes an operation that is no unuse for a use, and says where it acts as the parcel says, or says nowhere", () => {
    for (const operation of [undefined, "", "use", "install"]) expect(castOfPipeline(pipelineOf(parcel({ operation }))).unuse, String(operation)).toBe(false);
    expect(castOfPipeline(pipelineOf(parcel({ operation: "unuse" }))).unuse).toBe(true);
    expect(castOfPipeline(pipelineOf(parcel({ scope: "global" }))).scope).toBe(SCOPE.global);
    expect(castOfPipeline(pipelineOf(parcel({ scope: "project" }))).scope).toBe(SCOPE.project);
    expect(castOfPipeline(pipelineOf(parcel({ scope: undefined }))).scope).toBe(SCOPE.none);
  });

  it("has the bead in the middle after a use that came in and an unuse that has not, and nowhere else", () => {
    const seated = (operation: string, status: Parcel["status"]) => castOfPipeline(pipelineOf(parcel({ operation, status }))).seated;
    expect(seated("use", "succeeded")).toBe(true);
    expect(seated("use", "running")).toBe(false);
    expect(seated("use", "failed")).toBe(false);
    expect(seated("use", "cancelled")).toBe(false);
    expect(seated("unuse", "succeeded")).toBe(false);
    expect(seated("unuse", "running")).toBe(true);
    expect(seated("unuse", "failed")).toBe(true);
    expect(seated("unuse", "queued")).toBe(true);
  });
});

describe("the angles, the moons and the time of an end", () => {
  it("wrap an angle into (-π, π]", () => {
    for (const a of [-7, -3, 0, 3, 3.5, 10, 100]) {
      const wrapped = wrap(a);
      expect(wrapped).toBeGreaterThan(-Math.PI - 1e-9);
      expect(wrapped).toBeLessThanOrEqual(Math.PI + 1e-9);
      expect(Math.cos(wrapped)).toBeCloseTo(Math.cos(a), 9);
      expect(Math.sin(wrapped)).toBeCloseTo(Math.sin(a), 9);
    }
  });

  it("draw a moon towards the pointer by at most a third of a radian, as far as the pointer is near, and not at all where it is not", () => {
    expect(moonTarget(0.9, 1.5, 0)).toBe(0);
    expect(moonTarget(0.9, 1.5, 1)).toBeGreaterThan(0);
    expect(moonTarget(0.9, 0.2, 1)).toBeLessThan(0);
    expect(Math.abs(moonTarget(0, 3, 1))).toBeLessThanOrEqual(0.35 + 1e-9);
    expect(Math.abs(moonTarget(0, 3, 1))).toBeGreaterThan(Math.abs(moonTarget(0, 3, 0.3)));
  });

  it("count the seconds from the end of a task, and are over an hour where the picture did not see one", () => {
    expect(sinceOf(2500, 2000)).toBe(0.5);
    expect(sinceOf(2000, 2500)).toBe(0);
    expect(sinceOf(2000, null)).toBe(3600);
  });
});

/** A story that is stepped by hand, a frame of 16 ms at a time, with the phase of the clock going on as far. */
function rig(first: Parcel) {
  const story = new OrbitStory();
  let pipeline = pipelineOf(first);
  let i = 0;
  const step = (still = false): boolean => {
    const cast = castOfPipeline(pipeline);
    const moving = story.step(i === 0 ? 0 : 0.016, cast, still, i * 0.016, 1_000_000 + i * 16);
    i++;
    return moving;
  };
  return {
    story,
    now: () => 1_000_000 + (i - 1) * 16,
    step,
    run: (frames: number, still = false) => {
      for (let n = 0; n < frames; n++) step(still);
    },
    set: (next: Parcel) => (pipeline = pipelineOf(next)),
    cast: () => castOfPipeline(pipeline),
  };
}

describe("the story of the bead", () => {
  it("is the picture as it is at the first frame, whatever the task already did: a use that came in has the bead in the middle at once, and nothing plays", () => {
    const { story, step } = rig(parcel({ status: "succeeded" }));
    expect(step()).toBe(false);
    expect([story.travel.x, story.scope.x, story.gather.x, story.endedAt]).toEqual([1, 1, 0, null]);
    const seat = rig(parcel({ operation: "unuse", status: "succeeded" }));
    seat.step();
    expect([seat.story.travel.x, seat.story.scope.x]).toEqual([0, 0]);
  });

  it("has the bead of a task that runs gather itself and go round the ring, with no end to say how far it has come", () => {
    const { story, run, step } = rig(parcel());
    run(10);
    expect(story.gather.x).toBe(1);
    expect(step()).toBe(true);
    const before = story.off.x;
    run(20);
    expect(story.off.x).not.toBe(before);
    // Round the ring and round again: the angle wraps, and never says it is done.
    run(2000);
    expect(Math.abs(story.off.x)).toBeLessThanOrEqual(Math.PI);
    expect(story.endedAt).toBeNull();
  });

  it("trades the places of the bead and the seat as a use comes in: the bead crosses to the middle, past it a little, and rests there", () => {
    const { story, run, set, now } = rig(parcel());
    run(30);
    set(parcel({ status: "succeeded" }));
    run(1);
    expect(story.endedAt).toBe(now());
    let top = 0;
    for (let n = 0; n < 200; n++) {
      run(1);
      top = Math.max(top, story.travel.x);
    }
    expect(top).toBeGreaterThan(1);
    expect(story.travel.x).toBe(1);
    expect(story.scope.x).toBe(1);
    expect(story.gather.x).toBe(0);
    expect(story.off.x).toBe(0);
  });

  it("has the bead of an unuse give the seat up: it is in the middle while the task runs, and goes out to the ring as it succeeds", () => {
    const { story, run, set } = rig(parcel({ operation: "unuse" }));
    run(30);
    expect(story.travel.x).toBe(1);
    set(parcel({ operation: "unuse", status: "succeeded" }));
    run(200);
    expect(story.travel.x).toBe(0);
    expect(story.scope.x).toBe(0);
  });

  it("leaves the trade where it was where the task failed or was cancelled", () => {
    for (const status of ["failed", "cancelled"] as const) {
      for (const operation of ["use", "unuse"]) {
        const { story, run, set } = rig(parcel({ operation }));
        run(30);
        const at = story.travel.x;
        set(parcel({ operation, status }));
        run(200);
        expect(story.travel.x, `${operation} ${status}`).toBe(at);
      }
    }
  });

  it("plays the end of another task that is over when it first sees it, from where its story starts, and not that of the first one it saw", () => {
    const { story, run, set } = rig(parcel({ status: "succeeded" }));
    run(5);
    expect(story.travel.x).toBe(1);
    set(parcel({ task: 10, operation: "unuse", status: "succeeded" }));
    run(1);
    // The unuse that is over starts with the bead in the middle and gives the seat up.
    expect(story.travel.x).toBeGreaterThan(0.9);
    expect(story.endedAt).not.toBeNull();
    expect(story.from).toBe("java");
    run(200);
    expect(story.travel.x).toBe(0);
  });

  it("is still with less motion: the trade is where the task puts it, and the moons are where they rest", () => {
    const { story, run, set } = rig(parcel());
    run(10);
    set(parcel({ status: "succeeded" }));
    run(1, true);
    expect([story.travel.x, story.gather.x, story.endedAt]).toEqual([1, 0, null]);
    story.moons.forEach((moon) => moon.jump(0.4));
    run(1, true);
    expect(story.moons.map((moon) => moon.x)).toHaveLength(MOONS.length);
  });

  it("says that it is moving until its springs rest, and no more", () => {
    const { run, set, step } = rig(parcel({ status: "succeeded" }));
    run(5);
    set(parcel({ task: 10, status: "running" }));
    expect(step()).toBe(true);
    set(parcel({ task: 10, status: "succeeded" }));
    let moving = true;
    for (let n = 0; n < 400 && moving; n++) moving = step();
    expect(moving).toBe(false);
  });
});
