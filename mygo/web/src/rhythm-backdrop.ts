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

// What stands behind and around the lanes of the rhythm (mygo/ui/picture/rhythm_backdrop.go): the wall with the light that it holds, the
// staff, the skyline of bars, the rig of lamps with its beams, the curtains and the speakers, and the floor. None of it says anything
// of the removal that the picture does not know: it is the stage, and what moves on it moves with the music that plays and ends with it.

import { alpha, BLACK, css, mix, shade, WHITE, type Color } from "./color";
import type { Point } from "./camera";
import { shows, STORY, type Hall } from "./rhythm-hall";
import {
  SPRING,
  barBlow,
  newRhythmBar,
  rhythmAim,
  rhythmBump,
  rhythmFlicker,
  rhythmFold,
  rhythmLamp,
  rhythmPump,
  rhythmShiver,
  rhythmStep,
  turns,
  unitOf,
  type RhythmBar,
} from "./rhythm-motion";

/** The rings of the wash: how many there are, and how far each grows from the one inside it. */
const WASH_RINGS = 6;
const WASH_STEP = 25;

/** The floor, the wall with its light, the staff and the skyline. */
export function backdrop(h: Hall): void {
  const { g, p, cs, size } = h;
  p.fill({ x: 0, y: g.foot, w: size.w, h: Math.max(size.h - g.foot, 0) }, cs.surfaceContainer);
  wall(h);
  wash(h);
  staff(h);
  skyline(h);
  footlights(h);
}

/** The back of the stage between the curtains, a little deeper than the room around it so that the lights that it holds show. */
function wall(h: Hall): void {
  if (!shows("wash")) return;
  const { g, cs, size } = h;
  const top = g.head - 4;
  h.p.fill({ x: g.curtain * 0.5, y: top, w: size.w - g.curtain, h: g.foot - top }, mix(cs.surfaceContainerLow, h.deep(), 0.55));
}

/**
 * The light that the wall holds behind the lanes: a pool of the colour of the piece around the main lane, that burns as the stage does,
 * and, once the piece ended well, an afterglow that comes up in the colour of its end and stays. It is nested soft shapes, as a glow is
 * drawn without a gradient, so that the desktop and the page draw it alike.
 */
function wash(h: Hall): void {
  const { g, st, p } = h;
  const m = g.main;
  const tone = h.mainTone();
  let a = 0;
  if (shows("wash")) a = 0.026 + 0.034 * (0.35 * st.lit + 0.65 * st.run);
  if (shows("afterglow") && st.story === STORY.done) a += 0.045 * unitOf(rhythmStep(SPRING.afterglow, st.te - 0.35));
  if (h.dark) a *= 1.4;
  if (a < 0.004) return;
  for (let k = 0; k < WASH_RINGS; k++) {
    const grow = 16 + k * WASH_STEP;
    const box = { x: m.x - grow * 1.8, y: m.y - grow * 0.5, w: m.w + 2 * grow * 1.8, h: m.h + grow * 0.9 };
    p.fill(box, alpha(tone, a), Math.min(box.w, box.h) / 2);
  }
}

/** Where the staff stands: between the speakers, and above the short lanes. */
function staffRoom(h: Hall): [number, number] {
  const { g, size } = h;
  return [g.curtain + g.speaker + 10, size.w - g.curtain - g.speaker - 10];
}

/** The row of small lights along the front of the stage: they chase one another as the groove plays, go out as the piece ends well, burn red and steady as it fails, and are dim where it waits. */
function footlights(h: Hall): void {
  if (!shows("footlights")) return;
  const { g, st, cs, p } = h;
  const [left, right] = staffRoom(h);
  const n = Math.max(Math.trunc((right - left) / 15), 4);
  for (let i = 0; i < n; i++) {
    const x = left + ((i + 0.5) * (right - left)) / n;
    const u = i / Math.max(n - 1, 1);
    const wave = 0.5 + 0.5 * turns(st.phase * 1.3 - i * 0.06);
    let level = unitOf(0.3 + 0.7 * st.live * wave);
    if (st.story === STORY.fail) level = 0.55;
    const tone = h.barTone(u);
    const lit = st.story === STORY.fail ? st.fail : st.lit;
    const color = mix(cs.outlineVariant, tone, unitOf(level * lit));
    if (level * lit > 0.4) p.fill({ x: x - 5, y: g.foot - 8, w: 10, h: 10 }, alpha(tone, 0.18 * level * lit), 5);
    p.fill({ x: x - 2.2, y: g.foot - 5.2, w: 4.4, h: 4.4 }, color, 2.2);
  }
}

