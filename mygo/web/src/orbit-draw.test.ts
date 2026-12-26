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

// The orbit as it is drawn (mygo/ui/picture/orbit_test.go and orbit_story_test.go hold the desktop's to the same things): what it draws
// of a task and what it does not, what it does while it is awake and the pointer is over it or presses it, what it is at rest whatever
// touched it, the kinds of detail that it is made of, and that it asks of a canvas what a canvas takes. The tests of every mode
// (activity-draw.test.ts) hold the rest, and those of the numbers (orbit-golden.test.ts) that the two draw by the same ones.

import { afterEach, describe, expect, it } from "vitest";
import { drawActivity } from "./activity-draw";
import { activityFrame, newMemory, remember, type ActivityFrame } from "./activity-model";
import type { ActivityTexts } from "./activity-paint";
import type { Pulse } from "./awake";
import type { Size } from "./camera";
import { recordingPainter, sheetPalette, type Recording } from "./canvas-recorder";
import { parcelTitle } from "./family";
import { skyOf } from "./orbit-draw";
import { KINDS, leaveOut, type Kind } from "./orbit-sky";
import { shownParcel, type Parcel, type Pipeline } from "./scene";
import { Motions } from "./spring";
import { statusLabel } from "./task-text";

const texts: ActivityTexts = {
  stages: ["Resolve", "Download", "Verify", "Unpack", "Installed"],
  failed: "Failed",
  cancelled: "Cancelled",
  shelf: "Versions",
  percent: (percent) => percent + "%",
  queued: (count) => count + " waiting",
};

/** A task of the family of the use, as the tasks give it. */
const task = (id: number, operation: string, sdk: string, version: string, scope: Parcel["scope"], status: Parcel["status"]): Parcel => ({
  task: id,
  environment: "local",
  sdk,
  version,
  operation,
  scope,
  status,
});

const waiting = [
  task(10, "use", "nodejs", "24.11.1", "global", "queued"),
  task(11, "use", "python", "3.13.9", "project", "queued"),
  task(12, "use", "golang", "1.25.4", "global", "queued"),
];
/** Those that ended before the one that is shown, newest first, which are small in the sky. */
const earlier = [
  task(8, "use", "maven", "3.9.16", "global", "succeeded"),
  task(7, "unuse", "golang", "", "project", "failed"),
  task(6, "use", "nodejs", "22.21.1", "project", "cancelled"),
];
const running = (current: Parcel): Pipeline => ({ current, queue: waiting.slice(0, 2), ended: earlier });
const ended = (parcel: Parcel): Pipeline => ({ queue: [], ended: [parcel, ...earlier] });

/** The tasks of the sheets of the desktop (mygo/ui/picture/orbit_sheet_test.go): the use and the unuse of a version, waiting, running, and ended in each way. */
const pipelines: Record<string, Pipeline> = {
  idle: { queue: [], ended: [] },
  queued: { queue: waiting, ended: [] },
  running: running(task(9, "use", "java", "21-tem", "global", "running")),
  project: running(task(9, "use", "java", "21-tem", "project", "running")),
  unuse: running(task(9, "unuse", "java", "", "global", "running")),
  done: ended(task(9, "use", "java", "21-tem", "global", "succeeded")),
  doneProject: ended(task(9, "use", "java", "21-tem", "project", "succeeded")),
  unuseDone: ended(task(9, "unuse", "java", "", "global", "succeeded")),
  noScope: ended(task(9, "use", "java", "21-tem", undefined, "succeeded")),
  failed: ended(task(9, "use", "java", "21-tem", "global", "failed")),
  cancelled: ended(task(9, "use", "java", "21-tem", "project", "cancelled")),
};
const names = Object.keys(pipelines);
/** The tasks that do not run: nothing keeps their picture awake but a touch. */
const calm = ["idle", "queued", "done", "doneProject", "unuseDone", "noScope", "failed", "cancelled"];

const wide: Size = { w: 900, h: 300 };
const narrow: Size = { w: 340, h: 260 };
/** Over the bead that is on the right of the ring, in the picture of each size. */
const beadOf = (size: Size) => (size === wide ? { x: 450 + 118, y: 118 } : { x: 170 + 84, y: 100 });

/** What the clock of a picture says while it is touched, `at` ms into the work, with the energy given. */
const awake = (at: number, energy = 1): Pulse => ({ energy, phase: at / 1000, age: at / 1000, awake: true, touched: true });
/** What it says at rest, which is whatever the phase was when the picture came to it. */
const rest = (phase: number): Pulse => ({ energy: 0, phase, age: 100, awake: false, touched: false });

