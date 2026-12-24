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

// The cloth of the loom (mygo/ui/picture/loom_cloth.go): the stripes with their threads, the folds that it hangs in, its edges, and what
// became of each task in its stripe. The cloth is one piece that spans the width of the picture: the warp runs through it from the beam,
// and a thread of the weft crosses it at every pick, with light on the one and shade under the other, so that it reads as cloth and not
// as a chart; the folds are strips of light and shade a few pixels wide, in three pieces each so that they lean with the pointer.

import { alpha, BLACK, mix, shade, WHITE } from "./color";
import { accentOf, sway } from "./loom-parts";
import {
  bell,
  clamp,
  CUT_AT,
  DETAIL,
  has,
  hash,
  heightOf,
  icon,
  loomFace,
  loomRect,
  OP_REMOVE,
  OP_UPDATE,
  OP_UPDATE_ALL,
  ROW_HEIGHT,
  rowY,
  shapeAt,
  sine,
  SNAP_AT,
  SNAP_GAP,
  THREAD_PITCH,
  write,
  shadow,
  type LoomRow,
  type LoomScene,
} from "./loom-state";
import { SHAPE } from "./shapes";

/** How far the failure of a task shakes its stripe. */
export function shakeOf(sc: LoomScene, rw: LoomRow): number {
  if (rw.shown) return sc.shake;
  return 0;
}

/** The cloth: the stripes, the threads that it is woven of, the folds, the edges, and the stories of the stripes. */
export function cloth(sc: LoomScene): void {
  sc.p.fill(loomRect(sc.x0, sc.hangY, sc.cw, sc.fellY - sc.hangY), sc.ink.hollow);
  for (let i = 0; i < sc.rowsN; i++) body(sc, i);
  emblem(sc);
  texture(sc);
  folds(sc);
  hem(sc);
  selvedge(sc);
  for (let i = 0; i < sc.rowsN; i++) story(sc, i);
  for (let i = 0; i < sc.rowsN; i++) tab(sc, i);
}

/**
 * The body of stripe `i`: the cloth of no task in a tone of its own; of a task, its colour, whole, or as far as its end says, with the
 * weft that the shuttle has laid just now where it runs.
 */
export function body(sc: LoomScene, i: number): void {
  const { p, ink } = sc;
  const rw = sc.rows[i];
  const y0 = rowY(sc, i);
  if (!rw.known) {
    p.fill(loomRect(sc.x0, y0 + 1, sc.cw, ROW_HEIGHT - 2), ink.stripe[i % ink.stripe.length]);
    p.fill(loomRect(sc.x0, y0 + 1, sc.cw, 1.4), alpha(WHITE, 0.14));
    p.fill(loomRect(sc.x0, y0 + ROW_HEIGHT - 2.4, sc.cw, 1.4), alpha(BLACK, 0.1));
    motif(sc, i, y0);
    return;
  }
  const bh = (ROW_HEIGHT - 2) * heightOf(sc, i);
  if (bh < 1) return;
  const top = y0 + ROW_HEIGHT / 2 - bh / 2;
  const shake = shakeOf(sc, rw);
  const x = sc.x0 + shake;
  const w = sc.cw;
  const radius = Math.min(3, bh / 2);
  switch (rw.parcel.status) {
    case "running":
      laying(sc, rw, top, bh);
      return;
    case "failed": {
      const at = w * SNAP_AT[rw.op];
      whole(sc, rw, x, top, at, bh, radius);
      const slot = loomRect(x + at + SNAP_GAP, top, w - at - SNAP_GAP, bh);
      p.fill(slot, mix(ink.ground, sc.cs.error, 0.1), radius);
      p.stroke(slot, alpha(sc.cs.error, 0.38), radius, 1);
      return;
    }
    case "cancelled": {
      const at = w * CUT_AT[rw.op];
      whole(sc, rw, x, top, at, bh, radius);
      const slot = loomRect(x + at + 8, top, w - at - 8, bh);
      p.fill(slot, ink.hollow, radius);
      p.stroke(slot, alpha(sc.cs.outlineVariant, 0.5), radius, 1);
      return;
    }
    case "queued":
      return;
  }
  whole(sc, rw, x, top, w, bh, radius);
}

