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

// The parcel with the version that installs, and what its stations do to it, the same as the desktop's
// (mygo/ui/picture/conveyor_parcel.go; its `prepare`, the pose that this draws, is in conveyor-scene.ts): it leans and stretches as
// it starts and stops, is pressed by the stamp and thrown by a press of the pointer, fills with its download, opens its four flaps
// while it unpacks and goes into the bin where it failed. The signs of the stations, the sparks and rings that its stages make, the
// bursts of its end and the light of the pointer (conveyor_gfx.go: touchLight) are drawn here as well.

import { clamp01, elapsed, smooth } from "./activity-model";
import type { Point } from "./camera";
import { alpha, avatarColors, BLACK, mix, shade, WHITE, type Color } from "./color";
import { BADGE_DX, BELT_Y, BIN_Z, CUBE_DELAY, CUBE_EVERY, CUBE_FLIGHT, HEAD_Y, shelfAt, stationAt } from "./conveyor-model";
import { alarm, confetti, roomLight } from "./conveyor-end";
import { clamp, detail, entry, fract, hash01, ramp, swing, TWO_PI } from "./conveyor-motion";
import { PRESS_HOP, PRESS_TIME, type Scene } from "./conveyor-scene";
import { ease } from "./conveyor-state";
import { initial, initialScale } from "./dom";
import * as morphs from "./morphs";
import type { Rect } from "./paint";
import type { Parcel } from "./scene";
import { morphed, shapeOf, type Cubic } from "./shapes";
import { SPRINGS } from "./spring";

/**
 * The size, in units of the face, of the tile of the plugin on the label of the parcel, and the size, in pixels, that a sign of a
 * station grows to at most: the desktop keeps the masks of its shapes in an atlas of a size that grows with them, a canvas has no
 * such limit, and the signs are as large as they are there.
 */
const AVATAR_SIZE = 36;
const SIGN_SIZE = 40;

/** How many segments the faint track of the ring of the download has. */
const TRACK_STEPS = 40;

/**
 * The signs of the stations are shapes that morph: a circle turns into a cookie while its stage runs, a sun once it is over and a
 * soft burst where it failed. The outlines at the two ends of a morph are made once, and a sign at rest is drawn from them, as the
 * desktop does; only between the ends is one made in the frame.
 */
const STATION_MORPHS = [morphs.running, morphs.over, morphs.failed] as const;
const morphEnds = new WeakMap<morphs.MorphData, [Cubic[], Cubic[]]>();

/** The outline of the morph `i` of the signs, `t` of the way from its start to its end. */
function morphAt(i: number, t: number): Cubic[] {
  const morph = STATION_MORPHS[i];
  const k = clamp(t, 0, 1);
  if (k > 0.002 && k < 0.998) return morphed(morph, k);
  let ends = morphEnds.get(morph);
  if (!ends) {
    ends = [morphed(morph, 0), morphed(morph, 1)];
    morphEnds.set(morph, ends);
  }
  return ends[k <= 0.002 ? 0 : 1];
}

/**
 * Draws the parcel with the version that installs: its download fills it, it opens while it unpacks, and it goes into the bin where
 * it failed.
 */
