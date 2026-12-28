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

// The lanes of the rhythm (mygo/ui/picture/rhythm_lanes.go): the lane of glass in the middle of the stage, where the piece plays, with its
// lamp, its ladders of lights, its pads and the conductor above them; and the short lanes at its sides, one for each removal that ended
// and each that waits. A lane is a channel strip of a mixing desk: what each shows is what the application knows of its removal, which
// is the plugin, the version and how it stands.

import type { Point } from "./camera";
import { alpha, avatarColors, mix, shade, WHITE, type Color } from "./color";
import { initial, initialScale } from "./dom";
import type { Rect } from "./paint";
import { cardAt, shows, STORY, storyOfStatus, type Hall, type Story } from "./rhythm-hall";
import {
  SPRING,
  beatBlow,
  rhythmBaton,
  rhythmBump,
  rhythmCap,
  rhythmFlicker,
  rhythmLevel,
  rhythmPad,
  rhythmPose,
  rhythmStep,
  turns,
  unitOf,
} from "./rhythm-motion";
import type { Parcel } from "./scene";
import { SHAPE, shapeOf } from "./shapes";

/** Where the baton rests, in radians from the upright (positive to the right): up and a little out where the piece waits, out and a little down where it ended well or was cancelled, and dropped where it failed. */
export const BATON = { waits: 0.35, done: 1.35, cancel: 1.25, fail: 2.0 } as const;

/** Draws the short lanes, and then the lane that plays. */
export function lanes(h: Hall): void {
  const { g, st, f } = h;
  const pipe = f.pipeline;
  const skipEnded = !pipe.current && pipe.ended.length > 0 ? 1 : 0;
  const skipQueue = !f.parcel && st.story === STORY.queued ? 1 : 0;
  if (shows("cards")) {
    const ended = pipe.ended.slice(skipEnded);
    const queue = pipe.queue.slice(skipQueue);
    for (let j = 0; j < Math.min(ended.length, g.sides); j++) card(h, cardAt(g, 0, j), ended[j], 0, j);
    for (let j = 0; j < Math.min(queue.length, g.sides); j++) card(h, cardAt(g, 1, j), queue[j], 1, j);
  }
  mainLane(h);
}

/** The lamp of a lane at `c`: a disc in the colour of its story that burns as it says (0 to 1), with the icon of the story. */
function lamp(h: Hall, c: Point, radius: number, story: Story, tone: Color, burn: number): void {
  if (!shows("lamps")) return;
  const { cs, p } = h;
  const disc = (r: number, color: Color) => p.fill({ x: c.x - r, y: c.y - r, w: 2 * r, h: 2 * r }, color, r);
  if (burn > 0.05) disc(radius + 4, alpha(tone, 0.2 * burn));
  disc(radius, mix(cs.surfaceContainerHighest, tone, 0.25 + 0.75 * burn));
  h.storyGlyph(story, c.x, c.y, radius * 1.3, mix(cs.onSurfaceVariant, cs.onPrimary, burn));
}

/**
 * A column of lights: `n` segments from the bottom of `box`, as many lit as the level says, in the colours of the stage, with the cap
 * above them that floats, and a dim light where one is off. `flick` dims the lit ones, as a failing light does.
 */
function ladder(h: Hall, box: Rect, n: number, segH: number, gap: number, level: number, capAt: number, flick: number): void {
  const { cs, p } = h;
  const lit = Math.min(Math.max(level, 0), 1) * n;
  const off = mix(h.panelColour(), cs.outlineVariant, 0.35);
  for (let k = 0; k < n; k++) {
    const y = box.y + box.h - (k + 1) * segH - k * gap;
    const q = k / Math.max(n - 1, 1);
    const seg = { x: box.x, y, w: box.w, h: segH };
    if (k < lit - 1 || (k < lit && lit - k >= 0.5)) {
      p.fill(seg, alpha(mix(h.barTone(q), WHITE, 0.12 * q), Math.min(1, 0.55 + 0.45 * flick)), 1.8);
    } else if (k < lit) {
      // The segment that the level is in the middle of is dimmer.
      p.fill(seg, alpha(h.barTone(q), 0.45 * flick), 1.8);
    } else if (shows("caps") && k === Math.trunc(lit + capAt)) {
      p.fill(seg, alpha(mix(h.barTone(q), cs.onSurface, 0.3), 0.75 * Math.min(flick + 0.3, 1)), 1.8);
    } else {
      p.fill(seg, off, 1.8);
    }
  }
}

