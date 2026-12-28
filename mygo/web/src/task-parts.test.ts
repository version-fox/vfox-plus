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

// The parts of a task on the page (task-parts.ts), held to the contract of awake on touch (docs/en/dev/design-system.md#awake-on-touch): a part
// that is touched moves with all its detail, at the rate of its clock, and while a spring moves or the rings go out at the rate of the screen; at
// rest it asks for no frame and sets no timer; a page that is hidden, a part that is out of the window and a person who asks for less motion stop
// it, and what touches a row touches every part of it. The screen is a fake one (frames of 60 Hz that a test runs), and the page has no DOM: the
// elements run on a bare base class that keeps what is set on it.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Awake, ENTRANCE_BURST, WEB_TAIL, type Pulse } from "./awake";
import { sheetPalette } from "./canvas-recorder";
import { drawn, textBetweenTags } from "./fake-page";
import { Screen, Timers } from "./motion-fake";
import { Colours, markRoom, MARK_REST_ROOM, type Look } from "./task-draw";
import { AFTERGLOW, RING_DELAY, RING_SPAN, STAGES_HEIGHT, STAGES_WIDTH, WAVE_HEIGHT } from "./task-motion";
import {
  CanvasSurface,
  isInstall,
  Linger,
  lookOf,
  lookOfTask as elementsLook,
  markPart,
  Part,
  PartLoop,
  RowTouches,
  stagesPart,
  taskMark,
  taskStages,
  taskWave,
  touchesOf,
  TOUCH_ROW,
  wavePart,
  type PartEnv,
  type Surface,
} from "./task-parts";
import { asContext, RecordingContext } from "./task-recorder";

// ---------------------------------------------------------------------------------------------------------------------
// The frames of a part

