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

// The numbers of the rhythm, held to the values that the desktop and the phone have (mygo/ui/picture/rhythm_internal_test.go has the same
// table): what each bar, mote and spark has of its own, the answers of the springs to a blow, the steps of the end of a piece, the waves
// and the movers.

import { describe, expect, it } from "vitest";
import {
  BURST,
  MAX_HITS,
  MOTES,
  PADS,
  RATE,
  SPRING,
  WAITING_GROOVE,
  WAVES,
  barBlow,
  beatBlow,
  flashBlow,
  newRhythmBar,
  newRhythmHit,
  newRhythmMote,
  padBlow,
  rhythmAim,
  rhythmBaton,
  rhythmBump,
  rhythmCap,
  rhythmFlicker,
  rhythmFold,
  rhythmHash,
  rhythmLamp,
  rhythmLevel,
  rhythmOut,
  rhythmPad,
  rhythmPose,
  rhythmPump,
  rhythmRise,
  rhythmShiver,
  rhythmSpark,
  rhythmSparks,
  rhythmStep,
  rhythmUnit,
  rhythmWave,
  turns,
  type RhythmHit,
} from "./rhythm-motion";
import { SPRINGS, step, type Spring } from "./spring";

/** Says that `got` is `want`, within `tolerance` of it (and of its size, for the large): the desktop computes in 32 bits, the page in 64. */
const near = (got: number, want: number, tolerance = 1e-4) => expect(Math.abs(got - want), `${got} is not ${want}`).toBeLessThanOrEqual(tolerance * Math.max(1, Math.abs(want)));

describe("the hash of the stage", () => {
  it("is the same on every client: integer arithmetic, with the numbers that the desktop has", () => {
    for (const [a, b, want] of [
      [0, 0, 3006001144],
      [1, 0, 2284793157],
      [0, 1, 2657694426],
      [7, 0x0707, 758014906],
      [3, 0xba5, 1354761323],
      [0xffffffff, 0xffffffff, 3321448075],
      [123456789, 987654321, 1354314542],
      [9, 17, 2077074499],
    ]) {
      expect(rhythmHash(a, b), `rhythmHash(${a}, ${b})`).toBe(want);
    }
    const h = rhythmHash(5, 0xba5);
    for (const [k, want] of [
      [1, 0.834976],
      [2, 0.219894],
      [3, 0.112457],
      [4, 0.077362],
    ]) {
      near(rhythmUnit(h, k), want, 1e-5);
    }
  });

  it("makes numbers from 0 up to 1, and units that do not repeat themselves", () => {
    const seen = new Set<number>();
    for (let i = 0; i < 500; i++) {
      for (let k = 1; k <= 8; k++) {
        const u = rhythmUnit(rhythmHash(i, 0xba5), k);
        expect(u).toBeGreaterThanOrEqual(0);
        expect(u).toBeLessThan(1);
        seen.add(u);
      }
    }
    expect(seen.size).toBeGreaterThan(3500);
  });
});

