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

// The numbers that the orbit is drawn with are the desktop's (mygo/ui/picture/orbit_golden_test.go has this table, number for number):
// the tables, the functions of the places and the times, the springs, the story of the bead and the cast of a pipeline are computed here
// from the same inputs as there, so that the two draw the same picture and cannot part. The desktop has float32 where this has float64,
// which agree to a ten thousandth of a pixel.

import { describe, expect, it } from "vitest";
import { position } from "./motion";
import {
  ACROSS,
  arc,
  beadSway,
  BLOOM_FALL,
  BLOOM_LEN,
  bloomAt,
  BURST_LEN,
  CLOUDS,
  CROSS,
  DEPTHS,
  dust,
  DUST_RINGS,
  ECHO_SLOTS,
  ellipse,
  FLARE_LEN,
  flareAt,
  FOLLOW,
  GATHER,
  HOME,
  isDark,
  KICK,
  LOCK,
  MOON_SPRING,
  MOONS,
  NEAR,
  POP,
  POP_TIME,
  PORT,
  pull,
  REACH,
  RING_BEADS,
  SEAT,
  SHAKE_LEN,
  SHOCK,
  SHOCK_PACE,
  SHOCK_TIME,
  SKY_RINGS,
  skyStars,
  spot,
  spreadAt,
  SWING,
  swell,
} from "./orbit-sky";
import { LUNGE_LEN, LUNGE_REACH, lunge } from "./orbit-view";
import { castOf, moonTarget, OrbitStory, SPEED, wrap } from "./orbit-story";
import { ORBITING, RING_BEAD_COUNT } from "./orbit-ring";
import { PIECES } from "./orbit-seat";
import { shownParcel, type Parcel, type Pipeline } from "./scene";
import type { Spring } from "./spring";

