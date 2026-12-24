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

// What the loom of the web interface remembers (loom-state.ts) and its small functions: the numbers of the desktop (mygo/ui/picture/
// loom*.go), which loom_web_test.go reads from this file and from the loom's own, the springs that a picture at rest takes to their
// targets, the kinds of detail that a test leaves out, the texts that are measured once, and the events of the pointer.

import { afterEach, describe, expect, it, vi } from "vitest";
import { recordingPainter } from "./canvas-recorder";
import { drape } from "./loom-cloth";
import { loomHeight, sweep } from "./loom-draw";
import { WEIGHT_SHAPES } from "./loom-parts";
import {
  bell,
  clamp,
  CHEER_KICK,
  CORD_LENGTH,
  CUT_AT,
  DETAIL,
  DETAIL_COUNT,
  DIM_HOLD,
  FALL_DROP,
  FALL_KICK,
  FIRST_STEP,
  GHOST_HEIGHT,
  GLOW_HOLD,
  GLOW_SPRING,
  has,
  hash,
  L,
  L_COUNT,
  LABEL_ROOM,
  leaveOut,
  LONGEST_STEP,
  LoomState,
  loomDrawn,
  loomStateOf,
  LoomTexts,
  LOOM_MAX_ROWS,
  loomFace,
  MAX_GHOSTS,
  MAX_WEIGHTS,
  MIN_LOOSE,
  NAME_COLUMN,
  NARROW_PICTURE,
  PASS_RATE,
  PULSE_SPRING,
  RECOIL_KICK,
  ROW_HEIGHT,
  sine,
  smooth,
  SNAP_AT,
  SNAP_GAP,
  STRIKE_KICK,
  THREAD_PITCH,
  THROW_KICK,
  watchLoom,
  BEAM_HEIGHT,
  WEIGHT_SIZE,
  type LoomScene,
} from "./loom-state";
import { SPRINGS } from "./spring";

/**
 * What the small functions of the loom give for the arguments that are listed, which the desktop works out (loomGoldenWork in
 * loom_web_test.go writes this table, and holds its own to it): the hash of a thread, the smooth step, the bump of a light, the sine of
 * the clock, the drape of a fold, the height of a stripe by its story and the place of the shuttle at a moment.
 */
export const LOOM_GOLDEN = {
  hash: [
    [0, 71, 0.056569],
    [0, 72, 0.747176],
    [0, 73, 0.721424],
    [0, 74, 0.735937],
    [1, 71, 0.916096],
    [1, 72, 0.931531],
    [1, 73, 0.470016],
    [1, 74, 0.32097],
    [2, 71, 0.16996],
    [2, 72, 0.438835],
    [2, 73, 0.84853],
    [2, 74, 0.755623],
    [3, 71, 0.883715],
    [3, 72, 0.742169],
    [3, 73, 0.255138],
    [3, 74, 0.303249],
    [4, 71, 0.422679],
    [4, 72, 0.375976],
    [4, 73, 0.268688],
    [4, 74, 0.216939],
    [5, 71, 0.545208],
    [5, 72, 0.878931],
    [5, 73, 0.612114],
    [5, 74, 0.407905],
    [6, 71, 0.860702],
    [6, 72, 0.222953],
    [6, 73, 0.966707],
    [6, 74, 0.371208],
    [7, 71, 0.516971],
    [7, 72, 0.468236],
    [7, 73, 0.535081],
    [7, 74, 0.475986],
  ],
  smooth: [
    [-0.5, 0],
    [0, 0],
    [0.1, 0.028],
    [0.25, 0.15625],
    [0.5, 0.5],
    [0.75, 0.84375],
    [0.9, 0.972],
    [1, 1],
    [1.5, 1],
  ],
  bell: [
    [0, 100, 1],
    [10, 100, 0.9801],
    [30, 100, 0.8281],
    [50, 100, 0.5625],
    [70, 100, 0.2601],
    [99, 100, 0.000396],
    [100, 100, 0],
    [140, 100, 0],
    [40, 260, 0.953223],
    [200, 260, 0.166696],
  ],
  sine: [
    [0, 1, 0, 0],
    [0.25, 1, 0, 1],
    [0.37, 0.31, 0.9, 0.998756],
    [1.5, 0.77, 2.6, -0.418961],
    [12.3, 0.9, 1.1, 0.99952],
    [0.5, 0.19, 0.4, 0.839793],
  ],
  drape: [
    [0, 0.389976],
    [0.2, -0.584043],
    [0.4, 0.408597],
    [0.5, -0.365739],
    [0.7, 0.342804],
    [1, 0.523665],
  ],
  height: [
    [0, 0, 0],
    [0, 1, 0.72],
    [0, 2, 1],
    [0, 3, 0.72],
    [0, 4, 0.72],
    [1, 0, 0],
    [1, 1, 1],
    [1, 2, 0.25],
    [1, 3, 1],
    [1, 4, 1],
    [2, 0, 0],
    [2, 1, 1],
    [2, 2, 1],
    [2, 3, 1],
    [2, 4, 1],
    [3, 0, 0],
    [3, 1, 0.72],
    [3, 2, 1],
    [3, 3, 0.72],
    [3, 4, 0.72],
  ],
  pass: [
    [0, 0, 1],
    [0.3, 0.119813, 1],
    [0.9, 0.715516, 1],
    [1.4, 0.999809, -1],
    [1.9, 0.6934, -1],
    [2.6, 0.044958, -1],
    [3.1, 0.136498, 1],
    [7.77, 0.360082, -1],
  ],
};