/**
 * How far up column `col` of the ladders of the main lane stands, from 0 to 1, and how far up its cap floats, as the story says: the
 * groove dances it; a piece that ended well sinks it, one by one, a piece that failed holds it for a moment and then lets it fall to where
 * it sticks, and one that was cancelled holds and relaxes.
 */
export function columnLevel(h: Hall, col: number): { level: number; capAt: number } {
  const { st } = h;
  const seed = 0xa0 + col;
  let level = rhythmLevel(seed, st.phase, st.live);
  let capAt = rhythmCap(seed, st.phase, st.live);
  switch (st.story) {
    case STORY.done:
      level *= 1 - unitOf(rhythmStep(SPRING.sink, st.te - 0.14 - 0.12 * col));
      break;
    case STORY.fail: {
      const held = rhythmLevel(seed, st.frozen, 1);
      level = held + (0.6 + 0.12 * col - held) * rhythmStep(SPRING.sink, st.te - 0.5);
      capAt = 1;
      break;
    }
    case STORY.cancel: {
      const held = rhythmLevel(seed, st.frozen, 1);
      level = held + (0.34 - held) * rhythmStep(SPRING.settle, st.te - 0.45);
      capAt = 1;
      break;
    }
    case STORY.queued:
    case STORY.idle:
      level = 0;
      capAt = 0;
      break;
  }
  return { level, capAt };
}

/** The lane that plays: its glass, its lamp, the two ladders of lights, the pads, and the staff with its rest mark where the piece is silent. */
function mainLane(h: Hall): void {
  const { g, st, lane: l } = h;
  const tone = h.mainTone();
  const flick = st.story === STORY.fail ? rhythmFlicker(st.te, 0x1a9e) : 1;
  let glow = st.run * 0.7 + st.fail * 0.8 * flick + 0.35 * st.lit + 0.3 * st.near * rhythmBump(st.px - g.cx, g.main.w * 0.9);
  if (st.story === STORY.queued) glow = 0.15 + 0.2 * (0.5 + 0.5 * st.energy * turns(st.phase * 0.25));
  h.glassLane(g.main, 18, tone, Math.min(glow, 1.2), 0.03);
  lamp(h, l.lamp, 10, st.story, tone, Math.min(0.35 + 0.65 * Math.max(st.run, st.fail * flick, st.done, 0.5 * st.cancel), 1));
  // The two ladders of lights.
  const colW = (l.ladder.w - 8) / 2;
  if (shows("ladders")) {
    for (let col = 0; col < 2; col++) {
      const { level, capAt } = columnLevel(h, col);
      ladder(h, { x: l.ladder.x + col * (colW + 8), y: l.ladder.y, w: colW, h: l.ladder.h }, l.segments, l.segH, l.segGap, level, capAt, flick);
    }
  }
  rest(h, l.ladder);
  pads(h, tone, flick);
}

