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

// The seat of the orbit and what happens in it (mygo/ui/picture/orbit_seat.go): the occupant, which is what is in use before the task and
// after an unuse (it is anonymous: the picture does not know what it is), the bead of the task, which carries its plugin, the light and
// the rays of the sun that the bead is once it has the seat, the scope that it has in the sky, the flare of a version that comes in, the
// bloom of the whole sky that follows, and the shock of a press.

import { clamp01, elapsed } from "./activity-model";
import { alpha, avatarColors, BLACK, mix, WHITE, type Color } from "./color";
import { initial, initialScale } from "./dom";
import { breath, position } from "./motion";
import { bloomAt, drawn, flareAt, LOCK, POP, POP_TIME, SHOCK, SHOCK_PACE, SHOCK_TIME, spreadAt, swell } from "./orbit-sky";
import { SCOPE } from "./orbit-story";
import { accent, disc, frac, glow, light, pick, seatOf, shock, type View } from "./orbit-view";
import { SHAPE, shapeOf } from "./shapes";
import { SPRINGS } from "./spring";

/** How long the bead takes to take the colours of the plugin of another task, and to swell as it does, in seconds. */
const CHANGE_LEN = 0.45;

/** Draws the seat: the occupant, the lights of the bead of the task, the bead, and the flare of a version that came in. */
export function seat(v: View): void {
  occupant(v);
  ghost(v);
  corona(v);
  flare(v, true);
  traveller(v);
  flare(v, false);
}

/** How much the seat has swelled at a press, as a factor, from 1: it swells and settles on the fast spatial spring. */
function popOf(v: View): number {
  const t = elapsed(v.s.f.now, v.sky.pressedAt);
  if (!v.s.f.still && t < POP_TIME) return 1 + 0.1 * (1 - position(POP, t / 1000));
  return 1;
}

/**
 * Draws what is in the seat before the task and after an unuse: a calm shape with a halo of beads, the size of a seed, which the bead of
 * the task trades places with. It steps out to the ring as the bead comes in, and leaves nothing of itself that the picture could say a
 * name for.
 */
function occupant(v: View): void {
  const { cs, p } = v;
  const weight = seatOf(v.travel).occupant;
  const base = 0.52;
  const size = v.aSize;
  const at = { x: v.aAt.x + v.shake * weight, y: v.aAt.y };
  // In a light sky the seed is the pastel of the primary colour, which has the body that its container has not on a light ground.
  const colour = v.dark ? mix(cs.primaryContainer, cs.primary, 0.2) : mix(cs.primaryFixedDim, cs.primary, 0.2);
  const wave = swell(v.ph) * v.e;
  if (drawn("seed") && weight > 0.02) {
    // The light round it and a halo of beads, which shimmer as the picture is awake: it waits.
    glow(p, at.x, at.y, size * (1.4 + 0.2 * wave), (0.26 + 0.14 * wave) * weight, pick(v, cs.primary, cs.primaryFixedDim));
    const beads = 24;
    for (let j = 0; j < beads; j++) {
      const angle = (j / beads) * 2 * Math.PI;
      let strength = (0.34 + v.e * 0.3 * (0.5 + 0.5 * Math.sin(2.2 * v.ph + j * 0.9))) * weight;
      let col = cs.primary;
      if (!v.dark) {
        col = cs.primaryFixedDim;
        strength *= 1.4;
      }
      disc(p, at.x + Math.cos(angle) * size * 0.78, at.y + Math.sin(angle) * size * 0.78, 1.8 * v.u, alpha(col, Math.min(strength, 0.95)));
    }
  }
  p.shadow({ x: at.x - size / 2, y: at.y - size / 2, w: size, h: size }, size / 2, 0, 0.07 * size, 0.2 * size, alpha(BLACK, 0.2));
  const { scale, turn } = breath(v.e * weight, v.ph + 1.7);
  const k = (scale * popOf(v) * size) / (base * v.radius);
  p.shape(p.res.outline(SHAPE.cookie9), at.x, at.y, base * v.radius * k, turn, colour);
  if (drawn("halo")) {
    // A highlight on the side of the light, which the body does not get on the other side.
    const lit = light(v, at);
    glow(p, at.x + lit.x * size * 0.2, at.y + lit.y * size * 0.2, size * 0.36 * k, 0.3, WHITE);
  }
}

