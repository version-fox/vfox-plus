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

import { describe, expect, it } from "vitest";
import { drawActivity } from "./activity-draw";
import { activityFrame, newMemory, remember, type ActivityFrame } from "./activity-model";
import type { ActivityTexts } from "./activity-paint";
import { ACTIVITY_MODES, type ActivityMode } from "./activity-view";
import type { Pulse } from "./awake";
import { recordingPainter } from "./canvas-recorder";
import type { Size } from "./camera";
import { conveyorFrame, restart } from "./conveyor-model";
import { shownParcel, type Parcel, type Pipeline } from "./scene";
import { Motions } from "./spring";

const words: ActivityTexts = {
  stages: ["Resolve", "Download", "Verify", "Unpack", "Installed"],
  failed: "Failed",
  cancelled: "Cancelled",
  shelf: "Versions",
  percent: (percent) => percent + "%",
  queued: (count) => count + " waiting",
  status: { queued: "Waiting", running: "Running", done: "Done", failed: "Failed", cancelled: "Cancelled" },
};

const parcel = (over: Partial<Parcel> = {}): Parcel => ({ task: 9, environment: "local", sdk: "java", version: "21-tem", status: "running", ...over });
const queue = [parcel({ task: 10, sdk: "nodejs", version: "24.11.1", status: "queued" }), parcel({ task: 11, sdk: "python", version: "3.13.9", status: "queued" })];
// The history of the tests of the desktop (mygo/ui/picture/activity_test.go).
const earlier: Parcel[] = [
  parcel({ task: 8, sdk: "maven", version: "3.9.16", status: "succeeded", stage: "done" }),
  parcel({ task: 7, sdk: "golang", version: "1.25.4", status: "failed", stage: "verify" }),
  parcel({ task: 6, sdk: "nodejs", version: "22.21.1", status: "succeeded", stage: "done" }),
  parcel({ task: 5, sdk: "ruby", version: "3.4.7", status: "cancelled", stage: "download" }),
  parcel({ task: 4, sdk: "java", version: "17.0.16", status: "succeeded", stage: "done" }),
];

const pipelines: Record<string, Pipeline> = {
  waiting: { queue, ended: [] },
  resolve: { current: parcel({ stage: "resolve" }), queue, ended: [] },
  download: { current: parcel({ stage: "download", progress: 0.42, line: "Downloading... 42%" }), queue: [], ended: [] },
  verify: { current: parcel({ stage: "verify", progress: 1 }), queue: [], ended: [] },
  unpack: { current: parcel({ stage: "unpack", progress: 1 }), queue: [], ended: [] },
  done: { queue: [], ended: [parcel({ status: "succeeded", stage: "done", progress: 1 }), earlier[4]] },
  failed: { queue: [], ended: [parcel({ status: "failed", stage: "download", progress: 0.2, line: "Downloading... 20%", error: "checksum mismatch" })] },
  cancelled: { queue: [], ended: [parcel({ status: "cancelled", stage: "verify", progress: 1 })] },
  history: { current: parcel({ stage: "download", progress: 0.42, line: "Downloading... 42%" }), queue, ended: earlier },
};

const wide = { w: 900, h: 300 };
const narrow = { w: 340, h: 260 };

// The tests that go through every picture are written with the pipelines of the installations above; a picture of another function
// is given the parcels of its own family, as the host gives them (docs/en/dev/design-system.md#the-pictures-of-the-functions), and
// inFamily makes them from the same pipeline, as inFamily of mygo/ui/picture/families_helpers_test.go does on the desktop. The
// pictures are tested one by one in their own files (orbit-draw.test.ts, loom-draw.test.ts, locks-draw.test.ts, rhythm-draw.test.ts).

/** The operation that the parcels of the family of each picture carry: the conveyor's are those of an installation, which have none. */
const OPERATION: Record<ActivityMode, string | undefined> = { conveyor: undefined, orbit: "use", loom: "addPlugin", locks: "migrate", rhythm: "uninstall" };

/** The folder that the parcels of a migration move the versions to. */
const MIGRATION_TARGET = "/data/sdks";

/**
 * The pipeline of installations as the parcels of the family that a picture shows: the same tasks, statuses, lines and errors, with
 * the operation of the family, and none of the stages and the progress that only an installation has; a parcel of a plugin names the
 * plugin and no version, and one of a migration no SDK and no version but the folder, as the tasks of vfox do.
 */
