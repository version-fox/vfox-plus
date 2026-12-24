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

// The room around the belt of a wide picture, the same as the desktop's (mygo/ui/picture/conveyor_room.go): what hangs and stands in
// the space that the width gives it between the stations and at its two ends, which a narrow picture has no room for. Lamps hang from
// the ceiling on cords, lit as the picture rests; a hatch with a curtain of strips is in the wall behind the tray, with crates by it,
// and crates stand by the shelf; a rail runs along the wall and tape along the floor. None of it says anything of the installation:
// it is the room, still at rest, and what hangs in it sways as far as the picture is awake and the pointer lets it. Each piece is
// drawn where its whole width is in the picture.

import type { Point } from "./camera";
import { alpha, BLACK, mix, shade, WHITE } from "./color";
import { BAY_PITCH, queueAt, shelfAt, stationAt } from "./conveyor-model";
import { detail, entry, entryImpulse, hash01, swing } from "./conveyor-motion";
import { FLOOR_Y, WALL_Z, type Scene } from "./conveyor-scene";
import { SPRINGS } from "./spring";

/** How far apart two landmarks of the belt are, in units, at the least, for a lamp to hang between them: closer, it would hang over the signs and the names of the stations. */
const PENDANT_GAP = 3.0;

/** What the lamps of the ceiling hang between: the tray, the four stations and the middle of the shelf. */
function landmarks(s: Scene): number[] {
  const l = s.lay;
  return [queueAt(l), stationAt(l, 0), stationAt(l, 1), stationAt(l, 2), stationAt(l, 3), shelfAt(l) + (l.bays * BAY_PITCH) / 2];
}

/**
 * How bright a lamp of the ceiling shines, from 0 to 1.4: it shines as the picture rests, breathes a little as it is awake, surges as
 * a version lands and goes out as an installation fails. They are lit one after the other, from the left, as the room comes in.
 */
function lampLight(s: Scene, i: number): number {
  const { n } = s;
  const light = Math.max(0.9 + 0.1 * swing(n.ph, 0.5 + 0.1 * hash01(i, 94), hash01(i, 95)) * n.e + 0.5 * n.flash - 0.95 * n.dip, 0.02);
  return light * entry(SPRINGS.fastSpatial, n.age, 0.1 + 0.09 * i);
}

/** The lamps that hang from the ceiling on cords between the stations, where there is room for them. */
export function pendants(s: Scene): void {
  if (!detail("pendants")) return;
  const marks = landmarks(s);
  for (let i = 0; i < 5; i++) {
    if (marks[i + 1] - marks[i] >= PENDANT_GAP) pendant(s, i, (marks[i] + marks[i + 1]) / 2);
  }
}

/** Lamp `i`, hung at `x` along the belt: its cord, which sways as the picture is awake and which the pointer pushes aside, its shade, and the light that it gives the wall. */
function pendant(s: Scene, i: number, x: number): void {
  const { cs, cam, r, n } = s;
  const top: Point = { x: cam.at(x, 0, WALL_Z - 0.9).x, y: r.y - 2 };
  const length = r.h * (0.1 + 0.07 * hash01(i, 91));
  let sway = swing(n.ph, 0.21 + 0.03 * hash01(i, 92), hash01(i, 93)) * length * 0.1 * n.e;
  // A lamp is set swinging as it is lit, and settles on its cord.
  sway += entryImpulse(SPRINGS.slowSpatial, n.age, 0.1 + 0.09 * i) * length * 0.14;
  const at = s.repel({ x: top.x + sway, y: r.y + length }, 80, 16);
  if (at.x < r.x + 20 || at.x > r.x + r.w - 20) return;
  const level = lampLight(s, i);
  const light = mix(s.warm(), cs.primaryFixedDim, 0.45);
  // The light that it gives the wall: a halo, and a column of light under it that fades out to its sides and down.
  s.glow({ x: at.x, y: at.y + 8 }, 54, alpha(light, 0.66 * level));
  s.soft({ x: at.x - 9, y: at.y + 8, w: 18, h: r.h * 0.3 }, alpha(light, 0.12 * level), 26, 7);
  // The cord, the shade that is lit from under it, and the bulb.
  const body = mix(cs.outlineVariant, cs.surfaceContainerHighest, 0.3);
  s.line(top, { x: at.x, y: at.y - 1 }, 1.3, alpha(cs.outline, 0.6));
  s.gradient({ x: at.x - 13, y: at.y - 3, w: 26, h: 14 }, mix(body, WHITE, 0.35), shade(body, 0.12), 180, 7);
  s.dot({ x: at.x, y: at.y + 11 }, 4.6, alpha(mix(light, WHITE, 0.7), Math.min(level, 1)));
  s.dot({ x: at.x - 6.5, y: at.y + 1 }, 1.4, alpha(WHITE, 0.55));
}

/** How wide the hatch in the wall behind the tray is, in units, how high, and how many strips its curtain has. */
const HATCH_ROOM = 1.5;
const HATCH_HEIGHT = 1.9;
const HATCH_STRIPS = 8;

