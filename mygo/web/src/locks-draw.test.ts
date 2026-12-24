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

// The locks of the web interface (locks-draw.ts and the files that follow it), which are those of the desktop (mygo/ui/picture/locks*.go)
// in another language, and the picture of the migration of the installed versions: that they draw every state of the task, that the
// work goes round while it runs and ends in its outcome, that what moves by itself moves only while the picture is awake and rests
// where it rests, that the pointer moves what is near it, on springs that go past where they stop, and that a press splashes and
// leaves no mark. locks_web_test.go holds the numbers of these functions to those of the desktop's.

import { afterEach, describe, expect, it, vi } from "vitest";
import { activityFrame, newMemory, remember, type ActivityFrame } from "./activity-model";
import { Painting, type ActivityTexts } from "./activity-paint";
import type { Pulse } from "./awake";
import type { Size } from "./camera";
import { recordingPainter } from "./canvas-recorder";
import { cycle, fleet } from "./locks-cycle";
import { drawLocksWith, prepare } from "./locks-draw";
import { HOP, KINDS, LK, LIFE, LockScene, LockState, MAX_N, leaveOut, noise, stateOf, type Kind } from "./locks-scene";
import { shownParcel, type Parcel, type Pipeline } from "./scene";
import { Motions } from "./spring";

const texts: ActivityTexts = {
  stages: ["Resolve", "Download", "Verify", "Unpack", "Installed"],
  failed: "Failed",
  cancelled: "Cancelled",
  shelf: "Versions",
  percent: (percent) => percent + "%",
  queued: (count) => count + " waiting",
};

const folder = "/data/vfox/sdks";
const reason = "rename /data/vfox/sdks/nodejs: permission denied";
const migration = (over: Partial<Parcel> = {}): Parcel => ({
  task: 9,
  operation: "migrate",
  environment: "local",
  sdk: "",
  version: "",
  target: folder,
  status: "running",
  ...over,
});
const queue = [migration({ task: 10, status: "queued", target: "/mnt/backup/vfox" }), migration({ task: 11, status: "queued", target: "/srv/vfox" })];

const pipelines: Record<string, Pipeline> = {
  empty: { queue: [], ended: [] },
  queued: { queue, ended: [] },
  running: { current: migration(), queue: [], ended: [] },
  busy: { current: migration(), queue, ended: [] },
  succeeded: { queue: [], ended: [migration({ status: "succeeded" })] },
  failed: { queue: [], ended: [migration({ status: "failed", error: reason + "\nsecond line" })] },
  cancelled: { queue: [], ended: [migration({ status: "cancelled" })] },
  history: {
    current: migration({ task: 12 }),
    queue,
    ended: [migration({ task: 8, status: "succeeded" }), migration({ task: 7, status: "failed", error: reason })],
  },
};

const wide: Size = { w: 1280, h: 300 };
const narrow: Size = { w: 360, h: 260 };

/** What the clock of the picture says: at full energy at the phase, or at rest. */
const pulse = (energy: number, phase = 0): Pulse => ({ energy, phase, age: 0, awake: energy > 0, touched: energy > 0 });

interface Options {
  /** The milliseconds since the picture learned of the pipeline. */
  after?: number;
  still?: boolean;
  size?: Size;
  theme?: "light" | "dark";
  text?: number;
  pulse?: Pulse;
}

/** The frame of a pipeline that moved to where it is from the beginning of its task, `after` ms ago. */
function frameOf(pipeline: Pipeline, options: Options = {}): ActivityFrame {
  const { after = 0, still = false, text = 1, pulse: clock } = options;
  const memory = newMemory();
  const motions = new Motions(() => still);
  const shown = shownParcel(pipeline);
  const settings = { text, still, pulse: clock };
  const frame = (at: number, from: Pipeline) => activityFrame("locks", from, memory, motions, at, settings);
  const start: Pipeline = { current: migration({ task: shown?.task ?? 9 }), queue: [], ended: [] };
  remember(memory, shown && start.current!, 0);
  frame(0, start);
  remember(memory, shown, 0);
  frame(0, pipeline);
  remember(memory, shown, after);
  return frame(after, pipeline);
}

