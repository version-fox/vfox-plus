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

// The two ends of the belt and what stands beside it, the same as the desktop's (mygo/ui/picture/conveyor_machines.go: queue, bin,
// shelf and sparkles): the tray of the installations that wait, the bin that takes the one that failed, in two halves around the
// parcel that goes into it, and the shelf where a version lands, with those that were installed before it and the badge of the one
// that lands now.

import type { Point } from "./camera";
import { alpha, avatarColors, BLACK, mix, WHITE } from "./color";
import { BAY_PITCH, binSlide, BIN_Z, PARCEL, queueAt, shelfAt, stationAt } from "./conveyor-model";
import { clamp, detail, entry, hash01, ramp, swing } from "./conveyor-motion";
import { FLOOR_Y, type Scene } from "./conveyor-scene";
import { ease } from "./conveyor-state";
import { initial, initialScale, shorten } from "./dom";
import type { Painter } from "./paint";
import type { Parcel } from "./scene";
import { SHAPE, shapeOf } from "./shapes";
import { SPRINGS } from "./spring";

/**
 * `text` cut so that, `size` high in `weight`, it is at most `room` wide, such as a long version on a shelf, or to its first
 * characters where there is no room at all (conveyor.go's `fitted`, with the measure of the canvas).
 */
function fitted(p: Painter, text: string, size: number, weight: number, room: number): string {
  let shown = text;
  for (let runes = Array.from(text).length; runes > 4; runes--) {
    if (p.measure(shown, size, weight).w <= room - 4) break;
    shown = shorten(text, runes - 1);
  }
  return shown;
}

/** How high a tile of the shelf rises at the most, in units: the shelf above leaves 0.1 over a tile (the desktop's tileRise). */
export const TILE_RISE = 0.09;

/**
 * How far the tile `i` of the shelf, whose middle is at `x` along the belt and at height `y`, has risen for the pointer that is near
 * it, in units: it rises on a spring of its own as the pointer comes within reach of it, and settles where it was when the pointer
 * goes, or the picture rests.
 */
export function tileLift(s: Scene, i: number, x: number, y: number): number {
  const { n, cam } = s;
  let target = 0;
  if (n.pres > 0) {
    const at = cam.at(x, y, -0.05);
    const near = Math.min(Math.max(1 - Math.hypot(n.gaze.x - at.x, n.gaze.y - at.y) / (cam.scale * 1.6), 0), 1);
    target = n.pres * near * TILE_RISE;
  }
  return ease(s.f.motions, s.st, "cv.bob" + i, target, SPRINGS.fastSpatial, s.f.now);
}

/**
 * Draws the tray of the installations that wait, with a parcel for each of the first two, which wait with their own bit of
 * impatience.
 */
export function queue(s: Scene): void {
  if (!detail("queue")) return;
  const { cs, cam, p, f, n, r } = s;
  const waiting = f.pipeline.queue;
  const qx = queueAt(s.lay);
  s.soft(s.ground(qx, FLOOR_Y, 0, 0.95, 0.75), alpha(BLACK, 0.2), 12, 6);
  s.slab({ x: qx, y: FLOOR_Y, z: 0, w: 1.35, h: 0.8, d: 1.1, color: cs.surfaceContainer, radius: 12, front: { up: 0.1, down: 0.16 }, top: { up: 0.1, down: 0 } });
  // A line of light on the edge of the tray.
  s.line(cam.at(qx - 0.62, 0.17, -0.55), cam.at(qx + 0.62, 0.17, -0.55), 1.2, alpha(WHITE, 0.3));
  waiting.slice(0, 2).forEach((parcel, i) => {
    const y = 0.19 + i * 0.62;
    const bob = swing(n.ph, 0.5 + 0.11 * i, 0.37 * i) * 0.022 * n.e;
    const wobble = swing(n.ph, 0.38, 0.5 * i) * 0.02 * n.e;
    const { background, foreground } = avatarColors(cs, parcel.sdk);
    const color = mix(background, cs.surfaceContainerHighest, 0.45);
    const [w, h, d] = [PARCEL.w * 0.58, PARCEL.h * 0.58, PARCEL.d * 0.58];
    s.slab({ x: qx, y: y + bob, z: 0, w, h, d, color, radius: 9, lean: wobble, front: { up: 0.12, down: 0.12 }, top: { up: 0.1, down: 0 } });
    // The tape over the top of the box.
    s.face(
      alpha(mix(color, WHITE, 0.35), 0.8),
      2,
      cam.at(qx - 0.07 + wobble, y + bob + h, -d / 2),
      cam.at(qx + 0.07 + wobble, y + bob + h, -d / 2),
      cam.at(qx - 0.07 + wobble, y + bob + h, d / 2),
    );
    const at = cam.at(qx + wobble / 2, y + bob + h / 2, -d / 2);
    const size = cam.scale * 0.36;
    s.shape(p.res.outline(shapeOf(parcel.sdk)), at, size, 0, background);
    p.label(initial(parcel.sdk), at.x, at.y, size * (initialScale(parcel.sdk) + 0.03), 800, foreground);
  });
  // Where the tray is in the picture, it says how many wait over itself; where it is out of it, the chip that does is the one that is
  // pinned to the corner (pinnedQueue), and the two cross as the tray goes.
  const w = ramp(trayVisible(s), 0.62, 0.78);
  if (waiting.length > 0 && w > 0.01) {
    const at = cam.at(qx, 0.6 + 0.62 * Math.min(waiting.length, 2), 0);
    p.chip(s.s.texts.queued(waiting.length), at.x, at.y, 11 * f.text, alpha(cs.surfaceContainer, w), alpha(cs.onSurfaceVariant, w), r.x, r.x + r.w);
  }
}

