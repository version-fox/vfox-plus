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

// The morphs that the page makes as it draws, between two outlines of the unit square: the bodies of the helper of the conveyor, a
// cookie that turns into a sun as it cheers and into a circle as it droops (mygo/ui/picture/conveyor_mascot.go: mateBodies, and
// conveyor_parcel.go: morphed). The signs of the stations morph too, but between ends that morphs.ts carries, made by the Go
// generator from the polygons of mygo/ui/shapes; the page has the outlines of these two only, as the curves of the avatars, so it
// does here what shapes.Morph does with the polygons: it measures the two outlines, matches their corners, cuts both into the same
// number of curves, so that every curve of one has a partner on the other, and blends the control points of the partners.
//
// The polygons of the Go library know where their corners are; an outline of the page does not, so the corners are those of a star:
// the places where its distance from its middle is greatest (a tip) or least (a notch). An outline whose distance hardly varies, such
// as a circle, has none, and starts where the other one does, as seen from the middle of each.

import type { Point } from "./camera";
import { circle } from "./conveyor-world";
import type { Resources } from "./paint";
import { SHAPE, type Cubic } from "./shapes";

/** How near two lengths of an outline are before they are one, and how near two progress values (mygo/ui/shapes/geometry.go). */
const DISTANCE_EPSILON = 1e-5;
const ANGLE_EPSILON = 1e-6;

/** A curve is measured on this many segments: exact enough to match two outlines, and the measure is the same on both. */
const MEASURE_SEGMENTS = 3;

/** How many points of an outline are looked at for its corners and for where it begins, and how far from a point its tip is a tip. */
const SAMPLES = 720;
const NEIGHBOURS = 6;

/** The least that the distance of an outline from its middle has to vary, in units of the picture, for it to have corners. */
const CORNER_RELIEF = 0.02;

/** A progress value, from 0 to 1, with the wrap-around of a loop: -0.25 is 0.75. */
const positiveModulo = (x: number): number => (((x % 1) + 1) % 1);

function pointOnCurve(c: Cubic, t: number): [number, number] {
  const u = 1 - t;
  return [
    c[0] * (u * u * u) + c[2] * (3 * t * u * u) + c[4] * (3 * t * t * u) + c[6] * (t * t * t),
    c[1] * (u * u * u) + c[3] * (3 * t * u * u) + c[5] * (3 * t * t * u) + c[7] * (t * t * t),
  ];
}

/** The two curves that the curve `c` is cut into at `t`, which draw what it draws. */
function split(c: Cubic, t: number): [Cubic, Cubic] {
  const u = 1 - t;
  const [x, y] = pointOnCurve(c, t);
  return [
    [c[0], c[1], c[0] * u + c[2] * t, c[1] * u + c[3] * t, c[0] * (u * u) + c[2] * (2 * u * t) + c[4] * (t * t), c[1] * (u * u) + c[3] * (2 * u * t) + c[5] * (t * t), x, y],
    [x, y, c[2] * (u * u) + c[4] * (2 * u * t) + c[6] * (t * t), c[3] * (u * u) + c[5] * (2 * u * t) + c[7] * (t * t), c[4] * u + c[6] * t, c[5] * u + c[7] * t, c[6], c[7]],
  ];
}

/**
 * Walks the curve until the length `threshold` is reached and says where it is, as a parameter of the curve, and how far it walked:
 * the whole length, for a threshold that the curve does not reach.
 */
function closestProgressTo(c: Cubic, threshold: number): [number, number] {
  // The first step of the desktop's walk is of no length, and divides by it for a threshold of none.
  if (threshold <= 0) return [0, 0];
  let total = 0;
  let remainder = threshold;
  let [px, py] = [c[0], c[1]];
  for (let i = 1; i <= MEASURE_SEGMENTS; i++) {
    const progress = i / MEASURE_SEGMENTS;
    const [x, y] = pointOnCurve(c, progress);
    const segment = Math.hypot(x - px, y - py);
    if (segment >= remainder) return [progress - (1 - remainder / segment) / MEASURE_SEGMENTS, threshold];
    remainder -= segment;
    total += segment;
    [px, py] = [x, y];
  }
  return [1, total];
}

const measureCubic = (c: Cubic): number => closestProgressTo(c, Infinity)[1];

/** A curve of an outline, with the stretch of the outline (from 0 to 1) that it covers. */
interface MeasuredCubic {
  cubic: Cubic;
  start: number;
  end: number;
  size: number;
}

const measuredCubic = (cubic: Cubic, start: number, end: number): MeasuredCubic => ({ cubic, start, end, size: measureCubic(cubic) });

