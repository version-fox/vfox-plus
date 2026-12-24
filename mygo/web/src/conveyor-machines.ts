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

// The machines of the conveyor, the same as the desktop's (mygo/ui/picture/conveyor_machines.go): the four gantries of its stations,
// each with the mechanism of its stage (a magnifier that searches, a funnel that fills, a stamp that checks, a claw that opens), its
// lamp and its gears, and, drawn with them from the back, the shelf where a version lands (conveyor-shelf.ts). Each mechanism has
// its own motion: what a station does while it runs is a cycle of the phase of the clock, which stops as the picture rests, and
// what it did when it finished is the spring that its state is on.

import { smooth } from "./activity-model";
import type { Point } from "./camera";
import { alpha, BLACK, mix, shade, WHITE, type Color } from "./color";
import type { Gloss } from "./conveyor-gfx";
import { BADGE_DX, BELT_Y, HEAD_Y, stationAt } from "./conveyor-model";
import { blink, detail, entry, entryImpulse, fract, hash01, hump, lerp, stampLift, STAMP_REST, swing, TWO_PI } from "./conveyor-motion";
import { FLOOR_Y, type Scene } from "./conveyor-scene";
import { shelf } from "./conveyor-shelf";
import { cookie } from "./conveyor-world";
import { SHAPE, type Cubic } from "./shapes";
import { SPRINGS } from "./spring";

/** The material of a face, as the desktop writes it: how much lighter its top is and how much darker its bottom. */
const gloss = (up: number, down: number): Gloss => ({ up, down });

/** The shape of the big gear: a cookie of twelve sides (the page has the shapes of the avatars only, which have none), made once. */
let cogOutline: Cubic[] | null = null;

/**
 * The shadows that the feet of the gantries give the floor behind the belt. They fall under the belt on the screen, and the belt, which
 * is nearer, hides what of them it lies over: they are drawn before it, as the floor is, and not with the gantries, which had them lie
 * over the near rail of the belt as dark patches.
 */
export function gantryShadows(s: Scene): void {
  for (let k = 0; k < 4; k++) {
    s.soft(s.ground(stationAt(s.lay, k) + 0.72, FLOOR_Y, 0.86, 0.32, 0.26), alpha(BLACK, 0.26), 5, 2);
  }
}

/** Draws the gantries of the stations and the shelf, from the back. */
export function stations(s: Scene): void {
  // The farthest first. The shelf, which is the fifth, is to the right of the stations: the farthest of them where the view looks
  // from the left (a yaw below 0, as it rests), and the nearest where it looks from the right.
  const order = s.sinY > 0 ? [0, 1, 2, 3, 4] : [4, 3, 2, 1, 0];
  for (const i of order) {
    if (i === 4) shelf(s);
    else gantry(s, i);
  }
}

/**
 * The colour of the frame and of the lens of a station by what it does: grey while it waits, the colour of the theme while it runs,
 * and the colours of what it did once it is over.
 */
export function tone(s: Scene, k: number): Color {
  const { cs, f } = s;
  return mix(mix(mix(cs.outlineVariant, cs.primary, f.on[k]), cs.tertiary, f.over[k] * 0.55), cs.error, f.bad[k]);
}

/**
 * How bright the lamp of station k shines, from 0 to 1: that of a stage that runs blinks in a code of its own, one of a stage that
 * is over shines steadily and one that failed pulses, and each has the little breath that the energy lets it have.
 */
export function lampLevel(s: Scene, k: number): number {
  const { f, n } = s;
  const on = f.on[k];
  const over = f.over[k];
  const bad = f.bad[k];
  const u = fract(n.ph * 0.8 + 0.27 * k);
  let level = 0.14 + on * (0.86 * blink(u) * n.e);
  level = Math.max(level, over * (0.84 + 0.16 * swing(n.ph, 0.45, 0.13 * k) * n.e + 0.3 * n.flash));
  level = Math.max(level, bad * (0.82 + 0.18 * swing(n.ph, 2.4, 0.2 * k) * n.e));
  // The lamps go out with the lights of the room where an installation failed, the one that jammed least of all.
  level *= 1 - n.dip * (0.9 - 0.5 * bad);
  // And they are lit one after the other as the room comes in, each flaring a little as it is.
  level *= entry(SPRINGS.fastSpatial, n.age, 0.14 + 0.1 * k);
  return Math.min(Math.max(level, 0), 1.2);
}

