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

import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { drawActivity } from "./activity-draw";
import { newMemory, remember } from "./activity-model";
import type { ActivityTexts } from "./activity-paint";
import type { Pulse } from "./awake";
import { recordingPainter } from "./canvas-recorder";
import { confettiPieces } from "./conveyor-draw";
import { conveyorFrame } from "./conveyor-model";
import { DETAILS, setDetailsOff, type Detail } from "./conveyor-motion";
import { stateOf, type PointerLook } from "./conveyor-state";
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

const parcel = (over: Partial<Parcel> = {}): Parcel => ({ task: 2, environment: "local", sdk: "java", version: "21-tem", status: "running", ...over });
const waiting = [parcel({ task: 3, sdk: "nodejs", version: "24.11.1", status: "queued" }), parcel({ task: 4, sdk: "golang", status: "queued" }), parcel({ task: 5, sdk: "ruby", status: "queued" })];

const stages: [string, Pipeline][] = [
  ["queued", { queue: waiting, ended: [] }],
  ["resolve", { current: parcel(), queue: waiting, ended: [] }],
  ["download", { current: parcel({ stage: "download", progress: 0.42 }), queue: [], ended: [] }],
  ["verify", { current: parcel({ stage: "verify", progress: 1 }), queue: [], ended: [] }],
  ["unpack", { current: parcel({ stage: "unpack", progress: 1 }), queue: [], ended: [] }],
  ["done", { queue: [], ended: [parcel({ status: "succeeded", stage: "done" }), parcel({ task: 1, version: "17.0.16", status: "succeeded" })] }],
  ["failed", { queue: [], ended: [parcel({ status: "failed", stage: "download", progress: 0.2 })] }],
  ["cancelled", { queue: [], ended: [parcel({ status: "cancelled", stage: "verify" })] }],
];
const stage = (name: string): Pipeline => stages.find(([n]) => n === name)![1];

/** The pulse of a clock that is touched, at `phase` seconds of its ambient time, and that of one at rest. */
const awake = (phase: number): Pulse => ({ energy: 1, phase, age: 5, awake: true, touched: true });
const resting = (phase = 0): Pulse => ({ energy: 0, phase, age: 100, awake: false, touched: false });

/** A conveyor that moved to where its pipeline is from the beginning of its installation, which is drawn at the times that are asked for. */
function conveyor(pipeline: Pipeline, options: { still?: boolean; size?: { w: number; h: number }; theme?: "light" | "dark" } = {}) {
  const { still = false, size = { w: 900, h: 300 }, theme = "light" } = options;
  const memory = newMemory();
  const motions = new Motions(() => still);
  const parcelOf = shownParcel(pipeline);
  remember(memory, parcelOf && { ...parcelOf, status: "running", stage: undefined, progress: undefined }, 0);
  conveyorFrame({ queue: [], ended: [], current: parcel({ task: parcelOf?.task ?? 2 }) }, memory, motions, 0, { yaw: 0, text: 1, still });
  remember(memory, parcelOf, 0);
  conveyorFrame(pipeline, memory, motions, 0, { yaw: 0, text: 1, still });
  return {
    motions,
    /** Where the pointer is, and what it did, as the events of the picture tell it. */
    look: stateOf(motions).look,
    /** Draws the conveyor at `now` milliseconds, with the pulse that its clock gives (by default, that of an installation that runs). */
    at(now: number, pulse?: Pulse) {
      motions.begin();
      const frame = conveyorFrame(pipeline, memory, motions, now, { yaw: 0.2, text: 1.3, still, pulse });
      const recording = recordingPainter(theme);
      drawActivity(recording.painter, frame, size, texts);
      return recording;
    },
  };
}

/** Draws a pipeline that moved to where it is from the beginning of its installation, `after` milliseconds ago. */
function draw(pipeline: Pipeline, options: { after?: number; still?: boolean; size?: { w: number; h: number }; theme?: "light" | "dark" } = {}) {
  const { after = 0, ...rest } = options;
  return conveyor(pipeline, rest).at(after);
}

