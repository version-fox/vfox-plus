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

// The landscape of the locks (mygo/ui/picture/locks_world.go, which this follows function by function): the sky with its sun or moon,
// its clouds, stars and far birds, the hills in three rows that lean with the pointer, the bank with its grass and the keeper's house,
// the walls of stone behind the water, the mast with its flag, the plaque that names the folder, the birds on the towers, the ground
// and the reeds in front, and the insect that comes to the pointer. What each part does is told where it is drawn; where a touch moves
// it, it is on a spring of LockState (locks-scene.ts) and comes back to where it rests.

import { elapsed } from "./activity-model";
import { alpha, BLACK, mix, shade, type Color } from "./color";
import { BIRDS, CLUMPS, dot, drawn, GATES, KIND, LK, noise, PIER, SKY, sign, unit, type LockScene } from "./locks-scene";
import { SPRINGS } from "./spring";

/** What a second is, in the milliseconds that the time of a frame is counted in (the desktop's Duration.Seconds). */
const SECOND = 1000;

/**
 * Draws the sky and what is in it: bands that gather the colour of the horizon, the sun or the moon with a halo that breathes, the
 * stars of the night, clouds that drift, birds that fly far off, and the motes of the day or the fireflies of the night that float in
 * the air.
 */
export function sky(l: LockScene): void {
  const { p, g, c } = l;
  const r = g.r;
  const span = g.coping - r.y;
  const band = span / SKY.length;
  for (let i = 0; i < SKY.length; i++) {
    p.fill({ x: r.x, y: r.y + band * i, w: r.w, h: band + 1 }, mix(c.page, c.horizon, SKY[i]), 0);
  }
  const free = g.coping - r.y - g.top;
  if (free < 12) return;
  const sx = r.x + r.w * 0.66 + l.parX * 14;
  const sy = r.y + g.top + free * 0.3 + l.parY * 3;
  const breath = 1 + l.sway(0.07, 0.12, 0);
  if (l.night) {
    const moon = mix(l.cs.onSurface, l.cs.primaryFixedDim, 0.2);
    dot(p, sx, sy, 26 * breath, alpha(moon, 0.04));
    dot(p, sx, sy, 17 * breath, alpha(moon, 0.09));
    dot(p, sx, sy, 9, alpha(moon, 0.94));
    dot(p, sx - 2.8, sy - 2, 2, alpha(shade(moon, 0.14), 0.7));
    dot(p, sx + 3, sy + 2.6, 1.4, alpha(shade(moon, 0.14), 0.6));
    if (drawn(KIND.star)) {
      for (let i = 0; i < 18; i++) {
        const x = r.x + (0.03 + 0.94 * noise(i, 1)) * r.w + l.parX * 3;
        const y = r.y + g.top - 4 + noise(i, 2) * (free - 4) * 0.9;
        const a = Math.min(Math.max(0.5 + l.sway(0.4, 0.35 + 0.25 * noise(i, 3), i * 1.9), 0.15), 1);
        dot(p, x, y, 0.8 + 0.9 * noise(i, 4), alpha(moon, a));
        if (noise(i, 5) > 0.7) {
          p.fill({ x: x - 3, y: y - 0.4, w: 6, h: 0.8 }, alpha(moon, a * 0.5), 0.4);
          p.fill({ x: x - 0.4, y: y - 3, w: 0.8, h: 6 }, alpha(moon, a * 0.5), 0.4);
        }
      }
    }
  } else {
    dot(p, sx, sy, 30 * breath, alpha(c.sun, 0.06));
    dot(p, sx, sy, 21 * breath, alpha(c.sun, 0.1));
    dot(p, sx, sy, 14, alpha(c.sun, 0.2));
    dot(p, sx, sy, 9, c.sun);
  }
  // The clouds drift as far as the picture is awake, and lean with the pointer.
  if (drawn(KIND.cloud)) {
    for (let i = 0; i < 3; i++) {
      const k = 0.8 + 0.5 * noise(i, 80);
      const cx = r.x + r.w * (0.18 + 0.32 * i + 0.08 * noise(i, 81)) + l.sway(10, 0.043 + 0.01 * i, i * 2.3) + l.parX * 7;
      const cy = r.y + g.top + free * (0.2 + 0.12 * (i % 2) + 0.1 * noise(i, 82));
      let cloud = alpha(c.light, 0.55);
      if (l.night) {
        cloud = alpha(l.cs.onSurface, 0.07);
      }
      p.fill({ x: cx - 22 * k, y: cy, w: 46 * k, h: 11 * k }, cloud, 5.5 * k);
      p.fill({ x: cx - 35 * k, y: cy + 3 * k, w: 30 * k, h: 9 * k }, cloud, 4.5 * k);
      p.fill({ x: cx + 7 * k, y: cy + 2 * k, w: 28 * k, h: 9 * k }, cloud, 4.5 * k);
      p.fill({ x: cx - 12 * k, y: cy - 5 * k, w: 24 * k, h: 10 * k }, cloud, 5 * k);
    }
  }
  // Birds that fly far off, with their wings that beat.
  if (drawn(KIND.bird)) {
    for (let i = 0; i < 3; i++) {
      const fi = i;
      const bx = r.x + r.w * (0.12 + 0.3 * i + 0.1 * noise(i, 60)) + l.sway(34, 0.03 + 0.01 * fi, fi * 2.1);
      const by = r.y + g.top + free * (0.28 + 0.2 * noise(i, 61)) + l.sway(5, 0.08, fi);
      const flap = l.sway(1.7, 1.6 + 0.2 * fi, fi);
      const far = alpha(c.bird, 0.55);
      p.fill({ x: bx - 5.5, y: by - flap, w: 5.5, h: 1.5 }, far, 0.75);
      p.fill({ x: bx, y: by - flap, w: 5.5, h: 1.5 }, far, 0.75);
      dot(p, bx, by + 0.8, 1.1, far);
    }
  }
  // What floats in the air: motes in the light of the day, fireflies that glow and fade in the dark.
  if (drawn(KIND.mote)) {
    for (let i = 0; i < 10; i++) {
      const x = r.x + (0.04 + 0.92 * noise(i, 13)) * r.w + l.sway(9, 0.11 + 0.05 * noise(i, 14), i * 1.3);
      const y = r.y + g.top + 6 + noise(i, 15) * (g.floor - r.y - g.top - 30) + l.sway(5, 0.17 + 0.04 * noise(i, 16), i * 0.7);
      if (l.night) {
        const a = Math.min(Math.max(0.55 + l.sway(0.45, 0.5 + 0.1 * noise(i, 17), i), 0.2), 1);
        dot(p, x, y, 5, alpha(c.sun, a * 0.16));
        dot(p, x, y, 1.4, alpha(c.sun, a));
      } else {
        dot(p, x, y, 3, alpha(c.sun, 0.1));
        dot(p, x, y, 1.1, alpha(c.sun, 0.5));
      }
    }
  }
}

