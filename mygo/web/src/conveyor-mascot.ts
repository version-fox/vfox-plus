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

// The helper of the conveyor, the same as the desktop's (mygo/ui/picture/conveyor_mascot.go): a small creature of soft shapes that
// walks in front of the belt beside the parcel, on a spring that trails it, and watches it with eyes that blink; that looks at the
// pointer where the pointer is over the picture, hops at it, and cheers when a version lands and droops where one fails. It rests,
// with its eyes open, where the parcel left it.

import type { Point } from "./camera";
import { alpha, BLACK, mix, shade, WHITE } from "./color";
import { BELT_Y, PARCEL, queueAt, shelfAt } from "./conveyor-model";
import { detail, entry, entryImpulse, fract, hump, swing, TWO_PI } from "./conveyor-motion";
import { mateBodies } from "./conveyor-outline";
import { FLOOR_Y, type Scene } from "./conveyor-scene";
import { ease, put, type ConveyorState } from "./conveyor-state";
import { SPRINGS } from "./spring";

/** The helper stands this far in front of the belt, and as large as this in units of the world. */
const MATE_Z = -1.12;
const MATE_SIZE = 0.85;
/** How far to the right of the parcel it stands, and how far left of the shelf it may go at the most: where a version has landed, it stands there. */
const MATE_BESIDE = 1.62;
const MATE_SHELF = 1.4;

/** The most time between two frames, in seconds, over which how fast the helper goes is told: after a longer one it has come to rest. */
const LONGEST_STRIDE = 0.25;

/** Where the helper stood in the frame before, when, and how fast it went. */
interface Stride {
  x: number;
  at: number;
  speed: number;
}

const strides = new WeakMap<ConveyorState, Stride>();

/**
 * How fast the spring that carries the helper goes now, in units a second. The desktop reads it off the spring (conveyor_state.go:
 * velocity); the `Motions` of the picture keep it inside, so it is told by how far the helper went since the frame before. A
 * picture that does not move, a clock that went back, a spring that began anew (`fresh`) and a long time between frames say none.
 */
function pace(s: Scene, x: number, fresh: boolean): number {
  const { now, still } = s.f;
  const last = strides.get(s.st);
  if (!last || fresh || now < last.at) {
    strides.set(s.st, { x, at: now, speed: 0 });
    return 0;
  }
  const seconds = (now - last.at) / 1000;
  if (seconds > 0) {
    last.speed = still || seconds > LONGEST_STRIDE ? 0 : (x - last.x) / seconds;
    last.x = x;
    last.at = now;
  }
  return last.speed;
}