interface Options {
  /** The milliseconds since the picture learned of the pipeline, which moved to it from the start of its installation. */
  after?: number;
  still?: boolean;
  size?: Size;
  text?: number;
  pulse?: Pulse;
}

/** The frame of a pipeline at `after` ms. */
function frameOf(pipeline: Pipeline, options: Options = {}): ActivityFrame {
  const { after = 0, still = false, text = 1, pulse } = options;
  const memory = newMemory();
  const motions = new Motions(() => still);
  const shown = shownParcel(pipeline);
  remember(memory, shown, after);
  return activityFrame("orbit", pipeline, memory, motions, after, { text, still, pulse });
}

/** Draws a frame on the recording and says what it drew: its lines of the log. */
function draw(recording: Recording, pipeline: Pipeline, options: Options = {}): string[] {
  const from = recording.log.length;
  drawActivity(recording.painter, frameOf(pipeline, options), options.size ?? wide, texts);
  return recording.log.slice(from);
}

/** A picture of the orbit on a canvas that remembers its sky, which frames of 16 ms are drawn on one after the other. */
class Show {
  readonly recording: Recording;
  readonly sky;
  now = 0;

  constructor(
    public pipeline: Pipeline,
    readonly options: { theme?: "light" | "dark"; size?: Size; text?: number; step?: number } = {},
  ) {
    this.recording = recordingPainter(options.theme ?? "light");
    this.sky = skyOf(this.recording.painter.ctx);
  }

  /** The pointer is at (x, y) of the picture, over it. */
  point(x: number, y: number): void {
    [this.sky.x, this.sky.y, this.sky.set, this.sky.over] = [x, y, true, true];
  }

  /** The pointer leaves the picture, and lets go of it. */
  leave(): void {
    [this.sky.over, this.sky.down] = [false, false];
  }

  /** The installation is another one from now on. */
  become(pipeline: Pipeline): void {
    this.pipeline = pipeline;
  }

  /** Draws one frame at the energy, a step (16 ms, or the step that the picture was made with, never over the 50 of a spring) on, and says what it drew. */
  frame(energy = 1, still = false): string[] {
    this.now += this.options.step ?? 16;
    const pulse = energy > 0 ? awake(this.now, energy) : rest(this.now / 1000);
    const { theme: _, step: __, ...options } = this.options;
    return draw(this.recording, this.pipeline, { ...options, after: this.now, still, pulse: still ? undefined : pulse });
  }

  /** Draws frames up to `ms` ms after the start, and says what the last drew. */
  until(ms: number, energy = 1, still = false): string[] {
    let last: string[] = [];
    while (this.now < ms) last = this.frame(energy, still);
    return last;
  }

  /** Draws frames for `ms` ms more, and says what the last drew. */
  for(ms: number, energy = 1, still = false): string[] {
    return this.until(this.now + ms, energy, still);
  }
}

afterEach(() => leaveOut());

/** The lines of `a` that `b` has not, as many times as `a` has them over `b`. */
function added(a: string[], b: string[]): string[] {
  const counts = new Map<string, number>();
  for (const line of b) counts.set(line, (counts.get(line) ?? 0) + 1);
  const out: string[] = [];
  for (const line of a) {
    const n = counts.get(line) ?? 0;
    if (n > 0) counts.set(line, n - 1);
    else out.push(line);
  }
  return out;
}

/** How many calls two pictures do not have in common: what is in one and not in the other, the two ways. */
const apart = (a: string[], b: string[]): number => added(a, b).length + added(b, a).length;

/** The numbers of a line of the log, which is `name(a,b,c)`. */
const numbers = (line: string): number[] => line.slice(line.indexOf("(") + 1, -1).split(",").map(Number);

/** The texts that a picture of a pipeline writes, after the time that it takes to settle. */
const written = (pipeline: Pipeline, options: Options = {}): string[] => {
  const show = new Show(pipeline, options as never);
  show.for(400);
  return show.recording.texts;
};