/**
 * How much of the tray of the installations that wait is in the picture, from 0 to 1: a picture that is narrow shows the part of the
 * belt where the parcel is, and the tray is out of it for most of an installation.
 */
export function trayVisible(s: Scene): number {
  const { cam, r } = s;
  const qx = queueAt(s.lay);
  const a = cam.at(qx - 0.7, 0.4, 0).x;
  const b = cam.at(qx + 0.7, 0.4, 0).x;
  if (b - a < 1) return 1;
  return clamp((Math.min(b, r.x + r.w) - Math.max(a, r.x)) / (b - a), 0, 1);
}

/**
 * The tray of the installations that wait where it is out of the picture: a chip in its top left corner, with the shapes of the
 * plugins of the first of them, which says how many wait as the chip of the tray does. It comes as the tray goes, and the words are
 * those of the chip of the tray: none of its own.
 */
export function pinnedQueue(s: Scene): void {
  const { f, cs, p, r } = s;
  const waiting = f.pipeline.queue;
  if (!detail("queue") || waiting.length === 0) return;
  const a = 1 - ramp(trayVisible(s), 0.62, 0.78);
  if (a < 0.02) return;
  const AVATAR = 18;
  const OVERLAP = 15;
  const PAD = 5;
  const shown = Math.min(waiting.length, 3);
  const size = 11 * f.text;
  const text = s.s.texts.queued(waiting.length);
  const { w, h } = p.measure(text, size, 600);
  const avatars = AVATAR + OVERLAP * (shown - 1);
  const height = Math.max(h, size * 2.1) + 4;
  const box = { x: r.x + 8, y: r.y + 8, w: PAD + avatars + 7 + w + size * 0.9, h: height };
  p.shadow(box, height / 2, 0, 2, 7, alpha(BLACK, 0.16 * a));
  p.fill(box, alpha(cs.surfaceContainer, a), height / 2);
  // The shapes of the plugins overlap, the first of them on top, each with a ring of the chip's colour round it.
  for (let i = shown - 1; i >= 0; i--) {
    const c = { x: box.x + PAD + AVATAR / 2 + i * OVERLAP, y: box.y + height / 2 };
    const { background, foreground } = avatarColors(cs, waiting[i].sdk);
    s.dot(c, AVATAR / 2 + 1.6, alpha(cs.surfaceContainer, a));
    s.shape(p.res.outline(shapeOf(waiting[i].sdk)), c, AVATAR, 0, alpha(background, a));
    p.label(initial(waiting[i].sdk), c.x, c.y, AVATAR * (initialScale(waiting[i].sdk) + 0.03), 800, alpha(foreground, a));
  }
  p.text(text, box.x + PAD + avatars + 7, box.y + height / 2 - h / 2, size, 600, alpha(cs.onSurfaceVariant, a));
}

/** Draws the bin of what failed, in two halves: the back, behind the parcel that goes in, and the front. */
export function bin(s: Scene, front: boolean): void {
  if (binSlide(s.f) <= 0) return;
  const { cs, cam, f } = s;
  const x = stationAt(s.lay, Math.min(f.station, 3));
  const z = BIN_Z;
  const wall = mix(cs.errorContainer, cs.error, 0.18);
  if (!front) {
    s.soft(s.ground(x, FLOOR_Y, z, 1.1, 0.75), alpha(BLACK, 0.2), 12, 6);
    s.slab({ x, y: -0.66, z, w: 1.95, h: 0.08, d: 1.25, color: mix(cs.errorContainer, cs.surfaceContainer, 0.35), radius: 10 });
    s.slab({ x, y: -0.62, z: z + 0.62, w: 1.95, h: 0.5, d: 0.1, color: wall, radius: 7, front: { up: 0.14, down: 0.18 } });
    s.slab({ x: x - 0.97, y: -0.62, z, w: 0.1, h: 0.5, d: 1.25, color: wall, radius: 7, front: { up: 0.14, down: 0.18 } });
    return;
  }
  s.slab({ x: x + 0.97, y: -0.62, z, w: 0.1, h: 0.4, d: 1.25, color: wall, radius: 7, front: { up: 0.14, down: 0.18 } });
  s.slab({ x, y: -0.62, z: z - 0.62, w: 1.95, h: 0.4, d: 0.1, color: wall, radius: 7, front: { up: 0.14, down: 0.18 }, top: { up: 0.1, down: 0 } });
  s.line(cam.at(x - 0.95, -0.22, z - 0.67), cam.at(x + 0.95, -0.22, z - 0.67), 1.2, alpha(WHITE, 0.3));
}

