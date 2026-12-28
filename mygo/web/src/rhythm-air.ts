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

// What is in the air of the stage of the rhythm, in front of the lanes (mygo/ui/picture/rhythm_air.go): the motes that drift in the light,
// the notes that rise from the pads as the groove plays and thin to one as the piece ends well, and what a hit throws where it lands on
// a pad.

import type { Point } from "./camera";
import { alpha, mix, WHITE, type Color } from "./color";
import { NOTE_LIFE, shows, STORY, type Hall } from "./rhythm-hall";
import { MOTES, SPRING, newRhythmMote, rhythmHash, rhythmOut, rhythmRise, rhythmSpark, rhythmSparks, rhythmStep, rhythmUnit, turns, unitOf } from "./rhythm-motion";

/** The motes and the notes. */
export function air(h: Hall): void {
  motes(h);
  notes(h);
}

/** The specks that drift in the light: each stands where it was seeded and drifts around it by as much as the groove is playing, so that they stand still at rest. */
function motes(h: Hall): void {
  if (!shows("motes")) return;
  const { g, st, cs, p, size } = h;
  for (let i = 0; i < MOTES; i++) {
    const m = newRhythmMote(i, st.phase, st.live, g.curtain, size.w - 2 * g.curtain, g.head, g.high);
    const color = mix(st.idle, mix(i % 3 === 0 ? cs.tertiary : cs.primary, h.mainTone(), 0.5), st.lit);
    p.fill({ x: m.x + m.dx - m.size / 2, y: m.y + m.dy - m.size / 2, w: m.size, h: m.size }, alpha(color, 0.2 + 0.4 * st.live * m.twinkle), m.size / 2);
  }
}

/**
 * The notes that rise from the pads as the groove plays: a pair every so often, which drift up through the lane and fade as they near the
 * rig. As the piece ends well no new note comes, those that rose go on and fade, and one soft note is left by the rest. As it is cancelled
 * they hold in the air, and fade.
 */
function notes(h: Hall): void {
  if (!shows("notes")) return;
  const { g, st, f, cs, lane: l } = h;
  for (const n of st.notes) {
    const age = f.now - n.born;
    if (!f.still && (age < 0 || age >= NOTE_LIFE)) continue;
    let t = age / 1000;
    let fade = 1;
    if (st.story === STORY.cancel) {
      t = Math.min(t, ((f.ended ?? f.now) - n.born) / 1000);
      fade = 1 - unitOf((st.te - 0.3) / 0.9);
    }
    const { rise, fade: seen } = rhythmRise(t, NOTE_LIFE / 1000);
    // With less motion the notes stand where they stood, whatever the moment: a note is born at a time that depends on the frame, so its
    // place comes from its lane.
    const seed = f.still ? rhythmHash(0x5711, n.lane >>> 0) : rhythmHash(Math.trunc(n.born) >>> 0, n.lane >>> 0);
    const x = g.main.x + 26 + rhythmUnit(seed, 1) * (g.main.w - 52) + 6 * turns(rise * 1.3 + rhythmUnit(seed, 2));
    const [y0, y1] = [l.pads[0].y - 6, g.head + 20];
    let color = h.barTone(0.25 + 0.5 * rhythmUnit(seed, 3));
    if (n.lane === 1) color = mix(color, cs.tertiary, 0.6);
    glyph(h, { x, y: y0 - rise * (y0 - y1) }, color, seen * fade);
  }
  if (st.story === STORY.done) {
    // The one soft note that the end leaves, by the rest.
    const vis = unitOf(rhythmStep(SPRING.afterglow, st.te - 0.9));
    glyph(h, { x: g.main.x + g.main.w * 0.74, y: l.ladder.y + 16 + 2 * st.live * turns(st.phase * 0.4) }, cs.tertiary, 0.6 * vis);
  }
}

