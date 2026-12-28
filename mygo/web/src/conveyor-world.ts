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

// The room of the conveyor, the same as the desktop's (mygo/ui/picture/conveyor_world.go): its walls and floor as one soft backdrop,
// the beam of light that falls through it with the dust that hangs in it, the floor with its tiles and the shadows of what stands
// on it, and the belt with its rollers. Everything that moves by itself here moves by the energy and the phase of the clock, and
// hangs where it was drawn at rest.

import type { Point } from "./camera";
import { alpha, BLACK, css, mix, shade, WHITE } from "./color";
import { NARROW } from "./camera";
import { detail, fract, hash01, hump, swing, TWO_PI } from "./conveyor-motion";
import { hatch, pendants, rail } from "./conveyor-room";
import { FLOOR_Y, type Scene } from "./conveyor-scene";
import { SHAPE, type Cubic } from "./shapes";

/** How many motes hang in the beam of light. */
const DUST_COUNT = 16;

/**
 * The beam of light falls from the top of the picture to its right: where it starts, as a part of the width of the picture, how wide
 * it is, and how far it leans, as a part of the height.
 */
const BEAM_FROM = 0.16;
const BEAM_WIDTH = 0.17;
const BEAM_LEAN = 0.62;

/** The pitch of the slats of the belt, in units of the world. */
export const BELT_PITCH = 0.33;

/** About how far apart the legs of the belt stand, in units. */
const LEG_PITCH = 2.14;

/**
 * How dark the shadow of the belt is under it, at the most, as a share of black: `soft` makes it a half as dark again on a light room,
 * so that it shows on one, and it adds up to 8 % there.
 */
const BELT_SHADOW = 0.05;

/** How thick, in px, the edge of the side of the belt is where it catches the light. */
const EDGE_WIDTH = 1.3;

/**
 * Where the legs of the belt stand, along it: as far apart as LEG_PITCH comes to over the length of the belt, the first and the last
 * in from its ends.
 */
export function legs(s: Scene): number[] {
  const from = s.lay.from + 0.35;
  const to = s.lay.to - 0.4;
  const count = Math.round((to - from) / LEG_PITCH) + 1;
  return Array.from({ length: count }, (_, i) => from + ((to - from) * i) / (count - 1));
}

/**
 * Paints the walls and the floor as one backdrop that is lit from above, with a soft horizon between them, and the light of the
 * room: a pool on the floor where the belt runs and the window of light that falls on it.
 */
export function backdrop(s: Scene): void {
  const { cs, p, r } = s;
  const horizon = s.horizon();
  s.vband({ x: r.x, y: r.y, w: r.w, h: horizon - r.y }, shade(cs.surfaceContainerLow, 0.07), mix(cs.surfaceContainerLow, cs.surfaceContainerHigh, 0.35));
  s.vband({ x: r.x, y: horizon, w: r.w, h: r.y + r.h - horizon }, mix(cs.surfaceContainer, cs.surfaceContainerHighest, 0.3), shade(cs.surfaceContainerLow, 0.1));
  // The line where the wall meets the floor: a light edge over a soft shadow.
  p.fill({ x: r.x, y: horizon - 1, w: r.w, h: 1 }, alpha(WHITE, 0.06));
  p.fill({ x: r.x, y: horizon, w: r.w, h: 6 }, alpha(BLACK, 0.1));
  // The seams of the panels of the wall, which give the room its size and slide as the view turns.
  const spacing = (120 * s.cam.scale) / 60;
  const shift = s.parallax(1.2);
  const seam = alpha(cs.outlineVariant, 0.1);
  for (let x = r.x + (shift % spacing) - spacing; x < r.x + r.w; x += spacing) p.fill({ x, y: r.y, w: 1.5, h: horizon - r.y }, seam);
  decals(s, horizon);
  rail(s, horizon);
  hatch(s);
  beam(s);
  // The pool of light on the floor, under the belt: layers of light, which fade to the floor.
  s.soft(s.ground((s.lay.from + s.lay.to) / 2 + 0.2, FLOOR_Y, -0.1, (s.lay.to - s.lay.from) * 0.645, 1.3), alpha(s.warm(), 0.11), 44, 8);
  pendants(s);
}