export function parcel(s: Scene): void {
  const { f, cs, cam, n } = s;
  const held = f.parcel;
  if (!n.shown || !held) return;
  const { x, y, z, w, h, d, lean } = n;
  const base = mix(cs.primaryFixedDim, cs.errorContainer, f.errored);
  const fill = f.fill;
  const full = fill > 0.995 ? 0.82 : 0;
  const empty = mix(cs.surfaceContainerHighest, cs.surfaceContainer, 0.4);
  let body = mix(empty, base, smooth(fill) * 0.18 + full + f.errored);
  if (f.gone > 0) body = alpha(body, 1 - f.gone);
  const open = f.lid > 0.01;
  // Its shadow on the belt, which shrinks and softens as it is thrown up.
  const air = Math.min(n.hop / PRESS_HOP, 1);
  if (n.slide < 0.5) {
    s.soft(s.ground(x, 0.2, z, w * 0.52 * (1 - 0.2 * air), d * 0.55), alpha(BLACK, 0.34 * (1 - air * 0.5) * (1 - f.gone)), 5 + 5 * air, 4);
  }
  s.slab({ x, y, z, w, h, d, color: body, radius: 9, lean, open, front: { up: 0.1, down: 0.12 }, top: { up: 0.12, down: 0 } });
  const front = z - d / 2;
  const left = x - w / 2;
  // The tape over the top, and the edge of light on its corners.
  if (!open) {
    const ts = 0.13;
    const a = cam.at(x - ts + lean, y + h, front);
    const b = cam.at(x + ts + lean, y + h, front);
    s.face(alpha(mix(body, WHITE, 0.3), 0.75 * body.a), 2, a, b, cam.at(x - ts + lean, y + h, front + d));
  }
  s.line(cam.at(left + 0.05, y + h - 0.02, front), cam.at(x + w / 2 - 0.05, y + h - 0.02, front), 1.4, alpha(WHITE, 0.32 * (1 - f.gone)));
  // What is on its face: the tank of its download, its ribs and its label, in the plane of the face.
  if (h > 0.35) {
    onFace(s, cam.at(left + lean, y + h, front), cam.at(left + w + lean, y + h, front), cam.at(left, y, front), w * 100, h * 100, held);
  }
  if (open) flaps(s, x, y, z, w, h, d, base);
}

/**
 * Has the face of the parcel drawn: its top left corner at `o`, its top right at `r` and its bottom left at `b`, in a plane of `fw` by
 * `fh` units, which the card, the tank and the ribs are drawn in. A face that is seen on edge shows nothing.
 */
function onFace(s: Scene, o: Point, r: Point, b: Point, fw: number, fh: number, held: Parcel): void {
  const ux = (r.x - o.x) / fw;
  const uy = (r.y - o.y) / fw;
  const vx = (b.x - o.x) / fh;
  const vy = (b.y - o.y) / fh;
  const across = Math.hypot(ux, uy);
  if (across < 1e-6 || Math.abs((ux * vy - uy * vx) / across) < 1e-6) return;
  const { ctx } = s;
  ctx.save();
  ctx.transform(ux, uy, vx, vy, o.x, o.y);
  parcelFace(s, fw, fh, held);
  ctx.restore();
}

/** What the face of the parcel shows: the tank that its download fills, and the label of what it holds. */
function parcelFace(s: Scene, fw: number, fh: number, held: Parcel): void {
  const { f, cs, p, n } = s;
  const base = mix(cs.primaryFixedDim, cs.errorContainer, f.errored);
  const fill = f.fill;
  // The tank: a window in the side of the box that the liquid of the download rises in.
  const tank: Rect = { x: 8, y: 8, w: fw - 16, h: fh - 16 };
  if (fill > 0.002 && !f.failed) {
    p.fill(tank, alpha(BLACK, 0.1), 7);
    const level = tank.h * (1 - Math.min(fill, 1));
    let amplitude = 3.2 * clamp01(fill * 6) * clamp01((1 - fill) * 6);
    if (f.still) amplitude = 0;
    amplitude *= n.e;
    s.liquid(tank, level, amplitude, base);
  } else {
    // The ribs of a container.
    for (let u = 18; u < fw - 8; u += 26) p.fill({ x: u, y: 6, w: 4, h: fh - 12 }, alpha(BLACK, 0.08));
  }
  if (fh < 60) return;
  // The label, with the avatar of the plugin and a code of bars under it.
  const card: Rect = { x: fw / 2 - 34, y: fh / 2 - 32, w: 68, h: 64 };
  p.shadow(card, 12, 0, 3, 8, alpha(BLACK, 0.2));
  s.gradient(card, cs.surface, mix(cs.surface, cs.surfaceContainerHigh, 0.7), 180, 12);
  const ax = card.x + card.w / 2;
  const ay = card.y + card.h / 2 - 5;
  const { background, foreground } = avatarColors(cs, held.sdk);
  s.shape(p.res.outline(shapeOf(held.sdk)), { x: ax, y: ay }, AVATAR_SIZE, 0, background);
  p.label(initial(held.sdk), ax, ay, AVATAR_SIZE * (initialScale(held.sdk) + 0.08), 800, foreground);
  let bar = card.x + 10;
  for (let i = 0; i < 14; i++) {
    const w = 1 + 1.8 * hash01(i + held.task, 61);
    p.fill({ x: bar, y: card.y + card.h - 13, w, h: 7 }, alpha(cs.onSurfaceVariant, 0.55));
    bar += w + 1.5;
    if (bar > card.x + card.w - 10) break;
  }
}

