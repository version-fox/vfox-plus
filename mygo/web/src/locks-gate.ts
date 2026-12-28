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

// The towers that the gates stand in, the gates, the lamps on the towers and the barrier of a task that was cancelled
// (mygo/ui/picture/locks_gate.go). A tower is a pillar of stone against the wall at the end of a chamber, with a groove for its gate,
// and a sluice at its foot that lets the water of the chamber in and out; a gate is a leaf that is lowered into the bed to let a boat
// over it, with a cap and a wheel that turns as it moves; a lamp says whether its gate is open, warns where it jammed and tells that
// tasks wait.

import { alpha, BLACK, mix, shade } from "./color";
import { dot, drawn, KIND, LEAF, LK, PIER, unit, type LockScene } from "./locks-scene";
import { SPRINGS } from "./spring";

/**
 * Draws the k-th tower: stone with a light edge and a dark one, courses, a groove for the gate, a cap, and at its foot a sluice from
 * which the water of the chambers on its two sides streams as they fill and drain.
 */
export function tower(l: LockScene, k: number): void {
  const { p, g, c } = l;
  const x = g.pier[k];
  const top = g.coping - 10;
  const h = g.floor - top;
  const left = x - PIER / 2;
  p.fill({ x: left, y: top, w: PIER, h }, c.stone, 2);
  p.fill({ x: left, y: top, w: 3, h }, alpha(c.stoneLit, 0.7), 1.5);
  p.fill({ x: left + PIER - 4, y: top, w: 4, h }, alpha(c.stoneDark, 0.5), 1.5);
  for (let y = top + 16; y < g.floor - 6; y += 16) {
    p.fill({ x: left + 2, y, w: PIER - 4, h: 1 }, c.mortar, 0);
    p.fill({ x: left + 4 + (Math.trunc(y / 16) % 2) * 5, y: y - 15, w: 1, h: 15 }, alpha(c.mortar, 0.6), 0);
  }
  p.fill({ x: x - LEAF / 2 - 1.5, y: top + 3, w: LEAF + 3, h: h - 3 }, c.stoneDark, 2);
  p.fill({ x: left - 3, y: top - 4, w: PIER + 6, h: 7 }, c.stoneLit, 3);
  p.fill({ x: left - 3, y: top + 1.5, w: PIER + 6, h: 2 }, alpha(c.stoneDark, 0.45), 1);
}

/**
 * Draws the gate j: a leaf of metal in two tones with planks, rivets and a light edge, which is lowered into the bed as it opens, with
 * a cap on it and a wheel on the cap that turns as the gate moves. The gate is on the spring of its own, which takes it a little past
 * where it stops, and a press knocks it sideways. A gate that jammed is half way down, and leans.
 */