/** Draws station k: its frame, its lamp and its gears, and its mechanism over the belt. */
export function gantry(s: Scene, k: number): void {
  const { cs, cam, f, n } = s;
  const x = stationAt(s.lay, k);
  const on = f.on[k];
  const color = tone(s, k);
  const frame = mix(mix(cs.outline, cs.surfaceContainerHighest, 0.5), color, 0.35);
  const post = gloss(0.2, 0.16);
  // Its feet on the frame of the belt (the shadow that they give the floor is drawn before the belt: gantryShadows).
  s.column({ x: x + 0.72, y: 0.05, z: 0.86, w: 0.17, h: HEAD_Y + 0.12, d: 0.17, color: frame, radius: 7, front: post });
  s.slab({ x: x + 0.36, y: HEAD_Y + 0.04, z: 0.86, w: 0.88, h: 0.13, d: 0.13, color: frame, radius: 6, front: post, top: gloss(0.2, 0) });
  s.slab({ x, y: HEAD_Y + 0.04, z: 0.43, w: 0.13, h: 0.13, d: 0.99, color: frame, radius: 6, front: post, top: gloss(0.2, 0) });
  s.slab({ x: x + 0.72, y: 0.05, z: 0.86, w: 0.3, h: 0.1, d: 0.3, color: mix(cs.surfaceContainerHighest, color, 0.5), radius: 8, front: post, top: gloss(0.14, 0) });
  // The arm that carries the sign, at the front of the cross arm, to the left of the mechanism.
  s.slab({ x: x + BADGE_DX / 2, y: HEAD_Y + 0.04, z: -0.04, w: -BADGE_DX, h: 0.1, d: 0.1, color: frame, radius: 5, front: post, top: gloss(0.2, 0) });
  if (on > 0.05 && detail("cone")) {
    // The light over the station that works: a cone, with a pool where it falls.
    const top = cam.at(x, HEAD_Y - 0.3, 0);
    const l = cam.at(x - 0.9, BELT_Y, -0.55);
    const r = cam.at(x + 0.9, BELT_Y, -0.55);
    const br = cam.at(x + 0.9, BELT_Y, 0.55);
    const bl = cam.at(x - 0.9, BELT_Y, 0.55);
    const light = cs.primaryFixedDim;
    const breath = 1 + 0.12 * swing(n.ph, 0.7, 0.2 * k) * n.e;
    const strength = alpha(light, 0.34 * Math.min(on, 1) * breath);
    s.polyFade(strength, alpha(light, 0), 3, [top, br, r, l, bl]);
    s.soft(s.ground(x, BELT_Y, 0, 0.8, 0.5), alpha(light, 0.2 * Math.min(on, 1) * breath), 8, 4);
  }
  mechanism(s, k, x);
  cogs(s, x, frame);
  lamp(s, k, x);
}

/** The lamp on top of the post of station k, with its halo. */
export function lamp(s: Scene, k: number, x: number): void {
  if (!detail("lamps")) return;
  const { cs, cam, f } = s;
  const level = lampLevel(s, k);
  let lens = mix(mix(mix(cs.primaryFixedDim, cs.primary, f.on[k]), cs.tertiary, f.over[k]), cs.error, f.bad[k]);
  if (f.on[k] < 0.05 && f.over[k] < 0.05 && f.bad[k] < 0.05) lens = cs.outline;
  const base = cam.at(x + 0.72, HEAD_Y + 0.17, 0.86);
  const w = cam.scale * 0.2;
  const h = cam.scale * 0.3;
  s.slab({ x: x + 0.72, y: HEAD_Y + 0.17, z: 0.86, w: 0.24, h: 0.07, d: 0.24, color: cs.outlineVariant, radius: 4, front: gloss(0.2, 0.2) });
  const body = { x: base.x - w / 2, y: base.y - h - 2, w, h };
  const off = mix(cs.surfaceContainerHighest, cs.outlineVariant, 0.5);
  const lit = mix(off, lens, Math.min(level, 1));
  s.gradient(body, mix(lit, WHITE, 0.35 * level), shade(lit, 0.18), 180, w / 2);
  if (level > 0.05) {
    const centre = { x: base.x, y: base.y - h / 2 - 2 };
    s.glow(centre, 15 + 18 * level, alpha(lens, 0.5 * Math.min(level, 1)));
  }
  s.dot({ x: base.x - w * 0.18, y: base.y - h * 0.75 - 2 }, w * 0.12, alpha(WHITE, 0.35 + 0.4 * level));
}

