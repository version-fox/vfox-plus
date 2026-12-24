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

// The frame and the tools of the loom (mygo/ui/picture/loom_parts.go): the beam, the light of the lamp and of the pointer and the lint
// in it, the loose warp tied to the weights, the beater, the shuttle, the washes of a success and of a failure, the celebration, and the
// line under the picture with the spools of those that wait. Each is a function of the scene, in the order of the file of the desktop,
// with the numbers of it.

import { clamp01, elapsed } from "./activity-model";
import type { Point } from "./camera";
import { accentColor, alpha, BLACK, mix, shade, WHITE, type Color, type Palette } from "./color";
import { parcelTitle } from "./family";
import { t as translate } from "./i18n";
import {
  BEAM_HEIGHT,
  bell,
  clamp,
  CORD_LENGTH,
  DETAIL,
  fallen,
  GHOST_HEIGHT,
  has,
  hash,
  heightOf,
  L,
  LABEL_ROOM,
  loomFace,
  loomRect,
  MAX_GHOSTS,
  NO_PARCEL,
  OP_REMOVE,
  OP_UPDATE,
  PASS_RATE,
  ROW_HEIGHT,
  rowY,
  SECOND,
  shadow,
  shapeAt,
  sine,
  THREAD_PITCH,
  weightX,
  WEIGHT_SIZE,
  write,
  type LoomScene,
} from "./loom-state";
import type { Parcel } from "./scene";
import { SPRINGS } from "./spring";
import { statusLabel } from "./task-text";

/** The shapes of the weights, by their index among the shapes of the avatars, in the order that they hang. */
export const WEIGHT_SHAPES = [4, 6, 1, 5, 0, 2, 9] as const;

/** The size in pixels of the shape of a plugin that the shuttle carries (the path of the desktop's is 13 wide). */
const SDK_SIZE = 13;

/** The beam that the warp hangs from, in wood: lit from above, with its grain, the notches where the threads are tied, and the shadow that it casts on the cloth. */
export function beam(sc: LoomScene): void {
  if (!has(sc, DETAIL.wood)) return;
  const { p, ink } = sc;
  const x = sc.x0 - 10;
  const w = sc.cw + 20;
  const y = sc.beamY;
  shadow(p, loomRect(x, y, w, BEAM_HEIGHT), 6, 0, 5, 9, 0, alpha(BLACK, 0.2));
  p.fill(loomRect(x, y, w, BEAM_HEIGHT), ink.wood, 6);
  p.fill(loomRect(x + 4, y + 1.5, w - 8, 2.5), ink.woodLight, 1.25);
  p.fill(loomRect(x + 4, y + BEAM_HEIGHT - 3.5, w - 8, 2), ink.woodDark, 1);
  const grain = alpha(ink.woodDark, 0.32);
  for (let k = 0; k < 12; k++) {
    const gx = x + 12 + hash(k, 81) * (w - 80);
    p.fill(loomRect(gx, y + 4.5 + (k % 3) * 1.8, 22 + 40 * hash(k, 82), 1), grain, 0.5);
  }
  const notch = alpha(ink.woodDark, 0.7);
  for (let c = 0; c < sc.cols; c += 6) {
    p.fill(loomRect(sc.x0 + (c + 0.5) * THREAD_PITCH - 1, y + BEAM_HEIGHT - 2.5, 2, 3), notch, 1);
  }
  // The ends of the beam, turned.
  p.fill(loomRect(x - 1, y - 1, 7, BEAM_HEIGHT + 2), ink.woodDark, 3.5);
  p.fill(loomRect(x + w - 6, y - 1, 7, BEAM_HEIGHT + 2), ink.woodDark, 3.5);
}

/** Where the shaft of light is at the height `y`: where it begins and how wide it is. */
export function shaftAt(sc: LoomScene, y: number): [number, number] {
  const d = y - sc.hangY;
  const w = 40 + 0.22 * d;
  return [sc.lampX - 0.34 * d - w / 2, w];
}

/**
 * The shaft of light that falls over the cloth from the right of the beam: three layers, each narrower than the one before and a little
 * brighter, which are steps in strips of a few pixels, as the light of a window is soft at its edges.
 */