/**
 * Draws a row of hills that end at the bank, `count` of them, each between `base` and `base + tall` of the room of the sky high and
 * moved by `shift`: the farther the row, the paler and the less it moves.
 */
export function ridge(l: LockScene, colour: Color, count: number, base: number, tall: number, shift: number, salt: number): void {
  const { p, g } = l;
  const free = g.coping - g.r.y - g.top;
  for (let i = 0; i < count; i++) {
    const w = (g.r.w / count) * (1.5 + 0.8 * noise(i, salt));
    const cx = g.r.x + (g.r.w * (i + 0.5)) / count + (noise(i, salt + 1) - 0.5) * 40 + shift;
    const h = free * (base + tall * noise(i, salt + 2));
    p.fill({ x: cx - w / 2, y: g.coping - h, w, h: h + 10 }, colour, Math.min(w / 2, h * 1.4));
  }
}

/** Draws the hills in three rows, which lean with the pointer by as much as they are near, and the trees on the nearest. */
export function hills(l: LockScene): void {
  const { p, g, c } = l;
  const r = g.r;
  const free = g.coping - r.y - g.top;
  if (free < 24) return;
  ridge(l, c.hillFar, Math.min(Math.max(Math.trunc(r.w / 110), 4), 12), 0.24, 0.3, l.parX * 4, 5);
  ridge(l, c.hillMid, Math.min(Math.max(Math.trunc(r.w / 90), 5), 14), 0.14, 0.2, l.parX * 8, 20);
  const near = Math.min(Math.max(Math.trunc(r.w / 70), 6), 20);
  ridge(l, c.hillNear, near, 0.05, 0.14, l.parX * 12, 8);
  if (!drawn(KIND.tree)) return;
  for (let i = 0; i < near; i++) {
    if (noise(i, 11) < 0.4) continue;
    const w = (r.w / near) * (1.5 + 0.8 * noise(i, 8));
    const cx = r.x + (r.w * (i + 0.5)) / near + (noise(i, 9) - 0.5) * 40 + l.parX * 12;
    const h = free * (0.05 + 0.14 * noise(i, 10));
    const tx = cx + (noise(i, 12) - 0.5) * w * 0.4;
    const top = g.coping - h;
    const lean = l.sway(1.4, 0.2 + 0.05 * noise(i, 14), i);
    const trunk = 5 + 5 * noise(i, 15);
    p.fill({ x: tx - 1, y: top - trunk + 4, w: 2, h: trunk + 2 }, c.stoneDark, 1);
    dot(p, tx + lean * 0.6, top - trunk, 4.6, c.tree);
    dot(p, tx - 3 + lean, top - trunk + 2, 3.4, c.leaf);
    dot(p, tx + 3.4 + lean, top - trunk + 2.4, 3, c.leaf);
  }
}

/**
 * Draws the bank over the walls: the grass with its tufts and flowers that bend in the wind, the bushes and the tall trees along it,
 * and the coping stones, which are mossy in places.
 */
