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

// What the end of an installation makes of the whole room, the same as the desktop's (mygo/ui/picture/conveyor_end.go), which is as
// loud where it failed as where it landed, in a way that reads without a colour: where a version landed the light of the room swells
// and a burst of confetti goes up from the shelf, with a shower from the ceiling where the picture is wide; where one failed the room
// is jolted, its lamps go out three times, and the station that jammed throws sparks and flashes red. Each is a function of the time
// since the end (conveyor-scene.ts prepares the numbers), which asks for nothing and is nothing a second and a half later, as the
// picture at rest has no trace of it.

import { clamp01, elapsed, seeded } from "./activity-model";
import { alpha, BLACK, mix, WHITE, type Color } from "./color";
import { HEAD_Y, shelfAt, stationAt } from "./conveyor-model";
import { detail, hash01 } from "./conveyor-motion";
import type { Scene } from "./conveyor-scene";
import type { Parcel } from "./scene";
import { SHAPE } from "./shapes";

/** How long the confetti of a version that landed is in the air, milliseconds. */
export const CONVEYOR_CONFETTI = 1800;

/** How many pieces of the confetti of a task there are at the least, which are the same wherever the picture is. */
const CONFETTI_PIECES = 22;

/**
 * The light of the whole room as it changes with the end of an installation: over the room, which it lights or darkens as far as
 * the swell or the flicker goes. It lies over the room and under what the end throws, so that the confetti and the sparks stay as
 * bright as they are, and under the signs and the names, which are drawn after it.
 */
export function roomLight(s: Scene): void {
  if (!detail("flash")) return;
  const { cs, p, r, n } = s;
  if (n.flash > 0.001) {
    // A swell of light: white and warm in a dark room, which it shows on, and the green of what landed in a light one.
    let light = mix(s.warm(), WHITE, 0.5);
    let strength = 0.22;
    if (!s.dark) {
      light = mix(cs.tertiaryContainer, WHITE, 0.35);
      strength = 0.3;
    }
    p.fill(r, alpha(light, strength * n.flash));
  } else if (n.dip > 0.001) {
    // The lamps go out: the room darkens, and the red of the alarm is in what is left.
    p.fill(r, alpha(BLACK, 0.34 * n.dip));
    p.fill(r, alpha(cs.errorContainer, 0.2 * n.dip));
  }
}

/**
 * The pieces of the confetti of a task, the same in every frame (see seeded), in the order that the desktop's generator gives them:
 * the first 22 are the same wherever the picture is, and the pieces that a wide picture has more are thrown after them.
 */
export function confettiPieces(
  { task }: Pick<Parcel, "task">,
  count = CONFETTI_PIECES,
): { angle: number; speed: number; rise: number; size: number }[] {
  const random = seeded(task);
  return Array.from({ length: count }, () => ({
    angle: random() * Math.PI * 2,
    speed: 0.8 + random() * 1.8,
    rise: 1.2 + random() * 1.9,
    size: 0.12 + random() * 0.1,
  }));
}

/**
 * Bursts over the shelf when a version lands: pieces of a few shapes, each thrown at its own speed, spinning and falling, and, where
 * the picture is wide, more of them and larger, with a shower from the ceiling over the whole room.
 */
export function confetti(s: Scene): void {
  if (!detail("confetti")) return;
  const { f, cs, cam } = s;
  const since = elapsed(f.now, f.ended);
  if (f.still || !f.done || !f.parcel || since >= CONVEYOR_CONFETTI) return;
  const t = since / 1000;
  const wide = s.wide();
  const colors = [cs.primary, cs.primaryFixedDim, cs.tertiary, cs.secondary, cs.tertiaryContainer];
  const outlines = [SHAPE.cookie9, SHAPE.clover4, SHAPE.sunny].map((shape) => s.p.res.outline(shape));
  const grow = 1 + 0.45 * wide;
  const reach = 1 + 0.4 * wide;
  confettiPieces(f.parcel, CONFETTI_PIECES + Math.trunc(34 * wide)).forEach(({ angle, speed, rise, size }, i) => {
    const x = shelfAt(s.lay) + Math.cos(angle) * speed * 0.7 * t * reach;
    const y = 1.35 + rise * t - 2.1 * t * t;
    const z = -0.1 + Math.sin(angle) * speed * 0.5 * t;
    const color = alpha(colors[i % colors.length], clamp01((1.7 - t) * 1.6));
    s.shape(outlines[i % outlines.length], cam.at(x, y, z), size * cam.scale * grow, t * 5 + angle, color);
  });
  shower(s, t, wide, colors);
}

/**
 * The confetti that falls from the ceiling of a wide room, across the whole of it, each piece a little turning board of a colour that
 * falls on its own beat after the burst has begun.
 */
function shower(s: Scene, t: number, wide: number, colors: readonly Color[]): void {
  if (wide < 0.25) return;
  const { r } = s;
  const count = Math.trunc(30 * wide);
  for (let i = 0; i < count; i++) {
    const u = (t - 0.05 - 0.55 * hash01(i, 101)) / 1.15;
    if (u <= 0 || u >= 1) continue;
    const x = r.x + r.w * (0.04 + 0.92 * hash01(i, 102)) + Math.sin(t * 3 + hash01(i, 103) * 6) * 10;
    const y = r.y - 8 + (0.5 * u * u + 0.5 * u) * r.h * 0.95;
    const size = (3 + 3 * hash01(i, 104)) * (1 + 0.3 * wide);
    const angle = t * (3 + 4 * hash01(i, 105)) + hash01(i, 106) * 6;
    const a = Math.min(u * 8, 1) * (1 - u * u);
    s.rotFill({ x: x - size, y: y - size * 0.6, w: 2 * size, h: 1.2 * size }, angle, size * 0.3, alpha(colors[i % colors.length], a));
  }
}

/**
 * What the station that jammed makes as the installation fails: sparks thrown from the parcel, which the weight draws back, and the
 * red of its lamp, which swells and goes out as it pulses.
 */
export function alarm(s: Scene): void {
  if (!detail("alarm")) return;
  const { f, cs, cam, n } = s;
  if (f.still || !f.failed || !f.parcel || n.tEnded >= 1.3) return;
  const t = n.tEnded;
  const x = stationAt(s.lay, Math.min(f.station, 3));
  // The lamp of the station: a red halo that pulses on its own beat as it fades.
  const lamp = cam.at(x + 0.72, HEAD_Y + 0.3, 0.86);
  const beat = 0.5 + 0.5 * Math.sin(t * 16);
  const fade = Math.exp(-t * 2.4);
  s.glow(lamp, 44 + 34 * beat * fade, alpha(cs.error, 0.75 * fade * (0.45 + 0.55 * beat)));
  // The sparks: each thrown up at its own angle and speed, and drawn down by its weight.
  const random = seeded(f.parcel.task + 7);
  for (let i = 0; i < 16; i++) {
    const angle = Math.PI * (0.12 + 0.76 * random());
    const speed = 1.3 + random() * 2.4;
    const life = 0.45 + random() * 0.5;
    if (t > life) continue;
    const at = cam.at(x + Math.cos(angle) * speed * t, 1.0 + Math.sin(angle) * speed * t - 2.6 * t * t, 0.1);
    const left = 1 - t / life;
    s.dot(at, 1.5 + 1.7 * left, alpha(mix(cs.error, WHITE, 0.55), left));
    s.glow(at, 10, alpha(cs.error, 0.5 * left));
  }
}