/** Draws the locks of a pipeline as the state remembers them, in the colours of a theme. */
function draw(state: LockState, pipeline: Pipeline, options: Options = {}) {
  const { size = wide, theme = "light" } = options;
  const recording = recordingPainter(theme);
  drawLocksWith(new Painting(recording.painter, frameOf(pipeline, options), size, texts), state);
  return recording;
}

/** The scene of a frame, where nothing was drawn yet: where things stand, as the geometry says. */
function sceneOf(pipeline: Pipeline, options: Options = {}, state = new LockState()): LockScene {
  const { size = wide, theme = "light" } = options;
  return new LockScene(new Painting(recordingPainter(theme).painter, frameOf(pipeline, options), size, texts), state);
}

/** Puts the pointer where (x, y) is, over the picture. */
function pointerAt(state: LockState, x: number, y: number): void {
  state.inside = true;
  state.seen = true;
  state.x = x;
  state.y = y;
}

afterEach(() => {
  leaveOut();
  vi.restoreAllMocks();
});

describe("the locks", () => {
  it("draw each state of the task, light and dark, wide and narrow, awake and at rest, without a number that is none", () => {
    for (const [name, pipeline] of Object.entries(pipelines)) {
      for (const after of [0, 16, 400, 1000, 1700, 60000]) {
        for (const still of [false, true]) {
          for (const [size, theme] of [[wide, "light"], [narrow, "dark"]] as const) {
            const recording = draw(new LockState(), pipeline, { after, still, size, theme, text: size.w < 560 ? 1.3 : 1, pulse: pulse(still ? 0 : 1, after / 1000) });
            expect(recording.calls(), `${name} ${after}`).toBeGreaterThan(300);
            expect(recording.missing, name).toEqual([]);
          }
        }
      }
    }
  });

  it("draw a picture smaller than their words", () => {
    for (const pipeline of Object.values(pipelines)) {
      expect(draw(new LockState(), pipeline, { size: { w: 200, h: 140 }, text: 1.3, after: 400, pulse: pulse(1, 0.4) }).missing).toEqual([]);
    }
  });

  it("read differently in each state: empty, queued, running, succeeded, failed, cancelled and, an old task, at rest", () => {
    const state = (name: string, energy: number, after = 60000) => draw(new LockState(), pipelines[name], { after, pulse: pulse(energy, 7.3) }).log.join("\n");
    const logs = [
      state("empty", 1),
      state("queued", 1),
      state("running", 1),
      state("busy", 1),
      state("succeeded", 1),
      state("failed", 1),
      state("cancelled", 1),
      state("succeeded", 0),
      state("failed", 0),
      state("cancelled", 0),
    ];
    expect(new Set(logs).size).toBe(logs.length);
  });

  it("say only what the picture has: how the task stands, how many wait, the folder, and what vfox said of a failure", () => {
    const written = (name: string, options: Options = {}) => draw(new LockState(), pipelines[name], { after: 60000, pulse: pulse(1, 3.1), ...options }).texts.sort();
    expect(written("empty")).toEqual([]);
    expect(written("queued")).toEqual(["2 waiting"]);
    expect(written("running")).toEqual([folder, "Running"].sort());
    expect(written("busy")).toEqual(["2 waiting", "Running", folder].sort());
    expect(written("succeeded")).toEqual([folder, "Done"].sort());
    expect(written("cancelled")).toEqual([folder, "Cancelled"].sort());
    const failed = written("failed");
    expect(failed).toContain("Failed");
    expect(failed).toContain(folder);
    // Where it failed, the first line of what vfox said is data, in the ground under the water, and the second is not written.
    expect(failed).toContain(reason);
    expect(failed.some((text) => text.includes("second line"))).toBe(false);
    // No line of the installation, no stage and no percentage is written: the picture does not know how far the versions have come.
    for (const name of Object.keys(pipelines)) {
      for (const text of written(name)) expect(text, name).not.toMatch(/%|Resolve|Download|Verify|Unpack|Installed|Versions/);
    }
  });

  it("cut a folder that is longer than their room in its middle, and keep its end, which says which folder it is", () => {
    const long = "/home/someone/a-very-long-folder-name/with/many/parts/that/go/on/and/on/vfox-sdks";
    const pipeline: Pipeline = { current: migration({ target: long }), queue: [], ended: [] };
    for (const size of [wide, narrow, { w: 240, h: 260 }]) {
      const written = draw(new LockState(), pipeline, { size, after: 60000, pulse: pulse(1, 2), text: size.w < 560 ? 1.3 : 1 }).texts;
      const folderText = written.find((text) => text.includes("…"));
      expect(folderText, String(size.w)).toBeDefined();
      expect(long.startsWith(folderText!.split("…")[0])).toBe(true);
      expect(long.endsWith(folderText!.split("…")[1])).toBe(true);
    }
  });

  it("go round while the task runs: the work is a cycle of the phase of the clock, and the same at the same phase", () => {
    const at = (phase: number, size: Size) => {
      const l = sceneOf(pipelines.running, { size, text: size.w < 560 ? 1.3 : 1 });
      prepare(l);
      cycle(l, phase);
      fleet(l);
      return JSON.stringify({ fill: l.cyc.fill, open: l.cyc.open, flights: l.cyc.boat, poses: l.poses.slice(0, l.boats).map((pose) => ({ ...pose })) });
    };
    for (const [size, chambers] of [[wide, MAX_N], [narrow, MAX_N - 1]] as const) {
      const lap = (chambers + 2) * HOP;
      // The cycle repeats where a lap is over, and every moment of the lap is not the one before it.
      expect(at(1.3, size)).toEqual(at(1.3 + lap, size));
      const frames = new Set<string>();
      for (let phase = 0; phase < lap; phase += 0.3) frames.add(at(phase, size));
      expect(frames.size, String(size.w)).toBeGreaterThan(lap / 0.3 - 2);
      // And one hop later is another moment of the work.
      expect(at(1.3, size)).not.toEqual(at(1.3 + HOP, size));
    }
  });

  it("move by themselves while the picture is awake, and by the phase of the clock: each detail at a pace of its own", () => {
    const at = (phase: number) => draw(new LockState(), pipelines.running, { after: 60000, pulse: pulse(1, phase) }).log.join("\n");
    expect(at(1.3)).not.toEqual(at(1.6));
    // The same phase is the same picture, whenever it is drawn.
    expect(at(2.4)).toEqual(at(2.4));
    const swayed: [number, number][] = [];
    const real = LockScene.prototype.sway;
    vi.spyOn(LockScene.prototype, "sway").mockImplementation(function (this: LockScene, amplitude, hz, offset) {
      swayed.push([hz, offset]);
      return real.call(this, amplitude, hz, offset);
    });
    at(1);
    const rates = new Set(swayed.map(([hz]) => hz.toFixed(6)));
    const phases = new Set(swayed.map(([hz, offset]) => hz.toFixed(6) + "/" + offset.toFixed(6)));
    expect(rates.size).toBeGreaterThanOrEqual(25);
    expect(phases.size).toBeGreaterThanOrEqual(30);
  });

  it("rest where the picture rests, the same whatever the phase, and with less motion", () => {
    for (const name of ["succeeded", "failed", "cancelled", "queued", "empty"]) {
      const at = (phase: number, options: Options = {}) => draw(new LockState(), pipelines[name], { after: 60000, ...options, pulse: pulse(0, phase) }).log.join("\n");
      expect(at(0), name).toEqual(at(123.456));
      expect(at(0), name).toEqual(at(5, { still: true }));
    }
    // With less motion, nothing moves even where the clock says that the picture is awake.
    const still = (phase: number) => draw(new LockState(), pipelines.history, { after: 60000, still: true, pulse: pulse(1, phase) }).log.join("\n");
    expect(still(0.5)).toEqual(still(3.5));
  });

  it("end where the task ended: the work that went round rests as an old task does, and the picture of a task that ends is its outcome", () => {
    for (const name of ["succeeded", "failed", "cancelled"]) {
      const state = new LockState();
      // The work goes round, and the task ends: the springs move to the outcome, and the clock settles and the picture rests.
      for (let i = 0; i < 24; i++) draw(state, pipelines.running, { after: 3000 + i * 33, pulse: pulse(1, 3 + i * 0.033) });
      for (let i = 0; i < 8; i++) draw(state, pipelines[name], { after: 3800 + i * 33, pulse: pulse(1, 3.8 + i * 0.033) });
      const ended = draw(state, pipelines[name], { after: 60000, pulse: pulse(0, 20) }).log.join("\n");
      const fresh = draw(new LockState(), pipelines[name], { after: 60000, pulse: pulse(0, 20) }).log.join("\n");
      expect(ended, name).toEqual(fresh);
    }
  });

  it("are, at rest, the same whatever touched them: the pointer, a press, the places that they were done in", () => {
    const quiet = draw(new LockState(), pipelines.succeeded, { after: 60000, pulse: pulse(0, 4) }).log.join("\n");
    const played = new LockState();
    for (let i = 0; i < 90; i++) {
      pointerAt(played, 60 + i * 12, 60 + (i % 5) * 40);
      if (i === 40) {
        played.pressX = 600;
        played.pressY = 200;
        played.pressed = true;
      }
      draw(played, pipelines.succeeded, { after: 3000 + i * 33, pulse: pulse(1, 3 + i * 0.033) });
    }
    // The pointer left, and the picture rests: what it knocked and rang is where it rests, and what it remembered is forgotten.
    played.inside = false;
    const after = draw(played, pipelines.succeeded, { after: 60000, pulse: pulse(0, 11) }).log.join("\n");
    expect(after).toEqual(quiet);
    expect(played.drops.every((drop) => !drop.live)).toBe(true);
    expect(played.v.every((spring) => spring.v === 0)).toBe(true);
  });
});

