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

// What the conveyor remembers between its frames (conveyor-state.ts), as the desktop's tests hold it (mygo/ui/picture/conveyor_details_test.go):
// the events of the pointer tell it where the pointer is and when it pressed, its springs begin where the desktop's do and end where
// they began, and its state lives and dies with the springs of its picture.

import { describe, expect, it } from "vitest";
import { ease, put, stateOf, watchPointer, type PointerLook } from "./conveyor-state";
import { Motions, SPRINGS } from "./spring";

/** An element that has the box of a rectangle at (left, top), and that events can be sent to. */
function element(left = 10, top = 20) {
  const target = new EventTarget() as EventTarget & { getBoundingClientRect: () => { left: number; top: number } };
  target.getBoundingClientRect = () => ({ left, top });
  const send = (type: string, x: number, y: number) => target.dispatchEvent(Object.assign(new Event(type), { clientX: x, clientY: y }));
  return { target: target as unknown as HTMLElement, send };
}

const blank = (): PointerLook => ({ x: 0, y: 0, set: false, over: false, pressedAt: null, pressX: 0, pressY: 0 });

describe("the pointer of the conveyor", () => {
  it("is told where it is, in pixels of the picture, as it comes, moves and goes", () => {
    const look = blank();
    const { target, send } = element();
    watchPointer(target, look, () => 5);
    send("pointerenter", 110, 70);
    expect(look).toMatchObject({ x: 100, y: 50, set: true, over: true, pressedAt: null });
    send("pointermove", 60, 40);
    expect([look.x, look.y]).toEqual([50, 20]);
    send("pointerleave", 0, 0);
    // Where it was last stays, for the gaze that does not have to come from far, but it is not over the picture.
    expect([look.x, look.y, look.set, look.over]).toEqual([50, 20, true, false]);
  });

  it("tells when and where it pressed, from the clock that it is given", () => {
    const look = blank();
    const { target, send } = element(0, 0);
    let now = 1234;
    watchPointer(target, look, () => now);
    send("pointerdown", 30, 40);
    expect([look.pressedAt, look.pressX, look.pressY, look.over]).toEqual([1234, 30, 40, true]);
    now = 2000;
    send("pointerdown", 5, 6);
    expect([look.pressedAt, look.pressX, look.pressY]).toEqual([2000, 5, 6]);
    send("pointercancel", 0, 0);
    expect(look.over).toBe(false);
  });

  it("is let go of", () => {
    const look = blank();
    const { target, send } = element();
    const stop = watchPointer(target, look);
    stop();
    send("pointermove", 50, 50);
    send("pointerdown", 50, 50);
    expect(look).toEqual(blank());
  });

  it("is watched on one element at a time, and again on another", () => {
    const state = stateOf(new Motions());
    const first = element(0, 0);
    const second = element(100, 100);
    state.watch(first.target);
    state.watch(first.target);
    first.send("pointermove", 10, 10);
    expect([state.look.x, state.look.y]).toEqual([10, 10]);
    state.watch(second.target);
    first.send("pointermove", 77, 77);
    second.send("pointermove", 130, 150);
    expect([state.look.x, state.look.y]).toEqual([30, 50]);
    state.unwatch();
    second.send("pointermove", 500, 500);
    expect([state.look.x, state.look.y]).toEqual([30, 50]);
    state.watch(undefined);
    state.watch(null);
  });
});

describe("the state of a conveyor", () => {
  it("is that of its springs, and is another for another picture", () => {
    const one = new Motions();
    expect(stateOf(one)).toBe(stateOf(one));
    expect(stateOf(new Motions())).not.toBe(stateOf(one));
  });

  it("has springs that begin at 0, as the desktop's do, and go to where they are told", () => {
    const motions = new Motions();
    const state = stateOf(motions);
    expect(ease(motions, state, "cv.test", 1, SPRINGS.defaultSpatial, 0)).toBe(0);
    const later = ease(motions, state, "cv.test", 1, SPRINGS.defaultSpatial, 100);
    expect(later).toBeGreaterThan(0);
    expect(later).toBeLessThan(1.3);
    expect(ease(motions, state, "cv.test", 1, SPRINGS.defaultSpatial, 20_000)).toBeCloseTo(1, 6);
    expect(ease(motions, state, "cv.test", 1, SPRINGS.defaultSpatial, 20_100)).toBe(1);
  });

  it("begins its springs anew for another parcel", () => {
    const motions = new Motions();
    const state = stateOf(motions);
    ease(motions, state, "cv.test", 1, SPRINGS.fastSpatial, 0);
    expect(ease(motions, state, "cv.test", 1, SPRINGS.fastSpatial, 20_000)).toBeCloseTo(1, 6);
    state.forget();
    expect(ease(motions, state, "cv.test", 1, SPRINGS.fastSpatial, 20_100)).toBe(0);
  });

  it("puts a spring at rest where it is told, to go on from there", () => {
    const motions = new Motions();
    const state = stateOf(motions);
    put(motions, state, "cv.test", 5, 0);
    expect(ease(motions, state, "cv.test", 5, SPRINGS.defaultSpatial, 10)).toBe(5);
    expect(motions.moving()).toBe(false);
    expect(ease(motions, state, "cv.test", 6, SPRINGS.defaultSpatial, 20)).toBeGreaterThanOrEqual(5);
    expect(motions.moving()).toBe(true);
  });

  it("is at its target at once with less motion", () => {
    const motions = new Motions(() => true);
    const state = stateOf(motions);
    expect(ease(motions, state, "cv.test", 3, SPRINGS.defaultSpatial, 0)).toBe(3);
    expect(ease(motions, state, "cv.test", 4, SPRINGS.defaultSpatial, 10)).toBe(4);
    expect(motions.moving()).toBe(false);
  });
});