/**
 * The two gears on the post of a station at x, which mesh: they turn as far as the picture is awake, a tooth at a time
 * (Gears in conveyor-motion.ts), and are at rest in their place. The desktop's also takes the number of the station, which it
 * does not use.
 */
export function cogs(s: Scene, x: number, frame: Color): void {
  if (!detail("cogs")) return;
  const { cs, cam, n } = s;
  const at = cam.at(x + 0.72, 1.08, 0.74);
  const big = cam.scale * 0.36;
  const small = big * 0.62;
  // A gear looks the same turned by a whole tooth, so that only the part of a tooth that it has turned is an angle: the gears at
  // rest are at a tooth, at the angle 0, whichever tooth that is, and are drawn the same.
  const turn = n.drive - Math.round(n.drive);
  const spin = (turn * TWO_PI) / 12;
  const metal = mix(mix(cs.outline, cs.surfaceContainerHighest, 0.3), frame, 0.3);
  const hub = alpha(cs.onSurfaceVariant, 0.75);
  // The gears turn in turn: the small one the other way, a tooth for a tooth.
  const a = at;
  const b: Point = { x: at.x + big * 0.5 + small * 0.42, y: at.y + big * 0.3 };
  s.dot({ x: a.x, y: a.y + 1.5 }, big * 0.52, alpha(BLACK, 0.16));
  s.shape((cogOutline ??= cookie(12, 0.12)), a, big, spin, metal);
  s.dot(a, big * 0.2, hub);
  s.dot({ x: a.x - big * 0.05, y: a.y - big * 0.06 }, big * 0.06, alpha(WHITE, 0.5));
  s.shape(s.p.res.outline(SHAPE.sunny), b, small, (-turn * TWO_PI) / 8 + Math.PI / 8, shade(metal, 0.12));
  s.dot(b, small * 0.2, hub);
}

/** Draws what station k does over the belt. */
export function mechanism(s: Scene, k: number, x: number): void {
  switch (k) {
    case 0:
      magnifier(s, x);
      break;
    case 1:
      funnel(s, x);
      steam(s, x);
      break;
    case 2:
      stamp(s, x);
      break;
    default:
      claw(s, x);
  }
}

/** The glass of the first station, which sweeps over the parcel on its arm while the version is looked for. */
export function magnifier(s: Scene, x: number): void {
  if (!detail("magnifier")) return;
  const { cs, cam, f, n } = s;
  const on = f.on[0];
  // The arm swings from its pivot under the cross arm, as far as the stage runs and the picture is awake. It is set swinging as the
  // room comes in, whether its stage runs or not, and settles.
  const sweep = swing(n.ph, 0.55, 0) * on * n.e + 0.6 * entryImpulse(SPRINGS.defaultSpatial, n.age, 0.2);
  const bob = swing(n.ph, 1.1, 0.25) * on * n.e;
  const pivot = cam.at(x, HEAD_Y + 0.02, 0.25);
  const lens = cam.at(x + 0.62 * sweep, 1.5 + 0.07 * bob - 0.05 * (1 - on), 0.1);
  const radius = cam.scale * 0.27;
  s.line(pivot, lens, 2.6, mix(cs.outline, cs.surfaceContainerHighest, 0.3));
  s.dot(pivot, 3, cs.outline);
  // The glass: faint, lit from its top left, with a rim of metal and a streak of light that crosses it.
  const glass = { x: lens.x - radius, y: lens.y - radius, w: 2 * radius, h: 2 * radius };
  s.glow(lens, radius * 1.5, alpha(cs.primaryFixedDim, 0.26 * on));
  s.gradient(glass, alpha(cs.primaryFixedDim, 0.34), alpha(cs.primaryFixedDim, 0.08), 150, radius);
  s.p.stroke(glass, mix(cs.outline, WHITE, 0.2), radius, 2.4);
  s.p.stroke({ x: glass.x + 2.4, y: glass.y + 2.4, w: glass.w - 4.8, h: glass.h - 4.8 }, alpha(WHITE, 0.2), radius, 1);
  const streak = swing(n.ph, 0.55, 0.3) * (on * n.e) * radius * 0.5 + radius * 0.15;
  s.line({ x: lens.x - radius * 0.55 + streak, y: lens.y - radius * 0.1 }, { x: lens.x - radius * 0.1 + streak, y: lens.y - radius * 0.62 }, 2.2, alpha(WHITE, 0.55));
  s.dot({ x: lens.x - radius * 0.52, y: lens.y - radius * 0.5 }, 1.8, alpha(WHITE, 0.85));
}