/** Cuts the curve where the outline has reached `progress`. */
function cutAtProgress(c: MeasuredCubic, progress: number): [MeasuredCubic, MeasuredCubic] {
  const bounded = Math.min(Math.max(progress, c.start), c.end);
  const span = c.end - c.start;
  const relative = span > 0 ? (bounded - c.start) / span : 0;
  const [first, second] = split(c.cubic, closestProgressTo(c.cubic, relative * c.size)[0]);
  return [measuredCubic(first, c.start, bounded), measuredCubic(second, bounded, c.end)];
}

/** The curves of an outline that are `cubics`, measured: the curves without length are left out, and the last one ends at 1. */
function measuredOutline(cubics: readonly Cubic[], progress: readonly number[]): MeasuredCubic[] {
  const list: MeasuredCubic[] = [];
  let start = 0;
  cubics.forEach((cubic, i) => {
    if (progress[i + 1] - progress[i] > DISTANCE_EPSILON) {
      list.push(measuredCubic(cubic, start, progress[i + 1]));
      start = progress[i + 1];
    }
  });
  if (list.length) list[list.length - 1].end = 1;
  return list;
}

/** Measures an outline: each curve takes the share of its length. */
function measure(cubics: readonly Cubic[]): MeasuredCubic[] {
  const progress = [0];
  let total = 0;
  for (const c of cubics) {
    total += measureCubic(c);
    progress.push(total);
  }
  return measuredOutline(cubics, total > 0 ? progress.map((p) => p / total) : progress.map(() => 0));
}

/** Makes the outline start at `cut` (from 0 to 1), where it goes on. */
function cutAndShift(list: readonly MeasuredCubic[], cut: number): MeasuredCubic[] {
  if (cut < DISTANCE_EPSILON) return [...list];
  let target = 0;
  for (let i = 0; i < list.length; i++) {
    if (cut >= list[i].start && cut <= list[i].end) {
      target = i;
      break;
    }
  }
  const [before, after] = cutAtProgress(list[target], cut);
  const cubics: Cubic[] = [after.cubic];
  for (let i = 1; i < list.length; i++) cubics.push(list[(i + target) % list.length].cubic);
  cubics.push(before.cubic);
  const progress: number[] = [0];
  for (let i = 1; i <= list.length; i++) progress.push(positiveModulo(list[(target + i - 1) % list.length].end - cut));
  progress.push(1);
  return measuredOutline(cubics, progress);
}

/** Where progress values of one outline are on the other, and back. */
interface Mapper {
  forward(x: number): number;
  back(x: number): number;
}

/** Whether `p` lies on the stretch of the outline from `from` to `to`, which may wrap around. */
const progressInRange = (p: number, from: number, to: number): boolean => (to >= from ? p >= from && p <= to : p >= from || p <= to);

/** How far apart two progress values are on the loop. */
function progressDistance(a: number, b: number): number {
  const diff = Math.abs(a - b);
  return Math.min(diff, 1 - diff);
}

/** `x` from the progress values `xs` to `ys`, linearly in between; where no stretch holds it, as it is. */
function linearMap(xs: readonly number[], ys: readonly number[], x: number): number {
  const n = xs.length;
  let start = -1;
  for (let i = 0; i < n; i++) {
    if (progressInRange(x, xs[i], xs[(i + 1) % n])) {
      start = i;
      break;
    }
  }
  if (start === -1) return x;
  const end = (start + 1) % n;
  const sizeX = positiveModulo(xs[end] - xs[start]);
  const sizeY = positiveModulo(ys[end] - ys[start]);
  const position = sizeX >= 0.001 ? positiveModulo(x - xs[start]) / sizeX : 0.5;
  return positiveModulo(ys[start] + sizeY * position);
}

/** A corner of an outline: where it is on it, from 0 to 1, where it is, and whether it is a tip. */
interface Corner {
  progress: number;
  at: Point;
  convex: boolean;
}

/** An outline looked at: its points at equal steps of its length, its middle and its corners. */
interface Looked {
  list: MeasuredCubic[];
  points: Point[];
  middle: Point;
  corners: Corner[];
}

/** The point of the outline at `progress`. */
function pointAt(list: readonly MeasuredCubic[], progress: number): Point {
  const m = list.find((c) => progress <= c.end) ?? list[list.length - 1];
  const span = m.end - m.start;
  const [x, y] = pointOnCurve(m.cubic, span > 0 ? closestProgressTo(m.cubic, ((progress - m.start) / span) * m.size)[0] : 0);
  return { x, y };
}