describe("the numbers of the stage", () => {
  it("are those of the desktop", () => {
    for (const [dx, w, want] of [
      [0, 10, 1],
      [10, 10, 0.367879],
      [25, 40, 0.676634],
      [-25, 40, 0.676634],
      [64, 64, 0.367879],
    ]) {
      near(rhythmBump(dx, w), want);
    }
    for (const [u, want] of [
      [0, 0],
      [0.25, 0.578125],
      [0.5, 0.875],
      [1, 1],
      [1.5, 1],
    ]) {
      near(rhythmOut(u), want);
    }
    // What each spring of the stage answers to a blow, and where each moves a value that is set from 0 to 1.
    const blows = [
      ["pad", padBlow, [0.47443, 0.35353, 0.00103]],
      ["bar", barBlow, [0.39246, 0.7608, -0.00768]],
      ["beat", beatBlow, [0.2975, 0.95141, -0.01064]],
      ["flash", flashBlow, [0.57943, 0.45443, 0.00038]],
    ] as const;
    for (const [name, blow, want] of blows) {
      [0.01, 0.1, 0.4].forEach((at, i) => near(blow.at(at), want[i], 1e-4));
      expect(name).toBeTruthy();
    }
    const steps: [string, Spring, number[]][] = [
      ["sink", SPRING.sink, [0.28018, 0.89123, 1.00267, 1]],
      ["settle", SPRING.settle, [0.17064, 0.71268, 1.01409, 0.99999]],
      ["hit", SPRING.hit, [0.52737, 1.09064, 1.00074, 1]],
      ["lamp", SPRING.lamp, [0.8128, 0.99901, 1, 1]],
      ["tone", SPRING.tone, [0.59399, 0.98265, 1, 1]],
      ["afterglow", SPRING.afterglow, [0.41306, 0.92467, 0.99985, 1]],
    ];
    for (const [, spring, want] of steps) [0.05, 0.15, 0.4, 1].forEach((at, i) => near(rhythmStep(spring, at), want[i]));
    const bar = newRhythmBar(10, 106);
    const own: Record<string, [number, number]> = {
      u: [bar.u, 0.09524],
      arch: [bar.arch, 0.28687],
      run: [bar.run, 0.07915],
      amp: [bar.amp, 0.27592],
      calm: [bar.calm, 0.09548],
      stuck: [bar.stuck, 0.04368],
      paused: [bar.paused, 0.11721],
      a: [bar.a, 1.93211],
      b: [bar.b, 2.67366],
      offA: [bar.offA, 0.18713],
      offB: [bar.offB, 0.03966],
      offGap: [bar.offGap, 0.45929],
      delay: [bar.delay, 0.28675],
    };
    for (const [name, [got, want]] of Object.entries(own)) near(got, want, 1e-4), expect(name).toBeTruthy();
    expect(bar.jam).toBe(false);
    for (const i of [0, 2, 8, 17, 19, 26, 37, 42, 43, 45, 46, 47, 53, 57, 63, 72, 80, 82, 84, 98, 104]) expect(newRhythmBar(i, 106).jam, `bar ${i} of 106`).toBe(true);
    near(WAITING_GROOVE, 0.4);
    near(bar.wave(3.7), 0.6874);
    near(bar.live(3.7, 0.8), 0.23088);
    near(bar.gap(3.7, 0.8), 6.3313);
    near(bar.live(12.25, 1), 0.09907);
    near(bar.gap(12.25, 1), 7.14202);
    near(rhythmLevel(0xa0, 3.7, 0.8), 0.49538);
    near(rhythmLevel(0xa1, 1.25, 1), 0.56145);
    near(rhythmLevel(0xa1, 1.25, 0), 0.23576);
    near(rhythmCap(0xa0, 3.7, 0.8), 1.66859);
    near(rhythmCap(0xa1, 1.25, 1), 2.42186);
    for (const [phase, energy, pad, want] of [
      [0.1, 1, 0, 0.62476],
      [0.1, 1, 1, 0],
      [0.1, 1, 2, 0],
      [0.1, 1, 3, 0],
      [0.5, 0.5, 0, 0],
      [0.5, 0.5, 1, 0.33455],
      [0.5, 0.5, 2, 0],
      [0.5, 0.5, 3, 0.33455],
      [1.7, 1, 0, 0.8419],
      [1.7, 1, 2, 0.8419],
      [3.3, 0.8, 1, 0.26949],
      [3.3, 0.8, 3, 0.26949],
    ]) {
      near(rhythmPad(phase, energy, pad), want);
    }
    near(rhythmAim(3, 9, 5.5, 0.7), -0.19141);
    near(rhythmAim(0, 9, 2.2, 1), -0.04012);
    near(rhythmAim(7, 9, 2.2, 0), 0.12);
    near(rhythmLamp(3, 5.5, 0.7), 0.95352);
    for (const [at, seed, want] of [
      [0, 0x51c, 1],
      [0.05, 0x51c, 1],
      [0.1, 0x51c, 0.3],
      [0.2, 0x51c, 0.3],
      [0.33, 0x51c, 0.3],
      [0.5, 0x51c, 0.3],
      [0.7, 0x51c, 0.3],
      [0.89, 0x51c, 1],
      [0.9, 0x51c, 1],
      [1.4, 0x51c, 1],
      [0, 0x51f, 0.3],
      [0.33, 0x51f, 1],
      [0.7, 0x51f, 1],
    ]) {
      near(rhythmFlicker(at, seed), want);
    }
    near(rhythmFold(4.4, 0.6, 2, 1), 0.59957);
    near(rhythmFold(0.7, 1, 0, 0), 0.97858);
    const mote = newRhythmMote(5, 4.5, 0.7, 226, 112, 40, 212);
    for (const [name, got, want] of [
      ["x", mote.x, 324.91089],
      ["y", mote.y, 133.86371],
      ["size", mote.size, 2.18022],
      ["dx", mote.dx, -4.75318],
      ["dy", mote.dy, 4.20168],
      ["twinkle", mote.twinkle, 0.45678],
    ] as const) {
      near(got, want, 1e-4), expect(name).toBeTruthy();
    }
    const pose = rhythmPose(2.2, 0.9, 0.3, 0.2);
    near(pose.turn, -0.03888);
    near(pose.grow, 1.03574);
    near(pose.bob, -1.79645);
    near(rhythmBaton(3.1, 0.8), 0.67722);
    near(rhythmBaton(0.4, 1), 0.82364);
    near(rhythmBaton(0.4, 0), 0.55);
    near(rhythmPump(3.1, 0.8), 0.43674);
    near(rhythmShiver(3.13, 0.8, 1), 0.70639);
    const spark = rhythmSpark(0xdeadbeef, 3, 0.7, 0.31);
    expect(spark).not.toBeNull();
    near(spark!.dx, 38.37691);
    near(spark!.dy, -1.59979);
    near(spark!.size, 4.21777);
    near(spark!.fade, 0.44491);
    expect(rhythmSpark(0xdeadbeef, 3, 0.7, 0.9)).toBeNull();
    expect(rhythmSparks(0.7)).toBe(11);
    for (const [t, rise, fade] of [
      [0.5, 0.65972, 1],
      [0.05, 0.0816, 0.34722],
      [1.1, 0.99306, 0.18519],
    ]) {
      const got = rhythmRise(t, 1.2);
      near(got.rise, rise);
      near(got.fade, fade);
    }
    near(turns(0.125), 0.707107);
    near(turns(3.7), -0.95106);
    const hit = newRhythmHit(2, 0.1, 0.8, 5, true);
    near(hit.dip, 0.28282);
    near(hit.bar, 0.60864);
    near(hit.beat, 0.76112);
    near(hit.flash, 0.36355);
  });
});

