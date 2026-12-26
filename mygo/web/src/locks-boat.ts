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

// The boats of the locks (mygo/ui/picture/locks_boat.go, which this follows function by function): barges that carry crates, which are
// no version in particular. A boat bobs and tilts as the picture is awake, leans to the pointer and dips where a press lands near it,
// all on springs that go past where they rest and come back (LockState); a boat that goes leaves a wake and a wave at its bow, and
// every boat is mirrored in the water. A boat that lies at a mooring is held by a rope to a bollard on the quay; a boat that is stuck
// leans.

import { alpha, BLACK, mix, shade, type Color } from "./color";
import { boatColour, type LockPose } from "./locks-cycle";
import { dot, drawn, KIND, LK, type LockScene } from "./locks-scene";

/** Draws the boats that the story says, each with what it does to the water: its shadow, its reflection, and its wake. */
export function vessels(l: LockScene): void {
  for (let i = 0; i < l.boats; i++) {
    vessel(l, l.poses[i]);
  }
}

/**
 * Draws the boat of pose b: its hull in three pieces that lean as it does, its crates, the cabin on its stern and the light at its
 * bow, with the water over its foot.
 */
export function vessel(l: LockScene, b: LockPose): void {
  const { p, g, c, cs } = l;
  const a = b.alpha;
  let width = g.boat;
  if (b.b === 1) width *= 0.9;
  const u = width / 52;
  const hull = boatColour(l, b.b);
  const lit = mix(hull, c.light, 0.35);
  const dark = shade(hull, 0.3);
  const x = b.x;
  const w = b.surface;
  const y = w - 8 * u;
  const yA = y + b.tilt * 0.5 * u;
  const yM = y;
  const yF = y - b.tilt * 0.5 * u;
  // What it does to the water: its shadow, its reflection and its wake.
  p.fill({ x: x - 26 * u, y: w - 1, w: 52 * u, h: 5 * u }, alpha(BLACK, 0.17 * a), 2.5 * u);
  if (drawn(KIND.mirror) && w + 17 * u < g.floor - 4) {
    const wob = l.sway(2.2, 0.6, 0.4);
    p.fill({ x: x - 21 * u + wob, y: w + 4 * u, w: 42 * u, h: 5 * u }, alpha(hull, 0.22 * a), 2.5 * u);
    p.fill({ x: x - 15 * u - wob * 0.7, y: w + 10 * u, w: 30 * u, h: 3.5 * u }, alpha(hull, 0.14 * a), 1.75 * u);
    p.fill({ x: x - 8 * u + wob * 0.5, y: w + 15 * u, w: 16 * u, h: 2.5 * u }, alpha(hull, 0.08 * a), 1.25 * u);
  }
  if (drawn(KIND.foam) && b.wake > 0.02) {
    const trail = 5 + Math.trunc(3 * b.wake);
    for (let n = 0; n < trail; n++) {
      const span = (12 - 1.2 * n) * u;
      const opacity = (0.5 - 0.06 * n) * (0.4 + 0.6 * b.wake) * a;
      p.fill({ x: x - 26 * u - n * 9 * u - span, y: w - 1 + l.sway(0.8, 0.9, n), w: span, h: 2.2 }, alpha(c.light, opacity), 1.1);
    }
    p.fill({ x: x + 23 * u, y: w - 2 + l.sway(0.6, 0.8, 1), w: (8 + 6 * b.wake) * u, h: 3 }, alpha(c.light, 0.5 * a), 1.5);
  }
  // The hull, in three pieces that lean as it does, with a light edge and a stripe.
  p.fill({ x: x - 21 * u, y: yM + 6 * u, w: 42 * u, h: 9 * u }, alpha(dark, a), 4.5 * u);
  p.fill({ x: x - 22 * u, y: yA, w: 17 * u, h: 12 * u }, alpha(hull, a), 6 * u);
  p.fill({ x: x - 10 * u, y: yM, w: 22 * u, h: 12 * u }, alpha(hull, a), 6 * u);
  p.fill({ x: x + 5 * u, y: yF, w: 17 * u, h: 12 * u }, alpha(hull, a), 6 * u);
  p.fill({ x: x - 20 * u, y: yA + 0.8 * u, w: 14 * u, h: 2.2 * u }, alpha(lit, 0.8 * a), 1.1 * u);
  p.fill({ x: x - 8 * u, y: yM + 0.8 * u, w: 18 * u, h: 2.2 * u }, alpha(lit, 0.8 * a), 1.1 * u);
  p.fill({ x: x + 7 * u, y: yF + 0.8 * u, w: 13 * u, h: 2.2 * u }, alpha(lit, 0.8 * a), 1.1 * u);
  p.fill({ x: x - 18 * u, y: yM + 7 * u, w: 36 * u, h: 1.8 * u }, alpha(cs.tertiary, a), 0.9 * u);
  for (let n = 0; n < 3; n++) {
    dot(p, x - 9 * u + n * 9 * u, yM + 4.5 * u, 0.9 * u, alpha(dark, 0.8 * a));
  }
  // The crates that it carries: three, one on another, in the colours of the containers of the theme.
  const deck = yM - 1;
  const crate = (cx: number, cy: number, cw: number, ch: number, colour: Color, ink: Color): void => {
    p.fill({ x: cx - cw / 2, y: cy - ch, w: cw, h: ch }, alpha(colour, a), 2 * u);
    p.fill({ x: cx - cw / 2, y: cy - ch + 0.7 * u, w: cw, h: 2 * u }, alpha(ink, 0.3 * a), 1 * u);
    p.fill({ x: cx - 0.7 * u, y: cy - ch, w: 1.4 * u, h: ch }, alpha(ink, 0.3 * a), 0);
  };
  crate(x + 1 * u, deck - b.tilt * 0.1 * u, 13 * u, 10 * u, cs.tertiaryContainer, cs.onTertiaryContainer);
  crate(x + 14 * u, deck - b.tilt * 0.3 * u, 12 * u, 9 * u, cs.primaryContainer, cs.onPrimaryContainer);
  crate(x + 7 * u, deck - 10 * u - b.tilt * 0.2 * u, 11 * u, 9 * u, cs.secondaryContainer, cs.onSecondaryContainer);
  // The cabin on the stern, with its window and its chimney, and the light at the bow.
  const cab = { x: x - 19 * u, y: yA - 8.5 * u, w: 12 * u, h: 9.5 * u };
  p.fill(cab, alpha(cs.surfaceContainerHighest, a), 2.6 * u);
  p.fill({ x: cab.x + 2.2 * u, y: cab.y + 2.4 * u, w: 7.6 * u, h: 3.4 * u }, alpha(c.sun, a), 1.2 * u);
  p.fill({ x: cab.x + 7.5 * u, y: cab.y - 4 * u, w: 3 * u, h: 5 * u }, alpha(dark, a), 1 * u);
  dot(p, x + 21 * u, yF - 2 * u, 1.9 * u, alpha(c.sun, a));
  if (drawn(KIND.lamp)) {
    dot(p, x + 21 * u, yF - 2 * u, 4.4 * u, alpha(c.sun, 0.16 * a));
  }
  // The water over its foot, which makes it sit in the water.
  p.fill({ x: x - 24 * u, y: w - 1.2, w: 48 * u, h: 3.6 }, alpha(l.water[b.body], 0.5 * a), 1.8);
  p.fill({ x: x - 24 * u, y: w - 1.2, w: 48 * u, h: 1.4 }, alpha(c.light, 0.4 * a), 0.7);
}

