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

// The loom (mygo/ui/picture/loom.go) is the picture of the plugins of vfox, as a warp-weighted loom seen from the front: the plugins are
// woven into a cloth that hangs from a beam, a stripe for each of them. A plugin that is added is woven in (the shuttle runs to and fro
// with its trail of fresh weft, the beater strikes at each turn), one that is removed comes undone (the stripe frays, its fibres fall,
// its places close in a seam), one that is updated is woven over with the new colour (a sweep of it over the old), and all of them at
// once are gone over stripe by stripe (a shimmer that passes from one to the next). What became of a task stays in the cloth: a stripe
// that is whole where it succeeded, snapped where it failed, cut short where it was cancelled.
//
// Under the cloth the warp that is not woven hangs loose, in bundles tied to the weights (the shapes of Material 3), and the beater
// lies across it; the tasks that wait have their places there, hollow, and their spools are in the line under the picture. A lamp
// throws a shaft of light over the cloth, with lint in it, and a sheen passes over it.
//
// It draws only what the application knows of a task: its operation, the plugin that it works on (the name of its stripe, and its
// colour), how it stands (the story of the stripe) and that vfox said a line (a bead on the thread, never the line). Of how far a task
// has come it knows nothing, and the picture does not say: what runs weaves, unravels or sweeps to and fro for as long as it runs, and
// what ends shows what became of it. The older stripes of the cloth are the cloth: of no plugin, with no name.
//
// What moves moves by the clock of the picture (awake.ts), as far as its energy lets it, so that the loom at rest is the loom that was
// drawn; the parts that the pointer, a press or a change of state move have each a spring of their own (loom-state.ts). The cloth is in
// loom-cloth.ts and the parts are in loom-parts.ts; the functions here are the scene: where its parts stand and what the frame is.

import { elapsed } from "./activity-model";
import type { Painting } from "./activity-paint";
import { BLACK, mix, shade, WHITE, type Color } from "./color";
import { cloth } from "./loom-cloth";
import {
  beam,
  beater,
  celebrate,
  footer,
  hollows,
  light,
  looseWarp,
  motes,
  rowColour,
  shaft,
  sheen,
  shuttle,
  washes,
  wave,
  weightRow,
} from "./loom-parts";
import {
  bell,
  CHEER_KICK,
  clearRow,
  DIM_HOLD,
  fallen,
  FALL_DROP,
  FALL_KICK,
  flag,
  GLOW_HOLD,
  GLOW_SPRING,
  L,
  LABEL_ROOM,
  loomStateOf,
  LOOM_MAX_ROWS,
  MAX_GHOSTS,
  MAX_WEIGHTS,
  MIN_LOOSE,
  NAME_COLUMN,
  NARROW_PICTURE,
  newInk,
  OP_ADD,
  OP_REMOVE,
  OP_UPDATE,
  OP_UPDATE_ALL,
  PASS_RATE,
  PULSE_SPRING,
  RECOIL_KICK,
  BEAM_HEIGHT,
  CORD_LENGTH,
  ROW_HEIGHT,
  SECOND,
  sine,
  smooth,
  STRIKE_KICK,
  THREAD_PITCH,
  THROW_KICK,
  weightX,
  WEIGHT_SIZE,
  type LoomState,
  type LoomScene,
} from "./loom-state";
import { SPRINGS } from "./spring";

/** The operation that a parcel names: the others are adds (an installation, which no parcel of this family is, and the operation of one that is not named). */
export function loomOpOf(operation: string): number {
  switch (operation) {
    case "removePlugin":
      return OP_REMOVE;
    case "updatePlugin":
      return OP_UPDATE;
    case "updateAllPlugins":
      return OP_UPDATE_ALL;
  }
  return OP_ADD;
}

/** Draws the loom. */
export function drawLoom(s: Painting): void {
  const { f, p } = s;
  const st = loomStateOf(p.ctx);
  st.begin(f.now, f.still, f.energy <= 0);
  const sc: LoomScene = {
    s,
    st,
    f,
    p,
    cs: p.cs,
    r: { x: 0, y: 0, w: s.size.w, h: s.size.h },
    t: f.text,
    e: f.energy,
    phase: f.phase,
    named: false,
    cols: 0,
    x0: 0,
    xEnd: 0,
    cw: 0,
    beamY: 0,
    hangY: 0,
    fellY: 0,
    floorY: 0,
    tieY: 0,
    beaterY: 0,
    rowsN: 0,
    ghosts: 0,
    rows: st.rows,
    weights: 0,
    lampX: 0,
    shake: 0,
    grow: 0,
    ink: st.ink,
    op: OP_ADD,
    pos: st.pos,
    dir: st.dir,
    presence: 0,
    press: 0,
    gazeX: 0,
    gazeY: 0,
    pressX: 0,
    pressAge: 0,
    beat: 0,
    cheer: 0,
    fly: 0,
    glow: 0,
    dim: 0,
    stamp: 0,
    fall: 0,
    pulse: 0,
  };
  lay(sc);
  paint(sc);
  touch(sc);
  cloth(sc);
  beam(sc);
  looseWarp(sc);
  hollows(sc);
  beater(sc);
  weightRow(sc);
  shuttle(sc);
  shaft(sc);
  sheen(sc);
  wave(sc);
  washes(sc);
  motes(sc);
  light(sc);
  footer(sc);
  celebrate(sc);
  // The springs that have not come to rest ask for the frames of the screen, as those of the picture do, while the clock is awake: a
  // picture at rest, or paused with its window, asks for none.
  if (st.moving && f.awake) st.repaint?.();
}