describe("the steps of the end of a piece", () => {
  const springs: Record<string, Spring> = { sink: SPRING.sink, settle: SPRING.settle, hit: SPRING.hit, lamp: SPRING.lamp, tone: SPRING.tone, afterglow: SPRING.afterglow };

  it("are where the spring of the design system puts a value that is set from 0 to 1, at any moment", () => {
    for (const [name, spring] of Object.entries(springs)) {
      for (const at of [0.01, 0.03, 0.08, 0.15, 0.3, 0.5, 0.8, 1.2, 2]) {
        const [x] = step(spring, -1, 0, at);
        near(rhythmStep(spring, at), 1 + x, 2e-4);
        expect(name).toBeTruthy();
      }
      expect(rhythmStep(spring, 0)).toBe(0);
      expect(rhythmStep(spring, -1)).toBe(0);
      // Whatever the end moves is within a hundredth of where it goes 1.1 s after it was set, so that the longest delay of the finale (0.94 s)
      // leaves it over within the tail.
      expect(Math.abs(rhythmStep(spring, 1.1) - 1), name).toBeLessThanOrEqual(0.01);
    }
  });

  it("are the springs of the design system: the bars sink on the default spatial one and the lights go out on a quick spring of effects", () => {
    expect(SPRING.sink).toBe(SPRINGS.defaultSpatial);
    expect(SPRING.settle).toBe(SPRINGS.slowSpatial);
    expect(SPRING.hit).toBe(SPRINGS.fastSpatial);
    expect(SPRING.lamp).toBe(SPRINGS.fastEffects);
    expect(SPRING.tone).toBe(SPRINGS.defaultEffects);
    expect(SPRING.afterglow).toBe(SPRINGS.slowEffects);
  });
});