/**
 * The four flaps of the box: they open from the lid of the spring that the station sets, the back and front ones the wider and the
 * left and right ones the narrower, each a little further or nearer than the others.
 */
function flaps(s: Scene, x: number, y: number, z: number, w: number, h: number, d: number, base: Color): void {
  const { cam, f, n } = s;
  const left = x - w / 2;
  const right = x + w / 2;
  const front = z - d / 2;
  const back = z + d / 2;
  const top = y + h;
  const lean = n.lean;
  const lid = f.lid;
  const opacity = 1 - f.gone;
  const inside = shade(base, 0.45);
  s.face(
    alpha(inside, opacity),
    6,
    cam.at(left + 0.06 + lean, top - 0.02, back - 0.06),
    cam.at(right - 0.06 + lean, top - 0.02, back - 0.06),
    cam.at(left + 0.06 + lean, top - 0.02, front + 0.06),
  );
  const angles = [1.95 * lid * 0.97, 1.78 * lid * 1.04, 1.9 * lid * 1.06, 1.84 * lid * 0.94];
  for (let k = 0; k < 4; k++) {
    const sine = Math.sin(angles[k]);
    const cosine = Math.cos(angles[k]);
    let length = d / 2;
    let a: [number, number, number];
    let b: [number, number, number];
    let c: [number, number, number];
    switch (k) {
      case 0: // back, hinged at the back, opens away from the viewer
        a = [left + lean, top, back];
        b = [right + lean, top, back];
        c = [left + lean, top + sine * length, back - cosine * length];
        break;
      case 1: // front, hinged at the front, opens towards the viewer
        a = [left + lean, top, front];
        b = [right + lean, top, front];
        c = [left + lean, top + sine * length, front + cosine * length];
        break;
      case 2: // left
        length = w * 0.22;
        a = [left + lean, top, front];
        b = [left + lean, top, back];
        c = [left + lean + cosine * length, top + sine * length, front];
        break;
      default: // right
        length = w * 0.22;
        a = [right + lean, top, front];
        b = [right + lean, top, back];
        c = [right + lean - cosine * length, top + sine * length, front];
        break;
    }
    let shadeK = -0.16;
    if (angles[k] > 1.57) shadeK = 0.2;
    if (k === 2 || k === 3) shadeK += 0.08;
    const color = alpha(shade(base, shadeK), opacity);
    s.faceFade(shade(color, -0.1), shade(color, 0.06), 5, cam.at(...a), cam.at(...b), cam.at(...c));
  }
}

/** Writes what the parcel holds under it. */
export function name(s: Scene): void {
  const { f, cs, cam, p, n, r } = s;
  if (!f.parcel || f.gone > 0.5) return;
  const at = cam.at(n.x, -0.2 - 0.5 * n.slide, BIN_Z * n.slide - 0.72);
  const background = mix(cs.primaryContainer, cs.errorContainer, f.errored);
  const foreground = mix(cs.onPrimaryContainer, cs.onErrorContainer, f.errored);
  p.chip(
    `${f.parcel.sdk} ${f.parcel.version}`,
    at.x,
    at.y + 8 * f.text,
    12 * f.text,
    alpha(background, 1 - 2 * f.gone),
    alpha(foreground, 1 - 2 * f.gone),
    r.x,
    r.x + r.w,
  );
}