/** The heights of the boards of a bay of the shelf, from the top, and how many tiles the shelf has at the most: three bays of three. */
export const SHELF_BOARDS = [1.0, 0.57, 0.12] as const;
export const MAX_TILES = 9;

/**
 * Where the tile `i` of the shelf stands: in which bay, and on which board. The tile 0 is that of the version that lands; 1 and 2 are
 * the two boards under it, and the next three are the boards of the next bay, from the top.
 */
export function shelfSlot(i: number): { bay: number; board: number } {
  if (i < SHELF_BOARDS.length) return { bay: 0, board: SHELF_BOARDS[i] };
  const j = i - SHELF_BOARDS.length;
  return { bay: 1 + Math.trunc(j / SHELF_BOARDS.length), board: SHELF_BOARDS[j % SHELF_BOARDS.length] };
}

/**
 * Draws the shelf where a version lands, with the versions installed before it and the tile of the one that lands now. It is one bay
 * wide, and wider as the picture is (spreadOf): each bay has three boards and a tile for each, the newest of what is installed on the
 * top board of the first, and the older ones after it, down the first bay, and down the next.
 */
export function shelf(s: Scene): void {
  const { cs, cam, p, f, r } = s;
  const sx = shelfAt(s.lay);
  const bays = 1 + s.lay.bays;
  const end = (bays - 1) * BAY_PITCH;
  s.soft(s.ground(sx + end / 2, FLOOR_Y, 0.4, 1.05 + end / 2, 0.6), alpha(BLACK, 0.2), 12, 6);
  for (let i = 0; i <= bays; i++) {
    s.column({ x: sx - 0.62 + i * BAY_PITCH, y: FLOOR_Y, z: 0.42, w: 0.13, h: 2.0, d: 0.13, color: cs.outlineVariant, radius: 5, front: { up: 0.16, down: 0.12 } });
  }
  // The versions installed before, the newest first, below the one that lands and then on the boards of the next bays.
  const before: Parcel[] = [];
  for (const parcel of f.pipeline.ended) {
    if (parcel.status === "succeeded" && (!f.done || parcel.task !== f.parcel?.task) && before.length < 3 * bays - 1) before.push(parcel);
  }
  // The boards, and what stands on each, from the lowest: a board hides the top of what stands under it, and what stands on it is drawn
  // over it.
  for (let level = SHELF_BOARDS.length - 1; level >= 0; level--) {
    for (let b = 0; b < bays; b++) {
      s.slab({ x: sx + b * BAY_PITCH, y: SHELF_BOARDS[level] - 0.07, z: 0, w: 1.38, h: 0.07, d: 0.95, color: cs.surfaceContainerHighest, radius: 5, front: { up: 0.2, down: 0.2 }, top: { up: 0.22, down: 0 } });
      shelfTile(s, 3 * b + level, before);
    }
  }
  const at = cam.at(sx, 2.0, 0);
  p.chip(s.s.texts.shelf, at.x, at.y - 8, 11 * f.text, cs.surfaceContainer, cs.onSurfaceVariant, r.x, r.x + r.w);
}

/**
 * Draws what stands in the slot `i` of the shelf: the tile of the version that lands, with its badge (the slot 0), one of the versions
 * installed before (`before`, newest first), and, where there is none yet, a footprint of the one that will stand there.
 */