/** The numbers of the desktop, as it prints them (VFOX_PLUS_ORBIT_GOLDEN=print). */
const WANT: Record<string, number[]> = {
  "stars.count": [46],
  "stars.depths": [24, 14, 8],
  "stars.tones": [20, 14, 12],
  "stars.sums": [25.01308847, 25.91271395, 105.1909937, 157.2476352, 30, 38],
  "stars[0]": [0.2357351249, 0.1183907609, 1.779184752, 3.620453271, 0, 2],
  "stars[1]": [0.3400637857, 0.7575666495, 1.974083287, 6.147670986, 0, 1],
  "stars[24]": [0.7565430654, 0.191424157, 2.461255902, 5.879131959, 1, 1],
  "stars[37]": [0.5728399712, 0.1271620262, 2.479753251, 4.239730781, 1, 2],
  "stars[38]": [0.2093227878, 0.4867027742, 3.097704149, 4.757648105, 2, 1],
  "stars[45]": [0.09181723697, 0.7514033746, 3.012715744, 4.454668393, 2, 0],
  "dust[0].sums": [44, 135.0417962, 76.9267784, 123.1500004, 44],
  "dust[0].first": [0.01067117278, 1.708952034, 0.3288010466, 2],
  "dust[0].last": [6.097510953, 1.573026355, 0.1157992965, 1],
  "dust[1].sums": [30, 90.96525002, 48.39134333, 106.0221053, 23],
  "dust[1].first": [-0.01409468538, 1.640613791, 2.13719348, 0],
  "dust[1].last": [6.074268249, 1.338514728, 5.311397304, 1],
  "dust[2].sums": [46, 141.4064416, 75.10614878, 155.2631595, 44],
  "dust[2].first": [0.03882506033, 1.137867315, 5.83824217, 2],
  "dust[2].last": [6.156564042, 1.192067068, 6.167448115, 2],
  "table.depths": [24, 1.5, 0.6, 0.42, 3, 1.2, 0.55, 14, 2.1, 0.7, 0.58, 7, 2.6, 0.45, 8, 3, 1, 0.85, 14, 4.2, 0.35],
  "table.dustRings": [1.32, 0.28, 44, 0.05, -0.1, 2.45, 0.52, 30, 0.035, 0.07, 0.78, 0.15, 46, 0.03, -0.05],
  "table.clouds": [0.07, 0.2, 78, 0.3, 0.21, 0.4, 1, 0, 0.19, -0.34, 66, 0.24, 0.17, 2.1, 0, 0, 0.31, 0.38, 58, 0.2, 0.25, 4, 2, 0, 0.69, -0.36, 60, 0.2, 0.23, 1.3, 2, 0, 0.81, 0.32, 70, 0.26, 0.19, 5.2, 0, 0, 0.93, -0.22, 80, 0.3, 0.15, 3.3, 1, 0, 0.03, -0.05, 96, 0.13, 0.12, 0.9, 0, 1, 0.5, -0.46, 110, 0.07, 0.1, 3.9, 2, 1, 0.97, 0.12, 96, 0.13, 0.13, 2.7, 1, 1],
  "table.skyRings": [0.42, 1.75, 0.2, 0.05, 56, 0.62, 2.15, 0.19, -0.04, 80, 0.82, 2.55, 0.18, 0.03, 104],
  "table.moons": [0, 0.9, 12, 0.55, 0.34, 0.5, 0, 0, 1, -2.55, 14, 0.42, 0.4, 2.2, 1, 1, 2, 2.5, 11, 0.33, 0.3, 4.1, 2, 2],
  "table.kick": [9, -11, 8],
  "table.echoSlots": [1, 0.35, 1, 2.85, 1, -0.6],
  "table.ringBeads": [-3.05, 8, 1.15, 5, 0.2, 0, -1.95, 12, 1.55, 4, 1.4, 1, -1.45, 7, 1.9, 5, 2.6, 2, -0.95, 14, 1.3, 4.5, 3.1, 0, -0.35, 8.5, 1.7, 5.5, 4.4, 1, 0.2, 11, 1.25, 4, 5.3, 2, 1.3, 7, 1.8, 5, 0.9, 1, 1.75, 13, 1.35, 4, 2, 0, 2.35, 8, 1.6, 5, 3.6, 2, 2.8, 10, 1.45, 4.5, 4.9, 1],
  "table.pieces": [0.2, 0.95, 5.5, 3, 0.55, 0.62, 4, -4, 0.95, 0.85, 3.2, 5, 1.35, 0.5, 4.6, -3, 1.8, 0.92, 3.6, 4, 2.2, 0.7, 5, -5, 2.55, 0.97, 3.4, 3, 2.9, 0.55, 4.2, -4, 3.3, 0.9, 5.2, 5, 3.65, 0.66, 3.8, -3, 4, 0.99, 4.4, 4, 4.3, 0.52, 3.2, -5, 4.65, 0.88, 5.4, 3, 5, 0.72, 3.6, -4, 5.35, 0.94, 4.8, 5, 5.7, 0.58, 4, -3, 6.05, 0.82, 3.4, 4, 0.05, 0.4, 3, -5],
  "table.places": [-2.35, 0.7915926536, 0.06, 0.55, 0.3, 0.55, 0.5, 1.1, 0.6, 0.42, 0.3, 1.1, 96, 4],
  "table.times": [0.9, 0.6, 0.7, 0.26],
  "spring[0]": [0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054],
  "spring[1]": [0.8, 380, 0.28017744, 0.6598310577, 1.013122652, 1.000003464],
  "spring[2]": [0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054],
  "spring[3]": [0.6, 800, 0.5273674995, 1.011090735, 0.9923850498, 0.9999997163],
  "spring[4]": [0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054],
  "spring[5]": [0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054],
  "spring[6]": [0.8, 380, 0.28017744, 0.6598310577, 1.013122652, 1.000003464],
  "spring[7]": [0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054],
  "spring[8]": [0.8, 380, 0.28017744, 0.6598310577, 1.013122652, 1.000003464],
  "sway": [4.900332889, 0.5463406597, 0.01623506257, 2.130906868, 0.3972720932, -0.0201728628, -3.423900303, 1.606047721, 0.01245356534, -0, -0, 0, -1.181937995, -1.635547104, 0.02218512203],
  "spot": [124.106987, 73.16088104, 268.3881531, 231.0435791, 253.2999268, 162.6760101, 243.9350433, 64.82406616],
  "swell": [0.5, 0.9919929734, 0.02818890385, 0.3444403225, 0.0001941916901],
  "dark": [1, 0, 1, 1, 0, 1],
  "pull": [2.790443182, 1.11617732, 0.3295269907, 0, 0, 0, 0, 0],
  "ellipse": [509.351532, 189.0644684, 0.2955202067, 193.0740814, 100.4782257, -0.9092974268, 319.2195435, 179.9900818, 0.9999996829, 197.0668488, 73.8718338, -0.9516020739],
  "arc": [93.7440033, 220.8560028, 100, 200, 127.2160034, 148.1840057, 183.2160034, 104.1839981, 240, 90, 284.8959961, 89.5039978, 78.2559967, 201.1439972, 100, 200, 156.7839966, 185.8159943, 212.7839966, 141.8159943, 240, 90, 251.1040039, 46.49599838],
  "wrap": [-0.7168146928, 3.141592654, -3, 0, 3, 3.141592654, -2.783185307, -2.566370614],
  "moonTarget": [0.3000000119, -0.174999997, 0, -0.349999994, 0.01999999955],
  "lunge": [0, 0, 0.21, 0.42, -0.004658108584, -3.465228709e-05, 1.449682308e-10],
  "times": [0, 0, 0, 0, 0, 0, 0, 0, 0, 0.9084218056, 0.2261540673, 0.4640157838, 0.9969808363, 0.02325564763, 0.8754557954, 0.687505559, 0.001958571092, 1.002656253, 0.008777074281, 0, 1.005734813, 0, 0, 0.9998209324, 0, 0, 1.000002086],
  "story.use": [0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0.08799999952, 1.100000024, 0, 1, 0, 0, 1, 0.5279999971, 1.100000024, 0, 1, 0, 0, 1, 1.038400173, 1.100000024, 0, 1, 0.0226765275, 0.0226765275, 0.9588580728, 1.009311914, -4.261130333, 1, 1, 0.08026862144, 0.08026862144, 0.8610348105, 0.9149736166, -7.192234516, 1, 1, 0.807950139, 0.807950139, 0.04558181018, 0.05267164856, -2.031782389, 1, 1, 1.006032467, 1.006032467, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 1, 0, 1, 1, 0, 0, 0, 1, 0],
  "story.unuse": [1, 1, 1, 0, 0, 0, 0, 1, 1, 1, 0.08799999952, 1.100000024, 0, 1, 1, 1, 1, 0.5279999971, 1.100000024, 0, 1, 1, 1, 1, 1.038400173, 1.100000024, 0, 1, 0.9773234725, 0.9773234725, 0.9588580728, 1.009311914, -4.261130333, 1, 1, 0.9197313786, 0.9197313786, 0.8610348105, 0.9149736166, -7.192234516, 1, 1, 0.1920499057, 0.1920499057, 0.04558181018, 0.05267164856, -2.031782389, 1, 1, -0.006032586563, -0.006032586563, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0],
  "story.failed": [0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0.08799999952, 1.100000024, 0, 1, 0, 0, 1, 0.5279999971, 1.100000024, 0, 1, 0, 0, 1, 1.038400173, 1.100000024, 0, 1, 0, 0, 0.9588580728, 1.009311914, -4.261130333, 1, 1, 0, 0, 0.8610348105, 0.9149736166, -7.192234516, 1, 1, 0, 0, 0.04558181018, 0.05267164856, -2.031782389, 1, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0],
  "story.cancelled": [1, 1, 1, 0, 0, 0, 0, 1, 1, 1, 0.08799999952, 1.100000024, 0, 1, 1, 1, 1, 0.5279999971, 1.100000024, 0, 1, 1, 1, 1, 1.038400173, 1.100000024, 0, 1, 1, 1, 0.9588580728, 1.009311914, -4.261130333, 1, 1, 1, 1, 0.8610348105, 0.9149736166, -7.192234516, 1, 1, 1, 1, 0.04558181018, 0.05267164856, -2.031782389, 1, 1, 1, 1, 0, 0, 0, 1, 0, 1, 1, 0, 0, 0, 1, 0, 1, 1, 0, 0, 0, 1, 0],
  "story.over": [1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0],
  "story.next": [1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0.9773234725, 0.9773234725, 0, 0, 0, 1, 1, 0.9197313786, 0.9197313786, 0, 0, 0, 1, 1, 0.1920499057, 0.1920499057, 0, 0, 0, 1, 1, -0.006032586563, -0.006032586563, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0],
  "story.waiting": [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0.04114192724, 0.0175999999, 1.100000024, 0, 1, 0, 0, 1.000023842, 0.5279999971, 1.100000024, 0, 1, 0, 0, 1, 0.545599997, 1.100000024, 0, 1, 0, 0, 1, 0.5631999969, 1.100000024, 0, 1, 0, 0, 1, 0.7215999961, 1.100000024, 0, 1, 0.0226765275, 0.0226765275, 0.9588580728, 1.026187897, -4.344022751, 1, 1, 1.006032467, 1.006032467, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 1, 0],
  "cast.nobody": [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0],
  "cast.waiting": [1, 1, 10, 0, 1, 0, 0, 0, 0, 0, 2, 0],
  "cast.running": [1, 0, 9, 0, 1, 1, 0, 0, 0, 0, 3, 4],
  "cast.unuse": [1, 0, 9, 1, 2, 1, 0, 0, 0, 1, 0, 0],
  "cast.done": [1, 0, 9, 0, 2, 0, 1, 0, 0, 1, 1, 4],
  "cast.failed": [1, 0, 8, 1, 1, 0, 0, 1, 0, 1, 0, 3],
  "cast.cancelled": [1, 0, 7, 0, 0, 0, 0, 0, 1, 0, 0, 2],
};

