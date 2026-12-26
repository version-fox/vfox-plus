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

// The sky of the orbit (mygo/ui/picture/orbit_air.go): the lights behind it, the clouds and stars, the dust and the beaded rings that
// spread across a wide picture with the moons that go round them and the tasks of the family that ended, which are small in the sky.
// None of it says anything of the task but its colour: it is what the picture is made of, and what a picture at rest has to be more than
// a ring.

import { clamp01 } from "./activity-model";
import { alpha, avatarColors, WHITE, type Color } from "./color";
import {
  CLOUDS,
  DEPTHS,
  drawn,
  DUST_RINGS,
  dust,
  ECHO_SLOTS,
  ellipse,
  MOON_SHAPES,
  MOONS,
  pull,
  SKY_RINGS,
  skyStars,
  swell,
} from "./orbit-sky";
import {
  accent,
  brighten,
  disc,
  glow,
  light,
  look,
  pick,
  skyRing,
  spark,
  tone,
  type View,
} from "./orbit-view";
import { shapeOf } from "./shapes";

/** Paints the light behind the orbit: the colour of what became of the task, which swells with the pulse of the seat while the picture is awake, and the light of the pointer on the ground. */
export function nebula(v: View): void {
  const { cs, p, cast: c } = v;
  const col = accent(v);
  let strength = 0.2;
  if (c.done) strength = 0.26;
  else if (c.cancelled) strength = 0.1;
  else if (!c.has) strength = 0.16;
  if (!v.dark) strength *= 1.3;
  const wave = swell(v.ph);
  strength += v.e * (0.06 + 0.05 * wave);
  // The lights are as wide as the eye sees them: a glow costs the software renderer by its area, and the last of its radius is of less
  // light than a step of the colours.
  if (drawn("nebula")) {
    glow(p, v.c.x, v.c.y, v.radius * 0.86 * (1 + 0.05 * v.e * wave), strength * 1.1, col);
    // A second light, off to the side, of the colour next to it.
    const other = c.done || c.failed ? pick(v, cs.secondary, cs.secondaryContainer) : pick(v, cs.tertiary, cs.tertiaryContainer);
    glow(p, v.c.x + v.radius * 0.62, v.c.y - v.radius * 0.3, v.radius * 0.5, 0.13 + v.e * 0.05, other);
  }
  // The pointer is a light of its own on the ground, where the picture is awake and it is near.
  if (v.w > 0.01 && drawn("pointer")) glow(p, v.q.x, v.q.y, 48 * v.u, v.w * 0.2, pick(v, cs.primary, cs.primaryFixedDim));
}

/** The colour of a cloud of light of the tone `which`: the primary one, the tertiary one or the secondary one, in a light sky those of the containers. */
function cloudTone(v: View, which: number): Color {
  const { cs } = v;
  if (which === 1) return pick(v, cs.tertiary, cs.tertiaryContainer);
  if (which === 2) return pick(v, cs.secondary, cs.secondaryContainer);
  return pick(v, cs.primary, cs.primaryFixedDim);
}

/**
 * Paints the clouds of light of a plane of the sky (0 behind the ring, 1 in front of it): soft lights that spread the sky across the
 * picture, whatever its width, and drift as it is awake. The nearer plane moves more against the pointer, and the clouds of it are drawn
 * to it.
 */
export function clouds(v: View, plane: number): void {
  if (!drawn("clouds")) return;
  const { r, p, u } = v;
  const at = look(v);
  // How large the clouds are as the picture is wider than a phone: a little smaller, for a light costs the software renderer by its area
  // (a wide picture has most of it to cover), and the sides of it are sky, too, which the rings, the stars and the moons spread across it.
  const wide = 1 - 0.28 * clamp01((r.w - 360) / 920);
  const boost = v.dark ? 1 : 1.9;
  for (const cloud of CLOUDS) {
    if (cloud.plane !== plane) continue;
    let x = r.x + cloud.x * r.w;
    let y = v.c.y - cloud.up * v.radius;
    if (v.e > 0) {
      x += v.e * (6 + 10 * plane) * u * Math.sin(cloud.rate * v.ph + cloud.phase);
      y += v.e * 5 * u * Math.cos(0.8 * cloud.rate * v.ph + cloud.phase * 1.3);
      x -= at.x * (8 + 14 * plane) * u * v.w;
      y -= at.y * (5 + 8 * plane) * u * v.w;
      if (plane === 1) {
        const lean = pull(x, y, v.q.x, v.q.y, v.w, 0.06, 120 * u);
        x += lean.x;
        y += lean.y;
      }
    }
    const strength = cloud.alpha * boost * (1 + 0.22 * v.e * Math.sin(0.6 * v.ph + cloud.phase));
    glow(p, x, y, cloud.reach * u * wide, Math.min(strength, 0.6), cloudTone(v, cloud.tone));
  }
}