/** What the parcel unpacks, which flies to the shelf, each on its own arc and with a glint that follows it. */
export function cubes(s: Scene): void {
  const { f, cs, cam } = s;
  if (f.still || !f.parcel || (!f.running && !f.done) || f.station < 3 || f.tile > 0.99) return;
  const colors = [cs.tertiaryContainer, cs.secondaryContainer, cs.primaryContainer, cs.primaryFixedDim];
  for (let k = 0; k < 4; k++) {
    let flight = elapsed(f.now, f.since) - CUBE_DELAY - k * CUBE_EVERY;
    if (f.done) flight = elapsed(f.now, f.ended);
    if (flight < 0) continue;
    const u = clamp01(flight / CUBE_FLIGHT);
    const from = stationAt(s.lay, 3);
    const tx = shelfAt(s.lay) - 0.24 + (k % 2) * 0.48;
    const ty = 1.05 + Math.floor(k / 2) * 0.22;
    const x = from + (tx - from) * smooth(u);
    const y = 1.1 + (ty - 1.1) * u + Math.sin(Math.PI * u) * 1.1;
    const a = 1 - f.tile;
    s.slab({
      x,
      y,
      z: -0.05,
      w: 0.42,
      h: 0.2,
      d: 0.46,
      color: alpha(colors[k], a),
      radius: 7,
      front: { up: 0.16, down: 0.12 },
      top: { up: 0.14, down: 0 },
    });
    const trail = cam.at(x - (0.2 * (tx - from)) / 3, y - 0.05, -0.05);
    s.glow(trail, 12, alpha(colors[k], 0.5 * a * Math.sin(Math.PI * u)));
  }
}

/**
 * The signs of the stations: a circle that turns into a cookie while its stage runs, a sun once it is over and a soft burst where it
 * failed, with the name of the stage over it. A sign leans towards the pointer, each on its own spring, and what the stage does
 * lights its rim.
 */
export function badges(s: Scene): void {
  const { f, cs, cam, p, n, r } = s;
  const texts = s.s.texts;
  for (let i = 0; i < 4; i++) {
    const on = f.on[i];
    const over = f.over[i];
    const bad = f.bad[i];
    const at = cam.at(stationAt(s.lay, i) + BADGE_DX, HEAD_Y, -0.04);
    // A sign pops into its size as the room comes in, each a little after the one before, and overshoots it.
    const pop = entry(SPRINGS.fastSpatial, n.age, 0.18 + 0.1 * i);
    const grow = 0.5 + 0.5 * pop;
    const size = Math.min(Math.max(cam.scale * 0.76, 28), SIGN_SIZE) * (1 + 0.12 * on + 0.08 * bad);
    // It leans towards the pointer, as far as the pointer is near it.
    let near = 0;
    if (n.pres > 0) near = n.pres * clamp(1 - Math.hypot(n.gaze.x - at.x, n.gaze.y - at.y) / Math.max(cam.scale * 2.4, 1), 0, 1);
    const lean = ease(f.motions, s.st, "cv.lean" + i, clamp((n.gaze.x - at.x) * 0.09, -7, 7) * near, SPRINGS.fastSpatial, f.now);
    at.x += lean;
    at.y -= (2.5 * Math.abs(lean)) / 7;
    if (at.x < r.x + size * 0.2 || at.x > r.x + r.w - size * 0.2) continue;
    let cubics: Cubic[];
    let rotation = 0;
    if (bad > 0.01) cubics = morphAt(2, bad);
    else if (over > 0.01) cubics = morphAt(1, over);
    else {
      cubics = morphAt(0, on);
      rotation = on * n.ph * 0.9;
    }
    const { background, foreground } = s.s.stageColors(i);
    const half = size * grow * 0.45;
    p.shadow({ x: at.x - half, y: at.y - half, w: 2 * half, h: 2 * half }, half, 0, 3, 8, alpha(BLACK, 0.2));
    s.shapeXf(cubics, at, size, rotation, grow, grow, mix(background, WHITE, 0.2), shade(background, 0.1));
    p.icon(s.s.stageIcon(i), at.x, at.y, size * 0.56 * grow, foreground);
    if (i === 1 && on > 0.05 && !f.failed) ring(s, at, size * 0.72 * grow, f.fill, on);
    let text = texts.stages[i];
    if (bad > 0.5) text = texts.failed;
    else if (i === 1 && on > 0.5 && typeof f.parcel?.progress === "number") text += " " + texts.percent(Math.round(f.fill * 100));
    const appear = Math.min(pop, 1);
    p.chip(
      text,
      at.x,
      at.y - size * 0.72 - 12 * f.text - 6 * on,
      11 * f.text,
      alpha(mix(mix(mix(cs.surfaceContainer, cs.primaryContainer, on), cs.tertiaryContainer, over), cs.errorContainer, bad), appear),
      alpha(mix(mix(mix(cs.onSurfaceVariant, cs.onPrimaryContainer, on), cs.onTertiaryContainer, over), cs.onErrorContainer, bad), appear),
      r.x,
      r.x + r.w,
    );
  }
}