const flag = (on: boolean) => (on ? 1 : 0);

const parcelOf = (task: number, operation: string, scope: string, status: string): Parcel => ({
  task,
  environment: "",
  sdk: "java",
  version: "21",
  operation,
  scope: scope as Parcel["scope"],
  status: status as Parcel["status"],
});

/** The pipelines of the cases, as the tasks of the family of the use give them. */
function casts(): { name: string; pipeline: Pipeline; shown: Parcel | null }[] {
  const running = parcelOf(9, "use", "global", "running");
  const project = parcelOf(9, "unuse", "project", "running");
  const done = parcelOf(9, "use", "project", "succeeded");
  const failed = parcelOf(8, "unuse", "global", "failed");
  const cancelled = parcelOf(7, "", "", "cancelled");
  const queued = [parcelOf(10, "use", "global", "queued"), parcelOf(11, "unuse", "project", "queued"), parcelOf(12, "use", "", "queued")];
  const earlier = [failed, cancelled, parcelOf(6, "use", "global", "succeeded"), parcelOf(5, "use", "global", "succeeded")];
  return [
    { name: "nobody", pipeline: { queue: [], ended: [] }, shown: null },
    { name: "waiting", pipeline: { queue: queued, ended: [] }, shown: null },
    { name: "running", pipeline: { current: running, queue: queued, ended: earlier }, shown: running },
    { name: "unuse", pipeline: { current: project, queue: [], ended: [] }, shown: project },
    { name: "done", pipeline: { queue: queued.slice(0, 1), ended: [done, ...earlier] }, shown: done },
    { name: "failed", pipeline: { queue: [], ended: earlier }, shown: earlier[0] },
    { name: "cancelled", pipeline: { queue: [], ended: earlier.slice(1) }, shown: earlier[1] },
  ];
}