/** The standing of a task by the number that the table counts it by (loomGoldenWork): queued, running, succeeded, failed, cancelled. */
const STATUSES = ["queued", "running", "succeeded", "failed", "cancelled"];

/** How near the numbers of the web interface are to those of the desktop's table, which has them to six places and works in 32 bits. */
const NEAR = 2e-5;

afterEach(() => leaveOut());

describe("the small functions of the loom", () => {
  it("give the numbers that the desktop works out for the same arguments", () => {
    for (const [i, salt, want] of LOOM_GOLDEN.hash) expect(Math.abs(hash(i, salt) - want), `hash(${i}, ${salt})`).toBeLessThan(NEAR);
    for (const [u, want] of LOOM_GOLDEN.smooth) expect(Math.abs(smooth(u) - want), `smooth(${u})`).toBeLessThan(NEAR);
    for (const [d, radius, want] of LOOM_GOLDEN.bell) expect(Math.abs(bell(d, radius) - want), `bell(${d}, ${radius})`).toBeLessThan(NEAR);
    for (const [phase, hz, offset, want] of LOOM_GOLDEN.sine) {
      expect(Math.abs(sine(phase, hz, offset) - want), `sine(${phase}, ${hz}, ${offset})`).toBeLessThan(NEAR);
    }
    for (const [u, want] of LOOM_GOLDEN.drape) expect(Math.abs(drape(u) - want), `drape(${u})`).toBeLessThan(NEAR);
    // The height of a stripe is one of a few numbers, which are the same to the last digit.
    for (const [op, status, want] of LOOM_GOLDEN.height) expect(loomHeight(op, STATUSES[status]), `height(${op}, ${STATUSES[status]})`).toBe(want);
    for (const [phase, pos, dir] of LOOM_GOLDEN.pass) {
      const sc = { phase, pos: 0, dir: 1, st: new LoomState() } as unknown as LoomScene;
      sweep(sc);
      expect(Math.abs(sc.pos - pos), `the shuttle at ${phase}`).toBeLessThan(NEAR);
      expect(sc.dir, `the way of the shuttle at ${phase}`).toBe(dir);
      // The state keeps where the shuttle was and which way it went: where it leaves from when its task ends.
      expect(sc.st.pos).toBe(sc.pos);
      expect(sc.st.dir).toBe(sc.dir);
    }
  });

  it("hash is the same in every call, and a number from 0 to 1 that salts and indices change", () => {
    const seen = new Set<number>();
    for (let i = 0; i < 200; i++) {
      const h = hash(i, 11);
      expect(h).toBeGreaterThanOrEqual(0);
      expect(h).toBeLessThan(1);
      expect(hash(i, 11)).toBe(h);
      seen.add(h);
    }
    expect(seen.size).toBeGreaterThan(190);
    expect(hash(3, 11)).not.toBe(hash(3, 12));
    expect(hash(3, 11)).not.toBe(hash(4, 11));
  });

  it("holds a bump and a step where they are 0 or 1, and clamps between", () => {
    expect(bell(0, 50)).toBe(1);
    expect(bell(50, 50)).toBe(0);
    expect(bell(80, 50)).toBe(0);
    expect(bell(25, 50)).toBeCloseTo(0.5625, 12);
    expect(smooth(-3)).toBe(0);
    expect(smooth(4)).toBe(1);
    expect(smooth(0.5)).toBe(0.5);
    expect(clamp(5, 0, 1)).toBe(1);
    expect(clamp(-5, 0, 1)).toBe(0);
    expect(clamp(0.4, 0, 1)).toBe(0.4);
  });
});