describe("the orbit", () => {
  it.each(names)("draws the %s awake and at rest, light and dark, wide and narrow, with the pointer away, over and pressing, and no number is none", (name) => {
    for (const [size, theme] of [[wide, "light"], [narrow, "dark"]] as const) {
      for (const energy of [1, 0]) {
        for (const pointer of ["away", "over", "pressing"]) {
          const show = new Show(pipelines[name], { size, theme, text: size.w < 560 ? 1.3 : 1, step: 40 });
          const at = beadOf(size);
          if (pointer !== "away") show.point(at.x, at.y);
          if (pointer === "pressing") show.sky.down = true;
          show.for(400, energy);
          const label = `${name} ${theme} ${energy} ${pointer}`;
          expect(show.recording.calls(), label).toBeGreaterThan(60);
          expect(show.recording.missing, label).toEqual([]);
        }
      }
    }
  });

  it.each(names)("is another picture of the %s awake than at rest, with the pointer over it: what is awake twinkles, drifts and has the light of the pointer", (name) => {
    const frame = (energy: number) => {
      const show = new Show(pipelines[name], { step: 50 });
      show.point(450, 120);
      return show.for(1200, energy);
    };
    const resting = frame(0);
    for (const energy of [0.2, 0.5, 1]) expect(apart(frame(energy), resting), `${name} ${energy}`).toBeGreaterThan(200);
  });

  it("is a picture of its own in each state of a task, awake, light and dark: no two are alike, and the state of a task is told by what it draws", () => {
    for (const theme of ["light", "dark"] as const) {
      const shots = new Map<string, string[]>();
      for (const name of names) {
        const show = new Show(pipelines[name], { theme, step: 50 });
        const at = beadOf(wide);
        show.point(at.x, at.y);
        shots.set(name, show.for(1700));
      }
      // The same, at rest: waiting with nothing, which has no pointer to draw to, differs from a task that waits.
      const calm = new Show(pipelines.idle, { theme, step: 50 });
      shots.set("idle at rest", calm.for(1700, 0));
      const calmQueued = new Show(pipelines.queued, { theme, step: 50 });
      shots.set("queued at rest", calmQueued.for(1700, 0));
      const list = [...shots.entries()];
      // Two tasks that differ only in where they act differ by a ring or a frame, and a task that has none differs by those: fewer calls than those that are another state, which differ by many.
      const scopeOnly = (a: string, b: string) =>
        ["running|project", "done|noScope", "doneProject|noScope", "done|doneProject"].includes(a + "|" + b) || ["running|project", "done|noScope", "doneProject|noScope", "done|doneProject"].includes(b + "|" + a);
      let least = Infinity;
      for (let i = 0; i < list.length; i++) {
        for (let j = i + 1; j < list.length; j++) {
          const [[a, one], [b, two]] = [list[i], list[j]];
          const calls = apart(one, two);
          if (!scopeOnly(a, b)) least = Math.min(least, calls);
          expect(calls, `${theme}: ${a} and ${b}`).toBeGreaterThan(scopeOnly(a, b) ? 40 : 120);
        }
      }
      expect(least).toBeLessThan(Infinity);
    }
  }, 120_000);
});