/** Works out where the parts are, and which stripes the cloth has. */
export function lay(sc: LoomScene): void {
  const { f, r, t } = sc;
  const top = 12;
  const bottom = (LABEL_ROOM + 20) * t;
  let left = 16;
  sc.named = r.w >= NARROW_PICTURE;
  if (sc.named) left += NAME_COLUMN * t;
  sc.cols = Math.max(Math.trunc((r.w - left - 16) / THREAD_PITCH), 16);
  sc.cw = sc.cols * THREAD_PITCH;
  sc.x0 = r.x + left + (r.w - left - 16 - sc.cw) / 2;
  sc.xEnd = sc.x0 + sc.cw;
  sc.beamY = r.y + top;
  sc.hangY = sc.beamY + BEAM_HEIGHT - 3;
  sc.floorY = r.y + r.h - bottom + 6;
  sc.tieY = sc.floorY - WEIGHT_SIZE - CORD_LENGTH;
  // A picture that is too low for the loose warp keeps two stripes at the least, the one that is woven and the one before it, and
  // lets the weights hang over the cloth.
  sc.rowsN = Math.min(Math.max(Math.trunc((sc.tieY - sc.hangY - MIN_LOOSE) / ROW_HEIGHT), 2), LOOM_MAX_ROWS);
  sc.fellY = sc.hangY + sc.rowsN * ROW_HEIGHT;
  sc.beaterY = sc.fellY + 7;
  sc.ghosts = Math.min(f.pipeline.queue.length, MAX_GHOSTS);
  sc.weights = Math.min(Math.max(Math.round(sc.cw / 84), 3), MAX_WEIGHTS);
  // The stripe that is new grows from nothing, on a spring that overshoots.
  const st = sc.st;
  if (f.parcel !== null && (!st.seenTask || f.parcel.task !== st.task)) {
    if (st.seenTask && !f.still) st.put(L.row, 0);
    st.task = f.parcel.task;
    st.seenTask = true;
    st.line = f.parcel.line ?? "";
  }
  collect(sc);
  sc.op = OP_ADD;
  if (f.parcel !== null) sc.op = loomOpOf(f.parcel.operation ?? "");
}

/** Puts the stripes of the cloth in sc.rows: the task that is shown last, the three that ended before it above it, the newest next to it, and the cloth that was woven before above them. */
export function collect(sc: LoomScene): void {
  const f = sc.f;
  const n = sc.rowsN;
  for (const rw of sc.rows) clearRow(rw);
  if (f.parcel !== null) {
    let at = n - 2;
    for (const parcel of f.pipeline.ended) {
      if (parcel.task !== f.parcel.task && at >= 0) {
        sc.rows[at].parcel = parcel;
        sc.rows[at].known = true;
        at--;
      }
    }
    sc.rows[n - 1].parcel = f.parcel;
    sc.rows[n - 1].known = true;
    sc.rows[n - 1].shown = true;
  }
  for (let i = 0; i < n; i++) ready(sc, i);
}

/** Works out what a stripe is, how high it is and the colours of its threads. */
export function ready(sc: LoomScene, i: number): void {
  const cs = sc.cs;
  const rw = sc.rows[i];
  rw.h = 1;
  if (!rw.known) return;
  const parcel = rw.parcel;
  rw.op = loomOpOf(parcel.operation ?? "");
  rw.h = loomHeight(rw.op, parcel.status);
  const accent = rowColour(cs, parcel);
  const ground = cs.surfaceContainerHighest;
  // The stripes of what ended are a little paler than the one that is woven.
  let body = 0.82;
  if (rw.shown) body = 1;
  rw.tone = mix(ground, accent, 0.86 * body);
  rw.light = mix(rw.tone, WHITE, 0.32);
  rw.dark = shade(rw.tone, 0.24);
  rw.pale = mix(ground, accent, 0.36 * body);
}