describe("the numbers of the loom", () => {
  it("are those of the desktop", () => {
    expect({
      THREAD_PITCH, ROW_HEIGHT, NAME_COLUMN, NARROW_PICTURE, LABEL_ROOM, BEAM_HEIGHT, LOOM_MAX_ROWS, MIN_LOOSE, MAX_GHOSTS, GHOST_HEIGHT,
      CORD_LENGTH, WEIGHT_SIZE, MAX_WEIGHTS, PASS_RATE, CHEER_KICK, STRIKE_KICK, RECOIL_KICK, THROW_KICK, FALL_DROP, FALL_KICK, GLOW_HOLD,
      DIM_HOLD, SNAP_GAP, LONGEST_STEP, FIRST_STEP,
    }).toEqual({
      THREAD_PITCH: 4, ROW_HEIGHT: 26, NAME_COLUMN: 104, NARROW_PICTURE: 560, LABEL_ROOM: 18, BEAM_HEIGHT: 12, LOOM_MAX_ROWS: 8, MIN_LOOSE: 44,
      MAX_GHOSTS: 3, GHOST_HEIGHT: 14, CORD_LENGTH: 8, WEIGHT_SIZE: 26, MAX_WEIGHTS: 12, PASS_RATE: 0.72, CHEER_KICK: 300, STRIKE_KICK: 45,
      RECOIL_KICK: 55, THROW_KICK: 10, FALL_DROP: 6, FALL_KICK: 9, GLOW_HOLD: 0.32, DIM_HOLD: 0.3, SNAP_GAP: 34, LONGEST_STEP: 0.05, FIRST_STEP: 0.016,
    });
    // Where a stripe breaks and where it is cut, by what the task does: add, remove, update, update all.
    expect(SNAP_AT).toEqual([0.56, 0.4, 0.62, 0.5]);
    expect(CUT_AT).toEqual([0.44, 0.55, 0.36, 0.5]);
  });

  it("number the springs and the kinds of detail as the desktop does", () => {
    expect(Object.keys(L)).toEqual(["presence", "gazeX", "gazeY", "press", "beat", "fly", "row", "cheer", "glow", "dim", "stamp", "fall", "pulse", "weight0"]);
    expect(Object.values(L)).toEqual(Array.from({ length: 14 }, (_, i) => i));
    expect(L_COUNT).toBe(L.weight0 + MAX_WEIGHTS);
    expect(Object.keys(DETAIL)).toEqual([
      "wood", "texture", "folds", "sheen", "shaft", "motes", "sway", "beater", "weights", "fray", "spools", "trail", "shed", "light", "ripple",
      "selvedge", "tie", "lease", "badge", "seam", "fibres", "pulse", "sweep", "shimmer", "twinkle", "glow", "wash", "motif", "hem", "emblem",
    ]);
    expect(Object.values(DETAIL)).toEqual(Array.from({ length: DETAIL_COUNT }, (_, i) => i));
    expect(DETAIL_COUNT).toBe(30);
    // The weights are the shapes of the avatars that the desktop hangs: cookie 6, pentagon, clover 4, gem, cookie 9, sunny and cookie 4.
    expect([...WEIGHT_SHAPES]).toEqual([4, 6, 1, 5, 0, 2, 9]);
  });

  it("have the springs of the light as the desktop has them, and the others from the scheme of the motion", () => {
    expect(GLOW_SPRING).toEqual({ damping: 1, stiffness: 100 });
    expect(PULSE_SPRING).toEqual({ damping: 1, stiffness: 24 });
    expect(SPRINGS.fastEffects).toEqual({ damping: 1, stiffness: 3800 });
    expect(SPRINGS.defaultSpatial).toEqual({ damping: 0.8, stiffness: 380 });
    expect(SPRINGS.fastSpatial).toEqual({ damping: 0.6, stiffness: 800 });
    expect(SPRINGS.slowSpatial).toEqual({ damping: 0.8, stiffness: 200 });
  });
});