describe("the small details", () => {
  // Each kind of detail is in the picture: the picture that leaves it out is another. They are drawn where they show: in the work,
  // at night, with the pointer over the picture, and where the task ended.
  const scenes: [string, Options, boolean][] = [
    ["running", { after: 60000, pulse: pulse(1, 3.7) }, true],
    ["busy", { after: 60000, theme: "dark", pulse: pulse(1, 5.2) }, true],
    ["succeeded", { after: 600, pulse: pulse(1, 0.6) }, false],
    ["failed", { after: 60000, theme: "dark", size: narrow, text: 1.3, pulse: pulse(1, 2.2) }, false],
  ];
  const all = (off?: Kind) => {
    leaveOut(off);
    try {
      return scenes.map(([name, options, touched]) => {
        const state = new LockState();
        if (touched) pointerAt(state, 640, 200);
        return draw(state, pipelines[name], options).log.join("\n");
      });
    } finally {
      leaveOut();
    }
  };

  it("are at least ten kinds, each with a name and a bit of its own", () => {
    expect(KINDS.length).toBeGreaterThanOrEqual(10);
    expect(new Set(KINDS).size).toBe(KINDS.length);
  });

  const drawn = all();
  it.each(KINDS)("have %s in the picture: the picture is another where it is left out", (kind) => {
    const without = all(kind);
    expect(
      without.some((log, i) => log !== drawn[i]),
      kind,
    ).toBe(true);
  });
});