// The funnel of the second station.
export const FUNNEL_TOP = 1.98;
export const FUNNEL_SPOUT = 1.66;
export const FUNNEL_BITS = 9;

/**
 * The second station: a funnel that the bits of the download fall out of, into the parcel, the pipe that lets the steam off and the
 * gauge that tells how far it has come.
 */
export function funnel(s: Scene, x: number): void {
  if (!detail("funnel")) return;
  const { cs, cam, f, n } = s;
  const on = f.on[1];
  const metal = mix(cs.outline, cs.surfaceContainerHighest, 0.4);
  // The two rods that hang it from the arm, and the funnel.
  const l = cam.at(x - 0.3, FUNNEL_TOP, 0.2);
  const r = cam.at(x + 0.3, FUNNEL_TOP, 0.2);
  const bl = cam.at(x - 0.06, FUNNEL_SPOUT, 0.2);
  const br = cam.at(x + 0.06, FUNNEL_SPOUT, 0.2);
  s.line(cam.at(x - 0.25, HEAD_Y + 0.04, 0.2), l, 2, metal);
  s.line(cam.at(x + 0.25, HEAD_Y + 0.04, 0.2), r, 2, metal);
  s.polyFade(mix(metal, WHITE, 0.3), shade(metal, 0.2), 3, [l, r, br, bl]);
  s.line(l, r, 3, mix(metal, WHITE, 0.45));
  s.face(shade(metal, 0.3), 2, cam.at(x - 0.07, FUNNEL_SPOUT, 0.2), cam.at(x + 0.07, FUNNEL_SPOUT, 0.2), cam.at(x - 0.07, FUNNEL_SPOUT - 0.12, 0.2));
  // The bits that fall out of it, each on its own beat, faster as they fall.
  if (on > 0.02) {
    const bit = cs.primary;
    for (let i = 0; i < FUNNEL_BITS; i++) {
      const u = fract(n.ph * 1.2 + hash01(i, 31));
      const sway = (hash01(i, 32) - 0.5) * 0.16;
      const y = FUNNEL_SPOUT - 0.1 - 0.5 * u * u;
      const at = cam.at(x + sway * (0.4 + u), y, 0.2);
      const size = 2.2 + 2.4 * hash01(i, 33);
      const a = on * n.e * Math.min(1, 5 * u) * (1 - u * u * u * u);
      s.face(alpha(mix(bit, WHITE, 0.25), a), 1.2, { x: at.x - size / 2, y: at.y }, { x: at.x + size / 2, y: at.y }, { x: at.x - size / 2, y: at.y + size });
    }
  }
  // The pipe on the post that the steam comes from.
  s.slab({ x: x + 0.92, y: 1.57, z: 0.78, w: 0.22, h: 0.1, d: 0.1, color: metal, radius: 3, front: gloss(0.25, 0.2) });
  gauge(s, x);
}

/**
 * The steam from the pipe on the post of the second station: puffs that rise one after the other and spread as they go while the
 * download runs, and, as the picture rests, two wisps of it that hang where the steam was rising, frozen: the pipe is warm. The wisps
 * go as the steam really runs and are back as it stops, so that a picture at rest is never a room with nothing alive in it, and is
 * the same whatever it did.
 */
export function steam(s: Scene, x: number): void {
  if (!detail("steam")) return;
  const { cs, cam, n } = s;
  const on = s.f.on[1];
  const vent = cam.at(x + 0.72, 1.62, 0.775);
  const puff = mix(WHITE, cs.surfaceContainerHighest, 0.15);
  if (on > 0.02) {
    for (let i = 0; i < 4; i++) {
      const u = fract(n.ph * 0.42 + i * 0.25 + 0.1);
      const rise = u * cam.scale * 0.7;
      const drift = swing(n.ph, 0.3, hash01(i, 34)) * 4 * u;
      const size = cam.scale * (0.07 + 0.2 * u);
      const a = on * n.e * 0.5 * Math.min(1, 6 * u) * (1 - u);
      s.dot({ x: vent.x + 12 + drift, y: vent.y - 4 - rise }, size, alpha(puff, a));
    }
  }
  const gone = Math.min(on * n.e, 1);
  if (gone < 0.999) {
    [0.3, 0.62].forEach((u, i) => {
      const size = cam.scale * (0.07 + 0.2 * u);
      const a = 0.5 * Math.min(1, 6 * u) * (1 - u) * (1 - gone);
      s.dot({ x: vent.x + 12 + i * 1.5, y: vent.y - 4 - u * cam.scale * 0.7 }, size, alpha(puff, a));
    });
  }
}