interface Trace {
  name: string;
  pipes: Pipeline[];
}

const AT = [0, 5, 30, 59, 60, 61, 70, 90, 120, 199];

/** The cases of the story: a use that runs and succeeds, an unuse that does, a use that fails, one that is cancelled, a task that is over when the picture first sees it, and another task that takes the place of one that ended. */
function traces(): Trace[] {
  const build = (name: string, parcelAt: (i: number) => Parcel): Trace => {
    const pipes: Pipeline[] = [];
    for (let i = 0; i < 200; i++) {
      const parcel = parcelAt(i);
      if (parcel.status === "running") pipes.push({ current: parcel, queue: [], ended: [] });
      else if (parcel.status === "queued") pipes.push({ queue: [parcel], ended: [] });
      else pipes.push({ queue: [], ended: [parcel] });
    }
    return { name, pipes };
  };
  const ends = (operation: string, status: string) => (i: number) => parcelOf(9, operation, "global", i >= 60 ? status : "running");
  return [
    build("use", ends("use", "succeeded")),
    build("unuse", ends("unuse", "succeeded")),
    build("failed", ends("use", "failed")),
    build("cancelled", ends("unuse", "cancelled")),
    build("over", () => parcelOf(9, "use", "project", "succeeded")),
    build("next", (i) => (i >= 60 ? parcelOf(10, "unuse", "global", "succeeded") : parcelOf(9, "use", "global", "succeeded"))),
    build("waiting", (i) => parcelOf(9, "use", "global", i >= 90 ? "succeeded" : i >= 30 ? "running" : "queued")),
  ];
}