/** Paints the stars, which twinkle and drift, move against the pointer by their depth, and are drawn to it. */
export function stars(v: View): void {
  if (!drawn("stars")) return;
  const { r, p, u } = v;
  const top = r.y + 8;
  const height = r.h - v.bottom - 16;
  const at = look(v);
  const chip = v.s.f.pipeline.queue.length > 0;
  for (const star of skyStars()) {
    const kind = DEPTHS[star.depth];
    let x = r.x + star.x * r.w;
    let y = top + star.y * height;
    // What the chip of the tasks that wait covers has no star.
    if (chip && x > r.x + r.w - 96 && y < r.y + 44) continue;
    let strength = kind.alpha;
    if (v.e > 0) {
      const drift = v.e * kind.drift * u;
      x += drift * Math.sin(0.31 * v.ph + star.phase);
      y += drift * 0.7 * Math.cos(0.27 * v.ph + star.phase * 1.3);
      // Against the pointer, as the nearer the more.
      x -= at.x * kind.parallax * u * v.w;
      y -= at.y * kind.parallax * u * v.w * 0.6;
      const lean = pull(x, y, v.q.x, v.q.y, v.w, 0.07 * (star.depth + 1), 80 * u);
      x += lean.x;
      y += lean.y;
      strength *= 1 - v.e * kind.twinkle * 0.5 * (1 - Math.sin(v.ph * (0.9 + 0.35 * star.depth) + star.phase * 2));
    }
    const size = star.size * u;
    const shine = Math.min(strength * brighten(v), 0.95);
    if (v.dark) {
      const col = tone(v, star.tone);
      // The nearer are out of focus a little: a soft disc round each.
      if (star.depth > 0) disc(p, x, y, size * 2.7, alpha(col, shine * 0.2));
      disc(p, x, y, size, alpha(col, shine));
    } else {
      spark(v, x, y, size, shine, star.tone);
    }
    if (star.depth === 2 && drawn("glints")) {
      // The nearest glint: a small cross that flares as the star twinkles.
      const flare = Math.max(Math.sin(v.ph * 1.1 + star.phase * 2), 0) ** 4 * v.e;
      const reach = size * (1.5 + 1.6 * flare);
      const cross = v.dark ? alpha(tone(v, star.tone), shine * 0.5) : alpha(WHITE, Math.min(shine * 0.9, 0.9));
      p.fill({ x: x - reach, y: y - 0.4 * u, w: 2 * reach, h: 0.8 * u }, cross, 0.4 * u);
      p.fill({ x: x - 0.4 * u, y: y - reach, w: 0.8 * u, h: 2 * reach }, cross, 0.4 * u);
    }
  }
}

/**
 * Paints the rings of dust, which are ellipses round the middle: the half of them behind it before the ring is drawn and the half before
 * it after, so that the rings go round the orbit. The specks shimmer, and each ring sways a little.
 */
