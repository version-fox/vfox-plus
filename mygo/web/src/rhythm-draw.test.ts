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

// The scene of the rhythm (mygo/ui/picture/rhythm_test.go, which these hold the page to): the stage that stands between the sides of the
// picture, a picture at rest that is the same whatever touched it, the end of a piece that is played and is over within its time, the
// parts that each move while it is awake, what the pointer and a press do, what each state looks like, and that the picture draws what
// the parcel said and nothing that it did not.

import { readdirSync, readFileSync } from "node:fs";
import { afterEach, describe, expect, it } from "vitest";
import { activityFrame, newMemory, moves, NOTE_FALL, remember, type ActivityFrame } from "./activity-model";
import { initial } from "./dom";
import { Painting } from "./activity-paint";
import { drawActivity } from "./activity-draw";
import type { Pulse } from "./awake";
import { recordingPainter, sheetPalette, type Recording } from "./canvas-recorder";
import type { Size } from "./camera";
import { css, type Color } from "./color";
import type { TaskStatus } from "./api";
import { air, sparks } from "./rhythm-air";
import { backdrop, barHeight, curtains, floor, rig, speakers } from "./rhythm-backdrop";
import { ambientNotes, header } from "./rhythm-draw";
import { cardAt, Hall, KINDS, laneParts, leaveOut, NOTE_LIFE, padNear, stageGeometry, STORY, storyIcon, storyOfStatus, type Kind, type RhythmTexts } from "./rhythm-hall";
import { conduct, lanes } from "./rhythm-lanes";
import { memoryOf } from "./rhythm-memory";
import { BURST, newRhythmBar, PADS, WAITING_GROOVE, WAVES } from "./rhythm-motion";
import { shownParcel, type Parcel, type Pipeline } from "./scene";
import { Motions } from "./spring";

const texts: RhythmTexts = {
  stages: ["Resolve", "Download", "Verify", "Unpack", "Installed"],
  failed: "Failed",
  cancelled: "Cancelled",
  shelf: "Versions",
  percent: (percent) => percent + "%",
  queued: (count) => count + " waiting",
  status: { queued: "Waiting", running: "Removing", done: "Removed", failed: "Failed", cancelled: "Cancelled" },
};

/** A removal of a version: what the page knows of it is the plugin, the version, how it stands, the last line and the error. */
const removal = (over: Partial<Parcel> = {}): Parcel => ({ task: 9, operation: "uninstall", environment: "local", sdk: "java", version: "21-tem", status: "running", ...over });

const waits = [removal({ task: 10, sdk: "nodejs", version: "24.11.1", status: "queued" }), removal({ task: 11, sdk: "python", version: "3.13.9", status: "queued" })];
const before = [
  removal({ task: 8, sdk: "maven", version: "3.9.9", status: "succeeded", line: "Uninstalled maven@3.9.9 successfully!" }),
  removal({ task: 7, sdk: "golang", version: "1.24.0", status: "failed", error: "golang@1.24.0 is not installed" }),
  removal({ task: 6, sdk: "rust", version: "1.80.0", status: "cancelled" }),
];

/** The pipeline of the removals where the one that is shown ended as `status` says (it is the task 9 that ran). */
const ended = (status: TaskStatus, over: Partial<Parcel> = {}): Pipeline => ({
  queue: waits,
  ended: [removal({ status, ...(status === "failed" ? { error: "java@21-tem is not installed" } : {}), ...over }), ...before],
});

const pipelines: Record<string, Pipeline> = {
  running: { current: removal({ line: "Uninstalling java@21-tem..." }), queue: waits, ended: before },
  waiting: { queue: waits, ended: [] },
  done: ended("succeeded", { line: "Uninstalled java@21-tem successfully!" }),
  failed: ended("failed"),
  cancelled: ended("cancelled"),
};
const restNames = ["waiting", "done", "failed", "cancelled"] as const;

const wide: Size = { w: 1280, h: 300 };
const narrow: Size = { w: 360, h: 300 };
const small: Size = { w: 200, h: 140 };

/** The clock of a picture that is awake, at a phase, and of one that rests, where the phase that it stopped at is no matter. */
const awake = (phase: number, energy = 1): Pulse => ({ energy, phase, age: 0, awake: energy > 0, touched: energy > 0 });
const resting: Pulse = { energy: 0, phase: 3.7, age: 5, awake: false, touched: false };

/** A call with the numbers that it has to a thousandth of a pixel: two paintings that differ by less are the same picture. */
const calm = (call: string): string => call.replace(/-?\d+\.\d{4,}(?:e-?\d+)?/g, (n) => String(+(+n).toFixed(3) + 0));

/** The calls that two logs do not share, wherever in the order they are, and how many times more one has them than the other. */
function difference(a: readonly string[], b: readonly string[]): Map<string, number> {
  const counts = new Map<string, number>();
  for (const call of a) counts.set(calm(call), (counts.get(calm(call)) ?? 0) + 1);
  for (const call of b) counts.set(calm(call), (counts.get(calm(call)) ?? 0) - 1);
  for (const [call, count] of counts) if (count === 0) counts.delete(call);
  return counts;
}

/** How many calls of one log the other has not. */
function apart(a: readonly string[], b: readonly string[]): number {
  let n = 0;
  for (const count of difference(a, b).values()) n += Math.abs(count);
  return n;
}

/** A few of the calls that two logs do not share, to say what a picture that should be the same is not. */
function sample(a: readonly string[], b: readonly string[], most = 6): string {
  return [...difference(a, b)]
    .slice(0, most)
    .map(([call, count]) => `${count > 0 ? "+" : "-"}${Math.abs(count)} ${call.slice(0, 90)}`)
    .join(" | ");
}

interface Options {
  still?: boolean;
  size?: Size;
  theme?: "light" | "dark";
  text?: number;
}

const layers = { backdrop, rig, curtains, speakers, lanes, air, conduct, floor, sparks, header } as const;
type Layer = keyof typeof layers;

/**
 * A rhythm that draws on one canvas, frame after frame, as a picture of the page does: what it remembers (when the removal began and
 * ended, the touches, the phase that a piece ended at) is kept from one frame to the next. A frame between two that are looked at only
 * steps what the picture remembers (`step`), as a frame that draws does.
 */
class Scene {
  readonly recording: Recording;
  readonly size: Size;
  private readonly memory = newMemory();
  private readonly motions: Motions;
  private shown: Parcel | null;
  private readonly options: { still: boolean; text: number };
  /** The time of the last frame, which `rest` goes on from. */
  at = 0;

  constructor(
    public pipeline: Pipeline,
    options: Options = {},
  ) {
    this.recording = recordingPainter(options.theme ?? "light");
    this.size = options.size ?? wide;
    this.options = { still: options.still ?? false, text: options.text ?? 1 };
    this.motions = new Motions(() => this.options.still);
    this.shown = shownParcel(pipeline);
    remember(this.memory, this.shown, 0);
    activityFrame("rhythm", pipeline, this.memory, this.motions, 0, this.options);
  }