/** What the springs of the story are at the frames of a trace that are recorded, at 16 ms a frame. */
function story(trace: Trace): number[] {
  const orbit = new OrbitStory();
  const values: number[] = [];
  trace.pipes.forEach((pipeline, i) => {
    const cast = castOf({ pipeline, parcel: shownParcel(pipeline) });
    const moving = orbit.step(i === 0 ? 0 : 0.016, cast, false, i * 0.016, 1_000_000 + i * 16);
    if (AT.includes(i)) values.push(orbit.travel.x, orbit.scope.x, orbit.gather.x, orbit.off.x, orbit.off.v, orbit.endedAt === null ? 0 : 1, flag(moving));
  });
  return values;
}

/** Every list of numbers, as the desktop computes them (orbitGoldenTable). */
function table(): Record<string, number[]> {
  const got: Record<string, number[]> = {};
  const stars = skyStars();
  got["stars.count"] = [stars.length];
  const [depths, tones, sums] = [[0, 0, 0], [0, 0, 0], [0, 0, 0, 0, 0, 0]];
  for (const star of stars) {
    depths[star.depth]++;
    tones[star.tone]++;
    [star.x, star.y, star.size, star.phase, star.depth, star.tone].forEach((value, k) => (sums[k] += value));
  }
  got["stars.depths"] = depths;
  got["stars.tones"] = tones;
  got["stars.sums"] = sums;
  for (const i of [0, 1, 24, 37, 38, 45]) {
    const star = stars[i];
    got[`stars[${i}]`] = [star.x, star.y, star.size, star.phase, star.depth, star.tone];
  }
  dust().forEach((specks, ring) => {
    const total = [0, 0, 0, 0];
    for (const speck of specks) [speck.angle, speck.size, speck.phase, speck.tone].forEach((value, k) => (total[k] += value));
    got[`dust[${ring}].sums`] = [specks.length, ...total];
    const [first, last] = [specks[0], specks[specks.length - 1]];
    got[`dust[${ring}].first`] = [first.angle, first.size, first.phase, first.tone];
    got[`dust[${ring}].last`] = [last.angle, last.size, last.phase, last.tone];
  });
  got["table.depths"] = DEPTHS.flatMap((kind) => [kind.count, kind.size, kind.spread, kind.alpha, kind.parallax, kind.drift, kind.twinkle]);
  got["table.dustRings"] = DUST_RINGS.flatMap((kind) => [kind.rx, kind.ry, kind.count, kind.sway, kind.tilt]);
  got["table.clouds"] = CLOUDS.flatMap((cloud) => [cloud.x, cloud.up, cloud.reach, cloud.alpha, cloud.rate, cloud.phase, cloud.tone, cloud.plane]);
  got["table.skyRings"] = SKY_RINGS.flatMap((ring) => [ring.share, ring.floor, ring.flat, ring.tilt, ring.beads]);
  got["table.moons"] = MOONS.flatMap((moon) => [moon.ring, moon.angle, moon.size, moon.rate, moon.reach, moon.phase, moon.shape, moon.tone]);
  got["table.kick"] = [...KICK];
  got["table.echoSlots"] = ECHO_SLOTS.flatMap((slot) => [slot.ring, slot.angle]);
  got["table.ringBeads"] = RING_BEADS.flatMap((bead) => [bead.angle, bead.size, bead.rate, bead.reach, bead.phase, bead.tone]);
  got["table.pieces"] = PIECES.flatMap((piece) => [piece.angle, piece.far, piece.size, piece.spin]);
  got["table.places"] = [PORT, SEAT, SWING, ACROSS, LOCK, BLOOM_LEN, FLARE_LEN, BURST_LEN, SHAKE_LEN, LUNGE_REACH, LUNGE_LEN, SPEED, RING_BEAD_COUNT, ORBITING];
  got["table.times"] = [SHOCK_TIME / 1000, SHOCK_PACE, POP_TIME / 1000, BLOOM_FALL];
  const springs: Spring[] = [FOLLOW, NEAR, SHOCK, POP, CROSS, REACH, GATHER, MOON_SPRING, HOME];
  springs.forEach((spring, i) => {
    got[`spring[${i}]`] = [spring.damping, spring.stiffness, ...[0.05, 0.1, 0.3, 0.8].map((t) => position(spring, t))];
  });
  got["sway"] = [[0, 1, 0], [3, 0.5, 2.7], [9, 1, 11.3], [5, 0, 4], [7, 0.8, 25]].flatMap(([i, e, ph]) => {
    const { along, across, swing } = beadSway(i, e, ph);
    return [along, across, swing];
  });
  got["spot"] = [
    [108, PORT, 0, 0, 0],
    [108, SEAT, 3, -2, 0.05],
    [54, 0.3, -4, 1.5, -0.03],
    [94, -1.2, 5, 2, 0.06],
  ].flatMap(([radius, m, along, across, swing]) => {
    const at = spot({ x: 200, y: 150 }, radius, m, along, across, swing);
    return [at.x, at.y];
  });
  got["swell"] = [0, 1, 2.5, 7, 31.4].map(swell);
  got["dark"] = [[0, 0, 0], [255, 255, 255], [120, 120, 120], [128, 128, 128], [250, 245, 235], [27, 27, 31]].map(([r, g, b]) => flag(isDark({ r, g, b, a: 1 })));
  got["pull"] = [
    [100, 100, 150, 120, 1, 0.07, 80],
    [100, 100, 400, 100, 0.5, 0.05, 120],
    [10, 20, 10, 20, 1, 0.1, 70],
    [0, 0, 5, 5, 0, 0.1, 70],
  ].flatMap(([x, y, qx, qy, w, k, sigma]) => {
    const at = pull(x, y, qx, qy, w, k, sigma);
    return [at.x, at.y];
  });
  got["ellipse"] = [
    [200, 100, 40, 0.3, 0.05, 1],
    [300, 60, 100, -2, -0.04, 1],
    [150, 30, 90, 1.57, 0.03, 1],
    [400, 80, 12, 4.4, 0, 0],
  ].flatMap(([rx, ry, , a, tilt, tilted]) => {
    const [sin, cos] = tilted === 0 ? [0, 1] : [Math.sin(tilt), Math.cos(tilt)];
    const at = ellipse({ x: 320, y: 150 }, rx, ry, a, sin, cos);
    return [at.x, at.y, at.depth];
  });
  got["arc"] = [0.32, -0.32].flatMap((bulge) =>
    [-0.1, 0, 0.3, 0.7, 1, 1.2].flatMap((t) => {
      const at = arc({ x: 100, y: 200 }, { x: 240, y: 90 }, bulge, t);
      return [at.x, at.y];
    }),
  );
  got["wrap"] = [-7, -Math.PI, -3, 0, 3, Math.PI, 3.5, 10].map(wrap);
  got["moonTarget"] = [[0.9, 1.5, 1], [-2.55, 2.4, 0.5], [2.5, 0, 0], [0.1, -3, 2], [1, 1.2, 0.2]].map(([angle, towards, weight]) => moonTarget(angle, towards, weight));
  got["lunge"] = [-0.1, 0, 0.1, 0.3, 0.4, 0.8, 1.5].map(lunge);
  got["times"] = [0, 0.2, 0.3, 0.4, 0.5, 0.6, 0.8, 1, 1.5].flatMap((t) => [bloomAt(t), flareAt(t), spreadAt(t)]);
  for (const trace of traces()) got[`story.${trace.name}`] = story(trace);
  for (const c of casts()) {
    const cast = castOf({ pipeline: c.pipeline, parcel: c.shown });
    got[`cast.${c.name}`] = [
      flag(cast.has),
      flag(cast.waiting),
      cast.parcel.task,
      flag(cast.unuse),
      cast.scope,
      flag(cast.running),
      flag(cast.done),
      flag(cast.failed),
      flag(cast.cancelled),
      flag(cast.seated),
      cast.others.length,
      cast.echoes.length,
    ];
  }
  return got;
}

describe("the numbers of the orbit", () => {
  const got = table();

  it("are the lists of the desktop's, in number and in name", () => {
    expect(Object.keys(got).sort()).toEqual(Object.keys(WANT).sort());
  });

  it.each(Object.keys(WANT))("of %s are the desktop's", (name) => {
    expect(got[name], name).toHaveLength(WANT[name].length);
    WANT[name].forEach((want, i) => {
      // The desktop has float32 for the places and the springs, where this has float64: a ten thousandth of a pixel apart at the most.
      expect(Math.abs(got[name][i] - want), `${name}[${i}] = ${got[name][i]}, want ${want}`).toBeLessThanOrEqual(2e-4 + 1e-6 * Math.abs(want));
    });
  });
});