/** Draws where the bead of an unuse is going to rest, as a dashed ring on the ring of the beads, while it is in the seat. */
function ghost(v: View): void {
  const c = v.cast;
  const { bead } = seatOf(v.travel);
  if (!c.unuse || !c.has || c.done || bead < 0.05 || !drawn("traveller")) return;
  const size = 0.3 * v.radius;
  const width = 1.3 * v.u;
  v.p.stroke({ x: v.bRing.x - size / 2, y: v.bRing.y - size / 2, w: size, h: size }, alpha(v.cs.onSurfaceVariant, 0.5 * bead), size / 2, width, [3 * width, 3 * width]);
}

/**
 * The colour of the light of the sun that the bead is in the seat, and how much of it there is: the colour of what became of the task, a
 * little paler in a dark sky and as it is in a light one.
 */
function sunLight(v: View): { col: Color; amount: number } {
  let { bead } = seatOf(v.travel);
  let col = accent(v);
  if (v.dark) col = mix(col, WHITE, 0.18);
  if (v.cast.cancelled) bead = 0;
  return { col, amount: bead * bead };
}

/**
 * Draws the light of the sun round the bead that has the seat: a ring of rays of dots that turns slowly while the picture is awake. Where
 * the task failed it draws, round the middle, a broken ring of the colour of the error in their place, which shakes with what is in the
 * middle.
 */
function corona(v: View): void {
  const c = v.cast;
  if (!c.has || !drawn("corona")) return;
  const { p, cs } = v;
  if (c.failed) {
    // Five arcs of dots with gaps between them, round whatever is in the middle.
    const { occupant: weight, bead } = seatOf(v.travel);
    const middle = v.aSize * weight + v.bSize * bead;
    const at = { x: v.c.x + v.shake, y: v.c.y };
    const k = clamp01(v.since / 0.25);
    const beads = 40;
    const r = middle * 0.5 + 8 * v.u;
    for (let j = 0; j < beads; j++) {
      if (j % 8 >= 6) continue;
      const angle = (j / beads) * 2 * Math.PI;
      disc(p, at.x + r * Math.cos(angle), at.y + r * Math.sin(angle), 2.4 * v.u, alpha(cs.error, 0.75 * k));
    }
    return;
  }
  const { col, amount } = sunLight(v);
  if (amount < 0.02) return;
  const size = v.bSize;
  const at = { x: v.bAt.x + v.shake * amount, y: v.bAt.y };
  const wave = swell(v.ph) * v.e;
  // Twelve rays, each of dots that thin out, and every second shorter.
  const rays = 12;
  const turn = 0.2 * v.e * v.ph;
  const boost = v.dark ? 1 : 1.5;
  const levels = [0.5, 0.34, 0.2];
  for (let j = 0; j < rays; j++) {
    const angle = (j / rays) * 2 * Math.PI + turn;
    const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
    const n = 3 - (j % 2);
    for (let k = 0; k < n; k++) {
      const r = size * 0.5 + v.u * (6 + 5.5 * k * (1 + 0.2 * wave));
      const strength = levels[k] * amount * boost * (1 - v.e * 0.2 * (1 - Math.sin(1.3 * v.ph + j * 0.9)));
      disc(p, at.x + r * cos, at.y + r * sin, (2.6 - 0.6 * k) * v.u, alpha(col, Math.min(strength, 0.9)));
    }
  }
}

