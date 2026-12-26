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

// The water of the locks and what lives in it (mygo/ui/picture/locks_water.go, which this follows function by function). Water is a
// body in tones, and rows of crests on it: rows of overlapping rounded pills, each row with its own phase, in front of one another,
// which are the waves (a path or a gradient over this much of the picture would cost many times as much, and allocate). Glints and the
// light of the caustics play on it, shafts of light go down into it, fish swim in it, ducks float on it, lilies lie on it, foam gathers
// where the chambers fill and drain, the lamps, the sun or the moon and the window of the keeper are mirrored in it, and the pointer
// rings it where it passes.

import { alpha, BLACK, mix, shade } from "./color";
import { dot, drawn, FISHES, GATES, KIND, LIFE, LK, noise, sign, unit, type LockScene } from "./locks-scene";
import { houseAt } from "./locks-world";
import { SPRINGS } from "./spring";

/** Draws the water of body i in front of its wall. */
export function pool(l: LockScene, i: number): void {
  const { p, g, c } = l;
  const [x0, x1] = g.edge(i);
  const w = x1 - x0;
  const surf = l.surf[i];
  const depth = g.floor - surf;
  if (depth < 4) return;
  const body = l.water[i];
  // The body, in tones: light at the surface, as it is, and darker the deeper, over silt.
  p.fill({ x: x0, y: surf, w, h: depth }, body, 0);
  p.fill({ x: x0, y: surf, w, h: Math.min(depth, 14) }, alpha(mix(body, c.light, 0.34), 0.6), 0);
  p.fill({ x: x0, y: surf, w, h: Math.min(depth, 7) }, alpha(mix(body, c.horizon, 0.5), 0.4), 0);
  if (depth > 30) {
    // Five bands, each darker than the one above it, which do not lie on one another: the colour of the deeper water is dearer
    // than the sum of the shades.
    const darks = [0.03, 0.051, 0.066, 0.076, 0.083];
    for (let n = 0; n < 5; n++) {
      const dark = darks[n];
      const top = surf + depth * (0.22 + 0.15 * n);
      let bottom = Math.min(top + depth * 0.15, g.floor);
      if (n === 4) bottom = g.floor;
      p.fill({ x: x0, y: top, w, h: bottom - top }, shade(body, dark), 0);
    }
  }
  p.fill({ x: x0, y: g.floor - 7, w, h: 7 }, alpha(shade(body, 0.42), 0.65), 0);
  // The tower on the left throws its shadow on the water; the light falls from the left.
  p.fill({ x: x0, y: surf, w: 13, h: depth }, alpha(BLACK, 0.045), 0);
  p.fill({ x: x0, y: surf, w: 8, h: depth }, alpha(BLACK, 0.05), 0);
  p.fill({ x: x0, y: surf, w: 3, h: depth }, alpha(BLACK, 0.06), 0);
  p.fill({ x: x1 - 4, y: surf, w: 4, h: depth }, alpha(BLACK, 0.05), 0);
  // Shafts of light go down into the water from the surface, and sway.
  if (depth > 30 && drawn(KIND.shaft)) {
    for (let n = 0; n < 3; n++) {
      const sx = x0 + w * (0.18 + 0.3 * n) + l.sway(7, 0.05 + 0.02 * n, n * 2 + i);
      const sw = 14 + 9 * noise(n + i * 3, 38);
      const sh = depth * (0.7 + 0.2 * noise(n + i * 3, 39));
      p.fill({ x: sx, y: surf, w: sw, h: sh }, alpha(c.light, 0.05), 0);
      p.fill({ x: sx + sw * 0.25, y: surf, w: sw * 0.5, h: sh * 0.75 }, alpha(c.light, 0.055), 0);
    }
  }
  // The waves: three rows of crests, the nearer the brighter, each moving by itself, and more where the task runs.
  if (drawn(KIND.crest)) {
    const chop = 1 + 1.2 * l.run;
    for (let row = 0; row < 3; row++) {
      const y0 = surf + 3 + row * 6.5;
      if (y0 > g.floor - 12) break;
      const step = 24 + 9 * row;
      const pw = 15 + 3 * row;
      const opacity = (0.38 - 0.1 * row) * (0.7 + 0.3 * chop);
      for (let n = 0; n * step < w + step; n++) {
        const x = x0 + n * step + (noise(n + i * 31, 20 + row) - 0.5) * step * 0.45 + l.sway(3.2 * chop, 0.21 + 0.05 * row, n * 1.7 + i);
        const y = y0 + (noise(n + i * 31, 24 + row) - 0.5) * 2 + l.sway((1.5 - 0.35 * row) * chop, 0.33 + 0.04 * row, n * 0.9 + row);
        p.fill({ x: Math.max(x, x0), y, w: Math.min(pw, x1 - Math.max(x, x0)), h: 3 - 0.5 * row }, alpha(c.light, opacity), 1.5);
      }
    }
  }
  p.fill({ x: x0, y: surf - 1, w, h: 2 }, alpha(c.light, 0.5), 1);
  // Glints that come and go on it, and the light of the caustics on the bed.
  if (drawn(KIND.glint)) {
    for (let n = 0; n < 6; n++) {
      const k = n + i * 7;
      const gx = x0 + (0.08 + 0.84 * noise(k, 30)) * w;
      const gy = surf + 6 + noise(k, 31) * Math.min(depth * 0.55, 52);
      const a = Math.max(0.24 + l.sway(0.2, 0.4 + 0.2 * noise(k, 32), n * 2.1), 0.05);
      p.fill({ x: gx, y: gy, w: 5 + 5 * noise(k, 33), h: 1.5 }, alpha(c.light, a), 0.75);
    }
    if (depth > 24) {
      for (let n = 0; n < 4; n++) {
        const k = n + i * 5;
        const cx = x0 + (0.1 + 0.8 * noise(k, 34)) * w + l.sway(5, 0.12 + 0.03 * n, n * 1.6);
        p.fill({ x: cx, y: g.floor - 11 - 7 * noise(k, 35), w: 10 + 7 * noise(k, 36), h: 2.4 }, alpha(c.light, 0.14), 1.2);
      }
    }
  }
  fish(l, i, x0, w, surf, depth);
  lilies(l, i, x0, x1, surf);
  ducks(l, i, x0, x1, surf);
  foam(l, i, x0, x1, surf);
  mirror(l, i, x0, x1, surf, depth);
  ripples(l, i, x0, x1, surf);
}