/** The staff in `box` with the mark of what the piece is: the half rest of one that ended well, the whole rest of one that waits or is not there, the pause of one that was cancelled. */
function rest(h: Hall, box: Rect): void {
  if (!shows("rest")) return;
  const { st, cs, p } = h;
  let vis = 0;
  switch (st.story) {
    case STORY.done:
      vis = unitOf(rhythmStep(SPRING.afterglow, st.te - 0.75));
      break;
    case STORY.cancel:
      vis = unitOf(rhythmStep(SPRING.afterglow, st.te - 0.5));
      break;
    case STORY.queued:
      vis = 0.7 + 0.3 * st.energy * turns(st.phase * 0.25);
      break;
    case STORY.idle:
      vis = 1;
      break;
  }
  if (vis < 0.01) return;
  const space = Math.min((box.h - 6) / 4, 7);
  const top = box.y + (box.h - 4 * space) / 2;
  const cx = box.x + box.w / 2;
  const line = alpha(cs.onSurfaceVariant, 0.34 * vis);
  for (let k = 0; k < 5; k++) p.fill({ x: box.x + 2, y: top + k * space, w: box.w - 4, h: 1 }, line);
  const mark = alpha(mix(cs.onSurfaceVariant, h.mainTone(), 0.5), 0.9 * vis);
  switch (st.story) {
    case STORY.done:
      // The half rest sits on the middle line.
      p.fill({ x: cx - 9, y: top + 2 * space - 4.6, w: 18, h: 4.6 }, mark, 1.2);
      break;
    case STORY.cancel:
      // The pause: two bars.
      p.fill({ x: cx - 8, y: top + space * 0.4, w: 5.5, h: space * 3.2 }, mark, 2);
      p.fill({ x: cx + 2.5, y: top + space * 0.4, w: 5.5, h: space * 3.2 }, mark, 2);
      break;
    default:
      // The whole rest hangs from the line above the middle one.
      p.fill({ x: cx - 9, y: top + space + 1, w: 18, h: 4.6 }, mark, 1.2);
  }
  if (st.story === STORY.done) {
    // The double bar of the end, in the lane.
    const x = box.x + box.w - 1;
    p.fill({ x: x - 5.5, y: top, w: 1.5, h: 4 * space }, mark);
    p.fill({ x: x - 2.5, y: top, w: 3, h: 4 * space }, mark, 1);
  }
}

/**
 * The four pads at the foot of the main lane: keys that light in a pattern as the groove plays, go down as a hit lands on them or a press
 * holds them, past where they stood as they come back, and shine in the colour of the story.
 */
function pads(h: Hall, tone: Color, flick: number): void {
  if (!shows("pads")) return;
  const { st, lane: l, cs, p } = h;
  l.pads.forEach((pad, i) => {
    const d = st.dip[i];
    const lit = rhythmPad(st.phase, st.live, i) * 0.9 * st.run + 0.55 * st.flash[i];
    const width = pad.w * (1 + 0.05 * d);
    const height = (pad.h - 3) * (1 - 0.1 * d);
    const face = { x: pad.x + (pad.w - width) / 2, y: pad.y + (pad.h - 3 - height) + 3 * Math.min(d, 1), w: width, h: height };
    const side = { x: pad.x, y: pad.y + 3, w: pad.w, h: pad.h - 3 };
    const glow = mix(h.panelColour(), tone, Math.min(lit, 1) * flick);
    let background = mix(cs.surfaceContainerHighest, cs.surfaceContainer, 0.2);
    background = mix(background, tone, Math.min(0.16 * st.lit + 0.84 * Math.min(lit, 1), 1) * flick);
    if (st.story === STORY.done) background = mix(background, cs.tertiaryContainer, 0.6 * st.done * (1 - Math.min(lit, 1)));
    if (lit > 0.05) p.fill({ x: side.x - 3, y: side.y - 3, w: side.w + 6, h: side.h + 6 }, alpha(tone, Math.min(0.3 * lit, 0.4)), 10);
    p.fill(side, shade(glow, 0.3), 9);
    p.fill(face, background, 9);
    p.fill({ x: face.x + 4, y: face.y + 2, w: Math.max(face.w - 8, 1), h: Math.max(face.h * 0.28, 3) }, alpha(WHITE, 0.16 + 0.1 * lit), 5);
  });
}