/**
 * Draws the bead of the task: the shape, the colours and the initial of its plugin, with the light that it gives while it runs and, once
 * it has the seat, the light of the sun. It is lit from above and the left, swells as another task takes its place and as the seat is
 * pressed, and takes the colours of what became of it.
 */
function traveller(v: View): void {
  const c = v.cast;
  if (!c.has || !drawn("traveller")) return;
  const { cs, p, story: st } = v;
  const f = v.s.f;
  const sdk = c.parcel.sdk;
  const { bead } = seatOf(v.travel);
  const size = v.bSize;
  const at = { x: v.bAt.x + v.shake * bead, y: v.bAt.y };
  let { background, foreground } = avatarColors(cs, sdk);
  // The colours cross from those of the plugin before it as another task takes its place, which swells as it does.
  const age = elapsed(f.now, st.changed) / 1000;
  let pop = 1;
  if (st.changed !== null && age < CHANGE_LEN && !f.still) {
    if (st.from !== "" && st.from !== sdk) {
      const before = avatarColors(cs, st.from).background;
      background = mix(before, background, age / CHANGE_LEN);
    }
    pop += 0.12 * (1 - position(POP, age));
  }
  // What became of it.
  const k = clamp01(v.since / 0.3);
  if (c.failed) {
    background = mix(background, cs.errorContainer, k);
    foreground = mix(foreground, cs.onErrorContainer, k);
  } else if (c.cancelled) {
    background = mix(background, cs.surfaceContainerHighest, k);
    foreground = mix(foreground, cs.onSurfaceVariant, k);
  }
  const gather = st.gather.x;
  const wave = swell(v.ph) * v.e;
  if (drawn("halo") && !c.cancelled) {
    // The light that it gives while it runs, and the one of the sun that it is where it has the seat.
    const amount = (0.1 + 0.3 * gather + 0.2 * bead) * (1 + 0.5 * wave);
    const colour = !v.dark && c.running ? cs.primaryFixedDim : accent(v);
    // As wide as the eye sees it, which is a part of the bead's size while the bead is large: a glow costs the software renderer by its area.
    glow(p, at.x, at.y, size * (1.1 + 0.5 * (1 - bead) + 0.15 * wave), amount, colour);
  }
  if (c.waiting && v.e > 0 && drawn("halo")) {
    // A task that waits sends a ring of light out of its bead, again and again.
    const w = frac(0.55 * v.ph);
    shock(p, at.x, at.y, size * (0.5 + 0.9 * w), size * 0.18, 0.34 * (1 - w) * v.e, accent(v));
  }
  const base = 0.82;
  p.shadow({ x: at.x - size / 2, y: at.y - size / 2, w: size, h: size }, size / 2, 0, 0.1 * size, 0.2 * size, alpha(BLACK, 0.26));
  const { scale: swollen, turn } = breath(v.e * (0.3 + 0.7 * bead), v.ph + 0.4);
  const scale = (swollen * pop * popOf(v) * size) / (base * v.radius);
  const rot = turn + 0.35 * gather * v.e * v.ph;
  const outline = p.res.outline(shapeOf(sdk));
  const lit = light(v, at);
  // The rim is the edge that the light falls on: the bead is drawn a little away from the light, over a shape of its light colour.
  p.shape(outline, at.x, at.y, base * v.radius * scale, rot, mix(background, WHITE, 0.55));
  p.shape(outline, at.x - lit.x * 0.8 * v.u, at.y - lit.y * 0.8 * v.u, base * v.radius * 0.965 * scale, rot, background);
  if (drawn("halo")) disc(p, at.x + lit.x * size * 0.16, at.y + lit.y * size * 0.16, size * 0.26, alpha(WHITE, 0.3));
  // The initial is written at its size and scaled about the middle of the bead, as the desktop's is.
  if (scale > 0) p.label(initial(sdk), at.x, at.y, base * v.radius * (initialScale(sdk) + 0.03) * scale, 800, foreground);
}