describe("the drawing of the conveyor", () => {
  it("draws every stage, on its way and arrived, light and dark, wide and narrow, without a number that is none", () => {
    for (const [name, pipeline] of stages) {
      for (const after of [0, 16, 200, 400, 700, 1000, 1300, 1550, 1700, 3000, 60000]) {
        for (const still of [false, true]) {
          for (const [size, theme] of [[{ w: 900, h: 300 }, "light"], [{ w: 340, h: 260 }, "dark"]] as const) {
            const recording = draw(pipeline, { after, still, size, theme });
            expect(recording.calls(), name).toBeGreaterThan(200);
            expect(recording.missing, name).toEqual([]);
          }
        }
      }
    }
  });

  it("draws it with the pointer over it, pressing, and away, without a number that is none", () => {
    for (const [name, pipeline] of stages) {
      for (const [size, theme] of [[{ w: 900, h: 300 }, "light"], [{ w: 340, h: 260 }, "dark"]] as const) {
        const run = conveyor(pipeline, { size, theme });
        for (const [i, at] of [[-20, -20], [0, 0], [size.w / 2, size.h / 2], [size.w, size.h], [size.w + 50, size.h * 2]].entries()) {
          Object.assign(run.look, { x: at[0], y: at[1], set: true, over: i % 2 === 0, pressedAt: i === 2 ? 1000 : null, pressX: at[0], pressY: at[1] });
          const recording = run.at(1000 + i * 90, awake(1 + i * 0.09));
          expect(recording.calls(), name).toBeGreaterThan(200);
        }
      }
    }
  });

  it("unpacks nothing of an installation that was cancelled", () => {
    const cancelled: Pipeline = { queue: [], ended: [parcel({ status: "cancelled", stage: "unpack", progress: 1 })] };
    // Once the springs of both are at their targets (those of the other begin at once), what is drawn is as much.
    const settled = (still: boolean) => {
      const run = conveyor(cancelled, { still });
      run.at(1000);
      return run.at(9000).calls();
    };
    expect(settled(false)).toBe(settled(true));
  });

  it("names the stations, the shelf, the parcel and how many wait", () => {
    const resolving = draw(stage("resolve"), { after: 3000 }).texts;
    for (const text of ["Resolve", "Download", "Verify", "Unpack", "Versions", "java 21-tem", "3 waiting"]) expect(resolving).toContain(text);
    // The initials of the parcels that wait, two of them.
    expect(resolving.filter((text) => text === "Js")).toHaveLength(1);
    expect(resolving.filter((text) => text === "Go")).toHaveLength(1);
    expect(resolving).not.toContain("R-ruby");
  });

  it("says how far the download has come, and where it failed", () => {
    expect(draw(stage("download"), { after: 3000 }).texts).toContain("Download 42%");
    const failed = draw(stage("failed"), { after: 3000 }).texts;
    expect(failed).toContain("Failed");
    expect(failed).not.toContain("Download");
  });

  it("puts the versions installed before on the shelf, and the new one on top of them", () => {
    const done = draw(stage("done"), { after: 60000 }).texts;
    // A version is shortened to the room of its tile, which the canvas of the tests measures as 6 pixels a letter.
    expect(done.some((text) => text.startsWith("17.0"))).toBe(true);
    expect(done.some((text) => text.startsWith("21-"))).toBe(true);
    // The parcel is on the shelf: it has no name under it any more.
    expect(done).not.toContain("java 21-tem");
  });

  it("throws the same confetti for a task in every frame, as the desktop does", () => {
    expect(confettiPieces({ task: 4 })).toEqual(confettiPieces({ task: 4 }));
    const first = confettiPieces({ task: 4 });
    expect(first).toHaveLength(22);
    // The values of the desktop's generator (mygo/ui/picture/conveyor.go).
    expect(first[0]).toEqual({ angle: 4.7975820264341573, speed: 1.5580651105381549, rise: 2.8693340552039444, size: 0.17343343163840472 });
    expect(first[21].angle).toBeCloseTo(1.1667731707515936, 12);
    expect(confettiPieces({ task: 123456 })[21].speed).toBeCloseTo(1.8713007346726955, 12);
  });
});

// What the picture is made of, one kind of detail at a time, as the desktop's tests take them (conveyor_details_test.go).

/** The details of the room, which a wide picture has more of and the end of an installation lights or darkens: held by its own tests. */
const ROOM = ["pendants", "room", "walk", "flash", "alarm", "steam"] as const;