describe("the blows of the stage", () => {
  const parts = [
    { name: "pad", spring: SPRINGS.fastSpatial, blow: padBlow, bounces: true },
    { name: "bar", spring: SPRINGS.defaultSpatial, blow: barBlow, bounces: true },
    { name: "beat", spring: SPRINGS.slowSpatial, blow: beatBlow, bounces: true },
    { name: "flash", spring: SPRINGS.slowEffects, blow: flashBlow, bounces: false },
  ];

  it.each(parts)("of the $name is the answer of its spring, which peaks at 1 and is over within a hit", ({ spring, blow, bounces }) => {
    const position = (at: number) => 1 + step(spring, -1, 0, at)[0];
    const impulse = (at: number) => (position(at + 1e-5) - position(at - 1e-5)) / 2e-5;
    let [peak, peakAt] = [0, 0];
    for (let at = 0.0005; at < 1; at += 0.0005) {
      const v = impulse(at);
      if (v > peak) [peak, peakAt] = [v, at];
    }
    for (const at of [0.01, 0.03, 0.05, 0.1, 0.2, 0.3, 0.45]) expect(Math.abs(impulse(at) / peak - blow.at(at))).toBeLessThan(2e-3);
    expect(blow.at(0)).toBe(0);
    expect(blow.at(-1)).toBe(0);
    near(blow.at(peakAt), 1, 5e-3);
    let lowest = 0;
    for (let at = 0; at < 1; at += 0.005) lowest = Math.min(lowest, blow.at(at));
    if (bounces) expect(lowest).toBeLessThan(-0.005);
    else expect(lowest).toBeGreaterThanOrEqual(-1e-4);
    expect(Math.abs(blow.at(BURST / 1000))).toBeLessThan(0.02);
  });

  it("are one for each part, which answer a blow differently", () => {
    for (const [i, a] of parts.entries()) {
      for (const b of parts.slice(i + 1)) expect(a.blow.differs(b.blow), `${a.name} and ${b.name}`).toBe(true);
    }
  });

  it("make a hit that each part answers by its own spring, scaled by how hard it fell", () => {
    const hit = newRhythmHit(3, 0.07, 0.5, 9, true);
    expect([hit.pad, hit.seed, hit.sparks, hit.since, hit.strength]).toEqual([3, 9, true, 0.07, 0.5]);
    expect(hit.dip).toBe(0.5 * padBlow.at(0.07));
    expect(hit.bar).toBe(0.5 * barBlow.at(0.07));
    expect(hit.beat).toBe(0.5 * beatBlow.at(0.07));
    expect(hit.flash).toBe(0.5 * flashBlow.at(0.07));
    expect(newRhythmHit(0, 0.07, 0, 0, false).dip).toBe(0);
  });
});

describe("a wave", () => {
  const pads = (after: number, origin: number): number[] =>
    rhythmWave([], after, 0, origin, { step: 70, strength: 0.5, seed: 1 }, false)
      .map((hit) => hit.pad)
      .sort();

  it("goes out from its pad, a pad feeling it a step for each pad that it is away, and lasts for as long as a hit does", () => {
    expect(pads(-1, 2)).toEqual([]);
    expect(pads(0, 2)).toEqual([2]);
    expect(pads(75, 2)).toEqual([1, 2, 3]);
    expect(pads(145, 2)).toEqual([0, 1, 2, 3]);
    expect(pads(300, 2)).toEqual([0, 1, 2, 3]);
    expect(pads(75, 0)).toEqual([0, 1]);
    expect(pads(215, 0)).toEqual([0, 1, 2, 3]);
    expect(pads(BURST + 70, 2)).toEqual([0]);
    expect(pads(BURST + 280, 2)).toEqual([]);
    expect(rhythmWave([], 100, null, 2, WAVES.press, true)).toEqual([]);
  });

  it("has each hit stand since it reached its pad, and throw sparks where it is asked to", () => {
    const hits = rhythmWave([], 100, 0, 2, { step: 70, strength: 0.5, seed: 1 }, true);
    for (const hit of hits) {
      near(hit.since, (100 - Math.abs(hit.pad - 2) * 70) / 1000, 1e-9);
      expect(hit.sparks).toBe(true);
    }
  });

  it("is told from the others by its seed, and holds to the cap of the hits of a frame", () => {
    const seed = (n: number) => rhythmWave([], 0, 0, 0, { step: 70, strength: 1, seed: n }, true)[0].seed;
    expect(seed(1)).not.toBe(seed(2));
    const full = Array.from({ length: MAX_HITS }, () => newRhythmHit(0, 0, 1, 0, false) as RhythmHit);
    expect(rhythmWave(full, 0, 0, 0, WAVES.press, true)).toHaveLength(MAX_HITS);
  });

  it("is the one that the desktop has: how far apart and how hard", () => {
    expect(WAVES.entrance).toEqual({ step: 70, strength: 0.55, seed: 0xe17a });
    expect(WAVES.hover).toEqual({ step: 55, strength: 0.4, seed: 0x0fe2 });
    expect(WAVES.press).toEqual({ step: 38, strength: 0.9, seed: 0x9e55 });
    expect(WAVES.success).toEqual({ step: 80, strength: 0.8, seed: 0xd0ae });
    expect(BURST).toBe(700);
    expect(PADS).toBe(4);
  });
});