/** The five lines of the score across the stage, behind the lanes, with the line that ends a measure at its end, which is the double bar of the end of a piece once it ended well. */
function staff(h: Hall): void {
  if (!shows("staff")) return;
  const { g, st, cs, p } = h;
  const [left, right] = staffRoom(h);
  const top = g.foot - 3 - g.cardH - 64;
  const line = h.dark ? alpha(cs.outline, 0.38) : alpha(cs.outlineVariant, 0.5);
  for (let k = 0; k < 5; k++) p.fill({ x: left, y: top + k * 8, w: right - left, h: 1 }, line);
  // The bar that ends the measure, and the thick one that makes it the end where the piece ended well.
  p.fill({ x: right - 1, y: top, w: 1.5, h: 33 }, alpha(cs.outline, 0.55));
  if (st.done > 0.01) p.fill({ x: right - 6.5, y: top, w: 3.5, h: 33 }, alpha(cs.tertiary, 0.7 * st.done), 1);
}

/** How far the bar at `x` is kicked, in parts of the tallest bar: by the hits on the pads, which are heard across the lanes, and lifted toward the pointer. */
function barKick(h: Hall, x: number): number {
  const { g, st, lane } = h;
  let kick = 0;
  for (const hit of st.hits) {
    const pad = lane.pads[hit.pad];
    kick += hit.bar * rhythmBump(x - (pad.x + pad.w / 2), g.main.w / 2 + 110);
  }
  return 0.34 * kick + 0.3 * st.near * rhythmBump(x - st.px, 64);
}

/**
 * How tall bar `b` stands at `x`, in parts of the tallest: it dances while the removal runs, and its end moves each bar by itself. A piece
 * that ended well gives a last chord and each bar sinks on its spring, after its time, to a calm arch; one that failed sticks where it was
 * for a moment, kicks the bars that stick, and slumps with those bars stuck high; one that was cancelled holds, and relaxes. At rest each
 * is where the end left it, whatever the phase was that the clock stopped at.
 */
export function barHeight(h: Hall, b: RhythmBar, x: number): number {
  const { st } = h;
  const live = b.live(st.phase, st.live);
  const dance = live - b.run;
  let v = live;
  switch (st.story) {
    case STORY.done: {
      const sink = rhythmStep(SPRING.sink, st.te - b.delay);
      v = live + (b.calm + 0.18 * dance - live) * sink;
      v += 0.42 * barBlow.at(st.te - 0.05 * Math.abs(2 * b.u - 1));
      break;
    }
    case STORY.fail: {
      const held = b.run + b.amp * b.wave(st.frozen);
      const slump = rhythmStep(SPRING.sink, st.te - 0.55 - 0.25 * b.u);
      v = held + (b.stuck - held) * slump;
      if (b.jam) v += 0.34 * barBlow.at(st.te - 0.02);
      break;
    }
    case STORY.cancel: {
      const held = b.run + b.amp * b.wave(st.frozen);
      const relax = rhythmStep(SPRING.settle, st.te - 0.45);
      v = held + (b.paused + 0.18 * dance - held) * relax;
      break;
    }
  }
  v *= unitOf(rhythmStep(SPRING.hit, st.tb - 0.12 * b.u));
  return Math.max(v + barKick(h, x), 0);
}

/** The row of bars across the stage: each has a height of its own, its cap that floats above it and its reflection in the floor. */
function skyline(h: Hall): void {
  if (!shows("skyline")) return;
  const { g, st, cs, p, size } = h;
  const width = g.pitch * 0.56;
  const x0 = (size.w - g.bars * g.pitch) / 2;
  for (let i = 0; i < g.bars; i++) {
    const x = x0 + (i + 0.5) * g.pitch;
    const bar = newRhythmBar(i, g.bars);
    const height = Math.min(Math.max(barHeight(h, bar, x) * g.maxBar, 2), g.maxBar * 1.12);
    const tone = h.barTone(bar.u);
    const a = 0.42 + 0.2 * st.energy + 0.1 * st.lit + (h.dark ? 0.08 : 0);
    p.fill({ x: x - width / 2, y: g.foot - height, w: width, h: height }, alpha(tone, a), width / 2);
    // The lit top of the bar.
    p.fill({ x: x - width / 2, y: g.foot - height, w: width, h: Math.min(Math.max(height * 0.3, 5), height) }, alpha(mix(tone, WHITE, 0.3), 0.5 * a), width / 2);
    if (shows("caps")) {
      const gap = bar.gap(st.phase, st.live);
      p.fill({ x: x - width / 2, y: g.foot - height - gap - 3, w: width, h: 3 }, alpha(mix(tone, cs.onSurface, 0.25), 0.7), 1.5);
    }
    if (shows("reflections")) p.fill({ x: x - width / 2, y: g.foot + 2, w: width, h: Math.min(height * 0.3, 16) }, alpha(tone, 0.1), width / 2);
  }
}