/**
 * In which stage each kind of detail is seen, and whether it moves of itself while the picture is awake. The two that only a touch
 * makes, the ring of a press and the light of the pointer, are held by the tests of the pointer, and those of the room by the tests
 * of the room.
 */
const WHERE: Record<Exclude<Detail, "ripple" | "touch" | (typeof ROOM)[number]>, { stage: string; moving: boolean; start?: number }> = {
  beam: { stage: "download", moving: true },
  floor: { stage: "download", moving: false },
  sheen: { stage: "download", moving: true },
  // The rollers turn as far as the parcel goes: they are still where it is at its station, which it reaches on its spring.
  rollers: { stage: "download", moving: false, start: 5000 },
  decals: { stage: "download", moving: true },
  cogs: { stage: "download", moving: true },
  lamps: { stage: "download", moving: true },
  cone: { stage: "download", moving: true },
  magnifier: { stage: "resolve", moving: true },
  funnel: { stage: "download", moving: true },
  stamp: { stage: "verify", moving: true },
  scan: { stage: "verify", moving: true },
  claw: { stage: "unpack", moving: true },
  dust: { stage: "unpack", moving: true },
  queue: { stage: "resolve", moving: true },
  sparkles: { stage: "done", moving: true },
  confetti: { stage: "done", moving: true },
  smoke: { stage: "failed", moving: true },
  strike: { stage: "verify", moving: true },
  ring: { stage: "download", moving: true },
  mascot: { stage: "download", moving: true },
};
const BY_STAGE = Object.keys(WHERE) as (keyof typeof WHERE)[];

/** The commands of canvas of `shots`, in each picture, that the same pictures with no detail do not have: what the detail adds. */
function adds(only: Detail | "none", pipeline: Pipeline, count: number, every: number, start = 600): string[][] {
  setDetailsOff((name) => name !== only);
  try {
    const run = conveyor(pipeline);
    Object.assign(run.look, { x: 300, y: 110, set: true, over: true });
    // The pictures before the first are drawn too: the springs of the picture are on their way in them, as they are in a window.
    for (let now = 0; now < start; now += 100) run.at(now, awake(2 + now / 1000));
    return Array.from({ length: count }, (_, i) => run.at(start + i * every, awake(2 + (start + i * every) / 1000)).log);
  } finally {
    setDetailsOff(null);
  }
}

/** What `with` has that `none` has not, line by line (a line that comes twice in `with` and once in `none` is there once). */
function layer(none: string[], withIt: string[]): string[] {
  const left = new Map<string, number>();
  for (const line of none) left.set(line, (left.get(line) ?? 0) + 1);
  return withIt.filter((line) => {
    const n = left.get(line) ?? 0;
    if (n > 0) left.set(line, n - 1);
    return n === 0;
  });
}

describe("the details of the conveyor", () => {
  it("are at least ten kinds, each of them named once", () => {
    expect(DETAILS.length).toBeGreaterThanOrEqual(10);
    expect(new Set(DETAILS).size).toBe(DETAILS.length);
    expect([...BY_STAGE, "ripple", "touch", ...ROOM].sort()).toEqual([...DETAILS].sort());
  });

  for (const name of BY_STAGE) {
    it(`draw ${name} on its own, and ${WHERE[name].moving ? "move it" : "keep it still"} while the picture is awake`, () => {
      const pipeline = stage(WHERE[name].stage);
      const count = 20;
      const start = "start" in WHERE[name] ? WHERE[name].start : undefined;
      const none = adds("none", pipeline, count, 130, start);
      const only = adds(name, pipeline, count, 130, start);
      const layers = only.map((log, i) => layer(none[i], log));
      expect(Math.max(...layers.map((own) => own.length)), `${name} adds nothing to the picture of its stage`).toBeGreaterThan(0);
      const first = layers[0].join("\n");
      const moved = layers.slice(1).filter((own) => own.join("\n") !== first).length;
      if (WHERE[name].moving) expect(moved, `${name} has moved in ${moved} of ${count - 1} pictures`).toBeGreaterThanOrEqual(3);
      else expect(moved, `${name} is a still one, and has moved in ${moved} pictures`).toBe(0);
    });
  }

  it("can all be left out, and then what is left is the same in every picture of the stage", () => {
    const bare = (): string => {
      setDetailsOff(() => true);
      try {
        return conveyor(stage("download")).at(2000, awake(3)).log.join("\n");
      } finally {
        setDetailsOff(null);
      }
    };
    const full = conveyor(stage("download")).at(2000, awake(3)).log.join("\n");
    expect(bare()).toBe(bare());
    expect(bare().length).toBeLessThan(full.length);
  });
});