/** A pattern woven into stripe `i` of the cloth that was woven before, by its place: pinstripes, a checker, dots, a zigzag and a plain one with two lines. They are of the cloth, and of no plugin. */
export function motif(sc: LoomScene, i: number, y0: number): void {
  if (!has(sc, DETAIL.motif)) return;
  const { p, ink } = sc;
  const tone = ink.stripe[i % ink.stripe.length];
  const dark = shade(tone, 0.14);
  const light = mix(tone, WHITE, 0.45);
  const x0 = sc.x0;
  const cw = sc.cw;
  switch (i % 5) {
    case 0:
      for (let k = 0; k * 10 < cw - 8; k++) {
        p.fill(loomRect(x0 + 5 + k * 10, y0 + 5, 1.8, ROW_HEIGHT - 10), ink.motif[k % 3]);
      }
      break;
    case 1:
      for (let k = 0, n = Math.trunc(cw / 6); k < n; k++) {
        let y = y0 + 7;
        if ((k & 1) === 1) y += 6;
        p.fill(loomRect(x0 + k * 6, y, 6, 6), dark);
      }
      break;
    case 2:
      for (let k = 0; k * 14 < cw - 12; k++) {
        p.fill(loomRect(x0 + 7 + k * 14, y0 + ROW_HEIGHT / 2 - 2.4, 4.8, 4.8), light, 2.4);
      }
      break;
    case 3:
      for (let k = 0, n = Math.trunc(cw / 8); k < n; k++) {
        let rise = k % 8;
        if (rise > 4) rise = 8 - rise;
        p.fill(loomRect(x0 + k * 8, y0 + 6 + rise * 2.6, 8, 3), dark);
      }
      break;
    default:
      p.fill(loomRect(x0, y0 + ROW_HEIGHT / 3 - 0.8, cw, 1.6), dark);
      p.fill(loomRect(x0, y0 + (2 * ROW_HEIGHT) / 3 - 0.8, cw, 1.6), light);
  }
}

/** A piece of a stripe, `w` long from `x`, in the colour of its task, with the light along its upper edge and the shade along its lower: the ribbon of three colours where all the plugins are updated. */
export function whole(sc: LoomScene, rw: LoomRow, x: number, top: number, w: number, bh: number, radius: number): void {
  const p = sc.p;
  if (rw.op === OP_UPDATE_ALL && rw.parcel.status === "succeeded") {
    ribbon(sc, x, top, w, bh);
  } else {
    p.fill(loomRect(x, top, w, bh), rw.tone, radius);
  }
  if (bh > 4) {
    p.fill(loomRect(x + radius / 2, top, w - radius, 1.6), alpha(rw.light, 0.6));
    p.fill(loomRect(x + radius / 2, top + bh - 1.8, w - radius, 1.8), alpha(rw.dark, 0.5));
  }
}

/** A piece of three colours, in turn, which is what a stripe of all the plugins is. */
export function ribbon(sc: LoomScene, x: number, top: number, w: number, bh: number): void {
  const cs = sc.cs;
  const tones = [cs.primary, cs.secondary, cs.tertiary];
  const ground = cs.surfaceContainerHighest;
  const piece = 36;
  for (let k = 0; k * piece < w; k++) {
    const at = k * piece;
    sc.p.fill(loomRect(x + at, top, Math.min(piece, w - at) + 0.6, bh), mix(ground, tones[k % 3], 0.8));
  }
}

/**
 * The stripe that a task is working on, which says no more than that it works: a task that adds or updates all lays weft with the
 * shuttle, which leaves a trail of it that fades behind (the cloth is bare where it is not); one that removes lets the stripe come
 * undone, with holes that open and close in it; one that updates sweeps the new colour over the old.
 */