describe("what the orbit draws of a task", () => {
  const progress = { current: 0.2, other: 0.9 };
  const base = task(9, "use", "java", "21-tem", "global", "succeeded");
  const onlyThe = (parcel: Parcel): Pipeline => (parcel.status === "running" ? { current: parcel, queue: [], ended: [] } : { queue: [], ended: [parcel] });
  /** The calls of a task at rest, after it came. */
  const shoot = (parcel: Parcel, text = false) => {
    const show = new Show(onlyThe(parcel), { step: 50 });
    const log = show.for(750);
    // The words under the ring are where the version and the status are said: they are written, and no more.
    return text ? log : log.filter((line) => !line.startsWith("fillText(") && !line.startsWith("measureText("));
  };

  it.each([
    ["Sdk", { sdk: "golang" }],
    ["Operation", { operation: "unuse" }],
    ["Status", { status: "failed" as const }],
    ["Scope", { scope: "project" as const }],
  ])("draws the %s: two tasks that differ in it only are two pictures", (field, change) => {
    const [a, b] = [shoot(base), shoot({ ...base, ...change })];
    expect(apart(a, b), String(field)).toBeGreaterThan(40);
  });

  it("says the version in the words under the ring, which are what it is given, and draws it nowhere else", () => {
    const [a, b] = [shoot(base, true), shoot({ ...base, version: "17.0.16" }, true)];
    expect(a).not.toEqual(b);
    expect(shoot(base)).toEqual(shoot({ ...base, version: "17.0.16" }));
    expect(shoot(base)).toEqual(shoot({ ...base, version: "" }));
  });

  it.each(["running", "succeeded", "failed"] as const)("does not draw what the task has not said, of a task that is %s: the environment, the folder, the stage, the progress, the line, the error and the number of the task", (status) => {
    const plain = { ...base, status };
    const changes: [string, Partial<Parcel>][] = [
      ["environment", { environment: "ssh-remote" }],
      ["target", { target: "/data/sdks" }],
      ["stage", { stage: "verify" }],
      ["progress", { progress: progress.current }],
      ["line", { line: "Now using java@21-tem." }],
      ["error", { error: "no such version" }],
      ["task", { task: 41 }],
    ];
    for (const [field, change] of changes) {
      expect(shoot({ ...plain, ...change }, true), `${field} of a task that is ${status}`).toEqual(shoot(plain, true));
    }
    // A second value of the same field.
    expect(shoot({ ...plain, progress: progress.other }, true)).toEqual(shoot({ ...plain, progress: progress.current }, true));
  });

  it("writes no word of its own: the initials of the plugins, how many wait, and what the task is and how it stands", () => {
    for (const name of names) {
      const pipeline = pipelines[name];
      const shown = shownParcel(pipeline) ?? pipeline.queue[0];
      const words = written(pipeline);
      // Where nothing is installed there is nothing to name, and no word at all.
      if (name === "idle") {
        expect(words).toEqual([]);
        continue;
      }
      const caption = parcelTitle(shown) + " · " + statusLabel(shown.status);
      for (const text of words) {
        const allowed = /^[A-Za-z]{1,2}$/.test(text) || /^\d+ waiting$/.test(text) || text === caption;
        expect(allowed, `${name}: ${text}`).toBe(true);
      }
      expect(words, name).toContain(caption);
      // The progress, the stage and the line of vfox are not said: not as a word, not as a number.
      expect(words.filter((text) => /%|Resolve|Download|Verify|Unpack|Installed/.test(text)), name).toEqual([]);
    }
  });

  it("says how many wait, as the chip of the pictures does, and the initials of those that wait and of the task", () => {
    const words = written(pipelines.running);
    expect(words).toContain("2 waiting");
    for (const initial of ["Jv", "Js", "Py"]) expect(words, initial).toContain(initial);
    expect(written(pipelines.done)).not.toContain("Jv waiting");
    expect(written(pipelines.idle)).toEqual([]);
  });

  it("cuts a name that the picture has no room for, with an ellipsis, and draws it whole where it has", () => {
    const long = { current: task(9, "use", "a-plugin-with-a-very-long-name", "1.2.3-long-flavor", "global", "running"), queue: [], ended: [] };
    expect(written(long, { size: { w: 240, h: 260 } } as never).some((text) => text.endsWith("…"))).toBe(true);
    expect(written(pipelines.running).some((text) => text.endsWith("…"))).toBe(false);
  });

  it("takes a task of an operation that it does not know for a use, and a parcel that came as JSON with no scope or with one for the same as the parcel that has it", () => {
    const wire = (parcel: Parcel) => JSON.parse(JSON.stringify(parcel)) as Parcel;
    const scoped = { ...base, scope: "project" as const };
    const bare = { ...base };
    delete bare.scope;
    expect(shoot(wire(scoped))).toEqual(shoot(scoped));
    expect(shoot(wire(bare))).toEqual(shoot({ ...base, scope: undefined }));
    // It says where the task acts, and says nothing where the task does not say.
    expect(apart(shoot(wire(scoped)), shoot(wire(bare)))).toBeGreaterThan(40);
    expect(apart(shoot({ ...base, operation: "install" }), shoot({ ...base, operation: undefined }))).toBe(0);
  });
});