export function shaft(sc: LoomScene): void {
  sc.lampX = sc.x0 + 0.72 * sc.cw;
  if (!has(sc, DETAIL.shaft)) return;
  const { p, ink } = sc;
  const lamp = mix(ink.lamp, WHITE, 0.5);
  let level = 0.1;
  if (ink.bright) level = 0.2;
  const step = 6;
  const shares = [1, 0.7, 0.4];
  for (let y = sc.hangY; y < sc.floorY; y += step) {
    const [x, w] = shaftAt(sc, y + step / 2);
    // The light goes out as it falls.
    const fade = 1 - (0.9 * (y - sc.hangY)) / (sc.floorY - sc.hangY);
    for (let k = 0; k < 3; k++) {
      const share = shares[k];
      const mid = x + w / 2;
      p.fill(loomRect(mid - (w * share) / 2, y, w * share, step + 0.4), alpha(lamp, level * fade * (0.45 + 0.2 * k)));
    }
  }
}

/** The lint that drifts in the shaft of light: each on paths of its own, by the clock of the picture, and where the clock has stopped, still in the shaft. */
export function motes(sc: LoomScene): void {
  if (!has(sc, DETAIL.motes)) return;
  const { e, p } = sc;
  const col = sc.cs.onSurfaceVariant;
  const top = sc.hangY + 8;
  const span = sc.floorY - sc.hangY - 16;
  for (let i = 0; i < 16; i++) {
    const u = (i * 0.6180339) % 1;
    const v = (i * 0.7548777 + 0.13) % 1;
    let y = top + v * span;
    const [x0, w] = shaftAt(sc, y);
    const x = x0 + u * w + (9 * sine(sc.phase, 0.11 + 0.03 * (i % 5), i * 1.7) + 3 * sine(sc.phase, 0.37, i)) * e;
    y += 7 * sine(sc.phase, 0.09 + 0.025 * (i % 4), i * 2.3) * e;
    const a = 0.34 + e * 0.3 * (0.5 + 0.5 * sine(sc.phase, 0.23 + 0.05 * (i % 3), i * 0.9));
    const size = 1.6 + (i % 3) * 0.6;
    p.fill(loomRect(x, y, size, size), alpha(col, a * 0.55), size / 2);
  }
}

/** The sheen that crosses the cloth: a soft band of light, in five steps, that wanders over it by the clock of the picture and rests, where the clock stops, a third of the way across. */
export function sheen(sc: LoomScene): void {
  if (!has(sc, DETAIL.sheen)) return;
  const p = sc.p;
  const at = sc.x0 + sc.cw * (0.36 + 0.3 * sc.e * sine(sc.phase, 0.05, 0));
  const top = sc.hangY;
  const h = sc.fellY - sc.hangY;
  let strength = 0.035;
  if (sc.ink.bright) strength = 0.07;
  for (const band of [150, 100, 64, 36, 16]) {
    const left = Math.max(at - band / 2, sc.x0);
    const right = Math.min(at + band / 2, sc.xEnd);
    if (right > left) p.fill(loomRect(left, top, right - left, h), alpha(WHITE, strength));
  }
}

/** The ripple that a press sends across the cloth: a band of light to each side of where it was, which runs outward and fades, over the stripes and the loose warp under them. */
export function wave(sc: LoomScene): void {
  if (sc.pressAge >= 1.4 || !has(sc, DETAIL.ripple)) return;
  const age = sc.pressAge;
  const fade = Math.exp(-age * 2.4);
  const reach = 40 + age * 460;
  const top = sc.hangY;
  const h = sc.beaterY - sc.hangY;
  const bands = [36, 22, 10];
  for (const side of [-1, 1]) {
    for (let k = 0; k < 3; k++) {
      const band = bands[k];
      const x = sc.pressX + side * reach - band / 2;
      const left = Math.max(x, sc.x0);
      const right = Math.min(x + band, sc.xEnd);
      if (right > left) sc.p.fill(loomRect(left, top, right - left, h), alpha(WHITE, (0.26 * fade * (k + 1)) / 3));
    }
  }
}

/**
 * The changes of light that what a task became of brings: the cloth that a success lights, and the one that a failure darkens and
 * reddens, each on a spring of its own that rises and falls in half a second. They cover the cloth, and fainter the loose warp under it.
 */