// The room of the conveyor, as the desktop's tests hold it (mygo/ui/picture/conveyor_room_test.go): what a wide picture has more of than a
// narrow one, what the end of an installation makes of the whole room, the tray of the queue that a narrow picture shows as a chip, and
// the entrance of the room as it is first drawn. Each is held to what it adds to the picture of the same moment with the others left out.

/** What the detail `only` adds to the picture of `pipeline` at `now` (lines of the log that the picture with no detail has not). */
function layerAt(only: Detail, pipeline: Pipeline, options: { size?: { w: number; h: number }; theme?: "light" | "dark"; now: number; pulse: Pulse }): string[] {
  const shot = (name: Detail | "none") => {
    setDetailsOff((other) => other !== name);
    try {
      return conveyor(pipeline, options).at(options.now, options.pulse).log;
    } finally {
      setDetailsOff(null);
    }
  };
  return layer(shot("none"), shot(only));
}

const WIDE = { w: 1280, h: 300 };
const NARROW_ROOM = { w: 360, h: 300 };

describe("the room of the conveyor", () => {
  it("is dressed where the picture is wide, and not where it is narrow: lamps, hatch and crates, and the tape and rail of the walk in both", () => {
    for (const name of ["pendants", "room", "walk"] as const) {
      const wide = layerAt(name, stage("done"), { size: WIDE, now: 7000, pulse: resting() });
      expect(wide.length, `${name} adds nothing to a room of 1280 dp`).toBeGreaterThan(8);
      const narrow = layerAt(name, stage("done"), { size: NARROW_ROOM, now: 7000, pulse: resting() });
      if (name === "pendants") expect(narrow, "a narrow room has no lamps").toEqual([]);
      if (name === "walk") expect(narrow.length, "the walk is in a narrow room").toBeGreaterThan(8);
    }
  });

  it("lights its lamps at rest, and the steam of the funnel hangs where it rose while the download runs", () => {
    expect(layerAt("pendants", stage("done"), { size: WIDE, now: 12000, pulse: resting() }).length).toBeGreaterThan(20);
    const hanging = layerAt("steam", stage("done"), { size: WIDE, now: 12000, pulse: resting() });
    expect(hanging.length, "the steam that hangs at rest").toBeGreaterThan(2);
    const rising = [4000, 4400].map((now) => layerAt("steam", stage("download"), { size: WIDE, now, pulse: awake(now / 1000) }).join("\n"));
    expect(rising[0].length, "the steam that rises while the download runs").toBeGreaterThan(0);
    expect(rising[0], "the steam is on its way").not.toBe(rising[1]);
  });

  it("swells the light of the room for a version that landed and puts its lamps out for an installation that failed, for a moment only", () => {
    for (const theme of ["light", "dark"] as const) {
      for (const [name, at] of [["done", 180], ["failed", 90]] as const) {
        const now = layerAt("flash", stage(name), { size: WIDE, theme, now: at, pulse: awake(2) });
        expect(now.length, `${name}, ${theme}`).toBeGreaterThan(0);
        const late = layerAt("flash", stage(name), { size: WIDE, theme, now: 2000, pulse: awake(2) });
        expect(late, `the light of the end of an installation that is ${name} is gone by 2 s, ${theme}`).toEqual([]);
      }
    }
  });

  it("jolts the room for a failure, and for no landing", () => {
    // The shake of the room is of the numbers of its frame (conveyor-scene.ts: prepare), which the drawing moves its camera by.
    const jolts = (name: string, from: number, to: number): number => {
      const run = conveyor(stage(name), { size: WIDE });
      let most = 0;
      for (let now = from; now <= to; now += 10) {
        run.at(now, awake(2));
        const { x, y } = stateOf(run.motions).n.jolt;
        most = Math.max(most, Math.hypot(x, y));
      }
      return most;
    };
    expect(jolts("failed", 0, 600), "the room of a failure is shaken, by several pixels").toBeGreaterThan(4);
    expect(jolts("failed", 1700, 2000), "and is at rest again").toBe(0);
    expect(jolts("done", 0, 600), "the room of a landing is not").toBe(0);
    // A narrow room is shaken less than a wide one, as it has less to shake.
    const narrow = (() => {
      const run = conveyor(stage("failed"), { size: NARROW_ROOM });
      let most = 0;
      for (let now = 0; now <= 600; now += 10) {
        run.at(now, awake(2));
        const { x, y } = stateOf(run.motions).n.jolt;
        most = Math.max(most, Math.hypot(x, y));
      }
      return most;
    })();
    expect(narrow).toBeGreaterThan(2);
    expect(narrow).toBeLessThan(jolts("failed", 0, 600));
  });

  it("throws more confetti in a wide room than in a narrow one, and a shower of it from the ceiling", () => {
    const wide = layerAt("confetti", stage("done"), { size: WIDE, now: 600, pulse: awake(2) });
    const narrow = layerAt("confetti", stage("done"), { size: NARROW_ROOM, now: 600, pulse: awake(2) });
    expect(wide.length).toBeGreaterThan(2 * narrow.length);
    // The shower is of little boards that turn, which the burst of the shelf (shapes) is not.
    expect(wide.some((line) => line.startsWith("rotate(")), "a wide room has a shower").toBe(true);
    expect(narrow.some((line) => line.startsWith("rotate(")), "a narrow room has none").toBe(false);
    // And it is over in 1.8 s.
    expect(layerAt("confetti", stage("done"), { size: WIDE, now: 1900, pulse: awake(2) })).toEqual([]);
  });

  it("throws sparks from the station that jammed, and none for a landing", () => {
    const failed = layerAt("alarm", stage("failed"), { size: WIDE, now: 200, pulse: awake(2) });
    expect(failed.length, "the sparks of a failure").toBeGreaterThan(30);
    expect(layerAt("alarm", stage("done"), { size: WIDE, now: 200, pulse: awake(2) })).toEqual([]);
    expect(layerAt("alarm", stage("failed"), { size: WIDE, now: 1400, pulse: awake(2) }), "they are over in 1.3 s").toEqual([]);
  });

  /** Where the text `words` is written in the picture, from the log of its calls to the canvas: its x and y. */
  const where = (log: string[], words: string): { x: number; y: number } | null => {
    for (const line of log) {
      const found = /^fillText\((.*),(-?[\d.e+-]+),(-?[\d.e+-]+)\)$/.exec(line);
      if (found && found[1] === words) return { x: Number(found[2]), y: Number(found[3]) };
    }
    return null;
  };

  it("shows how many wait as a chip in the corner where the tray is out of a narrow picture, and over the tray where it is in it", () => {
    const running: Pipeline = { current: parcel({ stage: "download", progress: 0.42 }), queue: waiting, ended: [] };
    const log = (pipeline: Pipeline, size: { w: number; h: number }) => conveyor(pipeline, { size }).at(5000, awake(5)).log;
    // The tray is out of a narrow picture where the parcel is at the download: the chip is at the top left.
    const pinned = where(log(running, NARROW_ROOM), "3 waiting");
    expect(pinned, "the chip of a narrow picture").not.toBeNull();
    expect(pinned!.x).toBeLessThan(120);
    expect(pinned!.y).toBeLessThan(40);
    // A narrow picture that has the tray in it has the chip over the tray, and none in the corner.
    const atTray = where(log(stage("resolve"), NARROW_ROOM), "3 waiting");
    expect(atTray, "the chip over the tray").not.toBeNull();
    expect(atTray!.y > 40 || atTray!.x > 120, "the chip over the tray is not the one in the corner").toBe(true);
    // A wide picture has the whole of the belt, and the chip over its tray.
    const wide = where(log(running, WIDE), "3 waiting");
    expect(wide, "the chip of a wide picture").not.toBeNull();
    expect(wide!.y > 40 || wide!.x > 120, "a wide picture has none in its corner").toBe(true);
    // Each says it once: the one in the corner and the one over the tray cross, and are not both drawn.
    expect(conveyor(running, { size: NARROW_ROOM }).at(5000, awake(5)).texts.filter((text) => text === "3 waiting")).toHaveLength(1);
  });

  it("comes in as it is first drawn: its signs pop, its lamps are lit one after the other, and by 1.4 s it is the room at rest", () => {
    const at = (age: number) => {
      const run = conveyor(stage("done"), { size: WIDE });
      return run.at(9000, { energy: 1, phase: 2, age, awake: true, touched: false }).log.join("\n");
    };
    expect(at(0.25), "the room 0.25 s in is the room at rest").not.toBe(at(5));
    expect(at(0.7), "the room 0.7 s in is the room at rest").not.toBe(at(5));
    expect(at(1.4), "the entrance is over by 1.4 s").toBe(at(5));
    // A picture that moves less, or has no clock, is in place from its first frame.
    const still = conveyor(stage("done"), { size: WIDE, still: true }).at(9000, { energy: 0, phase: 0, age: 0, awake: false, touched: false }).log.join("\n");
    const stillLate = conveyor(stage("done"), { size: WIDE, still: true }).at(9000, resting()).log.join("\n");
    expect(still).toBe(stillLate);
  });
});