describe("the orbit at rest", () => {
  it.each(calm)("is the same in the %s whatever touched it, and wherever the sky knows the pointer to be", (name) => {
    const fresh = new Show(pipelines[name]);
    fresh.now = 59000;
    const untouched = fresh.frame(0);
    const touched = new Show(pipelines[name], { step: 50 });
    touched.point(560, 118);
    touched.for(500);
    touched.sky.down = true;
    touched.for(150);
    touched.sky.down = false;
    touched.point(120, 250);
    touched.for(800);
    touched.leave();
    // The tail of the clock, in which the picture is drawn as its energy ebbs and what moved it comes home on its springs; then a minute on, at another phase of it, the picture rests.
    touched.for(5000, 0.1);
    touched.now = 59000;
    expect(touched.frame(0)).toEqual(untouched);
  }, 30_000);

  it.each(names)("is the same in the %s with less motion, at every moment and whatever the pointer does over it", (name) => {
    // A frame at `now`, still, with the pointer where it says (or nowhere), over the picture and pressing it.
    const still = (now: number, pointer?: { x: number; y: number }, pressing = false) => {
      const show = new Show(pipelines[name]);
      show.now = now - 16;
      if (pointer) show.point(pointer.x, pointer.y);
      show.sky.down = pressing;
      return show.frame(1, true);
    };
    const first = still(800);
    expect(still(800, { x: 560, y: 118 })).toEqual(first);
    expect(still(800, { x: 560, y: 118 }, true)).toEqual(first);
    expect(still(40000)).toEqual(first);
    expect(still(40000, { x: 90, y: 260 }, true)).toEqual(first);
  });

  it.each(["idle", "done"])("is the same in the %s with less motion after the pointer has touched the sky awake, as it comes to rest", (name) => {
    const calmed = new Show(pipelines[name]);
    calmed.now = 800;
    const first = calmed.frame(1, true);
    const touched = new Show(pipelines[name]);
    touched.point(560, 118);
    touched.for(600);
    touched.sky.down = true;
    touched.for(100);
    touched.now = 784;
    expect(touched.frame(1, true)).toEqual(first);
  });

  it("is more than a ring: the sky that rests has what a sky has, at the width of a wide picture and in a narrow one", () => {
    for (const size of [wide, narrow]) {
      const show = new Show(pipelines.idle, { size, theme: "dark" });
      show.now = 59000;
      const log = show.frame(0);
      // Stars and dust and clouds and rings: many discs, many gradients, and the seed in the middle.
      expect(log.filter((line) => line.startsWith("arc(")).length, `${size.w}`).toBeGreaterThan(size === wide ? 150 : 100);
      expect(log.filter((line) => line.startsWith("createRadialGradient(")).length, `${size.w}`).toBeGreaterThan(6);
    }
  });
});

describe("the pointer", () => {
  it("lights and draws what is near it: the picture differs with its place, and not where nothing moves", () => {
    const at = (x: number, y: number, still = false) => {
      const show = new Show(pipelines.running);
      show.point(x, y);
      return show.for(1000, 1, still);
    };
    const bead = beadOf(wide);
    expect(at(bead.x, bead.y)).not.toEqual(at(60, 250));
    expect(at(bead.x, bead.y)).not.toEqual(at(bead.x + 60, bead.y));
    expect(at(bead.x, bead.y, true)).toEqual(at(60, 250, true));
  });

  it("is a light on the ground that is not there before it comes, and is gone after it leaves", () => {
    // The same script, with the light left out and not: what the light adds is what a frame has over the frame without it.
    const lights = (leave: boolean) => {
      if (leave) leaveOut("pointer");
      const show = new Show(pipelines.idle, { step: 50 });
      const alone = show.for(1000);
      show.point(300, 150);
      const over = show.for(1000);
      show.leave();
      const away = show.for(5000, 0.1);
      leaveOut();
      return [alone, over, away];
    };
    const [with_, without] = [lights(false), lights(true)];
    expect(added(with_[0], without[0]).length).toBe(0);
    expect(added(with_[1], without[1]).length).toBeGreaterThan(0);
    expect(added(with_[2], without[2]).length).toBe(0);
  }, 30_000);

  it("leans the seat to it: the body of the middle is nearer the pointer on the right of it than on its left", () => {
    // The body is the first path after the shadow that the seat casts (which is drawn far off the picture, as the toolkit does).
    const body = (x: number) => {
      const show = new Show(pipelines.idle);
      show.point(x, 140);
      const log = show.for(1500);
      const shadow = log.findIndex((line) => line.startsWith("shadowOffsetX("));
      const move = log.slice(shadow).find((line) => line.startsWith("moveTo(") && numbers(line)[0] > -5000);
      expect(move).toBeDefined();
      return numbers(move!)[0];
    };
    expect(body(545) - body(355)).toBeGreaterThan(1.5);
    // And not where the pointer is far, or away.
    expect(Math.abs(body(850) - body(50))).toBeLessThan(body(545) - body(355));
  });

  it("makes a shock where it presses, which spreads and is gone within a second", () => {
    const frameAfter = (press: boolean, ms: number) => {
      const show = new Show(pipelines.idle);
      show.point(300, 150);
      show.for(500);
      if (press) show.sky.down = true;
      show.for(16);
      show.sky.down = false;
      return show.for(ms);
    };
    const pressed = frameAfter(true, 150);
    const calmed = frameAfter(false, 150);
    expect(pressed).not.toEqual(calmed);
    expect(pressed.length).toBeGreaterThan(calmed.length);
    expect(frameAfter(true, 1500)).toEqual(frameAfter(false, 1500));
  });

  it("swells the middle at a press and lets it settle", () => {
    const settle = (press: boolean, ms: number) => {
      const show = new Show(pipelines.done);
      show.point(300, 150);
      show.for(500);
      if (press) show.sky.down = true;
      show.for(16);
      show.sky.down = false;
      return show.for(ms).join("\n");
    };
    expect(settle(true, 100)).not.toBe(settle(false, 100));
    expect(settle(true, 1500)).toBe(settle(false, 1500));
  });
});