export function gate(l: LockScene, j: number): void {
  const { p, g, c, st } = l;
  const open = l.open[j];
  const closed = g.floor - (g.coping - 10);
  const h = Math.max(closed * (1 - open) + 12 * open, 3);
  const knock = st.ease(LK.knock + j, 0, SPRINGS.fastSpatial);
  let lean = 0;
  if (j === g.jam) {
    lean = 6 * l.fail;
  }
  const x = g.pier[j] + knock;
  const top = g.floor - h;
  const metal = mix(l.cs.onSurfaceVariant, c.stone, 0.5);
  let body = mix(metal, l.cs.tertiary, unit(open) * (1 - l.fail));
  if (j === g.jam) {
    body = mix(body, l.cs.error, l.fail * 0.7);
  }
  const lit = mix(body, c.light, 0.45);
  const dark = shade(body, 0.24);
  // The leaf, in slices that lean one over another where it jammed.
  const slices = 6;
  for (let s = 0; s < slices; s++) {
    const y0 = top + (h * s) / slices;
    const dx = lean * (0.5 - s / (slices - 1));
    const leaf = { x: x - LEAF / 2 + dx, y: y0, w: LEAF, h: h / slices + 0.8 };
    if (s === 0) {
      p.fill({ x: leaf.x + 3, y: leaf.y + 3, w: LEAF, h }, alpha(BLACK, 0.12), 3);
    }
    p.fill(leaf, body, 1.5);
    p.fill({ x: leaf.x + 0.6, y: leaf.y, w: 2.4, h: leaf.h }, alpha(lit, 0.6), 1.2);
    p.fill({ x: leaf.x + 5.2, y: leaf.y, w: 2.4, h: leaf.h }, alpha(dark, 0.5), 1.2);
    p.fill({ x: leaf.x, y: y0, w: LEAF, h: 1.4 }, alpha(dark, 0.55), 0.5);
    dot(p, leaf.x + 1.8, y0 + h / slices / 2, 0.6, lit);
  }
  const capY = top - 3;
  const capX = x + lean * 0.5;
  p.fill({ x: capX - 8, y: capY, w: 16, h: 7 }, body, 3.5);
  p.fill({ x: capX - 7, y: capY + 0.6, w: 14, h: 1.8 }, alpha(lit, 0.7), 0.9);
  // The wheel on the cap turns as the gate does: a disc with six teeth around it and a light hub.
  const wx = capX;
  const wy = capY - 6;
  const angle = open * 3 * Math.PI * 2 + knock * 0.3;
  for (let i = 0; i < 6; i++) {
    const a = angle + (i * Math.PI) / 3;
    dot(p, wx + Math.cos(a) * 4.2, wy + Math.sin(a) * 4.2, 1.2, dark);
  }
  dot(p, wx, wy, 3.7, dark);
  dot(p, wx, wy, 1.5, lit);
  dot(p, wx + Math.cos(angle) * 2.1, wy + Math.sin(angle) * 2.1, 0.7, lit);
  // Where the gate jammed, the water of the chamber before it leaks through the gap and falls: a thin stream and its drops.
  if (j === g.jam && l.fail > 0.05 && drawn(KIND.drip)) {
    leak(l, x, top + h * 0.3);
  }
}

/**
 * Draws the water that falls through the gap of the gate that jammed, from y down to the water below: a thin stream, and drops that
 * fall faster as the picture is awake, and a ring where they land.
 */
export function leak(l: LockScene, x: number, y: number): void {
  const { p, g, c } = l;
  const below = l.surf[g.jam + 1];
  if (below - y < 6) {
    return;
  }
  const a = l.fail;
  p.fill({ x: x + 1.5, y, w: 2, h: below - y }, alpha(c.light, 0.5 * a), 1);
  if (l.f.energy > 0) {
    for (let i = 0; i < 4; i++) {
      const fall = ((l.tau / (2 * Math.PI)) * 1.3 + i * 0.25) % 1;
      dot(p, x + 2.5, y + fall * (below - y), 1.3, alpha(c.light, 0.85 * a));
    }
  }
  const reach = 7 + l.sway(2, 0.9, 0.4);
  p.stroke({ x: x + 2.5 - reach, y: below - 1.4, w: 2 * reach, h: 2.8 }, alpha(c.light, 0.6 * a), 1.4, 1.1);
}

/**
 * Draws the lamps on the towers, which say whether their gates are open: a post, a cage with the light in it and, as far as it shines,
 * a halo that grows with it; and over the gate that jammed, the plate that warns.
 */
export function lamps(l: LockScene): void {
  const { p, g, c } = l;
  if (!drawn(KIND.lamp)) {
    return;
  }
  let halo = 0.9;
  if (l.night) {
    halo = 1.3;
  }
  for (let k = 0; k <= g.n; k++) {
    const [x, base] = l.lampAt(k);
    const a = Math.min(l.lamp[k], 1.4);
    const col = l.colour[k];
    p.fill({ x: x - 1, y: base - 11, w: 2, h: 11 }, c.stoneDark, 1);
    const cy = base - 15.5;
    dot(p, x, cy, 20 * (0.55 + 0.45 * a), alpha(col, Math.min(0.05 * a * halo, 0.3)));
    dot(p, x, cy, 12 * (0.6 + 0.4 * a), alpha(col, Math.min(0.1 * a * halo, 0.4)));
    p.fill({ x: x - 4.5, y: cy - 4.5, w: 9, h: 9 }, shade(col, 0.2), 3.5);
    p.fill({ x: x - 3.3, y: cy - 3.3, w: 6.6, h: 6.6 }, mix(col, c.light, Math.min(a * 0.4, 0.55)), 2.7);
    p.fill({ x: x - 5.5, y: cy - 6.4, w: 11, h: 2.4 }, shade(col, 0.35), 1.2);
    if (k === g.jam && l.fail > 0.02) {
      // The plate that warns: a disc over the lamp, with the sign of the interface.
      const beat = 1 + l.sway(0.1, 1.4, 0.5);
      const size = 22 * l.f.text * l.fail * beat;
      const cx = g.pier[k] + PIER * 0.9;
      const cy = g.coping - 34;
      dot(p, cx, cy, size * 0.62, alpha(l.cs.error, 0.16 * l.fail));
      dot(p, cx, cy, size * 0.5, l.cs.errorContainer);
      p.icon("#i-warning-fill", cx, cy, size * 0.7, l.cs.onErrorContainer);
    }
  }
}