/** The window of light that falls through the room, and the dust in it. */
function beam(s: Scene): void {
  if (!detail("beam")) return;
  const { cs, r, n, ctx } = s;
  let light = s.warm();
  let strength = 0.2;
  if (!s.dark) {
    // On a light wall the light is white, and it takes more of it to show.
    light = mix(light, WHITE, 0.7);
    strength = 0.6;
  }
  // The light of the window swells with the room where a version landed, and fails with its lamps where one failed.
  strength *= Math.max(1 + 0.3 * n.attn + 0.8 * n.flash - 0.7 * n.dip, 0.2);
  const shift = s.parallax(2.4);
  let x0 = r.x + r.w * BEAM_FROM + shift;
  let w = r.w * BEAM_WIDTH;
  // Narrow pictures keep the beam inside them.
  if (r.w < NARROW) {
    x0 = r.x + r.w * 0.08 + shift;
    w = r.w * 0.3;
  }
  const h = r.h * 0.95;
  const lean = h * BEAM_LEAN;
  // Two layers, a wide faint one and a core, each fading as it falls, by the square of how far it has to go.
  [1.18, 0.62].forEach((k, i) => {
    const a = strength * (0.55 + 0.45 * i);
    const half = (w * k) / 2;
    const mid = x0 + w / 2;
    const gradient = ctx.createLinearGradient(0, r.y, 0, r.y + h);
    for (let step = 0; step <= 6; step++) {
      const fade = 1 - step / 6;
      gradient.addColorStop(step / 6, css(alpha(light, a * fade * fade)));
    }
    s.p.roundedPolygonPath(
      [
        { x: mid - half, y: r.y },
        { x: mid + half, y: r.y },
        { x: mid + half + lean, y: r.y + h },
        { x: mid - half + lean, y: r.y + h },
      ],
      0,
    );
    ctx.fillStyle = gradient;
    ctx.fill();
  });
  // The window's light on the floor: panes of light that follow the beam.
  const pane = cs.primaryFixedDim;
  const at = { x: x0 + w / 2 + lean * 0.92, y: r.y + h * 0.9 };
  const pw = w * 0.62;
  const ph = r.h * 0.075;
  for (let i = 0; i < 2; i++) {
    const ox = at.x - pw / 2 + i * pw * 0.56 - ph * 0.5;
    s.face(alpha(pane, strength * 0.26), 3, { x: ox, y: at.y }, { x: ox + pw * 0.5, y: at.y }, { x: ox + ph * 0.9, y: at.y + ph });
  }
  // The dust that hangs in the beam. Each mote has a track of its own, which it swims along as far as the picture is awake, and
  // that the pointer drives it off.
  for (let i = 0; i < DUST_COUNT; i++) {
    const u = hash01(i, 11);
    const v = hash01(i, 12);
    const homeX = x0 + w * (0.1 + 0.8 * u) + lean * v * 0.95 + (v - 0.5) * w * 0.2;
    const homeY = r.y + 4 + h * v * 0.92;
    const amp = 3 + 7 * hash01(i, 13);
    const dx = swing(n.ph, 0.11 + 0.09 * hash01(i, 14), hash01(i, 15)) * amp * n.e;
    const dy = swing(n.ph, 0.08 + 0.07 * hash01(i, 16), hash01(i, 17)) * amp * 0.8 * n.e;
    const mote = s.repel({ x: homeX + dx, y: homeY + dy }, 64, 26);
    const size = 0.9 + 1.5 * hash01(i, 18);
    const twinkle = 0.7 + 0.3 * swing(n.ph, 0.35 + 0.2 * hash01(i, 19), hash01(i, 20)) * n.e;
    const opacity = (0.28 + 0.42 * hash01(i, 21)) * twinkle;
    s.glow(mote, size * 4.5, alpha(light, 0.14 * twinkle));
    s.dot(mote, size, alpha(mix(WHITE, light, 0.4), opacity));
  }
}

/** The tiles of the floor and the shadows of the belt and of what stands under it. */
export function floorDetails(s: Scene): void {
  if (!detail("floor")) return;
  const { cs, cam, p, r } = s;
  const { from, to } = s.lay;
  // The tiles: a point of light at each corner of the floor, as far as the picture reaches to its sides.
  const color = alpha(cs.outline, 0.15);
  const first = Math.floor(s.worldX(r.x - 8, 0) / 0.8) * 0.8;
  const last = s.worldX(r.x + r.w + 8, 0);
  for (let x = first; x <= last; x += 0.8) {
    for (let z = -2.2; z <= 1.6; z += 0.8) {
      const at = cam.at(x, FLOOR_Y, z);
      p.fill({ x: at.x - 1.3, y: at.y - 0.8, w: 2.6, h: 1.6 }, color, 0.8);
    }
  }
  // The shadow of the belt on the floor, long and soft, and darker under it than at its edges: a few layers of the same ellipse, each
  // smaller than the one before, which add up to at most BELT_SHADOW where they all lie and fade with the distance from the belt, so
  // that no edge of it shows.
  s.soft(s.ground((from + to) / 2 + 0.02, FLOOR_Y, 0.1, (to - from) / 2 - 0.05, 0.55), alpha(BLACK, BELT_SHADOW), 34, 7);
  // The shadows of its legs.
  for (const x of legs(s)) s.soft(s.ground(x, FLOOR_Y, 0, 0.16, 0.42), alpha(BLACK, 0.16), 3, 2);
}

