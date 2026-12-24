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

// The scene of one frame of the rhythm (mygo/ui/picture/rhythm.go, rhythm_text.go): where the parts of the stage stand, what the frame
// knows (how the piece stands, how long ago it began and ended, how awake the stage is, where the pointer is and what has just been hit),
// the words and the colours that the parts of the stage share. What it draws is in rhythm-backdrop.ts, rhythm-lanes.ts and
// rhythm-air.ts, back to front, and rhythm-draw.ts puts them together.

import { elapsed, NOTE_BURST, NOTE_EVERY, NOTE_FALL, type ActivityFrame, type Note } from "./activity-model";
import type { Painting, ActivityTexts } from "./activity-paint";
import type { Point, Size } from "./camera";
import { alpha, BLACK, mix, shade, type Color, type Palette } from "./color";
import { shorten } from "./dom";
import type { Painter, Rect } from "./paint";
import type { RhythmMemory } from "./rhythm-memory";
import {
  BURST,
  MAX_HITS,
  PADS,
  SPRING,
  WAITING_GROOVE,
  WAVES,
  clampf,
  newRhythmHit,
  rhythmHash,
  rhythmStep,
  rhythmWave,
  unitOf,
  type RhythmHit,
} from "./rhythm-motion";
import type { Parcel } from "./scene";

/** The room of a line of text. */
export const LABEL_ROOM = 18;
/** How long a note of the groove takes to rise and fade: no longer than the fall and the burst of a note together. */
export const NOTE_LIFE = NOTE_FALL + NOTE_BURST;
/** How many of the notes that rise by themselves a frame keeps at the most. */
const MOST_AMBIENT = 24;

/**
 * The kinds of detail of the stage, in the order of rhythm_backdrop.go: a test has the picture leave one out to see that it shows.
 * At least ten kinds, each of which a test leaves out by itself.
 */
export const KINDS = [
  "wash",
  "afterglow",
  "staff",
  "skyline",
  "caps",
  "reflections",
  "truss",
  "beams",
  "pools",
  "curtains",
  "speakers",
  "cards",
  "ladders",
  "pads",
  "lamps",
  "conductor",
  "baton",
  "rest",
  "notes",
  "motes",
  "sparks",
  "footlights",
  "leds",
] as const;
export type Kind = (typeof KINDS)[number];

let leftOut: Kind | null = null;

/** Has the picture leave out the kind of detail `kind` (none for null). Only a test sets it. */
export function leaveOut(kind: Kind | null): void {
  leftOut = kind;
}

/** Whether the picture draws the kind of detail `kind`. */
export const shows = (kind: Kind): boolean => leftOut !== kind;

/** How the piece that the picture shows stands. */
export const STORY = { idle: 0, queued: 1, run: 2, done: 3, fail: 4, cancel: 5 } as const;
export type Story = (typeof STORY)[keyof typeof STORY];

/** How a task of that status stands. */
export function storyOfStatus(status: string): Story {
  switch (status) {
    case "running":
      return STORY.run;
    case "succeeded":
      return STORY.done;
    case "failed":
      return STORY.fail;
    case "cancelled":
      return STORY.cancel;
  }
  return STORY.queued;
}

/**
 * The icon that a story has, of the sprite of the page: what runs is the removal, and the rest says how it ended or that it waits. (The
 * desktop draws the filled ones, as rhythm_lanes.go names them, and so does the sprite.)
 */
export function storyIcon(story: Story): string {
  switch (story) {
    case STORY.done:
      return "#i-check-fill";
    case STORY.fail:
      return "#i-error-fill";
    case STORY.cancel:
      return "#i-close-fill";
    case STORY.run:
      return "#i-delete-fill";
  }
  return "#i-hourglass-empty-fill";
}

/** The words of the page that the rhythm writes beyond those that every picture has: how a removal stands (none where the page gives none). */
export type RhythmTexts = ActivityTexts & {
  status?: { queued?: string; running?: string; done?: string; failed?: string; cancelled?: string };
};

/** The piece that plays and how it stands: the one that runs or ended last, or else the first that waits. */
export function mainOf(f: ActivityFrame): { parcel: Parcel | null; story: Story } {
  if (f.parcel) return { parcel: f.parcel, story: storyOfStatus(f.parcel.status) };
  const first = f.pipeline.queue[0];
  if (first) return { parcel: first, story: STORY.queued };
  return { parcel: null, story: STORY.idle };
}