describe("the pointer on the conveyor", () => {
  it("lights what is near it, makes the helper look at it and leans the decals and the light: each detail is another where the pointer is elsewhere", () => {
    for (const name of ["touch", "mascot", "decals", "beam"] as const) {
      const shot = (x: number) => {
        setDetailsOff((other) => other !== name);
        try {
          const run = conveyor(stage("download"));
          Object.assign(run.look, { x: 300, y: 110, set: true, over: true });
          for (let now = 0; now <= 600; now += 50) run.at(now, awake(2 + now / 1000));
          // The gaze and the lean follow the pointer on springs, from the frame after the one that saw it move.
          Object.assign(run.look, { x, y: 120 });
          let log = "";
          for (let now = 650; now <= 1500; now += 50) log = run.at(now, awake(2 + now / 1000)).log.join("\n");
          return log;
        } finally {
          setDetailsOff(null);
        }
      };
      expect(shot(80), `the detail ${name} does not follow the pointer`).not.toBe(shot(520));
    }
  });

  it("makes a ring on the floor where it pressed, which is gone in the time it takes, and none at rest", () => {
    const shots = (only: Detail | "none") => {
      setDetailsOff((name) => name !== only);
      try {
        const run = conveyor(stage("done"));
        const frames: string[] = [];
        let phase = 2;
        const draw = (now: number, pulse: Pulse) => run.at(now, pulse).log;
        for (let now = 5000; now <= 5300; now += 50) draw(now, awake((phase += 0.05)));
        Object.assign(run.look, { x: 300, y: 200, set: true, over: true, pressedAt: 5300, pressX: 300, pressY: 200 });
        frames.push(draw(5550, awake((phase += 0.25))).join("\n"));
        Object.assign(run.look, { over: false });
        // The tail of the clock goes by, and the picture rests.
        for (let now = 5600; now < 12000; now += 100) draw(now, awake((phase += 0.1)));
        frames.push(draw(12000, awake(phase)).join("\n"));
        for (let now = 12100; now < 22000; now += 500) draw(now, resting(phase));
        frames.push(draw(22000, resting(phase)).join("\n"));
        return frames;
      } finally {
        setDetailsOff(null);
      }
    };
    const none = shots("none");
    const ring = shots("ripple");
    expect(ring[0], "a press makes no ring").not.toBe(none[0]);
    expect(ring[1], "the ring of a press is left 7 s after it").toBe(none[1]);
    expect(ring[2], "the ring of a press is there at rest").toBe(none[2]);
  });

  it("does not move a conveyor that moves less, and does not make it ask for a frame", () => {
    for (const [name, pipeline] of stages) {
      const calm = conveyor(pipeline, { still: true });
      const base = calm.at(60000, resting()).log.join("\n");
      Object.assign(calm.look, { x: 200, y: 90, set: true, over: true, pressedAt: 59900, pressX: 200, pressY: 90 });
      expect(calm.at(60016, resting()).log.join("\n"), name).toBe(base);
      Object.assign(calm.look, { x: 600, y: 200 });
      expect(calm.at(60032, resting()).log.join("\n"), name).toBe(base);
      expect(calm.motions.moving(), name).toBe(false);
    }
  });
});