/** The dial on the post of the second station: its needle follows how far the download has come, and trembles with the work. */
export function gauge(s: Scene, x: number): void {
  const { cs, cam, f, n } = s;
  const at = cam.at(x + 0.72, 1.55, 0.7);
  const r = cam.scale * 0.2;
  s.dot({ x: at.x, y: at.y + 1.5 }, r * 1.1, alpha(BLACK, 0.2));
  const face = { x: at.x - r, y: at.y - r, w: 2 * r, h: 2 * r };
  s.gradient(face, mix(cs.surface, WHITE, 0.2), mix(cs.surfaceContainerHigh, BLACK, 0.05), 150, r);
  s.p.stroke(face, cs.outline, r, 2);
  // Five ticks round the dial, and the needle between them.
  for (let i = 0; i < 5; i++) {
    const a = ((-225 + (270 * i) / 4) * Math.PI) / 180;
    s.dot({ x: at.x + Math.cos(a) * r * 0.76, y: at.y + Math.sin(a) * r * 0.76 }, 1, alpha(cs.onSurfaceVariant, 0.8));
  }
  const fill = Math.min(Math.max(f.fill, 0), 1);
  const shake = swing(n.ph, 7.5, 0.1) * 0.04 * f.on[1] * n.e;
  const a = ((-225 + 270 * fill) * Math.PI) / 180 + shake;
  const needle = mix(cs.primary, cs.error, f.errored);
  s.line(at, { x: at.x + Math.cos(a) * r * 0.78, y: at.y + Math.sin(a) * r * 0.78 }, 1.8, needle);
  s.dot(at, r * 0.16, cs.onSurface);
  s.dot({ x: at.x - r * 0.45, y: at.y - r * 0.5 }, r * 0.12, alpha(WHITE, 0.6));
}

/** The third station: the head of a press that comes down on the parcel, with the beam that scans it first. */
export function stamp(s: Scene, x: number): void {
  press(s, x);
  // The beam that scans the parcel, over the first of the cycle, and the check as the head strikes.
  const on = s.f.on[2];
  if (on > 0.02 && s.n.e > 0 && s.f.running && s.f.station === 2) scan(s, x, on);
}

/** The head of the stamp, on its rod, over the parcel. */
export function press(s: Scene, x: number): void {
  if (!detail("stamp")) return;
  const { cs, f, n } = s;
  const on = f.on[2];
  const top = n.y + n.h;
  let lift = lerp(STAMP_REST, stampLift(n.stamp, SPRINGS.fastSpatial), on * n.e);
  if (f.parcel === null || f.station !== 2 || f.done || f.failed) lift = STAMP_REST;
  // The head settles on its rod as the room comes in.
  lift += 0.2 * Math.max(entryImpulse(SPRINGS.fastSpatial, n.age, 0.35), -0.4);
  const headBottom = top + lift;
  const metal = mix(cs.outline, cs.surfaceContainerHighest, 0.4);
  const color = mix(mix(metal, cs.primaryContainer, 0.45), cs.primary, on * 0.5);
  // The housing under the arm, and the rod that goes down from it into the head.
  s.slab({ x, y: HEAD_Y - 0.2, z: 0.1, w: 0.46, h: 0.24, d: 0.4, color: metal, radius: 6, front: gloss(0.22, 0.18), top: gloss(0.2, 0) });
  const rodTop = HEAD_Y - 0.2;
  s.column({ x, y: headBottom + 0.2, z: 0.1, w: 0.1, h: rodTop - headBottom - 0.2, d: 0.1, color: mix(metal, WHITE, 0.25), radius: 3, front: gloss(0.4, 0.2) });
  // The head, with a pad under it.
  s.slab({ x, y: headBottom, z: 0, w: 0.98, h: 0.2, d: 0.74, color, radius: 8, front: gloss(0.2, 0.2), top: gloss(0.2, 0) });
  s.slab({ x, y: headBottom - 0.04, z: 0, w: 0.84, h: 0.05, d: 0.62, color: shade(cs.outline, 0.6), radius: 3 });
}