/**
 * Draws the shadows of the fish that swim in body i, back and forth by the clock, with their tails on the side that they come from,
 * and that flee from the pointer: one in each basin, and a second in the upper.
 */
export function fish(l: LockScene, i: number, x0: number, w: number, surf: number, depth: number): void {
  const { p, g, st } = l;
  if (!drawn(KIND.fish) || depth < 28) return;
  for (let n = 0; n < FISHES; n++) {
    let body = 0;
    if (n === 1) body = g.n + 1;
    if (body !== i) continue;
    const hz = 0.13 + 0.02 * n;
    const home = x0 + w * (0.3 + 0.25 * noise(n, 37));
    let target = 0;
    if (l.look.known && l.look.x > x0 && l.look.x < x0 + w && l.look.y > surf - 6 && l.look.y < g.floor) {
      const d = home - l.look.x;
      if (Math.abs(d) < 110) {
        target = sign(d) * (1 - Math.abs(d) / 110) * 44;
      }
    }
    const flee = st.ease(LK.fish + n, target, SPRINGS.defaultSpatial);
    const fx = home + l.sway(w * 0.22, hz, n * 2.3) + flee;
    const fy = surf + depth * (0.5 + 0.12 * n) + l.sway(3, 0.2, n);
    const dir = l.sway(1, hz, n * 2.3 + Math.PI / 2);
    const shadow = alpha(BLACK, 0.22);
    p.fill({ x: fx - 8, y: fy - 2.6, w: 16, h: 5.2 }, shadow, 2.6);
    p.fill({ x: fx - 9 * dir - 2.5, y: fy - 2.2 - dir * 0.8, w: 5.5, h: 4.4 }, shadow, 2.2);
  }
}