/**
 * Draws the flare of a version that comes in: a sudden light on the seat as the bead locks into it, which falls away on the slow effects
 * spring, and a cross of rays on it. The light is drawn behind the bead (`behind`), and the rays over it.
 */
function flare(v: View, behind: boolean): void {
  const c = v.cast;
  if (v.s.f.still || !c.done || c.unuse || !drawn("flare")) return;
  const fl = flareAt(v.since);
  if (fl < 0.01) return;
  const { p, cs } = v;
  const col = v.dark ? mix(accent(v), WHITE, 0.6) : mix(cs.primaryFixedDim, WHITE, 0.3);
  if (behind) {
    glow(p, v.c.x, v.c.y, v.radius * (0.9 + 0.6 * fl), 0.8 * fl, col);
    return;
  }
  const l = v.radius * (0.55 + 1.15 * fl);
  const w = (1.2 + 2.2 * fl) * v.u;
  const ray = v.dark ? alpha(WHITE, 0.9 * fl) : alpha(mix(cs.primary, WHITE, 0.35), 0.8 * fl);
  p.fill({ x: v.c.x - l, y: v.c.y - w / 2, w: 2 * l, h: w }, ray, w / 2);
  p.fill({ x: v.c.x - w / 2, y: v.c.y - l, w, h: 2 * l }, ray, w / 2);
  const d = l * 0.62;
  p.bar({ x: v.c.x - d, y: v.c.y - d }, { x: v.c.x + d, y: v.c.y + d }, w * 0.6, alpha(ray, 0.6 * fl));
  p.bar({ x: v.c.x - d, y: v.c.y + d }, { x: v.c.x + d, y: v.c.y - d }, w * 0.6, alpha(ray, 0.6 * fl));
}

/**
 * How far the scope has spread, from the seat (0) to where it rests (1), on the slow spatial spring, so that it goes a little past and
 * comes back. A task that ended before the picture saw it, and a task that is no use that came in, has it spread.
 */
export function spreadOf(v: View): number {
  if (v.s.f.still || !v.cast.done || v.cast.unuse) return 1;
  return spreadAt(v.since);
}

/**
 * Draws the scope of the task, where it acts, in the sky: for the user a wide ring round the whole picture, for one folder a frame with a
 * tab round the seat. It is solid where the bead has the seat (a use that came in, an unuse that has not yet) and else a ghost, dashed, of
 * where the task will act. It draws nothing of a task that says no scope.
 */
export function scope(v: View): void {
  const c = v.cast;
  if (!c.has || c.scope === SCOPE.none || !drawn("scope")) return;
  let solid = Math.min(Math.max(v.story.scope.x, 0), 1.1);
  const spread = spreadOf(v);
  // A scope that a task that is cancelled or failed did not make is a ghost, and a ghost of it is what waits and runs.
  if (c.cancelled || c.failed) solid = 0;
  let col = accent(v);
  if (!v.dark) col = mix(col, v.cs.tertiary, 0.55);
  if (c.scope === SCOPE.global) scopeGlobal(v, col, solid, spread);
  else if (c.scope === SCOPE.project) scopeProject(v, col, solid, spread);
}

