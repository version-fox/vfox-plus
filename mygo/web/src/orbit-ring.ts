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

// The ring of the orbit (mygo/ui/picture/orbit_ring.go): the ring itself, which the versions of a plugin are beads of, the beads of the
// other versions (each carries nothing, but that it is one), the route that marches to the seat while the task runs, and the track of the
// tasks that wait.

import type { Painting } from "./activity-paint";
import { alpha, BLACK, mix, WHITE, type Color } from "./color";
import { beadSway, drawn, PORT, pull, RING_BEADS, spot } from "./orbit-sky";
import { wrap } from "./orbit-story";
import { accent, brighten, disc, frac, light, tone, type View } from "./orbit-view";

/** The colours of the bead of the other version of the tone `which`, which is lit from above and the left: its body, and a lighter colour for the edge that the light falls on. */
function beadColours(v: View, which: number): { body: Color; rim: Color } {
  const { cs } = v;
  let body: Color;
  if (v.dark) {
    if (which === 1) body = mix(cs.tertiaryContainer, cs.onTertiaryContainer, 0.12);
    else if (which === 2) body = mix(cs.secondaryContainer, cs.onSecondaryContainer, 0.12);
    else body = mix(cs.primaryContainer, cs.onPrimaryContainer, 0.12);
    return { body, rim: mix(body, WHITE, 0.35) };
  }
  // In a light sky the beads are the pastels, which stay clean where the colours mixed with their darks go to mud.
  if (which === 1) body = mix(cs.tertiaryContainer, cs.tertiary, 0.18);
  else if (which === 2) body = mix(cs.secondaryContainer, cs.secondary, 0.22);
  else body = mix(cs.primaryFixedDim, cs.primary, 0.12);
  return { body, rim: mix(body, WHITE, 0.6) };
}

/** How many beads the ring is drawn with. */
export const RING_BEAD_COUNT = 96;

/**
 * Paints the ring, as a ring of small beads that shimmer and, behind the bead of a task that runs, are lit by it, and the other versions
 * of the plugin, which are beads of it that carry nothing: lit from above and the left, swaying along the ring and across it, and leaning
 * to the pointer.
 */
export function beads(v: View): void {
  if (!drawn("beads")) return;
  const { cs, p } = v;
  const gather = v.story.gather.x;
  // Where the bead of the task is on the ring, which the ring is lit round while it goes round.
  const here = PORT + v.story.off.x;
  const trail = drawn("traveller");
  for (let j = 0; j < RING_BEAD_COUNT; j++) {
    const angle = (j / RING_BEAD_COUNT) * 2 * Math.PI;
    const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
    const near = 0.5 + 0.5 * sin;
    const shimmer = 0.5 + 0.5 * Math.sin(1.7 * v.ph + j * 0.55);
    let strength = (0.2 + 0.1 * near) * (1 - v.e * 0.4 * shimmer) * brighten(v);
    let size = (1.15 + 0.5 * near) * v.u;
    let col = tone(v, 0);
    if (!v.dark) {
      col = cs.primary;
      strength *= 0.8;
    }
    const behind = wrap(here - angle);
    if (trail && gather > 0.01 && behind > 0 && behind < 1.1) {
      // The ring is lit behind the bead that goes round it.
      const lit = gather * (1 - behind / 1.1);
      strength += 0.55 * lit;
      size *= 1 + 0.8 * lit;
    }
    disc(p, v.c.x + cos * v.radius, v.c.y + sin * v.radius, size, alpha(col, Math.min(strength, 0.95)));
  }
  RING_BEADS.forEach((bead, i) => {
    const { along, across, swing } = beadSway(i, v.e, v.ph);
    const at = spot(v.c, v.radius, bead.angle, along, across, swing);
    const lean = pull(at.x, at.y, v.q.x, v.q.y, v.w, 0.07, 110 * v.u);
    at.x += lean.x;
    at.y += lean.y;
    const size = bead.size * v.u;
    const { body, rim } = beadColours(v, bead.tone);
    const lit = light(v, at);
    disc(p, at.x, at.y + size * 0.2, size * 1.1, alpha(BLACK, 0.16));
    disc(p, at.x, at.y, size, rim);
    disc(p, at.x - lit.x * 0.05 * size, at.y - lit.y * 0.05 * size, size * 0.9, body);
    disc(p, at.x + lit.x * size * 0.2, at.y + lit.y * size * 0.2, size * 0.3, alpha(WHITE, 0.38));
  });
}