/** A short lane: a removal that ended (at the left) or waits (at the right), with its lamp, its ladder, its version and its plugin. It comes in rising from the floor, and lights as the pointer is near it. */
function card(h: Hall, rect: Rect, parcel: Parcel, side: number, j: number): void {
  const { st, cs, p, f } = h;
  const story = storyOfStatus(parcel.status);
  const tone = h.tone(story);
  // A card comes in one after another from the middle, and the ones that were already there are where they were.
  const rise = 1 - unitOf(rhythmStep(SPRING.hit, st.tb - 0.08 - 0.06 * j - 0.04 * side));
  const box = { ...rect, y: rect.y + 14 * rise };
  const near = st.near * rhythmBump(st.px - (box.x + box.w / 2), box.w * 1.2);
  let glow = (story === STORY.fail ? 0.2 : 0) + 0.9 * near;
  let tint = 0.1;
  if (story === STORY.done) tint = 0.2;
  else if (story === STORY.fail) tint = 0.22;
  if (story === STORY.queued) glow += 0.12 + 0.12 * (0.5 + 0.5 * st.energy * turns(st.phase * 0.25 + 0.2 * j));
  h.glassLane(box, 14, tone, glow, tint);
  lamp(h, { x: box.x + box.w / 2, y: box.y + 15 }, 8, story, tone, story === STORY.queued ? 0.35 : 0.7);
  // The ladder: a done lane is dark, a failed one is stuck high in the colour of the error, a cancelled one is held low, and one that
  // waits holds its breath in its lowest light.
  const [segH, gap] = [5, 2];
  const area = { x: box.x + 10, y: box.y + 30, w: box.w - 20, h: box.h - 30 - 34 };
  const n = Math.max(Math.trunc((area.h + gap) / (segH + gap)), 3);
  let level = 0;
  switch (story) {
    case STORY.fail:
      level = 0.62;
      break;
    case STORY.cancel:
      level = 0.34;
      break;
    case STORY.queued:
      level = (0.5 + 0.5 * (0.5 + 0.5 * st.energy * turns(st.phase * 0.25 + 0.2 * j))) / n;
      break;
    case STORY.done:
      level = 0.5 / n;
      break;
  }
  if (shows("ladders")) {
    // A card lights its segments in its own colour, not those of the stage.
    const off = mix(h.panelColour(), cs.outlineVariant, 0.35);
    const lit = level * n;
    for (let k = 0; k < n; k++) {
      const seg = { x: area.x, y: area.y + area.h - (k + 1) * segH - k * gap, w: area.w, h: segH };
      p.fill(seg, k < lit ? alpha(mix(story === STORY.done ? cs.tertiary : tone, WHITE, 0.1), 0.9) : off, 1.8);
    }
  }
  // What it is: the version above the plugin.
  const size = 11 * f.text;
  const version = h.fit(parcel.version, size, 700, box.w - 8);
  h.label(version.text, box.x + box.w / 2, box.y + box.h - (24 * f.text) / 1.3, version.size, 700, cs.onSurface);
  const sdk = h.fit(parcel.sdk, size * 0.9, 500, box.w - 8);
  h.label(sdk.text, box.x + box.w / 2, box.y + box.h - (11 * f.text) / 1.3, sdk.size, 500, cs.onSurfaceVariant);
}

/**
 * The conductor above the ladders of the main lane: the shape of the plugin in its colours with its initial, which sways with the beat,
 * leans toward the pointer, swells as a hit lands, bows as the piece ends well, stops in the middle of a beat and slumps as it fails and sets
 * its baton down as it is cancelled; and the baton, which beats with a trail behind it.
 */