/** The belt with its legs, its metal side, its slats that move as far as the parcel does, its rails and the rollers at its ends. */
export function belt(s: Scene): void {
  const { cs, cam, n } = s;
  const { from, to } = s.lay;
  const mid = (from + to) / 2 + 0.02;
  for (const x of legs(s)) {
    for (const z of [0.45, -0.45]) s.column({ x, y: FLOOR_Y, z, w: 0.16, h: 0.72, d: 0.14, color: cs.outlineVariant, radius: 5, front: { up: 0.12, down: 0.1 } });
  }
  const metal = mix(cs.surfaceContainerHighest, WHITE, 0.1);
  s.slab({ x: mid, y: 0.02, z: 0, w: to - from + 0.1, h: 0.17, d: 1.3, color: metal, radius: 10, front: { up: 0.2, down: 0.2 }, top: { up: 0.05, down: 0.05 } });
  // The rivets along its side, each with a spot of light.
  for (let x = from + 0.2; x < to - 0.05; x += 0.6) {
    const at = cam.at(x, 0.105, -0.652);
    s.dot(at, 1.5, alpha(cs.outline, 0.5));
    s.dot({ x: at.x - 0.4, y: at.y - 0.5 }, 0.7, alpha(WHITE, 0.5));
  }
  // The slats move as far as the parcel does.
  let offset = n.x % BELT_PITCH;
  if (offset < 0) offset += BELT_PITCH;
  // The dark of the gaps between the slats, which the slats lie on.
  s.face(shade(mix(cs.surfaceContainerHigh, cs.outline, 0.3), 0.1), 4, cam.at(from, 0.195, 0.54), cam.at(to, 0.195, 0.54), cam.at(from, 0.195, -0.54));
  const slat = mix(cs.surfaceContainerHigh, cs.surface, 0.3);
  for (let x = from + offset; x < to - 0.05; x += BELT_PITCH) {
    s.face(slat, 3, cam.at(x, 0.2, 0.54), cam.at(Math.min(x + 0.25, to), 0.2, 0.54), cam.at(x, 0.2, -0.54));
  }
  const edge = mix(cs.outlineVariant, cs.outline, 0.35);
  for (const z of [-0.65, 0.65]) {
    s.slab({ x: mid, y: 0.12, z, w: to - from + 0.25, h: 0.1, d: 0.08, color: edge, radius: 5, front: { up: 0.25, down: 0.15 }, top: { up: 0.3, down: 0 } });
  }
  rollers(s);
  sheen(s);
}

/** The drums at the ends of the belt, which turn as far as the belt goes. */
function rollers(s: Scene): void {
  if (!detail("rollers")) return;
  const { cs, cam, n } = s;
  for (const x of [s.lay.from - 0.01, s.lay.to + 0.07]) {
    const at = cam.at(x, 0.11, -0.7);
    const r = cam.scale * 0.2;
    s.dot({ x: at.x, y: at.y + 2 }, r * 1.05, alpha(BLACK, 0.22));
    s.gradient({ x: at.x - r, y: at.y - r, w: 2 * r, h: 2 * r }, mix(cs.surfaceContainerHighest, WHITE, 0.25), mix(cs.surfaceContainerHigh, BLACK, 0.2), 160, r);
    const angle = n.x * 3.4;
    for (let k = 0; k < 6; k++) {
      const a = angle + (k * Math.PI) / 3;
      s.dot({ x: at.x + Math.cos(a) * r * 0.62, y: at.y + Math.sin(a) * r * 0.62 }, r * 0.13, alpha(cs.outline, 0.6));
    }
    s.dot(at, r * 0.22, alpha(cs.outline, 0.9));
    s.dot({ x: at.x - r * 0.08, y: at.y - r * 0.1 }, r * 0.08, alpha(WHITE, 0.7));
  }
}

/**
 * The light that slides along the belt as it is awake: a pane of light on its slats, which is not there where the picture rests,
 * and the edge of its side, which catches the light always.
 */