describe("the pointer", () => {
  /** The frames of a pointer at (x, y) that goes on for `frames` frames, 33 ms apart, from the second after the picture appeared. */
  function play(state: LockState, x: number, y: number, frames: number, from = 3000, pipeline = pipelines.running) {
    for (let i = 0; i < frames; i++) {
      pointerAt(state, x, y);
      draw(state, pipeline, { after: from + i * 33, pulse: pulse(1, from / 1000 + i * 0.033) });
    }
  }

  it("leans the reeds that it comes to away from itself, and they come back as it leaves", () => {
    const state = new LockState();
    const l = sceneOf(pipelines.running);
    const [x] = l.reedAt(1);
    // The clump of reeds by the second tower, with the pointer on the left of it, near the water.
    play(state, x - 20, l.g.floor - 30, 40);
    expect(state.v[LK.reed + 1].x).toBeGreaterThan(5);
    // The reeds of the clumps that it is not near stay where they are.
    expect(Math.abs(state.v[LK.reed + 5].x)).toBeLessThan(0.5);
    state.inside = false;
    for (let i = 0; i < 90; i++) draw(state, pipelines.running, { after: 4400 + i * 33, pulse: pulse(1, 4.4 + i * 0.033) });
    expect(state.v[LK.reed + 1].x).toBe(0);
  });

  it("makes the water ring where it passes, in the water that it is over only", () => {
    const l = sceneOf(pipelines.running);
    const state = new LockState();
    play(state, l.g.spot[1], l.g.floor - 20, 10);
    expect(state.drops.some((drop) => drop.live)).toBe(true);
    // Above the water of the locks it makes none.
    const above = new LockState();
    play(above, l.g.spot[1], 8, 10);
    expect(above.drops.some((drop) => drop.live)).toBe(false);
  });

  it("lights the lamps that it is near, and a bird hops as it comes to it", () => {
    const l = sceneOf(pipelines.running);
    const [lx, ly] = l.lampAt(1);
    const state = new LockState();
    play(state, lx, ly, 3);
    const scene = sceneOf(pipelines.running, { after: 3000, pulse: pulse(1, 3) }, state);
    prepare(scene);
    expect(state.v[LK.lamp + 1].x).toBeGreaterThan(state.v[LK.lamp + 3].x);
    expect(scene.lamp[1]).toBeGreaterThan(scene.lamp[3]);
    // A bird of the first tower of a gate hops when the pointer comes within reach of it.
    const hopping = new LockState();
    play(hopping, 100, 250, 3);
    const [bx, by] = l.birdAt(1);
    let highest = 0;
    for (let i = 0; i < 20; i++) {
      pointerAt(hopping, bx, by);
      draw(hopping, pipelines.running, { after: 3100 + i * 33, pulse: pulse(1, 3.1 + i * 0.033) });
      highest = Math.max(highest, Math.abs(hopping.v[LK.bird + 1].x));
    }
    expect(highest).toBeGreaterThan(1);
  });

  it("leans the far hills and brings its light and the insect to it, and takes them back as it leaves", () => {
    const state = new LockState();
    play(state, 1000, 100, 30);
    expect(state.v[LK.parX].x).toBeGreaterThan(0.4);
    expect(state.v[LK.glow].x).toBeGreaterThan(0.9);
    expect(Math.abs(state.v[LK.wispX].x)).toBeGreaterThan(50);
    state.inside = false;
    for (let i = 0; i < 90; i++) draw(state, pipelines.running, { after: 4400 + i * 33, pulse: pulse(1, 4.4 + i * 0.033) });
    expect(state.v[LK.parX].x).toBe(0);
    expect(state.v[LK.glow].x).toBe(0);
  });

  it("is something that a press answers: it splashes, knocks and dips, on springs that go past where they stop and come back", () => {
    const l = sceneOf(pipelines.running);
    const [x] = l.reedAt(2);
    const state = new LockState();
    pointerAt(state, 100, 200);
    draw(state, pipelines.running, { after: 3000, pulse: pulse(1, 3) });
    pointerAt(state, x - 20, l.g.floor - 30);
    state.pressX = x - 20;
    state.pressY = l.g.floor - 30;
    state.pressed = true;
    const series: number[] = [];
    const drops: boolean[] = [];
    for (let i = 0; i < 60; i++) {
      draw(state, pipelines.running, { after: 3033 + i * 16, pulse: pulse(1, 3.033 + i * 0.016) });
      series.push(state.v[LK.reed + 2].x);
      drops.push(state.drops.some((drop) => drop.live && drop.splash));
    }
    // The reeds are pushed away from the press (to the right, as it is on their left), by the pointer that comes to them and by the
    // knock of the press, which takes them past where the pointer holds them, and they settle there.
    const holds = series[series.length - 1];
    expect(holds).toBeGreaterThan(10);
    expect(Math.max(...series)).toBeGreaterThan(holds + 1);
    expect(series.indexOf(Math.max(...series))).toBeLessThan(series.length / 2);
    // The splash was made in the water that it landed in, and ends within its life.
    expect(drops.some(Boolean)).toBe(true);
    const later = 3000 + 60 * 16 + (LIFE + 0.2) * 1000;
    pointerAt(state, 100, 8);
    draw(state, pipelines.running, { after: later, pulse: pulse(1, later / 1000) });
    expect(state.drops.some((drop) => drop.live)).toBe(false);
  });

  it("is something that a press shows: the frame after it is another, wherever in the picture it lands", () => {
    const l = sceneOf(pipelines.running);
    for (const x of [60, 400, 640, 900, 1220]) {
      const quiet = new LockState();
      pointerAt(quiet, x, l.g.floor - 40);
      draw(quiet, pipelines.running, { after: 3000, pulse: pulse(1, 3) });
      const pressed = new LockState();
      pointerAt(pressed, x, l.g.floor - 40);
      draw(pressed, pipelines.running, { after: 3000, pulse: pulse(1, 3) });
      for (const state of [quiet, pressed]) pointerAt(state, x, l.g.floor - 40);
      pressed.pressX = x;
      pressed.pressY = l.g.floor - 40;
      pressed.pressed = true;
      const a = draw(quiet, pipelines.running, { after: 3050, pulse: pulse(1, 3.05) }).log.join("\n");
      const b = draw(pressed, pipelines.running, { after: 3050, pulse: pulse(1, 3.05) }).log.join("\n");
      expect(b, String(x)).not.toEqual(a);
    }
  });

  it("remembers nothing, and moves nothing, with less motion", () => {
    const state = new LockState();
    for (let i = 0; i < 10; i++) {
      pointerAt(state, 262, 235);
      state.pressed = true;
      state.pressX = 262;
      state.pressY = 235;
      draw(state, pipelines.running, { after: 3000 + i * 33, still: true, pulse: pulse(1, 3 + i * 0.033) });
    }
    expect(state.v.every((spring) => spring.v === 0)).toBe(true);
    expect(state.drops.some((drop) => drop.live)).toBe(false);
    expect(state.moving).toBe(false);
  });
});