/** Draws the pads that lie on the water of the basins, with a flower on one of them, which bob a little as the water moves. */
export function lilies(l: LockScene, i: number, x0: number, x1: number, surf: number): void {
  const { p, g, c, cs } = l;
  if (!drawn(KIND.lily) || (i !== 0 && i !== g.n + 1)) return;
  let pads = 3;
  if (g.narrow) pads = 2;
  for (let n = 0; n < pads; n++) {
    // They lie at the far end of the basin, where the boats do not.
    let end = x0 + 14 + n * (x1 - x0) * 0.13;
    if (i === g.n + 1) end = x1 - 18 - n * (x1 - x0) * 0.12;
    const x = end + l.sway(1.6, 0.18 + 0.03 * n, n * 2 + i);
    const y = surf + 1.2 + 0.8 * noise(n + i * 3, 85) + l.sway(0.5, 0.4 + 0.07 * n, n);
    const pw = 14 + 6 * noise(n + i * 3, 86);
    p.fill({ x: x - pw / 2, y: y - 1.5, w: pw, h: 4.2 }, alpha(BLACK, 0.12), 2.1);
    p.fill({ x: x - pw / 2, y: y - 2.2, w: pw, h: 4 }, c.moss, 2);
    p.fill({ x: x - pw / 2 + 1.5, y: y - 2.2, w: pw - 3, h: 1.3 }, alpha(c.mossLit, 0.8), 0.7);
    if (n === 0) {
      p.fill({ x: x - 3, y: y - 6, w: 6, h: 4.4 }, alpha(cs.primary, 0.9), 2.2);
      p.fill({ x: x - 1.4, y: y - 7.2, w: 2.8, h: 3.4 }, mix(cs.primaryContainer, c.light, 0.4), 1.4);
      dot(p, x, y - 4.6, 0.9, c.sun);
    }
  }
}

/**
 * Draws the ducks that float in the basins, a pair at the far end of each: a body that rides the water, a head with its beak, a wing
 * and a tail, with the ring that it makes. They paddle a little, flee from the pointer and come back.
 */
export function ducks(l: LockScene, i: number, x0: number, x1: number, surf: number): void {
  const { p, g, c, cs, st } = l;
  if (!drawn(KIND.duck) || g.basin < 90 || (i !== 0 && i !== g.n + 1)) return;
  for (let n = 0; n < 2; n++) {
    let d = n;
    let dir = 1;
    let home = x0 + 30 + n * 30;
    if (i === g.n + 1) {
      d = n + 2;
      dir = -1;
      home = x1 - 30 - n * 30;
    }
    let target = 0;
    if (l.look.known && Math.abs(l.look.y - surf) < 60) {
      const dx = home - l.look.x;
      if (Math.abs(dx) < 120) {
        target = sign(dx) * (1 - Math.abs(dx) / 120) * 30;
      }
    }
    const flee = st.ease(LK.duck + d, target, SPRINGS.defaultSpatial);
    const x = home + flee + l.sway(6, 0.11 + 0.02 * d, d * 1.9);
    const bob = l.sway(0.8, 0.5 + 0.06 * d, d);
    const y = surf - 3.6 + bob;
    const body = mix(c.light, cs.secondaryContainer, 0.35);
    // The ring that it makes, and its reflection.
    p.stroke({ x: x - 13, y: surf - 0.6, w: 26, h: 4 }, alpha(c.light, 0.4), 2, 1);
    p.fill({ x: x - 8, y: surf + 3, w: 16, h: 3 }, alpha(body, 0.2), 1.5);
    p.fill({ x: x - 8, y: y - 1, w: 16, h: 7.4 }, body, 3.7);
    p.fill({ x: x - 4.5, y: y + 0.4, w: 9, h: 3.6 }, mix(body, c.wing, 0.5), 1.8);
    p.fill({ x: x - 10.2 * dir - 2.2, y: y - 3.4, w: 4.4, h: 4.8 }, body, 2);
    const hx = x + 8 * dir;
    dot(p, hx, y - 4.6, 3.3, cs.tertiary);
    p.fill({ x: hx + dir * 3.6 - 1.8, y: y - 4.4, w: 3.6, h: 1.8 }, cs.primaryFixedDim, 0.9);
    dot(p, hx + dir * 0.6, y - 5.4, 0.6, BLACK);
  }
}

/**
 * Draws the foam that gathers on the water at the two towers of body i: a little where the water rests, and more where the chamber at
 * the tower fills or drains, and the wake of a boat that goes through it.
 */
export function foam(l: LockScene, i: number, x0: number, x1: number, surf: number): void {
  const { p, g, c, st } = l;
  if (!drawn(KIND.foam)) return;
  let left = 0.35;
  let right = 0.35;
  if (i >= 1 && i <= g.n) {
    const flow = st.v[LK.fill + i - 1].v;
    left += unit(flow / 2) * 0.65;
    right += unit(-flow / 2) * 0.65;
  }
  for (let n = 0; n < 3; n++) {
    const width = 10 - 2.6 * n;
    const off = n * 6.5;
    const bob = l.sway(0.9, 0.7 + 0.1 * n, n + i);
    if (i > 0) {
      p.fill({ x: x0 + 1 + off, y: surf - 2 + bob, w: width, h: 3.2 }, alpha(c.light, 0.55 * left * (1 - 0.2 * n)), 1.6);
    }
    if (i <= g.n) {
      p.fill({ x: x1 - 1 - off - width, y: surf - 2 - bob, w: width, h: 3.2 }, alpha(c.light, 0.55 * right * (1 - 0.2 * n)), 1.6);
    }
  }
}