/**
 * The notes that rise by themselves while a removal runs: a pair every so often since it began, which rise for as long as a note
 * lives; those that were born before it ended go on rising as they fade, and with less motion a few stand where they are. `burst` is
 * how long a note bursts, which the rhythm does not ask for (the hits of a note last as long as the sparks fly).
 */
export function ambientNotes(f: ActivityFrame, burst = NOTE_BURST): Note[] {
  void burst;
  const { story } = mainOf(f);
  let limit = f.now;
  if (story !== STORY.run) {
    if (f.ended === null || story === STORY.queued || story === STORY.idle || f.still) return [];
    limit = f.ended;
  }
  if (f.still) return [1, 2, 3].map((i) => ({ lane: i - 1, born: f.now - (NOTE_FALL * i) / 4 }));
  // A removal that began before the picture was drawn goes by the clock.
  const since = f.since ?? 0;
  const age = f.now - since;
  const notes: Note[] = [];
  for (let k = Math.max(Math.trunc((age - NOTE_LIFE) / NOTE_EVERY), 0); k * NOTE_EVERY <= limit - since && notes.length + 1 < MOST_AMBIENT; k++) {
    const born = since + k * NOTE_EVERY;
    notes.push({ lane: 0, born });
    const second = born + NOTE_EVERY / 3;
    if (second <= limit) notes.push({ lane: 1, born: second });
  }
  return notes;
}

/** Where the parts of the stage stand in a frame. */
export interface Geometry {
  /** The top of the stage under the header, its floor, how tall it is, and the middle of the picture. */
  head: number;
  foot: number;
  high: number;
  cx: number;
  /** How wide each curtain is, and each speaker (none where there is no room for it). */
  curtain: number;
  speaker: number;
  /** The lane of the piece that plays, the size of the short lanes at its sides and the room between them, and how many there are at each side. */
  main: Rect;
  cardW: number;
  cardH: number;
  gap: number;
  sides: number;
  /** How tall the bars of the skyline rise at the most, how far apart they stand and how many there are. */
  maxBar: number;
  pitch: number;
  bars: number;
  /** How many lamps the rig has, and where its truss hangs. */
  lamps: number;
  rigY: number;
}

/** Where the parts of the stage stand in a picture of `size`, whose text is `text` times as large. */
export function stageGeometry(size: Size, text: number): Geometry {
  const top = (LABEL_ROOM + 22) * text;
  const bottom = LABEL_ROOM * text + 10;
  const head = top;
  const foot = size.h - bottom;
  const high = Math.max(foot - head, 1);
  const cx = size.w / 2;
  const curtain = clampf(size.w * 0.045, 12, 54);
  const mainW = clampf(size.w * 0.17, 128, 212);
  const cardW = clampf(size.w * 0.07, 46, 84);
  const gap = clampf(size.w * 0.01, 6, 12);
  const laneTop = head + 24;
  const main: Rect = { x: cx - mainW / 2, y: laneTop, w: mainW, h: Math.max(foot - 3 - laneTop, 40) };
  const cardH = clampf(main.h * 0.46, 70, 118);
  const half = (size.w - mainW) / 2;
  const speaker = size.w >= 1000 ? 88 : 0;
  const sides = Math.min(Math.max(Math.trunc((half - curtain - gap - speaker - 12) / (cardW + gap)), 1), 3);
  const pitch = clampf(size.w / 88, 9, 14);
  return {
    head,
    foot,
    high,
    cx,
    curtain,
    speaker,
    main,
    cardW,
    cardH,
    gap,
    sides,
    maxBar: high * 0.74,
    pitch,
    bars: Math.max(Math.trunc((size.w - 8) / pitch), 8),
    lamps: Math.min(Math.max(Math.round(size.w / 150) | 1, 3), 9),
    rigY: head + 5,
  };
}

/** The box of short lane `j` (the nearest to the main lane is 0) at the side `side` (0 is the left). */
export function cardAt(g: Geometry, side: number, j: number): Rect {
  const step = g.cardW + g.gap;
  const x = side === 1 ? g.main.x + g.main.w + g.gap + j * step : g.main.x - g.gap - g.cardW - j * step;
  return { x, y: g.foot - 3 - g.cardH, w: g.cardW, h: g.cardH };
}