/**
 * How brightly lamp `i` of the rig burns, from 0 to 1: it burns as the groove plays, breathing a little; as the piece ends well the
 * lamps go out one after another from the sides in, and the middle one stays, dim; as it fails they flicker and then burn steadily, the
 * middle one the more, in the colour of the error; as it is cancelled they dim, and hold; where the removal waits only the middle one
 * burns, and swells and fades slowly.
 */
function lampLevel(h: Hall, i: number): number {
  const { g, st } = h;
  const n = g.lamps;
  const centre = i === Math.trunc(n / 2);
  const run = rhythmLamp(i, st.phase, st.live);
  switch (st.story) {
    case STORY.run:
      return run * st.run;
    case STORY.done: {
      const rank = Math.min(i, n - 1 - i);
      const out = unitOf(rhythmStep(SPRING.lamp, st.te - 0.3 - 0.14 * rank));
      return run * (1 - out) + (centre ? 0.6 : 0) * out;
    }
    case STORY.fail: {
      const settle = unitOf(rhythmStep(SPRING.lamp, st.te - 0.9));
      const steady = centre ? 0.7 : 0.16;
      return rhythmFlicker(st.te, i + 0x51c) * run * (1 - settle) + steady * settle;
    }
    case STORY.cancel:
      return run * (1 - 0.7 * st.cancel);
  }
  return centre ? 0.3 + 0.1 * st.energy * turns(st.phase * 0.25) : 0.05;
}

/** The truss across the stage with the lamps that hang from it, each throwing a beam that sweeps as the groove plays and holds where it was as the piece is cancelled, and the pool that it makes on the floor. */
export function rig(h: Hall): void {
  const { g, st, cs, p, size } = h;
  const n = g.lamps;
  const truss = mix(cs.outlineVariant, cs.onSurfaceVariant, 0.3);
  if (shows("truss")) p.fill({ x: g.curtain * 0.6, y: g.rigY, w: size.w - g.curtain * 1.2, h: 3.5 }, alpha(truss, 0.85), 1.75);
  if (shows("leds")) {
    // The small lights along the truss chase one another, and go out with the lamps.
    const left = g.curtain * 0.6 + 8;
    const right = size.w - g.curtain * 0.6 - 8;
    const count = Math.max(Math.trunc((right - left) / 10), 6);
    for (let i = 0; i < count; i++) {
      const u = i / (count - 1);
      const x = left + u * (right - left);
      const wave = 0.5 + 0.5 * turns(st.phase * 1.1 - u * 3);
      const level = unitOf(0.25 + 0.75 * st.live * wave);
      p.fill({ x: x - 1.4, y: g.rigY + 0.35, w: 2.8, h: 2.8 }, mix(cs.outlineVariant, h.barTone(u), unitOf(level * st.lit)));
    }
  }
  for (let i = 0; i < n; i++) {
    const x = (size.w * (i + 1)) / (n + 1);
    const y = g.rigY + 14;
    const level = lampLevel(h, i);
    let [phase, live] = [st.phase, st.live];
    if (st.story === STORY.cancel || st.story === STORY.fail) {
      // They hold where they were as the piece stopped, and then relax to where the lamps stand at rest.
      [phase, live] = [st.frozen, 1 - unitOf(rhythmStep(SPRING.settle, st.te - 0.6))];
    }
    const aim = rhythmAim(i, n, phase, live);
    let tone = h.barTone(i / Math.max(n - 1, 1));
    if (st.story === STORY.done) tone = mix(tone, cs.tertiary, 0.6);
    if (shows("beams") && level > 0.02) beam(h, x, y, aim, level, tone);
    if (shows("truss")) {
      // The clamp, the body of the lamp and its lens.
      p.fill({ x: x - 1.5, y: g.rigY + 3, w: 3, h: 5 }, alpha(truss, 0.85), 1);
      const body = mix(cs.outlineVariant, cs.surfaceContainerHighest, 0.3);
      p.fill({ x: x - 8, y: y - 6, w: 16, h: 11 }, body, 4);
      p.stroke({ x: x - 8, y: y - 6, w: 16, h: 11 }, alpha(cs.outline, 0.5), 4, 1);
      const lens = mix(cs.outlineVariant, tone, unitOf(level));
      if (level > 0.05) {
        const halo = 8 + 4 * level;
        p.fill({ x: x - halo, y: y + 1 - halo, w: 2 * halo, h: 2 * halo }, alpha(tone, 0.2 * Math.min(level, 1)), halo);
      }
      p.fill({ x: x - 4, y: y - 2, w: 8, h: 6 }, mix(lens, WHITE, 0.35 * Math.min(level, 1)), 3);
    }
  }
}