  /** What the picture remembers of the pointer and of what touched it. */
  get touch() {
    return memoryOf(this.recording.painter.ctx);
  }

  /** The page learns, at `now`, that the removals stand as `to` says: the frame at `now` is the first that sees it. */
  go(to: Pipeline, now: number): void {
    this.pipeline = to;
    this.shown = shownParcel(to);
    this.hall(now, awake(now / 1000));
  }

  frame(now: number, pulse: Pulse): ActivityFrame {
    remember(this.memory, this.shown, now);
    this.at = now;
    return activityFrame("rhythm", this.pipeline, this.memory, this.motions, now, { ...this.options, pulse });
  }

  /** The hall of the frame at `now`, which has stepped what the picture remembers. */
  hall(now: number, pulse: Pulse): Hall {
    return new Hall(new Painting(this.recording.painter, this.frame(now, pulse), this.size, texts), this.touch);
  }

  /** Steps what the picture remembers through frames that come every `every` ms from where it was to `now`, awake as the pulse that `pulseAt` says. */
  run(now: number, pulseAt: (now: number) => Pulse = (at) => awake(at / 1000), every = 16): void {
    for (let at = this.at + every; at < now; at += every) this.hall(at, pulseAt(at));
  }

  /** Lets the picture come to rest by `now`: its clock has gone to sleep, and what is left is steady, as the frames of a window that was not touched for long are. */
  rest(now: number): void {
    this.run(Math.min(now, this.at + 3000), (at) => awake(at / 1000, 0.5));
    for (let at = this.at + 4000; at < now; at += 4000) this.hall(at, resting);
  }

  /** The calls that `draw` makes on the canvas. */
  calls(draw: () => void): string[] {
    const from = this.recording.log.length;
    draw();
    return this.recording.log.slice(from);
  }

  /** The calls of a whole frame of the picture. */
  whole(now: number, pulse: Pulse): string[] {
    const frame = this.frame(now, pulse);
    return this.calls(() => drawActivity(this.recording.painter, frame, this.size, texts));
  }

  /** The texts that a whole frame writes. */
  written(now: number, pulse: Pulse): string[] {
    const from = this.recording.texts.length;
    this.whole(now, pulse);
    return this.recording.texts.slice(from);
  }

  /** The calls of one layer of the stage of a frame. */
  layer(name: Layer, now: number, pulse: Pulse): string[] {
    const hall = this.hall(now, pulse);
    return this.calls(() => layers[name](hall));
  }
}

/** A picture that was drawn long ago and has come to rest, and whose frame at `now` is the one that a window shows. */
const rested = (pipeline: Pipeline, now = 30_000, options: Options = {}): { scene: Scene; log: string[] } => {
  const scene = new Scene(pipeline, options);
  scene.hall(0, awake(0));
  scene.rest(now);
  return { scene, log: scene.whole(now, resting) };
};

afterEach(() => leaveOut(null));

describe("the stage", () => {
  it("stands within the picture at every size that it is shown in: the lane that plays in the middle, the short lanes at its sides, the pads and the ladder in the lane", () => {
    for (const w of [300, 360, 480, 640, 800, 1000, 1280, 1600, 1920]) {
      for (const h of [240, 260, 300, 340]) {
        for (const text of [1, 1.3]) {
          const g = stageGeometry({ w, h }, text);
          const l = laneParts(g);
          const where = `${w}x${h} at text ${text}`;
          const inside = (what: string, box: { x: number; y: number; w: number; h: number }, room: { x: number; y: number; w: number; h: number }) => {
            expect(box.x, `${where}: ${what}`).toBeGreaterThanOrEqual(room.x - 0.01);
            expect(box.y, `${where}: ${what}`).toBeGreaterThanOrEqual(room.y - 0.01);
            expect(box.x + box.w, `${where}: ${what}`).toBeLessThanOrEqual(room.x + room.w + 0.01);
            expect(box.y + box.h, `${where}: ${what}`).toBeLessThanOrEqual(room.y + room.h + 0.01);
          };
          expect(Math.abs(g.main.x + g.main.w / 2 - g.cx), `${where}: the lane that plays is in the middle`).toBeLessThan(0.01);
          inside("the lane that plays", g.main, { x: g.curtain, y: g.head, w: w - 2 * g.curtain, h: g.foot - g.head });
          expect(g.sides, where).toBeGreaterThanOrEqual(1);
          expect(g.sides, where).toBeLessThanOrEqual(3);
          for (const side of [0, 1]) {
            for (let j = 0; j < g.sides; j++) {
              const card = cardAt(g, side, j);
              inside("a short lane", card, { x: 0, y: 0, w, h });
              expect(card.x < g.main.x + g.main.w && card.x + card.w > g.main.x, `${where}: the short lane ${j} of side ${side} is over the lane that plays`).toBe(false);
              if (w >= 600) inside("a short lane", card, { x: g.curtain + g.speaker, y: g.head, w: w - 2 * (g.curtain + g.speaker), h: g.foot - g.head });
            }
          }
          expect(w >= 1000, `${where}: the speakers are ${g.speaker} wide`).toBe(g.speaker > 0);
          expect(g.lamps % 2, where).toBe(1);
          expect(g.lamps, where).toBeGreaterThanOrEqual(3);
          expect(g.lamps, where).toBeLessThanOrEqual(9);
          expect(g.bars, where).toBeGreaterThanOrEqual(8);
          l.pads.forEach((pad, i) => {
            inside("a pad", pad, g.main);
            if (i > 0) expect(pad.x, `${where}: pad ${i} is over the one before`).toBeGreaterThanOrEqual(l.pads[i - 1].x + l.pads[i - 1].w);
          });
          inside("the ladder of lights", l.ladder, g.main);
          expect(l.ladder.y + l.ladder.h, `${where}: the ladder reaches the pads`).toBeLessThanOrEqual(l.pads[0].y);
          expect(l.segments, where).toBeGreaterThanOrEqual(3);
          inside("the conductor", { x: l.conductor.x - l.size / 2, y: l.conductor.y - l.size / 2, w: l.size, h: l.size }, g.main);
          expect(l.conductor.y + l.size / 2, `${where}: the conductor stands over the ladder of lights`).toBeLessThanOrEqual(l.ladder.y);
        }
      }
    }
  });

  it("has the numbers of the desktop (mygo/ui/picture, RhythmStageOf) in pictures of 1280, 900 and 360 by 300 and of 360 by 300 with larger text", () => {
    const near = (got: number, want: number, what: string) => expect(Math.abs(got - want), `${what}: ${got} is not ${want}`).toBeLessThan(2e-3);
    const cases: [Size, number, Record<string, number[]>][] = [
      [wide, 1, { whole: [40, 272, 232, 640, 54, 88, 3, 90, 9], main: [534, 64, 212, 205], card: [84, 94.3, 12, 171.68], ladder: [548, 141.35, 184, 78.95], conductor: [640, 101.675, 55.35, 11], pads: [546, 230.3, 42.5, 28.7, 691.5] }],
      [{ w: 900, h: 300 }, 1, { whole: [40, 272, 232, 450, 40.5, 0, 3, 87, 7], main: [373.5, 64, 153, 205], card: [63, 94.3, 9, 171.68], ladder: [387.5, 141.35, 125, 78.95], conductor: [450, 101.675, 55.35, 11], pads: [385.5, 230.3, 27.75, 28.7, 486.75] }],
      [narrow, 1, { whole: [40, 272, 232, 180, 16.2, 0, 1, 39, 3], main: [116, 64, 128, 205], card: [46, 94.3, 6, 171.68], ladder: [130, 141.35, 100, 78.95], conductor: [180, 101.675, 55.35, 11], pads: [128, 230.3, 21.5, 28.7, 210.5] }],
      [narrow, 1.3, { whole: [52, 266.6, 214.6, 180, 16.2, 0, 1, 39, 3], main: [116, 76, 128, 187.6], card: [46, 86.296, 6, 158.804], ladder: [130, 148.652, 100, 68.684], conductor: [180, 111.326, 50.652, 10], pads: [128, 227.336, 21.5, 26.264, 210.5] }],
    ];
    for (const [size, text, want] of cases) {
      const g = stageGeometry(size, text);
      const l = laneParts(g);
      const where = `${size.w}x${size.h} at text ${text}`;
      const got: Record<string, number[]> = {
        whole: [g.head, g.foot, g.high, g.cx, g.curtain, g.speaker, g.sides, g.bars, g.lamps],
        main: [g.main.x, g.main.y, g.main.w, g.main.h],
        card: [g.cardW, g.cardH, g.gap, g.maxBar],
        ladder: [l.ladder.x, l.ladder.y, l.ladder.w, l.ladder.h],
        conductor: [l.conductor.x, l.conductor.y, l.size, l.segments],
        pads: [l.pads[0].x, l.pads[0].y, l.pads[0].w, l.pads[0].h, l.pads[PADS - 1].x],
      };
      for (const [name, numbers] of Object.entries(want)) numbers.forEach((n, i) => near(got[name][i], n, `${where}: ${name}[${i}]`));
    }
    expect(laneParts(stageGeometry(wide, 1)).pads).toHaveLength(PADS);
  });

  it("finds the pad that stands nearest to a place, and the nearest pad for a place far beside them", () => {
    const l = laneParts(stageGeometry(wide, 1));
    l.pads.forEach((pad, i) => expect(padNear(l, pad.x + pad.w * 0.8)).toBe(i));
    expect([padNear(l, -1000), padNear(l, 1e6)]).toEqual([0, PADS - 1]);
  });
});

