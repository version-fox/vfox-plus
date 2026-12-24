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

// The numbers that the conveyor moves by are the same as the desktop's (mygo/ui/picture/conveyor_golden_test.go has the same tables):
// a test holds each side to them, so that the two cannot part.

import { describe, expect, it } from "vitest";
import { smooth } from "./activity-model";
import {
  blink,
  DETAILS,
  detail,
  entry,
  entryImpulse,
  Gears,
  hash01,
  hump,
  impulse,
  ramp,
  roomFlicker,
  roomJolt,
  roomPulse,
  roomSwell,
  setDetailsOff,
  springStep,
  stampLift,
  swing,
} from "./conveyor-motion";
import { SPRINGS, type Spring } from "./spring";

const near = (got: number[], want: number[]) => {
  expect(got).toHaveLength(want.length);
  got.forEach((value, i) => expect(Math.abs(value - want[i]), `${i}: ${value} against ${want[i]}`).toBeLessThan(2e-6));
};

const springs: Spring[] = [
  { stiffness: 600, damping: 0.6 },
  { stiffness: 380, damping: 1 },
  { stiffness: 1400, damping: 0.9 },
];

describe("the movements of the conveyor", () => {
  it("answer a blow as the desktop's do", () => {
    const times = [0, 0.02, 0.05, 0.1, 0.2, 0.4, 0.8, 1.6];
    near(times.map((t) => impulse(springs[0], t)), [0, 0.713368, 0.997903, 0.533314, -0.092995, 0.007011, 0.000001, 0]);
    near(times.map((t) => impulse(springs[1], t)), [0, 0.717624, 0.999674, 0.754381, 0.214795, 0.008707, 0.000007, 0]);
    near(times.map((t) => impulse(springs[2], t)), [0, 0.951277, 0.787014, 0.200351, -0.000831, 0.000002, 0, 0]);
  });

  it("have the same pulses, ramps, blinks, beats and numbers of their own", () => {
    const us = [0, 0.2, 0.35, 0.5, 0.65, 0.8, 1];
    near(us.map((u) => hump(u, 0.2, 0.8)), [0, 0, 0.471397, 1, 0.471397, 0, 0]);
    near(us.map((u) => ramp(u, 0.1, 0.9)), [0, 0.042969, 0.231934, 0.5, 0.768066, 0.957031, 1]);
    near([0, 0.05, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.8].map(blink), [0, 0.627691, 0.320944, 0.627691, 0, 0.285878, 1, 0.285878, 0]);
    near([swing(0.3, 0.55, 0), swing(1.7, 1.1, 0.25), swing(12.5, 0.07, 0.4)], [0.860742, 0.684547, 0.987688]);
    near(
      [hash01(0, 11), hash01(1, 11), hash01(7, 12), hash01(15, 71), hash01(100, 73), hash01(3, 61)],
      [0.167596, 0.428522, 0.661107, 0.979395, 0.857635, 0.35175],
    );
    near([0, 0.25, 0.5, 0.75, 1].map(smooth), [0, 0.15625, 0.5, 0.84375, 1]);
  });

  it("lift the stamp as the desktop's does: slowly up, fast down, and a bounce", () => {
    near([0, 0.15, 0.3, 0.34, 0.38, 0.42, 0.5, 0.7, 0.99].map((u) => stampLift(u, springs[0])), [0, 0.31, 0.62, 0.465, 0, 0.169419, 0.032254, 0.001392, 0.000012]);
    for (let u = 0; u <= 1; u += 0.01) {
      const lift = stampLift(u, springs[0]);
      expect(lift).toBeGreaterThanOrEqual(-0.04 - 1e-9);
      expect(lift).toBeLessThanOrEqual(0.62 + 1e-9);
    }
  });

  it("step a spring to its place, and light and shake the room, as the desktop's do", () => {
    const times = [0, 0.02, 0.05, 0.1, 0.2, 0.4, 0.8, 1.6];
    near(times.map((t) => springStep(springs[0], t)), [0, 0.097676, 0.434107, 0.927563, 1.065529, 0.997858, 1.000008, 1]);
    near(times.map((t) => springStep(springs[1], t)), [0, 0.058857, 0.254927, 0.580114, 0.900713, 0.996386, 0.999997, 1]);
    near(times.map((t) => springStep(springs[2], t)), [0, 0.179593, 0.593597, 0.931017, 1.001475, 0.999998, 1, 1]);
    const ts = [-0.1, 0, 0.04, 0.1, 0.2, 0.4, 0.7, 1.2, 1.59, 1.6, 2];
    near(ts.map((t) => roomPulse(springs[0], springs[1], 0.12, t)), [0, 0, 0.312445, 0.927563, 0.603646, 0.025378, 0.000114, 0, 0, 0, 0]);
    near(ts.map(roomSwell), [0, 0, 0.387553, 1.011091, 0.684444, 0.009293, -0.001542, -0.000003, 0, 0, 0]);
    near([0, 0.04, 0.08, 0.16, 0.3, 0.4, 0.5, 0.68, 0.9, 1.5].map(roomFlicker), [0, 0.387553, 0.837954, 0.129619, 0, 0.761905, 0, 0.670363, 0.00001, 0]);
    near(
      [-0.1, 0, 0.03, 0.08, 0.2, 0.5, 1.1, 1.2, 1.5].flatMap(roomJolt),
      [0, 0, 0, 0, 0.812682, -0.13264, -0.624394, 0.227331, -0.055125, 0.0378, -0.025829, -0.027523, -0.001869, -0.000983, 0, 0, 0, 0],
    );
    const ages = [0, 0.1, 0.3, 0.6, 1.0, 1.29, 1.3, 5];
    near(ages.map((age) => entry(SPRINGS.fastSpatial, age, 0.18)), [0, 0, 1.078342, 1.000847, 0.999999, 1, 1, 1]);
    near(ages.map((age) => entryImpulse(SPRINGS.defaultSpatial, age, 0.2)), [0, 0, 0.760797, -0.007676, 0.000001, 0, 0, 0]);
  });

  it("end where they began: what a blow starts is gone when it is done", () => {
    for (const spring of [...springs, { stiffness: 800, damping: 0.6 }, { stiffness: 380, damping: 0.8 }]) {
      expect(impulse(spring, 0)).toBe(0);
      expect(impulse(spring, -1)).toBe(0);
      let peak = 0;
      for (let i = 1; i <= 400; i++) peak = Math.max(peak, Math.abs(impulse(spring, i * 0.005)));
      expect(peak).toBeGreaterThan(0.98);
      expect(peak).toBeLessThan(1.02);
      expect(Math.abs(impulse(spring, 6))).toBeLessThan(1e-3);
    }
  });

  it("give each small mover a number of its own that is the same in every call", () => {
    const seen = new Set<number>();
    for (let i = 0; i < 64; i++) {
      const v = hash01(i, 11);
      expect(v).toBeGreaterThanOrEqual(0);
      expect(v).toBeLessThan(1);
      expect(hash01(i, 11)).toBe(v);
      expect(seen.has(v)).toBe(false);
      seen.add(v);
    }
    expect(hash01(5, 11)).not.toBe(hash01(5, 12));
  });
});

