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

// What the wave, the stages and the mark of a task draw (task-draw.ts), on a context that records it, in the colours of the style sheet of the page:
// the shapes that each state has, the numbers of the desktop that the geometry follows, that nothing moves with less motion, that the light is not cut
// off by the canvas, and that a frame at rest or in steady motion makes nothing new.

import { afterEach, describe, expect, it, vi } from "vitest";
import type { Pulse } from "./awake";
import { sheetPalette } from "./canvas-recorder";
import { breath } from "./motion";
import { SPRINGS } from "./spring";
import {
  beadLight,
  beadReach,
  blend,
  breathe,
  Brush,
  Colours,
  darkOf,
  FLASH,
  GLOW,
  markRoom,
  MARK_REST_ROOM,
  MARK_SHADOW_BLUR,
  MARK_SHADOW_DY,
  MarkDraw,
  mixRgb,
  pack,
  RING,
  shapeTable,
  Sprung,
  StagesDraw,
  Ticker,
  WAVE_LIGHT_REACH,
  WAVE_ROOM,
  WaveDraw,
  type Frame,
  type Look,
} from "./task-draw";
import {
  checkDrawn,
  markPop,
  RING_DELAY,
  RING_SPAN,
  ringAt,
  shakeAt,
  STAGE_COUNT,
  STAGE_GAP,
  STAGE_SIZE,
  STAGE_STEP,
  STAGES_HEIGHT,
  STAGES_WIDTH,
  TASK_SHAKE_REACH,
  WAVE_HEIGHT,
} from "./task-motion";
import { asContext, RecordingContext, type Painted } from "./task-recorder";

afterEach(() => vi.unstubAllGlobals());

// ---------------------------------------------------------------------------------------------------------------------
// What the tests draw on

/** A part that is at rest and not awake. */
const REST: Pulse = { energy: 0, phase: 0, age: 0, awake: false, touched: false };
/** A part that is awake at full energy, at the time `phase` of its clock. */
const full = (phase: number): Pulse => ({ energy: 1, phase, age: 1, awake: true, touched: true });

interface Part {
  draw(frame: Frame, look: Look): boolean;
}

/** A canvas with room around the box of a part, the context that records what is drawn on it, and the frame that a part is drawn with. */
function rig(width: number, height: number, room: number, options: { theme?: "light" | "dark"; scale?: number } = {}) {
  const scale = options.scale ?? 1;
  const canvas = { width: Math.round((width + 2 * room) * scale), height: Math.round((height + 2 * room) * scale) };
  const ctx = new RecordingContext(canvas.width, canvas.height);
  const brush = new Brush(asContext(ctx));
  const colours = new Colours(sheetPalette(options.theme ?? "light"));
  const frame: Frame = { brush, colours, width, height, still: false, now: 1000, pulse: REST };
  const self = {
    ctx,
    brush,
    colours,
    frame,
    canvas,
    room,
    /** One frame, `ms` after the last one, with the clock of the part saying `pulse`; whether anything moves. */
    draw(part: Part, look: Look, ms = 16, pulse?: Pulse): boolean {
      frame.now += ms;
      if (pulse) frame.pulse = pulse;
      brush.begin(canvas.width, canvas.height, scale, room, room);
      return part.draw(frame, look);
    },
    /** Frames of 16 ms until nothing moves; how many it took. */
    settle(part: Part, look: Look, pulse?: Pulse, limit = 900): number {
      for (let frames = 1; frames <= limit; frames++) if (!self.draw(part, look, 16, pulse)) return frames;
      throw new Error(`still moving after ${limit} frames`);
    },
    strokes: (rgb: number): Painted[] => ctx.painted.filter((p) => p.op === "stroke" && p.style === brush.style(rgb)),
    fills: (rgb: number): Painted[] => ctx.painted.filter((p) => p.op === "fill" && p.style === brush.style(rgb)),
    lights: (): Painted[] => ctx.painted.filter((p) => p.op === "rect"),
  };
  return self;
}

const running = (progress: number, stage?: string): Look => ({ status: "running", stage, progress });
const look = (status: Look["status"], progress = -1, stage?: string): Look => ({ status, stage, progress });

// ---------------------------------------------------------------------------------------------------------------------
// Colours, springs and the brush

describe("the colours of the parts", () => {
  it("are packed and mixed as the desktop mixes them, each channel rounded", () => {
    expect(pack({ r: 1, g: 2, b: 3, a: 1 })).toBe(0x010203);
    expect(mixRgb(0x000000, 0xffffff, 0.5)).toBe(0x808080);
    expect(mixRgb(0x102030, 0x405060, 0)).toBe(0x102030);
    expect(mixRgb(0x102030, 0x405060, 1)).toBe(0x405060);
    expect(mixRgb(0x102030, 0x405060, -3)).toBe(0x102030);
    expect(mixRgb(0x102030, 0x405060, 9)).toBe(0x405060);
  });

  it("say whether the page is dark from its surface, for the light and the dark of the style sheet", () => {
    expect(darkOf(sheetPalette("light"))).toBe(false);
    expect(darkOf(sheetPalette("dark"))).toBe(true);
    expect(new Colours(sheetPalette("dark")).dark).toBe(true);
  });
});

describe("the springs of a part", () => {
  it("start at their first target, and go on to the next on their spring", () => {
    const ticker = new Ticker();
    const value = new Sprung();
    ticker.begin(0, false);
    expect(ticker.to(value, 3, SPRINGS.defaultSpatial)).toBe(3);
    ticker.begin(16, false);
    expect(ticker.to(value, 3, SPRINGS.defaultSpatial)).toBe(3);
    expect(ticker.moving).toBe(false);
    ticker.begin(32, false);
    const first = ticker.to(value, 5, SPRINGS.defaultSpatial);
    expect(first).toBeGreaterThan(3);
    expect(first).toBeLessThan(5);
    expect(ticker.moving).toBe(true);
    for (let at = 48; ticker.moving || at < 100; at += 16) {
      ticker.begin(at, false);
      ticker.to(value, 5, SPRINGS.defaultSpatial);
      if (at > 5000) throw new Error("never rests");
    }
    expect(value.x).toBe(5);
    expect(value.v).toBe(0);
  });

  it("come to their targets at once with less motion", () => {
    const ticker = new Ticker();
    const value = new Sprung(0, 0, true);
    ticker.begin(0, true);
    expect(ticker.to(value, 7, SPRINGS.fastSpatial)).toBe(7);
    expect(ticker.moving).toBe(false);
  });

  it("step by no more than 50 ms where they were moving, and 16 ms where they were not, however late the frame is", () => {
    const rested = new Ticker();
    rested.begin(0, false);
    rested.begin(5000, false);
    expect(rested.dt).toBeCloseTo(0.016, 12);
    const moving = new Ticker();
    moving.begin(0, false);
    moving.moving = false;
    moving.to(new Sprung(0, 0, true), 1, SPRINGS.fastSpatial);
    expect(moving.moving).toBe(true);
    moving.begin(5000, false);
    expect(moving.dt).toBeCloseTo(0.05, 12);
    moving.begin(5001, false);
    expect(moving.dt).toBeCloseTo(0.001, 12);
    const early = new Ticker();
    early.begin(100, false);
    early.begin(50, false);
    expect(early.dt).toBe(0);
  });

  it("breathe as breath() of the page does, with no object made", () => {
    const into = { scale: 0, turn: 0 };
    for (const [energy, phase] of [[0, 3], [1, 0], [0.5, 1.7], [1, 4.4], [2, 2], [-1, 2], [Number.NaN, 1]]) {
      const want = breath(energy, phase);
      expect(breathe(energy, phase, into)).toBe(into);
      expect(into.scale).toBeCloseTo(want.scale, 12);
      expect(into.turn).toBeCloseTo(want.turn, 12);
    }
  });
});