export function bank(l: LockScene): void {
  const { p, g, c } = l;
  const r = g.r;
  p.fill({ x: r.x, y: g.coping - 8, w: r.w, h: 10 }, c.grass, 0);
  p.fill({ x: r.x, y: g.coping - 8, w: r.w, h: 2 }, alpha(c.grassLit, 0.6), 0);
  trees(l);
  if (drawn(KIND.tuft)) {
    for (let i = 0; i * 13 < r.w; i++) {
      const x = r.x + 3 + i * 13;
      const h = 4 + 7 * noise(i, 70);
      const bend = l.sway(1.8, 0.3 + 0.07 * noise(i, 71), i * 0.9);
      p.fill({ x: x + bend * 0.5, y: g.coping - 8 - h, w: 2, h: h + 1 }, c.grassLit, 1);
      p.fill({ x: x + 3 + bend * 0.7, y: g.coping - 8 - h * 0.7, w: 1.6, h: h * 0.7 + 1 }, c.grass, 0.8);
    }
  }
  if (drawn(KIND.flower)) {
    for (let i = 0; i * 31 < r.w; i++) {
      const x = r.x + 9 + i * 31 + 12 * noise(i, 87);
      const h = 7 + 5 * noise(i, 88);
      let bloom = l.cs.primary;
      switch (i % 3) {
        case 1:
          bloom = l.cs.secondary;
          break;
        case 2:
          bloom = l.cs.primaryFixedDim;
          break;
      }
      const bend = l.sway(1.6, 0.35 + 0.05 * noise(i, 89), i);
      p.fill({ x: x + bend * 0.5, y: g.coping - 8 - h, w: 1, h: h + 1 }, c.grass, 0.5);
      dot(p, x + bend, g.coping - 8 - h, 2.1, mix(bloom, c.light, 0.15));
      dot(p, x + bend, g.coping - 8 - h, 0.8, c.sun);
    }
  }
  p.fill({ x: r.x, y: g.coping, w: r.w, h: 7 }, c.coping, 0);
  p.fill({ x: r.x, y: g.coping, w: r.w, h: 1.6 }, alpha(c.light, 0.55), 0);
  p.fill({ x: r.x, y: g.coping + 5, w: r.w, h: 2 }, alpha(c.stoneDark, 0.45), 0);
  let x = r.x + 14;
  for (let i = 0; x < r.x + r.w; i++) {
    p.fill({ x, y: g.coping, w: 1, h: 7 }, c.mortar, 0);
    x += 24 + 14 * noise(i, 74);
  }
  if (drawn(KIND.moss)) {
    for (let i = 0; i < 9; i++) {
      const mw = 14 + 18 * noise(i, 75);
      p.fill({ x: r.x + noise(i, 76) * (r.w - mw), y: g.coping + 0.5, w: mw, h: 4 + 2 * noise(i, 77) }, alpha(c.moss, 0.7), 2.4);
    }
  }
}

/**
 * Draws the bushes and the tall trees that stand on the bank: poplars that are columns of leaves, which sway at their tops as the
 * picture is awake.
 */
export function trees(l: LockScene): void {
  const { p, g, c } = l;
  const r = g.r;
  const base = g.coping - 8;
  if (!drawn(KIND.tree) || base - r.y - g.top < 50) return;
  for (let i = 0; i < 6; i++) {
    const x = r.x + r.w * (0.02 + 0.19 * i + 0.06 * noise(i, 90)) + l.parX * 6;
    if (i % 2 === 1) {
      // A bush.
      const w = 20 + 14 * noise(i, 91);
      p.fill({ x: x - w / 2, y: base - 11, w, h: 12 }, c.bush, 6);
      p.fill({ x: x - w / 2 + 3, y: base - 14, w: w * 0.6, h: 9 }, c.bush, 4.5);
      p.fill({ x: x - w / 2 + 4, y: base - 13, w: w * 0.4, h: 3 }, mix(c.bush, c.light, 0.25), 1.5);
      continue;
    }
    const h = 36 + 12 * noise(i, 92);
    const lean = l.sway(2.4, 0.16 + 0.04 * noise(i, 93), i * 1.3);
    p.fill({ x: x - 1.4, y: base - 10, w: 2.8, h: 11 }, c.stoneDark, 1);
    for (let n = 0; n < 3; n++) {
      const fn = n;
      const w = 11 - fn * 1.6;
      const top = base - 10 - ((h - 10) * (fn + 1)) / 3;
      const shift = (lean * (fn + 1)) / 3;
      p.fill({ x: x - w / 2 + shift, y: top, w, h: (h - 10) / 3 + 7 }, mix(c.tree, c.leaf, fn * 0.3), w / 2);
      p.fill({ x: x - w / 2 + shift + 1.5, y: top + 2, w: w * 0.3, h: (h - 10) / 3 }, alpha(c.leaf, 0.5), 1);
    }
  }
}

/** How large the house of the keeper is: smaller where the picture is narrow. */
export function houseScale(l: LockScene): number {
  if (l.g.narrow) {
    return 0.9;
  }
  return 1.3;
}

/** Where the house of the keeper stands: on the bank over the upper basin, and its base. */
export function houseAt(l: LockScene): [number, number] {
  return [l.g.r.x + l.g.basin * 0.34 + 32 * houseScale(l), l.g.coping - 6];
}

/**
 * Draws the house of the lock-keeper on the bank: walls, a roof of courses, a door, a window that is lit and a chimney whose smoke
 * rises, with a fence and the lamp at the door.
 */