/** The opening in the wall behind the tray, where the installations come from: a curtain of strips hangs in it, and sways as the picture is awake. */
export function hatch(s: Scene): void {
  if (!detail("room")) return;
  const { cs, cam, r, n } = s;
  const x = queueAt(s.lay) - 2.1;
  const left = cam.at(x - HATCH_ROOM / 2, FLOOR_Y, WALL_Z - 0.02);
  const right = cam.at(x + HATCH_ROOM / 2, FLOOR_Y, WALL_Z - 0.02);
  if (left.x < r.x + 6 || right.x > r.x + r.w - 6) return;
  const topL = cam.at(x - HATCH_ROOM / 2, FLOOR_Y + HATCH_HEIGHT, WALL_Z - 0.02);
  const topR = cam.at(x + HATCH_ROOM / 2, FLOOR_Y + HATCH_HEIGHT, WALL_Z - 0.02);
  // The opening, with a frame of the colour of the posts, and the light of the room beyond it, which the curtain lets through.
  const frame = mix(cs.outlineVariant, cs.surfaceContainerHighest, 0.45);
  s.face(frame, 4, { x: topL.x - 5, y: topL.y - 5 }, { x: topR.x + 5, y: topR.y - 5 }, { x: left.x - 5, y: left.y });
  const beyond = mix(s.warm(), cs.surfaceContainerHigh, 0.5);
  s.faceFade(mix(beyond, WHITE, 0.3), shade(beyond, 0.1), 3, topL, topR, left);
  // The strips: each on its own beat, hung from the top and swinging at the bottom.
  const pitch = HATCH_ROOM / HATCH_STRIPS;
  const strip = mix(cs.primaryContainer, cs.surfaceContainerHighest, 0.4);
  for (let i = 0; i < HATCH_STRIPS; i++) {
    const sway = swing(n.ph, 0.25 + 0.03 * (i % 3), 0.13 * i) * 0.06 * n.e;
    const x0 = x - HATCH_ROOM / 2 + pitch * i + 0.03;
    const a = cam.at(x0, FLOOR_Y + HATCH_HEIGHT - 0.05, WALL_Z - 0.05);
    const b = cam.at(x0 + pitch * 0.8, FLOOR_Y + HATCH_HEIGHT - 0.05, WALL_Z - 0.05);
    const d = cam.at(x0 + sway, FLOOR_Y + 0.1, WALL_Z - 0.05);
    s.faceFade(alpha(strip, 0.62), alpha(strip, 0.34), 2, a, b, d);
  }
  // The bar that the curtain hangs from.
  s.line({ x: topL.x - 1, y: topL.y + 2 }, { x: topR.x + 1, y: topR.y + 2 }, 3, shade(frame, 0.12));
}

/** A crate of the floor of the room: a box with two boards across its face. */
function crate(s: Scene, x: number, z: number, w: number, h: number, d: number, y: number): void {
  const { cs, cam } = s;
  const color = mix(cs.secondaryContainer, cs.surfaceContainerHighest, 0.45);
  if (y <= FLOOR_Y + 1e-6) s.soft(s.ground(x, FLOOR_Y, z, w * 0.62, d * 0.5), alpha(BLACK, 0.2), 8, 5);
  s.slab({ x, y, z, w, h, d, color, radius: 7, front: { up: 0.12, down: 0.14 }, top: { up: 0.1, down: 0 } });
  const front = z - d / 2;
  const board = alpha(shade(color, 0.12), 0.6);
  for (const k of [0.3, 0.7]) s.line(cam.at(x - w / 2 + 0.05, y + h * k, front), cam.at(x + w / 2 - 0.05, y + h * k, front), 1.4, board);
}

/** The crates by the hatch and by the shelf: three at the one, two at the other, where the picture is wide enough to show them. */
export function crates(s: Scene): void {
  if (!detail("room")) return;
  const { r } = s;
  const left = queueAt(s.lay) - 0.95;
  const end = shelfAt(s.lay) + s.lay.bays * BAY_PITCH + 1.4;
  if (left - 1.1 > s.worldX(r.x + 6, 0.3)) {
    crate(s, left, 0.55, 0.9, 0.6, 0.8, FLOOR_Y);
    crate(s, left - 0.62, 0.15, 0.8, 0.52, 0.75, FLOOR_Y);
    crate(s, left - 0.3, 0.4, 0.74, 0.5, 0.7, FLOOR_Y + 0.6);
  }
  if (end + 0.7 < s.worldX(r.x + r.w - 6, 0.3)) {
    crate(s, end, 0.3, 0.85, 0.56, 0.8, FLOOR_Y);
    crate(s, end + 0.1, 0.3, 0.7, 0.48, 0.7, FLOOR_Y + 0.56);
  }
}

/** The tape that marks the walk on the floor in front of the belt: dashes of the colour of the theme, as far as the picture reaches to its sides. */
export function tape(s: Scene): void {
  if (!detail("walk")) return;
  const { cs, cam, r } = s;
  const color = alpha(cs.tertiary, 0.3);
  const first = Math.floor(s.worldX(r.x - 4, -1.85) / 1.1) * 1.1;
  for (let x = first; x < s.worldX(r.x + r.w + 4, -1.85); x += 1.1) {
    s.face(color, 1.5, cam.at(x, FLOOR_Y, -1.79), cam.at(x + 0.6, FLOOR_Y, -1.79), cam.at(x, FLOOR_Y, -1.91));
  }
}

/** The rail that runs along the wall at the height of a hand: a band that is a little darker than the wall under it, with a line of light on its top edge, which gives the wall its height. */
export function rail(s: Scene, horizon: number): void {
  if (!detail("walk")) return;
  const { cs, p, r } = s;
  const height = (horizon - r.y) * 0.2;
  p.fill({ x: r.x, y: horizon - height, w: r.w, h: height }, alpha(cs.outlineVariant, 0.09));
  p.fill({ x: r.x, y: horizon - height, w: r.w, h: 1.5 }, alpha(WHITE, 0.1));
  p.fill({ x: r.x, y: horizon - height + 1.5, w: r.w, h: 2 }, alpha(BLACK, 0.05));
}