/** A note at `c`: its head, its stem and its flag, with a faint glow around it, as clear as `a` says. */
function glyph(h: Hall, c: Point, color: Color, a: number): void {
  if (a < 0.02) return;
  const { p } = h;
  p.fill({ x: c.x - 11, y: c.y - 11, w: 22, h: 22 }, alpha(color, 0.14 * a), 11);
  p.fill({ x: c.x - 5, y: c.y - 3.5, w: 10, h: 7 }, alpha(color, a), 3.5);
  p.fill({ x: c.x + 3.4, y: c.y - 18, w: 1.9, h: 15.5 }, alpha(color, a), 0.9);
  p.fill({ x: c.x + 3.4, y: c.y - 18, w: 7, h: 3 }, alpha(color, a * 0.9), 1.5);
}

/** What a hit throws where it lands on a pad: a ring that spreads over the pad, a flash of the shape of a burst, and sparks that fly up and fall back, each its own from the seed of the hit. */
export function sparks(h: Hall): void {
  if (!shows("sparks")) return;
  const { st, lane: l, f, cs, p } = h;
  for (const hit of st.hits) {
    if (!hit.sparks) continue;
    const pad = l.pads[hit.pad];
    const [x, y, t] = [pad.x + pad.w / 2, pad.y, hit.since];
    let color = cs.primary;
    if (hit.pad !== 0 && hit.strength < 0.8) color = cs.tertiary;
    color = mix(mix(color, cs.error, st.fail), cs.outline, st.cancel);
    // The splash on the pad.
    const splash = t / 0.2;
    if (splash < 1) {
      const w = pad.w * (0.55 + 0.7 * splash);
      p.fill({ x: x - w / 2, y: y - 4, w, h: 4 }, alpha(color, 1 - splash), 2);
    }
    // The ring, which spreads over the pad as a ring over a floor does.
    const ring = t / 0.45;
    if (ring < 1) {
      const reach = (8 + 30 * rhythmOut(ring)) * (0.7 + 0.3 * hit.strength);
      p.stroke({ x: x - reach, y: y - reach * 0.45, w: 2 * reach, h: reach * 0.9 }, alpha(color, 0.9 * (1 - ring) * (1 - ring)), reach * 0.45, 2.5);
    }
    // The flash of the burst: a sparkle of two bars that cross, which grow and fade, and a glow where they cross.
    const burst = t / 0.38;
    if (burst < 1 && !f.still) flash(h, { x: Math.round(x), y: Math.round(y - 8) }, rhythmOut(t / 0.3), h.dark ? mix(color, WHITE, 0.4) : color, 0.55 * (1 - burst) * (1 - burst));
    for (let j = 0; j < rhythmSparks(hit.strength); j++) {
      const spark = rhythmSpark(hit.seed, j, hit.strength, t);
      if (!spark) continue;
      p.fill({ x: x + spark.dx - spark.size / 2, y: y + spark.dy - spark.size / 2, w: spark.size, h: spark.size }, alpha(j % 3 === 0 ? cs.tertiary : color, spark.fade), spark.size / 2);
    }
  }
}

/** The flash of a hit at `c`: a sparkle of two bars that cross, grown from half of their size by how far out says (0 to 1), with a glow where they cross, in `color` as clear as `a` says. */
function flash(h: Hall, c: Point, out: number, color: Color, a: number): void {
  const { p } = h;
  const long = 8 + 20 * out;
  const thick = 3 + 2 * out;
  const reach = 7 + 6 * out;
  p.fill({ x: c.x - reach, y: c.y - reach, w: 2 * reach, h: 2 * reach }, alpha(color, a * 0.5), reach);
  p.fill({ x: c.x - long, y: c.y - thick / 2, w: 2 * long, h: thick }, alpha(color, a), thick / 2);
  p.fill({ x: c.x - thick / 2, y: c.y - long, w: thick, h: 2 * long }, alpha(color, a), thick / 2);
}