export function house(l: LockScene): void {
  const { p, g, c } = l;
  if (g.coping - g.r.y - g.top < 40) return;
  const [hx, base] = houseAt(l);
  const k = houseScale(l);
  const bw = 46 * k;
  const bh = 24 * k;
  p.fill({ x: hx - bw / 2 + 3 * k, y: base - 1, w: bw + 4 * k, h: 4 }, alpha(BLACK, 0.1), 2);
  p.fill({ x: hx - bw / 2, y: base - bh, w: bw, h: bh }, c.houseWall, 2 * k);
  p.fill({ x: hx + bw / 2 - 9 * k, y: base - bh, w: 9 * k, h: bh }, alpha(BLACK, 0.07), 2 * k);
  p.fill({ x: hx - bw / 2, y: base - 3 * k, w: bw, h: 3 * k }, alpha(c.stoneDark, 0.5), 1);
  p.fill({ x: hx - bw / 2 + 6 * k, y: base - 15 * k, w: 8 * k, h: 15 * k }, c.door, 2.5 * k);
  dot(p, hx - bw / 2 + 12 * k, base - 7 * k, 0.8 * k, c.sun);
  // The window, which is lit where the lamp of the keeper is: much so in the dark.
  const win = { x: hx + 5 * k, y: base - 18 * k, w: 12 * k, h: 10 * k };
  const lit = unit(l.lamp[GATES] * 0.8);
  if (drawn(KIND.lamp)) {
    if (l.night) {
      dot(p, win.x + win.w / 2, win.y + win.h / 2, 30 * k, alpha(c.window, 0.1 * lit));
      dot(p, win.x + win.w / 2, win.y + win.h / 2, 18 * k, alpha(c.window, 0.13 * lit));
    }
    p.fill(win, mix(c.houseWall, c.window, 0.25 + 0.75 * lit * (l.night ? 1 : 0) + 0.2 * lit), 1.5 * k);
  } else {
    p.fill(win, mix(c.houseWall, c.window, 0.25), 1.5 * k);
  }
  p.fill({ x: win.x + win.w / 2 - 0.5, y: win.y, w: 1, h: win.h }, alpha(c.door, 0.7), 0);
  p.fill({ x: win.x, y: win.y + win.h / 2 - 0.5, w: win.w, h: 1 }, alpha(c.door, 0.7), 0);
  p.fill({ x: win.x - 1.5 * k, y: win.y + win.h, w: win.w + 3 * k, h: 2 * k }, c.stoneLit, 1);
  // The roof, in courses.
  for (let i = 0; i < 4; i++) {
    const w = (60 - 13 * i) * k;
    p.fill({ x: hx - w / 2, y: base - bh - 5 * k * (i + 1) + 1, w, h: 5.6 * k }, mix(c.roof, c.light, 0.08 * i), 2 * k);
  }
  p.fill({ x: hx - 30 * k, y: base - bh - 3, w: 60 * k, h: 2 * k }, alpha(BLACK, 0.12), 1);
  // The chimney, and its smoke.
  const cx = hx + 14 * k;
  const cy = base - bh - 16 * k;
  p.fill({ x: cx - 3.5 * k, y: cy, w: 7 * k, h: 14 * k }, mix(c.houseWall, c.stoneDark, 0.5), 1.2);
  p.fill({ x: cx - 4.5 * k, y: cy - 2 * k, w: 9 * k, h: 3 * k }, c.stoneDark, 1.2);
  if (drawn(KIND.smoke)) {
    const puff = l.puff;
    for (let i = 0; i < 5; i++) {
      const fi = i;
      const rise = i * 7 * k * (1 + puff * 0.01);
      const x = cx + i * 3.2 * k + l.sway(3 * (0.5 + i * 0.3), 0.27 + 0.06 * fi, fi * 0.9);
      const y = cy - 5 * k - rise + l.sway(0.9, 0.5 + 0.1 * fi, fi * 0.7);
      dot(p, x, y, (2.2 + 1.1 * i) * k * (1 + puff * 0.01), alpha(l.cs.onSurfaceVariant, 0.3 - 0.05 * i));
    }
  }
  // The fence in front of the house, and the lamp over the door.
  for (let i = 0; i < 4; i++) {
    const fx = hx - bw / 2 - 14 * k - i * 5 * k;
    p.fill({ x: fx, y: base - 7 * k, w: 2.2 * k, h: 8 * k }, c.woodLit, 1);
  }
  p.fill({ x: hx - bw / 2 - 33 * k, y: base - 5 * k, w: 22 * k, h: 1.4 * k }, c.wood, 0.7);
  const [lx, ly] = l.lampAt(GATES);
  const a = Math.min(l.lamp[GATES], 1.2);
  if (drawn(KIND.lamp)) {
    dot(p, lx, ly - 8 * k, 12 * k * (0.5 + 0.5 * a), alpha(l.colour[GATES], Math.min(0.1 * a, 0.3)));
    dot(p, lx, ly - 8 * k, 2.6 * k, mix(l.colour[GATES], c.light, Math.min(a * 0.4, 0.5)));
  }
  p.fill({ x: lx - 0.7, y: ly - 8 * k, w: 1.4, h: 8 * k }, c.stoneDark, 0.6);
}

/**
 * Draws the wall of stone behind the water of body i: blocks in courses that run bond, lit from above, damp at the water and mossy,
 * with weeds that hang from the coping. Only what the water does not cover is drawn.
 */