describe("the springs of the loom", () => {
  it("start with the stripe whole and the shuttle on its way to the right", () => {
    const st = new LoomState();
    expect(st.v[L.row].x).toBe(1);
    expect(st.dir).toBe(1);
    expect(st.v.length).toBe(L_COUNT);
  });

  it("step by the time since the frame before, by the least of it at the first frame after a picture at rest, and by the most while they move", () => {
    const st = new LoomState();
    st.begin(1000, false, false);
    expect(st.dt).toBe(0);
    // Nothing was on its way: a long wait is a short step.
    st.begin(5000, false, false);
    expect(st.dt).toBe(FIRST_STEP);
    st.begin(5010, false, false);
    expect(st.dt).toBeCloseTo(0.01, 12);
    // A spring on its way: the frames after it step by the time that has passed, as far as the most.
    st.put(L.row, 0);
    expect(st.ease(L.row, 1, SPRINGS.fastSpatial)).toBeLessThan(1);
    expect(st.moving).toBe(true);
    st.begin(5030, false, false);
    expect(st.dt).toBeCloseTo(0.02, 12);
    st.ease(L.row, 1, SPRINGS.fastSpatial);
    st.begin(9000, false, false);
    expect(st.dt).toBe(LONGEST_STEP);
    // A clock that goes back does not step back, whatever was on its way.
    st.begin(8000, false, false);
    expect(st.dt).toBe(0);
    st.begin(7000, false, false);
    expect(st.dt).toBe(0);
    st.begin(7016, false, false);
    expect(st.dt).toBeCloseTo(0.016, 12);
  });

  it("go to their targets at once where nothing moves, as far as they were set going or not", () => {
    const st = new LoomState();
    st.begin(0, true, false);
    st.kick(L.cheer, CHEER_KICK);
    st.put(L.row, 0);
    expect(st.ease(L.cheer, 0, SPRINGS.defaultSpatial)).toBe(0);
    expect(st.ease(L.row, 1, SPRINGS.fastSpatial)).toBe(1);
    expect(st.v[L.cheer]).toEqual({ x: 0, v: 0 });
    expect(st.v[L.row]).toEqual({ x: 1, v: 0 });
    expect(st.moving).toBe(false);
  });

  it("take those that were not set going in this frame to their targets at once where the picture is at rest, and let the others go on", () => {
    const st = new LoomState();
    // The first frame of a touch has no energy yet: what is set going in it goes on.
    st.begin(0, false, true);
    st.kick(L.cheer, CHEER_KICK);
    st.put(L.row, 0);
    st.ease(L.cheer, 0, SPRINGS.defaultSpatial);
    expect(st.ease(L.row, 1, SPRINGS.fastSpatial)).toBe(0);
    expect(st.v[L.cheer].v).toBe(CHEER_KICK);
    expect(st.moving).toBe(true);
    // The next frame is at rest too, and sets nothing going: the last frame that a picture draws before it falls asleep is its targets.
    st.begin(16, false, true);
    expect(st.fresh).toBe(0);
    expect(st.ease(L.cheer, 0, SPRINGS.defaultSpatial)).toBe(0);
    expect(st.ease(L.row, 1, SPRINGS.fastSpatial)).toBe(1);
    expect(st.v[L.cheer]).toEqual({ x: 0, v: 0 });
    expect(st.v[L.row]).toEqual({ x: 1, v: 0 });
    expect(st.moving).toBe(false);
  });

  it("move a spring that was set going in a frame with energy until it comes to rest, and ask for no frame once it has", () => {
    const st = new LoomState();
    st.begin(0, false, false);
    st.kick(L.beat, STRIKE_KICK);
    let last = 0;
    let frames = 0;
    for (let now = 16; now < 20000; now += 16) {
      st.begin(now, false, false);
      last = st.ease(L.beat, 0, SPRINGS.fastSpatial);
      frames++;
      if (!st.moving) break;
    }
    expect(last).toBe(0);
    expect(st.v[L.beat]).toEqual({ x: 0, v: 0 });
    expect(frames).toBeGreaterThan(5);
    expect(frames).toBeLessThan(200);
  });

  it("set a spring going from where it is put, with no speed, and with the speed that it is kicked by", () => {
    const st = new LoomState();
    st.begin(0, false, false);
    st.put(L.row, 0.25);
    expect(st.v[L.row]).toEqual({ x: 0.25, v: 0 });
    st.kick(L.row, 3);
    st.kick(L.row, 4);
    expect(st.v[L.row]).toEqual({ x: 0.25, v: 7 });
    expect(st.fresh).toBe(1 << L.row);
    st.begin(16, false, false);
    expect(st.fresh).toBe(0);
  });

  it("forget the ripple of a press that is over where the picture comes to rest, and keep the one that is held", () => {
    const st = new LoomState();
    st.look.seen = true;
    st.begin(0, false, false);
    expect(st.look.seen).toBe(true);
    st.look.pressed = true;
    st.begin(16, false, true);
    expect(st.look.seen).toBe(true);
    st.look.pressed = false;
    st.begin(32, false, true);
    expect(st.look.seen).toBe(false);
  });
});