export function dustRings(v: View, front: boolean): void {
  if (!drawn("dust")) return;
  const rings = dust();
  DUST_RINGS.forEach((kind, ring) => {
    const rx = Math.min(kind.rx * v.radius, v.r.w / 2 - 10);
    const ry = kind.ry * v.radius;
    const sway = v.e * kind.sway * Math.sin(0.5 * v.ph + ring * 1.7);
    const [tiltSin, tiltCos] = [Math.sin(kind.tilt), Math.cos(kind.tilt)];
    for (const speck of rings[ring]) {
      const angle = speck.angle + sway + v.e * 0.012 * Math.sin(0.9 * v.ph + speck.phase);
      const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
      if (sin >= 0 !== front) continue;
      const [x, y] = [rx * cos, ry * sin];
      const px = v.c.x + x * tiltCos - y * tiltSin;
      const py = v.c.y + x * tiltSin + y * tiltCos;
      // Nearer specks are larger and brighter.
      const near = 0.5 + 0.5 * sin;
      const strength = (0.26 + 0.44 * near) * (1 - v.e * 0.55 * 0.5 * (1 - Math.sin(0.8 * v.ph + speck.phase))) * brighten(v);
      // What is over the middle is not a speck of the rings but of the seat: the rings go behind its light.
      const shown = clamp01((Math.hypot(px - v.c.x, py - v.c.y) / v.radius - 0.46) / 0.14);
      if (shown === 0) continue;
      const lean = pull(px, py, v.q.x, v.q.y, v.w, 0.1, 70 * v.u);
      const size = speck.size * (0.8 + 0.4 * near) * v.u;
      const shine = Math.min(strength, 0.95) * shown;
      if (v.dark) disc(v.p, px + lean.x, py + lean.y, size, alpha(tone(v, speck.tone), shine));
      else spark(v, px + lean.x, py + lean.y, size * 0.8, shine, speck.tone);
    }
  });
}

/**
 * Paints the beaded rings of the sky, which are ellipses round the middle that spread with the width of the picture, the half of them
 * behind the ring before it is drawn and the half before it after, and the moons that go round them and the tasks that ended, which rest
 * on them.
 */
export function skyRings(v: View, front: boolean): void {
  if (drawn("rings")) ringBeads(v, front);
  moons(v, front);
  echoes(v, front);
}

/** Paints the beads of the rings of the sky: small lights that shimmer, with a larger lamp at every eighth. */
function ringBeads(v: View, front: boolean): void {
  const { r, p } = v;
  const limit = r.y + r.h - v.bottom;
  SKY_RINGS.forEach((ring, i) => {
    const { rx, ry } = skyRing(v, i);
    const [tiltSin, tiltCos] = [Math.sin(ring.tilt), Math.cos(ring.tilt)];
    const sway = v.e * 0.02 * Math.sin(0.4 * v.ph + i * 2.1);
    for (let j = 0; j < ring.beads; j++) {
      const angle = (j / ring.beads) * 2 * Math.PI + sway;
      let { x, y, depth } = ellipse(v.c, rx, ry, angle, tiltSin, tiltCos);
      if (depth >= 0 !== front || x < r.x - 4 || x > r.x + r.w + 4 || y > limit) continue;
      // What is over the middle is not a bead of the rings but of the seat.
      const shown = clamp01((Math.hypot(x - v.c.x, y - v.c.y) / v.radius - 0.5) / 0.14);
      if (shown === 0) continue;
      const near = 0.5 + 0.5 * depth;
      const shimmer = 0.5 + 0.5 * Math.sin(1.3 * v.ph + j * 0.7 + i);
      const strength = (0.2 + 0.34 * near) * (1 - v.e * 0.5 * shimmer) * brighten(v);
      let size = (1.25 + 0.9 * near) * v.u;
      const lamp = j % 8 === 0;
      if (lamp) size *= 1.8;
      const lean = pull(x, y, v.q.x, v.q.y, v.w, 0.08, 70 * v.u);
      x += lean.x;
      y += lean.y;
      const col = tone(v, i);
      const shine = Math.min(strength, 0.95) * shown;
      if (lamp) disc(p, x, y, size * 2.6, alpha(col, shine * 0.22));
      disc(p, x, y, size, alpha(col, shine));
    }
  });
}

/** The colours of a moon of the tone `which`, and of the edge of it: in a dark sky the light colours of the scheme, in a light one the containers, with the colour on them for the edge. */
function moonColours(v: View, which: number): { body: Color; edge: Color } {
  const { cs } = v;
  if (v.dark) {
    if (which === 1) return { body: cs.tertiary, edge: cs.tertiaryContainer };
    if (which === 2) return { body: cs.secondary, edge: cs.secondaryContainer };
    return { body: cs.primaryFixedDim, edge: cs.primaryContainer };
  }
  if (which === 1) return { body: cs.tertiaryContainer, edge: cs.tertiary };
  if (which === 2) return { body: cs.secondaryContainer, edge: cs.secondary };
  return { body: cs.primaryContainer, edge: cs.primary };
}

/**
 * Paints the moons, which go round their rings while the picture is awake, are drawn along them by the pointer, and are sent off by a
 * task that came in: each rests where the table says (MOONS) and goes there on a spring of its own.
 */