export function conduct(h: Hall): void {
  const { st, lane: l, cs, p } = h;
  if (!shows("conductor")) return;
  const size = Math.round(l.size);
  if (size < 28) return;
  let [cubics, background, foreground, letter] = [p.res.outline(SHAPE.cookie9), cs.primaryContainer, cs.onPrimaryContainer, ""];
  let opacity = 0.55;
  const sdk = st.main?.sdk ?? "";
  if (st.has && sdk) {
    cubics = p.res.outline(shapeOf(sdk));
    ({ background, foreground } = avatarColors(cs, sdk));
    letter = initial(sdk);
    opacity = st.story === STORY.queued ? 0.8 : 1;
  }
  let { turn, grow, bob } = rhythmPose(st.phase, st.live, st.look, st.beat);
  let baton = rhythmBaton(st.phase, st.live);
  switch (st.story) {
    case STORY.done:
      // The bow at the last chord, and the baton that comes down.
      grow -= 0.1 * beatBlow.at(st.te);
      baton += (BATON.done - baton) * rhythmStep(SPRING.settle, st.te - 0.2);
      break;
    case STORY.fail: {
      // It stops in the middle of the beat, and then the shape slumps and the baton falls.
      const held = rhythmBaton(st.frozen, 1);
      const fall = rhythmStep(SPRING.settle, st.te - 0.5);
      baton = held + (BATON.fail - held) * fall;
      turn += 0.22 * fall;
      bob += 5 * fall;
      break;
    }
    case STORY.cancel: {
      const held = rhythmBaton(st.frozen, 1);
      baton = held + (BATON.cancel - held) * rhythmStep(SPRING.settle, st.te - 0.45);
      opacity *= 1 - 0.12 * st.cancel;
      break;
    }
    case STORY.queued:
    case STORY.idle:
      baton = BATON.waits;
      break;
  }
  const home = { x: Math.round(l.conductor.x), y: Math.round(l.conductor.y) + bob };
  // A ring around the plugin in the colour of the piece, which swells as the beat lands.
  const ring = size / 2 + 5 + 3 * Math.max(st.beat, 0);
  const tone = h.mainTone();
  p.stroke({ x: home.x - ring, y: home.y - ring, w: 2 * ring, h: 2 * ring }, alpha(tone, 0.15 + 0.4 * Math.max(st.run, st.fail) + 0.25 * Math.max(st.beat, 0)), ring, 2);
  p.shape(cubics, home.x, home.y, size * grow, turn, alpha(background, opacity));
  if (letter) h.label(letter, home.x, home.y, size * (initialScale(sdk) + 0.03), 800, alpha(foreground, opacity));
  batonAt(h, { x: home.x + size * 0.66, y: home.y + size * 0.2 }, size * 0.95, baton, tone);
}

/**
 * The baton held at `hand`, `length` long, at `angle` radians from the upright: a chain of dots, thicker at the hand than at the tip, with
 * the tip that shines and the places that the tip was a moment ago, as the clock beats it.
 */
function batonAt(h: Hall, hand: Point, length: number, angle: number, tone: Color): void {
  if (!shows("baton")) return;
  const { st, cs, p } = h;
  const stick = mix(cs.onSurface, tone, 0.35);
  const [sin, cos] = [Math.sin(angle), Math.cos(angle)];
  if (st.story === STORY.run || st.energy * st.live > 0.05) {
    for (let k = 3; k >= 1; k--) {
      const back = rhythmBaton(st.phase - 0.045 * k, st.live);
      const c = { x: hand.x + length * Math.sin(back), y: hand.y - length * Math.cos(back) };
      p.fill({ x: c.x - 3.5, y: c.y - 3.5, w: 7, h: 7 }, alpha(tone, 0.15 * (4 - k) * st.live), 3.5);
    }
  }
  const steps = Math.max(Math.trunc(length / 1.5), 3);
  for (let k = 0; k <= steps; k++) {
    const d = (length * k) / steps;
    const size = 3.6 - (1.4 * d) / length;
    p.fill({ x: hand.x + d * sin - size / 2, y: hand.y - d * cos - size / 2, w: size, h: size }, alpha(stick, 0.95), size / 2);
  }
  p.fill({ x: hand.x + length * sin - 3.2, y: hand.y - length * cos - 3.2, w: 6.4, h: 6.4 }, mix(tone, WHITE, 0.35), 3.2);
}