/** Draws the wide ring of the user's scope: a ring of beads round everything, of which every second one is the ghost of it, and a light that goes round it while the picture is awake. */
function scopeGlobal(v: View, col: Color, solid: number, spread: number): void {
  const { r, p } = v;
  let rx = r.w / 2 - 14;
  let ry = Math.max((0.86 * (r.h - v.bottom)) / 2, 1.12 * v.radius);
  const reached = Math.min(Math.max(spread, 0), 1.08);
  rx *= reached;
  ry *= 0.35 + 0.65 * reached;
  const circumference = Math.PI * (3 * (rx + ry) - Math.sqrt((3 * rx + ry) * (rx + 3 * ry)));
  const n = Math.min(Math.max(Math.trunc(circumference / 13), 64), 180);
  const sway = v.e * 0.01 * Math.sin(0.5 * v.ph);
  for (let j = 0; j < n; j++) {
    const angle = (j / n) * 2 * Math.PI + sway;
    const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
    const [x, y] = [v.c.x + rx * cos, v.c.y + ry * sin];
    if (x < r.x - 4 || x > r.x + r.w + 4) continue;
    const near = 0.5 + 0.5 * sin;
    // The ghost is every second bead, and a lighter one.
    let strength = solid * (0.45 + 0.2 * near);
    const ghostly = j % 2 === 0;
    if (ghostly) strength += (1 - Math.min(solid, 1)) * 0.7;
    if (v.e > 0) strength += v.e * 0.4 * solid * (0.5 + 0.5 * Math.sin(3 * angle - 1.4 * v.ph)) ** 4;
    if (strength < 0.02) continue;
    let size = (1.9 + 1.0 * near) * v.u;
    if (ghostly) size *= 1 + 0.4 * (1 - Math.min(solid, 1));
    if (solid > 0.3) disc(p, x, y, size * 2.8, alpha(col, Math.min(strength * 0.2, 0.3)));
    disc(p, x, y, size, alpha(col, Math.min(strength, 0.95)));
  }
}

/** Draws the frame of the scope of one folder, which hugs the seat: four corners, and a tab on the top left, that snap in as the bead comes in, and are the ghost of it, shorter and fainter, before. */
function scopeProject(v: View, col: Color, solid: number, spread: number): void {
  const { p, u } = v;
  let half = v.radius * (0.66 + 0.9 * (1 - Math.min(Math.max(spread, 0), 1.2)));
  let arm = 0.27 * v.radius;
  const thick = 2.8 * u;
  const strength = Math.min(0.45 + 0.4 * solid, 0.85);
  if (solid < 0.5) arm *= 0.7 + 0.6 * solid;
  half *= 1 + 0.1 * v.e * Math.sin(1.6 * v.ph);
  for (const sx of [-1, 1]) {
    for (const sy of [-1, 1]) {
      const corner = { x: v.c.x + sx * half, y: v.c.y + sy * half };
      const x = sx > 0 ? corner.x - arm : corner.x;
      p.fill({ x, y: corner.y - thick / 2, w: arm, h: thick }, alpha(col, strength), thick / 2);
      const y = sy > 0 ? corner.y - arm : corner.y;
      p.fill({ x: corner.x - thick / 2, y, w: thick, h: arm }, alpha(col, strength), thick / 2);
    }
  }
  // The tab of a folder, on the top left of the frame.
  const [tabW, tabH] = [0.42 * v.radius, 0.1 * v.radius];
  const [left, top] = [v.c.x - half, v.c.y - half];
  p.fill({ x: left + thick, y: top - tabH, w: tabW, h: tabH }, alpha(col, strength * 0.34), tabH / 3);
  p.fill({ x: left + thick, y: top - tabH - thick / 2, w: tabW, h: thick }, alpha(col, strength), thick / 2);
}

/** How far across and up the bloom of the sky reaches, in px: for the user's scope across most of the picture, for a folder's about the seat. */
export function bloomReach(v: View): { rx: number; ry: number } {
  if (v.cast.scope === SCOPE.project) return { rx: 1.9 * v.radius, ry: 1.9 * v.radius };
  const rx = 0.4 * Math.min(v.r.w, 1100);
  const ry = Math.max(1.25 * v.radius, Math.min(0.3 * rx, (0.9 * (v.r.h - v.bottom)) / 2));
  return { rx, ry: Math.min(ry, (0.95 * (v.r.h - v.bottom)) / 2) };
}