describe("the notes that rise by themselves", () => {
  const frame = (name: string, over: Partial<ActivityFrame>): ActivityFrame => ({ ...new Scene(pipelines[name]).frame(5000, awake(1)), ...over });
  const since = 2000;

  it("rise in pairs every 650 ms while a removal runs, the second a third of the way after the first, and go on rising for as long as a note lives", () => {
    const notes = ambientNotes(frame("running", { since, now: since + 5000 }));
    expect(notes.length).toBeGreaterThan(2);
    notes.forEach((note, i) => {
      const age = since + 5000 - note.born;
      expect(age).toBeGreaterThanOrEqual(0);
      expect(age).toBeLessThanOrEqual(NOTE_LIFE + 650);
      expect(note.lane).toBe(i % 2);
      if (i % 2 === 1) expect(note.born - notes[i - 1].born).toBeCloseTo(650 / 3, 6);
      if (i > 1 && i % 2 === 0) expect(note.born - notes[i - 2].born).toBe(650);
    });
  });

  it("go by the clock for a removal that began before the picture was drawn", () => {
    expect(ambientNotes(frame("running", { since: null, now: 5000 })).length).toBeGreaterThan(0);
  });

  it("are none where a removal waits or nothing is there, and none where it ended before the picture was drawn", () => {
    expect(ambientNotes(frame("waiting", { since, now: since + 5000 }))).toEqual([]);
    for (const name of ["done", "failed", "cancelled"]) expect(ambientNotes(frame(name, { since, ended: null, now: since + 3500 })), name).toEqual([]);
  });

  it("go on rising after the end for as long as they were born before it, and no more are born", () => {
    for (const name of ["done", "failed", "cancelled"]) {
      const end = since + 3000;
      const base = { since, ended: end };
      const after = ambientNotes(frame(name, { ...base, now: end + 500 }));
      expect(after.length, name).toBeGreaterThan(0);
      for (const note of after) expect(note.born, name).toBeLessThanOrEqual(end);
      // A note is drawn for as long as it lives, and no longer; those that rose before the end are the last ones.
      const later = ambientNotes(frame(name, { ...base, now: end + NOTE_LIFE + 50 }));
      expect(Math.max(...later.map((note) => note.born)), name).toBeLessThanOrEqual(end);
      expect(later.filter((note) => end + NOTE_LIFE + 50 - note.born < NOTE_LIFE), name).toEqual([]);
    }
  });

  it("are a few where they are with less motion, 225, 450 and 675 ms old, and none where nothing runs", () => {
    const still = ambientNotes(frame("running", { still: true, since, now: since + 5000 }));
    expect(still.map((note) => (since + 5000 - note.born) / NOTE_FALL)).toEqual([0.25, 0.5, 0.75]);
    expect(ambientNotes(frame("failed", { still: true, since, ended: since + 1000, now: since + 2000 }))).toEqual([]);
  });

  it("are no more than the frame keeps, whatever the time", () => {
    expect(ambientNotes(frame("running", { since, now: since + 1000 * 3600_000 })).length).toBeLessThanOrEqual(24);
  });
});