describe("the frames of a part", () => {
  let screen: Screen;
  beforeEach(() => {
    screen = new Screen();
  });

  interface Painted {
    pulse: Pulse;
    now: number;
    still: boolean;
  }

  /** A loop on the screen, with a clock as the parts have, which paints nothing but says what it was given, and whether anything in it moves. */
  function loopOf(says: () => boolean = () => false) {
    const painted: Painted[] = [];
    const loop = new PartLoop(
      new Awake({ tail: WEB_TAIL, entrance: 0 }),
      (pulse, now, still) => {
        painted.push({ pulse, now, still });
        return says();
      },
      screen.host,
    );
    return { loop, painted };
  }

  it("asks for no frame before it follows the page, and for the first as it does", () => {
    const { loop } = loopOf();
    loop.poke("pointer");
    loop.hold("state", true);
    loop.invalidate();
    expect(screen.requested).toBe(0);
    loop.connect();
    expect(screen.requested).toBe(1);
    expect(loop.connected).toBe(true);
    expect(screen.watching).toBe(1);
  });

  it("paints at the rate of its clock while it is awake, and then rests, with no frame asked for and no timer", () => {
    const { loop, painted } = loopOf();
    loop.connect();
    // A task that runs holds the part awake, and it paints at the rate of its clock for as long as that is.
    loop.hold("state", true);
    screen.run(100);
    const before = painted.length;
    screen.run(1000);
    // A screen of 60 Hz gives a part of 30 frames a second every other frame.
    expect(painted.length - before).toBeGreaterThanOrEqual(29);
    expect(painted.length - before).toBeLessThanOrEqual(31);
    expect(painted.every((frame) => !frame.still)).toBe(true);
    // Its first frame begins its entrance: full energy. Let go of, it rests after the tail that a task has, and not before it.
    expect(painted[0].pulse.awake).toBe(true);
    loop.hold("state", false);
    screen.run(WEB_TAIL - 1000);
    expect(painted[painted.length - 1].pulse.awake).toBe(true);
    screen.run(1000 + ENTRANCE_BURST);
    expect(painted[painted.length - 1].pulse.awake).toBe(false);
    expect(painted[painted.length - 1].pulse.energy).toBe(0);
    expect(screen.waiting).toBe(false);
    expect(loop.scheduled).toBe(false);
    const requested = screen.requested;
    const frames = painted.length;
    screen.run(30_000);
    expect(screen.requested).toBe(requested);
    expect(painted).toHaveLength(frames);
  });

  it("does not paint faster than its clock on a screen that is faster than 60 Hz", () => {
    const { loop, painted } = loopOf();
    loop.connect();
    loop.hold("state", true);
    screen.run(100, 120);
    const before = painted.length;
    screen.run(1000, 120);
    expect(painted.length - before).toBeGreaterThanOrEqual(29);
    expect(painted.length - before).toBeLessThanOrEqual(31);
  });

  it("asks for the frames of the screen while the last of them said that something moves, and for none once it says that nothing does", () => {
    let moving = false;
    const { loop, painted } = loopOf(() => moving);
    loop.connect();
    screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect(screen.waiting).toBe(false);
    // At rest, and then a spring moves: a frame at every frame of the screen, though the clock is asleep.
    moving = true;
    loop.invalidate();
    const before = painted.length;
    screen.run(500);
    expect(painted.length - before).toBeGreaterThanOrEqual(29);
    expect(painted.every((frame, at) => at < before || !frame.pulse.awake)).toBe(true);
    moving = false;
    screen.run(100);
    expect(screen.waiting).toBe(false);
    const rested = painted.length;
    screen.run(5000);
    expect(painted).toHaveLength(rested);
  });

  it("is drawn once where it changes while it rests, and not again", () => {
    const { loop, painted } = loopOf();
    loop.connect();
    screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    const rested = painted.length;
    loop.invalidate();
    expect(screen.waiting).toBe(true);
    screen.run(200);
    expect(painted).toHaveLength(rested + 1);
    expect(screen.waiting).toBe(false);
  });

  it("is woken by a touch, kept awake while it is held, and rests across the tail after it is let go", () => {
    const { loop, painted } = loopOf();
    loop.connect();
    screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect(screen.waiting).toBe(false);
    loop.hold("pointer", true);
    expect(screen.waiting).toBe(true);
    screen.run(60_000);
    expect(screen.waiting).toBe(true);
    expect(painted[painted.length - 1].pulse.energy).toBe(1);
    loop.hold("pointer", false);
    screen.run(WEB_TAIL + 2000);
    expect(screen.waiting).toBe(false);
    expect(painted[painted.length - 1].pulse.energy).toBe(0);
    loop.poke("key");
    expect(screen.waiting).toBe(true);
  });

  it("stops at once while the page is hidden, does not count the time that it was, and goes on when the page is back", () => {
    const { loop, painted } = loopOf();
    loop.connect();
    screen.run(500);
    screen.hidden = true;
    screen.change();
    expect(screen.waiting).toBe(false);
    const stopped = painted.length;
    screen.time += 600_000;
    screen.run(1000);
    expect(painted).toHaveLength(stopped);
    screen.hidden = false;
    screen.change();
    expect(screen.waiting).toBe(true);
    screen.run(100);
    expect(painted.length).toBeGreaterThan(stopped);
    // What was left of its entrance and its tail is left: ten minutes in the dark did not use them.
    expect(painted[painted.length - 1].pulse.awake).toBe(true);
    // A window that lost the focus is the same.
    screen.blurred = true;
    screen.change();
    expect(screen.waiting).toBe(false);
  });

  it("paints a part that is not in the window never, and once again when it is back", () => {
    const { loop, painted } = loopOf();
    loop.connect();
    screen.run(100);
    loop.show(false);
    expect(screen.waiting).toBe(false);
    expect(screen.cancelled).toBeGreaterThan(0);
    const before = painted.length;
    loop.poke("pointer");
    loop.invalidate();
    screen.run(2000);
    expect(painted).toHaveLength(before);
    loop.show(true);
    expect(screen.waiting).toBe(true);
    screen.run(100);
    expect(painted.length).toBeGreaterThan(before);
  });

  it("paints once, still, with less motion, each time that something changes, and never moves", () => {
    screen.reduce = true;
    const { loop, painted } = loopOf(() => true);
    loop.connect();
    screen.run(1000);
    expect(painted.map((frame) => frame.still)).toEqual([true]);
    expect(painted[0].pulse).toMatchObject({ energy: 0, phase: 0, awake: false });
    expect(screen.waiting).toBe(false);
    // A touch does not wake it, and a change draws it once more.
    loop.poke("pointer");
    loop.hold("state", true);
    screen.run(1000);
    expect(painted).toHaveLength(1);
    loop.invalidate();
    screen.run(1000);
    expect(painted).toHaveLength(2);
    expect(screen.waiting).toBe(false);
    // The person asks for motion again: it is drawn as it moves.
    screen.reduce = false;
    screen.change();
    screen.run(100);
    expect(painted[painted.length - 1].still).toBe(false);
    // And for none again: it is still at once, and asks for no frame.
    screen.reduce = true;
    screen.change();
    screen.run(100);
    expect(painted[painted.length - 1].still).toBe(true);
    expect(screen.waiting).toBe(false);
  });

  it("asks for no frame after it is disconnected", () => {
    const { loop } = loopOf();
    loop.connect();
    loop.disconnect();
    expect(screen.waiting).toBe(false);
    expect(screen.watching).toBe(0);
    loop.poke("pointer");
    loop.invalidate();
    expect(screen.waiting).toBe(false);
    // And it can follow the page again.
    loop.connect();
    expect(screen.waiting).toBe(true);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// What touches a row

/** An element that keeps its listeners, and fires them. */
class FakeRow {
  readonly listeners = new Map<string, Set<(event: Event) => void>>();
  addEventListener(type: string, listener: (event: Event) => void): void {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type)!.add(listener);
  }
  removeEventListener(type: string, listener: (event: Event) => void): void {
    this.listeners.get(type)?.delete(listener);
  }
  fire(type: string): void {
    for (const listener of [...(this.listeners.get(type) ?? [])]) listener({ type } as Event);
  }
  get count(): number {
    return [...this.listeners.values()].reduce((sum, set) => sum + set.size, 0);
  }
}

const rowOf = (row: FakeRow): HTMLElement => row as unknown as HTMLElement;

describe("what touches a row", () => {
  const part = () => ({ poke: vi.fn(), hold: vi.fn() });

  it("touches every part of the row together: the pointer holds them, a key, the wheel and the focus that comes into the row touch them for a moment", () => {
    const row = new FakeRow();
    const touches = new RowTouches();
    touches.attach(rowOf(row));
    const [a, b] = [part(), part()];
    touches.add(a);
    touches.add(b);
    row.fire("pointerenter");
    expect(a.hold).toHaveBeenCalledWith("pointer", true);
    expect(b.hold).toHaveBeenCalledWith("pointer", true);
    row.fire("pointermove");
    expect(b.poke).toHaveBeenCalledWith("pointer");
    row.fire("pointerleave");
    expect(a.hold).toHaveBeenLastCalledWith("pointer", false);
    row.fire("keydown");
    expect(a.poke).toHaveBeenLastCalledWith("key");
    row.fire("wheel");
    expect(a.poke).toHaveBeenLastCalledWith("scroll");
    // The focus does not rise from the button of the row to the row, which `focusin` does.
    a.poke.mockClear();
    row.fire("focusin");
    expect(a.poke).toHaveBeenCalledExactlyOnceWith("key");
    expect(touches.size).toBe(2);
  });

  it("stops touching a part that is taken away, and the handlers of a row that are taken away", () => {
    const row = new FakeRow();
    const touches = new RowTouches();
    const stop = touches.attach(rowOf(row));
    const [a, b] = [part(), part()];
    const takeAway = touches.add(a);
    touches.add(b);
    takeAway();
    row.fire("pointerenter");
    expect(a.hold).not.toHaveBeenCalled();
    expect(b.hold).toHaveBeenCalledOnce();
    stop();
    expect(row.count).toBe(0);
  });

  it("keeps one set of touches for a row, whose handlers it attaches the first time that it is asked and never again", () => {
    const row = new FakeRow();
    const first = touchesOf(rowOf(row));
    const handlers = row.count;
    expect(handlers).toBeGreaterThan(0);
    expect(touchesOf(rowOf(row))).toBe(first);
    expect(row.count).toBe(handlers);
    const other = new FakeRow();
    expect(touchesOf(rowOf(other))).not.toBe(first);
    expect(TOUCH_ROW).toBe("[data-touch]");
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// A part, whole

/** The canvas of a part: the pixels that it was given, and what was drawn on it. */
class FakeSurface implements Surface {
  width = 0;
  height = 0;
  /** The box, the room and the density of each frame: how many frames were painted. */
  readonly fits: number[][] = [];
  constructor(readonly ctx: RecordingContext) {}
  context(): CanvasRenderingContext2D {
    return asContext(this.ctx);
  }
  fit(width: number, height: number, room: number, density: number): void {
    this.fits.push([width, height, room, density]);
    this.width = this.ctx.width = Math.round((width + 2 * room) * density);
    this.height = this.ctx.height = Math.round((height + 2 * room) * density);
  }
  /** How many times the pixels were given back. */
  released = 0;
  release(): void {
    this.released++;
    this.width = this.ctx.width = 0;
    this.height = this.ctx.height = 0;
  }
}

function rig(make: (surface: Surface, env: PartEnv) => Part, density = 1) {
  const screen = new Screen();
  const surface = new FakeSurface(new RecordingContext(4000, 4000));
  const colours = new Colours(sheetPalette("light"));
  const part = make(surface, { host: screen.host, colours: () => colours, density: () => density });
  return { screen, surface, part, colours, frames: () => surface.fits.length };
}

describe("a part, whole", () => {
  it("draws what the task looks like in a canvas with room for the light around the box, at the density of the screen", () => {
    const r = rig(markPart, 2);
    r.part.resize(32, 32);
    r.part.set({ status: "succeeded", progress: -1 });
    r.part.start();
    r.screen.run(100);
    // A mark that was made in its state has no light going out of it: its canvas has the room for its shadow, which is all that it has beyond its box. At a density
    // of 2 the canvas has 2 pixels for each of the page.
    expect(r.surface.fits[0]).toEqual([32, 32, MARK_REST_ROOM, 2]);
    expect(r.surface.width).toBe((32 + 2 * MARK_REST_ROOM) * 2);
    expect(r.surface.ctx.painted.length).toBeGreaterThan(0);
    expect(r.part.look).toEqual({ status: "succeeded", progress: -1 });
  });

  it("gives the wave and the stages the room that they have for their light", () => {
    const wave = rig(wavePart);
    wave.part.resize(300, WAVE_HEIGHT);
    wave.part.start();
    wave.screen.run(100);
    expect(wave.surface.fits[0]).toEqual([300, WAVE_HEIGHT, 24, 1]);
    const stages = rig(stagesPart);
    stages.part.resize(STAGES_WIDTH, STAGES_HEIGHT);
    stages.part.start();
    stages.screen.run(100);
    expect(stages.surface.fits[0]).toEqual([STAGES_WIDTH, STAGES_HEIGHT, 4, 1]);
  });

  it("draws nothing for a box that has no size, and asks for no frame beyond the tail that its touch gives it", () => {
    const r = rig(markPart);
    r.part.start();
    r.screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect(r.frames()).toBe(0);
    expect(r.screen.waiting).toBe(false);
    r.part.resize(32, 32);
    r.screen.run(100);
    expect(r.frames()).toBe(1);
  });

  it("is touched by a change of state, held awake by a task that runs, and at rest otherwise", () => {
    const r = rig(markPart);
    r.part.resize(32, 32);
    r.part.set({ status: "queued", progress: -1 });
    r.part.start();
    r.screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect(r.screen.waiting).toBe(false);
    // A task that begins to run holds the part awake for as long as it runs.
    r.part.set({ status: "running", stage: "download", progress: 0.2 });
    expect(r.screen.waiting).toBe(true);
    r.screen.run(60_000);
    expect(r.screen.waiting).toBe(true);
    // And as it ends, its mark rings, and then rests across the tail.
    r.part.set({ status: "succeeded", progress: 1 });
    r.screen.run(WEB_TAIL + 3000);
    expect(r.screen.waiting).toBe(false);
    // The same look is no change: nothing is drawn, and nothing woken.
    const frames = r.frames();
    r.part.set({ status: "succeeded", progress: 1 });
    expect(r.screen.waiting).toBe(false);
    r.screen.run(1000);
    expect(r.frames()).toBe(frames);
  });

  it("is drawn once, and does not wake, where its progress changes but nothing of what it touches by does", () => {
    const r = rig(wavePart);
    r.part.resize(300, WAVE_HEIGHT);
    r.part.set({ status: "queued", progress: 0.2 });
    r.part.start();
    r.screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect(r.screen.waiting).toBe(false);
    r.part.set({ status: "queued", progress: 0.3 });
    // It is drawn again, and the spring of its head, which moves a moment, asks for the frames that it needs; the clock stays asleep.
    expect(r.screen.waiting).toBe(true);
    const frames = r.frames();
    r.screen.run(2000);
    expect(r.frames()).toBeGreaterThan(frames);
    expect(r.frames() - frames).toBeLessThan(60);
    expect(r.screen.waiting).toBe(false);
  });

  it("wakes the stages where the installation reaches a stage, and the wave only where the task changes its state", () => {
    const stages = rig(stagesPart);
    stages.part.resize(STAGES_WIDTH, STAGES_HEIGHT);
    stages.part.set({ status: "running", stage: "download", progress: 0.1 });
    stages.part.start();
    stages.part.loop.hold("state", false);
    stages.screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect(stages.screen.waiting).toBe(false);
    stages.part.set({ status: "running", stage: "verify", progress: 1 });
    expect(stages.part.loop.clock.awake(stages.screen.time)).toBe(true);
    expect(stages.part.loop.clock.held("state")).toBe(true);
  });

  it("sends the rings of a task that succeeded out at the rate of the screen, and the clock at its own after them", () => {
    const r = rig(markPart);
    r.part.resize(32, 32);
    r.part.set({ status: "running", progress: -1 });
    r.part.start();
    r.screen.run(3000);
    r.part.set({ status: "succeeded", progress: 1 });
    // The first frame that sees the change starts the time of the rings.
    r.screen.run(100);
    const before = r.frames();
    r.screen.run(700);
    // The rings go out for 0.89 s: every frame of the screen of those 700 ms, where the clock alone would draw 21.
    expect(r.frames() - before).toBeGreaterThanOrEqual(40);
    r.screen.run(500);
    const after = r.frames();
    r.screen.run(1000);
    expect(r.frames() - after).toBeLessThanOrEqual(31);
  });

  it("is drawn once, still, with less motion, and its task that ends does not ring", () => {
    const r = rig(markPart);
    r.screen.reduce = true;
    r.part.resize(32, 32);
    r.part.set({ status: "running", progress: 0.4 });
    r.part.start();
    r.screen.run(1000);
    expect(r.frames()).toBe(1);
    r.part.set({ status: "succeeded", progress: 1 });
    r.screen.run(1000);
    expect(r.frames()).toBe(2);
    expect(r.screen.waiting).toBe(false);
  });

  it("stops asking for frames as it is stopped, and goes on as it is started", () => {
    const r = rig(wavePart);
    r.part.resize(100, WAVE_HEIGHT);
    r.part.start();
    r.screen.run(100);
    r.part.stop();
    expect(r.screen.waiting).toBe(false);
    expect(r.screen.watching).toBe(0);
    r.part.set({ status: "running", progress: 0.5 });
    expect(r.screen.waiting).toBe(false);
    r.part.start();
    expect(r.screen.waiting).toBe(true);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The pixels of a part

describe("the pixels of a part", () => {
  /** What a canvas holds in a browser: the pixels that its size says, once something has asked for a context on it. */
  class HeldCanvas extends FakeCanvas {
    touched = false;
    override getContext(kind: string): CanvasRenderingContext2D | null {
      this.touched = true;
      return super.getContext(kind);
    }
    get held(): number {
      return this.touched ? this.width * this.height * 4 : 0;
    }
  }

  it("are given back where the part leaves the window, which asks for no frame, and taken again, for the composition that it drew before, where it is back", () => {
    const r = rig(markPart, 2);
    r.part.resize(32, 32);
    r.part.set({ status: "succeeded", progress: 1 });
    r.part.start();
    // The rings, the burst and the tail are over: it rests.
    r.screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect(r.screen.waiting).toBe(false);
    expect(r.surface.width).toBe((32 + 2 * MARK_REST_ROOM) * 2);
    const atRest = JSON.stringify(r.surface.ctx.painted);
    expect(JSON.parse(atRest).length).toBeGreaterThan(3);
    const frames = r.frames();
    const requested = r.screen.requested;

    r.part.show(false);
    expect([r.surface.width, r.surface.height]).toEqual([0, 0]);
    expect(r.surface.released).toBe(1);
    r.screen.run(60_000);
    expect(r.screen.requested).toBe(requested);
    expect(r.screen.waiting).toBe(false);
    expect(r.frames()).toBe(frames);

    // Back in the window: one frame, which fits the canvas again and draws what it drew.
    r.part.show(true);
    expect(r.screen.waiting).toBe(true);
    r.screen.run(100);
    expect(r.frames()).toBe(frames + 1);
    expect(r.surface.fits[r.surface.fits.length - 1]).toEqual([32, 32, MARK_REST_ROOM, 2]);
    expect([r.surface.width, r.surface.height]).toEqual([88, 88]);
    expect(JSON.stringify(r.surface.ctx.painted)).toBe(atRest);
    // And it rests again at once: the clock was not woken.
    expect(r.screen.waiting).toBe(false);
  });

  it("are held by none of the parts that are not in the window from the first, and a part that is shown draws and holds its own", () => {
    const r = rig(wavePart);
    r.part.resize(300, WAVE_HEIGHT);
    r.part.show(false);
    r.part.start();
    r.screen.run(ENTRANCE_BURST + WEB_TAIL);
    expect(r.frames()).toBe(0);
    expect(r.surface.width).toBe(0);
    expect(r.screen.requested).toBe(0);
    r.part.show(true);
    r.screen.run(100);
    expect(r.frames()).toBeGreaterThan(0);
    expect(r.surface.width).toBe(300 + 48);
  });

  it("are given back by a part that runs, which holds its clock awake, as it leaves the window, and it draws again where it is back, from what the task is by then", () => {
    const r = rig(wavePart);
    r.part.resize(300, WAVE_HEIGHT);
    r.part.set({ status: "running", progress: 0.3 });
    r.part.start();
    r.screen.run(2000);
    expect(r.screen.waiting).toBe(true);
    r.part.show(false);
    expect(r.surface.width).toBe(0);
    expect(r.screen.waiting).toBe(false);
    r.screen.run(10_000);
    const frames = r.frames();
    // The task goes on while the part is out: what it draws when it is back is what the task is then.
    r.part.set({ status: "running", progress: 0.8 });
    expect(r.screen.waiting).toBe(false);
    expect(r.surface.width).toBe(0);
    r.part.show(true);
    r.screen.run(100);
    expect(r.frames()).toBeGreaterThan(frames);
    expect(r.surface.width).toBe(348);
    expect(r.part.look.progress).toBe(0.8);
    expect(r.screen.waiting).toBe(true);
  });

  it("are given back when the part is stopped, as the element leaves the page", () => {
    const r = rig(markPart);
    r.part.resize(32, 32);
    r.part.start();
    r.screen.run(100);
    expect(r.surface.width).toBeGreaterThan(0);
    r.part.stop();
    expect(r.surface.width).toBe(0);
    expect(r.screen.waiting).toBe(false);
  });

  it("are the surface's own to give back: the canvas has no pixels and keeps its place and size on the page, until it is fitted again", () => {
    const canvas = new HeldCanvas();
    const surface = new CanvasSurface(canvas as unknown as HTMLCanvasElement);
    // A canvas that nothing was drawn on holds nothing, and is left as it is.
    surface.release();
    expect([canvas.width, canvas.height, canvas.touched]).toEqual([300, 150, false]);
    surface.fit(32, 32, 21, 2);
    surface.context();
    expect([canvas.width, canvas.height]).toEqual([148, 148]);
    expect(canvas.held).toBe(148 * 148 * 4);
    expect([canvas.style.left, canvas.style.top, canvas.style.width, canvas.style.height]).toEqual(["-21px", "-21px", "74px", "74px"]);
    surface.release();
    expect([canvas.width, canvas.height, canvas.held]).toEqual([0, 0, 0]);
    expect([surface.width, surface.height]).toEqual([0, 0]);
    expect([canvas.style.left, canvas.style.width, canvas.style.height]).toEqual(["-21px", "74px", "74px"]);
    // The context is the one that it was, and it is fitted again as the next frame asks.
    const context = surface.context();
    surface.fit(32, 32, 21, 2);
    expect([canvas.width, canvas.height]).toEqual([148, 148]);
    expect(surface.context()).toBe(context);
    // Released twice, it is released.
    surface.release();
    surface.release();
    expect(canvas.held).toBe(0);
  });

  it("are held by the rows in and near the window, and by no others, in a list of a hundred tasks that the window is moved down", () => {
    const screen = new Screen();
    const colours = new Colours(sheetPalette("light"));
    const env: PartEnv = { host: screen.host, colours: () => colours, density: () => 2 };
    const NEAR = 12;
    // The marks of a hundred tasks that ended. The old way is the same with a surface that does not give its pixels back.
    const list = (keeps: boolean) =>
      Array.from({ length: 100 }, () => {
        const canvas = new HeldCanvas();
        const surface = new CanvasSurface(canvas as unknown as HTMLCanvasElement);
        if (keeps) surface.release = () => {};
        const part = markPart(surface, env);
        part.resize(32, 32);
        part.set({ status: "succeeded", progress: 1 });
        part.show(false);
        part.start();
        return { canvas, part };
      });
    const held = (rows: { canvas: HeldCanvas }[]) => rows.reduce((sum, row) => sum + row.canvas.held, 0);
    const holders = (rows: { canvas: HeldCanvas }[]) => rows.filter((row) => row.canvas.held > 0).length;
    const mark = (32 + 2 * MARK_REST_ROOM) * 2;
    const scrolled = (rows: ReturnType<typeof list>) => {
      let most = 0;
      for (let from = 0; from <= 100 - NEAR; from += 4) {
        rows.forEach((row, at) => row.part.show(at >= from && at < from + NEAR));
        screen.run(50);
        most = Math.max(most, holders(rows));
        // Those that are in the window have a picture in it.
        expect(rows.slice(from, from + NEAR).every((row) => row.canvas.held === mark * mark * 4)).toBe(true);
      }
      return most;
    };

    const given = list(false);
    expect(held(given)).toBe(0);
    expect(scrolled(given)).toBeLessThanOrEqual(NEAR);
    expect(holders(given)).toBe(NEAR);
    expect(held(given)).toBe(NEAR * mark * mark * 4);

    const kept = list(true);
    expect(scrolled(kept)).toBeGreaterThan(90);
    expect(holders(kept)).toBe(100);
    expect(held(kept)).toBe(100 * mark * mark * 4);

    // Nothing runs at rest, whichever way.
    screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect(screen.waiting).toBe(false);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The room of a mark

describe("the room of a mark", () => {
  const SIZE = 32;
  const QUEUED: Look = { status: "queued", progress: -1 };
  const RUNNING: Look = { status: "running", stage: "download", progress: 0.5 };
  const UNPACKING: Look = { status: "running", stage: "unpack", progress: 1 };
  const SUCCEEDED: Look = { status: "succeeded", stage: "done", progress: 1 };
  const FAILED: Look = { status: "failed", progress: -1 };
  const CANCELLED: Look = { status: "cancelled", progress: -1 };
  /** The room of the light that goes out of a mark, and the room of its shadow. */
  const LIGHT = markRoom(SIZE);
  const SHADOW = MARK_REST_ROOM;

  type Rig = ReturnType<typeof rig>;

  /** A mark of 32 pixels, made in the state `look` and started. */
  function mark(look: Look, density = 2): Rig {
    const r = rig(markPart, density);
    r.part.resize(SIZE, SIZE);
    r.part.set(look);
    r.part.start();
    return r;
  }

  /**
   * Runs the screen for `ms`, a frame of it at a time: the room that the canvas had at the end of each frame that painted, how many frames fitted it twice (one that
   * found that it needed the other room), and how far what was painted went beyond the canvas at most.
   */
  function watch(r: Rig, ms: number): { rooms: number[]; again: number; overflow: number } {
    const rooms: number[] = [];
    let again = 0;
    let overflow = 0;
    for (let at = 0; at < ms; at += 1000 / 60) {
      const before = r.surface.fits.length;
      r.screen.run(1);
      const fitted = r.surface.fits.length - before;
      if (fitted === 0) continue;
      if (fitted > 1) again++;
      rooms.push(r.surface.fits[r.surface.fits.length - 1][2]);
      overflow = Math.max(overflow, r.surface.ctx.overflow());
    }
    return { rooms, again, overflow };
  }

  /** The rooms one after the other, with the runs of the same one made one. */
  const runs = (rooms: number[]): number[] => rooms.filter((room, at) => room !== rooms[at - 1]);

  it("is the room of its shadow, which is all that it has beyond its box, however it is touched or whatever it shows: the light is what the wide room is for", () => {
    for (const look of [QUEUED, RUNNING, SUCCEEDED, FAILED, CANCELLED]) {
      for (const density of [1, 2, 3]) {
        const r = mark(look, density);
        // The entrance, then a touch that holds it awake at full energy (the hourglass sways, the shape of a task that runs breathes), then the tail of it.
        const entering = watch(r, 1500);
        r.part.loop.hold("pointer", true);
        const touched = watch(r, 2000);
        r.part.loop.hold("pointer", false);
        const leaving = watch(r, WEB_TAIL + 1500);
        for (const seen of look.status === "running" ? [entering, touched] : [entering, touched, leaving]) {
          expect(new Set(seen.rooms), `${look.status} at ${density}`).toEqual(new Set([SHADOW]));
          expect(seen.overflow, `${look.status} at ${density}`).toBe(0);
          expect(seen.again).toBe(0);
        }
        expect(r.part.loop.frames).toBeGreaterThan(30);
      }
    }
  });

  it("is the room of its light while light goes out of it, which is for less than a second after its task ended well, and only so long", () => {
    for (const density of [1, 2, 3]) {
      const r = mark(UNPACKING, density);
      const before = watch(r, 800);
      expect(runs(before.rooms)).toEqual([SHADOW]);
      r.part.set(SUCCEEDED);
      const ringing = watch(r, 4000);
      // Wide from the frame that sees the end, narrow from the frame that sees the rings over, and nothing cut off between them. Each of the two found out that it
      // needed the other room as it was drawn, and was drawn again in it.
      expect(runs(ringing.rooms)).toEqual([LIGHT, SHADOW]);
      expect(ringing.again).toBe(2);
      expect(ringing.overflow).toBe(0);
      const wide = ringing.rooms.filter((room) => room === LIGHT).length;
      // At the screen's rate: the rings last RING_SPAN and the delay of the second, and a frame or two beyond.
      expect(wide / 60).toBeGreaterThan(RING_SPAN + RING_DELAY - 0.1);
      expect(wide / 60).toBeLessThan(RING_SPAN + RING_DELAY + 0.1);
    }
  });

  it("is the same for a task that fails, whose mark flashes and shakes", () => {
    for (const density of [1, 2, 3]) {
      const r = mark(UNPACKING, density);
      watch(r, 800);
      r.part.set(FAILED);
      const shaking = watch(r, 4000);
      expect(runs(shaking.rooms)).toEqual([LIGHT, SHADOW]);
      expect(shaking.again).toBe(2);
      expect(shaking.overflow).toBe(0);
    }
  });

  it("is that of the light for a task that begins to run or that is cancelled too, which the disc pops for, and has nothing cut off", () => {
    for (const [from, to] of [
      [QUEUED, RUNNING],
      [RUNNING, CANCELLED],
      [QUEUED, CANCELLED],
    ]) {
      const r = mark(from);
      watch(r, 500);
      r.part.set(to);
      const changing = watch(r, 3000);
      expect(runs(changing.rooms)).toEqual([LIGHT, SHADOW]);
      expect(changing.overflow).toBe(0);
    }
  });

  it("draws at rest what a mark that was made at rest draws, as the rings of what it was are gone and its canvas is as small as that of the other", () => {
    for (const end of [SUCCEEDED, FAILED, CANCELLED]) {
      const r = mark(UNPACKING);
      watch(r, 500);
      r.part.set(end);
      watch(r, ENTRANCE_BURST + WEB_TAIL + 2000);
      expect(r.screen.waiting).toBe(false);
      const fresh = mark(end);
      watch(fresh, ENTRANCE_BURST + WEB_TAIL + 2000);
      expect(fresh.screen.waiting).toBe(false);
      expect(r.surface.fits[r.surface.fits.length - 1]).toEqual(fresh.surface.fits[fresh.surface.fits.length - 1]);
      expect(r.surface.ctx.painted.length).toBeGreaterThan(1);
      expect(JSON.stringify(r.surface.ctx.painted)).toBe(JSON.stringify(fresh.surface.ctx.painted));
    }
  });

  it("is found out where the task ended while the mark was out of the window: the first frame is drawn in the room at rest, and again in that of the light", () => {
    const r = mark(UNPACKING);
    watch(r, 500);
    r.part.show(false);
    r.part.set(SUCCEEDED);
    r.screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect(r.screen.waiting).toBe(false);
    expect(r.surface.width).toBe(0);
    const before = r.surface.fits.length;
    r.part.show(true);
    r.screen.run(1);
    expect(r.surface.fits.slice(before).map((fit) => fit[2])).toEqual([SHADOW, LIGHT]);
    expect(r.surface.ctx.overflow()).toBe(0);
    expect(r.surface.width).toBe((SIZE + 2 * LIGHT) * 2);
    const after = watch(r, 3000);
    expect(runs(after.rooms)).toEqual([LIGHT, SHADOW]);
    expect(after.overflow).toBe(0);
    expect(r.screen.waiting).toBe(false);
  });

  it("is nothing for the part that rests with less motion, which has no light, and is as small as it is at rest", () => {
    const r = mark(UNPACKING);
    r.screen.reduce = true;
    r.screen.change();
    r.part.set(SUCCEEDED);
    const still = watch(r, 1000);
    expect(new Set(still.rooms)).toEqual(new Set([SHADOW]));
    expect(still.overflow).toBe(0);
    expect(r.screen.waiting).toBe(false);
  });

  it("has nothing cut off through whatever happens to it, a person and a task, at any density: ends of every kind, a touch, a hide, a resize, in the middle of the rings", () => {
    for (const density of [1, 2, 3]) {
      const r = mark(QUEUED, density);
      let overflow = 0;
      const go = (ms: number): void => void (overflow = Math.max(overflow, watch(r, ms).overflow));
      go(400);
      r.part.set(RUNNING);
      go(300);
      r.part.loop.hold("pointer", true);
      r.part.set({ ...RUNNING, stage: "verify", progress: 0.9 });
      go(300);
      r.part.set(SUCCEEDED);
      go(250);
      // Out of the window in the middle of the rings, and back a moment later.
      r.part.show(false);
      go(200);
      r.part.show(true);
      go(150);
      r.part.resize(40, 40);
      go(200);
      r.part.resize(SIZE, SIZE);
      r.part.loop.hold("pointer", false);
      go(1500);
      r.part.set(UNPACKING);
      go(300);
      r.part.set(FAILED);
      go(120);
      r.part.set(RUNNING);
      go(500);
      r.part.set(CANCELLED);
      go(WEB_TAIL + 2000);
      expect(overflow, `at ${density}`).toBe(0);
      expect(r.screen.waiting).toBe(false);
      expect(r.surface.fits[r.surface.fits.length - 1][2]).toBe(SHADOW);
    }
  });

  it("is checked by something that sees what is cut off: a canvas with room for the shadow only is, where the rings go out of it", () => {
    const r = mark(UNPACKING);
    watch(r, 500);
    // The same mark in a canvas that is as small as the one at rest, whatever it draws: the rings go out of it.
    r.part.set(SUCCEEDED);
    r.screen.run(1);
    r.surface.ctx.width = r.surface.ctx.height = (SIZE + 2 * SHADOW) * 2;
    expect(r.surface.ctx.overflow()).toBeGreaterThan(5);
    // And the shadow goes out of one that has no room at all.
    const bare = rig(markPart, 2);
    bare.part.resize(SIZE, SIZE);
    bare.part.set(SUCCEEDED);
    bare.part.start();
    bare.screen.run(100);
    bare.surface.ctx.width = bare.surface.ctx.height = SIZE * 2;
    expect(bare.surface.ctx.overflow()).toBeGreaterThan(2);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// What stays for a moment

describe("what a task shows for a moment after it stopped", () => {
  const rigged = () => {
    const timers = new Timers();
    const state = { changes: 0, still: false };
    const linger = new Linger(
      { set: timers.set, clear: timers.clear },
      () => state.changes++,
      () => state.still,
    );
    return { timers, state, linger };
  };

  it("keeps it for as long as the afterglow of the dock, and then says that the time is up", () => {
    const { timers, state, linger } = rigged();
    expect(AFTERGLOW).toBe(1400);
    expect(linger.hold).toBe(AFTERGLOW);
    linger.follow(7, true);
    expect(linger.holds(7)).toBe(false);
    linger.follow(7, false);
    expect(linger.holds(7)).toBe(true);
    timers.advance(AFTERGLOW - 1);
    expect(linger.holds(7)).toBe(true);
    expect(state.changes).toBe(0);
    timers.advance(2);
    expect(linger.holds(7)).toBe(false);
    expect(state.changes).toBe(1);
    expect(timers.count).toBe(0);
    expect(linger.size).toBe(0);
  });

  it("keeps nothing of a task that was never seen to run, and runs no timer for it", () => {
    const { timers, linger } = rigged();
    linger.follow(1, false);
    linger.follow(1, false);
    expect(linger.holds(1)).toBe(false);
    expect(timers.count).toBe(0);
  });

  it("starts the time anew where the task runs again, and takes the time of a task that is gone away with it", () => {
    const { timers, state, linger } = rigged();
    linger.follow(1, true);
    linger.follow(1, false);
    timers.advance(1000);
    linger.follow(1, true);
    expect(linger.holds(1)).toBe(false);
    expect(timers.count).toBe(0);
    linger.follow(1, false);
    timers.advance(1000);
    expect(linger.holds(1)).toBe(true);
    timers.advance(500);
    expect(state.changes).toBe(1);
    linger.follow(2, true);
    linger.follow(2, false);
    expect(timers.count).toBe(1);
    linger.forget(2);
    expect(timers.count).toBe(0);
    expect(linger.holds(2)).toBe(false);
  });

  it("keeps nothing with less motion, where what a task shows goes at once", () => {
    const { timers, state, linger } = rigged();
    state.still = true;
    linger.follow(1, true);
    linger.follow(1, false);
    expect(linger.holds(1)).toBe(false);
    expect(timers.count).toBe(0);
    expect(state.changes).toBe(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The elements

/** What the elements are drawn on in a page that has no DOM: a canvas with a recording context. */
class FakeCanvas {
  width = 300;
  height = 150;
  parentNode: unknown = null;
  readonly attributes = new Map<string, string>();
  readonly style: Record<string, string> = {};
  readonly ctx = new RecordingContext(4000, 4000);
  setAttribute(name: string, value: string): void {
    this.attributes.set(name, value);
  }
  getContext(kind: string): CanvasRenderingContext2D | null {
    return kind === "2d" ? asContext(this.ctx) : null;
  }
}

/** The element of the page, with the little of it that the elements read and write. */
class FakeElement extends FakeRow {
  static observedAttributes: string[] = [];
  readonly attributes = new Map<string, string>();
  readonly children: FakeCanvas[] = [];
  readonly canvases: FakeCanvas[] = [];
  parent: FakeElement | null = null;
  boxWidth = 100;
  readonly ownerDocument = {
    createElement: (): FakeCanvas => {
      const canvas = new FakeCanvas();
      this.canvases.push(canvas);
      return canvas;
    },
  };
  /** What the element was asked to play. */
  readonly played: { keyframes: Keyframe[]; options: KeyframeAnimationOptions }[] = [];
  animate(keyframes: Keyframe[], options: KeyframeAnimationOptions): Animation {
    this.played.push({ keyframes, options });
    return {} as Animation;
  }
  getAttribute(name: string): string | null {
    return this.attributes.get(name) ?? null;
  }
  hasAttribute(name: string): boolean {
    return this.attributes.has(name);
  }
  setAttribute(name: string, value: string): void {
    const before = this.attributes.get(name) ?? null;
    this.attributes.set(name, value);
    const watched = (this.constructor as typeof FakeElement).observedAttributes;
    if (watched.includes(name)) (this as unknown as { attributeChangedCallback(name: string, before: string | null, value: string): void }).attributeChangedCallback(name, before, value);
  }
  append(child: FakeCanvas): void {
    child.parentNode = this;
    this.children.push(child);
  }
  closest(selector: string): FakeElement | null {
    for (let at: FakeElement | null = this; at; at = at.parent) if (selector === TOUCH_ROW && at.attributes.has("data-touch")) return at;
    return null;
  }
  getBoundingClientRect(): { width: number } {
    return { width: this.boxWidth };
  }
}

/** An observer that keeps what was observed, and tells it when a test says so. */
class FakeObserver {
  static made: FakeObserver[] = [];
  observed: unknown[] = [];
  constructor(readonly callback: (entries: unknown[]) => void) {
    FakeObserver.made.push(this);
  }
  observe(target: unknown): void {
    this.observed.push(target);
  }
  unobserve(target: unknown): void {
    this.observed = this.observed.filter((one) => one !== target);
  }
}

class FakeIntersection extends FakeObserver {
  static of(): FakeIntersection[] {
    return FakeObserver.made.filter((one): one is FakeIntersection => one instanceof FakeIntersection);
  }
  emit(target: unknown, visible: boolean): void {
    this.callback([{ target, isIntersecting: visible }]);
  }
}

class FakeResize extends FakeObserver {
  static of(): FakeResize[] {
    return FakeObserver.made.filter((one): one is FakeResize => one instanceof FakeResize);
  }
  emit(target: unknown, width: number): void {
    this.callback([{ target, contentRect: { width } }]);
  }
}

type Elements = typeof import("./task-parts");
type Hosted = FakeElement & { connectedCallback(): void; disconnectedCallback(): void; current: Part | null };

describe("the elements of the page", () => {
  let screen: Screen;
  let elements: Elements;
  let defined: string[];
  const made = (kind: "TaskMarkElement" | "TaskStagesElement" | "TaskWaveElement", attributes: Record<string, string> = {}, row?: FakeElement): Hosted => {
    const element = new elements[kind]() as unknown as Hosted;
    for (const [name, value] of Object.entries(attributes)) element.setAttribute(name, value);
    if (row) element.parent = row;
    return element;
  };
  const windowOf = () => FakeIntersection.of()[0];
  const widthsOf = () => FakeResize.of()[0];

  beforeEach(async () => {
    screen = new Screen();
    defined = [];
    FakeObserver.made = [];
    vi.resetModules();
    vi.stubGlobal("HTMLElement", FakeElement);
    vi.stubGlobal("IntersectionObserver", FakeIntersection);
    vi.stubGlobal("ResizeObserver", FakeResize);
    vi.stubGlobal("customElements", { get: () => undefined, define: (name: string) => defined.push(name) });
    elements = await import("./task-parts");
    const colours = new Colours(sheetPalette("light"));
    elements.usePartEnv({ host: screen.host, colours: () => colours, density: () => 1 });
  });

  afterEach(() => {
    elements.usePartEnv(null);
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  it("are defined where the page can define them, and load where it cannot", async () => {
    expect(defined.sort()).toEqual(["vfox-task-mark", "vfox-task-stages", "vfox-task-wave"]);
    vi.unstubAllGlobals();
    vi.resetModules();
    // No page: nothing is defined, and loading the module is safe (the tests of the pages that import it run in Node).
    await expect(import("./task-parts")).resolves.toBeDefined();
  });

  it("read what the task looks like from their attributes, and are drawn in a canvas that they add, which assistive technology does not see", () => {
    const mark = made("TaskMarkElement", { status: "running", stage: "download", progress: "0.42" });
    mark.connectedCallback();
    expect(mark.current?.look).toEqual({ status: "running", stage: "download", progress: 0.42 });
    expect(mark.canvases).toHaveLength(1);
    expect(mark.children).toEqual([mark.canvases[0]]);
    expect(mark.canvases[0].attributes.get("aria-hidden")).toBe("true");
    expect(mark.current?.width).toBe(32);
    // What the attributes do not say is a task that waits and has not said how far it is.
    expect(lookOf(new FakeElement())).toEqual({ status: "queued", stage: undefined, progress: -1 });
    expect(lookOf({ getAttribute: (name) => (name === "status" ? "exploded" : null) })).toMatchObject({ status: "queued" });
  });

  it("draw nothing until the window says that they are in it, and then draw, and follow what the task becomes", () => {
    const mark = made("TaskMarkElement", { status: "queued" });
    mark.connectedCallback();
    screen.run(1000);
    expect(screen.requested).toBe(0);
    windowOf().emit(mark, true);
    expect(screen.waiting).toBe(true);
    screen.run(100);
    expect(mark.canvases[0].ctx.painted.length).toBeGreaterThan(0);
    mark.setAttribute("status", "running");
    expect(mark.current?.look.status).toBe("running");
    mark.setAttribute("progress", "0.5");
    expect(mark.current?.look.progress).toBe(0.5);
    // The canvas lies over the box of its element with room around it: that of its light while it goes out of the mark (the task has just begun to run), and that of its
    // shadow once it is over.
    screen.run(100);
    expect(mark.canvases[0].style.left).toBe(`-${markRoom(32)}px`);
    expect(mark.canvases[0].style.top).toBe(`-${markRoom(32)}px`);
    expect(mark.canvases[0].style.width).toBe(`${32 + 2 * markRoom(32)}px`);
    screen.run(2000);
    expect(mark.canvases[0].style.left).toBe(`-${MARK_REST_ROOM}px`);
    expect(mark.canvases[0].style.top).toBe(`-${MARK_REST_ROOM}px`);
    expect(mark.canvases[0].style.width).toBe(`${32 + 2 * MARK_REST_ROOM}px`);
    // Out of the window again: nothing more is drawn.
    windowOf().emit(mark, false);
    expect(screen.waiting).toBe(false);
  });

  it("give the pixels of their canvas back as the window says that they are out of it, and take them again where they are back, and hold none once they are out of the page", () => {
    const mark = made("TaskMarkElement", { status: "succeeded", progress: "1" });
    mark.connectedCallback();
    windowOf().emit(mark, true);
    screen.run(200);
    const canvas = mark.canvases[0];
    const side = 32 + 2 * MARK_REST_ROOM;
    expect([canvas.width, canvas.height]).toEqual([side, side]);
    const painted = JSON.stringify(canvas.ctx.painted);
    windowOf().emit(mark, false);
    expect([canvas.width, canvas.height]).toEqual([0, 0]);
    // It lies where it lay, over the box of its element.
    expect([canvas.style.left, canvas.style.width]).toEqual([`-${MARK_REST_ROOM}px`, `${side}px`]);
    screen.run(ENTRANCE_BURST + WEB_TAIL + 2000);
    expect([canvas.width, canvas.height]).toEqual([0, 0]);
    expect(screen.waiting).toBe(false);
    windowOf().emit(mark, true);
    screen.run(100);
    expect([canvas.width, canvas.height]).toEqual([side, side]);
    expect(JSON.stringify(canvas.ctx.painted)).toBe(painted);
    mark.disconnectedCallback();
    expect([canvas.width, canvas.height]).toEqual([0, 0]);
    expect(screen.waiting).toBe(false);
  });

  it("are as large as their attribute or their kind says, and the wave as wide as its row lets it be", () => {
    const mark = made("TaskMarkElement", { size: "40" });
    mark.connectedCallback();
    expect(mark.current).toMatchObject({ width: 40, height: 40 });
    mark.setAttribute("size", "24");
    expect(mark.current).toMatchObject({ width: 24, height: 24 });
    const stages = made("TaskStagesElement");
    stages.connectedCallback();
    expect(stages.current).toMatchObject({ width: STAGES_WIDTH, height: STAGES_HEIGHT });
    // One observer tells the width of every wave.
    const wave = made("TaskWaveElement");
    wave.connectedCallback();
    const other = made("TaskWaveElement");
    other.connectedCallback();
    expect(wave.current).toMatchObject({ width: 0, height: WAVE_HEIGHT });
    expect(FakeResize.of()).toHaveLength(1);
    expect(widthsOf().observed).toEqual([wave, other]);
    widthsOf().emit(wave, 280);
    widthsOf().emit(other, 120);
    expect(wave.current).toMatchObject({ width: 280, height: WAVE_HEIGHT });
    expect(other.current?.width).toBe(120);
    // A wave has no size attribute: the observers are not made again by it.
    wave.setAttribute("size", "50");
    expect(widthsOf().observed).toEqual([wave, other]);
    expect(wave.current?.width).toBe(280);
  });

  it("are touched with the other parts of their row, whose handlers are attached once", () => {
    const row = new FakeElement();
    row.setAttribute("data-touch", "");
    const mark = made("TaskMarkElement", { status: "running" }, row);
    const wave = made("TaskWaveElement", { status: "running" }, row);
    mark.connectedCallback();
    const handlers = row.count;
    expect(handlers).toBeGreaterThan(0);
    wave.connectedCallback();
    expect(row.count).toBe(handlers);
    row.fire("pointerenter");
    expect(mark.current?.loop.clock.held("pointer")).toBe(true);
    expect(wave.current?.loop.clock.held("pointer")).toBe(true);
    row.fire("pointerleave");
    expect(mark.current?.loop.clock.held("pointer")).toBe(false);
    // A part that leaves the page is not touched.
    wave.disconnectedCallback();
    row.fire("pointerenter");
    expect(mark.current?.loop.clock.held("pointer")).toBe(true);
    expect(wave.current?.loop.clock.held("pointer")).toBe(false);
  });

  it("take everything away as they leave the page, keep what they were as they come back, and make no second canvas", () => {
    const wave = made("TaskWaveElement", { status: "running", progress: "0.3" });
    wave.connectedCallback();
    windowOf().emit(wave, true);
    widthsOf().emit(wave, 200);
    screen.run(200);
    const part = wave.current;
    wave.disconnectedCallback();
    expect(screen.waiting).toBe(false);
    expect(screen.watching).toBe(0);
    expect(windowOf().observed).toEqual([]);
    expect(widthsOf().observed).toEqual([]);
    wave.setAttribute("progress", "0.6");
    expect(screen.waiting).toBe(false);
    wave.connectedCallback();
    expect(wave.current).toBe(part);
    expect(wave.canvases).toHaveLength(1);
    expect(wave.children).toHaveLength(1);
    expect(wave.current?.look.progress).toBe(0.6);
    expect(windowOf().observed).toEqual([wave]);
    expect(widthsOf().observed).toEqual([wave]);
  });

  describe("the row of a task that fails", () => {
    const row = () => {
      const one = new FakeElement();
      one.setAttribute("data-touch", "");
      one.setAttribute("data-shake", "");
      return one;
    };

    it("shakes once, as it fails, by the kicks of the desktop's, and not where it was made failed or fails again", () => {
      const line = row();
      const mark = made("TaskMarkElement", { status: "running" }, line);
      mark.connectedCallback();
      mark.setAttribute("status", "failed");
      expect(line.played).toHaveLength(1);
      const { keyframes, options } = line.played[0];
      expect(options.duration).toBe(elements.SHAKE_TIME);
      expect(keyframes[0]).toMatchObject({ offset: 0, transform: "translateX(0px)" });
      expect(keyframes[keyframes.length - 1]).toMatchObject({ offset: 1, transform: "translateX(0px)" });
      const pulls = keyframes.map((frame) => Number.parseFloat(String(frame.transform).replace(/[^-0-9.]/g, "")));
      // The first kick pulls it to one side, and the second to the other.
      expect(Math.max(...pulls)).toBeGreaterThan(2);
      expect(Math.min(...pulls)).toBeLessThan(-1);
      expect(Math.max(...pulls.map(Math.abs))).toBeLessThan(3.6);
      // Another word of how it failed is no new failure.
      mark.setAttribute("progress", "0.5");
      mark.setAttribute("stage", "verify");
      expect(line.played).toHaveLength(1);
      // Tried again, and failed again: it shakes again.
      mark.setAttribute("status", "queued");
      mark.setAttribute("status", "failed");
      expect(line.played).toHaveLength(2);
      // A row made in its failure has none to answer.
      const made2 = row();
      const failed = made("TaskMarkElement", { status: "failed" }, made2);
      failed.connectedCallback();
      expect(made2.played).toHaveLength(0);
    });

    it("is shaken by no card that does not say so, such as the dock, and by no person who asks for less motion", () => {
      const card = new FakeElement();
      card.setAttribute("data-touch", "");
      const mark = made("TaskMarkElement", { status: "running" }, card);
      mark.connectedCallback();
      mark.setAttribute("status", "failed");
      expect(card.played).toHaveLength(0);
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      const line = row();
      const quiet = made("TaskMarkElement", { status: "running" }, line);
      quiet.connectedCallback();
      quiet.setAttribute("status", "failed");
      expect(line.played).toHaveLength(0);
    });
  });
});

describe("what a task looks like to its parts", () => {
  it("is how it stands, the stage that it says, and how far it has come, or none", () => {
    expect(elementsLook({ status: "running", progress: 0.4, stage: "verify" })).toEqual({ status: "running", stage: "verify", progress: 0.4 });
    expect(elementsLook({ status: "queued", progress: null })).toEqual({ status: "queued", stage: undefined, progress: -1 });
    expect(elementsLook({ status: "failed", progress: null, stage: "" })).toEqual({ status: "failed", stage: undefined, progress: -1 });
  });

  it("has the stages of an installation, and of none else", () => {
    expect(isInstall({ operation: "install" })).toBe(true);
    expect(isInstall({ operation: "installUse" })).toBe(true);
    for (const operation of ["uninstall", "use", "addPlugin", "migrate", "updatePlugin"] as const) expect(isInstall({ operation })).toBe(false);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// What the pages draw

describe("what the pages draw of the parts", () => {
  it("is a mark that assistive technology does not see, and the class that the checks of the page find a failed row by only where it failed", () => {
    const running = drawn(taskMark({ status: "running", stage: "download", progress: 0.42 }));
    expect(running).toContain("<vfox-task-mark");
    expect(running).toContain('aria-hidden="true"');
    expect(running).toContain("status=running");
    expect(running).toContain("stage=download");
    expect(running).toContain("progress=0.42");
    expect(running).toContain("size=32");
    expect(running).not.toContain("tstatus");
    // The words of the row say what the mark shows: it has none of its own.
    expect(textBetweenTags(running).trim()).toBe("");
    const failed = drawn(taskMark({ status: "failed", progress: -1 }, 40));
    expect(failed).toContain("class=taskmark tstatus failed");
    expect(failed).toContain("size=40");
    expect(failed).not.toContain("progress=0");
    for (const status of ["queued", "succeeded", "cancelled"] as const) expect(drawn(taskMark({ status, progress: -1 }))).not.toContain("tstatus");
  });

  it("is a wave that is a progress bar with its name, with how far the task has come where it says, and that the task is done where it is", () => {
    const wave = drawn(taskWave({ status: "running", progress: 0.42 }, "Install nodejs@24"));
    expect(wave).toContain("<vfox-task-wave");
    expect(wave).toContain('role="progressbar"');
    expect(wave).toContain("aria-label=Install nodejs@24");
    expect(wave).toContain("aria-valuemin=0");
    expect(wave).toContain("aria-valuemax=100");
    expect(wave).toContain("aria-valuenow=42");
    const going = drawn(taskWave({ status: "running", progress: -1 }, "Install nodejs@24"));
    expect(going).toContain('role="progressbar"');
    expect(going).toContain("aria-label=Install nodejs@24");
    expect(going).not.toMatch(/aria-valuenow=\d/);
    expect(going).toMatch(/aria-valuemin=\s/);
    expect(drawn(taskWave({ status: "succeeded", progress: -1 }, "x"))).toContain("aria-valuenow=100");
    expect(drawn(taskWave({ status: "running", progress: 7 }, "x"))).toContain("aria-valuenow=100");
  });

  it("is the row of the stages, a picture that is hidden from assistive technology and has no word of its own, no tooltip among them", () => {
    for (const status of ["queued", "running", "failed", "succeeded", "cancelled"] as const) {
      const stages = drawn(taskStages({ status, stage: "verify", progress: -1 }));
      expect(stages).toContain("<vfox-task-stages");
      expect(stages).toContain('aria-hidden="true"');
      expect(stages).toContain(`status=${status}`);
      expect(stages).toContain("stage=verify");
      // The desktop and the phone draw them with no tooltip, and no word is added to a screen.
      expect(stages).not.toMatch(/\stitle=/);
      expect(stages).not.toContain("Verify");
    }
  });
});