function shelfTile(s: Scene, i: number, before: readonly Parcel[]): void {
  const { cs, cam, p, f, n } = s;
  const { bay, board: y } = shelfSlot(i);
  const x = shelfAt(s.lay) + bay * BAY_PITCH;
  if (i === 0 && f.tile > 0.001 && f.done && f.parcel) {
    const t = f.tile;
    const w = 0.9 + 0.14 * t;
    const h = 0.44 * Math.min(Math.max(t * 1.4, 0.4), 1.15);
    const lift = tileLift(s, 0, x, 1.0 + h / 2);
    s.slab({ x, y: 1.0 + lift, z: -0.05, w, h, d: 0.68, color: cs.primaryFixedDim, radius: 10, front: { up: 0.18, down: 0.14 }, top: { up: 0.16, down: 0 } });
    // The version on its face, and the badge on its corner with the glints that come and go around it.
    const at = cam.at(x, 1.0 + lift + h / 2, -0.39);
    const letters = Math.min(Math.max(cam.scale * 0.19, 9), 12) * f.text;
    const room = cam.at(x + w / 2, 1.0 + h / 2, -0.39).x - cam.at(x - w / 2, 1.0 + h / 2, -0.39).x;
    p.label(fitted(p, f.parcel.version, letters, 800, room), at.x, at.y, letters, 800, cs.onPrimaryFixed);
    const badge = cam.at(x + 0.55, 1.0 + lift + h + 0.06, -0.4);
    const size = Math.min(Math.max(cam.scale * 0.4, 16), 26) * t;
    s.shape(p.res.outline(SHAPE.sunny), badge, size, 0, cs.tertiary);
    p.icon("#i-check-fill", badge.x, badge.y, size * 0.7, cs.onTertiary);
    sparkles(s, badge, size, lift);
  } else if (i === 0) {
    // Where the version that lands will stand, a footprint of it on the top board.
    s.face(alpha(cs.outlineVariant, 0.22), 6, cam.at(x - 0.45, y, -0.38), cam.at(x + 0.45, y, -0.38), cam.at(x - 0.45, y, 0.28));
  } else if (i - 1 < before.length) {
    const parcel = before[i - 1];
    // A tile rises into its place, and shows, as the room comes in, each a little after the one before.
    const pop = entry(SPRINGS.fastSpatial, n.age, 0.45 + 0.08 * (i - 1));
    const appear = Math.min(pop, 1);
    const lift = tileLift(s, i, x, y + 0.14) + (pop - 1) * 0.14;
    const color = alpha(mix(cs.surfaceContainerHighest, cs.outlineVariant, 0.35), appear);
    s.slab({ x, y: y + lift, z: -0.05, w: 1.0, h: 0.28, d: 0.66, color, radius: 7, front: { up: 0.16, down: 0.16 }, top: { up: 0.14, down: 0 } });
    // A little below the middle, and the shape of the plugin before it.
    const at = cam.at(x + 0.1, y + lift + 0.11, -0.38);
    const size = Math.min(Math.max(cam.scale * 0.17, 8), 11) * f.text;
    const room = cam.at(x + 0.5, y + 0.11, -0.38).x - cam.at(x - 0.3, y + 0.11, -0.38).x;
    p.label(fitted(p, parcel.version, size, 700, room), at.x, at.y, size, 700, alpha(cs.onSurfaceVariant, appear));
    const { background } = avatarColors(cs, parcel.sdk);
    const mark = cam.at(x - 0.34, y + lift + 0.12, -0.38);
    s.shape(p.res.outline(shapeOf(parcel.sdk)), mark, Math.min(cam.scale * 0.2, 10.5), 0, alpha(background, appear));
  } else {
    // Where the next versions will stand, a footprint of each on its board.
    s.face(alpha(cs.outlineVariant, 0.2), 6, cam.at(x - 0.45, y, -0.32), cam.at(x + 0.45, y, -0.32), cam.at(x - 0.45, y, 0.26));
  }
}

/**
 * The four glints around the badge of the version that landed, on the side of it that is away from its tile (above it and to its
 * right: the badge is at the corner of the tile, and a glint on the other side would lie on the version): each swells and shrinks on
 * its own beat, and at rest they are small and still. `_lift`, how far the tile has lifted, is given as the desktop gives it, and not
 * read there either.
 */
export function sparkles(s: Scene, at: Point, size: number, _lift: number): void {
  if (!detail("sparkles")) return;
  const { n } = s;
  for (let i = 0; i < 4; i++) {
    const c = glint(i, at, size);
    const k = 0.55 + 0.45 * swing(n.ph, 0.6 + 0.25 * hash01(i, 52), hash01(i, 53)) * n.e;
    const arm = (2 + 3 * k) * (0.8 + 0.4 * hash01(i, 54));
    const color = alpha(WHITE, 0.55 + 0.4 * k);
    s.line({ x: c.x - arm, y: c.y }, { x: c.x + arm, y: c.y }, 1.2, color);
    s.line({ x: c.x, y: c.y - arm }, { x: c.x, y: c.y + arm }, 1.2, color);
  }
}

/** Where the glint `i` of the badge at `at`, of the size `size`, is: on an arc from above it to its right, and none below it on the side of the tile. */
export function glint(i: number, at: Point, size: number): Point {
  const a = i * 0.75 - 2.3;
  const d = size * (0.85 + 0.25 * hash01(i, 51));
  return { x: at.x + Math.cos(a) * d, y: at.y + Math.sin(a) * d * 0.8 };
}