describe("the conveyor at rest", () => {
  const rests: [string, Pipeline][] = [stages[5], stages[6], stages[7]];

  for (const [name, pipeline] of rests) {
    it(`is the same picture at the end of a ${name} whatever touched it before`, () => {
      const rested = (touched: boolean) => {
        const run = conveyor(pipeline);
        let phase = 1;
        // Touched or not, the clock goes by and ends at rest; only what touched it differs.
        for (let now = 100; now < 12000; now += 50) {
          if (touched && now > 1200 && now < 5000) {
            const x = 80 + ((now - 1200) % 700);
            Object.assign(run.look, { x, y: 60 + ((now * 7) % 160), set: true, over: true });
            if (now % 700 === 0) Object.assign(run.look, { pressedAt: now, pressX: x, pressY: 100 });
          } else Object.assign(run.look, { over: false });
          const energy = now < 9000 ? 1 : Math.max(0, 1 - (now - 9000) / 2500);
          phase += (energy * 50) / 1000;
          run.at(now, { energy, phase, age: now / 1000, awake: energy > 0, touched: energy === 1 });
        }
        for (let now = 12000; now < 30000; now += 1000) run.at(now, resting(phase));
        return run.at(30000, resting(phase)).log.join("\n");
      };
      expect(rested(true)).toBe(rested(false));
    });
  }

  it("asks for no frame once its springs are at rest, whatever it showed", () => {
    for (const [name, pipeline] of stages) {
      const run = conveyor(pipeline);
      // The springs of the picture settle in a few seconds; what is drawn after them asks for nothing.
      for (let now = 0; now < 20000; now += 250) run.at(now, resting());
      run.at(20250, resting());
      expect(run.motions.moving(), name).toBe(false);
    }
  }, 60_000);
});