export function laying(sc: LoomScene, rw: LoomRow, top: number, bh: number): void {
  const { p, e } = sc;
  const x = sc.x0 + sc.shake;
  const w = sc.cw;
  const radius = Math.min(3, bh / 2);
  switch (rw.op) {
    case OP_REMOVE: {
      whole(sc, rw, x, top, w, bh, radius);
      // The holes, which open as the stripe comes undone: a bare piece of warp, each on a phase of its own.
      if (!has(sc, DETAIL.fray)) return;
      for (let k = 0; k < 11; k++) {
        const hx = x + (0.04 + 0.9 * hash(k, 31)) * w;
        const open = clamp(0.5 + 0.9 * sine(sc.phase, 0.21 + 0.04 * (k % 4), k * 2.1), 0, 1) * e;
        p.fill(loomRect(hx, top, 6 + 14 * hash(k, 32), bh), alpha(sc.ink.hollow, open));
      }
      break;
    }
    case OP_UPDATE: {
      p.fill(loomRect(x, top, w, bh), rw.pale, radius);
      if (!has(sc, DETAIL.sweep)) return;
      // The new colour, in a band that sweeps over the old and begins again: its edge is soft, in steps.
      const band = w * 0.3;
      const head = x + (w + band) * ((sc.phase * 0.36) % 1);
      const shares = [1, 0.75, 0.5, 0.25];
      for (let k = 0; k < 4; k++) {
        const left = Math.max(head - band * shares[k], x);
        const right = Math.min(head, x + w);
        if (right > left) p.fill(loomRect(left, top, right - left, bh), alpha(rw.tone, 0.34 + 0.07 * k));
      }
      break;
    }
    default: {
      p.fill(loomRect(x, top, w, bh), rw.pale, radius);
      // The threads of the warp that are not woven over yet, in the colour that the weft will be.
      for (let c = 0; c < sc.cols; c += 2) {
        p.fill(loomRect(x + c * THREAD_PITCH + 1, top + 1, 1.2, bh - 2), alpha(rw.tone, 0.32));
      }
      if (!has(sc, DETAIL.trail)) return;
      // The weft that the shuttle has laid, behind it, which fades with the distance: in the colours of all the plugins where they
      // are all updated.
      const head = x + sc.pos * w;
      const pieces = 14;
      const reach = w * 0.4;
      const cs = sc.cs;
      const tones = [cs.primary, cs.secondary, cs.tertiary];
      for (let k = 0; k < pieces; k++) {
        const u0 = k / pieces;
        const u1 = (k + 1) / pieces;
        let left = head - sc.dir * reach * u1;
        let right = head - sc.dir * reach * u0;
        if (left > right) {
          const swapped = left;
          left = right;
          right = swapped;
        }
        left = Math.max(left, x);
        right = Math.min(right, x + w);
        if (right <= left) continue;
        let tone = rw.tone;
        if (rw.op === OP_UPDATE_ALL) tone = mix(cs.surfaceContainerHighest, tones[k % 3], 0.95);
        const a = 0.95 * Math.pow(1 - u0, 1.4);
        p.fill(loomRect(left, top, right - left, bh), alpha(tone, a));
        p.fill(loomRect(left, top, right - left, 1.4), alpha(rw.light, a * 0.6));
      }
    }
  }
}

/**
 * The threads woven into the cloth: the warp that runs through it, light and dark in turn and each of a strength of its own, the
 * picks of the weft across every stripe, as a light thread over a dark one, and the slubs, the short places where a thread is thicker,
 * which keep the weave from reading as a grid.
 */