/**
 * The three cones that make a beam, one inside the other: how wide each is at the lamp and how much wider it grows for each px that it
 * falls, and how much of the light of the lamp it holds. The core is narrow and bright, and the haze around it wide and faint.
 */
const BEAM_CONES = [
  { w: 5, spread: 0.05, k: 1 },
  { w: 14, spread: 0.15, k: 0.55 },
  { w: 28, spread: 0.3, k: 0.34 },
] as const;

/**
 * The beam of the lamp at (x, y), aimed `aim` radians from the upright with `level` of its light, in `tone`: the three cones, each one
 * piece that leans with the aim and widens as it falls, brightest by the lamp and fading toward the floor on a gradient (the desktop
 * stacks upright slices, which cost it less than a gradient does, and fade alike), where the beam makes a pool.
 */
function beam(h: Hall, x: number, y: number, aim: number, level: number, tone: Color): void {
  const { g, p } = h;
  const ctx = p.ctx;
  const length = g.foot - y;
  const lean = Math.tan(aim);
  let a = 0.3 * Math.min(level, 1.2);
  if (h.dark) {
    a = 0.34 * Math.min(level, 1.2);
    tone = mix(tone, WHITE, 0.25);
  }
  const foot = x + length * lean;
  for (const cone of BEAM_CONES) {
    const [near, far] = [cone.w / 2, (cone.w + length * cone.spread) / 2];
    // The light fades to four tenths of what it is by the lamp as it reaches the floor.
    const gradient = ctx.createLinearGradient(0, y, 0, y + length);
    gradient.addColorStop(0, css(alpha(tone, a * cone.k)));
    gradient.addColorStop(1, css(alpha(tone, a * cone.k * 0.4)));
    ctx.beginPath();
    ctx.moveTo(x - near, y);
    ctx.lineTo(x + near, y);
    ctx.lineTo(foot + far, y + length);
    ctx.lineTo(foot - far, y + length);
    ctx.closePath();
    ctx.fillStyle = gradient;
    ctx.fill();
  }
  if (shows("pools")) {
    const wide = 34 + length * BEAM_CONES[2].spread;
    p.fill({ x: foot - wide / 2, y: g.foot - 4, w: wide, h: 10 }, alpha(tone, 0.2 * Math.min(level, 1)), 5);
    p.fill({ x: foot - wide / 4, y: g.foot - 2, w: wide / 2, h: 6 }, alpha(tone, 0.2 * Math.min(level, 1)), 3);
  }
}

/** The two curtains at the sides of the stage: folds that sway as the music plays, that draw a little as the piece ends well (so that the stage looks closed on it) and shake as it fails. */
export function curtains(h: Hall): void {
  if (!shows("curtains")) return;
  const { g, st, cs, p, size } = h;
  let closing = 0;
  let shake = 0;
  if (st.story === STORY.done) closing = 0.55 * rhythmStep(SPRING.settle, st.te - 0.5);
  // The shake is over within two seconds, and is none after it.
  else if (st.story === STORY.fail && st.te < 2) shake = Math.exp(-5 * st.te) * turns(11 * st.te);
  const base = mix(cs.surfaceContainerHighest, cs.primaryContainer, 0.5);
  const top = g.head - 4;
  const height = g.foot - top;
  for (let side = 0; side < 2; side++) {
    const width = g.curtain * (1 + closing);
    const pleats = Math.max(Math.trunc(width / 9), 2);
    const x = side === 1 ? size.w - width : 0;
    let cursor = x;
    for (let k = 0; k < pleats; k++) {
      let wide = (width / pleats) * (1 + 0.14 * rhythmFold(st.phase, st.live, k, side) + 0.22 * shake);
      if (k === pleats - 1) wide = Math.max(x + width - cursor, 1);
      p.fill({ x: cursor, y: top, w: wide + 0.5, h: height }, k % 2 === 1 ? shade(base, -0.05) : shade(base, 0.06));
      // The light of the fold, along one of its edges.
      p.fill({ x: cursor, y: top, w: 1.2, h: height }, alpha(WHITE, 0.14));
      cursor += wide;
    }
    // The valance, which the curtains hang from.
    p.fill({ x: x - 1, y: top, w: width + 2, h: 7 }, shade(base, 0.2), 3);
  }
}