describe("the gears of the conveyor", () => {
  const run = (energy: (i: number) => number, steps: number) => {
    const gears = new Gears();
    const at: number[] = [];
    for (let i = 0; i <= steps; i++) at.push(gears.turn(1_000_000 + i * 16, energy(i), false));
    return at;
  };

  it("turn as the gears of the desktop do", () => {
    const at = run((i) => (i < 60 ? 1 : i < 160 ? Math.exp(-(i - 60) * 0.08) : 0), 200);
    near([10, 59, 80, 100, 130, 159, 160, 200].map((i) => at[i]), [0.88, 5.192, 6.761093, 7.931944, 8, 8, 8, 8]);
  });

  it("never turn back, and come to a whole tooth whatever the energy was", () => {
    let seed = 7;
    const random = () => ((seed = (Math.imul(seed, 1103515245) + 12345) & 0x7fffffff) / 2147483648);
    for (let trial = 0; trial < 200; trial++) {
      const gears = new Gears();
      let now = 0;
      let last = 0;
      let energy = random();
      for (let i = 0; i < 100 + Math.floor(random() * 300); i++) {
        now += 8 + Math.floor(random() * 40);
        energy = Math.min(Math.max(energy + (random() - 0.5) * 0.4, 0), 1);
        const drive = gears.turn(now, energy, false);
        expect(drive).toBeGreaterThanOrEqual(last - 1e-9);
        last = drive;
      }
      for (let i = 0; i < 400; i++) {
        now += 16;
        energy = i > 300 ? 0 : energy * 0.97;
        const drive = gears.turn(now, energy, false);
        expect(drive).toBeGreaterThanOrEqual(last - 1e-9);
        last = drive;
      }
      expect(last).toBe(Math.round(last));
    }
  });

  it("are at a tooth at once where nothing moves", () => {
    const gears = new Gears();
    gears.drive = 3.4;
    expect(gears.turn(0, 0, true)).toBe(3);
  });
});

describe("the details of the conveyor", () => {
  it("are many, and each can be left out alone", () => {
    expect(DETAILS.length).toBeGreaterThanOrEqual(10);
    expect(new Set(DETAILS).size).toBe(DETAILS.length);
    for (const name of DETAILS) expect(detail(name)).toBe(true);
    setDetailsOff((name) => name !== "lamps");
    try {
      expect(DETAILS.filter((name) => detail(name))).toEqual(["lamps"]);
    } finally {
      setDetailsOff(null);
    }
    expect(DETAILS.every((name) => detail(name))).toBe(true);
  });
});