function look(list: MeasuredCubic[]): Looked {
  const points = Array.from({ length: SAMPLES }, (_, i) => pointAt(list, i / SAMPLES));
  const middle = { x: points.reduce((sum, q) => sum + q.x, 0) / SAMPLES, y: points.reduce((sum, q) => sum + q.y, 0) / SAMPLES };
  const radii = points.map((q) => Math.hypot(q.x - middle.x, q.y - middle.y));
  const corners: Corner[] = [];
  // The tips are where the outline is farthest from its middle, the notches where it is nearest, within the points around them: of
  // two points that are equally far, the later is the one.
  if (Math.max(...radii) - Math.min(...radii) >= CORNER_RELIEF) {
    for (let i = 0; i < SAMPLES; i++) {
      let tip = true;
      let notch = true;
      for (let k = 1; k <= NEIGHBOURS; k++) {
        const after = radii[(i + k) % SAMPLES];
        const before = radii[(i - k + SAMPLES) % SAMPLES];
        if (!(radii[i] > after && radii[i] >= before)) tip = false;
        if (!(radii[i] < after && radii[i] <= before)) notch = false;
      }
      if (tip || notch) corners.push({ progress: i / SAMPLES, at: points[i], convex: tip });
    }
  }
  return { list, points, middle, corners };
}

/**
 * Where each corner of the first outline goes on the second: the nearest corners of the same kind first, as long as the order of the
 * corners along the outline stays the same (shapes.featureMapper). Null where the corners do not make a mapping.
 */
function cornerMapper(first: readonly Corner[], second: readonly Corner[]): Mapper | null {
  const pairs: { distance: number; i: number; j: number }[] = [];
  first.forEach((a, i) =>
    second.forEach((b, j) => {
      if (a.convex === b.convex) pairs.push({ distance: (a.at.x - b.at.x) ** 2 + (a.at.y - b.at.y) ** 2, i, j });
    }),
  );
  // The sort of an array is stable: of two pairs that are as near, the first stays first.
  pairs.sort((a, b) => a.distance - b.distance);
  let mapping: [number, number][];
  if (pairs.length < 2) {
    if (!pairs.length) return null;
    const [p1, p2] = [first[pairs[0].i].progress, second[pairs[0].j].progress];
    mapping = [[p1, p2], [(p1 + 0.5) % 1, (p2 + 0.5) % 1]];
  } else {
    mapping = [];
    const used1 = new Set<number>();
    const used2 = new Set<number>();
    for (const { i, j } of pairs) {
      if (used1.has(i) || used2.has(j)) continue;
      const [p1, p2] = [first[i].progress, second[j].progress];
      // Where the pair goes, to keep the first values ascending.
      let index = mapping.findIndex((m) => m[0] >= p1);
      if (index === -1) index = mapping.length;
      if (index < mapping.length && mapping[index][0] === p1) continue;
      const n = mapping.length;
      if (n >= 1) {
        const before = mapping[(index + n - 1) % n];
        const after = mapping[index % n];
        // Too near a pair that exists.
        if (
          progressDistance(p1, before[0]) < DISTANCE_EPSILON ||
          progressDistance(p1, after[0]) < DISTANCE_EPSILON ||
          progressDistance(p2, before[1]) < DISTANCE_EPSILON ||
          progressDistance(p2, after[1]) < DISTANCE_EPSILON
        ) {
          continue;
        }
        // The second values have to keep their order as well.
        if (n > 1 && !progressInRange(p2, before[1], after[1])) continue;
      }
      mapping.splice(index, 0, [p1, p2]);
      used1.add(i);
      used2.add(j);
    }
  }
  if (mapping.length < 2) return null;
  const source = mapping.map((m) => m[0]);
  const target = mapping.map((m) => m[1]);
  return { forward: (x) => linearMap(source, target, x), back: (x) => linearMap(target, source, x) };
}

/**
 * The mapping of two outlines that have no corners to match: the progress of one is that of the other, and the second starts where
 * the first does, as seen from the middle of each (the angle at which the first outline begins).
 */
function turnedMapper(first: Looked, second: Looked): Mapper {
  const begin = first.points[0];
  const angle = Math.atan2(begin.y - first.middle.y, begin.x - first.middle.x);
  let cut = 0;
  let nearest = Infinity;
  second.points.forEach((q, i) => {
    const diff = Math.abs(Math.atan2(q.y - second.middle.y, q.x - second.middle.x) - angle);
    const apart = Math.min(diff, 2 * Math.PI - diff);
    if (apart < nearest - 1e-9) {
      nearest = apart;
      cut = i / SAMPLES;
    }
  });
  return { forward: (x) => positiveModulo(x + cut), back: (x) => positiveModulo(x - cut) };
}

/** A curve of the first outline and its partner on the second. */
type Pair = readonly [Cubic, Cubic];