export function wall(l: LockScene, i: number): void {
  const { p, g, c } = l;
  const [x0, x1] = g.edge(i);
  const w = x1 - x0;
  const top = g.coping + 7;
  const bottom = l.surf[i] + 4;
  if (bottom <= top) return;
  p.fill({ x: x0, y: top, w, h: bottom - top }, c.mortar, 0);
  const course = 14;
  let row = 0;
  for (let y = top; y < bottom - 1; y += course) {
    const h = Math.min(course, bottom - y) - 1.4;
    let x = x0 - (row % 2) * 20;
    for (let b = 0; x < x1; b++) {
      const k = b + row * 17 + i * 131;
      const bw = 34 + 26 * noise(k, 72);
      const bx0 = Math.max(x, x0);
      const bx1 = Math.min(x + bw - 1.6, x1);
      if (bx1 > bx0 + 2) {
        const face = mix(shade(c.stone, 0.12), c.stoneLit, 0.7 * noise(k, 73));
        p.fill({ x: bx0, y: y + 0.7, w: bx1 - bx0, h }, face, 1.5);
        p.fill({ x: bx0 + 1, y: y + 0.7, w: bx1 - bx0 - 2, h: 1.8 }, alpha(c.light, 0.34), 0.7);
        p.fill({ x: bx0 + 1, y: y + 0.7 + h - 2.6, w: bx1 - bx0 - 2, h: 2.6 }, alpha(c.stoneDark, 0.38), 0.7);
      }
      x += bw;
    }
    row++;
  }
  // The wall is dark under the coping, where the towers shade it, and damp near the water, and light between.
  for (let n = 0; n < 3; n++) {
    p.fill({ x: x0, y: top, w, h: 9 - n * 3 }, alpha(BLACK, 0.07), 0);
  }
  p.fill({ x: x0, y: top + 9, w, h: Math.min(bottom - top - 9, 22) }, alpha(c.light, 0.08), 0);
  p.fill({ x: x0, y: top, w: Math.min(w, 14), h: bottom - top }, alpha(BLACK, 0.07), 0);
  p.fill({ x: x1 - 8, y: top, w: 8, h: bottom - top }, alpha(BLACK, 0.06), 0);
  ladder(l, i, x0, top, bottom);
  if (drawn(KIND.moss)) {
    for (let n = 0; n < 4; n++) {
      const d = (n + 1) * 9;
      p.fill({ x: x0, y: bottom - 4 - d, w, h: d }, alpha(c.damp, 0.06), 0);
    }
    p.fill({ x: x0, y: bottom - 8, w, h: 5 }, alpha(c.moss, 0.5), 2.5);
    for (let n = 0; n < 6; n++) {
      const mw = 12 + 18 * noise(n + i * 6, 18);
      const mx = x0 + noise(n + i * 6, 19) * (w - mw);
      p.fill({ x: mx, y: top + 0.5, w: mw, h: 4 + 6 * noise(n + i * 6, 21) }, alpha(c.moss, 0.8), 2.4);
      if (n < 3 && bottom - top > 36) {
        const my = top + 16 + noise(n + i * 6, 22) * (bottom - top - 36);
        p.fill({ x: mx, y: my, w: mw * 0.7, h: 5 }, alpha(c.moss, 0.55), 2.5);
        p.fill({ x: mx + 2, y: my - 2, w: mw * 0.4, h: 4 }, alpha(c.mossLit, 0.6), 2);
      }
    }
  }
  drips(l, i, x0, w, top, bottom);
}

/**
 * Draws the iron ladder that is set into the wall of body i, on the side of its first tower: two rails and the rungs between them,
 * from the coping down to the water.
 */
export function ladder(l: LockScene, i: number, x0: number, top: number, bottom: number): void {
  const { p, g, c } = l;
  if (!drawn(KIND.iron) || i === 0 || (g.narrow && i === g.n + 1) || bottom - top < 34) return;
  const x = x0 + 24;
  const iron = mix(l.cs.onSurfaceVariant, c.stoneDark, 0.5);
  p.fill({ x, y: top + 2, w: 1.8, h: bottom - top - 8 }, iron, 0.9);
  p.fill({ x: x + 10, y: top + 2, w: 1.8, h: bottom - top - 8 }, iron, 0.9);
  for (let y = top + 8; y < bottom - 8; y += 8) {
    p.fill({ x, y, w: 11.8, h: 1.6 }, iron, 0.8);
    p.fill({ x, y: y + 1.6, w: 11.8, h: 1 }, alpha(BLACK, 0.14), 0.5);
  }
}

/**
 * Draws the drops that fall from the coping of the wall of body i, each from its own place and at its own pace, and the ring that
 * each makes in the water. They fall as the picture is awake.
 */