export function texture(sc: LoomScene): void {
  if (!has(sc, DETAIL.texture)) return;
  const { p, ink } = sc;
  const top = sc.hangY;
  const height = sc.fellY - sc.hangY;
  let light = 0.17;
  let dark = 0.12;
  if (!ink.bright) {
    light = 0.1;
    dark = 0.17;
  }
  for (let c = 0; c < sc.cols; c++) {
    const x = sc.x0 + c * THREAD_PITCH;
    const h = hash(c, 11);
    if (h > 0.88) {
      // A thread that is finer than the rest, which the light does not catch.
      continue;
    }
    const k = 0.3 + (0.7 * h) / 0.88;
    if ((c & 1) === 0) {
      p.fill(loomRect(x + 0.6, top, 1.3, height), alpha(ink.thread, light * k));
    } else {
      p.fill(loomRect(x + 1.9, top, 1.3, height), alpha(ink.shadow, dark * k));
    }
  }
  for (let i = 0; i < sc.rowsN; i++) {
    const rw = sc.rows[i];
    let y0 = rowY(sc, i);
    let span = ROW_HEIGHT;
    if (rw.known) {
      const bh = (ROW_HEIGHT - 2) * heightOf(sc, i);
      y0 = y0 + ROW_HEIGHT / 2 - bh / 2;
      span = bh;
      if (bh < 8) continue;
    }
    for (let k = 1; k <= 3; k++) {
      const y = y0 + (k * span) / 4 + (hash(i * 3 + k, 12) - 0.5) * 1.4;
      const a = 0.6 + 0.4 * hash(i * 3 + k, 13);
      p.fill(loomRect(sc.x0, y - 0.9, sc.cw, 0.9), alpha(ink.thread, light * 0.8 * a));
      p.fill(loomRect(sc.x0, y, sc.cw, 0.9), alpha(ink.shadow, dark * 0.7 * a));
    }
  }
  for (let k = 0; k < 90; k++) {
    const x = sc.x0 + hash(k, 21) * (sc.cw - 24);
    const y = top + hash(k, 22) * (height - 2);
    let col = alpha(ink.thread, light * 1.5);
    if ((k & 1) === 1) col = alpha(ink.shadow, dark * 1.6);
    if (k % 5 === 4) {
      // A slub that runs up the cloth, along a thread of the warp.
      p.fill(loomRect(x, y, 1.2, 4 + 9 * hash(k, 24)), col, 0.6);
      continue;
    }
    p.fill(loomRect(x, y, 5 + 16 * hash(k, 23), 1.2), col, 0.6);
  }
}

/** How much light a fold of the cloth throws at `u`, from 0 at its left edge to 1 at its right, from -1 (in shade) to 1: two waves, whose crests the lamp, which is on the right, lights. */
export function drape(u: number): number {
  return 0.7 * Math.sin(2 * Math.PI * (3.1 * u + 0.15)) + 0.3 * Math.sin(2 * Math.PI * (7.3 * u + 0.6));
}

/** The folds that the cloth hangs in: strips of light and shade down it, each in three pieces that lean at their lower ends as the loose warp does, so that the cloth bends with the pointer and the breeze. */
export function folds(sc: LoomScene): void {
  if (!has(sc, DETAIL.folds)) return;
  const { p, ink } = sc;
  const strip = 5;
  const n = Math.trunc(sc.cw / strip);
  const h = (sc.fellY - sc.hangY) / 3;
  let light = 0.11;
  let dark = 0.07;
  if (!ink.bright) {
    light = 0.06;
    dark = 0.15;
  }
  for (let j = 0; j < n; j++) {
    const x = sc.x0 + j * strip;
    const l = drape((j + 0.5) / n);
    if (l > -0.06 && l < 0.06) continue;
    let col = ink.thread;
    let a = light * l;
    if (l < 0) {
      col = ink.shadow;
      a = -dark * l;
    }
    const lean = sway(sc, Math.trunc(j / 18), x) * 0.16;
    for (let seg = 0; seg < 3; seg++) {
      const k = seg / 2;
      p.fill(loomRect(x + lean * k * k, sc.hangY + seg * h, strip + 0.5, h + 0.5), alpha(col, a * (0.8 + 0.2 * k)));
    }
  }
}