describe("what happens as a task ends", () => {
  /** A task that runs on a picture for two seconds and then ends as `to` says: the frames at the moments after its end, and the frame at rest after it. */
  function ending(from: string, to: string, moments: number[], options: { size?: Size; theme?: "light" | "dark"; step?: number } = {}) {
    const show = new Show(pipelines[from], { step: 50, ...options });
    show.for(1500);
    show.become(pipelines[to]);
    const end = show.now;
    const shots = moments.map((at) => show.until(end + at));
    show.for(6000, 0.1);
    show.now = 59000;
    return { shots, rest: show.frame(0), show };
  }

  /** A task that was over when the picture was first drawn, at the same phase of the clock. */
  const over = (to: string, options: { size?: Size; theme?: "light" | "dark" } = {}) => {
    const show = new Show(pipelines[to], options);
    show.now = 59000 - 16;
    return show.frame(0);
  };

  it.each([
    ["use", "running", "done"],
    ["project", "project", "doneProject"],
    ["unuse", "unuse", "unuseDone"],
    ["failed", "running", "failed"],
    ["cancelled", "running", "cancelled"],
  ])("rests as a task that was already over when it is drawn: the picture after the end of a %s is the picture of the task that ended", (_name, from, to) => {
    expect(ending(from, to, []).rest).toEqual(over(to));
  });

  it("plays nothing for a task that is over when it is first drawn: no flare, no bloom, and nothing that spreads", () => {
    for (const name of ["done", "doneProject", "unuseDone", "failed", "cancelled"]) {
      const frames = (kind?: Kind) => {
        if (kind) leaveOut(kind);
        const show = new Show(pipelines[name]);
        const log = show.for(400);
        leaveOut();
        return log;
      };
      for (const kind of ["flare", "bloom"] as const) expect(frames(kind), `${name} ${kind}`).toEqual(frames());
    }
  }, 30_000);

  it("is a bloom of the whole sky, scaled to where the task acted: across the width for the user, round the seat for a folder, and weaker for an unuse", () => {
    const bloomed = (from: string, to: string) => {
      const moment = (left: boolean): string[] => {
        const show = new Show(pipelines[from], { step: 20 });
        show.for(1000);
        show.become(pipelines[to]);
        const end = show.now;
        if (left) leaveOut("bloom");
        const log = show.until(end + 520);
        leaveOut();
        return log;
      };
      const extra = added(moment(false), moment(true));
      const discs = extra.filter((line) => line.startsWith("arc(")).map(numbers);
      // How strong what it adds is: the sum of the opacities of the colours that it fills with.
      const strength = extra.reduce((sum, line) => sum + Number(/^fillStyle\(rgba\(\d+,\d+,\d+,([\d.]+)\)/.exec(line)?.[1] ?? 0), 0);
      return { all: discs.length, sides: discs.filter(([x]) => Math.abs(x - 450) > 250).length, strength };
    };
    const [global, project, unuse] = [bloomed("running", "done"), bloomed("project", "doneProject"), bloomed("unuse", "unuseDone")];
    expect(global.sides).toBeGreaterThan(30);
    expect(project.sides).toBeLessThan(global.sides / 3);
    expect(project.all).toBeGreaterThan(30);
    // The unuse lets go, which is the weaker event.
    expect(unuse.strength).toBeLessThan(0.8 * global.strength);
  }, 60_000);

  it("flares and blooms as a version comes in, within the half second after its lock, and not after them", () => {
    const adds = (kind: Kind, after: number) => {
      const draws = (left: boolean): string[] => {
        const show = new Show(pipelines.running, { step: 20 });
        show.for(1000);
        show.become(pipelines.done);
        const end = show.now;
        if (left) leaveOut(kind);
        const log = show.until(end + after);
        leaveOut();
        return log;
      };
      return added(draws(false), draws(true)).length;
    };
    for (const kind of ["flare", "bloom"] as const) {
      expect(adds(kind, 100), `${kind} before the lock`).toBe(0);
      expect(adds(kind, 420), kind).toBeGreaterThan(20);
      expect(adds(kind, 1200), `${kind} after`).toBe(0);
    }
  }, 60_000);

  it("throws the bead back at a failure and shakes the middle, which a cancellation does not, and it is red in the picture of one and not of the other", () => {
    const light = sheetPalette("light").error;
    const redLines = (log: string[]) =>
      log.filter((line) => {
        const found = /^(?:fillStyle|strokeStyle)\(rgba?\((\d+),\s*(\d+),\s*(\d+)/.exec(line);
        return found && [Number(found[1]), Number(found[2]), Number(found[3])].every((c, i) => Math.abs(c - [light.r, light.g, light.b][i]) < 2);
      }).length;
    const failed = ending("running", "failed", [60, 160, 260], { step: 20 });
    const cancelled = ending("running", "cancelled", [60, 160, 260], { step: 20 });
    const [shaken, dimmed] = [apart(failed.shots[0], failed.rest), apart(cancelled.shots[0], cancelled.rest)];
    expect(shaken).toBeGreaterThan(dimmed);
    expect(apart(failed.shots[2], failed.rest)).toBeGreaterThan(40);
    expect(redLines(failed.rest)).toBeGreaterThan(20);
    expect(redLines(failed.rest)).toBeGreaterThan(3 * redLines(cancelled.rest));
  });

  it("lets a use that came in send the moons off, and lets them come home", () => {
    const moons = (after: number) => {
      const show = new Show(pipelines.running, { step: 50 });
      show.for(1500);
      show.become(pipelines.done);
      const end = show.now;
      return show.until(end + after);
    };
    const [early, late] = [moons(300), moons(5000)];
    expect(apart(early, late)).toBeGreaterThan(80);
  });
});

describe("the kinds of detail", () => {
  /** The scenes that show each kind, at the moments that they are shown. */
  const touch = (name: string) => () => {
    const show = new Show(pipelines[name], { step: 50 });
    const bead = beadOf(wide);
    show.point(bead.x, bead.y);
    show.until(1000);
    return [0, 230, 610, 970, 1530, 1790].map((at) => show.until(1000 + at));
  };
  /** A task that ends from the moment that it does: the trade of places, the flare, the bloom and the scope that spreads. */
  const event = (from: string, to: string) => () => {
    const show = new Show(pipelines[from], { step: 40 });
    show.for(1000);
    show.become(pipelines[to]);
    const end = show.now;
    return [350, 450, 560, 700, 900].map((at) => show.until(end + at));
  };
  const scenes: Record<string, () => string[][]> = {
    running: touch("running"),
    project: touch("project"),
    idle: touch("idle"),
    done: touch("done"),
    failed: touch("failed"),
    use: event("running", "done"),
    "project event": event("project", "doneProject"),
  };
  const home: Record<Kind, string> = {
    nebula: "running",
    pointer: "running",
    clouds: "running",
    stars: "running",
    glints: "running",
    dust: "running",
    rings: "running",
    moons: "running",
    beads: "running",
    track: "running",
    satellites: "running",
    echoes: "running",
    traveller: "running",
    scope: "project event",
    flare: "use",
    bloom: "use",
    halo: "running",
    corona: "done",
    seed: "idle",
  };

  it("are at least ten, each in the picture and each, but the light of the pointer, moving on a phase of its own", () => {
    expect(KINDS.length).toBeGreaterThanOrEqual(10);
    expect(Object.keys(home).sort()).toEqual([...KINDS].sort());
    // The scenes with nothing left out, which are the same for every kind that is shown by them.
    const wholes = new Map<string, string[][]>();
    const whole = (scene: string) => {
      if (!wholes.has(scene)) wholes.set(scene, scenes[scene]());
      return wholes.get(scene)!;
    };
    let moving = 0;
    for (const kind of KINDS) {
      const withKind = whole(home[kind]);
      leaveOut(kind);
      const without = scenes[home[kind]]();
      leaveOut();
      const adds = withKind.map((log, i) => added(log, without[i]));
      expect(adds.reduce((sum, lines) => sum + lines.length, 0), `${kind} adds nothing to its scene`).toBeGreaterThan(0);
      if (kind === "pointer") continue;
      // What it draws is not the same at two moments, which a phase of its own does.
      const moves = adds.some((lines, i) => i > 0 && JSON.stringify(lines) !== JSON.stringify(adds[i - 1]));
      expect(moves, `${kind} does not move between the moments of its scene`).toBe(true);
      moving++;
    }
    expect(moving).toBeGreaterThanOrEqual(10);
  }, 120_000);

  it("are left out one at a time and put back, the picture being the same once they are", () => {
    const show = (kind: Kind, leave: boolean) => {
      if (leave) leaveOut(kind);
      const log = scenes[home[kind]]();
      leaveOut();
      return log;
    };
    for (const kind of ["nebula", "bloom", "seed"] as const) {
      const whole = show(kind, false);
      expect(show(kind, true), kind).not.toEqual(whole);
      expect(show(kind, false), kind).toEqual(whole);
    }
  }, 60_000);
});

describe("the canvas", () => {
  /** A canvas that has radial gradients as a browser's has, which fails as a browser's does at a stop or a radius that is not one. */
  function withGradients(recording: Recording) {
    const gradients: { reach: number; stops: [number, string][] }[] = [];
    const ctx = recording.painter.ctx as unknown as Record<string, unknown>;
    ctx.createRadialGradient = (x0: number, y0: number, r0: number, x1: number, y1: number, r1: number) => {
      for (const value of [x0, y0, r0, x1, y1, r1]) if (!Number.isFinite(value)) throw new Error("a radial gradient of " + [x0, y0, r0, x1, y1, r1]);
      if (r0 < 0 || r1 < 0) throw new RangeError("IndexSizeError: a radius under 0");
      const gradient = {
        reach: r1,
        stops: [] as [number, string][],
        addColorStop: (at: number, color: string) => {
          if (!(at >= 0 && at <= 1)) throw new RangeError("IndexSizeError: a stop at " + at);
          if (!/^rgba?\(/.test(color)) throw new SyntaxError("not a colour: " + color);
          gradient.stops.push([at, color]);
        },
      };
      gradients.push(gradient);
      return gradient;
    };
    return gradients;
  }

  it.each(["running", "done", "failed", "idle", "unuse"])("takes the lights of the %s as gradients that a browser takes: stops in range, in order, and radii that are not negative", (name) => {
    for (const theme of ["light", "dark"] as const) {
      const show = new Show(pipelines[name], { theme });
      const gradients = withGradients(show.recording);
      const bead = beadOf(wide);
      show.point(bead.x, bead.y);
      show.for(300);
      show.sky.down = true;
      show.for(48);
      show.sky.down = false;
      show.for(200);
      expect(gradients.length, `${name} ${theme}`).toBeGreaterThan(8);
      for (const gradient of gradients) {
        expect(gradient.reach).toBeGreaterThan(0);
        expect(gradient.stops.length).toBeGreaterThanOrEqual(2);
        for (let i = 1; i < gradient.stops.length; i++) expect(gradient.stops[i][0]).toBeGreaterThanOrEqual(gradient.stops[i - 1][0]);
      }
    }
  });

  it("takes the end of a task as gradients that a browser takes, through the bloom and the flare", () => {
    for (const to of ["done", "doneProject", "unuseDone", "failed"]) {
      const from = to === "doneProject" ? "project" : to === "unuseDone" ? "unuse" : "running";
      const show = new Show(pipelines[from], { theme: "dark" });
      const gradients = withGradients(show.recording);
      show.for(1000);
      show.become(pipelines[to]);
      show.for(1200);
      expect(gradients.length, to).toBeGreaterThan(8);
      for (const gradient of gradients) expect(gradient.reach).toBeGreaterThan(0);
    }
  });

  it("is filled with the first colour of a light where it has no gradients, as a recording has", () => {
    const show = new Show(pipelines.running);
    show.for(300);
    expect(show.recording.calls()).toBeGreaterThan(100);
    expect(show.recording.missing).toEqual([]);
  });
});