function sheen(s: Scene): void {
  if (!detail("sheen")) return;
  const { cam, n } = s;
  const { from, to } = s.lay;
  // The edge is a line along the belt: the desktop draws it in pieces, since a bar that slants across the whole belt is painted over
  // every pixel of the box that holds it there, and a canvas strokes the line as it is.
  s.line(cam.at(from + 0.05, 0.19, -0.645), cam.at(to, 0.19, -0.645), EDGE_WIDTH, alpha(WHITE, 0.34));
  if (n.e <= 0.01) return;
  // The pane crosses the belt at a pace that does not depend on how long it is: a cycle is as long as the belt takes to cross at 0.16
  // of 8.8 units a phase.
  const length = to - from - 0.5;
  const u = fract((n.ph * 0.16 * 8.8) / length);
  const x = from + 0.35 + u * length;
  const a = n.e * 0.2 * hump(u, 0, 1);
  const w = 0.5;
  s.face(alpha(s.warm(), a), 6, cam.at(x, 0.205, 0.54), cam.at(x + w, 0.205, 0.54), cam.at(x - 0.3, 0.205, -0.54));
}

/** The outline of a circle in the unit square, as four curves. */
export function circle(): Cubic[] {
  const k = 0.5523 * 0.5;
  return [
    [1, 0.5, 1, 0.5 + k, 0.5 + k, 1, 0.5, 1],
    [0.5, 1, 0.5 - k, 1, 0, 0.5 + k, 0, 0.5],
    [0, 0.5, 0, 0.5 - k, 0.5 - k, 0, 0.5, 0],
    [0.5, 0, 0.5 + k, 0, 1, 0.5 - k, 1, 0.5],
  ];
}

/** The outline of a cookie of `sides` scallops in the unit square: a circle whose radius swells and ebbs, as smooth curves. */
export function cookie(sides: number, depth: number): Cubic[] {
  const steps = sides * 4;
  const points: Point[] = [];
  for (let i = 0; i < steps; i++) {
    const angle = (i / steps) * TWO_PI - Math.PI / 2;
    const radius = 0.5 * (1 - depth + depth * Math.cos(sides * (angle + Math.PI / 2)));
    points.push({ x: 0.5 + Math.cos(angle) * radius, y: 0.5 + Math.sin(angle) * radius });
  }
  return points.map((p0, i) => {
    const pm = points[(i + steps - 1) % steps];
    const p1 = points[(i + 1) % steps];
    const p2 = points[(i + 2) % steps];
    return [p0.x, p0.y, p0.x + (p1.x - pm.x) / 6, p0.y + (p1.y - pm.y) / 6, p1.x - (p2.x - p0.x) / 6, p1.y - (p2.y - p0.y) / 6, p1.x, p1.y];
  });
}

let cookie12: Cubic[] | null = null;
let round: Cubic[] | null = null;

/**
 * The large soft shapes on the wall, the shapes of Material 3 Expressive as the decoration of the room, in the colours of the theme:
 * each is at a depth of its own, so that the view turns past them at a speed of its own and the pointer leans them away, and each
 * sways a little as the picture is awake. `outline` is the shape of the avatars that it has, or its own where the page has none.
 */
const DECALS: { fx: number; fy: number; size: number; turn: number; depth: number; outline: (s: Scene) => readonly Cubic[] }[] = [
  { fx: 0.05, fy: 0.38, size: 124, turn: 0.3, depth: 0.9, outline: () => (cookie12 ??= cookie(12, 0.12)) },
  { fx: 0.93, fy: 0.3, size: 104, turn: 0.1, depth: 1.25, outline: (s) => s.p.res.outline(SHAPE.sunny) },
  { fx: 0.23, fy: 0.78, size: 66, turn: 0.5, depth: 0.7, outline: (s) => s.p.res.outline(SHAPE.clover4) },
  { fx: 0.82, fy: 0.76, size: 78, turn: 0.2, depth: 0.6, outline: (s) => s.p.res.outline(SHAPE.softBurst) },
  { fx: 0.6, fy: 0.16, size: 54, turn: 0, depth: 1.5, outline: () => (round ??= circle()) },
];

function decals(s: Scene, horizon: number): void {
  if (!detail("decals")) return;
  const { cs, r, n } = s;
  const scale = Math.min(Math.max(r.w / 900, 0.5), 1);
  const color = alpha(mix(cs.primaryContainer, cs.surfaceContainerHigh, 0.55), 0.3);
  DECALS.forEach((d, i) => {
    const at = { x: r.x + r.w * d.fx + s.parallax(d.depth), y: r.y + (horizon - r.y) * d.fy };
    at.y += -(n.gaze.y - horizon / 2) * 0.03 * d.depth * n.pres + swing(n.ph, 0.07 + 0.02 * i, i / 5) * 3 * n.e;
    // The shapes on the wall swell a little with the light of the room where a version landed.
    s.p.shape(d.outline(s), at.x, at.y, d.size * scale * (1 + 0.07 * n.flash), d.turn, color);
  });
}