describe("the brush", () => {
  it("makes the style of a colour once, and the light of a colour and kind once, however far it is and wherever", () => {
    const r = rig(40, 40, 26);
    r.brush.begin(92, 92, 1, 26, 26);
    r.brush.disc(10, 10, 5, 0xff0000, 1);
    r.brush.disc(20, 10, 5, 0xff0000, 1);
    expect(r.brush.made).toBe(1);
    r.brush.glow(RING, 0xff0000, 20, 20, 10, 0.5);
    r.brush.glow(RING, 0xff0000, 21, 22, 14, 0.4);
    r.brush.glow(FLASH, 0xff0000, 21, 22, 14, 0.4);
    r.brush.glow(GLOW, 0xff0000, 21, 22, 14, 0.4);
    expect(r.ctx.gradients).toHaveLength(3);
    expect(r.brush.made).toBe(4);
  });

  it("puts a light where it is by the transform, as large as its radius, and puts the transform back", () => {
    const r = rig(40, 40, 26, { scale: 2 });
    r.brush.begin(184, 184, 2, 26, 26);
    r.brush.glow(GLOW, 0x00ff00, 15, 12, 7, 0.3);
    const [lit] = r.lights();
    expect(RecordingContext.lit(lit)).toEqual({ x: (26 + 15) * 2, y: (26 + 12) * 2, r: 14 });
    expect(lit.alpha).toBe(0.3);
    expect(r.ctx.painted[0].gradient).toBe(r.ctx.gradients[0]);
    r.brush.disc(0, 0, 1, 0xffffff, 1);
    expect(r.ctx.painted[1].circle).toEqual({ x: 52, y: 52, r: 2 });
  });

  it("draws nothing for what is not there: no size, no alpha", () => {
    const r = rig(40, 40, 0);
    r.brush.begin(40, 40, 1, 0, 0);
    r.brush.disc(5, 5, 0, 0xffffff, 1);
    r.brush.disc(5, 5, 3, 0xffffff, 0);
    r.brush.round(1, 1, 0, 5, 1, 0xffffff, 1);
    r.brush.glow(RING, 0xffffff, 5, 5, 0, 1);
    r.brush.line(0, 0, 5, 5, 2, 0xffffff, 0);
    r.brush.shape(shapeTable().outlines[0].numbers, 10, 5, 5, 0, 0, 0xffffff, 1);
    expect(r.ctx.painted).toHaveLength(0);
  });

  it("rounds the corners of a rectangle as far as they fit, and sets a shadow in the pixels of the canvas", () => {
    const r = rig(40, 40, 0, { scale: 2 });
    r.brush.begin(80, 80, 2, 0, 0);
    r.brush.round(2, 2, 10, 4, 99, 0x123456, 0.5);
    expect(r.ctx.painted[0]).toMatchObject({ op: "fill", alpha: 0.5 });
    r.brush.shadowOn(0.236, 1.2, 2.6);
    r.brush.disc(10, 10, 4, 0xffffff, 1);
    expect(r.ctx.painted[1].shadow).toEqual({ color: "rgba(0,0,0,0.24)", blur: 5.2, dy: 2.4 });
    r.brush.shadowOff();
    r.brush.disc(10, 10, 4, 0xffffff, 1);
    expect(r.ctx.painted[2].shadow).toBeNull();
  });
});

