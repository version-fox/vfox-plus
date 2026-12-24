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

// What the parts of one frame of the orbit share (orbitView of mygo/ui/picture/orbit.go): where it is, how awake it is, what it is the
// picture of and where the parts of its story are, and the small tools that its parts draw with: discs, lights, the colours that a
// light sky and a dark one pick, and where the bead of the task and the occupant of the seat are.

import { clamp01 } from "./activity-model";
import type { Painting } from "./activity-paint";
import type { Point } from "./camera";
import { alpha, css, mix, WHITE, type Color, type Palette } from "./color";
import { position } from "./motion";
import { arc, KICK, MOON_SPRING, MOONS, PORT, pull, SEAT, SHAKE_LEN, SKY_RINGS, spot } from "./orbit-sky";
import type { OrbitSky } from "./orbit-state";
import { moonTarget, type Cast, type OrbitStory } from "./orbit-story";
import type { Painter } from "./paint";
import { SPRINGS } from "./spring";

/** The room under the ring for the name, besides that of a line of text. */
export const LABEL_ROOM = 18;
/** Where the chip of the tasks that wait is, from the right edge and the top. */
export const CHIP_END = 12;
export const CHIP_Y = 22;

/** What the parts of one frame share. */
export interface View {
  s: Painting;
  p: Painter;
  cs: Palette;
  sky: OrbitSky;
  story: OrbitStory;
  cast: Cast;
  /** The rectangle of the picture. */
  r: { x: number; y: number; w: number; h: number };
  c: Point;
  /** The radius of the ring, and the unit of the sizes of the orbit: the radius over 108. */
  radius: number;
  u: number;
  /** The energy and the phase of the clock of the picture, and how much the pointer acts: how near it is, as far as the picture is awake. */
  e: number;
  ph: number;
  w: number;
  /** Where the pointer's mass is, in the picture. */
  q: Point;
  /** The room under the ring for its name. */
  bottom: number;
  /** Whether the scheme is a dark one (isDark). */
  dark: boolean;
  /** How long ago the task ended, in seconds, and a long time where it did before the picture saw anything. */
  since: number;
  /**
   * How far the trade of places has come as it is drawn (the spring's, and the lunge of a task that failed); where the bead of the task
   * and the occupant of the seat rest on the ring, where they are, and how large; and how far the middle is shaken, in px.
   */
  travel: number;
  bRing: Point;
  aRing: Point;
  bAt: Point;
  aAt: Point;
  bSize: number;
  aSize: number;
  shake: number;
}

/**
 * Where the ring is, and how large: as large as fits under the chip of the tasks that wait and over the name. (The desktop's is the
 * same: a chip that the ring comes near is no more than a chip over beads.)
 */
export function orbitRing(s: Pick<Painting, "f" | "size">): { center: Point; radius: number } {
  const { f, size } = s;
  const bottom = (LABEL_ROOM + 14) * f.text;
  const radius = Math.max(Math.min((size.h - bottom - 28) / 2 - 6, size.w * 0.3, 108), 40);
  return { center: { x: size.w / 2, y: (size.h - bottom) / 2 + 6 }, radius };
}

/** The disc of the diameter `size` at (x, y). */
export function disc(p: Painter, x: number, y: number, size: number, color: Color): void {
  if (color.a <= 0 || size <= 0) return;
  const { ctx } = p;
  ctx.beginPath();
  ctx.arc(x, y, size / 2, 0, 2 * Math.PI);
  ctx.fillStyle = css(color);
  ctx.fill();
}

/** Fills the disc of `radius` at (x, y) with a gradient of `stops` that spreads from the middle of it out to `reach`. */
function gradient(p: Painter, x: number, y: number, radius: number, stops: readonly (readonly [number, Color])[], reach = radius): void {
  const { ctx } = p;
  const paint = ctx.createRadialGradient(x, y, 0, x, y, reach);
  // A canvas that has no gradients, as a recording of a test, is filled with what the middle of them is.
  if (typeof paint?.addColorStop === "function") {
    for (const [at, color] of stops) paint.addColorStop(at, css(color));
    ctx.fillStyle = paint;
  } else ctx.fillStyle = css(stops[0][1]);
  ctx.beginPath();
  ctx.arc(x, y, radius, 0, 2 * Math.PI);
  ctx.fill();
}

/** A soft light of `color` around (x, y), out to `radius`, which is `strength` strong at its middle. */
export function glow(p: Painter, x: number, y: number, radius: number, strength: number, color: Color): void {
  if (strength < 0.004 || radius < 1) return;
  gradient(p, x, y, radius, [
    [0, alpha(color, strength)],
    [0.45, alpha(color, strength * 0.38)],
    [1, alpha(color, 0)],
  ]);
}

