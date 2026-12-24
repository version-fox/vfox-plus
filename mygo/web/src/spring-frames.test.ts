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

// The keyframes of a spring (spring-frames.ts), which every motion of the frame of the page plays: one at each frame of 60 Hz, from the
// exact solution of the spring, and exactly where the motion goes at its end. The page has no browser here; a keyframe is read as it is.

import { describe, expect, it } from "vitest";
import { position, settleTime } from "./motion";
import { SPRINGS } from "./spring";
import {
  along,
  clamp01,
  eased,
  edgesOf,
  flight,
  flightAt,
  flightFrames,
  flightTime,
  FRAME,
  px,
  rectOf,
  round,
  sameBox,
  springFrames,
  timeOf,
  within,
  type Edges,
} from "./spring-frames";

const NO_SPEED: Edges = { left: 0, top: 0, right: 0, bottom: 0 };
const STRETCH = { lead: SPRINGS.fastSpatial, follow: SPRINGS.defaultSpatial };
const last = <T>(items: T[]): T => items[items.length - 1];

describe("the numbers of the keyframes", () => {
  it("are rounded to the places asked, and a length is a thousandth of a pixel", () => {
    expect(round(1.23456, 2)).toBe(1.23);
    expect(round(-1.23456, 3)).toBe(-1.235);
    expect(px(12.3456789)).toBe("12.346px");
    expect(px(-0.0004)).toBe("0px");
    expect(clamp01(-1)).toBe(0);
    expect(clamp01(0.4)).toBe(0.4);
    expect(clamp01(7)).toBe(1);
  });

  it("last as long as the slowest of the springs takes to come to rest", () => {
    expect(timeOf(SPRINGS.fastSpatial)).toBeCloseTo(settleTime(SPRINGS.fastSpatial) * 1000, 6);
    expect(timeOf(SPRINGS.fastSpatial, SPRINGS.defaultSpatial, SPRINGS.fastEffects)).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000, 6);
    // The springs of space are slower than those of effects of the same size.
    expect(timeOf(SPRINGS.defaultSpatial)).toBeGreaterThan(timeOf(SPRINGS.defaultEffects));
  });
});

describe("the keyframes of a spring", () => {
  it("come at each frame of 60 Hz, from the start to the end of the motion, and the last is the end", () => {
    const duration = timeOf(SPRINGS.defaultSpatial);
    const keyframes = springFrames(duration, (seconds) => ({ opacity: seconds }));
    expect(keyframes.length).toBe(Math.ceil(duration / FRAME) + 1);
    expect(keyframes[0].offset).toBe(0);
    expect(last(keyframes).offset).toBe(1);
    // A frame apart, and never out of order.
    for (let i = 1; i < keyframes.length - 1; i++) expect((keyframes[i].offset as number) * duration - (keyframes[i - 1].offset as number) * duration).toBeCloseTo(FRAME, 6);
    for (let i = 1; i < keyframes.length; i++) expect(keyframes[i].offset as number).toBeGreaterThan(keyframes[i - 1].offset as number);
    // What `at` says of the end of the motion, to the last keyframe, whatever the frame before it.
    expect(last(keyframes).opacity).toBeCloseTo(duration / 1000, 9);
  });

  it("are the curve of the spring: 0 at the start, a little past 1 on a spring of space, and exactly 1 once it is at rest", () => {
    const spring = SPRINGS.defaultSpatial;
    expect(eased(spring, 0)).toBe(0);
    expect(eased(spring, 0.05)).toBeCloseTo(position(spring, 0.05), 12);
    let farthest = 0;
    for (let seconds = 0; seconds < settleTime(spring); seconds += 1 / 240) farthest = Math.max(farthest, eased(spring, seconds));
    expect(farthest).toBeGreaterThan(1.01);
    expect(farthest).toBeLessThan(1.1);
    expect(eased(spring, settleTime(spring))).toBe(1);
    expect(eased(spring, settleTime(spring) + 3)).toBe(1);
    // A spring of effects goes to its end without passing it.
    for (let seconds = 0; seconds < 1; seconds += 1 / 240) expect(eased(SPRINGS.defaultEffects, seconds)).toBeLessThanOrEqual(1);
  });

  it("carry a value from where it was let go to where it goes, and are exactly there once the spring is at rest", () => {
    const spring = SPRINGS.fastSpatial;
    expect(along(spring, 10, 50, 0)).toBe(10);
    expect(along(spring, 10, 50, settleTime(spring))).toBe(50);
    expect(along(spring, 10, 50, settleTime(spring) + 1)).toBe(50);
    const middle = along(spring, 10, 50, 0.05);
    expect(middle).toBeGreaterThan(10);
    expect(middle).toBeLessThan(60);
  });
});