describe("what moves by itself on the stage", () => {
  const phases = [0, 0.37, 1.9, 6.2, 17.77, 90.1];
  const movers: [string, (phase: number, energy: number) => number][] = [
    ["the baton", rhythmBaton],
    ["the sway of the conductor", (p, e) => rhythmPose(p, e, 0, 0).turn],
    ["the swell of the conductor", (p, e) => rhythmPose(p, e, 0, 0).grow],
    ["the bob of the conductor", (p, e) => rhythmPose(p, e, 0, 0).bob],
    ["the pump of the woofers", rhythmPump],
    ["the shiver of the tweeters", (p, e) => rhythmShiver(p, e, 0)],
    ["a lamp", (p, e) => rhythmLamp(2, p, e)],
    ["the aim of a beam", (p, e) => rhythmAim(2, 9, p, e)],
    ["a fold of a curtain", (p, e) => rhythmFold(p, e, 2, 0)],
    ["a ladder", (p, e) => rhythmLevel(0xa0, p, e)],
    ["the cap of a ladder", (p, e) => rhythmCap(0xa0, p, e)],
    ["a mote", (p, e) => newRhythmMote(3, p, e, 0, 100, 0, 100).dx],
    ["a bar", (p, e) => newRhythmBar(40, 106).live(p, e)],
    ["the cap of a bar", (p, e) => newRhythmBar(40, 106).gap(p, e)],
  ];

  it("has at least ten kinds of movers", () => expect(movers.length).toBeGreaterThanOrEqual(10));

  it.each(movers)("lies still at rest, whatever the phase was, and moves while it is awake: %s", (_, move) => {
    // (Adding 0 makes a negative zero a zero.)
    for (const phase of phases) expect(move(phase, 0) + 0).toBe(move(0, 0) + 0);
    const live = phases.map((phase) => move(phase, 1));
    expect(Math.max(...live) - Math.min(...live)).toBeGreaterThan(1e-3);
  });

  it("lights the pads in a pattern: one or two of them at each step, and none at rest", () => {
    for (let k = 0; k < 16; k++) {
      const phase = (k + 0.2) / RATE.pad;
      let lit = 0;
      for (let pad = 0; pad < PADS; pad++) {
        expect(rhythmPad(phase, 0, pad)).toBe(0);
        if (rhythmPad(phase, 1, pad) > 0) lit++;
      }
      expect(lit, `step ${k}`).toBeGreaterThanOrEqual(1);
      expect(lit, `step ${k}`).toBeLessThanOrEqual(2);
    }
  });

  it("fans the beams out at rest, the same on every client, symmetric about the middle", () => {
    for (let i = 0; i < 9; i++) near(rhythmAim(i, 9, 3.3, 0) + rhythmAim(8 - i, 9, 3.3, 0), 0, 1e-9);
  });

  it("holds the baton at the right of the conductor, which it never crosses", () => {
    for (const phase of phases) for (const energy of [0, 0.5, 1]) expect(rhythmBaton(phase, energy)).toBeGreaterThan(-0.05), expect(rhythmBaton(phase, energy)).toBeLessThan(1.15);
  });

  it("has no two rates alike but the baton and the sway of the conductor that holds it, so that the parts do not sway as a whole", () => {
    expect(RATE.baton).toBe(RATE.sway);
    const rates = Object.entries(RATE).filter(([name]) => !["driftRange", "sweepRange", "baton"].includes(name));
    expect(new Set(rates.map(([, rate]) => rate)).size).toBe(rates.length);
  });
});