/** Cuts the outlines of two shapes into pairs of curves (shapes.matchPolygons). */
function matchOutlines(from: readonly Cubic[], to: readonly Cubic[]): Pair[] {
  const first = measure(from);
  const second = measure(to);
  // An outline that is not there is the other one, and does not morph.
  if (!first.length || !second.length) return (from.length ? from : to).map((c): Pair => [c, c]);
  const looked = [look(first), look(second)] as const;
  const mapper = cornerMapper(looked[0].corners, looked[1].corners) ?? turnedMapper(looked[0], looked[1]);
  // The second outline starts where the start of the first one is on it.
  const cut = mapper.forward(0);
  const bs1 = first;
  const bs2 = cutAndShift(second, cut);
  const result: Pair[] = [];
  let i1 = 0;
  let i2 = 0;
  let b1: MeasuredCubic | undefined = bs1[i1++];
  let b2: MeasuredCubic | undefined = bs2[i2++];
  // Each step ends a curve of one of the outlines, or of both: this many are more than it takes.
  for (let steps = 0; b1 && b2 && steps < 4 * (bs1.length + bs2.length); steps++) {
    // The progress at which each of the two current curves ends, in the space of the first outline.
    const end1 = i1 === bs1.length ? 1 : b1.end;
    const end2 = i2 === bs2.length ? 1 : mapper.back(positiveModulo(b2.end + cut));
    const low = Math.min(end1, end2);
    // The curve that goes on after `low` is cut there; the other one is whole.
    let piece1: MeasuredCubic;
    let piece2: MeasuredCubic;
    let next1: MeasuredCubic | undefined;
    let next2: MeasuredCubic | undefined;
    if (end1 > low + ANGLE_EPSILON) {
      [piece1, next1] = cutAtProgress(b1, low);
    } else {
      [piece1, next1] = [b1, bs1[i1++]];
    }
    if (end2 > low + ANGLE_EPSILON) {
      [piece2, next2] = cutAtProgress(b2, positiveModulo(mapper.forward(low) - cut));
    } else {
      [piece2, next2] = [b2, bs2[i2++]];
    }
    result.push([piece1.cubic, piece2.cubic]);
    b1 = next1;
    b2 = next2;
  }
  return result;
}

/**
 * The transition between two outlines (shapes.Morph): the outlines are measured, their corners are matched and both are cut into
 * the same number of curves, so that every curve of one has a partner on the other to blend with.
 */
export class Morph {
  private readonly match: readonly Pair[];

  constructor(start: readonly Cubic[], end: readonly Cubic[]) {
    this.match = matchOutlines(start, end);
  }

  /** The outline at `progress`, from 0 (the start) to 1 (the end); beyond them it overshoots, as springs do. */
  asCubics(progress: number): Cubic[] {
    const cubics = this.match.map(([a, b]) => a.map((v, i) => v + (b[i] - v) * progress));
    // The outline closes exactly: the last curve ends where the first one begins.
    if (cubics.length) {
      const [first, last] = [cubics[0], cubics[cubics.length - 1]];
      [last[6], last[7]] = [first[0], first[1]];
    }
    return cubics;
  }
}

/**
 * A morph whose two ends are made once, and which is drawn from them where it is at one: the same outline in frame after frame is
 * what the desktop's atlas keeps as a mask, and here it costs no new curves in each frame. Only between the ends is an outline made
 * in the frame (conveyor_parcel.go: morphed).
 */
export class Morphed {
  readonly morph: Morph;
  readonly ends: readonly [Cubic[], Cubic[]];

  constructor(from: readonly Cubic[], to: readonly Cubic[]) {
    this.morph = new Morph(from, to);
    this.ends = [this.morph.asCubics(0), this.morph.asCubics(1)];
  }

  /** The outline of the morph `t` of the way from its start to its end. */
  at(t: number): Cubic[] {
    if (!(t > 0.002)) return this.ends[0];
    if (t >= 0.998) return this.ends[1];
    return this.morph.asCubics(t);
  }
}

const bodies = new WeakMap<Resources, readonly [Morphed, Morphed]>();

/**
 * The bodies of the helper: the cookie that it stands as, and what it turns into as it cheers (a sun) and as it droops (a circle).
 * They are made at the first frame of a page, from its outlines, and kept with them.
 */
export function mateBodies(res: Resources): readonly [Morphed, Morphed] {
  let made = bodies.get(res);
  if (!made) {
    const cookie = res.outline(SHAPE.cookie9);
    made = [new Morphed(cookie, res.outline(SHAPE.sunny)), new Morphed(cookie, circle())];
    bodies.set(res, made);
  }
  return made;
}