describe("the picture at rest", () => {
  /** A picture that appeared, was touched in every way and was left alone: by the pointer over it, a press on a pad, and its leaving. */
  const touched = (name: string) => {
    const scene = new Scene(pipelines[name]);
    scene.hall(0, awake(0));
    const l = laneParts(stageGeometry(wide, 1));
    scene.touch.point(l.pads[1].x + l.pads[1].w / 2, l.pads[1].y);
    scene.run(1000);
    scene.touch.holding = true;
    scene.run(1300);
    scene.touch.holding = false;
    scene.run(2400);
    scene.touch.leave();
    scene.run(8000, (now) => awake(now / 1000, Math.max(0, 1 - (now - 2400) / 5000)));
    scene.rest(30_000);
    return scene;
  };

  it.each(restNames)("is the same whatever touched it, the %s", (name) => {
    const want = rested(pipelines[name]).log;
    const got = touched(name).whole(30_000, resting);
    expect(apart(got, want), sample(got, want)).toBe(0);
  });

  it.each(["done", "failed", "cancelled"])("is the same for a removal that ran and ended before it, the %s", (name) => {
    const want = rested(pipelines[name]).log;
    const ran = new Scene(pipelines.running);
    ran.hall(0, awake(0));
    ran.run(3000);
    ran.touch.point(300, 120);
    ran.run(3500);
    ran.go(pipelines[name], 3500);
    ran.run(3900);
    ran.touch.leave();
    ran.run(8000, (now) => awake(now / 1000, Math.max(0, 1 - (now - 3900) / 4000)));
    ran.rest(30_000);
    const got = ran.whole(30_000, resting);
    expect(apart(got, want), sample(got, want)).toBe(0);
  });

  it.each(restNames)("is the same whenever it is drawn and from the phase that the clock stopped at, the %s", (name) => {
    const at = (now: number, phase: number) => {
      const scene = new Scene(pipelines[name]);
      scene.hall(0, awake(0));
      scene.rest(now);
      return scene.whole(now, { ...resting, phase });
    };
    const [a, b] = [at(60_000, 1), at(90_000, 7.3)];
    expect(apart(a, b), sample(a, b)).toBe(0);
  });

  it("is the same at every moment with less motion, whatever the pointer does", () => {
    for (const name of ["running", ...restNames]) {
      const at = (now: number, touch: boolean) => {
        const scene = new Scene(pipelines[name], { still: true });
        if (touch) {
          scene.touch.point(200, 100);
          scene.touch.holding = true;
        }
        return scene.whole(now, { ...resting, phase: now / 1000 });
      };
      const [a, b] = [at(100, false), at(45_678, true)];
      expect(apart(a, b), name + ": " + sample(a, b)).toBe(0);
    }
  });

  it("asks for no frame at rest, with less motion or without it", () => {
    for (const name of restNames) {
      expect(moves(new Scene(pipelines[name]).frame(30_000, resting)), name).toBe(false);
      expect(moves(new Scene(pipelines[name], { still: true }).frame(30_000, resting)), name).toBe(false);
    }
  });
});

describe("the states", () => {
  const names = ["running", "done", "failed", "cancelled", "waiting"] as const;
  const logs = () =>
    Object.fromEntries(
      names.map((name) => {
        if (name === "running") {
          const scene = new Scene(pipelines.running);
          scene.hall(0, awake(0));
          scene.run(2500);
          return [name, scene.whole(2500, awake(2.5))];
        }
        return [name, rested(pipelines[name]).log];
      }),
    ) as Record<(typeof names)[number], string[]>;

  it("read at a glance: each is a picture of its own, which differs from the others in far more than a glow or a letter", () => {
    const all = logs();
    names.forEach((a, i) =>
      names.slice(i + 1).forEach((b) => {
        const n = apart(all[a], all[b]);
        // A twentieth of what a frame draws: far more than the colour of a lamp or the initial of a plugin.
        expect(n, `${a} and ${b} differ in ${n} of ${all[a].length} calls`).toBeGreaterThan(all[a].length / 20);
      }),
    );
  });

  it("read at a glance: red where the removal failed, the tertiary colour where it succeeded, and neither where it waits", () => {
    const cs = sheetPalette("light");
    const uses = (color: Color, log: string[]) => {
      const prefix = css(color).replace(/[\d.]+\)$/, "");
      return log.filter((call) => call.startsWith("fillStyle(" + prefix) || call.startsWith("strokeStyle(" + prefix)).length;
    };
    const all = logs();
    const count = (color: Color) => Object.fromEntries(names.map((name) => [name, uses(color, all[name])])) as Record<(typeof names)[number], number>;
    const red = count(cs.error);
    const tertiary = count(cs.tertiary);
    // Another removal that ended stands beside the one that plays and failed, so there is some red in every state that has it; the one that failed has the most.
    expect(red.failed, JSON.stringify(red)).toBeGreaterThan(2 * Math.max(red.running, red.done, red.cancelled, red.waiting));
    expect(tertiary.done, JSON.stringify(tertiary)).toBeGreaterThan(2 * Math.max(tertiary.failed, tertiary.cancelled, tertiary.waiting));
  });

  it("write how the removal stands, in the words of the page, and how many wait", () => {
    const words = (name: string) => rested(pipelines[name]).scene.recording.texts;
    expect(words("done")).toContain("Removed");
    expect(words("failed")).toEqual(expect.arrayContaining(["Failed", "java@21-tem is not installed"]));
    expect(words("cancelled")).toContain("Cancelled");
    expect(words("waiting")).toContain("Waiting");
    for (const name of names) expect(words(name === "running" ? "waiting" : name), name).toContain("2 waiting");
    const running = new Scene(pipelines.running);
    running.hall(0, awake(0));
    expect(running.written(2500, awake(2.5))).toEqual(expect.arrayContaining(["Removing", "java 21-tem", "Uninstalling java@21-tem..."]));
  });

  it("keep the five icons of the stories apart, and the interface has them", () => {
    const icons = [STORY.run, STORY.done, STORY.fail, STORY.cancel, STORY.queued].map((story) => storyIcon(story));
    expect(new Set(icons).size).toBe(5);
    for (const [status, story] of [
      ["running", STORY.run],
      ["succeeded", STORY.done],
      ["failed", STORY.fail],
      ["cancelled", STORY.cancel],
      ["queued", STORY.queued],
      ["", STORY.queued],
      ["unheard of", STORY.queued],
    ] as const) {
      expect(storyOfStatus(status), status).toBe(story);
    }
  });
});

describe("the end of the piece", () => {
  /** The picture of a removal that runs and ends as `to` says, `after` ms after the end. */
  const endedAfter = (name: string, after: number): string[] => {
    const scene = new Scene(pipelines.running);
    scene.hall(0, awake(0));
    scene.run(2500);
    scene.go(pipelines[name], 2500);
    scene.run(2500 + after);
    return scene.whole(2500 + after, awake((2500 + after) / 1000));
  };
  const rest = (name: string): string[] => rested(pipelines[name]).log;

  it.each(["done", "failed", "cancelled"])("is played, and is not one moment: the last chord, the sour note and the pause each have a beginning, a middle and a rest, which differ, the %s", (name) => {
    const finished = rest(name);
    const stops = [100, 350, 700, 1200];
    const shots = stops.map((after) => endedAfter(name, after));
    const left = shots.map((shot) => apart(shot, finished));
    // The end is not yet the rest after 1.2 s of it: the groove still dances by the clock that is awake, and the end is nearer to the rest than it began.
    left.forEach((n, i) => expect(n, `${name}: ${stops[i]} ms after the end differs from the rest in ${n} of ${finished.length} calls`).toBeGreaterThan(40));
    shots.slice(1).forEach((shot, i) => expect(apart(shots[i], shot), `${name}: ${stops[i]} and ${stops[i + 1]} ms after the end`).toBeGreaterThan(40));
    expect(left[3], `${name}: ${left.join(", ")}`).toBeLessThan(left[0]);
  });

  it.each(["done", "failed", "cancelled"])("is over within 3.2 s, when the clock is at rest, and nearly so within 2.4 s: nothing of it is left but what the end is, the %s", (name) => {
    const finished = rest(name);
    const after = (ms: number) => {
      const scene = new Scene(pipelines.running);
      scene.hall(0, awake(0));
      scene.run(2500);
      scene.go(pipelines[name], 2500);
      scene.run(2500 + ms);
      // The clock is at rest by then: the tail is past, and nothing moves by it.
      return scene.whole(2500 + ms, resting);
    };
    const [late, early] = [after(3200), after(2400)];
    expect(apart(late, finished), name + ": " + sample(late, finished)).toBe(0);
    // The speakers of a failure rattle for three seconds and fade, and the rest is over by 2.4 s: a few calls of the whole frame.
    expect(apart(early, finished), name + ": " + sample(early, finished)).toBeLessThan(finished.length / 50);
  });

  it("begins as a removal ends, and is a picture of the end that it ended in: the same removal that ended in another way ends in another picture", () => {
    for (const after of [100, 350, 700]) {
      const [done, failed, cancelled] = ["done", "failed", "cancelled"].map((name) => endedAfter(name, after));
      expect(apart(done, failed), `${after} ms`).toBeGreaterThan(100);
      expect(apart(failed, cancelled), `${after} ms`).toBeGreaterThan(100);
      expect(apart(done, cancelled), `${after} ms`).toBeGreaterThan(100);
    }
  });

  it("holds the bars of a failure and a cancel where they were as they ended, and lets the bars of a success sink at once", () => {
    const scene = new Scene(pipelines.running);
    scene.hall(0, awake(0));
    scene.run(2500);
    const bars = (name: string, after: number) => {
      const s = new Scene(pipelines.running);
      s.hall(0, awake(0));
      s.run(2500);
      s.go(pipelines[name], 2500);
      s.run(2500 + after);
      return s.layer("backdrop", 2500 + after, awake((2500 + after) / 1000, 0));
    };
    // With the groove at rest at its phase, a removal that ended well already sinks at 300 ms and one that failed has not yet moved.
    const sinks = apart(bars("done", 50), bars("done", 450));
    const holds = apart(bars("failed", 50), bars("failed", 250));
    expect(sinks).toBeGreaterThan(holds);
  });
});