/**
 * Draws what the water mirrors: the lamps of the towers at its two ends, the sun or the moon, in streaks that narrow, and the window of
 * the keeper.
 */
export function mirror(l: LockScene, i: number, x0: number, x1: number, surf: number, depth: number): void {
  const { p, g, c } = l;
  if (!drawn(KIND.mirror) || depth < 22) return;
  const sides = [i - 1, i];
  for (let k = 0; k < 2; k++) {
    const side = sides[k];
    if (side < 0 || side > g.n || !drawn(KIND.lamp)) continue;
    const a = Math.min(l.lamp[side], 1.2);
    if (a < 0.3) continue;
    let lx = x0 + 15;
    if (side === i) lx = x1 - 15;
    for (let n = 0; n < 4; n++) {
      p.fill(
        { x: lx - 5 + n * 0.6 + l.sway(1.2, 0.5, n + side), y: surf + 3 + n * 6, w: 10 - 2 * n, h: 2 },
        alpha(l.colour[side], 0.34 * a * (1 - 0.22 * n)),
        1,
      );
    }
  }
  const sx = g.r.x + g.r.w * 0.66 + l.parX * 14;
  if (sx > x0 + 6 && sx < x1 - 6) {
    let colour = c.sun;
    if (l.night) colour = mix(l.cs.onSurface, l.cs.primaryFixedDim, 0.2);
    for (let n = 0; n < 5; n++) {
      p.fill(
        { x: sx - 11 + n * 2 + l.sway(1.6, 0.31 + 0.05 * n, n), y: surf + 3 + n * 7, w: 22 - n * 4, h: 2.2 },
        alpha(colour, 0.3 - 0.045 * n),
        1.1,
      );
    }
  }
  const [hx] = houseAt(l);
  if (i === 0 && l.night && hx > x0 && hx < x1) {
    for (let n = 0; n < 3; n++) {
      p.fill(
        { x: hx + 5 - n * 1.5 + l.sway(1.2, 0.4, n), y: surf + 4 + n * 6, w: 10 - n * 2, h: 2 },
        alpha(c.window, 0.32 * unit(l.lamp[GATES]) * (1 - 0.25 * n)),
        1,
      );
    }
  }
}

/**
 * Draws the rings that the pointer made on the water of body i: flat rings that widen and fade, and for a press the drops of water
 * that it threw.
 */
export function ripples(l: LockScene, _i: number, x0: number, x1: number, surf: number): void {
  const { p, f, st, c } = l;
  for (const d of st.drops) {
    if (!d.live || d.x < x0 || d.x > x1) continue;
    const age = f.phase - d.born;
    if (age < 0 || age > LIFE) {
      d.live = false;
      continue;
    }
    const u = age / LIFE;
    const reach = d.reach * (1 - (1 - u) * (1 - u));
    const a = (1 - u) * Math.sqrt(1 - u) * 0.95;
    const y = surf + 4 + reach * 0.13;
    p.stroke({ x: d.x - reach, y: y - reach * 0.26, w: 2 * reach, h: reach * 0.52 }, alpha(c.light, a), reach * 0.26, 1.5);
    if (reach > 8) {
      const inner = reach * 0.58;
      p.stroke({ x: d.x - inner, y: y - inner * 0.26, w: 2 * inner, h: inner * 0.52 }, alpha(c.light, a * 0.7), inner * 0.26, 1.3);
    }
    if (d.splash && age < 0.5) {
      const t = age / 0.5;
      for (let k = 0; k < 7; k++) {
        const fk = k - 3;
        const hx = d.x + fk * 6 * (0.4 + t);
        const hy = surf - 26 * (1 - (2 * t - 1) * (2 * t - 1)) * (1 - 0.12 * Math.abs(fk));
        dot(p, hx, hy, 1.8 - t, alpha(c.light, 0.85 * (1 - t)));
      }
    }
  }
}