/** Where the parts of the main lane stand: the lamp, the conductor, the ladder of lights and the pads. */
export interface LaneParts {
  lamp: Point;
  lampR: number;
  conductor: Point;
  size: number;
  ladder: Rect;
  pads: Rect[];
  segments: number;
  segH: number;
  segGap: number;
  segHigh: number;
}

/** Where the parts of the main lane stand in a stage of this geometry. */
export function laneParts(g: Geometry): LaneParts {
  const box = g.main;
  const size = clampf(box.h * 0.27, 40, 58);
  const padH = clampf(box.h * 0.14, 22, 30);
  const padW = (box.w - 24 - (PADS - 1) * 6) / PADS;
  const padTop = box.y + box.h - 10 - padH;
  const pads = Array.from({ length: PADS }, (_, i): Rect => ({ x: box.x + 12 + i * (padW + 6), y: padTop, w: padW, h: padH }));
  const top = box.y + 10 + size + 12;
  const ladder: Rect = { x: box.x + 14, y: top, w: box.w - 28, h: Math.max(padTop - 10 - top, 8) };
  const [segGap, segH] = [2, 5];
  const segments = Math.max(Math.trunc((ladder.h + segGap) / (segH + segGap)), 3);
  return {
    lamp: { x: box.x + 16, y: box.y + 16 },
    lampR: 8,
    conductor: { x: box.x + box.w / 2, y: box.y + 10 + size / 2 },
    size,
    ladder,
    pads,
    segments,
    segH,
    segGap,
    segHigh: segments * (segH + segGap) - segGap,
  };
}

/** The pad that stands nearest to `x`. */
export function padNear(l: LaneParts, x: number): number {
  let best = 0;
  let far = Infinity;
  l.pads.forEach((pad, i) => {
    const d = Math.abs(x - (pad.x + pad.w / 2));
    if (d < far) [best, far] = [i, d];
  });
  return best;
}

/** What a frame of the rhythm knows beyond its geometry. */
export interface Stage {
  /** How the piece stands, the parcel that plays (the first that waits where nothing plays or ended) and whether there is one. */
  story: Story;
  main: Parcel | null;
  has: boolean;
  /** How long ago the piece ended and began, in seconds, and how long ago the picture appeared: an hour where it was long ago or the picture shows no motion. */
  te: number;
  ts: number;
  tb: number;
  /** The energy and the phase of the clock; `live` is the energy of the groove, which a piece that failed or was cancelled stops at once; `frozen` is the phase at which the piece ended. */
  energy: number;
  live: number;
  phase: number;
  frozen: number;
  /** How far the stage has gone into each state, on their own springs, and how brightly it burns. */
  run: number;
  done: number;
  fail: number;
  cancel: number;
  lit: number;
  /** Where the pointer is, how much it counts, and where it is across the stage, from -1 to 1. */
  px: number;
  py: number;
  near: number;
  look: number;
  /** The blows that landed lately, and what each pad, light and the conductor answer them. */
  hits: RhythmHit[];
  dip: number[];
  flash: number[];
  beat: number;
  /** The notes that rise by themselves. */
  notes: Note[];
  /** The colour of a stage that has nothing to do. */
  idle: Color;
}

/** Adds to `hits` the hit of a line that vfox said lately, on a pad that its moment picks. */
function landed(hits: RhythmHit[], f: ActivityFrame, note: Note, strength: number): void {
  const since = f.now - note.born;
  if (since < 0 || since >= BURST || hits.length >= MAX_HITS) return;
  const seed = rhythmHash(Math.trunc(note.born) >>> 0, note.lane >>> 0);
  hits.push(newRhythmHit(seed % PADS, since / 1000, strength, seed, true));
}