/**
 * How high the stripe of a task is, as a share of a whole one, by what it does and how it stands: the stripe that is woven is slim, and
 * beaten to its height as it is done; a stripe that was taken out is a seam; one that waits has no body, only its place.
 */
export function loomHeight(op: number, status: string): number {
  switch (status) {
    case "queued":
      return 0;
    case "running":
      if (op === OP_REMOVE || op === OP_UPDATE) return 1;
      return 0.72;
    case "succeeded":
      if (op === OP_REMOVE) return 0.25;
      break;
    case "failed":
    case "cancelled":
      if (op === OP_ADD || op === OP_UPDATE_ALL) return 0.72;
      break;
  }
  return 1;
}

/** Mixes the colours of the frame: once for each theme, since they are those of the roles of its palette. */
export function paint(sc: LoomScene): void {
  const { cs, st } = sc;
  if (st.inked === cs) {
    sc.ink = st.ink;
    return;
  }
  const ink = newInk();
  ink.ground = cs.surfaceContainerLow;
  ink.hollow = mix(ink.ground, cs.onSurface, 0.05);
  ink.wood = mix(cs.surfaceContainerHighest, cs.secondary, 0.64);
  ink.woodLight = shade(ink.wood, -0.24);
  ink.woodDark = shade(ink.wood, 0.3);
  ink.warp = mix(ink.ground, cs.onSurfaceVariant, 0.5);
  ink.warpAlt = mix(ink.ground, cs.onSurfaceVariant, 0.34);
  const g = ink.ground;
  ink.bright = 0.2126 * g.r + 0.7152 * g.g + 0.0722 * g.b > 150;
  ink.lamp = cs.primaryContainer;
  // The cloth that was woven before: five tones, each a little of a role of the theme in the surface that holds the cloth, so that
  // the stripes of no task are soft and no plugin's.
  const base = mix(cs.surfaceContainerHighest, cs.onSurfaceVariant, 0.1);
  ink.stripe = [
    mix(base, cs.secondary, 0.34),
    mix(base, cs.tertiary, 0.3),
    mix(base, cs.onSurfaceVariant, 0.26),
    mix(base, cs.primary, 0.3),
    mix(base, cs.secondary, 0.22),
  ];
  ink.motif = [mix(base, cs.primary, 0.62), mix(base, cs.secondary, 0.62), mix(base, cs.tertiary, 0.62)];
  // The light and the shade that the threads have where the cloth is lit, and where it is not.
  ink.thread = WHITE;
  ink.shadow = BLACK;
  for (let i = 0; i < ink.weightFill.length; i++) {
    let tone: Color;
    switch (i) {
      case 0:
        tone = cs.primary;
        break;
      case 1:
        tone = cs.tertiary;
        break;
      case 2:
        tone = cs.secondary;
        break;
      default:
        tone = cs.primaryFixedDim;
    }
    ink.weightFill[i] = mix(tone, ink.ground, 0.08);
    ink.weightLight[i] = mix(tone, WHITE, 0.45);
    ink.weightShade[i] = shade(tone, 0.28);
  }
  st.ink = ink;
  st.inked = cs;
  sc.ink = ink;
}