export function drips(l: LockScene, i: number, x0: number, w: number, top: number, bottom: number): void {
  const { p, c } = l;
  if (!drawn(KIND.drip) || l.f.energy <= 0 || l.f.still) return;
  for (let n = 0; n < 2; n++) {
    const k = n + i * 2;
    const x = x0 + (0.15 + 0.7 * noise(k, 23)) * w;
    const fall = ((l.tau / (2 * Math.PI)) * (0.35 + 0.2 * noise(k, 24)) + noise(k, 25)) % 1;
    if (fall > 0.82) {
      // It has landed, and rings the water.
      const t = (fall - 0.82) / 0.18;
      const reach = 2 + 7 * t;
      p.stroke({ x: x - reach, y: bottom - 4.4, w: 2 * reach, h: 2.4 }, alpha(c.light, 0.6 * (1 - t)), 1.2, 1);
      continue;
    }
    const y = top + (bottom - top - 4) * ((fall * fall) / 0.6724);
    dot(p, x, y, 1.2, alpha(c.light, 0.85 * unit(l.f.energy)));
    p.fill({ x: x - 0.5, y: y - 4, w: 1, h: 4 }, alpha(c.light, 0.35), 0.5);
  }
}

/** Where the mast of the flag stands, and how high it is, on the bank over the lower basin. */
export function mastAt(l: LockScene): [number, number] {
  const g = l.g;
  const x = g.pier[g.n] + (g.r.x + g.r.w - g.pier[g.n]) * 0.72;
  return [x, g.coping - 8 - Math.min(Math.max(g.coping - g.r.y - g.top - 14, 40), 70)];
}

/**
 * Draws the mast on the bank over the lower basin, and the flag on it, which goes up as the task succeeds and waves, and the bunting
 * that hangs between the mast and the tower, which comes with it.
 */
export function flags(l: LockScene): void {
  const { p, g, c, cs } = l;
  const [mx, top] = mastAt(l);
  const base = g.coping - 8;
  p.fill({ x: mx - 1.3, y: top, w: 2.6, h: base - top }, c.woodLit, 1.2);
  p.fill({ x: mx - 4, y: base - 3, w: 8, h: 4 }, c.stoneDark, 2);
  dot(p, mx, top - 1.5, 2.4, c.sun);
  if (!drawn(KIND.flag)) return;
  // The flag rides up the mast on its spring, which takes it a little over the top before it settles.
  const height = (base - top) * (0.14 + 0.78 * l.flag);
  const fy = base - height - 9;
  const size = 10 + 7 * unit(l.flag);
  const spread = 0.2 + 0.8 * unit(l.flag);
  for (let s = 0; s < 6; s++) {
    const fs = s;
    const x = mx + 1.3 + s * 4.4 * spread;
    const wave = l.sway(1.7 + 0.2 * s, 0.8 + 0.15 * fs, fs * 0.9);
    const h = size * (1 - 0.1 * s);
    const col = mix(cs.primary, cs.tertiary, l.done);
    p.fill({ x, y: fy + (wave * s) / 5, w: 4.8 * spread, h }, col, 1);
    p.fill({ x, y: fy + (wave * s) / 5 + h * 0.64, w: 4.8 * spread, h: h * 0.36 }, mix(col, c.light, 0.35), 1);
  }
  // The bunting: flags on a line from the top of the mast to the last tower, which hang as many as there are room for.
  if (l.done < 0.02) return;
  const x0 = g.pier[g.n] + PIER / 2 + 2;
  const y0 = g.coping - 34;
  const x1 = mx;
  const y1 = top + 3;
  const n = Math.min(Math.max(Math.trunc((x1 - x0) / 14), 4), 12);
  for (let i = 1; i < n; i++) {
    const t = i / n;
    const x = x0 + (x1 - x0) * t;
    const y = y0 + (y1 - y0) * t + 9 * t * (1 - t) * 4;
    const sway = l.sway(1.2, 0.6 + 0.07 * i, i * 0.8);
    let colour = cs.primary;
    switch (i % 4) {
      case 1:
        colour = cs.tertiary;
        break;
      case 2:
        colour = cs.secondary;
        break;
      case 3:
        colour = cs.primaryFixedDim;
        break;
    }
    const h = 8 * l.done;
    p.fill({ x: x - 2.6 + sway * 0.4, y, w: 5.2, h }, alpha(colour, l.done), 1.6);
    dot(p, x, y, 0.9, alpha(c.stoneDark, l.done));
  }
}

/**
 * Draws the plaque on the wall of the lower basin, which says the folder that the versions are moved to: a plate that hangs from the
 * coping on two chains and swings where a press knocks it, with the sign of the folder before its name, which is cut in its middle
 * where there is no room. A ring of light spreads from it as the task succeeds, and stays as a glow.
 */