/** What the frame knows: how the piece stands and how long ago it began and ended, the pointer and the hits. */
export function stageState(s: Painting, g: Geometry, l: LaneParts, m: RhythmMemory): Stage {
  const { f, p } = s;
  const { cs } = p;
  const touched = m.step(f.now, m.hovering, m.holding, f.still);
  const { parcel, story } = mainOf(f);
  const long = 3600;
  const st: Stage = {
    story,
    main: parcel,
    has: parcel !== null,
    te: long,
    ts: long,
    tb: long,
    energy: f.energy,
    live: f.energy,
    phase: f.phase,
    frozen: 0,
    run: 0,
    done: 0,
    fail: 0,
    cancel: 0,
    lit: 0,
    px: 0,
    py: 0,
    near: 0,
    look: 0,
    hits: [],
    dip: new Array<number>(PADS).fill(0),
    flash: new Array<number>(PADS).fill(0),
    beat: 0,
    notes: [],
    idle: mix(cs.surfaceContainerHighest, cs.onSurfaceVariant, 0.45),
  };
  if (!f.still) {
    st.te = elapsed(f.now, f.ended) / 1000;
    st.ts = elapsed(f.now, f.since) / 1000;
    if (m.born !== null) st.tb = (f.now - m.born) / 1000;
    st.frozen = m.frozenPhase(f.ended, f.phase);
  }
  // How far the stage has gone into the state of the piece: the colours and the lights of a state come in on springs of effects.
  switch (story) {
    case STORY.run:
      st.run = unitOf(rhythmStep(SPRING.hit, st.ts));
      break;
    case STORY.done:
      st.done = unitOf(rhythmStep(SPRING.tone, st.te));
      break;
    case STORY.fail:
      st.fail = unitOf(rhythmStep(SPRING.lamp, st.te));
      break;
    case STORY.cancel:
      st.cancel = unitOf(rhythmStep(SPRING.tone, st.te));
      break;
  }
  // The groove is that of the removal that plays, as much of it as the picture is awake; that of one that waits is a share of it, and
  // the groove of a piece that failed or was cancelled stops at once.
  const share = story === STORY.queued || story === STORY.idle ? WAITING_GROOVE : 1;
  st.live = st.energy * m.groove(share, f.now, f.still);
  if (story === STORY.fail || story === STORY.cancel) st.live *= 1 - unitOf(rhythmStep(SPRING.lamp, st.te));
  let burn = 0;
  if (story === STORY.run) burn = st.run;
  else if (story === STORY.done || story === STORY.fail || story === STORY.cancel) burn = 1 - Math.max(st.done, st.fail, st.cancel);
  st.lit = Math.max(burn, 0.7 * st.energy);
  if (m.seen && !f.still) {
    [st.px, st.py, st.near] = [m.px, m.py, st.energy];
    st.look = clampf((st.px - g.cx) / (s.size.w / 2), -1, 1) * st.near;
  }
  if (touched.entered || touched.pressed) {
    const pad = m.seen ? padNear(l, st.px) : Math.trunc(PADS / 2);
    if (touched.entered) m.overPad = pad;
    if (touched.pressed) m.pressPad = pad;
  }
  st.notes = ambientNotes(f);
  if (f.still) return st;
  const hits = st.hits;
  for (const note of f.notes) landed(hits, f, note, 1);
  rhythmWave(hits, f.now, m.born, Math.trunc(PADS / 2), WAVES.entrance, false);
  rhythmWave(hits, f.now, m.overAt, m.overPad, WAVES.hover, false);
  rhythmWave(hits, f.now, m.pressedAt, m.pressPad, WAVES.press, true);
  if (story === STORY.done) rhythmWave(hits, f.now, f.ended, 0, WAVES.success, false);
  if (story === STORY.fail && f.ended !== null) {
    // The beat stutters: three blows on the last pad, each weaker than the one before.
    const ended = f.ended;
    [0.9, 0.6, 0.35].forEach((strength, i) => {
      const since = f.now - (ended + i * 170);
      if (since >= 0 && since < BURST && hits.length < MAX_HITS) hits.push(newRhythmHit(PADS - 1, since / 1000, strength, rhythmHash(0xfa11, i), false));
    });
  }
  for (const hit of hits) {
    st.dip[hit.pad] += hit.dip;
    st.flash[hit.pad] += hit.flash;
    st.beat += hit.beat * 0.6;
  }
  // A press that is held has every pad down, and the conductor crouch.
  for (let i = 0; i < PADS; i++) {
    st.dip[i] = clampf(st.dip[i] + 0.6 * m.down, -0.35, 1.3);
    st.flash[i] = clampf(st.flash[i], 0, 1.5);
  }
  st.beat = clampf(st.beat - 0.12 * m.down, -0.3, 1.3);
  return st;
}