describe("the bars", () => {
  const n = 106;

  it("lie at rest in a calm arch, dance as far as the picture is awake, and each has a height and a rate of its own", () => {
    let jam = 0;
    let [early, late, earlyN, lateN] = [0, 0, 0, 0];
    const heights = new Set<number>();
    for (let i = 0; i < n; i++) {
      const bar = newRhythmBar(i, n);
      for (const phase of [0, 1.7, 9.3, 40.25]) {
        expect(bar.live(phase, 0)).toBe(bar.run);
        expect(bar.gap(phase, 0)).toBe(3);
        const live = bar.live(phase, 1);
        expect(live).toBeGreaterThanOrEqual(bar.run - 1e-9);
        expect(live).toBeLessThanOrEqual(bar.run + bar.amp + 1e-9);
        expect(bar.gap(phase, 1)).toBeGreaterThanOrEqual(3);
        expect(bar.gap(phase, 1)).toBeLessThanOrEqual(8 + 1e-9);
      }
      expect(bar.run + bar.amp).toBeLessThanOrEqual(1.05);
      expect(bar.calm).toBeGreaterThanOrEqual(0.03);
      expect(bar.calm).toBeLessThanOrEqual(0.18);
      expect(bar.paused).toBeGreaterThanOrEqual(0.09);
      expect(bar.paused).toBeLessThanOrEqual(0.17);
      if (bar.jam) {
        jam++;
        expect(bar.stuck).toBeGreaterThanOrEqual(0.3);
      } else {
        expect(bar.stuck).toBeLessThanOrEqual(0.08);
      }
      expect(bar.delay).toBeGreaterThanOrEqual(0.16 - 1e-9);
      expect(bar.delay).toBeLessThanOrEqual(0.78 + 1e-9);
      if (bar.u < 1 / 3) [early, earlyN] = [early + bar.delay, earlyN + 1];
      else if (bar.u > 2 / 3) [late, lateN] = [late + bar.delay, lateN + 1];
      heights.add(bar.run);
    }
    expect(jam).toBeGreaterThanOrEqual(n / 8);
    expect(jam).toBeLessThanOrEqual(n / 2);
    // The sink sweeps from the left to the right.
    expect(late / lateN).toBeGreaterThan(early / earlyN + 0.15);
    expect(heights.size).toBeGreaterThan(n * 0.9);
    // The middle bars arch over the stage, and dance the more.
    expect(newRhythmBar(n / 2, n).arch).toBeGreaterThan(0.95);
    expect(newRhythmBar(0, n).arch).toBeLessThan(0.05);
    expect(newRhythmBar(n / 2, n).amp).toBeGreaterThan(newRhythmBar(0, n).amp);
  });
});

describe("the conductor", () => {
  it("leans toward what it is told to, swells as the beat lands, and is neither turned nor grown at rest", () => {
    const left = rhythmPose(0, 0, -1, 0).turn;
    const right = rhythmPose(0, 0, 1, 0).turn;
    expect(left).toBeLessThan(0);
    expect(right).toBeGreaterThan(0);
    near(left + right, 0, 1e-9);
    expect(rhythmPose(3.3, 0, 0, 0)).toEqual({ turn: 0, grow: 1, bob: -0 });
    expect(rhythmPose(3.3, 0, 0, 1).grow).toBeGreaterThanOrEqual(1.09);
    const awake = rhythmPose(3.3, 1, 0, 0);
    expect(awake.grow).toBeGreaterThanOrEqual(1);
    expect(awake.grow).toBeLessThanOrEqual(1.05);
    expect(awake.bob).toBeLessThanOrEqual(0);
    expect(awake.bob).toBeGreaterThanOrEqual(-2.001);
  });
});