export function washes(sc: LoomScene): void {
  const { p, cs } = sc;
  const cloth = loomRect(sc.x0 - 4, sc.hangY, sc.cw + 8, sc.beaterY + 8 - sc.hangY);
  const loose = loomRect(sc.x0 - 4, sc.beaterY + 8, sc.cw + 8, sc.floorY - sc.beaterY - 8);
  if (sc.glow > 0.01 && has(sc, DETAIL.glow)) {
    const lit = mix(cs.primaryContainer, WHITE, 0.6);
    p.fill(cloth, alpha(lit, 0.5 * sc.glow));
    p.fill(loose, alpha(lit, 0.16 * sc.glow));
    const y = rowY(sc, sc.rowsN - 1);
    p.fill(loomRect(sc.x0, y, sc.cw, ROW_HEIGHT), alpha(WHITE, 0.4 * sc.glow));
  }
  if (sc.dim > 0.01 && has(sc, DETAIL.wash)) {
    p.fill(cloth, alpha(cs.error, 0.3 * sc.dim));
    p.fill(cloth, alpha(BLACK, 0.14 * sc.dim));
    p.fill(loose, alpha(cs.error, 0.1 * sc.dim));
  }
}

/**
 * The light that the pointer carries over the loom: a glow around it, soft at its rim, which a press brightens. A blurred shadow is
 * the glow, where rings of fills would show their steps. It is the state layer of the primary colour, as Material 3 shows the hover of a
 * surface, and paler where the surface is dark: white on a light surface would be lost in it.
 */
export function light(sc: LoomScene): void {
  if (sc.presence <= 0.01 || !has(sc, DETAIL.light)) return;
  let glow = sc.cs.primary;
  let strength = 0.34;
  if (!sc.ink.bright) {
    glow = mix(sc.cs.primary, WHITE, 0.55);
    strength = 0.4;
  }
  strength *= sc.presence * (1 + 0.6 * sc.press);
  shadow(sc.p, loomRect(sc.gazeX - 1, sc.gazeY - 1, 2, 2), 1, 0, 0, 90, 46, alpha(glow, Math.min(strength, 0.6)));
}

/** How far the loose warp that hangs at `x`, in the bundle `g`, is blown aside at its lower end: by the clock, a ripple that a press sends out from where it was, and the pointer, that the threads near it lean away from. */
export function sway(sc: LoomScene, g: number, x: number): number {
  let a = 0;
  if (sc.e > 0) {
    a = (1.7 * sine(sc.phase, 0.31, g * 0.9) + 0.8 * sine(sc.phase, 0.77, g * 1.7 + 1)) * sc.e;
  }
  if (sc.presence > 0.01) {
    const d = x - sc.gazeX;
    const mid = (sc.beaterY + sc.tieY) / 2;
    a += (d < 0 ? -1 : 1) * 15 * sc.presence * bell(Math.abs(d), 100) * bell(Math.abs(mid - sc.gazeY), 150);
  }
  if (sc.pressAge < 1.8 && has(sc, DETAIL.ripple)) {
    const age = sc.pressAge;
    const d = Math.abs(x - sc.pressX);
    a += 5 * Math.exp(-age * 2.2) * Math.sin(d / 10 - age * 15) * bell(d, 260);
  }
  return a;
}

/** The warp that is not woven yet, which hangs from the beater to the weights in bundles: each thread leans as its bundle does, a little more at its lower end than at its upper, with a ripple of its own that runs along the cloth. */
export function looseWarp(sc: LoomScene): void {
  const { p, ink } = sc;
  const top = sc.beaterY + 5;
  const bottom = sc.tieY;
  const length = bottom - top;
  if (length < 6) return;
  const moves = sc.e > 0 || sc.presence > 0.01 || sc.pressAge < 1.8;
  let pieces = 1;
  if (moves && has(sc, DETAIL.sway)) pieces = 6;
  const m = sc.weights;
  const shake = sc.shake * 0.6;
  for (let g = 0; g < m; g++) {
    const c0 = Math.trunc((g * sc.cols) / m);
    const c1 = Math.trunc(((g + 1) * sc.cols) / m);
    const bundle = sway(sc, g, weightX(sc, g));
    for (let c = c0; c < c1; c += 3) {
      const x = sc.x0 + (c + 0.5) * THREAD_PITCH + shake;
      let tone = ink.warp;
      if ((c & 3) === 3) tone = ink.warpAlt;
      const amp = reach(sc, bundle, c);
      if (pieces === 1) {
        p.fill(loomRect(x - 0.6, top, 1.2, length), tone);
        continue;
      }
      for (let k = 0; k < pieces; k++) {
        const u0 = k / pieces;
        const u1 = (k + 1) / pieces;
        const um = (u0 + u1) / 2;
        p.fill(loomRect(x + amp * um * um - 0.6, top + u0 * length, 1.2, (u1 - u0) * length + 1.2), tone);
      }
    }
  }
  // The rod is over the threads that cross it.
  leaseRod(sc, top, length);
}