/** Whether the colours of a palette are those of a dark theme: the surface is dark. */
const isDark = (cs: Palette): boolean => 0.299 * cs.surface.r + 0.587 * cs.surface.g + 0.114 * cs.surface.b < 128;

/** A text of a size that fits a room: cut where it does not fit at the smallest size. */
export interface Fitting {
  text: string;
  size: number;
}

/** The scene of one frame of the rhythm: the painting, where the parts of the stage stand and what the frame knows, with the words and colours that the parts of it share. */
export class Hall {
  readonly p: Painter;
  readonly f: ActivityFrame;
  readonly size: Size;
  readonly cs: Palette;
  readonly dark: boolean;
  readonly texts: RhythmTexts;
  readonly g: Geometry;
  readonly lane: LaneParts;
  readonly st: Stage;

  constructor(
    readonly s: Painting,
    m: RhythmMemory,
  ) {
    this.p = s.p;
    this.f = s.f;
    this.size = s.size;
    this.cs = s.p.cs;
    this.dark = isDark(s.p.cs);
    this.texts = s.texts;
    this.g = stageGeometry(s.size, s.f.text);
    this.lane = laneParts(this.g);
    this.st = stageState(s, this.g, this.lane, m);
  }

  /** The time of the frame, in milliseconds. */
  get now(): number {
    return this.f.now;
  }

  /** The colour of the glass of a lane. */
  panelColour(): Color {
    const { cs } = this;
    return mix(cs.surfaceContainerHigh, cs.surfaceContainerHighest, 0.35);
  }

  /** The colour that a story burns in. */
  tone(story: Story): Color {
    const { cs } = this;
    switch (story) {
      case STORY.run:
        return cs.primary;
      case STORY.done:
        return cs.tertiary;
      case STORY.fail:
        return cs.error;
    }
    return mix(cs.onSurfaceVariant, cs.outline, 0.4);
  }

  /** The colour that the main lane burns in: that of the removal that runs, moving to that of its end as it ends. */
  mainTone(): Color {
    const { st, cs } = this;
    const run = cs.primary;
    switch (st.story) {
      case STORY.done:
        return mix(run, cs.tertiary, st.done);
      case STORY.fail:
        return mix(run, cs.error, st.fail);
      case STORY.cancel:
        return mix(run, this.tone(STORY.cancel), st.cancel);
      case STORY.queued:
      case STORY.idle:
        return mix(this.tone(STORY.queued), run, 0.25);
    }
    return run;
  }

  /**
   * The colour of the bar at `u` of the way across the stage: grey while nothing runs, from the primary colour to the tertiary one across
   * the stage while it does and as the picture is touched, tertiary once the piece ended well, red once it failed and grey once it was
   * cancelled.
   */
  barTone(u: number): Color {
    const { st, cs } = this;
    let tone = mix(st.idle, mix(cs.primary, cs.tertiary, 0.15 + 0.7 * u), st.lit);
    tone = mix(tone, mix(cs.tertiary, cs.primary, 0.1 + 0.3 * u), st.done);
    tone = mix(tone, cs.error, st.fail);
    return mix(tone, st.idle, st.cancel);
  }

  /** The colour of the wall behind the stage's lights, deeper than the room around it. */
  deep(): Color {
    const { cs } = this;
    // The surface container lowest of the dark theme, which the palette of the page does not carry.
    return this.dark ? shade(cs.surfaceContainerLow, 0.4) : cs.surfaceContainerHigh;
  }