/** A ring of light of `color`, `width` wide and `strength` strong, of the radius `radius` around (x, y). */
export function shock(p: Painter, x: number, y: number, radius: number, width: number, strength: number, color: Color): void {
  if (strength < 0.004 || radius < 0.5) return;
  const reach = radius + width;
  const inner = Math.max((radius - width) / reach, 0);
  gradient(p, x, y, reach, [
    [0, alpha(color, 0)],
    [inner, alpha(color, 0)],
    [radius / reach, alpha(color, strength)],
    [1, alpha(color, 0)],
  ]);
}

/** The part of x after its point. */
export const frac = (x: number) => x - Math.floor(x);

/**
 * The colour of a light of the colour `colour`: in a dark sky the colour itself, and in a light one that of its container, which is
 * clean where the colour itself is dark and goes muddy over a light ground, as dirt does.
 */
export function pick(v: View, colour: Color, container: Color): Color {
  return v.dark ? colour : container;
}

/**
 * The colour of what became of the task: the primary one while it waits and runs, and, as it ends, the one that says how, which the colour
 * of the sky goes over in a third of a second. A use that came in is tertiary, an unuse that let go secondary, a failure the error one, and
 * a task that was cancelled has none but the outline.
 */
export function accent(v: View): Color {
  const { cs, cast: c } = v;
  const base = pick(v, cs.primary, cs.primaryFixedDim);
  let end: Color;
  if (c.failed) end = pick(v, cs.error, cs.errorContainer);
  else if (c.cancelled) end = cs.outline;
  else if (c.done && c.unuse) end = pick(v, cs.secondary, cs.secondaryContainer);
  else if (c.done) end = pick(v, cs.tertiary, cs.tertiaryContainer);
  else return base;
  return mix(base, end, clamp01(v.since / 0.35));
}

/**
 * The colour of a tone of a star, a speck or a bead of the sky: in a dark sky they are light, and in a light one they are the containers
 * of the scheme, as sparks of pastel are, which stay clean over a light ground where the colours themselves go brown (the halo of a star
 * there, a white core in it).
 */
export function tone(v: View, which: number): Color {
  const { cs } = v;
  if (v.dark) {
    if (which === 1) return cs.primaryFixedDim;
    if (which === 2) return cs.tertiary;
    return cs.onSurface;
  }
  if (which === 1) return cs.tertiaryContainer;
  if (which === 2) return cs.secondaryContainer;
  return cs.primaryFixedDim;
}

/** How much more of their light the stars and the dust have in a light sky, where they are on a light ground. */
export function brighten(v: View): number {
  return v.dark ? 1 : 1.7;
}

/**
 * Paints a spark of the sky of the tone `which` at (x, y), `size` px across and `strength` strong: a light one with its own light round it
 * in a dark sky, and in a light one a white core in a halo of the colour of its tone, which reads over a light ground where a dot of the
 * colour alone is dust.
 */
export function spark(v: View, x: number, y: number, size: number, strength: number, which: number): void {
  const col = tone(v, which);
  if (v.dark) {
    disc(v.p, x, y, size * 2.7, alpha(col, strength * 0.2));
    disc(v.p, x, y, size, alpha(col, strength));
    return;
  }
  disc(v.p, x, y, size * 3.1, alpha(col, Math.min(strength * 0.85, 0.9)));
  disc(v.p, x, y, size * 1.15, alpha(WHITE, Math.min(strength * 1.4, 0.95)));
}

/** Where the pointer's mass is from the middle, in radii of the ring, from -1.6 to 1.6 in each direction. */
export function look(v: View): Point {
  return {
    x: Math.min(Math.max((v.q.x - v.c.x) / v.radius, -1.6), 1.6),
    y: Math.min(Math.max((v.q.y - v.c.y) / v.radius, -1.6), 1.6),
  };
}

/** The direction of the light that falls on what is at `at`, as a unit vector towards it: from above and the left, and turned to the pointer where it is near. */
export function light(v: View, at: Point): Point {
  let [lx, ly] = [-0.55, -0.83];
  if (v.w > 0.01) {
    const [vx, vy] = [v.q.x - at.x, v.q.y - at.y];
    const dist = Math.hypot(vx, vy);
    if (dist > 1) {
      const near = Math.min(0.8 * v.w * Math.exp(-((dist / (170 * v.u)) ** 2)), 0.8);
      lx = lx * (1 - near) + (vx / dist) * near;
      ly = ly * (1 - near) + (vy / dist) * near;
      const length = Math.hypot(lx, ly);
      [lx, ly] = [lx / length, ly / length];
    }
  }
  return { x: lx, y: ly };
}