/** The pieces that the bloom throws: where each goes (an angle of the ellipse and how far, from 0 to 1), how large it is, and how it spins. */
export const PIECES = [
  { angle: 0.2, far: 0.95, size: 5.5, spin: 3 },
  { angle: 0.55, far: 0.62, size: 4, spin: -4 },
  { angle: 0.95, far: 0.85, size: 3.2, spin: 5 },
  { angle: 1.35, far: 0.5, size: 4.6, spin: -3 },
  { angle: 1.8, far: 0.92, size: 3.6, spin: 4 },
  { angle: 2.2, far: 0.7, size: 5, spin: -5 },
  { angle: 2.55, far: 0.97, size: 3.4, spin: 3 },
  { angle: 2.9, far: 0.55, size: 4.2, spin: -4 },
  { angle: 3.3, far: 0.9, size: 5.2, spin: 5 },
  { angle: 3.65, far: 0.66, size: 3.8, spin: -3 },
  { angle: 4.0, far: 0.99, size: 4.4, spin: 4 },
  { angle: 4.3, far: 0.52, size: 3.2, spin: -5 },
  { angle: 4.65, far: 0.88, size: 5.4, spin: 3 },
  { angle: 5.0, far: 0.72, size: 3.6, spin: -4 },
  { angle: 5.35, far: 0.94, size: 4.8, spin: 5 },
  { angle: 5.7, far: 0.58, size: 4, spin: -3 },
  { angle: 6.05, far: 0.82, size: 3.4, spin: 4 },
  { angle: 0.05, far: 0.4, size: 3, spin: -5 },
] as const;

/**
 * The colours of the bloom: the five of its pieces, and the warm and the cool light of its sky. In a dark sky they are the lights of the
 * scheme, in a light one its pastels, where the colours themselves are dark and would be dirt on the light.
 */
function bloomColours(v: View): { palette: Color[]; warm: Color; cool: Color } {
  const { cs } = v;
  let palette: Color[];
  let warm: Color;
  let cool: Color;
  if (v.dark) {
    palette = [cs.primary, cs.tertiary, cs.secondary, cs.primaryFixedDim, WHITE];
    warm = mix(cs.primaryFixedDim, WHITE, 0.2);
    cool = mix(cs.tertiary, WHITE, 0.25);
  } else {
    palette = [cs.primaryFixedDim, cs.tertiary, cs.secondaryContainer, mix(cs.primary, cs.primaryFixedDim, 0.5), cs.tertiaryContainer];
    warm = cs.primaryFixedDim;
    cool = cs.tertiaryContainer;
  }
  if (v.cast.unuse) {
    [palette[0], palette[1]] = [palette[2], palette[3]];
    cool = palette[2];
  }
  return { palette, warm, cool };
}

/**
 * How much the sky has bloomed, from 0 to 1, how far its ring has spread, and how strong the bloom is for this task: less for an unuse,
 * which lets go; and none where the picture is still or the task did not come in.
 */
export function bloomOf(v: View): { b: number; grow: number; strength: number } | null {
  const c = v.cast;
  if (v.s.f.still || !c.done || !drawn("bloom")) return null;
  const b = bloomAt(v.since);
  if (b < 0.01) return null;
  const strength = c.unuse ? 0.55 : 1;
  const grow = Math.min(Math.max(position(SPRINGS.defaultSpatial, v.since - LOCK), 0), 1.12);
  return { b, grow, strength };
}

/**
 * Draws the light of the bloom of the whole sky as a version comes in, behind everything else: a veil over all of it, a glow on the seat
 * and, for the user, two more across the picture, which rise and fall on the effects springs of the scheme.
 */