describe("what the locks remember", () => {
  it("is the memory of a picture: one for each canvas, which is let go of with it", () => {
    const a = recordingPainter("light").painter;
    const b = recordingPainter("light").painter;
    expect(stateOf(a)).toBe(stateOf(a));
    expect(stateOf(a)).not.toBe(stateOf(b));
  });

  it("scatters by the numbers of the desktop", () => {
    // The values that the desktop's lockNoise gives (locks_web_test.go holds them to it).
    for (const [i, salt, want] of [
      [0, 0, 0.6132445931],
      [1, 40, 0.580024302],
      [2, 41, 0.6867862344],
      [3, 72, 0.6882638931],
      [17, 73, 0.9535136223],
      [131, 20, 0.9686223269],
      [5, 24, 0.1679103971],
      [100, 13, 0.1854695082],
      [7, 92, 0.0281165838],
      [999, 39, 0.8613495827],
      [12345, 87, 0.8882089853],
      [6, 50, 0.4420087934],
      [4, 85, 0.5305251479],
      [9, 18, 0.1600162387],
    ] as const) {
      expect(noise(i, salt)).toBeCloseTo(want, 9);
    }
  });

  it("number their springs without a gap, and their kinds of detail by the bits of a word", () => {
    expect(LK.count).toBe(56);
    expect(KINDS.length).toBeLessThanOrEqual(31);
  });

  it("ask for no timer and no frame of their own", () => {
    const timeout = vi.spyOn(globalThis, "setTimeout");
    const interval = vi.spyOn(globalThis, "setInterval");
    const state = new LockState();
    for (let i = 0; i < 20; i++) {
      pointerAt(state, 300 + i * 20, 200);
      draw(state, pipelines.history, { after: 3000 + i * 33, pulse: pulse(1, 3 + i * 0.033) });
    }
    expect(timeout).not.toHaveBeenCalled();
    expect(interval).not.toHaveBeenCalled();
  });

  it("know the day from the night by the colours of the page", () => {
    const night = (theme: "light" | "dark") => sceneOf(pipelines.running, { theme }).night;
    expect(night("light")).toBe(false);
    expect(night("dark")).toBe(true);
  });
});