/** The wavy ring of the download around `at`: a faint track, the progress along it with a wave, and a bead of light at its head. */
function ring(s: Scene, at: Point, radius: number, progress: number, opacity: number): void {
  if (!detail("ring")) return;
  const { cs, n } = s;
  const color = mix(cs.surfaceContainerLow, cs.primary, Math.min(opacity, 1));
  // The track that the progress runs along, a faint circle of its own.
  const track: Point[] = [];
  for (let i = 0; i <= TRACK_STEPS; i++) {
    const a = (i / TRACK_STEPS) * TWO_PI;
    track.push({ x: at.x + radius * Math.cos(a), y: at.y + radius * Math.sin(a) });
  }
  s.stroke(track, 3, mix(cs.surfaceContainerLow, cs.outlineVariant, 0.45 * Math.min(opacity, 1)));
  const steps = Math.max(2, Math.trunc(96 * progress));
  const wave = 1.3 * clamp01(progress * 8) * clamp01((1 - progress) * 8) * n.e;
  const arc: Point[] = [];
  for (let i = 0; i <= steps; i++) {
    const a = -Math.PI / 2 + (i / steps) * progress * Math.PI * 2;
    const reach = radius + Math.sin(a * 11 - n.ph * 9) * wave;
    arc.push({ x: at.x + reach * Math.cos(a), y: at.y + reach * Math.sin(a) });
  }
  if (arc.length < 2) return;
  s.stroke(arc, 3.5, color);
  // A bead of light at the head of the progress.
  s.dot(arc[arc.length - 1], 2.4, mix(color, WHITE, 0.5));
}

/**
 * What the stages and the touch make: the ring and the sparks of the stamp, the ripple of a press, the smoke of the bin, and what the
 * end of an installation makes of the room (conveyor-end.ts): its light, the confetti of the shelf, the sparks of a station that
 * jammed.
 */
export function effects(s: Scene): void {
  roomLight(s);
  strike(s);
  ripple(s);
  smoke(s);
  alarm(s);
  confetti(s);
}