/** Draws the helper in front of the belt. */
export function mascot(s: Scene): void {
  if (!detail("mascot")) return;
  const { f, cs, cam, p, n, st } = s;
  // It stands to the right of the parcel, and to its left where there is no room for it there; where a version landed it stands by
  // the shelf.
  const limit = shelfAt(s.lay) - MATE_SHELF;
  let target = queueAt(s.lay) + MATE_BESIDE;
  if (f.parcel !== null) {
    // Where the parcel is, not where it shakes.
    const at = f.x * s.lay.k;
    target = at + MATE_BESIDE;
    if (target > limit) target = at - MATE_BESIDE;
    if (f.done) target = limit;
  }
  const fresh = !st.has("cv.mateX");
  // It stands where it is to stand from the first frame, and drops in there as the room comes in.
  if (n.age < 0.02) put(f.motions, st, "cv.mateX", target, f.now);
  const mx = ease(f.motions, st, "cv.mateX", target, SPRINGS.slowSpatial, f.now);
  const vx = pace(s, mx, fresh);
  // It walks in hops that follow the ground that it covers, and hops of its own where it cheers or where the pointer is on it.
  const walk = Math.abs(Math.sin(mx * 7.5)) * 0.1 * Math.min(Math.abs(vx) * 0.8, 1);
  const cheerHop = n.cheer * n.e * Math.abs(Math.sin(TWO_PI * n.ph * 1.5)) * 0.2;
  const breath = swing(n.ph, 0.45, 0) * 0.028 * n.e;
  const size = MATE_SIZE;
  const at = cam.at(mx, FLOOR_Y, MATE_Z);
  // How near the pointer is to it, which makes it hop and look.
  const body = cam.at(mx, FLOOR_Y + size * 0.5, MATE_Z);
  let near = 0;
  if (n.pres > 0) {
    near = n.pres * Math.min(Math.max(1 - Math.hypot(n.gaze.x - body.x, n.gaze.y - body.y) / (cam.scale * 1.8), 0), 1);
  }
  // Where it is not known where the pointer is, it perks up that the picture is looked at.
  near = Math.max(near, 0.6 * n.attn * (1 - n.pres));
  const excite = near * n.e * Math.abs(Math.sin(TWO_PI * n.ph * 1.1)) * 0.12;
  const drop = Math.max(1 - entry(SPRINGS.fastSpatial, n.age, 0.15), 0) * 1.3;
  const lift = walk + cheerHop + excite + drop;
  // Its shadow on the floor, which shrinks as it leaves it.
  const air = Math.min(lift / 0.3, 1);
  s.soft(s.ground(mx, FLOOR_Y, MATE_Z, size * 0.42 * (1 - 0.25 * air), size * 0.3), alpha(BLACK, 0.34 * (1 - 0.5 * air)), 4, 3);
  // The body: a cookie that breathes, that squashes as it droops and stretches as it hops, and leans where it walks.
  const stretch = 1 + 0.1 * Math.min(lift / 0.2, 1) + breath;
  const squash = 1 - 0.14 * n.sad - 0.5 * breath - 0.06 * Math.min(lift / 0.2, 1) - 0.16 * Math.max(entryImpulse(SPRINGS.fastSpatial, n.age, 0.3), 0);
  const tilt = Math.min(Math.max(vx * 0.06, -0.2), 0.2) + (n.gaze.x - body.x) * 0.0004 * n.pres;
  const bodies = mateBodies(p.res);
  let cubics = bodies[0].ends[0];
  if (n.cheer > 0.01) cubics = bodies[0].at(Math.min(n.cheer, 1));
  else if (n.sad > 0.01) cubics = bodies[1].at(Math.min(n.sad, 1));
  const side = cam.scale * size;
  const centre = { x: at.x, y: at.y - side * 0.5 * stretch - lift * cam.scale };
  const base = mix(cs.tertiary, cs.tertiaryContainer, 0.3);
  s.shapeXf(cubics, centre, side, tilt, squash, stretch, base, base);
  // Its eyes, which look at the pointer or at the parcel, and blink on a beat of their own.
  const eyeR = side * 0.115;
  const eyeY = centre.y - side * 0.06 * stretch;
  const look = mateLook(s, body);
  const closing = 1 - 0.92 * hump(fract(n.ph * 0.31 + 0.37), 0, 0.045) * n.e;
  const sadEyes = n.sad;
  for (const dx of [-1, 1]) {
    const ex = centre.x + dx * side * 0.2 * squash;
    const ey = eyeY;
    p.fill({ x: ex - eyeR, y: ey - eyeR * closing, w: 2 * eyeR, h: 2 * eyeR * closing }, mix(WHITE, cs.surfaceContainerHighest, 0.12), eyeR);
    const px = ex + look.x * eyeR * 0.45;
    const py = ey + (look.y * 0.45 + 0.28 * sadEyes) * eyeR * closing;
    const pupil = eyeR * 0.5;
    p.fill({ x: px - pupil, y: py - pupil * closing, w: 2 * pupil, h: 2 * pupil * closing }, cs.onSurface, pupil);
    p.fill({ x: px - pupil * 0.1, y: py - pupil * 0.65 * closing, w: pupil * 0.55, h: pupil * 0.55 * closing }, alpha(WHITE, 0.9), pupil * 0.3);
  }
  // Its mouth: a smile that grows as it cheers and turns over where it droops.
  const curve = 0.35 + 0.95 * Math.min(n.cheer, 1) - 1.5 * Math.min(n.sad, 1);
  const mouth: Point[] = [];
  for (let i = 0; i <= 6; i++) {
    const t = (i / 6) * 2 - 1;
    mouth.push({ x: centre.x + t * side * 0.13 * squash, y: centre.y + side * 0.2 * stretch + (1 - t * t) * curve * side * 0.075 });
  }
  s.stroke(mouth, 2, alpha(cs.onTertiaryContainer, 0.9));
  // Its cheeks, and its hands, which go up as it cheers.
  s.dot({ x: centre.x - side * 0.31, y: centre.y + side * 0.12 }, side * 0.07, alpha(cs.error, 0.22 + 0.2 * n.cheer));
  s.dot({ x: centre.x + side * 0.31, y: centre.y + side * 0.12 }, side * 0.07, alpha(cs.error, 0.22 + 0.2 * n.cheer));
  const wave = swing(n.ph, 1.6, 0.25) * 0.08 * (n.cheer * n.e);
  for (const dx of [-1, 1]) {
    const up = Math.min(n.cheer, 1);
    const hand = { x: centre.x + dx * side * (0.5 - 0.08 * up), y: centre.y + side * (0.18 - 0.62 * up + 0.1 * n.sad) + dx * wave * side };
    s.dot(hand, side * 0.09, shade(base, 0.08));
    s.dot({ x: hand.x - side * 0.02, y: hand.y - side * 0.03 }, side * 0.03, alpha(WHITE, 0.4));
  }
  // A drop of sweat where it failed, which runs down its face.
  if (n.sad > 0.4) {
    const u = fract(n.ph * 0.7);
    const drop = { x: centre.x + side * 0.38, y: centre.y - side * 0.3 + side * 0.4 * (u * n.e) };
    s.dot(drop, side * 0.05, alpha(mix(WHITE, cs.primaryFixedDim, 0.4), 0.85 * n.sad));
  }
}

/**
 * Where the helper looks, from -1 to 1 on each side: at the pointer as far as the pointer is over the picture, and at the parcel
 * where it is not. Its eyes go there on a spring of their own, from where the helper stands and to where the parcel is whatever each
 * does by itself (a breath, a hop, the squash of the stamp): a target that moved with them would never let the spring come to rest,
 * and the picture would ask for a frame of every refresh for as long as it is awake, not of the pace of what goes on by itself.
 */
function mateLook(s: Scene, body: Point): Point {
  const { f, cam, n, st } = s;
  const to = cam.at(n.x, BELT_Y - 0.06 - 0.81 * n.slide + (PARCEL.h * (1 - 0.84 * f.gone)) / 2, 0);
  const pull = n.pres;
  const towards = { x: to.x + (n.gaze.x - to.x) * pull, y: to.y + (n.gaze.y - to.y) * pull };
  const dx = towards.x - body.x;
  const dy = towards.y - body.y;
  const reach = Math.max(Math.hypot(dx, dy), 1);
  const k = Math.min(reach / (cam.scale * 1.2), 1) / reach;
  return {
    x: ease(f.motions, st, "cv.pupilX", dx * k, SPRINGS.fastSpatial, f.now),
    y: ease(f.motions, st, "cv.pupilY", dy * k, SPRINGS.fastSpatial, f.now),
  };
}