export function bloomSky(v: View): void {
  const bloom = bloomOf(v);
  if (!bloom) return;
  const { p } = v;
  const { grow } = bloom;
  const { rx } = bloomReach(v);
  const { warm, cool } = bloomColours(v);
  const f = bloom.b * bloom.strength;
  if (v.cast.scope === SCOPE.project) {
    // For one folder the sky blooms round the seat, which is where the folder is: no veil over the rest.
    glow(p, v.c.x, v.c.y, 2.1 * v.radius * (0.7 + 0.5 * grow), 0.65 * f, warm);
    return;
  }
  // For the user it blooms across all of the sky: a veil over it, and the glow of the seat, and two more of the sides.
  p.fill(v.r, alpha(warm, 0.16 * f), 0);
  glow(p, v.c.x, v.c.y, 1.6 * v.radius * (0.7 + 0.5 * grow), 0.6 * f, warm);
  [-1, 1].forEach((side, i) => glow(p, v.c.x + side * 0.55 * rx * grow, v.c.y, 0.36 * rx * (0.6 + 0.4 * grow), 0.55 * f, i === 1 ? cool : warm));
}

/**
 * Draws what the bloom of the whole sky throws as a version comes in: a ring of beads that spreads over the picture to the sides, and
 * pieces of light thrown across it, which turn as they go, all scaled to the picture and to the scope: across the width for the user,
 * round the seat for a folder.
 */
export function bloom(v: View): void {
  const out = bloomOf(v);
  if (!out) return;
  const { p, r } = v;
  const { b, grow, strength } = out;
  const { rx, ry } = bloomReach(v);
  const { palette } = bloomColours(v);
  const beads = 96;
  for (let j = 0; j < beads; j++) {
    const angle = (j / beads) * 2 * Math.PI;
    const x = v.c.x + rx * grow * Math.cos(angle);
    const y = v.c.y + ry * grow * Math.sin(angle);
    if (x < r.x - 4 || x > r.x + r.w + 4 || y > r.y + r.h - v.bottom) continue;
    disc(p, x, y, (3 + 3.2 * b) * v.u, alpha(palette[j % 2], 0.9 * b * strength * (1 - 0.45 * Math.min(grow, 1))));
  }
  PIECES.forEach((piece, i) => {
    const g = grow * piece.far;
    const x = v.c.x + rx * g * Math.cos(piece.angle);
    const y = v.c.y + ry * g * Math.sin(piece.angle) + v.radius * 0.25 * v.since * v.since;
    const size = piece.size * 1.8 * v.u * (0.7 + 0.5 * b);
    const tint = alpha(palette[i % palette.length], Math.min(1.4 * b, 1) * strength);
    disc(p, x, y, size * 2.6, alpha(tint, 0.22 * b * strength));
    if (i % 2 === 0) {
      disc(p, x, y, size, tint);
      return;
    }
    const [sin, cos] = [Math.sin(piece.spin * v.since), Math.cos(piece.spin * v.since)];
    const d = size * 0.9;
    p.bar({ x: x - d * cos, y: y - d * sin }, { x: x + d * cos, y: y + d * sin }, size * 0.5, tint);
  });
}

/** Draws the shock that a press sends from the pointer: a ring of light that spreads and settles, with six sparks that fly out ahead of it. */
export function pressShock(v: View): void {
  if (v.s.f.still || !drawn("bloom")) return;
  const t = elapsed(v.s.f.now, v.sky.pressedAt);
  if (t >= SHOCK_TIME) return;
  const life = t / SHOCK_TIME;
  const spread = position(SHOCK, (t / 1000) * SHOCK_PACE);
  const fade = (1 - life) * (1 - life);
  const radius = 40 * v.u * spread;
  const col = accent(v);
  shock(v.p, v.sky.pressX, v.sky.pressY, radius, (3 + 5 * life) * v.u, 0.55 * fade, col);
  for (let j = 0; j < 6; j++) {
    const angle = (j * Math.PI) / 3 + 0.5;
    const out = radius * 1.15;
    disc(v.p, v.sky.pressX + Math.cos(angle) * out, v.sky.pressY + Math.sin(angle) * out, 3.4 * v.u * (1 - life), alpha(col, fade * 0.9));
  }
}