describe("the shapes of the stages", () => {
  it("are the four of the library, and their morphs go between each two of them", () => {
    const table = shapeTable();
    expect(table.outlines).toHaveLength(STAGE_COUNT);
    expect(table.fitted).toHaveLength(STAGE_COUNT);
    for (let from = 0; from < STAGE_COUNT; from++) {
      for (let to = 0; to < STAGE_COUNT; to++) {
        const morph = table.morphs[from][to];
        if (from === to) {
          expect(morph).toBeNull();
          continue;
        }
        expect(morph!.start.count).toBe(morph!.end.count);
        expect(morph!.start.count).toBeGreaterThan(8);
        expect(morph!.start.count).toBeLessThanOrEqual(table.widest);
      }
    }
  });

  it("are closed outlines of the unit square, whose fitted ones lie within their circle so that they stay inside their box as they turn", () => {
    const table = shapeTable();
    for (const shape of [...table.outlines, ...table.fitted]) {
      for (let i = 0; i < shape.count; i++) {
        const at = shape.numbers.subarray(i * 8, i * 8 + 8);
        const next = shape.numbers.subarray(((i + 1) % shape.count) * 8, ((i + 1) % shape.count) * 8 + 8);
        expect(Math.hypot(at[6] - next[0], at[7] - next[1])).toBeLessThan(0.01);
        for (const n of at) expect(n).toBeGreaterThan(-0.05), expect(n).toBeLessThan(1.05);
      }
    }
    for (const shape of table.fitted) {
      for (let i = 0; i < shape.count; i++) expect(Math.hypot(shape.numbers[i * 8] - 0.5, shape.numbers[i * 8 + 1] - 0.5)).toBeLessThanOrEqual(0.5 + 2e-3);
    }
  });

  it("blend between the ends of a morph, which are those of the shapes", () => {
    const morph = shapeTable().morphs[0][1]!;
    const into = new Float64Array(morph.start.count * 8);
    blend(morph.start, morph.end, 0, into);
    expect(Array.from(into)).toEqual(Array.from(morph.start.numbers));
    blend(morph.start, morph.end, 1, into);
    expect(Array.from(into)).toEqual(Array.from(morph.end.numbers));
    blend(morph.start, morph.end, 0.5, into);
    expect(into[3]).toBeCloseTo((morph.start.numbers[3] + morph.end.numbers[3]) / 2, 12);
    blend(morph.start, morph.end, 7, into);
    expect(Array.from(into)).toEqual(Array.from(morph.end.numbers));
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The wave

describe("the wave of a task", () => {
  const WIDTH = 360;
  const wave = (theme: "light" | "dark" = "light") => rig(WIDTH, WAVE_HEIGHT, WAVE_ROOM, { theme });

  it("covers the track as far as the progress, in the colours of the track and of the wave, with the line, its shadow and its light", () => {
    const r = wave();
    const part = new WaveDraw();
    r.settle(part, running(0.5));
    const { colours, room } = r;
    const track = r.strokes(colours.secondaryContainer);
    // The track that the wave has yet to cover begins a gap after the head, and ends where the line does: with round ends of the thickness of the line.
    expect(track).toHaveLength(1);
    expect(track[0].width).toBe(4);
    expect(track[0].box.x0).toBeCloseTo(room + 180 + 5 + 2, 6);
    expect(track[0].box.x1).toBeCloseTo(room + WIDTH - 2, 6);
    expect(track[0].box.y0).toBeCloseTo(room + WAVE_HEIGHT / 2, 6);
    // The stop at the end of the line.
    expect(r.fills(colours.primary).some((p) => p.circle && Math.abs(p.circle.x - (room + WIDTH - 2)) < 1e-6 && p.circle.r === 1)).toBe(true);
    // The line itself is the wave of its largest height half way, from the start of the line to its head.
    const line = r.strokes(colours.primary).filter((p) => p.width === 4 && p.points > 8);
    expect(line).toHaveLength(1);
    expect(line[0].path[0]).toBeCloseTo(room + 2, 6);
    expect(line[0].path[line[0].path.length - 2]).toBeCloseTo(room + 178, 6);
    expect(line[0].box.y1 - line[0].box.y0).toBeGreaterThan(6.8);
    expect(line[0].box.y1 - line[0].box.y0).toBeLessThanOrEqual(7.0001);
    // Under it the shadow, which is a little lower and thicker, and over it the light, which is thin.
    const shadow = r.strokes(0).filter((p) => p.width === 5);
    expect(shadow).toHaveLength(1);
    expect(shadow[0].alpha).toBeCloseTo(0.09, 12);
    expect(shadow[0].path[1] - line[0].path[1]).toBeCloseTo(1.5, 6);
    const glint = r.strokes(0xffffff).filter((p) => p.width === 1.1);
    expect(glint).toHaveLength(1);
    expect(glint[0].alpha).toBe(0.34);
    expect(glint[0].path[1] - line[0].path[1]).toBeCloseTo(-0.95, 6);
  });

  it("has a lighter light in the dark", () => {
    const r = wave("dark");
    const part = new WaveDraw();
    r.settle(part, running(0.5));
    expect(r.strokes(0xffffff).find((p) => p.width === 1.1)?.alpha).toBe(0.22);
  });

  it("swells and dies out with the progress: no height where the work begins and where it ends", () => {
    const r = wave();
    const height = (progress: number, status: Look["status"] = "running") => {
      const part = new WaveDraw();
      r.settle(part, { status, progress });
      // The line of a task that failed is in the colour of the failure.
      const line = r.strokes(status === "failed" ? r.colours.error : r.colours.primary).find((p) => p.width === 4 && p.points > 4);
      return line ? line.box.y1 - line.box.y0 : 0;
    };
    expect(height(0.25)).toBeGreaterThan(5);
    expect(height(0.5)).toBeGreaterThan(height(0.25));
    // A task that runs does not flatten below the floor, and one that is done lies as straight as the track that it has covered.
    expect(height(0.999)).toBeGreaterThan(0.5);
    expect(height(1, "succeeded")).toBeLessThan(1e-6);
    // The wave of one that stopped is half as high as it was.
    expect(height(0.5, "failed")).toBeCloseTo(height(0.5) / 2, 0);
  });

  it("is drawn at its head by the springs: it comes from the start to the progress, and settles", () => {
    const r = wave();
    const part = new WaveDraw();
    const heads: number[] = [];
    for (let i = 0; i < 60; i++) {
      r.draw(part, running(0.5));
      heads.push(part.head.x);
    }
    // The first frame steps its springs by nothing, as that of the desktop does: they set off in the second.
    expect(heads[0]).toBe(0);
    expect(heads[1]).toBeGreaterThan(0);
    expect(heads[1]).toBeLessThan(0.2);
    expect(heads[heads.length - 1]).toBe(0.5);
    // The default spatial spring overshoots a little before it settles.
    expect(Math.max(...heads)).toBeGreaterThan(0.5);
    expect(Math.max(...heads)).toBeLessThan(0.56);
  });

  it("runs along its line as fast as the progress says, by the clock of the part", () => {
    const r = wave();
    const part = new WaveDraw();
    r.settle(part, running(0.5));
    const first = r.ctx.painted.find((p) => p.op === "stroke" && p.width === 4 && p.points > 8)!;
    expect(first.path[1] - (r.room + WAVE_HEIGHT / 2)).toBeCloseTo(3.5 * Math.sin((2 * Math.PI * 2) / 36), 6);
    // One second of the clock at 1.5 wavelengths a second: half a wavelength, which turns the wave over.
    r.draw(part, running(0.5), 16, full(1));
    const later = r.ctx.painted.find((p) => p.op === "stroke" && p.width === 4 && p.points > 8)!;
    const height = 3.5 * (1 + 0.25);
    expect(later.path[1] - (r.room + WAVE_HEIGHT / 2)).toBeCloseTo(height * Math.sin((2 * Math.PI * 2) / 36 - Math.PI), 4);
    expect(part.offset).toBeCloseTo(0.5, 12);
  });

  it("is a stretch of wave that sweeps to and fro where the work does not say how far it has come, with track on both its sides", () => {
    const r = wave();
    const part = new WaveDraw();
    r.settle(part, running(-1));
    const tracks = r.strokes(r.colours.secondaryContainer);
    expect(tracks).toHaveLength(2);
    // At the middle of its sweep the stretch is from 0.32 to 0.68 of the width, with a gap on each side.
    expect(tracks[0].box.x1).toBeCloseTo(r.room + 0.32 * WIDTH - 5 - 2, 6);
    expect(tracks[1].box.x0).toBeCloseTo(r.room + 0.68 * WIDTH + 5 + 2, 6);
    const line = r.strokes(r.colours.primary).find((p) => p.width === 4 && p.points > 8)!;
    expect(line.path[0]).toBeCloseTo(r.room + 0.32 * WIDTH + 2, 6);
    // It dies out at its ends: the first points of the line lie on the middle of it.
    expect(Math.abs(line.path[1] - (r.room + WAVE_HEIGHT / 2))).toBeLessThan(0.05);
    // And it moves with the clock of the part.
    r.draw(part, running(-1), 16, full(1.25));
    const moved = r.strokes(r.colours.primary).find((p) => p.width === 4 && p.points > 8)!;
    expect(moved.path[0]).toBeGreaterThan(line.path[0] + 50);
  });

  it("has no track once it has succeeded, and no light at its head", () => {
    const r = wave();
    const part = new WaveDraw();
    r.settle(part, look("succeeded", 1));
    expect(r.strokes(r.colours.secondaryContainer)).toHaveLength(0);
    const line = r.strokes(r.colours.primary).find((p) => p.width === 4 && p.points > 8)!;
    expect(line.path[0]).toBeCloseTo(r.room + 2, 6);
    expect(line.path[line.path.length - 2]).toBeCloseTo(r.room + WIDTH - 2, 6);
    expect(r.lights()).toHaveLength(0);
  });

  it("turns to the colours of the failure as it fails, on a spring", () => {
    const r = wave();
    const part = new WaveDraw();
    r.settle(part, running(0.4));
    r.draw(part, look("failed", 0.4));
    expect(part.bad.x).toBeGreaterThan(0);
    expect(part.bad.x).toBeLessThan(1);
    r.settle(part, look("failed", 0.4));
    expect(r.strokes(r.colours.error).find((p) => p.width === 4 && p.points > 8)).toBeTruthy();
    expect(r.strokes(r.colours.errorContainer)).toHaveLength(1);
    // Its light goes out once it stops: the bead is gone when its spring is.
    expect(part.glow.x).toBe(0);
    expect(r.lights()).toHaveLength(0);
  });

  it("has a bead at its head in a light that is not cut off by the canvas, at the most that it gets", () => {
    const r = wave();
    const part = new WaveDraw();
    // At the end of the line, at full energy, where the light of the bead goes out the farthest.
    r.settle(part, running(1), full(0.4));
    const [glow] = r.lights();
    expect(glow).toBeTruthy();
    const lit = RecordingContext.lit(glow);
    expect(lit.r).toBeCloseTo(5 + beadReach(9.5), 6);
    expect(lit.r).toBeLessThanOrEqual(WAVE_LIGHT_REACH);
    expect(lit.x + lit.r).toBeLessThanOrEqual(r.canvas.width);
    expect(lit.x - lit.r).toBeGreaterThanOrEqual(0);
    expect(lit.y + lit.r).toBeLessThanOrEqual(r.canvas.height);
    expect(lit.y - lit.r).toBeGreaterThanOrEqual(0);
    // Its middle is as bright as the blur of the desktop leaves a disc of the bead, half of it, and the bead lies on it.
    expect(glow.alpha).toBeCloseTo(0.5 * beadLight(5, 9.5), 12);
    expect(r.fills(r.colours.primary).some((p) => p.circle?.r === 5)).toBe(true);
    expect(WAVE_ROOM).toBeGreaterThanOrEqual(WAVE_LIGHT_REACH);
  });

  it("sends motes off the bead only while it is awake, and none with less motion", () => {
    const r = wave();
    const part = new WaveDraw();
    r.settle(part, running(0.5));
    const motes = () => r.ctx.painted.filter((p) => p.op === "fill" && p.circle && p.circle.r >= 1.3 - 1e-9 && p.circle.r <= 2.4 + 1e-9 && p.style === r.brush.style(r.colours.primary));
    expect(motes()).toHaveLength(0);
    r.draw(part, running(0.5), 16, full(2));
    expect(motes()).toHaveLength(4);
    for (const mote of motes()) expect(mote.alpha).toBeGreaterThan(0);
    r.frame.still = true;
    r.draw(part, running(0.5), 16, full(2.1));
    expect(motes()).toHaveLength(0);
  });

  it("is frozen with less motion: no offset, the stretch of wave where it was, whatever the clock says", () => {
    const r = wave();
    r.frame.still = true;
    const part = new WaveDraw();
    r.draw(part, running(0.4), 16, full(0));
    const before = r.ctx.painted.map((p) => p.path);
    for (const phase of [0.3, 1, 7.7]) {
      expect(r.draw(part, running(0.4), 16, full(phase))).toBe(false);
      expect(r.ctx.painted.map((p) => p.path)).toEqual(before);
      expect(part.offset).toBe(0);
    }
    // The springs are at their targets at once, and the sweep of the stretch of wave stands in the middle.
    expect(part.head.x).toBe(0.4);
    const sweep = new WaveDraw();
    r.draw(sweep, running(-1), 16, full(1.25));
    expect(r.strokes(r.colours.primary).find((p) => p.width === 4 && p.points > 8)!.path[0]).toBeCloseTo(r.room + 0.32 * WIDTH + 2, 6);
  });

  it("is drawn in the box of the canvas, whichever the scale of its pixels", () => {
    for (const scale of [1, 1.5, 2]) {
      const r = rig(WIDTH, WAVE_HEIGHT, WAVE_ROOM, { scale });
      const part = new WaveDraw();
      r.settle(part, running(0.5), full(0.2));
      const line = r.strokes(r.colours.primary).find((p) => p.width === 4 && p.points > 8)!;
      expect(line.path[0]).toBeCloseTo((WAVE_ROOM + 2) * scale, 6);
      for (const p of r.ctx.painted) {
        expect(p.box.x0).toBeGreaterThanOrEqual(0);
        expect(p.box.x1).toBeLessThanOrEqual(r.canvas.width);
      }
    }
  });

  it("makes nothing new once it moves in steady state: no style, no gradient, no buffer", () => {
    const r = wave();
    const part = new WaveDraw();
    r.settle(part, running(0.5), full(0));
    for (let i = 0; i < 4; i++) r.draw(part, running(0.5), 16, full(0.1 * i));
    const made = r.brush.made;
    const gradients = r.ctx.gradients.length;
    const buffer = (part as unknown as { ys: Float64Array }).ys;
    for (let i = 0; i < 120; i++) r.draw(part, running(0.5), 16, { ...full(0.5 + i / 30), energy: 1 });
    expect(r.brush.made).toBe(made);
    expect(r.ctx.gradients).toHaveLength(gradients);
    expect((part as unknown as { ys: Float64Array }).ys).toBe(buffer);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The row of the stages

describe("the row of the stages of an installation", () => {
  const stages = (theme: "light" | "dark" = "light") => rig(STAGES_WIDTH, STAGES_HEIGHT, 4, { theme });
  /** The shapes of the row, as the paths that were filled in each colour, in the order of the shapes. */
  const shapes = (r: ReturnType<typeof stages>, rgb: number, alpha?: number): Painted[] =>
    r.fills(rgb).filter((p) => p.curves > 8 && (alpha === undefined || Math.abs(p.alpha - alpha) < 1e-9));

  it("draws a ghost of each shape, and fills each shape as far as the installation has come", () => {
    const r = stages();
    const part = new StagesDraw();
    r.settle(part, running(0.42, "download"));
    const ghosts = shapes(r, r.colours.outlineVariant, 0.5);
    expect(ghosts).toHaveLength(STAGE_COUNT);
    ghosts.forEach((ghost, i) => {
      // The shapes are side by side, a gap apart, and as large as their side.
      const middle = (ghost.box.x0 + ghost.box.x1) / 2;
      expect(middle).toBeCloseTo(r.room + i * (STAGE_SIZE + STAGE_GAP) + STAGE_SIZE / 2, 0);
      expect(ghost.box.x1 - ghost.box.x0).toBeLessThanOrEqual(STAGE_SIZE + 1e-6);
    });
    // The first is full, the second is 42 % full and grew from a third of its size, the others are only ghosts.
    expect(part.fill.map((f) => f.x)).toEqual([1, 0.42, 0, 0].map((x) => expect.closeTo(x, 9)));
    const filled = shapes(r, r.colours.primary, 1);
    expect(filled).toHaveLength(2);
    const sideOf = (p: Painted) => Math.max(p.box.x1 - p.box.x0, p.box.y1 - p.box.y0);
    expect(sideOf(filled[0])).toBeGreaterThan(sideOf(filled[1]));
    expect(sideOf(filled[1])).toBeLessThan((0.3 + 0.7 * 0.42) * STAGE_SIZE * 1.1);
    // Each filled shape lies on a shadow of its own, a little lower, and the first one has the light on its upper edge.
    expect(shapes(r, 0)).toHaveLength(2);
    expect(shapes(r, 0)[0].alpha).toBeCloseTo(0.2, 12);
    // A shape that is more than a third full has the light on its upper edge, the first in full and the second as full as it is.
    const lights = r.ctx.painted.filter((p) => p.style === r.brush.style(0xffffff));
    expect(lights.map((p) => p.alpha)).toEqual([expect.closeTo(0.4, 9), expect.closeTo(0.4 * 0.42, 9)]);
  });

  it("is empty for a task that waits, and all full for one that succeeded", () => {
    const r = stages();
    const waiting = new StagesDraw();
    r.settle(waiting, look("queued"));
    expect(shapes(r, r.colours.primary)).toHaveLength(0);
    expect(shapes(r, r.colours.outlineVariant)).toHaveLength(STAGE_COUNT);
    const done = new StagesDraw();
    r.settle(done, look("succeeded", 1, "done"));
    expect(shapes(r, r.colours.primary, 1)).toHaveLength(STAGE_COUNT);
    expect(done.fill.map((f) => f.x)).toEqual([1, 1, 1, 1]);
  });

  it("fills a row that fills at once in turn, each shape a step after the one before it", () => {
    const r = stages();
    const part = new StagesDraw();
    // The first frame of a row that was made succeeded: the first shape is full, the others wait for their turn.
    expect(r.draw(part, look("succeeded", 1, "done"), 0)).toBe(true);
    expect(part.fill.map((f) => f.x)).toEqual([1, 0, 0, 0]);
    r.draw(part, look("succeeded", 1, "done"), STAGE_STEP - 5);
    expect(part.fill[1].x).toBe(0);
    r.draw(part, look("succeeded", 1, "done"), 10);
    expect(part.fill[1].x).toBeGreaterThan(0);
    expect(part.fill[2].x).toBe(0);
    r.draw(part, look("succeeded", 1, "done"), STAGE_STEP);
    expect(part.fill[2].x).toBeGreaterThan(0);
    expect(part.fill[3].x).toBe(0);
    r.draw(part, look("succeeded", 1, "done"), STAGE_STEP);
    expect(part.fill[3].x).toBeGreaterThan(0);
    // The fills pop: the fast spatial spring overshoots, and then they settle.
    let peak = 0;
    for (let i = 0; i < 80; i++) {
      r.draw(part, look("succeeded", 1, "done"));
      peak = Math.max(peak, part.fill[1].x);
    }
    expect(peak).toBeGreaterThan(1);
    r.settle(part, look("succeeded", 1, "done"));
    expect(part.fill.map((f) => f.x)).toEqual([1, 1, 1, 1]);
  });

  it("shows the shape where an installation failed in the colour of the failure, full", () => {
    const r = stages();
    const part = new StagesDraw();
    r.settle(part, running(0.5, "verify"));
    r.settle(part, look("failed", -1, "verify"));
    const bad = shapes(r, r.colours.error, 1);
    expect(bad).toHaveLength(1);
    // Verify is the third shape, which is the one that was at 0.5 of its fill and is full in the colour of the failure; those before it stay in their own.
    expect((bad[0].box.x0 + bad[0].box.x1) / 2).toBeCloseTo(r.room + 2 * (STAGE_SIZE + STAGE_GAP) + STAGE_SIZE / 2, 0);
    expect(shapes(r, r.colours.primary, 1)).toHaveLength(2);
  });

  it("lets the shape that the installation is at breathe while the row is awake, and no other", () => {
    const r = stages();
    const part = new StagesDraw();
    r.settle(part, running(0.5, "download"));
    // How far the first point of each filled shape is from the middle of its place, which a turn leaves as it is and a swell changes.
    const reachOfShapes = (energy: number) => {
      r.draw(part, running(0.5, "download"), 16, { ...full(1.3), energy, phase: 1.3 });
      return shapes(r, r.colours.primary, 1).map((p, i) => Math.hypot(p.path[0] - (r.room + i * (STAGE_SIZE + STAGE_GAP) + STAGE_SIZE / 2), p.path[1] - (r.room + STAGES_HEIGHT / 2)));
    };
    const asleep = reachOfShapes(0);
    const awake = reachOfShapes(1);
    // The first shape is of a stage that is behind, and does not breathe; the second is of the one that the download is at, which does.
    expect(awake[0]).toBeCloseTo(asleep[0], 9);
    expect(awake[1] / asleep[1]).toBeCloseTo(breathe(1, 1.3 + 0.7, { scale: 0, turn: 0 }).scale, 9);
    expect(awake[1]).toBeGreaterThan(asleep[1]);
  });

  it("is still with less motion: every shape at its fill at once, nothing that breathes or sways", () => {
    const r = stages();
    r.frame.still = true;
    const part = new StagesDraw();
    expect(r.draw(part, look("succeeded", 1, "done"), 0, full(0.7))).toBe(false);
    expect(part.fill.map((f) => f.x)).toEqual([1, 1, 1, 1]);
    const first = r.ctx.painted.map((p) => p.path);
    expect(r.draw(part, look("succeeded", 1, "done"), 16, full(4.2))).toBe(false);
    expect(r.ctx.painted.map((p) => p.path)).toEqual(first);
  });

  it("makes nothing new in steady state", () => {
    const r = stages();
    const part = new StagesDraw();
    r.settle(part, running(0.5, "download"), full(0));
    for (let i = 0; i < 4; i++) r.draw(part, running(0.5, "download"), 16, full(i / 30));
    const made = r.brush.made;
    for (let i = 0; i < 120; i++) r.draw(part, running(0.5, "download"), 16, full(1 + i / 30));
    expect(r.brush.made).toBe(made);
    expect(r.ctx.gradients).toHaveLength(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The mark

describe("the mark of a task", () => {
  const SIZE = 40;
  const mark = (theme: "light" | "dark" = "light") => rig(SIZE, SIZE, markRoom(SIZE), { theme });
  const middle = (r: ReturnType<typeof mark>) => r.room + SIZE / 2;
  /** The disc of the mark: the first disc that is as large as the mark or larger and is no light. */
  const discOf = (r: ReturnType<typeof mark>): Painted => r.ctx.painted.find((p) => p.op === "fill" && p.circle && p.circle.r > 5 && p.alpha === 1)!;

  it("shows a task that waits as an hourglass on a quiet disc, and that is all", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, look("queued"));
    expect(discOf(r).circle).toMatchObject({ x: middle(r), y: middle(r), r: 20 });
    expect(discOf(r).style).toBe(r.brush.style(r.colours.surfaceContainerHighest));
    const glyph = r.strokes(r.colours.onSurfaceVariant);
    expect(glyph).toHaveLength(1);
    expect(glyph[0].width).toBe(1.7);
    expect(glyph[0].points).toBe(6);
    // The disc is flat: no shadow and no light on its edge.
    expect(discOf(r).shadow).toBeNull();
    expect(r.lights()).toHaveLength(0);
    expect(part.happening).toBe(false);
  });

  it("shows a task that runs as the shape of its stage in a ring that fills as the download comes", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, running(0.25, "download"));
    expect(discOf(r).style).toBe(r.brush.style(r.colours.primaryContainer));
    const ring = r.strokes(r.colours.primary).filter((p) => p.width === 2.2);
    expect(ring).toHaveLength(1);
    // A quarter of a circle of the radius less the thickness of the ring, from the top.
    expect(ring[0].box.x1 - (r.room + 20)).toBeCloseTo(17.8, 1);
    expect(ring[0].box.y0).toBeCloseTo(r.room + 20 - 17.8, 1);
    expect(ring[0].box.x0).toBeCloseTo(r.room + 20, 1);
    // The shape of the stage, whose fitted outline is the sunny one's, is in the ring.
    const shape = r.fills(r.colours.primary).filter((p) => p.curves > 8);
    expect(shape).toHaveLength(1);
    expect(shape[0].curves).toBe(shapeTable().fitted[1].count);
    // It is raised a little: a shadow under the disc.
    expect(discOf(r).shadow?.blur).toBeCloseTo(2.6, 6);
  });

  it("shows work that does not say how far it has come as a stretch of the ring that turns", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, running(-1, "resolve"));
    const arc = () => r.strokes(r.colours.primary).filter((p) => p.width === 2.2)[0];
    const before = arc();
    expect(before).toBeTruthy();
    r.draw(part, running(-1, "resolve"), 16, full(2));
    expect(arc().path[0]).not.toBeCloseTo(before.path[0], 3);
    // Its sweep is 0.62 of half a circle, as it is wherever it is.
    expect(part.turn).toBeCloseTo(2.2, 12);
  });

  it("shows a task that succeeded as a disc of the primary colour with its check drawn, and nothing going out of it, as a mark that was made so", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, look("succeeded", 1, "done"));
    expect(discOf(r).style).toBe(r.brush.style(r.colours.primary));
    const check = r.strokes(r.colours.onPrimary);
    expect(check).toHaveLength(1);
    expect(check[0].width).toBe(2.5);
    expect(check[0].points).toBe(3);
    expect(check[0].path[0]).toBeCloseTo(middle(r) - 0.36 * 20, 6);
    expect(check[0].path[4]).toBeCloseTo(middle(r) + 0.38 * 20, 6);
    expect(r.lights()).toHaveLength(0);
    expect(part.happening).toBe(false);
    expect(part.since).toBe(1e6);
  });

  it("shows a task that failed as an exclamation mark on a disc of the colour of the failure", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, look("failed"));
    expect(discOf(r).style).toBe(r.brush.style(r.colours.errorContainer));
    const bang = r.strokes(r.colours.onErrorContainer);
    expect(bang).toHaveLength(1);
    expect(bang[0].points).toBe(2);
    expect(r.fills(r.colours.onErrorContainer).find((p) => p.circle?.r === 1.4)).toBeTruthy();
    expect(r.lights()).toHaveLength(0);
  });

  it("shows a task that was cancelled as a slashed circle on a quiet disc", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, look("cancelled"));
    const glyph = r.strokes(r.colours.onSurfaceVariant);
    expect(glyph).toHaveLength(1);
    expect(glyph[0].width).toBe(1.7);
    expect(discOf(r).style).toBe(r.brush.style(r.colours.surfaceContainerHighest));
  });

  it("pops, draws its check and sends two rings and six motes out of it as its task succeeds, as the numbers of the desktop say", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, running(1, "unpack"));
    // The first frame that sees the task succeed is the moment since which the time is counted.
    r.draw(part, look("succeeded", 1, "done"), 100);
    expect(part.since).toBe(0);
    expect(discOf(r).circle!.r).toBeCloseTo(10, 6);
    for (const at of [0.02, 0.05, 0.2, 0.5]) {
      r.draw(part, look("succeeded", 1, "done"), at * 1000 - part.since * 1000);
      expect(part.since).toBeCloseTo(at, 9);
      const radius = 20 * markPop(at);
      expect(discOf(r).circle!.r).toBeCloseTo(radius, 6);
      // The rings go out of the mark in the order of their delay, as far as the numbers of the desktop say, and as bright as they say.
      const rings = r.lights().map((p) => ({ lit: RecordingContext.lit(p), alpha: p.alpha }));
      const first = ringAt(at, false);
      const second = ringAt(at, true);
      const want = [first, second].filter((ring) => ring.alpha > 0.01);
      expect(rings).toHaveLength(want.length);
      want.forEach((ring, i) => {
        expect(rings[i].lit.r).toBeCloseTo(radius * ring.radius * 1.12, 6);
        expect(rings[i].alpha).toBeCloseTo(ring.alpha * (0.62 - 0.22 * ([first, second].indexOf(ring))), 6);
        expect(rings[i].lit.x).toBeCloseTo(middle(r), 6);
      });
    }
    // The six motes: small discs of the primary and the tertiary colours, going out and dim.
    r.draw(part, look("succeeded", 1, "done"), 0.1 * 1000 - 500 + 500 - part.since * 1000 + 100);
    const motes = r.ctx.painted.filter((p) => p.op === "fill" && p.circle && p.circle.r < 2 && p.alpha < 1);
    expect(motes.length).toBeGreaterThanOrEqual(3);
    expect(motes.map((p) => p.style)).toContain(r.brush.style(r.colours.tertiary));
    expect(motes.map((p) => p.style)).toContain(r.brush.style(r.colours.primary));
  });

  it("draws its check on the default spatial spring, a moment after the disc has come", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, running(1, "unpack"));
    r.draw(part, look("succeeded", 1, "done"), 100);
    const reach = (at: number) => {
      r.draw(part, look("succeeded", 1, "done"), at * 1000 - part.since * 1000);
      const [check] = r.strokes(r.colours.onPrimary);
      if (!check) return 0;
      const [x, y, x2, y2] = check.path.slice(-4);
      return Math.hypot(x2 - x, y2 - y);
    };
    expect(reach(0.05)).toBe(0);
    const early = reach(0.12);
    const later = reach(0.2);
    expect(later).toBeGreaterThan(early);
    expect(checkDrawn(0.2)).toBeGreaterThan(checkDrawn(0.12));
  });

  it("shakes as its task fails, as far as the numbers of the desktop say, and has a red glow that goes dim", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, running(0.3, "download"));
    r.draw(part, look("failed", 0.3, "download"), 100);
    for (const at of [0.025, 0.075, 0.175, 0.3]) {
      r.draw(part, look("failed", 0.3, "download"), at * 1000 - part.since * 1000);
      expect(discOf(r).circle!.x).toBeCloseTo(middle(r) + TASK_SHAKE_REACH * shakeAt(at), 6);
    }
    r.draw(part, look("failed", 0.3, "download"), 0.012 * 1000 - part.since * 1000);
    expect(discOf(r).circle!.x).toBeCloseTo(middle(r) + 5 * 0.675546, 4);
    const [flash] = r.lights();
    expect(flash).toBeTruthy();
    expect(flash.alpha).toBeLessThanOrEqual(0.42);
    // Once a second has gone the shake is over, and the mark is in its place.
    r.draw(part, look("failed", 0.3, "download"), 2000);
    expect(discOf(r).circle!.x).toBe(middle(r));
    expect(r.lights()).toHaveLength(0);
  });

  it("shows the mark in its face that it was made in, at rest: nothing goes out of it, whichever state it is", () => {
    for (const status of ["queued", "running", "succeeded", "failed", "cancelled"] as const) {
      const r = mark();
      const part = new MarkDraw();
      r.draw(part, look(status, 0.5, "verify"));
      expect(r.lights(), status).toHaveLength(0);
      expect(part.happening).toBe(false);
      expect(discOf(r).circle!.r).toBe(20);
      expect(discOf(r).circle!.x).toBe(middle(r));
    }
  });

  it("has its light within the canvas that it has room for: the rings and the motes go out as far as twice its radius", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, running(1, "unpack"));
    r.draw(part, look("succeeded", 1, "done"), 100);
    for (let at = 0; at < RING_SPAN + RING_DELAY; at += 0.016) {
      r.draw(part, look("succeeded", 1, "done"), at === 0 ? 0 : 16);
      for (const p of r.ctx.painted) {
        if (p.op === "rect") {
          const lit = RecordingContext.lit(p);
          expect(lit.x - lit.r).toBeGreaterThanOrEqual(0);
          expect(lit.x + lit.r).toBeLessThanOrEqual(r.canvas.width);
          expect(lit.y - lit.r).toBeGreaterThanOrEqual(0);
          expect(lit.y + lit.r).toBeLessThanOrEqual(r.canvas.height);
        } else if (p.circle && p.alpha > 0.01) {
          expect(p.circle.x - p.circle.r).toBeGreaterThanOrEqual(0);
          expect(p.circle.x + p.circle.r).toBeLessThanOrEqual(r.canvas.width);
          expect(p.circle.y - p.circle.r).toBeGreaterThanOrEqual(0);
          expect(p.circle.y + p.circle.r).toBeLessThanOrEqual(r.canvas.height);
        }
      }
    }
  });

  it("morphs the shape of its stage into that of the next one on the fast spatial spring, and then draws the next", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, running(0.5, "resolve"));
    const curves = () => r.fills(r.colours.primary).find((p) => p.curves > 8)!.curves;
    const table = shapeTable();
    expect(curves()).toBe(table.fitted[0].count);
    r.draw(part, running(0.5, "download"));
    expect(part.from).toBe(0);
    expect(part.stage).toBe(1);
    expect(part.morph.x).toBeGreaterThanOrEqual(0);
    expect(part.morph.x).toBeLessThan(0.5);
    // In between it has the curves of the morph, which are those of both ends.
    expect(curves()).toBe(table.morphs[0][1]!.start.count);
    r.settle(part, running(0.5, "download"));
    expect(curves()).toBe(table.fitted[1].count);
  });

  it("is still with less motion: nothing shakes, nothing goes out of it and nothing turns, whichever state it comes to", () => {
    const r = mark();
    r.frame.still = true;
    const part = new MarkDraw();
    r.draw(part, running(0.5, "verify"), 16, full(0));
    r.draw(part, look("failed"), 16, full(1));
    expect(discOf(r).circle).toMatchObject({ x: middle(r), r: 20 });
    expect(r.lights()).toHaveLength(0);
    r.draw(part, look("succeeded", 1, "done"), 16, full(2));
    expect(discOf(r).circle!.r).toBe(20);
    expect(r.lights()).toHaveLength(0);
    expect(part.turn).toBe(0);
    expect(part.happening).toBe(false);
    // The check is whole the moment that the face is there.
    expect(r.strokes(r.colours.onPrimary)[0]?.points).toBe(3);
  });

  it("makes nothing new at rest or in steady motion", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, running(0.5, "download"), full(0));
    for (let i = 0; i < 4; i++) r.draw(part, running(0.5, "download"), 16, full(i / 30));
    const made = r.brush.made;
    const blended = (part as unknown as { blended: Float64Array }).blended;
    for (let i = 0; i < 120; i++) r.draw(part, running(0.5, "download"), 16, full(1 + i / 30));
    expect(r.brush.made).toBe(made);
    expect(r.ctx.gradients).toHaveLength(0);
    expect((part as unknown as { blended: Float64Array }).blended).toBe(blended);
    // The rings are made once for each colour, and the glow of the failure once.
    const done = new MarkDraw();
    r.settle(done, running(1, "unpack"));
    r.draw(done, look("succeeded", 1, "done"), 100);
    for (let i = 0; i < 60; i++) r.draw(done, look("succeeded", 1, "done"));
    expect(r.ctx.gradients).toHaveLength(1);
    for (let i = 0; i < 60; i++) r.draw(done, look("succeeded", 1, "done"));
    expect(r.ctx.gradients).toHaveLength(1);
  });

  it("never builds a Path2D: the paths are those of the context itself", () => {
    let made = 0;
    vi.stubGlobal(
      "Path2D",
      class {
        constructor() {
          made++;
        }
      },
    );
    const w = rig(360, WAVE_HEIGHT, WAVE_ROOM);
    const s = rig(STAGES_WIDTH, STAGES_HEIGHT, 4);
    const m = rig(40, 40, markRoom(40));
    const wave = new WaveDraw();
    const row = new StagesDraw();
    const mk = new MarkDraw();
    for (let i = 0; i < 90; i++) {
      w.draw(wave, running(0.5), 16, full(i / 30));
      s.draw(row, running(0.5, "unpack"), 16, full(i / 30));
      m.draw(mk, i < 30 ? running(0.5, "download") : i < 60 ? running(0.5, "verify") : look("succeeded", 1, "done"), 16, full(i / 30));
    }
    expect(made).toBe(0);
  });

  it("keeps the glow of the bead and the rings in the colour of the light: each gradient is made of the colour that it lights", () => {
    const r = mark();
    const part = new MarkDraw();
    r.settle(part, running(1, "unpack"));
    r.draw(part, look("succeeded", 1, "done"), 100);
    r.draw(part, look("succeeded", 1, "done"), 200);
    const [ring] = r.ctx.gradients;
    const { primary } = r.colours;
    const rgb = `${(primary >> 16) & 255},${(primary >> 8) & 255},${primary & 255}`;
    expect(ring.stops.map(([offset]) => offset)).toEqual([0, 0.7, 0.9, 1]);
    expect(ring.stops.map(([, colour]) => colour)).toEqual([0, 0, 1, 0].map((alpha) => `rgba(${rgb},${alpha})`));
    expect(ring.args).toEqual([0, 0, 0, 0, 0, 1]);
  });
});