function moons(v: View, front: boolean): void {
  if (!drawn("moons")) return;
  const { p } = v;
  MOONS.forEach((moon, i) => {
    const ring = SKY_RINGS[moon.ring];
    const { rx, ry } = skyRing(v, moon.ring);
    const [tiltSin, tiltCos] = [Math.sin(ring.tilt), Math.cos(ring.tilt)];
    const angle = moon.angle + v.story.moons[i].x + v.e * moon.reach * Math.sin(moon.rate * v.ph + moon.phase);
    const { x, y, depth } = ellipse(v.c, rx, ry, angle, tiltSin, tiltCos);
    if (depth >= 0 !== front || x < v.r.x - 20 || x > v.r.x + v.r.w + 20) return;
    const lean = pull(x, y, v.q.x, v.q.y, v.w, 0.06, 90 * v.u);
    const at = { x: x + lean.x, y: y + lean.y };
    const near = 0.5 + 0.5 * depth;
    // The shape is filled at one size and scaled into place on the desktop, so that its mask is the same wherever the moon is.
    const base = moon.size * v.u * 1.1;
    const k = 0.85 + 0.3 * near;
    const size = (base / 1.1) * k;
    const { body, edge } = moonColours(v, moon.tone);
    const outline = p.res.outline(MOON_SHAPES[i]);
    // A halo of the colour of its edge, a rim that is the shape again a little larger and under it, and the body.
    disc(p, at.x, at.y, size * 2.3, alpha(edge, 0.16));
    const turn = v.e * (0.4 + 0.15 * i) * v.ph;
    p.shape(outline, at.x, at.y, base * k, turn, alpha(edge, 0.7));
    p.shape(outline, at.x - 0.05 * size, at.y - 0.07 * size, base * 0.89 * k, turn, body);
    const lit = light(v, at);
    disc(p, at.x + lit.x * size * 0.2, at.y + lit.y * size * 0.2, size * 0.3, alpha(WHITE, 0.4));
  });
}

/** The colour of what became of a task that ended: the tertiary one for one that came through, the error one for one that failed and the outline for one that was cancelled, none where it is none of them. */
function echoTint(v: View, status: string): Color | null {
  const { cs } = v;
  if (status === "succeeded") return cs.tertiary;
  if (status === "failed") return cs.error;
  if (status === "cancelled") return cs.outline;
  return null;
}

/**
 * Paints the tasks of the family that ended before the one that is shown, small in the sky: the shape and the colours of their plugin, a
 * light in the colour of what became of each, and a dot of it.
 */
function echoes(v: View, front: boolean): void {
  if (!drawn("echoes")) return;
  const { cs, p } = v;
  const ended = v.cast.echoes;
  for (let i = 0; i < Math.min(ended.length, ECHO_SLOTS.length); i++) {
    const slot = ECHO_SLOTS[i];
    const ring = SKY_RINGS[slot.ring];
    const { rx, ry } = skyRing(v, slot.ring);
    const [tiltSin, tiltCos] = [Math.sin(ring.tilt), Math.cos(ring.tilt)];
    const angle = slot.angle + v.e * 0.05 * Math.sin(0.4 * v.ph + i * 1.9);
    const { x, y, depth } = ellipse(v.c, rx, ry, angle, tiltSin, tiltCos);
    if (depth >= 0 !== front || x < v.r.x - 20 || x > v.r.x + v.r.w + 20) continue;
    const lean = pull(x, y, v.q.x, v.q.y, v.w, 0.05, 90 * v.u);
    const at = { x: x + lean.x, y: y + lean.y };
    const k = 0.9 + 0.2 * (0.5 + 0.5 * depth);
    const size = 15 * v.u * k;
    const tint = echoTint(v, ended[i].status);
    const { background } = avatarColors(cs, ended[i].sdk);
    if (tint) disc(p, at.x, at.y, size * 1.9, alpha(tint, 0.16));
    p.shape(p.res.outline(shapeOf(ended[i].sdk)), at.x, at.y, 15 * v.u * k, 0, alpha(background, 0.62));
    if (tint) {
      disc(p, at.x + size * 0.4, at.y + size * 0.4, size * 0.46, alpha(cs.surfaceContainerLow, 0.9));
      disc(p, at.x + size * 0.4, at.y + size * 0.4, size * 0.3, tint);
    }
  }
}