describe("a box that goes to another", () => {
  const from = edgesOf({ left: 10, top: 20, width: 40, height: 30 });
  const to = edgesOf({ left: 10, top: 120, width: 40, height: 30 });

  it("has the edge that leads on the quick spring and the other on the slow one, and an axis that it does not move along on the slow one", () => {
    const down = flight(from, NO_SPEED, to, STRETCH);
    expect(down.springs.bottom).toBe(STRETCH.lead);
    expect(down.springs.top).toBe(STRETCH.follow);
    expect(down.springs.left).toBe(STRETCH.follow);
    expect(down.springs.right).toBe(STRETCH.follow);
    // Going back up it is the top edge that leads.
    const up = flight(to, NO_SPEED, from, STRETCH);
    expect(up.springs.top).toBe(STRETCH.lead);
    expect(up.springs.bottom).toBe(STRETCH.follow);
    const across = flight(from, NO_SPEED, edgesOf({ left: 90, top: 20, width: 40, height: 30 }), STRETCH);
    expect(across.springs.right).toBe(STRETCH.lead);
    expect(across.springs.left).toBe(STRETCH.follow);
    // A box that stays is all on the slow spring.
    const still = flight(from, NO_SPEED, from, STRETCH);
    for (const edge of Object.values(still.springs)) expect(edge).toBe(STRETCH.follow);
    expect(flightTime(down)).toBeCloseTo(timeOf(STRETCH.lead, STRETCH.follow), 6);
  });

  it("is where it was let go at the start, with the speed that it had, and exactly where it goes at rest", () => {
    const path = flight(from, { left: 100, top: -50, right: 100, bottom: -50 }, to, STRETCH);
    expect(flightAt(path, 0)).toEqual({ at: from, speed: { left: 100, top: -50, right: 100, bottom: -50 } });
    const done = flightAt(path, flightTime(path) / 1000);
    expect(done.at).toEqual(to);
    expect(done.speed).toEqual(NO_SPEED);
    expect(flightAt(path, 60).at).toEqual(to);
  });

  it("draws itself out on the way, the far edge ahead of the near one, and draws together as it arrives", () => {
    const path = flight(from, NO_SPEED, to, STRETCH);
    const base = rectOf(to);
    let longest = 0;
    let when = 0;
    for (let ms = 0; ms <= flightTime(path); ms += FRAME) {
      const box = rectOf(flightAt(path, ms / 1000).at);
      if (box.height > longest) {
        longest = box.height;
        when = ms;
      }
    }
    // It is longer than it is at rest, by a good part of the way that it goes, in the first part of the motion, and is its size again at the end.
    expect(longest).toBeGreaterThan(base.height + 20);
    expect(when).toBeLessThan(flightTime(path) / 2);
    expect(rectOf(flightAt(path, flightTime(path) / 1000).at).height).toBe(base.height);
  });

  it("never passes its end by more than the spring does, and never has a negative size", () => {
    const path = flight(from, NO_SPEED, to, STRETCH);
    const way = to.bottom - from.bottom;
    for (let ms = 0; ms <= flightTime(path); ms += FRAME / 2) {
      const { at } = flightAt(path, ms / 1000);
      expect(at.bottom).toBeLessThan(to.bottom + 0.12 * way);
      expect(at.top).toBeLessThan(to.top + 0.12 * way);
      const box = rectOf(at);
      expect(box.width).toBeGreaterThanOrEqual(0);
      expect(box.height).toBeGreaterThanOrEqual(0);
    }
    // An edge that has passed its opposite makes a box of no size, not a negative one.
    expect(rectOf({ left: 10, top: 10, right: 4, bottom: 3 })).toEqual({ left: 10, top: 10, width: 0, height: 0 });
  });

  it("goes on from the speed that it had: a box that is let go moving down goes farther down than one that was at rest", () => {
    const rest = flight(from, NO_SPEED, to, STRETCH);
    const thrown = flight(from, { left: 0, top: 800, right: 0, bottom: 800 }, to, STRETCH);
    const early = 0.03;
    expect(flightAt(thrown, early).at.bottom).toBeGreaterThan(flightAt(rest, early).at.bottom);
    expect(flightAt(thrown, early).speed.bottom).toBeGreaterThan(flightAt(rest, early).speed.bottom * 0.5);
  });

  it("has keyframes that are the left, top, width and height of the box, where the last is its place exactly", () => {
    const path = flight(from, NO_SPEED, to, STRETCH);
    const duration = flightTime(path);
    const keyframes = flightFrames(path, duration);
    expect(keyframes.length).toBe(Math.ceil(duration / FRAME) + 1);
    expect(keyframes[0]).toMatchObject({ left: px(from.left), top: px(from.top), width: px(40), height: px(30), offset: 0 });
    expect(last(keyframes)).toMatchObject({ left: px(to.left), top: px(to.top), width: "40px", height: "30px", offset: 1 });
    for (const keyframe of keyframes) {
      expect(parseFloat(String(keyframe.width))).toBeGreaterThanOrEqual(0);
      expect(parseFloat(String(keyframe.height))).toBeGreaterThanOrEqual(0);
    }
    // The stretch, from 0 to 1, is told to what is drawn along with it: 0 where the box is its size, and never out of range.
    const told: number[] = [];
    const extra = flightFrames(path, duration, (_box, stretched) => {
      told.push(stretched);
      return { opacity: stretched };
    });
    expect(told.length).toBe(extra.length);
    expect(told[0]).toBe(0);
    expect(last(told)).toBe(0);
    expect(Math.max(...told)).toBeGreaterThan(0.5);
    for (const value of told) {
      expect(value).toBeGreaterThanOrEqual(0);
      expect(value).toBeLessThanOrEqual(1);
    }
  });
});

describe("the boxes of the page", () => {
  const at = (left: number, top: number, width: number, height: number) => ({ getBoundingClientRect: () => ({ left, top, width, height }) }) as unknown as Element;

  it("are told within another, from the corner of it", () => {
    expect(within(at(110, 220, 40, 30), at(100, 200, 500, 500))).toEqual({ left: 10, top: 20, width: 40, height: 30 });
  });

  it("are the same to half a pixel", () => {
    const box = { left: 10, top: 20, width: 40, height: 30 };
    expect(sameBox(box, { left: 10.4, top: 19.6, width: 40.4, height: 29.6 })).toBe(true);
    expect(sameBox(box, { left: 10.6, top: 20, width: 40, height: 30 })).toBe(false);
    expect(sameBox(box, { left: 10, top: 20, width: 40, height: 31 })).toBe(false);
  });
});