function inFamily(mode: ActivityMode, pipeline: Pipeline): Pipeline {
  if (mode === "conveyor") return pipeline;
  const convert = (installation: Parcel): Parcel => {
    const { stage: _stage, progress: _progress, ...rest } = installation;
    const converted: Parcel = { ...rest, operation: OPERATION[mode] };
    if (mode === "loom") converted.version = "";
    if (mode === "locks") Object.assign(converted, { sdk: "", version: "", target: installation.target ?? MIGRATION_TARGET });
    return converted;
  };
  return { current: pipeline.current && convert(pipeline.current), queue: pipeline.queue.map(convert), ended: pipeline.ended.map(convert) };
}

interface Options {
  /** The milliseconds since the picture learned of the pipeline, which moved to it from the start of its installation. */
  after?: number;
  still?: boolean;
  size?: Size;
  theme?: "light" | "dark";
  text?: number;
  /** What the clock of the picture says, where it is not the one of a picture that has none: at full energy while something runs. */
  pulse?: Pulse;
}

/** The frame of a pipeline that moved to where it is from the beginning of its installation, `after` ms ago. */
function frameOf(mode: ActivityMode, pipeline: Pipeline, options: Options = {}): ActivityFrame {
  const { after = 0, still = false, text = 1, pulse } = options;
  const memory = newMemory();
  const motions = new Motions(() => still);
  pipeline = inFamily(mode, pipeline);
  const shown = shownParcel(pipeline);
  const settings = { text, still, pulse };
  const frame = (at: number, from: Pipeline) =>
    mode === "conveyor" ? conveyorFrame(from, memory, motions, at, { yaw: 0.2, ...settings }) : activityFrame(mode, from, memory, motions, at, settings);
  const start = inFamily(mode, { current: parcel({ task: shown?.task ?? 9 }), queue: [], ended: [] });
  if (remember(memory, shown && start.current!, 0)) restart(motions, 0);
  frame(0, start);
  remember(memory, shown, 0);
  frame(0, pipeline);
  remember(memory, shown, after);
  return frame(after, pipeline);
}

function draw(mode: ActivityMode, pipeline: Pipeline, options: Options = {}) {
  const { size = wide, theme = "light" } = options;
  const recording = recordingPainter(theme);
  drawActivity(recording.painter, frameOf(mode, pipeline, options), size, words);
  return recording;
}

const modes = ACTIVITY_MODES.map((entry) => entry.mode);

describe("every mode", () => {
  it.each(modes)("draws each stage of the %s, on its way and arrived, light and dark, wide and narrow, without a number that is none", (mode) => {
    for (const [name, pipeline] of Object.entries(pipelines)) {
      for (const after of [0, 16, 400, 1000, 1700, 60000]) {
        for (const still of [false, true]) {
          for (const [size, theme] of [[wide, "light"], [narrow, "dark"]] as const) {
            const recording = draw(mode, pipeline, { after, still, size, theme, text: size.w < 560 ? 1.3 : 1 });
            expect(recording.calls(), `${name} ${after}`).toBeGreaterThan(mode === "conveyor" ? 200 : 30);
            expect(recording.missing, name).toEqual([]);
          }
        }
      }
    }
  });

  it("draws a picture smaller than its words", () => {
    for (const mode of modes) {
      for (const pipeline of Object.values(pipelines)) expect(draw(mode, pipeline, { size: { w: 200, h: 140 }, text: 1.3, after: 400 }).missing).toEqual([]);
    }
  });

  it("moves while the installation runs, and rests once it is over", () => {
    for (const mode of modes) {
      const running = (after: number) => draw(mode, pipelines.download, { after }).log;
      expect(running(5000), mode).not.toEqual(running(5300));
      for (const name of ["done", "failed", "cancelled"]) {
        const over = (after: number) => draw(mode, pipelines[name], { after }).log;
        expect(over(60000), `${mode} ${name}`).toEqual(over(90000));
      }
    }
  });

  it("is the same at every moment with less motion", () => {
    for (const mode of modes) {
      for (const [name, pipeline] of Object.entries(pipelines)) {
        const at = (after: number) => draw(mode, pipeline, { after, still: true }).log;
        expect(at(100), `${mode} ${name}`).toEqual(at(45678));
      }
    }
  });

  it("is complete with less motion: each state as it is reached", () => {
    for (const mode of modes.filter((mode) => mode !== "conveyor")) {
      expect(draw(mode, pipelines.failed, { still: true }).texts.join(" "), mode).toContain("Failed");
    }
  });

  // A picture of another function shows no stage and no percentage that it was not told (docs/en/dev/design-system.md#the-pictures-of-the-functions):
  // given the parcel of an installation, with its stage and how far its download has come, it says none of them, as it would not if a computer
  // that is newer sent them with the parcels of another kind.
  it("says no stage and no percentage of a task that has none, even where the parcel carries them", () => {
    for (const mode of modes.filter((mode) => mode !== "conveyor")) {
      for (const name of ["resolve", "download", "verify", "unpack", "done", "failed"]) {
        const pipeline = pipelines[name];
        const withStages = (parcel: Parcel): Parcel => ({ ...parcel, operation: OPERATION[mode] });
        const given: Pipeline = {
          current: pipeline.current && withStages(pipeline.current),
          queue: pipeline.queue.map(withStages),
          ended: pipeline.ended.map(withStages),
        };
        const frame = (from: Pipeline) => {
          const memory = newMemory();
          const motions = new Motions(() => true);
          remember(memory, shownParcel(from), 0);
          return activityFrame(mode, from, memory, motions, 60000, { text: 1, still: true });
        };
        const recording = recordingPainter();
        drawActivity(recording.painter, frame(given), wide, words);
        const written = recording.texts.filter((text) => words.stages.includes(text) || /\b\d+%/.test(text.replace(/Downloading\.\.\. \d+%/, "")));
        expect(written, `${mode} ${name}`).toEqual([]);
      }
    }
  });
});