/** The label that is stitched to a cloth with no task in it, the cloth of the plugins with none of them yet: a patch of the surface, with the plugin on it and its stitches round it. */
export function emblem(sc: LoomScene): void {
  if (sc.f.parcel !== null || !has(sc, DETAIL.emblem)) return;
  const { p, cs } = sc;
  const cx = sc.x0 + sc.cw / 2;
  const cy = (sc.hangY + sc.fellY) / 2;
  const w = 96;
  const h = 66;
  const box = loomRect(cx - w / 2, cy - h / 2, w, h);
  shadow(p, box, 12, 0, 3, 8, 0, alpha(BLACK, 0.22));
  p.fill(box, cs.surfaceContainerHigh, 12);
  const stitch = alpha(cs.outline, 0.7);
  for (let k = 0; k < 8; k++) {
    const x = box.x + 9 + k * 10;
    p.fill(loomRect(x, box.y + 5, 6, 1.4), stitch, 0.7);
    p.fill(loomRect(x, box.y + h - 6.4, 6, 1.4), stitch, 0.7);
  }
  for (let k = 0; k < 5; k++) {
    const y = box.y + 10 + k * 10;
    p.fill(loomRect(box.x + 5, y, 1.4, 6), stitch, 0.7);
    p.fill(loomRect(box.x + w - 6.4, y, 1.4, 6), stitch, 0.7);
  }
  icon(p, "plugins", cx, cy, 34, cs.primary);
}

/** The hem under the beam, where the cloth is stitched to it: a band of the dark of the wood, with the stitches along it. */
export function hem(sc: LoomScene): void {
  if (!has(sc, DETAIL.hem)) return;
  const { p, ink } = sc;
  p.fill(loomRect(sc.x0, sc.hangY, sc.cw, 5), alpha(ink.woodDark, 0.34));
  for (let k = 0; k * 9 < sc.cw - 8; k++) {
    p.fill(loomRect(sc.x0 + 4 + k * 9, sc.hangY + 1.6, 4.5, 1.4), alpha(ink.thread, 0.45), 0.7);
  }
}

/** The edge of the cloth, on both sides: a border woven closer, in light and dark dashes, with a loop of the weft at the end of each stripe that is whole. */
export function selvedge(sc: LoomScene): void {
  if (!has(sc, DETAIL.selvedge)) return;
  const { p, ink } = sc;
  const top = sc.hangY;
  const h = sc.fellY - sc.hangY;
  const edge = alpha(ink.woodDark, 0.5);
  const border = 3.5;
  p.fill(loomRect(sc.x0 - border, top, 1.4, h), edge);
  p.fill(loomRect(sc.xEnd + border - 1.4, top, 1.4, h), edge);
  for (let k = 0; k * 5 < h; k++) {
    const y = top + k * 5;
    let col = alpha(ink.thread, 0.2);
    if ((k & 1) === 1) col = alpha(ink.shadow, 0.2);
    p.fill(loomRect(sc.x0 - border + 1.4, y, border - 1.4, 5), col);
    p.fill(loomRect(sc.xEnd, y, border - 1.4, 5), col);
  }
  for (let i = 0; i < sc.rowsN; i++) {
    const rw = sc.rows[i];
    const bh = (ROW_HEIGHT - 2) * heightOf(sc, i);
    if (!rw.known || bh < 6) continue;
    const yc = rowY(sc, i) + ROW_HEIGHT / 2;
    p.fill(loomRect(sc.x0 - border - 1.6, yc - bh / 3, 3.5, (bh * 2) / 3), rw.dark, 1.75);
    if (rw.parcel.status === "succeeded" || (rw.parcel.status === "running" && rw.op === OP_REMOVE)) {
      p.fill(loomRect(sc.xEnd + border - 1.9, yc - bh / 3, 3.5, (bh * 2) / 3), rw.dark, 1.75);
    }
  }
}