describe("what a mark draws beyond its box", () => {
  const SIZE = 32;
  const LOOKS: [string, Look][] = [
    ["queued", look("queued")],
    ["running", running(0.5, "download")],
    ["running, of unknown length", running(-1, "resolve")],
    ["succeeded", look("succeeded", 1, "done")],
    ["failed", look("failed")],
    ["cancelled", look("cancelled")],
  ];

  it("is its shadow, and no more, while nothing happens to it: awake at full energy and swaying and breathing, or at rest, still or not, in any light, at any density", () => {
    for (const scale of [1, 2, 3]) {
      for (const theme of ["light", "dark"] as const) {
        for (const [name, face] of LOOKS) {
          const r = rig(SIZE, SIZE, MARK_REST_ROOM, { scale, theme });
          const part = new MarkDraw();
          r.settle(part, face, REST);
          expect(r.ctx.overflow(), `${name} at rest, ${theme} at ${scale}`).toBe(0);
          expect(part.happening).toBe(false);
          // Awake: the clock of the part runs a full cycle and a half of the sway and the breath, and the mark takes the touch.
          for (let i = 0; i < 160; i++) {
            r.draw(part, face, 16, full(i / 30));
            expect(r.ctx.overflow(), `${name} awake, ${theme} at ${scale}, frame ${i}`).toBe(0);
          }
          expect(part.happening).toBe(false);
          // With less motion.
          r.frame.still = true;
          r.draw(part, face, 16, REST);
          expect(r.ctx.overflow(), `${name} still, ${theme} at ${scale}`).toBe(0);
        }
      }
    }
  });

  it("is the light of the rings and of the flash, and the pop and the shake of the disc, for as long as `happening` says: the room that is for them holds them", () => {
    for (const scale of [1, 2]) {
      for (const [name, end] of [
        ["succeeded", look("succeeded", 1, "done")],
        ["failed", look("failed")],
        ["cancelled", look("cancelled")],
      ] as [string, Look][]) {
        const r = rig(SIZE, SIZE, markRoom(SIZE), { scale });
        const part = new MarkDraw();
        r.settle(part, running(1, "unpack"), REST);
        r.draw(part, end, 16, full(0));
        let happened = 0;
        for (let i = 0; i < 90; i++) {
          r.draw(part, end, 16, full(i / 30));
          expect(r.ctx.overflow(), `${name} at ${scale}, frame ${i}`).toBe(0);
          if (part.happening) happened++;
        }
        // Less than a second of it, and a mark that rests when it is over has nothing out of its rest room.
        expect(happened * 0.016, name).toBeGreaterThan(RING_SPAN + RING_DELAY - 0.05);
        expect(happened * 0.016, name).toBeLessThan(RING_SPAN + RING_DELAY + 0.05);
        const narrow = rig(SIZE, SIZE, MARK_REST_ROOM, { scale });
        narrow.draw(part, end, 16, REST);
        expect(narrow.ctx.overflow(), `${name} at ${scale}, afterwards`).toBe(0);
      }
    }
  });

  it("goes out of a canvas that has less room than its shadow, and out of the room at rest while its rings go out: what holds it is no more than it needs", () => {
    const small = rig(SIZE, SIZE, 2);
    const part = new MarkDraw();
    small.settle(part, look("succeeded", 1, "done"), REST);
    expect(small.ctx.overflow()).toBeGreaterThan(1);
    const narrow = rig(SIZE, SIZE, MARK_REST_ROOM);
    const ringing = new MarkDraw();
    narrow.settle(ringing, running(1, "unpack"), REST);
    narrow.draw(ringing, look("succeeded", 1, "done"), 16, full(0));
    let most = 0;
    for (let i = 0; i < 40; i++) {
      narrow.draw(ringing, look("succeeded", 1, "done"), 16, full(i / 30));
      most = Math.max(most, narrow.ctx.overflow());
    }
    expect(most).toBeGreaterThan(8);
  });

  it("has the room that the shadow of its disc takes: as far as three deviations of its blur and its offset, and not a pixel more than that rounded up", () => {
    expect([MARK_SHADOW_DY, MARK_SHADOW_BLUR]).toEqual([1.2, 2.6]);
    expect(MARK_REST_ROOM).toBe(Math.ceil(MARK_SHADOW_DY + (3 * MARK_SHADOW_BLUR) / 2));
    expect(MARK_REST_ROOM).toBe(6);
    // A mark of a third of what the rings need.
    expect(MARK_REST_ROOM).toBeLessThan(markRoom(SIZE) / 3);
  });
});

describe("what the parts are made of", () => {
  it("is as large as the desktop says", () => {
    expect(STAGES_WIDTH).toBe(STAGE_COUNT * STAGE_SIZE + (STAGE_COUNT - 1) * STAGE_GAP);
    expect(markRoom(40)).toBe(26);
    expect(WAVE_ROOM).toBeGreaterThanOrEqual(WAVE_LIGHT_REACH);
    // The light of the rings goes out to just over twice the radius of the mark, which its room holds.
    const ring = Math.max(...Array.from({ length: 80 }, (_, i) => ringAt(i * 0.01, false).radius)) * 1.12 * 1.05;
    expect(20 * ring).toBeLessThanOrEqual(20 + markRoom(40));
  });
});