/** How far the lower end of the thread `c` is blown aside, in a bundle that is blown by `bundle`: as far as the bundle, with a ripple of its own that runs along the cloth. */
export function reach(sc: LoomScene, bundle: number, c: number): number {
  return bundle * 0.9 + 0.8 * sc.e * sine(sc.phase, 0.9, c * 0.11);
}

/** The rod that the threads of the loose warp cross, one in front of it and the next behind it, which keeps them in order: it stands still while the threads sway round it. */
export function leaseRod(sc: LoomScene, top: number, length: number): void {
  if (length < 40 || !has(sc, DETAIL.lease)) return;
  const { p, ink } = sc;
  const share = 0.36;
  const y = top + length * share;
  const x = sc.x0 - 5;
  const w = sc.cw + 10;
  p.fill(loomRect(x, y, w, 3.6), ink.wood, 1.8);
  p.fill(loomRect(x, y, w, 1.2), ink.woodLight, 0.6);
  p.fill(loomRect(x, y + 2.6, w, 1), ink.woodDark, 0.5);
  const m = sc.weights;
  for (let g = 0; g < m; g++) {
    const c0 = Math.trunc((g * sc.cols) / m);
    const c1 = Math.trunc(((g + 1) * sc.cols) / m);
    const bundle = sway(sc, g, weightX(sc, g));
    for (let c = c0; c < c1; c += 3) {
      if ((c & 1) === 0) continue;
      const amp = reach(sc, bundle, c);
      p.fill(loomRect(sc.x0 + (c + 0.5) * THREAD_PITCH + amp * share * share - 0.6 + sc.shake * 0.6, y - 0.8, 1.2, 5.2), ink.warpAlt);
    }
  }
}

/** The places of the tasks that wait, under the beater: faint, with the knot of the plugin at their start, where the weft will begin. */
export function hollows(sc: LoomScene): void {
  if (sc.ghosts === 0) return;
  const { p, cs, ink } = sc;
  const queue = sc.f.pipeline.queue;
  const h = clamp((sc.tieY - sc.beaterY - 18) / MAX_GHOSTS - 2, 6, GHOST_HEIGHT);
  for (let k = 0; k < sc.ghosts; k++) {
    const top = sc.beaterY + 12 + k * (h + 2);
    const box = loomRect(sc.x0 + 0.5, top, sc.cw - 1, h);
    const accent = accentOf(cs, queue[k].sdk);
    p.fill(box, alpha(mix(ink.ground, accent, 0.16), 0.94), 4);
    p.stroke(box, alpha(mix(ink.ground, accent, 0.6), 0.7), 4, 1);
    p.fill(loomRect(sc.x0 + 3, top + 2, 9, h - 4), mix(ink.ground, accent, 0.7), 3);
  }
}

/**
 * The beater across the warp under the cloth: it is struck up against the cloth each time that the shuttle has passed, on a spring of
 * its own, so that it pulls back, strikes, overshoots and settles; it is also what a press strikes. It is in steps along its length, so
 * that it tilts.
 */
export function beater(sc: LoomScene): void {
  if (!has(sc, DETAIL.beater)) return;
  const { p, ink } = sc;
  const lift = sc.beat * 3.5 + sc.press * 5;
  const tilt = (sc.beat - 0.4) * 3 + sc.press * 1.2;
  const x = sc.x0 - 8;
  const w = sc.cw + 16;
  const y = sc.beaterY - lift;
  shadow(p, loomRect(x, y, w, 6), 3, 0, 5, 9, 0, alpha(BLACK, 0.16));
  const pieces = 8;
  const step = w / pieces;
  for (let k = 0; k < pieces; k++) {
    const yk = y + tilt * ((k + 0.5) / pieces - 0.5);
    const xk = x + k * step;
    p.fill(loomRect(xk, yk, step + 0.6, 6), ink.wood);
    p.fill(loomRect(xk, yk, step + 0.6, 1.6), ink.woodLight);
    p.fill(loomRect(xk, yk + 4.6, step + 0.6, 1.4), ink.woodDark);
  }
  p.fill(loomRect(x - 2.5, y - tilt / 2, 6, 6), ink.wood, 3);
  p.fill(loomRect(x + w - 3.5, y + tilt / 2, 6, 6), ink.wood, 3);
}