/**
 * Paints the route of a task that runs: dots that march between the bead of the task on the ring and the seat, to it for a use and from it
 * for an unuse. It says that something is on its way and nothing of how far: the dots go round again and again.
 */
export function route(v: View): void {
  const g = v.story.gather.x;
  if (g < 0.02 || !drawn("traveller")) return;
  const dots = 7;
  const [from, to] = v.cast.unuse ? [v.c, v.bRing] : [v.bRing, v.c];
  const col = v.dark ? mix(accent(v), WHITE, 0.25) : v.cs.primary;
  // The ends of the route are the edges of what it joins: it begins and ends outside them.
  for (let j = 0; j < dots; j++) {
    const t = frac(0.9 * v.ph + j / dots);
    const reach = 0.2 + 0.58 * t;
    const fade = Math.sin(Math.PI * t);
    disc(v.p, from.x + (to.x - from.x) * reach, from.y + (to.y - from.y) * reach, (1.5 + 1.9 * fade) * v.u, alpha(col, 0.85 * g * fade));
  }
}

/** How far across the ellipse of the tasks that wait reaches. */
function satelliteRx(v: View): number {
  return Math.max(Math.min(v.radius * 1.85, v.r.w / 2 - 28), v.radius + 20);
}

/** How many of the tasks that wait go round the track. */
export const ORBITING = 4;

/** Paints the track that the tasks that wait go round, in beads: the half behind the ring before it is drawn, the half before it after. */
export function track(v: View, front: boolean): void {
  if (v.cast.others.length === 0 || !drawn("track")) return;
  const count = 40;
  const [rx, ry] = [satelliteRx(v), v.radius * 0.42];
  for (let j = 0; j < count; j++) {
    const angle = (j / count) * 2 * Math.PI;
    const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
    if (sin >= 0 !== front) continue;
    let strength = 0.2 + 0.1 * sin;
    // A light that runs along the track.
    if (v.e > 0) strength += v.e * 0.22 * (0.5 + 0.5 * Math.sin(angle * 2 - v.ph * 1.6)) ** 3;
    const col = v.dark ? tone(v, 0) : v.cs.primary;
    disc(v.p, v.c.x + cos * rx, v.c.y + sin * ry, (1.5 + 0.5 * sin) * v.u, alpha(col, Math.min(strength * brighten(v), 0.9)));
  }
}

/**
 * Draws the tasks that wait on their way round the ring: those behind it before the ring is drawn, and those before it after. They swing
 * along their track, and the nearer ones are larger.
 */
export function satellites(v: View, s: Painting, front: boolean): void {
  if (!drawn("satellites")) return;
  const waiting = v.cast.others;
  const n = Math.min(waiting.length, ORBITING);
  const [rx, ry] = [satelliteRx(v), v.radius * 0.42];
  for (let i = 0; i < n; i++) {
    let angle = 0.6 + (i * 2 * Math.PI) / n;
    angle += v.e * 0.5 * Math.sin(0.55 * v.ph + i * 1.9);
    const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
    if (sin >= 0 !== front) continue;
    let at = { x: v.c.x + cos * rx, y: v.c.y + sin * ry };
    if (v.e > 0) {
      at.y += v.e * 3 * Math.sin(1.3 * v.ph + i * 2.3) * v.u;
      const lean = pull(at.x, at.y, v.q.x, v.q.y, v.w, 0.1, 90 * v.u);
      at = { x: at.x + lean.x, y: at.y + lean.y };
    }
    // Nearer ones are larger.
    const size = 24 * s.f.text;
    const k = (20 + 4 * sin) / 24;
    // A soft shadow under each.
    disc(v.p, at.x, at.y + size * k * 0.42, size * k * 0.9, alpha(BLACK, 0.1));
    const sdk = waiting[i].sdk;
    v.p.scaled(at, k, () => s.avatar(sdk, at, size, 0, 1));
  }
}