export function plaque(l: LockScene): void {
  const { f, p, g, c, cs } = l;
  const target = f.parcel?.target;
  if (!target) return;
  const [x0, x1] = g.edge(g.n + 1);
  const room = Math.max(x1 - x0 - 22, Math.min(g.r.w * 0.42, 130));
  if (l.surf[g.n + 1] - g.coping < 52) return;
  const swing = l.sign;
  const size = 11.5 * f.text;
  const weight = 600;
  const icons = 14 * f.text;
  const text = l.middle(target, size, weight, room - icons - 14);
  const { w, h } = p.measure(text, size, weight);
  const height = Math.max(h + 10, 24 * f.text);
  const middle = Math.min((x0 + x1) / 2, g.r.x + g.r.w - 8 - (w + icons + 22) / 2);
  const plate = { x: middle - (w + icons + 22) / 2 + swing * 0.22, y: g.coping + 20, w: w + icons + 22, h: height };
  const chains = unit(l.done + 0.6);
  for (let n = 0; n < 2; n++) {
    const cx = n === 0 ? plate.x + 7 : plate.x + plate.w - 7;
    p.fill({ x: cx - 0.6 - swing * 0.1, y: g.coping + 7, w: 1.2, h: 14 }, alpha(c.stoneDark, chains), 0.6);
  }
  // The glow of the success: rings of light that spread over the water and the wall, and stay, soft, where it is over.
  const cx = plate.x + plate.w / 2;
  const cy = plate.y + plate.h / 2;
  if (l.done > 0.02) {
    for (let n = 0; n < 3; n++) {
      const reach = (28 + 26 * n) * (0.8 + 0.2 * l.done);
      p.stroke(
        { x: cx - reach * 1.5, y: cy - reach * 0.5, w: reach * 3, h: reach },
        alpha(cs.tertiary, (0.2 * l.done) / (n + 1)),
        reach / 2,
        1.6,
      );
    }
    const since = elapsed(f.now, f.ended) / SECOND;
    if (!f.still && since < 1.4) {
      const t = since / 1.4;
      const reach = 30 + 150 * (1 - (1 - t) * (1 - t));
      p.stroke(
        { x: cx - reach * 1.4, y: cy - reach * 0.45, w: reach * 2.8, h: reach * 0.9 },
        alpha(cs.tertiary, 0.6 * (1 - t)),
        reach * 0.45,
        2.2 * (1 - t) + 0.6,
      );
    }
  }
  p.fill({ x: plate.x + 1.5, y: plate.y + 2.5, w: plate.w, h: plate.h }, alpha(BLACK, 0.14), 6);
  p.fill(plate, cs.surfaceContainerHighest, 6);
  p.stroke(plate, alpha(cs.outline, 0.35), 6, 1);
  // The desktop's `folder` is the open folder of the set (shared/icons.json), filled as it draws all of its icons.
  p.icon("#i-folder-open-fill", plate.x + 10 + icons / 2, plate.y + plate.h / 2, icons, mix(cs.onSurfaceVariant, cs.tertiary, l.done));
  p.text(text, plate.x + 14 + icons, plate.y + (plate.h - h) / 2, size, weight, cs.onSurface);
  if (l.night) {
    dot(p, plate.x + plate.w / 2, plate.y + plate.h + 4, 22, alpha(c.sun, 0.07));
  }
}

/**
 * Draws the birds on the towers: a bird sits on its tower, nods, and hops as the pointer comes near it or as a press lands near, and
 * lands again with a squat on its spring.
 */
export function birds(l: LockScene): void {
  const { p, c, st } = l;
  if (!drawn(KIND.bird)) return;
  for (let i = 0; i < BIRDS; i++) {
    const [x, y] = l.birdAt(i);
    const target = (!st.rest && st.t >= st.from[i] && st.t < st.until[i] ? 1 : 0) * (12 + 4 * noise(i, 50));
    const hop = st.ease(LK.bird + i, target, SPRINGS.fastSpatial);
    const nod = l.sway(0.7, 0.9 + 0.2 * i, i * 2);
    // A bird that has landed squats a little, as the spring goes under where it rests.
    const squat = Math.min(hop, 0) * -0.5;
    const by = y - Math.max(hop, 0);
    let flap = 0;
    if (hop > 1.5 && !st.rest) {
      flap = Math.sin(l.tau * 7 + i) * Math.min(hop / 6, 1) * 2.2;
    }
    p.fill({ x: x - 2.2, y: by - 3, w: 1, h: 3 }, c.bird, 0.5);
    p.fill({ x: x + 0.8, y: by - 3, w: 1, h: 3 }, c.bird, 0.5);
    p.fill({ x: x - 5, y: by - 8.4 + squat, w: 10, h: 6.2 - squat }, c.bird, 3.1);
    p.fill({ x: x - 9, y: by - 7.4 + squat, w: 5.4, h: 2.4 }, c.bird, 1.2);
    p.fill({ x: x - 3.8, y: by - 7.6 + squat + flap, w: 6.4, h: 3 }, c.wing, 1.5);
    p.fill({ x: x + 2, y: by - 12.4 + squat + nod, w: 5.4, h: 5.4 }, c.bird, 2.7);
    p.fill({ x: x + 6.8, y: by - 10.4 + squat + nod, w: 3, h: 1.6 }, c.beak, 0.8);
    dot(p, x + 5, by - 10 + squat + nod, 0.6, c.light);
  }
}

/** Draws the ground that the water lies on: soil with its stones, where the picture ends. */
export function ground(l: LockScene): void {
  const { p, g, c } = l;
  const r = g.r;
  p.fill({ x: r.x, y: g.floor, w: r.w, h: g.soil + 1 }, c.soil, 0);
  p.fill({ x: r.x, y: g.floor, w: r.w, h: 3 }, alpha(shade(c.soil, 0.25), 0.7), 0);
  p.fill({ x: r.x, y: g.floor + 3, w: r.w, h: 1.4 }, alpha(c.light, 0.12), 0);
  for (let i = 0; i * 22 < r.w; i++) {
    const x = r.x + 6 + i * 22 + 10 * noise(i, 78);
    const w = 5 + 8 * noise(i, 79);
    p.fill({ x, y: g.floor + 6 + 12 * noise(i, 83), w, h: w * 0.6 }, mix(c.soil, c.light, 0.18 + 0.2 * noise(i, 84)), w * 0.3);
  }
}