/**
 * The weights that the bundles of the loose warp are tied to: a bar for each bundle, a cord and a shape of the library of Material 3 in
 * a tone of the theme, each a pendulum with a spring of its own that the pointer leans and a press throws, and the swing of the clock
 * besides. A failure lets one of them go: it drops on its cord, swinging.
 */
export function weightRow(sc: LoomScene): void {
  const { p, ink, st, cs } = sc;
  const m = sc.weights;
  const pivotY = sc.tieY + 3;
  const shake = sc.shake * 0.6;
  for (let g = 0; g < m; g++) {
    const c0 = Math.trunc((g * sc.cols) / m);
    const c1 = Math.trunc(((g + 1) * sc.cols) / m);
    const gx = sc.x0 + c0 * THREAD_PITCH + shake;
    const gw = (c1 - c0) * THREAD_PITCH;
    const bundle = sway(sc, g, weightX(sc, g)) * 0.88;
    const px = gx + gw / 2 + bundle;
    const kind = g % WEIGHT_SHAPES.length;
    const tone = g % 4;
    let weightFill = ink.weightFill[tone];
    let weightShade = ink.weightShade[tone];
    let drop = 0;
    if (g === fallen(sc) && sc.f.failed) {
      // The weight that a failure let go of is the colour of the error.
      weightFill = mix(cs.error, ink.ground, 0.08);
      weightShade = shade(cs.error, 0.28);
    }
    if (g === fallen(sc)) drop = sc.fall;
    if (has(sc, DETAIL.tie)) {
      // The tie: a bar under the threads, lit from above, with the wrap of the weight's colour round its middle.
      p.fill(loomRect(gx + 4 + bundle, sc.tieY - 1, gw - 8, 4), ink.wood, 2);
      p.fill(loomRect(gx + 7 + bundle, sc.tieY - 0.3, gw - 14, 1.2), ink.woodLight, 0.6);
      p.fill(loomRect(px - 10, sc.tieY - 2.4, 20, 7.4), weightShade, 3);
      p.fill(loomRect(px - 9, sc.tieY - 1.8, 18, 3.4), weightFill, 1.7);
    }
    // The pendulum: the lean that the pointer asks for on its spring, a swing of the clock, and the throw of a press.
    let lean = 0;
    if (sc.presence > 0.01) {
      lean = clamp((sc.gazeX - px) / 260, -1, 1) * 0.32 * sc.presence * bell(Math.abs(sc.gazeY - sc.tieY), 170);
    }
    let angle = st.ease(L.weight0 + g, lean, SPRINGS.slowSpatial);
    if (!has(sc, DETAIL.weights)) continue;
    if (sc.e > 0) {
      angle += 0.1 * sine(sc.phase, 0.38 + 0.04 * (g % 4), g * 1.3) * sc.e;
    }
    const sin = Math.sin(angle);
    const cos = Math.cos(angle);
    const length = CORD_LENGTH + WEIGHT_SIZE / 2 - 2 + drop;
    const cx = px + length * sin;
    const cy = pivotY + length * cos - sc.cheer * (0.8 + 0.2 * (g % 3));
    // The cord, in steps.
    const steps = 3;
    for (let k = 0; k < steps; k++) {
      const u = (k + 0.5) / steps;
      p.fill(loomRect(px + (cx - px) * u * 0.82 - 0.6, pivotY + (cy - pivotY) * u * 0.82 - 1.2, 1.2, 3.4 + drop / steps), ink.warp);
    }
    let fill = weightFill;
    const lit = litAt(sc, cx, cy);
    if (lit > 0.02) fill = shade(fill, -lit * 0.25);
    // The shape of the weight is turned the opposite way of its lean: the painter turns it by radians.
    shapeAt(p, WEIGHT_SHAPES[kind], cx, cy, WEIGHT_SIZE, -angle, fill);
    // Light and shade on it, which stay where the light is as it swings.
    p.fill(loomRect(cx - 7.5, cy - 7.5, 6.5, 6.5), ink.weightLight[tone], 3.25);
    p.fill(loomRect(cx + 3, cy + 4, 6, 4.5), alpha(weightShade, 0.55), 2.25);
  }
}

/** How much of the light of the pointer reaches (x, y), from 0 to 1. */
export function litAt(sc: LoomScene, x: number, y: number): number {
  if (sc.presence <= 0.01) return 0;
  return sc.presence * bell(Math.hypot(x - sc.gazeX, y - sc.gazeY), 120);
}