/**
 * The two stacks at the ends of the stage, where there is room for them: a cabinet with a tweeter that shivers and a woofer that pumps
 * with the beat, a ring that spreads from each cone as it pumps, and a light that shows how the stage is. They breathe as the groove
 * plays, rattle as the piece fails and then lie still, and lie still at rest.
 */
export function speakers(h: Hall): void {
  const { g, st, cs, p, size } = h;
  if (!shows("speakers") || g.speaker < 56) return;
  const width = g.speaker;
  const height = Math.min(g.high * 0.8, 180);
  const top = g.foot - 8 - height;
  const pump = rhythmPump(st.phase, st.live);
  const kick = Math.max(st.beat, 0);
  const tone = h.barTone(0.5);
  // The rattle of a failure is over within three seconds, and is none after it.
  const rattle = st.story === STORY.fail && st.te < 3 ? 2.2 * Math.exp(-3 * st.te) : 0;
  for (let side = 0; side < 2; side++) {
    const x = side === 1 ? size.w - g.curtain * 0.7 - width : g.curtain * 0.7;
    const cab = { x, y: top, w: width, h: height };
    // A shadow that a stack of offset shapes makes: the blur of a real one is the dearest thing that a picture can draw.
    p.fill({ x: cab.x - 2, y: cab.y + 4, w: cab.w + 4, h: cab.h + 2 }, alpha(BLACK, 0.07), 16);
    p.fill({ x: cab.x - 1, y: cab.y + 2, w: cab.w + 2, h: cab.h + 1 }, alpha(BLACK, 0.08), 15);
    p.fill(cab, cs.surfaceContainerHigh, 14);
    p.fill({ x: x + 8, y: top + 3, w: width - 16, h: 3 }, alpha(WHITE, 0.14), 1.5);
    p.stroke(cab, alpha(cs.outlineVariant, 0.7), 14, 1);
    const light = { x: x + width / 2 - 2.5, y: top + 12, w: 5, h: 5 };
    p.fill({ x: light.x - 3, y: light.y - 3, w: 11, h: 11 }, alpha(tone, 0.25 * st.lit), 5.5);
    p.fill(light, mix(cs.outlineVariant, tone, st.lit), 2.5);
    const shiver = rhythmShiver(st.phase, st.live, side) + rattle * turns(23 * st.te);
    cone(h, { x: x + width / 2 + shiver, y: top + height * 0.28 }, width * 0.18, 1 + 0.03 * pump + 0.04 * kick, 0.5 * pump, tone, st.lit);
    cone(h, { x: x + width / 2, y: top + height * 0.68 }, width * 0.37, 1 + 0.07 * pump + 0.1 * kick, pump, tone, st.lit);
    // The grille between them.
    for (let k = 0; k < 3; k++) p.fill({ x: x + 14, y: top + height * 0.45 + k * 4, w: width - 28, h: 1.4 }, alpha(cs.outlineVariant, 0.55), 0.7);
  }
}

/** A speaker cone of `radius` at `c`, whose cone is grown by `grow`, with a ring around it that spreads by `pulse`, in `tone` as lit as it says: the rim, the surround, the cone and its dust cap. */
function cone(h: Hall, c: Point, radius: number, grow: number, pulse: number, tone: Color, lit: number): void {
  const { cs, p } = h;
  const disc = (k: number, color: Color) => {
    const reach = radius * k;
    p.fill({ x: c.x - reach, y: c.y - reach, w: 2 * reach, h: 2 * reach }, color, reach);
  };
  if (pulse > 0.04) {
    const reach = radius * (1.04 + 0.2 * pulse);
    p.stroke({ x: c.x - reach, y: c.y - reach, w: 2 * reach, h: 2 * reach }, alpha(tone, 0.45 * pulse), reach, 1.5);
  }
  p.stroke({ x: c.x - radius, y: c.y - radius, w: 2 * radius, h: 2 * radius }, alpha(cs.outline, 0.55), radius, 2);
  disc(0.86, cs.surfaceContainerHighest);
  disc(0.66 * grow, mix(cs.surfaceContainerHighest, cs.onSurfaceVariant, 0.3));
  disc(0.3 * grow, alpha(mix(cs.onSurfaceVariant, tone, lit), 0.7));
}

/** The line of the floor under the lanes, which the lights of the stage reach. */
export function floor(h: Hall): void {
  h.p.fill({ x: 0, y: h.g.foot - 0.5, w: h.size.w, h: 1 }, alpha(h.cs.outlineVariant, 0.6));
}