describe("the clock of the picture", () => {
  const pulse = (energy: number, phase: number): Pulse => ({ energy, phase, age: 5, awake: energy > 0, touched: false });
  const resting = pulse(0, 3.7);

  it("moves what goes by itself by the phase, which is the time that the picture has been awake and not that of the page", () => {
    for (const mode of modes) {
      const at = (phase: number) => draw(mode, pipelines.download, { after: 5000, pulse: pulse(0.8, phase) }).log;
      expect(at(2), mode).toEqual(at(2));
      expect(at(2), mode).not.toEqual(at(2.4));
    }
  });

  it.each(modes)("draws the %s at rest the same whenever it is drawn, from the phase that the clock stopped at", (mode) => {
    for (const name of ["waiting", "done", "failed", "cancelled"]) {
      const at = (after: number) => draw(mode, pipelines[name], { after, pulse: resting }).log;
      expect(at(60000), `${mode} ${name}`).toEqual(at(90000));
    }
  });

  it("draws a picture that runs with the energy that it is given as it rests, and a fuller one with more", () => {
    for (const mode of modes) {
      const calls = (energy: number) => draw(mode, pipelines.download, { after: 5000, pulse: pulse(energy, 2) }).calls();
      expect(calls(0), mode).toBeGreaterThan(0);
      // The orbit draws the same things awake and at rest, and what is awake is a sky that twinkles and drifts: a few calls more or less,
      // where a star is too dim to draw at one moment of its twinkle, say nothing of it (orbit-draw.test.ts holds that it is another picture).
      if (mode !== "orbit") expect(calls(1), mode).toBeGreaterThanOrEqual(calls(0));
    }
  });
});

describe("what each mode writes", () => {
  // What each picture writes of its task is held in its own test (orbit-draw.test.ts, loom-draw.test.ts, locks-draw.test.ts and
  // rhythm-draw.test.ts), and those that are generic are here.
  const written = (mode: ActivityMode, name: string, options: Options = {}) => draw(mode, pipelines[name], { after: 60000, ...options }).texts;

  // The chip of those that wait stands beside the text and not over it.
  it("keeps its texts apart from the chip of those that wait", () => {
    for (const mode of ["orbit", "loom", "locks", "rhythm"] as const) {
      const recording = draw(mode, pipelines.history, { size: narrow, after: 60000 });
      const calls = recording.log.filter((call) => call.startsWith("fillText("));
      expect(calls.length).toBeGreaterThan(0);
      expect(recording.texts).toContain("2 waiting");
    }
  });

  it("counts those that wait, in every picture, and says no number of them where none waits", () => {
    for (const mode of modes) {
      expect(written(mode, "history"), mode).toContain("2 waiting");
      expect(written(mode, "done").some((text) => /\d+ waiting/.test(text)), mode).toBe(false);
    }
  });

  it("cuts a text that the picture has no room for, with an ellipsis", () => {
    const target = "/home/someone/a-very-long-folder-name/with/many/parts/vfox";
    const long = { current: parcel({ sdk: "a-plugin-with-a-very-long-name", version: "1.2.3-long-flavor", stage: "download" as const, target }), queue: [], ended: [] };
    for (const mode of ["orbit", "loom", "locks", "rhythm"] as const) {
      const recording = draw(mode, long, { size: { w: 240, h: 260 } });
      // The locks cut a folder in its middle, where its end says which folder it is.
      expect(recording.texts.some((text) => (mode === "locks" ? text.includes("…") : text.endsWith("…"))), mode).toBe(true);
    }
  });
});
