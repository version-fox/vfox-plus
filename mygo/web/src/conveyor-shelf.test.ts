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

// The tiles of the shelf rise for the pointer that comes near them, as the desktop's do (conveyor_machines.go: tileLift): each on a spring
// of its own, as far as the pointer is near it and the picture is looked at, and back where they were when it goes.

import { describe, expect, it } from "vitest";
import { stateOf } from "./conveyor-state";
import { glint, MAX_TILES, SHELF_BOARDS, shelfSlot, tileLift, TILE_RISE } from "./conveyor-shelf";
import type { Scene } from "./conveyor-scene";
import { Motions } from "./spring";

/** A scene of the numbers that the lift reads: a camera of 50 px to the unit that puts the shelf's x at 0, and a pointer. */
function scene(motions: Motions, now: number, pres: number, gaze: { x: number; y: number }): Scene {
  const cam = { scale: 50, at: (_x: number, y: number) => ({ x: 300, y: 250 - y * 50 }) };
  return { n: { pres, gaze }, cam, f: { motions, now }, st: stateOf(motions) } as unknown as Scene;
}

/** The lift of the tile 0 at height `y` after the pointer has been where it says for two seconds, in frames of 16 ms. */
function settled(pres: number, gaze: { x: number; y: number }, y = 0.71): number {
  const motions = new Motions();
  let lift = 0;
  for (let now = 0; now <= 2000; now += 16) lift = tileLift(scene(motions, now, pres, gaze), 0, 0, y);
  return lift;
}

describe("the tiles of the shelf", () => {
  // The middle of the tile at height 0.71 is at y = 250 - 35.5 on this camera.
  const middle = { x: 300, y: 250 - 0.71 * 50 };

  it("rise as far as the pointer is on them, and no further than the shelf above leaves them", () => {
    expect(settled(1, middle)).toBeCloseTo(TILE_RISE, 4);
    expect(TILE_RISE).toBe(0.09);
  });

  it("rise less for the pointer that is farther, by the reach of 1.6 units of the camera", () => {
    expect(settled(1, { x: middle.x + 40, y: middle.y })).toBeCloseTo(TILE_RISE / 2, 4);
    expect(settled(1, { x: middle.x + 80, y: middle.y })).toBe(0);
    expect(settled(1, { x: middle.x, y: middle.y - 200 })).toBe(0);
  });

  it("rise as far as the picture is looked at, and not at all where it is not", () => {
    expect(settled(0.5, middle)).toBeCloseTo(TILE_RISE / 2, 4);
    expect(settled(0, middle)).toBe(0);
  });

  it("settle back where they were when the pointer goes, each on a spring of its own", () => {
    const motions = new Motions();
    let now = 0;
    let lifts = [0, 0, 0];
    const frame = (pres: number) => {
      now += 16;
      motions.begin();
      lifts = [0, 1, 2].map((i) => tileLift(scene(motions, now, pres, middle), i, 0, 0.71));
    };
    for (let i = 0; i < 100; i++) frame(1);
    // Tiles at one height are lifted alike, and each has its own spring.
    expect(lifts[0]).toBeCloseTo(TILE_RISE, 4);
    expect(lifts[1]).toBeCloseTo(TILE_RISE, 4);
    expect(lifts[2]).toBeCloseTo(TILE_RISE, 4);
    let peak = 0;
    for (let i = 0; i < 20; i++) {
      frame(0);
      peak = Math.max(peak, lifts[0]);
    }
    expect(peak).toBeLessThanOrEqual(TILE_RISE + 1e-9);
    for (let i = 0; i < 200; i++) frame(0);
    expect(Math.abs(lifts[0])).toBeLessThan(1e-4);
    expect(motions.moving()).toBe(false);
  });
});

describe("the slots of the shelf", () => {
  // The desktop's (conveyor_machines.go: shelfSlot): the version that lands on the top board of the first bay, those before it down
  // the first bay and then down each bay that the room has room for.
  it("take the tile 0 to the top board, the next two down the first bay, and the rest down the bays after it", () => {
    expect(SHELF_BOARDS).toEqual([1.0, 0.57, 0.12]);
    expect(MAX_TILES).toBe(9);
    const slots = Array.from({ length: MAX_TILES }, (_, i) => shelfSlot(i));
    expect(slots.map((slot) => slot.bay)).toEqual([0, 0, 0, 1, 1, 1, 2, 2, 2]);
    expect(slots.map((slot) => slot.board)).toEqual([1.0, 0.57, 0.12, 1.0, 0.57, 0.12, 1.0, 0.57, 0.12]);
  });
});

describe("the glints of the badge of the version that landed", () => {
  // The badge is at the corner of its tile: a glint below it on the side of the tile would lie on the version that is written there.
  it("are on the side of the badge that is away from its tile, off the badge and each at a place of its own", () => {
    for (const size of [12, 16, 20, 26]) {
      const seen = new Set<string>();
      for (let i = 0; i < 4; i++) {
        const c = glint(i, { x: 100, y: 100 }, size);
        expect(c.x < 100 && c.y > 100, `glint ${i} of a badge of ${size} px is on its tile, at (${c.x}, ${c.y})`).toBe(false);
        expect(Math.hypot(c.x - 100, c.y - 100), `glint ${i} of a badge of ${size} px is on the badge`).toBeGreaterThanOrEqual(size * 0.6);
        seen.add(`${Math.floor(c.x / 4)},${Math.floor(c.y / 4)}`);
      }
      expect(seen.size, `the glints of a badge of ${size} px`).toBe(4);
    }
  });
});