describe("the kinds of detail of the loom", () => {
  it("are all drawn but where a test leaves them out, one at a time or by a mask", () => {
    for (let k = 0; k < DETAIL_COUNT; k++) expect(loomDrawn(k)).toBe(true);
    leaveOut(1 << DETAIL.motes);
    expect(loomDrawn(DETAIL.motes)).toBe(false);
    expect(loomDrawn(DETAIL.wood)).toBe(true);
    leaveOut((1 << DETAIL.wood) | (1 << DETAIL.emblem));
    expect(loomDrawn(DETAIL.wood)).toBe(false);
    expect(loomDrawn(DETAIL.emblem)).toBe(false);
    expect(loomDrawn(DETAIL.motes)).toBe(true);
    leaveOut();
    expect(loomDrawn(DETAIL.wood)).toBe(true);
  });

  it("are noted in the frame that draws them, and not in the one that leaves them out", () => {
    const sc = { st: new LoomState() } as unknown as LoomScene;
    expect(has(sc, DETAIL.fray)).toBe(true);
    expect(has(sc, DETAIL.hem)).toBe(true);
    expect(sc.st.drawn).toBe((1 << DETAIL.fray) | (1 << DETAIL.hem));
    leaveOut(1 << DETAIL.trail);
    expect(has(sc, DETAIL.trail)).toBe(false);
    expect(sc.st.drawn & (1 << DETAIL.trail)).toBe(0);
    // The last kind of them is a bit of a number that a mask has.
    expect(has(sc, DETAIL.emblem)).toBe(true);
    expect(sc.st.drawn & (1 << DETAIL.emblem)).not.toBe(0);
  });
});

describe("the texts of the loom", () => {
  it("are measured once for each line in each size and weight, and once more where the font of the page is another", () => {
    const { painter } = recordingPainter();
    const measure = vi.spyOn(painter, "measure");
    const texts = new LoomTexts();
    const small = loomFace(10.5, 500);
    expect(texts.measure(painter, "golang", small).w).toBe(36);
    texts.measure(painter, "golang", small);
    texts.measure(painter, "golang", loomFace(10.5, 500));
    expect(measure).toHaveBeenCalledTimes(1);
    texts.measure(painter, "golang", loomFace(10.5, 700));
    texts.measure(painter, "nodejs", small);
    expect(measure).toHaveBeenCalledTimes(3);
    painter.res.font = "serif";
    texts.measure(painter, "golang", small);
    expect(measure).toHaveBeenCalledTimes(4);
  });

  it("drop what they have measured where it piles up, and measure it again", () => {
    const { painter } = recordingPainter();
    const measure = vi.spyOn(painter, "measure");
    const texts = new LoomTexts();
    const face = loomFace(12, 600);
    for (let i = 0; i < 120; i++) texts.measure(painter, "plugin" + i, face);
    expect(measure).toHaveBeenCalledTimes(120);
    texts.measure(painter, "plugin0", face);
    // The first of them went when the list grew past 96.
    expect(measure).toHaveBeenCalledTimes(121);
  });

  it("are written at the place and in the size that they are given", () => {
    const { painter, texts: written } = recordingPainter();
    new LoomTexts().write(painter, "2 waiting", loomFace(11, 600), 10, 20, painter.cs.onSurface);
    expect(written).toEqual(["2 waiting"]);
  });

  it("keep the name of a plugin cut to its column, and the shape of it, and forget them when they pile up", () => {
    const st = new LoomState();
    expect(st.nameOf("golang")).toBe("golang");
    expect(st.nameOf("a-plugin-with-a-very-long-name").length).toBeLessThanOrEqual(16);
    expect(st.nameOf("a-plugin-with-a-very-long-name")).toBe(st.nameOf("a-plugin-with-a-very-long-name"));
    for (let i = 0; i < 80; i++) st.nameOf("plugin" + i);
    expect(st.nameOf("golang")).toBe("golang");
    expect(st.sdkPath("golang")).toBe(st.sdkPath("golang"));
    expect(st.sdkPath("golang")).toBeGreaterThanOrEqual(0);
    expect(st.sdkPath("golang")).toBeLessThan(12);
    for (let i = 0; i < 40; i++) st.sdkPath("plugin" + i);
    expect(st.sdkPath("vfox")).toBeLessThan(12);
  });
});