describe("what the picture draws of the parcel", () => {
  // The spec of a family as a host makes it: the parcel as it is, with its stage and its progress, which the rhythm does not know.
  const base = (): Pipeline => ({
    queue: [removal({ task: 22, sdk: "nodejs", version: "22.1.0", status: "queued" })],
    ended: [
      removal({ task: 21, sdk: "maven", version: "3.9.9", status: "succeeded", line: "Uninstalled maven@3.9.9 successfully!" }),
      removal({ task: 20, sdk: "golang", version: "1.24.0", status: "failed", error: "golang@1.24.0 is not installed" }),
    ],
  });
  const shown = (mutate?: (p: Pipeline) => void): string[] => {
    const p = base();
    mutate?.(p);
    return rested(p).log;
  };

  it("is what the parcel said: the plugin, the version, how it stands, the line, and the same of the others that ended and wait", () => {
    const want = shown();
    const drawn: Record<string, (p: Pipeline) => void> = {
      "the plugin of the removal that plays": (p) => void (p.ended[0].sdk = "ruby"),
      "its version": (p) => void (p.ended[0].version = "3.9.10"),
      "how it stands": (p) => void (p.ended[0].status = "cancelled"),
      "the last line that vfox said": (p) => void (p.ended[0].line = "Uninstalled"),
      "the plugin of a removal that ended": (p) => void (p.ended[1].sdk = "ruby"),
      "the version of a removal that ended": (p) => void (p.ended[1].version = "1.24.1"),
      "how a removal that ended stands": (p) => void (p.ended[1].status = "succeeded"),
      "the plugin of a removal that waits": (p) => void (p.queue[0].sdk = "python"),
      "the version of a removal that waits": (p) => void (p.queue[0].version = "22.1.1"),
      "a second removal that waits": (p) => void p.queue.push(removal({ task: 23, sdk: "rust", version: "1.80", status: "queued" })),
      "a removal that ended earlier": (p) => void p.ended.push(removal({ task: 19, sdk: "zig", version: "0.13", status: "succeeded" })),
      "that the removal that plays failed": (p) => {
        p.ended[0].status = "failed";
        p.ended[0].error = "maven@3.9.9 is not installed";
      },
      "that the removal that plays runs": (p) => {
        p.current = { ...p.ended[0], status: "running" };
        p.ended = p.ended.slice(1);
      },
    };
    for (const [name, mutate] of Object.entries(drawn)) {
      const n = apart(want, shown(mutate));
      expect(n, `the picture does not draw ${name}: ${n} calls differ`).toBeGreaterThanOrEqual(2);
    }
  });

  it("is the same picture where only what the picture does not draw differs: the task, the environment, the target, the scope, the stage, the progress and what the others said", () => {
    const want = shown();
    const undrawn: Record<string, (p: Pipeline) => void> = {
      "the task": (p) => {
        p.ended[0].task = 91;
        p.ended[1].task = 92;
        p.queue[0].task = 93;
      },
      "the environment": (p) => {
        p.ended[0].environment = "wsl";
        p.queue[0].environment = "wsl";
      },
      "the target": (p) => void (p.ended[0].target = "/data/sdks"),
      "the scope": (p) => void (p.ended[0].scope = "global"),
      "the stage": (p) => {
        p.ended[0].stage = "download";
        p.ended[1].stage = "verify";
      },
      "the progress": (p) => {
        p.ended[0].progress = 0.5;
        p.ended[1].progress = 0.5;
      },
      "an error of a removal that did not fail": (p) => void (p.ended[0].error = "something that vfox did not say"),
      "what a removal that ended said last": (p) => {
        p.ended[1].line = "another line";
        p.ended[1].error = "another error";
      },
      "what a removal that waits said": (p) => {
        p.queue[0].line = "waiting";
        p.queue[0].error = "never";
      },
    };
    for (const [name, mutate] of Object.entries(undrawn)) {
      const got = shown(mutate);
      expect(apart(want, got), `the picture draws ${name}, which it does not know: ${sample(want, got)}`).toBe(0);
    }
  });

  it("draws the error of a removal that failed in the place of the line", () => {
    const failed = (error: string) => shown((p) => void Object.assign(p.ended[0], { status: "failed", error }));
    expect(apart(failed("maven@3.9.9 is not installed"), failed("something else"))).toBeGreaterThanOrEqual(2);
  });

  it("draws no percentage, no stage and no word of the installation, whatever the parcel says", () => {
    const parcel = removal({ stage: "download", progress: 0.42, line: "Downloading... 42%" });
    for (const [name, pipeline] of [
      ["a removal that runs with a stage and a progress", { current: parcel, queue: waits, ended: before }],
      ["one that ended with them", ended("succeeded", { stage: "done", progress: 1 })],
    ] as const) {
      const scene = new Scene(pipeline);
      scene.hall(0, awake(0));
      const words = scene.written(2500, awake(2.5));
      for (const word of [...texts.stages, "42%", "100%"]) {
        // The line that vfox said is its own, and a plugin and version are data; the picture says neither a stage nor a progress.
        expect(words.filter((w) => w === word), `${name}: ${word}`).toEqual([]);
      }
      expect(words.some((w) => /\d+%$/.test(w) && !w.includes("...")), name).toBe(false);
    }
  });

  it("writes only data and the words of the page: the plugin, the version, the line, the error, how it stands and the chip of those that wait", () => {
    for (const [name, pipeline] of Object.entries(pipelines)) {
      for (const size of [wide, narrow]) {
        const scene = new Scene(pipeline, { size });
        scene.hall(0, awake(0));
        const all: Parcel[] = [...(pipeline.current ? [pipeline.current] : []), ...pipeline.queue, ...pipeline.ended];
        const allowed = new Set<string>([
          ...Object.values(texts.status ?? {}),
          texts.failed,
          texts.cancelled,
          texts.queued(pipeline.queue.length),
          ...all.flatMap((p) => [p.sdk, p.version, `${p.sdk} ${p.version}`, initial(p.sdk), p.line ?? "", p.error ?? ""]),
        ]);
        for (const word of scene.written(2500, awake(2.5))) {
          // A text that does not fit is cut with an ellipsis: what is left of it is the beginning of what was said.
          const cut = word.endsWith("…") ? word.slice(0, -1) : word;
          expect([...allowed].some((text) => text === word || (cut.length >= 3 && text.startsWith(cut))), `${name} at ${size.w}: "${word}" is not what the parcel or the page said`).toBe(true);
        }
      }
    }
  });

  it("has no literal word in its source: every call that writes a text takes it from what the parcel and the page said", () => {
    const folder = new URL(".", import.meta.url);
    const files = readdirSync(folder).filter((file) => /^rhythm-.*\.ts$/.test(file) && !file.endsWith(".test.ts"));
    expect(files.length).toBeGreaterThanOrEqual(6);
    let checked = 0;
    for (const file of files) {
      const source = readFileSync(new URL(file, folder), "utf8");
      // A call that writes a text takes it as its first argument: label, say, mono, fit and text.
      for (const call of source.matchAll(/\b(?:h|p|this\.p|this)\.(label|say|mono|fit|text)\(\s*([^,)\n]*)/g)) {
        checked++;
        expect(call[2], `${file} writes the word ${call[2]} of its own`).not.toMatch(/^["'`]/);
      }
    }
    expect(checked).toBeGreaterThanOrEqual(8);
  });
});

/** The moments that a kind of detail shows in: a removal that runs for a while, one that ended and is at rest, and a press on a pad of one that runs. */
function moment(name: "running" | "done" | "pressed"): string[] {
  const scene = new Scene(pipelines.running);
  scene.hall(0, awake(0));
  scene.run(2500);
  switch (name) {
    case "running":
      return scene.whole(2500, awake(2.5));
    case "pressed": {
      const l = laneParts(stageGeometry(wide, 1));
      scene.touch.point(l.pads[1].x + l.pads[1].w / 2, l.pads[1].y);
      scene.run(2600);
      scene.touch.holding = true;
      scene.run(2730);
      return scene.whole(2730, awake(2.73));
    }
  }
  scene.go(pipelines.done, 2500);
  scene.rest(30_000);
  return scene.whole(30_000, resting);
}

describe("the details of the stage", () => {
  const moments: Record<Kind, "running" | "done" | "pressed"> = {
    wash: "running",
    afterglow: "done",
    staff: "done",
    skyline: "running",
    caps: "running",
    reflections: "running",
    truss: "running",
    beams: "running",
    pools: "running",
    curtains: "running",
    speakers: "running",
    cards: "running",
    ladders: "running",
    pads: "running",
    lamps: "running",
    conductor: "running",
    baton: "running",
    rest: "done",
    notes: "running",
    motes: "running",
    sparks: "pressed",
    footlights: "running",
    leds: "running",
  };

  it("are at least ten kinds, and each of them is tested", () => {
    expect(KINDS.length).toBeGreaterThanOrEqual(10);
    expect(Object.keys(moments).sort()).toEqual([...KINDS].sort());
  });

  it("are each drawn: with a kind of detail left out by itself, the picture of the moment that shows it is not the same", () => {
    const full = { running: moment("running"), done: moment("done"), pressed: moment("pressed") };
    for (const kind of KINDS) {
      leaveOut(kind);
      const left = moment(moments[kind]);
      leaveOut(null);
      const n = apart(full[moments[kind]], left);
      expect(n, `the picture is the same without its ${kind} (${moments[kind]}): ${n} calls differ`).toBeGreaterThanOrEqual(2);
    }
  });
});

describe("what moves while the picture is awake", () => {
  const parts: Layer[] = ["backdrop", "rig", "speakers", "lanes", "air", "conduct"];

  it.each(parts)("moves the %s by the phase while it is awake, and lies still at rest, whatever the phase was", (layer) => {
    const at = (pulse: Pulse) => {
      const scene = new Scene(pipelines.running);
      scene.hall(0, awake(0));
      scene.run(30_000 - 16, () => awake(1), 4000);
      return scene.layer(layer, 30_000, pulse);
    };
    expect(apart(at(awake(3.7)), at(awake(4.3))), `${layer} awake`).toBeGreaterThan(0);
    const [first, second] = [at({ ...resting, phase: 3.7 }), at({ ...resting, phase: 9.1 })];
    expect(apart(first, second), `${layer} at rest: ${sample(first, second)}`).toBe(0);
    // As far as its energy lets it: half of the energy is not the whole of it.
    expect(apart(at(awake(3.7, 0.5)), at(awake(3.7, 1))), `${layer} at half`).toBeGreaterThan(0);
  });

  it("moves in the picture as a whole by the phase, and draws a picture with energy at least as full as one without it", () => {
    const at = (phase: number) => {
      const scene = new Scene(pipelines.running);
      scene.hall(0, awake(0));
      return scene.whole(5000, awake(phase));
    };
    expect(apart(at(2), at(2))).toBe(0);
    expect(apart(at(2), at(2.4))).toBeGreaterThan(20);
    const calls = (energy: number) => {
      const scene = new Scene(pipelines.running);
      scene.hall(0, awake(0));
      return scene.whole(30_000, awake(2, energy)).length;
    };
    expect(calls(0)).toBeGreaterThan(0);
    expect(calls(1)).toBeGreaterThanOrEqual(calls(0));
  });
});

describe("a stage that waits", () => {
  it("keeps a share of the groove while a removal only waits: its bars murmur where those of a removal that runs dance", () => {
    const stage = (name: string) => {
      const scene = new Scene(pipelines[name]);
      scene.hall(0, awake(0));
      scene.run(5000);
      return scene;
    };
    // Eight seconds of phases at full energy, as the picture that is touched is awake: how far the same bar swings in each.
    const swing = (name: string) => {
      const scene = stage(name);
      const bar = newRhythmBar(40, 106);
      const heights = Array.from({ length: 160 }, (_, i) => barHeight(scene.hall(5000, awake(5 + i * 0.05)), bar, 640));
      return Math.max(...heights) - Math.min(...heights);
    };
    expect(stage("running").hall(5000, awake(5)).st.live).toBe(1);
    expect(stage("waiting").hall(5000, awake(5)).st.live).toBeCloseTo(WAITING_GROOVE, 6);
    const [runs, waits] = [swing("running"), swing("waiting")];
    expect(waits).toBeGreaterThan(0.02);
    expect(waits).toBeCloseTo(WAITING_GROOVE * runs, 2);
    expect(waits).toBeLessThan(0.5 * runs);
    // A piece that ended well keeps the whole of the groove that it had: only what waits is quiet.
    expect(stage("done").hall(5000, awake(5)).st.live).toBe(1);
  });
});

describe("what the pointer does", () => {
  /** The picture of a removal with the pointer over it at (x, y): it came at 3 s and the frame that is looked at is 1.5 s after, when the wave of its coming is over. */
  const settled = (name: string, x: number | null, y = 150) => {
    const scene = new Scene(pipelines[name]);
    scene.hall(0, awake(0));
    scene.run(3000);
    if (x !== null) scene.touch.point(x, y);
    scene.run(4500);
    return scene;
  };

  it("lifts the bars near it, and lights the short lane that it is over, as far as the picture is awake and not at rest", () => {
    const g = stageGeometry(wide, 1);
    const at = (x: number | null, pulse: Pulse) => {
      const scene = settled("running", x, g.foot - 20);
      return scene.layer("backdrop", 4500, pulse);
    };
    const near = g.curtain + g.speaker + 30;
    expect(apart(at(near, awake(4.5)), at(null, awake(4.5)))).toBeGreaterThan(0);
    expect(apart(at(near, awake(4.5)), at(1280 - near, awake(4.5)))).toBeGreaterThan(0);
    expect(apart(at(near, { ...resting }), at(null, { ...resting }))).toBe(0);
    // The short lane that it is over is lit, and the other is not.
    const card = cardAt(g, 0, 0);
    const lit = (x: number | null) => settled("running", x, card.y + card.h / 2).layer("lanes", 3500, awake(3.5));
    expect(apart(lit(card.x + card.w / 2), lit(1280 - card.x - card.w / 2))).toBeGreaterThan(20);
  });

  it("has the conductor look at it: to the left of the picture and to the right of it, and the other way", () => {
    const look = (x: number) => settled("running", x).hall(4500, awake(4.5)).st.look;
    expect(look(60)).toBeLessThan(0);
    expect(look(1220)).toBeGreaterThan(0);
    expect(Math.abs(look(60) + look(1220))).toBeLessThan(1e-9);
    const drawn = (x: number) => {
      const scene = settled("running", x);
      return scene.layer("conduct", 4500, awake(4.5));
    };
    expect(apart(drawn(60), drawn(1220))).toBeGreaterThan(4);
    // A removal that waits has its conductor look as well, and one that is cancelled does as well.
    for (const name of ["waiting", "cancelled"]) expect(settled(name, 60).hall(4500, awake(4.5)).st.look, name).toBeLessThan(0);
  });

  it("sends a wave along the pads from the one nearest to it as it comes over the picture, and one of its own as it presses", () => {
    const scene = new Scene(pipelines.running);
    scene.hall(0, awake(0));
    scene.run(3000);
    const l = laneParts(stageGeometry(wide, 1));
    scene.touch.point(l.pads[0].x + 10, l.pads[0].y);
    const over = scene.hall(3100, awake(3.1));
    expect(scene.touch.overPad).toBe(0);
    expect(over.st.hits.some((hit) => hit.pad === 0 && hit.strength === WAVES.hover.strength)).toBe(true);
    scene.touch.holding = true;
    const pressed = scene.hall(3160, awake(3.16));
    expect(scene.touch.pressPad).toBe(0);
    const press = pressed.st.hits.filter((hit) => hit.strength === WAVES.press.strength);
    expect(press.length).toBeGreaterThan(0);
    expect(press.every((hit) => hit.sparks)).toBe(true);
    // The pads go down within 100 ms of the press, past where a pad stood once it comes back.
    expect(scene.hall(3230, awake(3.23)).st.dip.some((d) => d > 0.2)).toBe(true);
  });

  it("goes out from the pad that is nearest to the pointer, so that the pads near it answer first and the far end of the row answers after the wave has gone across", () => {
    const l = laneParts(stageGeometry(wide, 1));
    for (const pad of [0, PADS - 1]) {
      const scene = new Scene(pipelines.cancelled);
      scene.hall(0, awake(0));
      scene.rest(30_000);
      scene.touch.point(l.pads[pad].x + l.pads[pad].w / 2, l.pads[pad].y + 4);
      scene.run(31_500);
      scene.touch.holding = true;
      const far = pad === 0 ? PADS - 1 : 0;
      const first = scene.hall(31_550, awake(31.55));
      expect(scene.touch.pressPad).toBe(pad);
      const pressed = (hall: Hall, i: number) => hall.st.hits.some((hit) => hit.pad === i && hit.strength === WAVES.press.strength);
      expect(pressed(first, pad), `pad ${pad} within 50 ms`).toBe(true);
      expect(pressed(first, far), `pad ${far} within 50 ms`).toBe(false);
      expect(pressed(scene.hall(31_800, awake(31.8)), far), `pad ${far} within 300 ms`).toBe(true);
    }
  });

  it("goes out from the pad in the middle where it is not known where the pointer is", () => {
    const scene = new Scene(pipelines.running);
    scene.hall(0, awake(0));
    scene.touch.hovering = true;
    scene.hall(100, awake(0.1));
    expect(scene.touch.overPad).toBe(Math.trunc(PADS / 2));
  });

  it("is forgotten as it leaves", () => {
    const scene = new Scene(pipelines.running);
    scene.touch.point(300, 100);
    scene.hall(0, awake(0));
    scene.touch.leave();
    const hall = scene.hall(50, awake(0.05));
    expect([hall.st.near, scene.touch.seen]).toEqual([0, false]);
  });

  it("moves the pads at once on a press, and the picture is the one that it was after the press is over and the clock is at rest", () => {
    const l = laneParts(stageGeometry(wide, 1));
    const scene = new Scene(pipelines.done);
    scene.hall(0, awake(0));
    scene.rest(30_000);
    const quiet = scene.whole(30_000, resting);
    scene.touch.point(l.pads[1].x + l.pads[1].w / 2, l.pads[1].y);
    scene.touch.holding = true;
    scene.run(30_100, (now) => awake(now / 1000));
    const during = scene.layer("lanes", 30_100, awake(30.1));
    expect(apart(during, scene.calls(() => undefined))).toBeGreaterThan(0);
    const [pads] = [scene.hall(30_100, awake(30.1)).st.dip];
    expect(Math.max(...pads)).toBeGreaterThan(0.2);
    scene.run(30_400, (now) => awake(now / 1000));
    scene.touch.holding = false;
    scene.touch.leave();
    scene.run(37_000, (now) => awake(now / 1000, Math.max(0, 1 - (now - 30_400) / 5000)));
    scene.rest(60_000);
    const after = scene.whole(60_000, resting);
    expect(apart(after, quiet), sample(after, quiet)).toBe(0);
  });
});

describe("what a hit does", () => {
  it("plays the entrance as the picture appears, which is over within a burst and the width of the pads", () => {
    const scene = new Scene(pipelines.running);
    scene.hall(0, awake(0));
    const mid = scene.hall(150, awake(0.15)).st.hits.filter((hit) => hit.strength === WAVES.entrance.strength);
    expect(mid.length).toBeGreaterThan(1);
    expect(mid.every((hit) => !hit.sparks)).toBe(true);
    // The wave goes out from the middle pad: the farthest pad is the one that it reaches last.
    const over = Math.max(Math.trunc(PADS / 2), PADS - 1 - Math.trunc(PADS / 2)) * WAVES.entrance.step + BURST + 10;
    expect(scene.hall(over, awake(over / 1000)).st.hits.filter((hit) => hit.strength === WAVES.entrance.strength)).toEqual([]);
  });

  it("plays the entrance again where the picture was away", () => {
    const scene = new Scene(pipelines.running);
    scene.hall(0, awake(0));
    scene.hall(20_000, resting);
    const hits = scene.hall(20_150, awake(20.15)).st.hits.filter((hit) => hit.strength === WAVES.entrance.strength);
    expect(hits.length).toBeGreaterThan(1);
  });

  it("throws sparks where a note of what vfox said lands, and the sparks are drawn", () => {
    const scene = new Scene(pipelines.running);
    scene.hall(0, awake(0));
    scene.run(3000);
    // A line that vfox said at 3 s: the frame that sees it makes a note, which lands on a pad for as long as a hit lasts.
    scene.go({ ...pipelines.running, current: removal({ line: "Uninstalling java@21-tem... 50%" }) }, 3000);
    const hall = scene.hall(3200, awake(3.2));
    const said = hall.st.hits.filter((hit) => hit.strength === 1);
    expect(said.length).toBeGreaterThan(0);
    expect(said.every((hit) => hit.sparks && hit.since > 0)).toBe(true);
    const log = scene.calls(() => sparks(hall));
    expect(log.filter((call) => call.startsWith("fill(")).length).toBeGreaterThan(5);
  });

  it("blooms the pads across the lane as a removal succeeds, and stutters the beat on the last pad as one fails", () => {
    const done = new Scene(pipelines.running);
    done.hall(0, awake(0));
    done.run(2500);
    done.go(pipelines.done, 2500);
    const success = done.hall(2620, awake(2.62)).st.hits.filter((hit) => hit.strength === WAVES.success.strength);
    expect(success.map((hit) => hit.pad).sort()).toEqual([0, 1]);
    // The wave of a success is a wave of light, not of sparks.
    expect(success.every((hit) => !hit.sparks)).toBe(true);
    const failed = new Scene(pipelines.running);
    failed.hall(0, awake(0));
    failed.run(2500);
    failed.go(pipelines.failed, 2500);
    const stutter = [0.9, 0.6, 0.35];
    const strengths = (after: number) =>
      failed
        .hall(2500 + after, awake((2500 + after) / 1000))
        .st.hits.filter((hit) => !hit.sparks && hit.pad === PADS - 1 && stutter.includes(hit.strength))
        .map((hit) => hit.strength);
    expect(strengths(100)).toEqual([0.9]);
    expect(strengths(200)).toEqual([0.9, 0.6]);
    expect(strengths(400)).toEqual([0.9, 0.6, 0.35]);
    expect(strengths(1200)).toEqual([]);
  });

  it("throws none with less motion", () => {
    const scene = new Scene(pipelines.running, { still: true });
    scene.touch.point(300, 100);
    scene.touch.holding = true;
    const hall = scene.hall(NOTE_FALL + 100, resting);
    expect(hall.st.hits).toEqual([]);
    expect(hall.st.dip.every((d) => d === 0)).toBe(true);
  });
});

describe("the sizes of the picture", () => {
  it.each([
    ["wide", wide, 1],
    ["narrow", narrow, 1.3],
    ["small", small, 1.3],
  ] as const)("draws a %s picture in every state, in the light and in the dark, without a number that is none or an icon that the sprite lacks", (_, size, text) => {
    for (const [name, pipeline] of Object.entries(pipelines)) {
      for (const theme of ["light", "dark"] as const) {
        const scene = new Scene(pipeline, { size, text, theme });
        for (const now of [0, 120, 900, 1700]) expect(scene.whole(now, awake(now / 1000)).length, `${name} ${now}`).toBeGreaterThan(30);
        scene.rest(30_000);
        expect(scene.whole(30_000, resting).length, name).toBeGreaterThan(30);
        expect(scene.recording.missing, name).toEqual([]);
      }
    }
  });

  it("draws the speakers only where there is room for them, and the conductor at every size", () => {
    const layer = (name: Layer, size: Size, text = 1) => new Scene(pipelines.running, { size, text }).layer(name, 5000, awake(1)).length;
    expect(layer("speakers", wide)).toBeGreaterThan(0);
    expect(layer("speakers", narrow)).toBe(0);
    for (const [size, text] of [[wide, 1], [narrow, 1.3], [small, 1.3]] as const) expect(layer("conduct", size, text), `${size.w}`).toBeGreaterThan(0);
  });

  it("draws the same in the dark as in the light, in the colours of the dark", () => {
    const light = rested(pipelines.failed, 30_000, { theme: "light" }).log;
    const dark = rested(pipelines.failed, 30_000, { theme: "dark" }).log;
    expect(dark).not.toEqual(light);
    const bare = (log: string[]) => log.filter((call) => !/^(fillStyle|strokeStyle|shadowColor)\(/.test(call));
    // What the dark draws beside what the light draws is the colours: the dark has a deeper wall, which has its own few calls more or fewer.
    expect(Math.abs(bare(dark).length - bare(light).length)).toBeLessThan(40);
  });
});

describe("what a frame costs", () => {
  // The picture before this one drew 4 290 to 5 490 calls and settings in a frame of this width, 4 660 while a removal runs. The desktop
  // draws the beams of the rig as slices that cost it less than a gradient does, the page as the three pieces of a gradient each.
  it("draws no more calls and settings than a page can paint in a frame, while it is awake, where something runs and where it ends", () => {
    for (const [name, pipeline] of Object.entries(pipelines)) {
      const scene = new Scene(pipeline);
      scene.hall(0, awake(0));
      scene.touch.point(640, 150);
      scene.touch.holding = true;
      const most = Math.max(...[100, 500, 1000, 2000].map((now) => scene.whole(now, awake(now / 1000)).length));
      expect(most, name).toBeLessThan(9500);
    }
  });

  it("draws less at rest and in a narrow picture, where there is less to draw", () => {
    const calls = (size: Size, pulse: Pulse) => {
      const scene = new Scene(pipelines.running, { size });
      scene.hall(0, awake(0));
      return scene.whole(5000, pulse).length;
    };
    expect(calls(narrow, awake(5))).toBeLessThan(calls(wide, awake(5)) / 1.5);
    expect(calls(wide, resting)).toBeLessThanOrEqual(calls(wide, awake(5)));
  });
});