/**
 * Draws the barrier that lies across the first gate where the task was cancelled: an arm of stripes, hinged on a post on the first
 * tower, which is raised where the task is not cancelled and comes down on its spring, with a plate that has the sign of what happened.
 */
export function barrier(l: LockScene): void {
  const { p, g, cs } = l;
  const halt = l.halt;
  if (halt < 0.02) {
    return;
  }
  const px = g.pier[0] + PIER / 2 + 7;
  const py = g.coping - 22;
  p.fill({ x: px - 3.5, y: py - 2, w: 7, h: g.coping - py + 4 }, l.c.stoneDark, 2);
  p.fill({ x: px - 6.5, y: g.coping - 4, w: 13, h: 5 }, l.c.stone, 2);
  const angle = (1 - halt) * 1.25;
  const reach = Math.min(g.chamber * 0.55, 104);
  const stripes = 8;
  const span = reach / stripes;
  for (let i = 0; i < stripes; i++) {
    const t = (i + 0.5) / stripes;
    const x = px + Math.cos(angle) * reach * t;
    const y = py - Math.sin(angle) * reach * t;
    let colour = cs.error;
    if (i % 2 === 1) {
      colour = cs.surfaceContainerHighest;
    }
    p.fill({ x: x - span * 0.6, y: y - 3.4, w: span * 1.2, h: 6.8 }, alpha(mix(colour, l.c.page, 0.1), Math.min(halt * 1.6, 1)), 2.4);
  }
  dot(p, px, py, 4, cs.onSurfaceVariant);
  dot(p, px, py, 1.6, l.c.light);
  if (halt > 0.4) {
    const cx = px + Math.cos(angle) * reach * 0.5;
    const cy = py - Math.sin(angle) * reach * 0.5 + 18;
    const a = unit((halt - 0.4) * 2);
    dot(p, cx, cy, 11 * a, alpha(cs.surfaceContainerHighest, a));
    p.icon("#i-close", cx, cy, 15 * a, alpha(cs.onSurfaceVariant, a));
  }
}

/**
 * Draws the openings at the foot of the towers, through which the water of the chambers comes and goes: arches that are dark under
 * the water, with the streaks of the water that streams through them as the chambers fill and drain.
 */
export function culverts(l: LockScene): void {
  const { p, g, st } = l;
  if (!drawn(KIND.iron)) {
    return;
  }
  for (let k = 0; k <= g.n; k++) {
    const x = g.pier[k];
    for (let side = 0; side < 2; side++) {
      const i = k + side;
      if (g.floor - l.surf[i] < 30) {
        continue;
      }
      const sx = x + (side * 2 - 1) * (PIER / 2 + 9);
      // The sluice: a rim of stone round a dark opening, under the water.
      p.fill({ x: sx - 10.5, y: g.floor - 23, w: 21, h: 21 }, alpha(l.c.stoneDark, 0.6), 8);
      p.fill({ x: sx - 8, y: g.floor - 20.5, w: 16, h: 18 }, alpha(BLACK, 0.52), 6.5);
      p.fill({ x: sx - 8, y: g.floor - 20.5, w: 16, h: 4 }, alpha(BLACK, 0.24), 2);
      if (i < 1 || i > g.n) {
        continue;
      }
      let flow = st.v[LK.fill + i - 1].v;
      if (side === 0) {
        flow = -flow;
      }
      const strength = unit(flow / 2);
      if (strength > 0.05) {
        for (let n = 0; n < 3; n++) {
          const fn = n;
          p.fill(
            { x: sx - 6 + fn * 0.5, y: g.floor - 17 + fn * 4.4, w: 12 - fn * 2, h: 1.8 },
            alpha(l.c.light, strength * (0.7 - 0.15 * fn)),
            0.9,
          );
        }
      }
    }
  }
}