/** A host that remembers its listeners, and a canvas that is in it. */
function fakeCanvas() {
  const listeners = new Map<string, (event: unknown) => void>();
  const host = {
    addEventListener: (type: string, listener: (event: unknown) => void) => listeners.set(type, listener),
    getBoundingClientRect: () => ({ left: 10, top: 20 }),
    invalidate: vi.fn(),
  };
  const ctx = { canvas: { parentElement: host, addEventListener: vi.fn() } };
  const fire = (type: string, event: object = {}) => listeners.get(type)?.({ isPrimary: true, button: 0, clientX: 0, clientY: 0, ...event });
  return { ctx, host, fire, listeners };
}

describe("the pointer of the loom", () => {
  it("is where the events of the element say, in pixels from its corner, and over it from the first of them to its leaving", () => {
    const { ctx, fire } = fakeCanvas();
    const state = loomStateOf(ctx);
    expect(state.look.set).toBe(false);
    fire("pointerenter", { clientX: 110, clientY: 70 });
    expect(state.look).toMatchObject({ x: 100, y: 50, set: true, over: true });
    fire("pointermove", { clientX: 210, clientY: 120 });
    expect(state.look).toMatchObject({ x: 200, y: 100, set: true, over: true });
    // Another pointer than the first, as a second finger, is not the pointer of the loom.
    fire("pointermove", { clientX: 15, clientY: 25, isPrimary: false });
    expect(state.look).toMatchObject({ x: 200, y: 100 });
    // The light stays where the pointer left it while it fades.
    fire("pointerleave");
    expect(state.look).toMatchObject({ x: 200, y: 100, set: true, over: false });
  });

  it("presses where the first button goes down, and is let go at the end of the press, however it ends", () => {
    const { ctx, fire } = fakeCanvas();
    const state = loomStateOf(ctx);
    fire("pointerdown", { clientX: 60, clientY: 90, button: 2 });
    expect(state.look.pressed).toBe(false);
    fire("pointerdown", { clientX: 60, clientY: 90 });
    expect(state.look).toMatchObject({ pressed: true, pressX: 50, pressY: 70, over: true });
    for (const end of ["pointerup", "pointercancel", "lostpointercapture"]) {
      state.look.pressed = true;
      fire(end);
      expect(state.look.pressed, end).toBe(false);
    }
  });

  it("is the state of its canvas, made once, and asks the element for the next frame of the screen", () => {
    const { ctx, host } = fakeCanvas();
    const state = loomStateOf(ctx);
    expect(loomStateOf(ctx)).toBe(state);
    expect(loomStateOf(fakeCanvas().ctx)).not.toBe(state);
    state.repaint?.();
    expect(host.invalidate).toHaveBeenCalledTimes(1);
  });

  it("hears nothing from a canvas that has no element, and still draws", () => {
    const state = new LoomState();
    expect(() => watchLoom({}, state)).not.toThrow();
    expect(() => watchLoom({ canvas: {} }, state)).not.toThrow();
    expect(state.repaint).toBe(null);
  });
});