/** What a task is doing, or did, in its stripe, and the light that passes over every stripe where all the plugins are updated. */
export function story(sc: LoomScene, i: number): void {
  const rw = sc.rows[i];
  if (sc.f.running && sc.rows[sc.rowsN - 1].op === OP_UPDATE_ALL) shimmer(sc, i);
  if (!rw.known) return;
  switch (rw.parcel.status) {
    case "running":
      if (rw.op === OP_REMOVE) unravel(sc, i, rw);
      break;
    case "failed":
      snapped(sc, i, rw);
      break;
    case "cancelled":
      cut(sc, i, rw);
      break;
    case "succeeded":
      finished(sc, i, rw);
      break;
    case "queued":
      waiting(sc, i, rw);
      break;
  }
}

/** The light that passes over the stripes one after the other, from the first to the last and again, where all the plugins are updated: no stripe is named by it, and none is counted. */
export function shimmer(sc: LoomScene, i: number): void {
  if (!has(sc, DETAIL.shimmer)) return;
  const p = sc.p;
  const head = ((sc.phase * 0.3) % 1) * (sc.rowsN + 2) - 1;
  const lit = bell(Math.abs(i - head), 1.6) * sc.e;
  if (lit < 0.02) return;
  const y0 = rowY(sc, i);
  p.fill(loomRect(sc.x0, y0 + 1, sc.cw, ROW_HEIGHT - 2), alpha(WHITE, 0.22 * lit));
  // A glint that runs along the stripe that is lit.
  const at = sc.x0 + sc.cw * ((sc.phase * 0.9 + i * 0.23) % 1);
  p.fill(loomRect(at - 14, y0 + 1, 28, ROW_HEIGHT - 2), alpha(WHITE, 0.3 * lit));
  p.fill(loomRect(at - 5, y0 + 1, 10, ROW_HEIGHT - 2), alpha(WHITE, 0.3 * lit));
}

/** A stripe that comes undone: the ends of the weft hang loose from its lower edge and sway, and fibres fall from it, each on its own path, which leave the cloth and fade. */
export function unravel(sc: LoomScene, i: number, rw: LoomRow): void {
  const { p, e } = sc;
  const bh = (ROW_HEIGHT - 2) * heightOf(sc, i);
  const yb = rowY(sc, i) + ROW_HEIGHT / 2 + bh / 2;
  if (has(sc, DETAIL.fray)) {
    for (let c = 0; c < sc.cols; c += 3) {
      const n = 3 + 11 * hash(c, 41) * (0.6 + 0.4 * sine(sc.phase, 0.3, c));
      const swing = sine(sc.phase, 0.5 + 0.2 * hash(c, 42), c) * 1.6 * e;
      p.fill(loomRect(sc.x0 + c * THREAD_PITCH + swing * 0.4 + sc.shake, yb - 1, 1.1, n), rw.tone, 0.55);
    }
  }
  if (!has(sc, DETAIL.fibres) || e <= 0) return;
  const fall = sc.tieY - yb;
  for (let k = 0; k < 24; k++) {
    const u = (sc.phase * 0.42 + hash(k, 51)) % 1;
    const x = sc.x0 + hash(k, 52) * sc.cw + 7 * Math.sin(u * 6 + k) * e;
    const a = (1 - u) * 0.85 * e;
    p.fill(loomRect(x, yb + u * fall * 0.7, 1.2, 4 + 4 * hash(k, 53)), alpha(rw.light, a), 0.6);
  }
}