/**
 * The lunge of a task that failed: how far along its way the bead goes, a share of the trade, before it is thrown back, and how long it
 * takes to get there.
 */
export const LUNGE_REACH = 0.42;
export const LUNGE_LEN = 0.3;

/**
 * How far the bead of a task that failed has gone at the age `t` of its end, as a share of the trade of places, from 0: it throws itself
 * at the seat for LUNGE_LEN and is thrown back past where it was, and settles there, on the spring of the fast spatial motion.
 */
export function lunge(t: number): number {
  if (t <= 0) return 0;
  if (t < LUNGE_LEN) return LUNGE_REACH * Math.sin(((Math.PI / 2) * t) / LUNGE_LEN);
  return LUNGE_REACH * (1 - position(SPRINGS.fastSpatial, t - LUNGE_LEN));
}

/** The weight that a part has in the middle, from 0 to 1: what the seat shakes, and what the corona and the halo are of. */
export function seatOf(travel: number): { occupant: number; bead: number } {
  const b = Math.min(Math.max(travel, 0), 1);
  return { occupant: 1 - b, bead: b };
}

/** The ellipse of sky ring `i`: how far across and up it reaches, in px. */
export function skyRing(v: View, i: number): { rx: number; ry: number } {
  const ring = SKY_RINGS[i];
  const rx = Math.max((ring.share * v.r.w) / 2, ring.floor * v.radius);
  return { rx, ry: rx * ring.flat };
}

/**
 * Puts the bead of the task and the occupant of the seat where the story has them: the trade of places along two arcs, the bead on the
 * ring where it waits or goes round, and the lean of both to the pointer. The occupant is shaken in the middle where a task failed.
 */
export function place(v: View): void {
  const { story: st, cast: c, u } = v;
  let t = st.travel.x;
  if (c.failed && !v.s.f.still) {
    // A use throws the bead at the seat, an unuse throws it out of it; each is thrown back.
    t += (c.unuse ? -1 : 1) * lunge(v.since);
  }
  v.travel = t;
  const breath = 0.5 + 0.5 * Math.sin(2.1 * v.ph);
  const ring = v.radius * (1 - 0.09 * st.gather.x * breath * v.e);
  v.bRing = { x: v.c.x + ring * Math.cos(PORT + st.off.x), y: v.c.y + ring * Math.sin(PORT + st.off.x) };
  v.aRing = spot(v.c, v.radius, SEAT, v.e * 3.5 * Math.cos(1.2 * v.ph + 0.8), v.e * 2 * Math.sin(1.2 * v.ph + 0.8), 0);
  v.bAt = arc(v.bRing, v.c, 0.32, t);
  v.aAt = arc(v.c, v.aRing, -0.32, t);
  const r = v.radius;
  v.bSize = Math.min(Math.max(0.34 * r + (0.82 * r - 0.34 * r) * t, 0.2 * r), 0.96 * r);
  v.aSize = Math.min(Math.max(0.52 * r + (0.24 * r - 0.52 * r) * t, 0.18 * r), 0.62 * r);
  for (const at of [v.bAt, v.aAt]) {
    const lean = pull(at.x, at.y, v.q.x, v.q.y, v.w, 0.05, 120 * u);
    at.x += lean.x;
    at.y += lean.y;
  }
  v.shake = 0;
  if (c.failed && !v.s.f.still && v.since < SHAKE_LEN) {
    v.shake = Math.sin(v.since * 48) * (1 - v.since / SHAKE_LEN) * 5 * u;
  }
}

/**
 * Moves the moons: each is drawn along its ring towards the pointer, as far as it is near and the picture awake, and is sent off along it
 * by a task that came in, and each goes home on a spring of its own. Says whether one has not come to rest.
 */
export function stepMoons(v: View, still: boolean): boolean {
  const st = v.story;
  if (still) {
    for (const moon of st.moons) moon.jump(0);
    return false;
  }
  // The kick of a use that came in: each moon is thrown along its ring, alternately the one way and the other.
  if (v.cast.done && !v.cast.unuse && st.endedAt !== null && st.kicked !== st.endedAt) {
    st.kicked = st.endedAt;
    st.moons.forEach((moon, i) => (moon.v += KICK[i]));
  }
  let rests = true;
  MOONS.forEach((moon, i) => {
    const { rx, ry } = skyRing(v, moon.ring);
    const towards = Math.atan2((v.q.y - v.c.y) / ry, (v.q.x - v.c.x) / rx);
    rests = st.moons[i].step(MOON_SPRING, moonTarget(moon.angle, towards, v.w), v.sky.dt) && rests;
  });
  return !rests;
}
