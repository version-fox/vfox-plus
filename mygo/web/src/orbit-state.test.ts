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

// What an orbit remembers between its frames (mygo/ui/picture/orbit_sky.go): where the pointer is and what it did, which the events of
// the canvas tell, and the springs that follow it.

import { describe, expect, it } from "vitest";
import { OrbitSky, skyOf } from "./orbit-state";

/** A sky that is stepped by hand, a frame of 16 ms at a time, in a picture of 400 by 300 whose middle is (200, 150). */
function rig() {
  const sky = new OrbitSky();
  let now = 1_000_000;
  const size = { w: 400, h: 300 };
  return {
    sky,
    now: () => now,
    frame(still: boolean, over: boolean, down: boolean) {
      now += 16;
      sky.over = over;
      sky.down = down;
      sky.begin(now, still, { x: 200, y: 150 }, size);
      return sky;
    },
  };
}

describe("the sky", () => {
  it("rests at the middle of the orbit where it knows no pointer", () => {
    const { frame } = rig();
    const sky = frame(false, false, false);
    expect([sky.fx, sky.fy, sky.near]).toEqual([200, 150, 0]);
  });

  it("has its mass follow the pointer a little late and past it, and how near it is rise and fall", () => {
    const { sky, frame } = rig();
    frame(false, false, false);
    [sky.x, sky.y, sky.set] = [350, 80, true];
    frame(false, true, false);
    expect(sky.fx).toBeGreaterThan(200);
    expect(sky.fx).toBeLessThan(350);
    expect(sky.near).toBeGreaterThan(0);
    expect(sky.near).toBeLessThan(1);
    let past = 0;
    for (let i = 0; i < 90; i++) {
      frame(false, true, false);
      past = Math.max(past, sky.fx - 350);
    }
    expect(past).toBeGreaterThan(0);
    expect(past).toBeLessThanOrEqual(0.12 * 150);
    expect(Math.abs(sky.fx - 350)).toBeLessThan(0.5);
    expect(Math.abs(sky.fy - 80)).toBeLessThan(0.5);
    expect(sky.near).toBeGreaterThan(0.99);
    for (let i = 0; i < 90; i++) frame(false, false, false);
    expect(sky.near).toBeLessThan(0.01);
  });

  it("keeps the pointer in the picture, where the events put it outside of it", () => {
    const { sky, frame } = rig();
    [sky.x, sky.y, sky.set] = [-50, 900, true];
    for (let i = 0; i < 200; i++) frame(false, true, false);
    expect(sky.fx).toBeCloseTo(0, 0);
    expect(sky.fy).toBeCloseTo(300, 0);
  });

  it("notes a press once, with where it was, and a second press anew", () => {
    const { sky, frame, now } = rig();
    [sky.x, sky.y, sky.set] = [120, 90, true];
    frame(false, true, false);
    expect(sky.pressedAt).toBeNull();
    frame(false, true, true);
    expect(sky.pressedAt).toBe(now());
    expect([sky.pressX, sky.pressY]).toEqual([120, 90]);
    const first = sky.pressedAt;
    frame(false, true, true);
    expect(sky.pressedAt).toBe(first);
    frame(false, true, false);
    frame(false, true, true);
    expect(sky.pressedAt).toBeGreaterThan(first!);
  });

  it("has its mass at the pointer at once, and nothing near, where nothing moves, and notes no press", () => {
    const { sky, frame } = rig();
    [sky.x, sky.y, sky.set] = [350, 80, true];
    frame(false, true, false);
    frame(true, true, true);
    expect([sky.near, sky.fx, sky.fy]).toEqual([0, 350, 80]);
    expect(sky.pressedAt).toBeNull();
    frame(true, true, false);
    frame(true, true, true);
    expect(sky.pressedAt).toBeNull();
  });

  it("takes the seconds of a frame, never over the fifty milliseconds that a spring is steady for", () => {
    const sky = new OrbitSky();
    sky.begin(1000, false, { x: 0, y: 0 }, { w: 10, h: 10 });
    expect(sky.dt).toBe(0);
    sky.begin(1016, false, { x: 0, y: 0 }, { w: 10, h: 10 });
    expect(sky.dt).toBeCloseTo(0.016, 6);
    sky.begin(9000, false, { x: 0, y: 0 }, { w: 10, h: 10 });
    expect(sky.dt).toBe(0.05);
  });

  it("holds a story of its own, which is the one of its task and no other", () => {
    expect(new OrbitSky().story).not.toBe(new OrbitSky().story);
  });
});

describe("the sky of a canvas", () => {
  it("is made once for a context, and another for another", () => {
    const a = {};
    const b = {};
    expect(skyOf(a)).toBe(skyOf(a));
    expect(skyOf(b)).not.toBe(skyOf(a));
  });

  it("listens to nothing where there is no canvas, as in a test", () => {
    expect(() => skyOf({})).not.toThrow();
    expect(() => skyOf({ canvas: {} })).not.toThrow();
    expect(() => skyOf({ canvas: { addEventListener: () => undefined } })).not.toThrow();
  });

  it("hears the pointer on the canvas, and where it is in the picture", () => {
    const listeners = new Map<string, (event?: unknown) => void>();
    const canvas = {
      addEventListener: (name: string, listener: (event?: unknown) => void) => listeners.set(name, listener),
      getBoundingClientRect: () => ({ left: 10, top: 20 }),
    };
    const sky = skyOf({ canvas });
    expect([sky.set, sky.over, sky.down]).toEqual([false, false, false]);
    listeners.get("pointermove")!({ clientX: 110, clientY: 70 });
    expect([sky.x, sky.y, sky.set, sky.over, sky.down]).toEqual([100, 50, true, true, false]);
    listeners.get("pointerdown")!({ clientX: 120, clientY: 80 });
    expect([sky.x, sky.y, sky.over, sky.down]).toEqual([110, 60, true, true]);
    listeners.get("pointerup")!();
    expect([sky.over, sky.down]).toEqual([true, false]);
    listeners.get("pointerdown")!({ clientX: 120, clientY: 80 });
    listeners.get("pointercancel")!();
    expect(sky.down).toBe(false);
    listeners.get("pointerenter")!({ clientX: 30, clientY: 40 });
    expect([sky.x, sky.y, sky.over]).toEqual([20, 20, true]);
    listeners.get("pointerleave")!();
    expect([sky.over, sky.down]).toEqual([false, false]);
    // Where it was stays known: the picture is at rest by then, whatever it was.
    expect([sky.x, sky.y, sky.set]).toEqual([20, 20, true]);
  });
});