/** Moves the springs of the parts that the pointer, a press or a change of state move, and works out what the parts that move by the clock are doing. */
export function touch(sc: LoomScene): void {
  const { f, st } = sc;
  const look = st.look;
  // The pointer and its press are what the events of the element say (watchLoom): the page has no painter that sees them.
  let over = look.over;
  let pressed = look.pressed;
  // Where the pointer is: what the events say, or, where they do not reach the loom, a breeze that passes along the loose warp.
  let targetX = look.x + sc.r.x;
  let targetY = look.y + sc.r.y;
  if (!look.set) {
    targetX = sc.x0 + sc.cw * (0.5 + 0.4 * Math.sin(f.phase * 0.55));
    targetY = (sc.fellY + sc.tieY) / 2;
  }
  const still = f.energy <= 0 || f.still;
  if (still) {
    over = false;
    pressed = false;
  }
  if (over && st.presenceOff) {
    // A pointer that comes over the loom starts where it is, not where it last was.
    st.v[L.gazeX].x = targetX;
    st.v[L.gazeX].v = 0;
    st.v[L.gazeY].x = targetY;
    st.v[L.gazeY].v = 0;
  }
  st.presenceOff = !over;
  sc.presence = st.ease(L.presence, flag(over), SPRINGS.fastEffects);
  sc.gazeX = st.ease(L.gazeX, targetX, SPRINGS.defaultSpatial);
  sc.gazeY = st.ease(L.gazeY, targetY, SPRINGS.defaultSpatial);
  // The first frame of a touch has no energy yet, and is one that a press waits out.
  const down = (pressed || look.pressed) && !still;
  if (down && !st.pressing) {
    look.pressPhase = f.phase;
    look.seen = true;
    if (!look.pressed) {
      look.pressX = sc.gazeX - sc.r.x;
      look.pressY = sc.gazeY - sc.r.y;
    }
    pushed(st, sc);
  }
  st.pressing = down;
  sc.press = st.ease(L.press, flag(down), SPRINGS.fastSpatial);
  sc.pressX = look.pressX + sc.r.x;
  sc.pressAge = 99;
  if (look.seen) sc.pressAge = Math.max(f.phase - look.pressPhase, 0);
  // What the clock moves: the shuttle crosses the cloth to and fro while a task runs, and the beater strikes at each turn of it; it
  // idles while the picture is awake and nothing runs.
  const e = sc.e;
  let beat = 0;
  if (f.running) {
    beat = Math.floor(f.phase * PASS_RATE) & 1;
    sweep(sc);
  } else if (e > 0) {
    beat = 0.3 + 0.25 * sine(f.phase, 0.19, 0.4);
  }
  sc.beat = st.ease(L.beat, beat * e, SPRINGS.fastSpatial);
  sc.fly = st.ease(L.fly, flag(f.running), SPRINGS.fastSpatial);
  const since = elapsed(f.now, f.ended);
  // The row that is new grows to its height on a spring that overshoots, and one that changes (a task that ends) goes to the height
  // of what became of it, so that a success beats the stripe to its width.
  sc.grow = st.ease(L.row, sc.rows[sc.rowsN - 1].h, SPRINGS.fastSpatial);
  // A success throws the weights up and lets them fall back, and lights the cloth for a moment on a spring of its own; a failure
  // drops the beater, darkens the cloth, stamps the error where the stripe broke, and lets one weight go.
  if (f.done && !st.done && since < 500) {
    st.kick(L.cheer, CHEER_KICK);
  }
  if (f.failed && !st.failed && since < 500) {
    st.kick(L.beat, -RECOIL_KICK);
    st.kick(L.weight0 + fallen(sc), FALL_KICK);
  }
  st.done = f.done;
  st.failed = f.failed;
  sc.cheer = st.ease(L.cheer, 0, SPRINGS.defaultSpatial);
  sc.glow = st.ease(L.glow, flag(f.done && !f.still && since / SECOND < GLOW_HOLD), GLOW_SPRING);
  sc.dim = st.ease(L.dim, flag(f.failed && !f.still && since / SECOND < DIM_HOLD), GLOW_SPRING);
  sc.stamp = st.ease(L.stamp, flag(f.failed), SPRINGS.fastSpatial);
  sc.fall = st.ease(L.fall, flag(f.failed) * FALL_DROP, SPRINGS.fastSpatial);
  // A line that vfox says is a bead on the thread, which runs to the shuttle.
  if (f.running && f.parcel !== null && (f.parcel.line ?? "") !== st.line) {
    st.line = f.parcel.line ?? "";
    if (!f.still) st.put(L.pulse, 1);
  }
  sc.pulse = st.ease(L.pulse, 0, PULSE_SPRING);
  // A failure shakes the cloth for a moment: a motion of its own that ends by itself (moves, activity-model.ts, asks for its frames).
  if (f.failed && !f.still) {
    const s = since / SECOND;
    if (s < 0.6) {
      sc.shake = Math.exp(-s * 7) * Math.cos(s * 38) * 3;
    }
  }
}

/**
 * Works out where the shuttle is along the stripe that is woven, from 0 at its start to 1 at its end, and which way it goes: it crosses
 * to and fro by the clock, slowing as it turns.
 */
export function sweep(sc: LoomScene): void {
  const u = sc.phase * PASS_RATE;
  const pass = Math.floor(u);
  let pos = smooth(u - pass);
  sc.dir = 1;
  if ((pass & 1) === 1) {
    pos = 1 - pos;
    sc.dir = -1;
  }
  sc.pos = pos;
  sc.st.pos = sc.pos;
  sc.st.dir = sc.dir;
}

/** A press at the pointer: the weights near it swing away from it, and the beater is struck. */
export function pushed(st: LoomState, sc: LoomScene): void {
  for (let i = 0; i < sc.weights; i++) {
    const wx = weightX(sc, i);
    const d = wx - sc.gazeX;
    st.kick(L.weight0 + i, THROW_KICK * (d < 0 ? -1 : 1) * bell(Math.abs(d), 260));
  }
  st.kick(L.beat, STRIKE_KICK);
}