/** Where a stripe broke: the end of the weft frays, a thread hangs from the break with a knot at its end, and the marker of the error is in the gap, which grows on the spring of the failure. */
export function snapped(sc: LoomScene, i: number, rw: LoomRow): void {
  const { p, cs, e } = sc;
  const bh = (ROW_HEIGHT - 2) * heightOf(sc, i);
  const yc = rowY(sc, i) + ROW_HEIGHT / 2;
  const x = sc.x0 + sc.cw * SNAP_AT[rw.op] + shakeOf(sc, rw);
  if (has(sc, DETAIL.fray)) {
    // The wisps of the end of the weft, which stir as the picture is awake.
    for (let k = 0; k < 3; k++) {
      const swing = sine(sc.phase, 0.9 + 0.2 * k, k * 1.7) * 1.6 * e;
      p.fill(loomRect(x - 2.5 + k * 2.2 + swing, yc + bh / 2 - 1, 1.1, 6 + k * 2.5), rw.light, 0.55);
    }
    // The thread that snapped hangs below the stripe, with its knot.
    const hang = sine(sc.phase, 0.6, 0.6) * 1.8 * e;
    p.fill(loomRect(x + 3 + hang * 0.4, yc + bh / 2, 1.3, 8), rw.tone, 0.65);
    p.fill(loomRect(x + 3 + hang, yc + bh / 2 + 8, 1.3, 7), rw.tone, 0.65);
    p.fill(loomRect(x + 1.8 + hang, yc + bh / 2 + 14, 4, 4), rw.dark, 2);
  }
  const scale = Math.min(Math.max(sc.stamp, 0), 1.3);
  if (scale > 0.02 && rw.shown) {
    const size = ROW_HEIGHT * 1.5 * scale;
    shapeAt(p, SHAPE.softBurst, x + SNAP_GAP / 2, yc, size, 0, cs.error);
    icon(p, "error", x + SNAP_GAP / 2, yc, size * 0.6, cs.onError);
  } else if (!rw.shown) {
    shapeAt(p, SHAPE.softBurst, x + SNAP_GAP / 2, yc, ROW_HEIGHT * 0.95, 0, cs.error);
    icon(p, "error", x + SNAP_GAP / 2, yc, ROW_HEIGHT * 0.57, cs.onError);
  }
}

/** Where a stripe was cut: its end is slanted, as a pair of scissors leaves it, with the ends of the weft on both sides frayed, and the thread that the shuttle was weaving with hangs loose, with its knot. */
export function cut(sc: LoomScene, i: number, rw: LoomRow): void {
  const { p, e } = sc;
  const bh = (ROW_HEIGHT - 2) * heightOf(sc, i);
  const yc = rowY(sc, i) + ROW_HEIGHT / 2;
  const x = sc.x0 + sc.cw * CUT_AT[rw.op];
  const top = yc - bh / 2;
  if (!has(sc, DETAIL.fray)) return;
  // The slant, in steps of the ground over the end of the stripe.
  for (let k = 0; k < 4; k++) {
    p.fill(loomRect(x - 7 + k * 2.2, top + (k * bh) / 4 - 0.2, 9, bh / 4 + 0.4), sc.ink.hollow);
  }
  for (let k = 0; k < 2; k++) {
    const swing = sine(sc.phase, 0.8 + 0.25 * k, k * 2.1) * 1.4 * e;
    p.fill(loomRect(x - 2.5 + k * 2 + swing, yc + bh / 2 - 2, 1.1, 5 + k * 2.4), rw.light, 0.55);
  }
  const hang = sine(sc.phase, 0.5, 1.2) * 1.5 * e;
  p.fill(loomRect(x + 5 + hang * 0.4, yc + bh / 2 - 1, 1.2, 9), rw.tone, 0.6);
  p.fill(loomRect(x + 4 + hang, yc + bh / 2 + 8, 3.6, 3.6), rw.dark, 1.8);
}