/** Where the shuttle is across the cloth while it weaves: kept clear of the ends by its own length. */
export function headX(sc: LoomScene): number {
  return sc.x0 + 22 + sc.pos * (sc.cw - 44) + sc.shake;
}

/**
 * The shuttle of the loom, which rests on the beater and flies to the stripe that is woven while its task runs, to cross it to and fro,
 * with the shape of its plugin in it, and flies back as it ends. The bead that a line of vfox sends runs to it along the thread.
 */
export function shuttle(sc: LoomScene): void {
  const { p, f, cs, st } = sc;
  const w = 38;
  const h = 17;
  const park: Point = { x: sc.xEnd - 30, y: sc.beaterY - sc.beat * 3.5 - sc.press * 5 - h / 2 + 1.5 };
  let at = park;
  let rock = 0;
  if (sc.fly !== 0) {
    const yc = rowY(sc, sc.rowsN - 1) + ROW_HEIGHT / 2;
    const reached: Point = { x: headX(sc), y: yc + 1.6 * sine(sc.phase, 1.4, 0) * sc.e };
    at = { x: park.x + (reached.x - park.x) * sc.fly, y: park.y + (reached.y - park.y) * sc.fly };
    rock = 0.2 * sine(sc.phase, 0.9, 0) * sc.e;
    if (f.running && sc.e > 0) {
      shed(sc, reached, yc);
      bead(sc, reached, yc);
    }
  }
  const box = loomRect(at.x - w / 2, at.y - h / 2, w, h);
  shadow(p, box, h / 2, 0, 2.5, 6, 0, alpha(BLACK, 0.24));
  p.fill(box, cs.onPrimaryContainer, h / 2);
  p.fill(loomRect(box.x + 7, box.y + 1.6, w - 14, 2), mix(cs.onPrimaryContainer, WHITE, 0.3), 1);
  let sdk = f.parcel?.sdk ?? "";
  if (f.parcel === null || sdk === "") sdk = "vfox";
  shapeAt(p, st.sdkPath(sdk), at.x, at.y + 0.4, SDK_SIZE, rock, cs.primaryContainer);
}

/** The heddle of the loom, which opens the warp ahead of the shuttle: alternate threads of it are lifted over the stripe that is woven, as far as the shuttle is from the turn of its way. */
export function shed(sc: LoomScene, reached: Point, yc: number): void {
  if (!has(sc, DETAIL.shed) || sc.rows[sc.rowsN - 1].op === OP_REMOVE) return;
  const p = sc.p;
  const bh = (ROW_HEIGHT - 2) * heightOf(sc, sc.rowsN - 1);
  const open = 1.7 * sc.e * (0.55 + 0.45 * sine(sc.phase, PASS_RATE / 2, 0));
  for (let c = 0; c < 9; c++) {
    const dir = (c & 1) * 2 - 1;
    const fall = 1 - c / 9;
    const tx = reached.x + sc.dir * (24 + c * THREAD_PITCH) + dir * open * fall;
    if (tx < sc.x0 || tx > sc.xEnd) continue;
    p.fill(loomRect(tx - 0.9, yc - bh / 2, 1.8, bh), alpha(WHITE, 0.5), 0.9);
  }
}

/** The bead that a line of vfox sends along the thread from the edge of the cloth to the shuttle: it says that vfox said something, and never what. */
export function bead(sc: LoomScene, reached: Point, yc: number): void {
  if (sc.pulse < 0.01 || !has(sc, DETAIL.pulse)) return;
  const { p, cs } = sc;
  const from = sc.x0 - 3;
  const at = from + (reached.x - from) * (1 - sc.pulse);
  const y = yc - ROW_HEIGHT / 2 - 3;
  p.fill(loomRect(from, y - 0.6, reached.x - from, 1.2), alpha(cs.onPrimaryContainer, 0.5 * sc.pulse), 0.6);
  p.fill(loomRect(at - 6, y - 6, 12, 12), alpha(mix(cs.primaryContainer, WHITE, 0.4), 0.4 * sc.pulse), 6);
  p.fill(loomRect(at - 3, y - 3, 6, 6), cs.primaryContainer, 3);
}