/** The plane of light that goes over the parcel before the stamp strikes, and flashes as it does. */
export function scan(s: Scene, x: number, on: number): void {
  if (!detail("scan")) return;
  const { cs, cam, n } = s;
  const u = n.beam;
  if (u < 0 || u > 1) return;
  const bx = x - 0.85 + smooth(u) * 1.7;
  const fade = hump(u, 0, 1) * on;
  const pts = [cam.at(bx, 1.5, -0.62), cam.at(bx, 1.5, 0.62), cam.at(bx, BELT_Y, 0.62), cam.at(bx, BELT_Y, -0.62)];
  s.face(alpha(cs.primaryFixedDim, 0.3 * fade), 5, pts[0], pts[1], pts[3]);
  s.line(pts[0], pts[3], 2.5, alpha(cs.primary, fade));
  s.line(pts[3], pts[2], 2.5, alpha(cs.primary, 0.5 * fade));
  s.glow(pts[3], 14, alpha(cs.primary, 0.4 * fade));
}

/**
 * The fourth station: the hook on its rope that takes the back flap of the parcel and lifts it open while it unpacks, and the light
 * that comes out of the box, with what rises in it.
 */
export function claw(s: Scene, x: number): void {
  hook(s, x);
  dust(s, x);
}

/** The rope and the hook of the fourth station, and the light that comes from the box. */
export function hook(s: Scene, x: number): void {
  if (!detail("claw")) return;
  const { cs, cam, f, n } = s;
  const on = f.on[3];
  const lid = Math.min(Math.max(f.lid, 0), 1.1);
  const metal = mix(cs.outline, cs.surfaceContainerHighest, 0.4);
  // Where the hook is: over the box where it is closed, and at the free edge of the back flap as it opens.
  const reach = smooth(lid * 2.5);
  const flap = 1.95 * lid * 0.97;
  const edge = cam.at(n.x + n.lean, n.y + n.h + (Math.sin(flap) * n.d) / 2, n.z + n.d / 2 - (Math.cos(flap) * n.d) / 2);
  const rest = cam.at(x, n.y + n.h + 0.5, 0.2);
  const sway = swing(n.ph, 0.8, 0.3) * 3 * (on * n.e) + 5 * entryImpulse(SPRINGS.fastSpatial, n.age, 0.45);
  const tip: Point = { x: lerp(rest.x, edge.x, reach) + sway, y: lerp(rest.y, edge.y, reach) };
  const top = cam.at(x, HEAD_Y + 0.02, 0.2);
  s.line(top, tip, 1.8, mix(metal, WHITE, 0.2));
  s.dot(top, 3.2, metal);
  // The hook itself: a ring with a bright edge and a spot of light.
  s.dot(tip, 4.6, metal);
  s.dot(tip, 2.4, cs.surfaceContainerHigh);
  s.dot({ x: tip.x - 1.4, y: tip.y - 1.6 }, 1.2, alpha(WHITE, 0.8));
  // The light that comes out of the open box.
  if (lid > 0.3) {
    const beam = cs.primaryFixedDim;
    const a = Math.min((lid - 0.3) / 0.7, 1) * (0.3 + 0.1 * swing(n.ph, 0.6, 0.2) * n.e);
    const left = cam.at(x - 0.6, n.y + n.h, -0.1);
    const right = cam.at(x + 0.6, n.y + n.h, -0.1);
    const topL = cam.at(x - 0.85, 2.0, -0.1);
    const topR = cam.at(x + 0.85, 2.0, -0.1);
    s.polyFade(alpha(beam, 0), alpha(beam, a), 2, [left, right, topR, topL]);
  }
}

/** What rises out of the box as it opens: motes that float up from it, each on its own beat. */
export function dust(s: Scene, x: number): void {
  if (!detail("dust")) return;
  const { cs, cam, n } = s;
  const lid = Math.min(Math.max(s.f.lid, 0), 1);
  if (lid < 0.2 || n.e <= 0.01) return;
  for (let i = 0; i < 7; i++) {
    const u = fract(n.ph * 0.35 + hash01(i, 41));
    const sway = swing(n.ph, 0.4 + 0.2 * hash01(i, 42), hash01(i, 43)) * 0.16 * u;
    const at = cam.at(x + (hash01(i, 44) - 0.5) * 0.9 + sway, n.y + n.h + 0.05 + 0.9 * u, -0.05);
    const size = 1.4 + 2.2 * hash01(i, 45);
    const a = lid * n.e * 0.5 * Math.min(1, 5 * u) * (1 - u);
    s.dot(at, size, alpha(mix(cs.primaryFixedDim, WHITE, 0.45), a));
  }
}