/** What a task that succeeded leaves of its stripe: a seam where a plugin was taken out, the cloth closed over it in stitches; the glints of the new thread where one was updated. */
export function finished(sc: LoomScene, i: number, rw: LoomRow): void {
  const { p, e } = sc;
  const yc = rowY(sc, i) + ROW_HEIGHT / 2;
  switch (rw.op) {
    case OP_REMOVE: {
      if (!has(sc, DETAIL.seam)) return;
      const bh = (ROW_HEIGHT - 2) * heightOf(sc, i);
      if (bh > 12) return;
      // The cloth puckers either side of the seam, and the stitches cross it.
      p.fill(loomRect(sc.x0, yc - bh / 2 - 2.2, sc.cw, 2.2), alpha(BLACK, 0.1));
      p.fill(loomRect(sc.x0, yc + bh / 2, sc.cw, 2), alpha(WHITE, 0.3));
      for (let k = 0; k * 13 < sc.cw - 8; k++) {
        p.fill(loomRect(sc.x0 + 6 + k * 13, yc - 1, 7, 2), rw.light, 1);
      }
      break;
    }
    case OP_UPDATE:
    case OP_UPDATE_ALL: {
      if (!has(sc, DETAIL.twinkle)) return;
      for (let k = 0; k < 5; k++) {
        const x = sc.x0 + (0.12 + 0.78 * hash(k, 61)) * sc.cw;
        const y = yc + (hash(k, 62) - 0.5) * 8;
        const a = 0.55 + 0.45 * e * sine(sc.phase, 0.5 + 0.17 * k, k * 1.9);
        const size = 4 + 4 * hash(k, 63);
        p.fill(loomRect(x - size, y - 0.6, size * 2, 1.2), alpha(WHITE, a * 0.9), 0.6);
        p.fill(loomRect(x - 0.6, y - size, 1.2, size * 2), alpha(WHITE, a * 0.9), 0.6);
      }
      break;
    }
  }
}

/** The place of a task that is shown and has not begun: a hollow stripe, with the knot of its plugin where the weft will begin. */
export function waiting(sc: LoomScene, i: number, rw: LoomRow): void {
  const { p, cs, ink } = sc;
  const top = rowY(sc, i) + 2;
  const box = loomRect(sc.x0 + 0.5, top, sc.cw - 1, ROW_HEIGHT - 4);
  p.fill(box, ink.hollow, 5);
  p.stroke(box, alpha(cs.outlineVariant, 0.55), 5, 1);
  const accent = accentOf(cs, rw.parcel.sdk);
  p.fill(loomRect(sc.x0 + 3, top + 3, 10, ROW_HEIGHT - 10), mix(ink.ground, accent, 0.5), 3.5);
}

/** The tab of the operation at the start of a stripe, and the name of the plugin beside the cloth where the picture is wide. */
export function tab(sc: LoomScene, i: number): void {
  const rw = sc.rows[i];
  if (!rw.known) return;
  const { p, cs, st } = sc;
  const bh = (ROW_HEIGHT - 2) * heightOf(sc, i);
  const yc = rowY(sc, i) + ROW_HEIGHT / 2;
  if (bh >= 8 && has(sc, DETAIL.badge)) {
    const size = Math.min(bh - 3, 20);
    const x = sc.x0 + 5 + shakeOf(sc, rw);
    p.fill(loomRect(x, yc - size / 2, size, size), rw.dark, size / 2.6);
    icon(p, loomIcon(rw.op), x + size / 2, yc, size * 0.68, mix(rw.light, WHITE, 0.7));
  }
  if (sc.named && rw.parcel.sdk !== "") {
    let col = cs.onSurfaceVariant;
    let weight = 500;
    if (rw.shown) {
      col = cs.onSurface;
      weight = 700;
    }
    let a = Math.min(Math.max(heightOf(sc, i), 0), 1);
    if (rw.op === OP_REMOVE && rw.parcel.status === "succeeded") a = 0.55;
    write(sc, st.nameOf(rw.parcel.sdk), loomFace(10.5 * sc.t, weight), sc.x0 - 12, yc, 1, alpha(col, a), sc.r.x + 8, sc.r.x + sc.r.w - 8);
  }
}

/** The icon of what a task does to a plugin. */
export function loomIcon(op: number): string {
  switch (op) {
    case OP_REMOVE:
      return "removePlugin";
    case OP_UPDATE:
      return "update";
    case OP_UPDATE_ALL:
      return "refresh";
  }
  return "add";
}