/** The spools of the first of those that wait, in the colours of their plugins, from `x` at the height `y`: a flange at each end, the thread wound between them, turning as the picture is awake. It returns where they end. */
export function spools(sc: LoomScene, x: number, y: number): number {
  const queue = sc.f.pipeline.queue;
  const n = Math.min(queue.length, 3);
  if (n === 0 || !has(sc, DETAIL.spools)) return x;
  const { p, cs } = sc;
  const h = 18 * sc.t;
  for (let i = 0; i < n; i++) {
    const cx = x + 9 + i * 22;
    const accent = accentOf(cs, queue[i].sdk);
    const wound = mix(sc.ink.ground, accent, 0.95);
    const flange = shade(accent, 0.32);
    const lit = mix(accent, WHITE, 0.4);
    const top = y - h / 2;
    shadow(p, loomRect(cx - 8, top, 16, h), 3, 0, 1.5, 4, 0, alpha(BLACK, 0.18));
    p.fill(loomRect(cx - 5, top + 2, 10, h - 4), wound, 2);
    // The thread wound on it: turns that move along as it is awake.
    for (let k = 0; k < 4; k++) {
      const ty = top + 3.6 + (k * (h - 8)) / 4 + 0.9 * sine(sc.phase, 0.5, k * 1.3 + i) * sc.e;
      p.fill(loomRect(cx - 5, ty, 10, 1.3), lit, 0.65);
    }
    p.fill(loomRect(cx - 8, top, 16, 3.2), flange, 1.6);
    p.fill(loomRect(cx - 8, top + h - 3.2, 16, 3.2), flange, 1.6);
    // The end of the thread, that hangs from it.
    p.fill(loomRect(cx + 3.5, top + h - 1, 1.1, 4), wound, 0.55);
  }
  return x + n * 22 + 4;
}

/** What the chip of those that wait says, kept: null where none waits. */
export function chipOf(sc: LoomScene): string | null {
  const n = sc.f.pipeline.queue.length;
  if (n === 0) return null;
  const c = sc.st.chip;
  const lang = translate("statusQueued");
  if (c.text === "" || c.count !== n || c.lang !== lang) {
    c.count = n;
    c.lang = lang;
    c.text = sc.s.texts.queued(n);
  }
  return c.text;
}

/** What the line under the picture says of the task: its title and how it stands, in the words of the tasks, which are built again only where the task, its standing or the words change. */
export function footText(sc: LoomScene): string {
  const { f, st } = sc;
  const parcel = f.parcel ?? NO_PARCEL;
  const operation = parcel.operation ?? "";
  const word = statusLabel(parcel.status);
  const foot = st.foot;
  if (foot.ok && foot.task === parcel.task && foot.operation === operation && foot.sdk === parcel.sdk && foot.status === parcel.status && foot.word === word) {
    return foot.text;
  }
  let text = word;
  const title = parcelTitle(parcel);
  if (title !== "") {
    text = title;
    if (word !== "") text += " · " + word;
  }
  foot.task = parcel.task;
  foot.operation = operation;
  foot.sdk = parcel.sdk;
  foot.status = parcel.status;
  foot.word = word;
  foot.text = text;
  foot.ok = true;
  return text;
}

/** What is under the picture: the spools of those that wait at its left, the task in its middle and, at its right, the chip that says how many wait. */
export function footer(sc: LoomScene): void {
  const { f, r, t, cs, p, st } = sc;
  const y = r.y + r.h - ((LABEL_ROOM + 20) * t) / 2 + 1;
  const end = r.x + r.w - 12;
  const spoolsEnd = spools(sc, r.x + 12, y);
  let right = end;
  const text = chipOf(sc);
  if (text !== null) {
    const face = loomFace(11 * t, 600);
    const { w, h } = st.texts.measure(p, text, face);
    const box = loomRect(end - (w + 18 * t), y - Math.max(h, 23 * t) / 2, w + 18 * t, Math.max(h, 23 * t));
    p.fill(box, cs.surfaceContainerHigh, box.h / 2);
    st.texts.write(p, text, face, box.x + (box.w - w) / 2, y - h / 2, cs.onSurfaceVariant);
    right = box.x - 8;
  }
  if (f.parcel !== null) {
    write(sc, footText(sc), loomFace(12 * t, 600), r.x + r.w / 2, y, 0.5, cs.onSurface, Math.max(r.x + 8, spoolsEnd), right);
  }
}

/**
 * Told where each piece of the celebration is, before it is held inside the picture, how large it is and how opaque: a test reads them
 * (setLoomPiece).
 */
let loomPiece: ((x: number, y: number, size: number, alpha: number) => void) | null = null;

/** Has the celebration tell `piece` where each of its pieces is, or no one again: a test reads them. */
export function setLoomPiece(piece: ((x: number, y: number, size: number, alpha: number) => void) | null): void {
  loomPiece = piece;
}