/** What the stamp makes as it strikes the parcel: a ring that goes out over the belt and sparks that fly from under it. */
function strike(s: Scene): void {
  if (!detail("strike")) return;
  const { cs, cam, n } = s;
  if (n.hit < 0 || n.hit > 0.7) return;
  const x = stationAt(s.lay, 2);
  const t = n.hit;
  // The ring on the belt: it goes out and fades, flatter than a circle as the belt is seen.
  const k = ramp(t, 0, 0.55);
  flatRing(s, cam.at(x, 0.2, 0), (0.35 + 1.5 * k) * cam.scale * 0.55, 2.6 * (1 - k), alpha(cs.primary, 0.55 * (1 - k)));
  // Eight sparks, each thrown at its own angle and speed, and drawn back by their weight.
  const top = cam.at(x, n.y + n.h, -n.d / 2);
  for (let i = 0; i < 8; i++) {
    const angle = Math.PI * (0.1 + 0.8 * hash01(i, 71)) + Math.PI;
    const speed = 0.9 + 1.5 * hash01(i, 72);
    const life = 0.32 + 0.3 * hash01(i, 73);
    if (t > life) continue;
    const dx = Math.cos(angle) * speed * t;
    const dy = -Math.sin(angle) * speed * t + 2.6 * t * t;
    const at = { x: top.x + dx * cam.scale * 0.5, y: top.y + dy * cam.scale * 0.5 };
    const fade = 1 - t / life;
    s.dot(at, 1.5 + 1.4 * fade, alpha(mix(cs.primaryFixedDim, WHITE, 0.5), fade));
    s.glow(at, 8, alpha(cs.primaryFixedDim, 0.5 * fade));
  }
}

/**
 * A ring of radius `r` on the floor of the world, as a circle that is seen from above at an angle: flatter than it is wide, in a
 * stroke of width `w`.
 */
function flatRing(s: Scene, at: Point, r: number, w: number, color: Color): void {
  if (color.a <= 0 || r <= 0 || w <= 0) return;
  const k = s.cam.sinP;
  const steps = 28;
  const pts: Point[] = [];
  for (let i = 0; i <= steps; i++) {
    const a = (i / steps) * TWO_PI;
    pts.push({ x: at.x + Math.cos(a) * r, y: at.y + Math.sin(a) * r * k });
  }
  s.stroke(pts, w, color);
}

/** The ring that a press of the pointer makes on the floor, where it pressed. */
function ripple(s: Scene): void {
  if (!detail("ripple")) return;
  const { cs, n, f, st, r } = s;
  if (n.tPress >= PRESS_TIME || f.still) return;
  const k = ramp(n.tPress, 0, PRESS_TIME);
  const at = { x: r.x + st.look.pressX, y: r.y + st.look.pressY };
  const fade = 1 - k;
  flatRing(s, at, 10 + 90 * k, 2.4 * fade + 0.4, alpha(mix(cs.primary, WHITE, 0.2), 0.5 * fade));
  flatRing(s, at, 4 + 55 * k, 1.6 * fade + 0.3, alpha(cs.primaryFixedDim, 0.45 * fade));
  s.glow(at, 26 * (1 - k), alpha(cs.primaryFixedDim, 0.4 * fade));
}

/** What rises from the bin where a parcel has gone into it: puffs that drift up and spread, each on its own beat. */
function smoke(s: Scene): void {
  if (!detail("smoke")) return;
  const { f, cs, cam, n } = s;
  if (!f.failed || n.slide < 0.9 || n.e <= 0.01) return;
  const x = stationAt(s.lay, Math.min(f.station, 3));
  for (let i = 0; i < 5; i++) {
    const u = fract(n.ph * 0.38 + i * 0.2 + 0.07);
    const sway = swing(n.ph, 0.3, hash01(i, 81)) * 0.14 * u;
    const at = cam.at(x + (hash01(i, 82) - 0.5) * 0.7 + sway, -0.1 + 0.95 * u, BIN_Z);
    const size = cam.scale * (0.08 + 0.2 * u);
    const a = n.e * 0.3 * Math.min(1, 5 * u) * (1 - u);
    s.dot(at, size, alpha(mix(cs.onErrorContainer, cs.surfaceContainerHighest, 0.5), a));
  }
}

/** The light of the pointer over the picture: a soft glow where it is, which lights what is near it, as far as the pointer is over the picture. */
export function touchLight(s: Scene): void {
  if (!detail("touch")) return;
  const { n } = s;
  if (n.pres < 0.01) {
    if (n.attn > 0.01) s.glow(s.cam.at(n.x, BELT_Y + 0.5, 0), 80, alpha(s.warm(), 0.14 * n.attn));
    return;
  }
  s.glow(n.gaze, 54, alpha(s.warm(), 0.2 * n.pres));
}