/**
 * Draws the tasks that wait as a pile of crates on the quay at the first gate, one for each, up to five, which come up as the lamp of
 * the gate lights, with the hoist that loads them: a mast and an arm over the pile, and a cable that swings with a crate on its hook.
 */
export function crates(l: LockScene): void {
  const { p, f, g, cs, c } = l;
  const n = Math.min(f.pipeline.queue.length, 5);
  if (l.queue < 0.02 || n === 0) {
    return;
  }
  const k = Math.min(l.queue, 1.15);
  const w = 15 * k;
  const h = 12.5 * k;
  const base = g.coping - 6;
  const left = g.pier[0] + PIER / 2 + 12;
  const spots = [
    [0, 0],
    [1, 0],
    [0, 1],
    [1, 1],
    [0, 2],
  ];
  for (let i = 0; i < n; i++) {
    const [col, tier] = spots[i];
    const cx = left + w / 2 + col * (w + 2.5);
    const y = base - tier * h;
    let colour = mix(cs.secondary, c.page, 0.15);
    let ink = cs.onSecondary;
    switch (i % 3) {
      case 1:
        colour = mix(cs.tertiary, c.page, 0.15);
        ink = cs.onTertiary;
        break;
      case 2:
        colour = mix(cs.primary, c.page, 0.15);
        ink = cs.onPrimary;
        break;
    }
    p.fill({ x: cx - w / 2, y: y - h, w, h }, colour, 2 * k);
    p.fill({ x: cx - w / 2, y: y - h + 0.6 * k, w, h: 2 * k }, alpha(ink, 0.3), k);
    p.fill({ x: cx - 0.7 * k, y: y - h, w: 1.4 * k, h }, alpha(ink, 0.3), 0);
    p.fill({ x: cx - w / 2 + 1.5 * k, y: y - h * 0.45, w: w - 3 * k, h: 1.2 * k }, alpha(ink, 0.24), 0);
  }
  if (!drawn(KIND.rope)) {
    return;
  }
  const mx = left + 2 * w + 9 * k;
  const top = base - 3 * h - 9 * k;
  const iron = alpha(mix(cs.onSurfaceVariant, c.stoneDark, 0.4), Math.min(k, 1));
  const reach = mx - left - w * 0.3;
  p.fill({ x: mx - 1.5, y: top, w: 3, h: base - top }, iron, 1);
  p.fill({ x: mx - reach, y: top - 1.2, w: reach + 3, h: 2.4 }, iron, 1);
  p.fill({ x: mx - 4, y: top - 4.5, w: 8, h: 4 }, iron, 1.5);
  p.fill({ x: mx - 3, y: top - 5.5, w: 6, h: 2 }, alpha(c.sun, Math.min(k, 1)), 1);
  const hang = l.sway(2.6, 0.31, 0.7);
  const ax = mx - reach + 3;
  const drop = 16 * k;
  const beads = 6;
  for (let i = 1; i <= beads; i++) {
    const t = i / beads;
    dot(p, ax + hang * t * t, top + 1 + drop * t, 0.8, alpha(c.reedHead, Math.min(k, 1)));
  }
  const hx = ax + hang;
  const hy = top + 1 + drop;
  p.fill({ x: hx - 4.5, y: hy, w: 9, h: 7.5 }, alpha(cs.tertiaryContainer, Math.min(k, 1)), 1.6);
  p.fill({ x: hx - 4.5, y: hy + 0.6, w: 9, h: 1.6 }, alpha(cs.onTertiaryContainer, 0.3), 0.8);
  p.fill({ x: hx - 0.5, y: hy, w: 1, h: 7.5 }, alpha(cs.onTertiaryContainer, 0.3), 0);
}