/** The shapes that the loom throws and hangs, by their place among those of the weights (WEIGHT_SHAPES), which is the order that they hang in. */
const SHAPE_COOKIE6 = 0;
const SHAPE_CLOVER4 = 2;
const SHAPE_COOKIE9 = 4;
const SHAPE_SUNNY = 5;

/** The shapes that the celebration throws, by what the task did, each by its place in WEIGHT_SHAPES: the confetti of an add, the sparks of an update, the dust of a removal. */
const CONFETTI_SHAPES = [SHAPE_COOKIE9, SHAPE_CLOVER4, SHAPE_SUNNY];
const SPARK_SHAPES = [SHAPE_SUNNY, SHAPE_COOKIE6];
const DUST_SHAPE = SHAPE_COOKIE9;

/** Draws a piece of the celebration at (x, y): the shape `kind` of the weights, scaled to `size` and turned by `turn` radians, unless it is not to be seen. */
export function piece(sc: LoomScene, kind: number, x: number, y: number, size: number, turn: number, col: Color): void {
  if (col.a === 0 || size <= 0) return;
  shapeAt(sc.p, WEIGHT_SHAPES[kind], x, y, size, turn % (2 * Math.PI), col);
}

/** The pieces of a success thrown from the cloth: they leave the stripe that was woven, across its whole width, and the more of them and the larger the wider the picture is, and none ends outside it. A task that removed lets dust fall instead. */
export function celebrate(sc: LoomScene): void {
  const f = sc.f;
  if (f.still || !f.done || f.parcel === null) return;
  const since = elapsed(f.now, f.ended) / SECOND;
  if (since >= 1.5) return;
  const { cs, r } = sc;
  let n = Math.min(16 + Math.trunc(sc.cw / 18), 64);
  const scale = 1 + 0.9 * clamp01((r.w - 360) / 700);
  const yc = rowY(sc, sc.rowsN - 1) + ROW_HEIGHT / 2;
  const gravity = 540;
  const dust = sc.op === OP_REMOVE;
  if (dust) n = Math.trunc(n / 2);
  const sparks = [cs.primary, cs.tertiary, cs.primaryFixedDim];
  const confetti = [cs.primary, cs.primaryFixedDim, cs.tertiary, cs.secondary, cs.tertiaryContainer];
  for (let i = 0; i < n; i++) {
    const hx = hash(i, 71);
    const hv = hash(i, 72);
    const hd = hash(i, 73);
    const hs = hash(i, 74);
    const x = sc.x0 + sc.cw * (0.05 + 0.9 * hx);
    const vx = (hd - 0.5) * 200 - (hx - 0.5) * 220;
    let vy = -(140 + 190 * hv);
    let size = (6 + 7 * hs) * scale;
    let kind: number;
    let col: Color;
    if (dust) {
      vy = -(30 + 60 * hv);
      size = size * 0.7;
      kind = DUST_SHAPE;
      col = mix(cs.onSurfaceVariant, cs.surfaceContainerHigh, 0.35);
    } else if (sc.op === OP_UPDATE) {
      kind = SPARK_SHAPES[i % SPARK_SHAPES.length];
      col = sparks[i % 3];
    } else {
      kind = CONFETTI_SHAPES[i % CONFETTI_SHAPES.length];
      col = confetti[i % 5];
    }
    let px = x + vx * since;
    let py = yc + vy * since + 0.5 * gravity * since * since;
    // A piece fades before it reaches the lower edge of the picture, where it would be cut off.
    const fade = Math.min(clamp01((1.5 - since) * 1.6), clamp((r.y + r.h - py - size / 2) / 24, 0, 1));
    if (loomPiece !== null) loomPiece(px, py, size, fade);
    px = clamp(px, r.x + size / 2, r.x + r.w - size / 2);
    py = Math.max(py, r.y + size / 2);
    piece(sc, kind, px, py, size, since * 5 + hx * 6, alpha(col, fade));
  }
}

/** The colour of the threads of a parcel: that of its plugin, or of what became of it. */
export function rowColour(cs: Palette, parcel: Parcel): Color {
  switch (parcel.status) {
    case "failed":
      return cs.error;
    case "cancelled":
      return cs.outline;
  }
  return accentOf(cs, parcel.sdk);
}

/** The colour of a plugin over a ground, from the colours of its avatar. */
export function accentOf(cs: Palette, sdk: string): Color {
  return accentColor(cs, sdk);
}