/**
 * Draws the clumps of reeds in front of the water: blades of upright pieces that bend towards their tips, with a cattail among them,
 * which sway as the picture is awake, which the pointer pushes away as it comes near them and which a press knocks, on a spring that
 * takes them past their lean and back.
 */
export function reeds(l: LockScene): void {
  const { p, g, c, st } = l;
  const pieces = 7;
  if (!drawn(KIND.reed)) return;
  for (let ci = 0; ci < CLUMPS; ci++) {
    const [x, h] = l.reedAt(ci);
    let target = 0;
    if (l.look.known) {
      const dx = x - l.look.x;
      if (Math.abs(dx) < 110 && l.look.y > g.floor - 130) {
        target = sign(dx) * (1 - Math.abs(dx) / 110) * 18;
      }
    } else if (l.look.held) {
      target = 3 * ((ci % 2) * 2 - 1);
    }
    const lean = st.ease(LK.reed + ci, target, SPRINGS.fastSpatial);
    for (let b = 0; b < 4; b++) {
      const fb = b;
      const bx = x + (b - 1.5) * 4.6 + (noise(ci * 4 + b, 42) - 0.5) * 3;
      const bh = h * (0.7 + 0.3 * noise(ci * 4 + b, 43));
      const bend = lean * 0.8 + l.sway(2.6, 0.27 + 0.05 * fb, ci * 1.7 + fb * 0.9);
      let colour = c.reed;
      if (b % 2 === 1) {
        colour = c.reedLit;
      }
      const piece = bh / pieces;
      let tipX = 0;
      let tipY = 0;
      for (let k = 1; k <= pieces; k++) {
        const t = k / pieces;
        const w = 3 - 1.4 * t;
        tipX = bx + bend * t * t;
        tipY = g.floor + 2 - k * piece;
        p.fill({ x: tipX - w / 2, y: tipY, w, h: piece + 0.8 }, colour, w / 2);
      }
      if (b === 1 || (b === 2 && ci % 2 === 0)) {
        p.fill({ x: tipX - 1.7, y: tipY - 6, w: 3.4, h: 9 }, c.reedHead, 1.7);
      }
    }
  }
}

/**
 * Draws the insect that perches on the tip of a reed, and comes to the pointer where it is over the picture: a dragonfly in the light
 * of the day, whose wings beat, and a firefly in the dark, which glows.
 */
export function wisp(l: LockScene): void {
  const { p, c } = l;
  if (!drawn(KIND.wisp)) return;
  const [hx, hy] = l.wispHome();
  const x = hx + l.wispX + l.sway(2.5, 0.7, 0.3);
  const y = hy + l.wispY + l.sway(2, 0.9, 1.4);
  if (l.night) {
    const a = Math.min(Math.max(0.7 + l.sway(0.3, 1.1, 0), 0.3), 1);
    dot(p, x, y, 9, alpha(c.sun, 0.12 * a));
    dot(p, x, y, 4.4, alpha(c.sun, 0.28 * a));
    dot(p, x, y, 1.9, alpha(c.sun, a));
    return;
  }
  const body = mix(l.cs.tertiary, BLACK, 0.1);
  const beat = l.sway(2.2, 7, 0);
  const wing = alpha(c.light, 0.7);
  p.fill({ x: x - 9, y: y - 3.2 - beat, w: 8, h: 2.2 }, wing, 1.1);
  p.fill({ x: x + 1, y: y - 3.2 - beat, w: 8, h: 2.2 }, wing, 1.1);
  p.fill({ x: x - 8, y: y - 0.4 + beat, w: 7, h: 2 }, alpha(wing, 0.5), 1);
  p.fill({ x: x + 1, y: y - 0.4 + beat, w: 7, h: 2 }, alpha(wing, 0.5), 1);
  p.fill({ x: x - 6, y: y - 1.2, w: 12, h: 2.4 }, body, 1.2);
  dot(p, x + 6.4, y - 0.4, 1.8, mix(body, l.cs.primary, 0.4));
}

/**
 * Draws the light that the pointer carries: a pool of soft rings round the place where it is, in the colour of the sun, over the
 * water, the walls and the boats, which comes up as the pointer comes and goes out as it leaves, and lags a little behind it.
 */
export function halo(l: LockScene): void {
  const { p, c } = l;
  if (l.glow < 0.02 || !drawn(KIND.halo)) return;
  let a = l.glow;
  if (l.night) {
    a *= 1.4;
  }
  for (let n = 0; n < 4; n++) {
    const fn = n;
    const reach = (74 - 16 * fn) * (1 + l.sway(0.07, 0.5 + 0.11 * n, n * 1.3));
    p.fill(
      { x: l.glowX - reach, y: l.glowY - reach * 0.7, w: 2 * reach, h: 1.4 * reach },
      alpha(c.sun, a * (0.05 + 0.02 * fn)),
      reach * 0.7,
    );
  }
  dot(p, l.glowX, l.glowY, 2.6, alpha(c.light, 0.5 * a));
}