  /** The glass of a lane: its shadow, its panel, the tint of its light and its rim, lit as `glow` says (0 to 1) in `tone`; a lane that is tinted by its story takes `tint` of `tone` (0 to 1) more. */
  glassLane(box: Rect, radius: number, tone: Color, glow: number, tint: number): void {
    const { p, cs } = this;
    // A shadow that offset shapes make, as the speakers have.
    p.fill({ x: box.x - 1, y: box.y + 4, w: box.w + 2, h: box.h }, alpha(BLACK, 0.08), radius + 1);
    p.fill({ x: box.x, y: box.y + 2, w: box.w, h: box.h }, alpha(BLACK, 0.09), radius);
    p.fill(box, this.panelColour(), radius);
    const wash = tint + 0.14 * glow;
    if (wash > 0.01) p.fill(box, alpha(tone, Math.min(wash, 0.5)), radius);
    if (glow > 0.01) {
      p.stroke({ x: box.x - 4, y: box.y - 4, w: box.w + 8, h: box.h + 8 }, alpha(tone, 0.12 * glow), radius + 4, 4);
      p.stroke({ x: box.x - 2, y: box.y - 2, w: box.w + 4, h: box.h + 4 }, alpha(tone, 0.38 * glow), radius + 2, 3);
    }
    p.fill({ x: box.x + radius * 0.6, y: box.y + 2.5, w: box.w - radius * 1.2, h: 1.6 }, alpha({ r: 255, g: 255, b: 255, a: 1 }, 0.2), 0.8);
    p.stroke(box, alpha(mix(cs.outlineVariant, tone, 0.2 + 0.7 * glow), 0.6 + 0.35 * glow), radius, 1.2);
  }

  /** A line of text centred at (x, y). */
  label(text: string, x: number, y: number, size: number, weight: number, color: Color): void {
    if (!text) return;
    this.p.label(text, x, y, size, weight, color);
  }

  /**
   * Writes `text` at (x, y), aligned by `align` (0 starts there, 0.5 is centred, 1 ends there), between `left` and `right`, cut to fit;
   * `size` is in px before the scale of the text.
   */
  say(text: string, x: number, y: number, size: number, weight: number, color: Color, align: number, left: number, right: number): void {
    if (!text) return;
    const points = size * this.f.text;
    let shown = text;
    let { w, h } = this.p.measure(shown, points, weight);
    while (w > right - left && Array.from(shown).length > 4) {
      shown = shorten(text, Array.from(shown).length - 2);
      ({ w, h } = this.p.measure(shown, points, weight));
    }
    const at = Math.max(Math.min(x - w * align, right - w), left);
    this.p.text(shown, at, y - h / 2, points, weight, color);
  }

  /** A line in the monospaced font, centred at (x, y) and cut to fit the picture. */
  mono(text: string, x: number, y: number, color: Color): void {
    if (!text) return;
    const { p } = this;
    const points = 11 * this.f.text;
    const room = this.size.w - 32;
    let shown = text;
    let { w, h } = p.measure(shown, points, 400, p.res.mono);
    if (w > room) {
      shown = shorten(text, Math.max(Math.trunc((Array.from(text).length * room) / w) - 1, 4));
      ({ w, h } = p.measure(shown, points, 400, p.res.mono));
    }
    p.text(shown, x - w / 2, y - h / 2, points, 400, color, p.res.mono);
  }

  /** `text` that is at most `room` wide: set at `size` where it fits, smaller (down to four fifths of it, in steps of a half) where it nearly does, and cut where it does not. */
  fit(text: string, size: number, weight: number, room: number): Fitting {
    const { w } = this.p.measure(text, size, weight);
    if (w <= room - 4) return { text, size };
    const small = Math.max(Math.trunc(((size * (room - 4)) / w) * 2) / 2, Math.trunc(size * 0.8 * 2) / 2);
    let shown = text;
    for (let runes = Array.from(text).length; runes > 4; runes--) {
      if (this.p.measure(shown, small, weight).w <= room - 4) break;
      shown = shorten(text, runes - 1);
    }
    return { text: shown, size: small };
  }

  /** Where text beside the chip of the removals that wait, which ends at `x`, has to end: before it, or at `x` without a chip. */
  beside(x: number): number {
    const box = this.s.queuedBox(x, 0);
    return box ? x - box.w - 8 : x;
  }

  /** Writes how many removals wait, in a chip that ends at `x`. */
  chip(x: number, y: number): void {
    this.s.queued(x, y);
  }

  /** The icon of a story, centred at (x, y), `size` wide, in `color`. */
  storyGlyph(story: Story, x: number, y: number, size: number, color: Color): void {
    if (size <= 0) return;
    this.p.icon(storyIcon(story), x, y, size, color);
  }
}