describe("the conveyor while an installation runs", () => {
  it("has springs that come to rest while the picture is awake, so that it asks for the frames of what goes on by itself and not for every one of the display", () => {
    for (const [name, pipeline] of stages.slice(1, 5)) {
      for (const hovered of [false, true]) {
        const run = conveyor(pipeline);
        if (hovered) Object.assign(run.look, { x: 400, y: 120, set: true, over: true });
        // The pointer stays where it is and the clock is at full energy, as in a window that is touched while it runs.
        for (let now = 0; now < 12000; now += 33) run.at(now, awake(now / 1000));
        run.at(12033, awake(12.033));
        expect(run.motions.moving(), `${name}${hovered ? " with the pointer over it" : ""}`).toBe(false);
      }
    }
  }, 60_000);
});

describe("the states of the conveyor", () => {
  it("look each other than the rest: a stage that runs, queued, done, failed and cancelled are not one picture", () => {
    const seen = new Map<string, string>();
    for (const [name, pipeline] of stages) {
      const log = conveyor(pipeline).at(8000, resting()).log.join("\n");
      for (const [other, was] of seen) expect(log, `${name} looks as ${other}`).not.toBe(was);
      seen.set(name, log);
    }
  });
});

describe("the source of the conveyor", () => {
  const files = ["scene", "gfx", "world", "machines", "shelf", "parcel", "mascot", "outline"].map((part) => `conveyor-${part}.ts`);
  const source = (file: string) => readFileSync(new URL("./" + file, import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/.*$/gm, "");

  it("has no radial gradient, which the canvas of the tests lacks and the desktop has no counterpart of", () => {
    for (const file of files) expect(source(file), file).not.toMatch(/createRadialGradient|createConicGradient/);
  });

  it("reads no time of its own: what moves by itself is of the clock of the picture", () => {
    for (const file of files) expect(source(file), file).not.toMatch(/performance\.now|Date\.now|new Date|Math\.random|setTimeout|setInterval|requestAnimationFrame/);
  });
});

describe("the look of the pointer", () => {
  it("is a place that the events tell, which a picture that is drawn on its own has not", () => {
    const look: PointerLook = stateOf(new Motions()).look;
    expect(look.set).toBe(false);
    expect(look.over).toBe(false);
    expect(look.pressedAt).toBeNull();
  });
});