/**
 * Draws the rings on the walls and the ropes that hold the boats that lie at a mooring: beads along a hanging line, which sags as the
 * boat is slack and swings where a press knocks the boat.
 */
export function moored(l: LockScene): void {
  const { p, g, c, st } = l;
  if (!drawn(KIND.rope)) return;
  const iron = mix(l.cs.onSurfaceVariant, c.stoneDark, 0.4);
  for (let i = 0; i < l.boats; i++) {
    const b = l.poses[i];
    if (!b.moored) continue;
    // The ring is set in the wall over the water, as the rings of a lock are, and the rope is made fast to the stern.
    const rx = b.x - g.boat * 0.8;
    const ry = b.surface - 12;
    p.fill({ x: rx - 1.2, y: ry - 7, w: 2.4, h: 8 }, alpha(c.stoneDark, b.alpha), 1.2);
    p.stroke({ x: rx - 4.6, y: ry - 3, w: 9.2, h: 9.2 }, alpha(iron, b.alpha), 4.6, 1.7);
    const ax = b.x - g.boat * 0.4;
    const ay = b.surface - 9;
    const slack = 4 + st.v[LK.sag + b.b].x * 0.4;
    const beads = 9;
    for (let k = 1; k < beads; k++) {
      const t = k / beads;
      const x = rx + (ax - rx) * t;
      const y = ry + (ay - ry) * t + 4 * t * (1 - t) * (slack + l.sway(1.4, 0.4, k * 0.2));
      dot(p, x, y, 0.9, alpha(c.reedHead, b.alpha));
    }
  }
}