describe("the motes", () => {
  it("drift around the place that each stands in, by as much as the picture is awake, and stand there at rest, inside the stage", () => {
    const [left, wide, head, high] = [60, 900, 40, 212];
    const xs = new Set<number>();
    for (let i = 0; i < MOTES; i++) {
      const rest = newRhythmMote(i, 12.3, 0, left, wide, head, high);
      expect([rest.dx + 0, rest.dy + 0]).toEqual([0, 0]);
      expect(rest.x).toBeGreaterThanOrEqual(left);
      expect(rest.x).toBeLessThanOrEqual(left + wide);
      expect(rest.y).toBeGreaterThanOrEqual(head);
      expect(rest.y).toBeLessThanOrEqual(head + high);
      expect(rest.size).toBeGreaterThanOrEqual(2);
      expect(rest.size).toBeLessThanOrEqual(3.6);
      xs.add(rest.x);
      const moved = newRhythmMote(i, 12.3, 1, left, wide, head, high);
      expect([moved.x, moved.y]).toEqual([rest.x, rest.y]);
      expect(Math.abs(moved.dx)).toBeLessThanOrEqual(9 + 1e-9);
      expect(Math.abs(moved.dy)).toBeLessThanOrEqual(7 + 1e-9);
    }
    expect(xs.size).toBe(MOTES);
  });
});

describe("a light that fails", () => {
  it("goes on and off by chance, ever more of the time on, and burns steadily from 0.9 s on", () => {
    let [early, late] = [0, 0];
    for (let seed = 0; seed < 60; seed++) {
      for (let k = 0; k < 12; k++) {
        const at = k / 14;
        const got = rhythmFlicker(at, 0x51c + seed);
        expect([1, 0.3]).toContain(got);
        if (at < 0.4) early += got;
        else late += got;
      }
      for (const at of [0.9, 1, 2.5, 3600]) expect(rhythmFlicker(at, 0x51c + seed)).toBe(1);
    }
    expect(early / (60 * 6)).toBeLessThan(late / (60 * 6));
    expect(rhythmFlicker(-1, 1)).toBe(1);
  });
});

describe("the sparks", () => {
  it("fly up and to the side and fall back, are gone within their life, and are their own", () => {
    const seed = 0xc0ffee;
    for (let j = 0; j < rhythmSparks(1); j++) {
      let [rose, fell, last] = [false, false, 0];
      for (let t = 0; t < 1; t += 0.01) {
        const spark = rhythmSpark(seed, j, 1, t);
        if (!spark) {
          expect(t, `spark ${j} is over`).toBeGreaterThanOrEqual(0.5);
          break;
        }
        if (t === 0) expect([spark.dx + 0, spark.dy + 0, spark.fade]).toEqual([0, 0, 1]);
        expect(spark.size).toBeGreaterThan(0);
        expect(spark.size).toBeLessThanOrEqual(6);
        expect(spark.fade).toBeGreaterThanOrEqual(0);
        expect(spark.fade).toBeLessThanOrEqual(1);
        rose = rose || spark.dy < last - 1e-6;
        fell = fell || spark.dy > last + 1e-6;
        if (spark.dy > last + 1e-6) expect(rose, `spark ${j} falls before it rises`).toBe(true);
        last = spark.dy;
      }
      expect([rose, fell], `spark ${j}`).toEqual([true, true]);
    }
    expect(rhythmSpark(seed, 0, 1, -0.1)).toBeNull();
    expect(rhythmSparks(1)).toBeGreaterThan(rhythmSparks(0.2));
    expect(rhythmSparks(0)).toBeGreaterThanOrEqual(7);
    expect(rhythmSpark(1, 0, 1, 0.2)).not.toEqual(rhythmSpark(2, 0, 1, 0.2));
    // The harder it falls, the faster the sparks go.
    expect(Math.abs(rhythmSpark(seed, 1, 1, 0.2)!.dx)).toBeGreaterThan(Math.abs(rhythmSpark(seed, 1, 0, 0.2)!.dx));
  });
});
