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

// The loom of the web interface (loom-draw.ts, loom-cloth.ts and loom-parts.ts) as the page draws it, frame after frame on one canvas,
// for the tasks of the plugins: what each way that a task stands changes in the picture, that nothing is drawn but what the application
// knows, what each of the thirty kinds of small detail adds, how the picture answers the pointer, the celebration of a success, and
// that the picture at rest is the same whatever touched it (mygo/ui/picture/loom_test.go has the same of the desktop, and
// loom-state.test.ts the numbers that the two share). activity-draw.test.ts has what every mode has in common.

import { afterEach, describe, expect, it, vi } from "vitest";
import { drawActivity } from "./activity-draw";
import { activityFrame, newMemory, remember } from "./activity-model";
import type { ActivityTexts } from "./activity-paint";
import type { Pulse } from "./awake";
import type { Size } from "./camera";
import { recordingPainter, type Recording } from "./canvas-recorder";
import { parcelTitle } from "./family";
import { loomOpOf } from "./loom-draw";
import { piece, setLoomPiece, sway, WEIGHT_SHAPES } from "./loom-parts";
import {
  DETAIL,
  DETAIL_COUNT,
  GLOW_SPRING,
  L,
  leaveOut,
  LoomState,
  loomStateOf,
  OP_ADD,
  OP_REMOVE,
  OP_UPDATE,
  OP_UPDATE_ALL,
  PULSE_SPRING,
  WEIGHT_SIZE,
  type LoomScene,
} from "./loom-state";
import { Painter } from "./paint";
import { shownParcel, type Parcel, type Pipeline } from "./scene";
import { Motions, SPRINGS } from "./spring";
import { statusLabel } from "./task-text";

const texts: ActivityTexts = {
  stages: ["Resolve", "Download", "Verify", "Unpack", "Installed"],
  failed: "Failed",
  cancelled: "Cancelled",
  shelf: "Versions",
  percent: (percent) => percent + "%",
  queued: (count) => count + " waiting",
};

type Status = Parcel["status"];
type Group = "add" | "remove" | "update" | "updateall";

const GROUPS: readonly Group[] = ["add", "remove", "update", "updateall"];
const OPERATION: Record<Group, string> = { add: "addPlugin", remove: "removePlugin", update: "updatePlugin", updateall: "updateAllPlugins" };
/** The plugin that a task works on; the task that updates all of them works on none. */
const SDK: Record<Group, string> = { add: "golang", remove: "golang", update: "golang", updateall: "" };
const GROUP_OP: Record<Group, number> = { add: OP_ADD, remove: OP_REMOVE, update: OP_UPDATE, updateall: OP_UPDATE_ALL };

/** A task of the family of the plugins, as the host gives it: what it does to the plugin, and how it stands; vfox said a line of the one that runs. */
const plugin = (task: number, operation: string, sdk: string, status: Status, over: Partial<Parcel> = {}): Parcel => ({
  task,
  operation,
  environment: "local",
  sdk,
  version: "",
  status,
  ...(status === "running" ? { line: `Fetching ${sdk} manifest...` } : {}),
  ...over,
});

/** The tasks that ended before, the newest first, and those that wait. */
const past = (): Parcel[] => [plugin(6, "removePlugin", "java", "succeeded"), plugin(5, "updatePlugin", "nodejs", "failed"), plugin(4, "addPlugin", "python", "succeeded")];
const waiting = (): Parcel[] => [plugin(10, "addPlugin", "maven", "queued"), plugin(11, "updatePlugin", "golang", "queued")];

/** The pipeline of the task 9 of a group in the state that is named: what a task that runs has with it is the tasks that wait and those that ended. */
function home(group: Group, state: Status): Pipeline {
  const now = plugin(9, OPERATION[group], SDK[group], state);
  if (state === "queued") return { current: now, queue: waiting(), ended: [] };
  if (state === "running") return { current: now, queue: waiting(), ended: past() };
  return { queue: [], ended: [now, ...past()] };
}

const EMPTY: Pipeline = { queue: [], ended: [] };
const REST: Pipeline = { queue: [], ended: past() };
const WAITING: Pipeline = { queue: waiting(), ended: [] };
const STATES: readonly Status[] = ["queued", "running", "succeeded", "failed", "cancelled"];

const wide: Size = { w: 900, h: 300 };
const narrow: Size = { w: 340, h: 260 };

/** What a frame says of the clock of its picture: touched and awake with `energy`, at rest, and paused with its window. */
const pulseOf = (energy: number, phase: number): Pulse => ({ energy, phase, age: 5, awake: energy > 0, touched: energy > 0 });
const restPulse = (phase: number): Pulse => ({ energy: 0, phase, age: 5, awake: false, touched: false });
const pausedPulse = (phase = 2): Pulse => ({ energy: 0.6, phase, age: 5, awake: false, touched: false });

interface Options {
  size?: Size;
  theme?: "light" | "dark";
  still?: boolean;
  text?: number;
}

/** What a frame drew: its calls, its texts, the kinds of detail in it and whether a spring of it goes on. */
interface Drawn {
  log: string[];
  texts: string[];
  details: number;
  moving: boolean;
}

/** One loom on one canvas that is drawn frame after frame, as the page draws it: its state is that of the canvas, its clock goes on from frame to frame. */
class Loom {
  readonly recording: Recording;
  readonly state: LoomState;
  /**
   * The clock of the page, in milliseconds, where the next frame is; and that of the picture, in seconds, which begins where the shuttle
   * is in the middle of its first pass a quarter of a second on (the shuttle crosses the cloth in 1.4 s, and turns at its ends).
   */
  now = 0;
  phase = 0.5;
  private readonly memory = newMemory();
  private readonly motions: Motions;
  private readonly size: Size;
  private readonly still: boolean;
  private readonly text: number;

  constructor(options: Options = {}) {
    this.size = options.size ?? wide;
    this.still = options.still ?? false;
    this.text = options.text ?? (this.size.w < 560 ? 1.3 : 1);
    this.motions = new Motions(() => this.still);
    this.recording = recordingPainter(options.theme ?? "light");
    this.state = loomStateOf(this.recording.painter.ctx);
  }

  /** The pointer is over the picture at (x, y), pressing it or not, or has left it: as the events of the element tell the loom (watchLoom). */
  pointer(at: { x: number; y: number } | null, down = false): void {
    const look = this.state.look;
    const wasDown = look.pressed;
    look.over = at !== null;
    look.pressed = at !== null && down;
    if (at === null) return;
    look.x = at.x;
    look.y = at.y;
    look.set = true;
    if (down && !wasDown) {
      look.pressX = at.x;
      look.pressY = at.y;
    }
  }

  /** One frame of `pipeline`, with the clock of the picture saying `pulse`; the next is `step` milliseconds after it. */
  frame(pipeline: Pipeline, pulse: Pulse, step = 16): Drawn {
    remember(this.memory, shownParcel(pipeline), this.now);
    const frame = activityFrame("loom", pipeline, this.memory, this.motions, this.now, { text: this.text, still: this.still, pulse });
    const calls = this.recording.log.length;
    const written = this.recording.texts.length;
    drawActivity(this.recording.painter, frame, this.size, texts);
    this.now += step;
    return { log: this.recording.log.slice(calls), texts: this.recording.texts.slice(written), details: this.state.drawn, moving: this.state.moving };
  }

  /** `count` frames, `step` ms apart (16 by default), with the picture awake at `energy`: the clock goes on as fast as the energy says. Returns the last of them. */
  awake(pipeline: Pipeline, count: number, energy = 1, step = 16): Drawn {
    let last!: Drawn;
    for (let i = 0; i < count; i++) {
      this.phase += (step / 1000) * energy;
      last = this.frame(pipeline, pulseOf(energy, this.phase), step);
    }
    return last;
  }

  /** The tail of a touch: `count` frames in which the energy goes down towards 0, and is not 0 in the last of them. */
  tail(pipeline: Pipeline, count: number, step = 16): void {
    for (let i = 0; i < count; i++) this.awake(pipeline, 1, Math.pow(1 - (i + 1) / (count + 1), 2), step);
  }

  /** One frame at rest, with the clock stopped at `phase`: the picture has no energy and asks for no frame. */
  rest(pipeline: Pipeline, phase = this.phase, step = 16): Drawn {
    return this.frame(pipeline, restPulse(phase), step);
  }
}

/** The kinds of detail that a frame noted, by name. */
const kindsOf = (mask: number): string[] => Object.entries(DETAIL).filter(([, kind]) => (mask & (1 << kind)) !== 0).map(([name]) => name);
const drew = (mask: number, kind: number): boolean => (mask & (1 << kind)) !== 0;

/** How many calls of two logs differ: those of each that the other does not have, whatever their order. */
function changed(a: readonly string[], b: readonly string[]): number {
  const left = new Map<string, number>();
  for (const op of b) left.set(op, (left.get(op) ?? 0) + 1);
  let only = 0;
  for (const op of a) {
    const n = left.get(op) ?? 0;
    if (n > 0) left.set(op, n - 1);
    else only++;
  }
  let rest = 0;
  for (const n of left.values()) rest += n;
  return only + rest;
}

/** A log without the words that it wrote and measured, which are another matter than what is drawn. */
const withoutWords = (log: readonly string[]): string[] => log.filter((op) => !op.startsWith("fillText(") && !op.startsWith("measureText("));

/**
 * The picture of `pipeline` at rest as a loom that has drawn it before draws it: the second frame at rest of a loom, in which the texts that
 * the first measured are not measured again (they are kept), which is what every loom at rest is but its first.
 */
function quietPicture(pipeline: Pipeline, options: Options = {}, phase = 3.7): Drawn {
  const loom = new Loom(options);
  loom.rest(pipeline, phase);
  return loom.rest(pipeline, phase);
}

/** A bundle of the loose warp, the weights and the threads that tie them: the scene as `sway` needs it. */
const scene = (over: Partial<LoomScene> = {}): LoomScene =>
  ({ st: new LoomState(), presence: 1, gazeX: 400, gazeY: 150, beaterY: 100, tieY: 200, pressX: 0, pressAge: 99, e: 0, phase: 0, ...over }) as LoomScene;

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  leaveOut();
  setLoomPiece(null);
});

describe("the stories of the stripes", () => {
  /**
   * How many calls at the least two pictures of different stories of one operation differ by: each paints its own stripe, its own marks
   * and its own light. The pictures that are the most alike (a task of add that succeeded and one that was cancelled) differ by 143 now.
   */
  const MOST_ALIKE = 100;
  /**
   * The same for two pictures of the same story of two operations: the colour of the threads, the tab, the weft or the sweep. The
   * pictures that are the most alike (a task of remove that was cancelled and one of update) differ by 78 now.
   */
  const MOST_ALIKE_OPERATIONS = 50;

  const stands = (group: Group): readonly Status[] => (group === "add" ? STATES : STATES.slice(1));

  /** The picture of a task of a group as it stands, shown from the first frame, at rest or awake. */
  const shown = (group: Group, state: Status, awake: boolean): Drawn => {
    const loom = new Loom();
    const pipeline = home(group, state);
    if (awake) {
      loom.awake(pipeline, 12);
      return loom.awake(pipeline, 1);
    }
    loom.rest(pipeline, 3.7);
    return loom.rest(pipeline, 3.7);
  };

  it.each(GROUPS.flatMap((group) => [[group, false] as const, [group, true] as const]))(
    "tells how a task of %s stands by its stripe: each of its states is another picture (awake %s)",
    (group, awake) => {
      const pictures = stands(group).map((state) => [state, shown(group, state, awake)] as const);
      for (let i = 0; i < pictures.length; i++) {
        for (let j = i + 1; j < pictures.length; j++) {
          const [a, drawnA] = pictures[i];
          const [b, drawnB] = pictures[j];
          expect(changed(drawnA.log, drawnB.log), `${group}: ${a} and ${b}`).toBeGreaterThanOrEqual(MOST_ALIKE);
        }
      }
    },
  );

  it.each(STATES.filter((state) => state !== "queued"))(
    "tells what a task does to its plugin by its stripe: the four operations are four pictures of a task that is %s",
    (state) => {
      const pictures = GROUPS.map((group) => [group, shown(group, state, false)] as const);
      for (let i = 0; i < pictures.length; i++) {
        for (let j = i + 1; j < pictures.length; j++) {
          const [a, drawnA] = pictures[i];
          const [b, drawnB] = pictures[j];
          expect(changed(drawnA.log, drawnB.log), `${state}: ${a} and ${b}`).toBeGreaterThanOrEqual(MOST_ALIKE_OPERATIONS);
        }
      }
    },
  );

  it("says what a task that waits will do in the words under the picture, since it has no stripe yet but its place", () => {
    const [add, remove, update, updateAll] = GROUPS.map((group) => shown(group, "queued", false));
    // The tasks of one plugin that wait are the same place, with the knot of the plugin: only the words differ.
    for (const other of [remove, update]) {
      expect(withoutWords(other.log)).toEqual(withoutWords(add.log));
      expect(other.texts).not.toEqual(add.texts);
    }
    expect(changed(remove.log, update.log)).toBeGreaterThan(0);
    // The task that updates all of them has no plugin, and its knot has the colour of none.
    expect(withoutWords(updateAll.log)).not.toEqual(withoutWords(add.log));
  });

  it("has the stripe of a task that waits hollow, and no body till it runs", () => {
    const waitingBody = shown("add", "queued", false);
    const runningBody = shown("add", "running", false);
    expect(changed(waitingBody.log, runningBody.log)).toBeGreaterThan(MOST_ALIKE);
    expect(drew(waitingBody.details, DETAIL.trail)).toBe(false);
    expect(drew(runningBody.details, DETAIL.trail)).toBe(true);
  });

  it("names the operation of a task by its name, and an operation that it does not know, or none, is an add", () => {
    expect(loomOpOf("addPlugin")).toBe(OP_ADD);
    expect(loomOpOf("removePlugin")).toBe(OP_REMOVE);
    expect(loomOpOf("updatePlugin")).toBe(OP_UPDATE);
    expect(loomOpOf("updateAllPlugins")).toBe(OP_UPDATE_ALL);
    for (const unknown of ["", "install", "uninstall", "migrate", "addplugin"]) expect(loomOpOf(unknown), unknown).toBe(OP_ADD);
    for (const group of GROUPS) expect(loomOpOf(OPERATION[group]), group).toBe(GROUP_OP[group]);
  });
});

describe("what the loom draws of a task", () => {
  /** The picture of a pipeline in the 5th frame that it is shown, awake. */
  const picture = (pipeline: Pipeline, size: Size = wide): Drawn => {
    const loom = new Loom({ size });
    loom.awake(pipeline, 4);
    return loom.awake(pipeline, 1);
  };

  /** The pipeline with what `change` makes of every task in it. */
  const every = (pipeline: Pipeline, change: (parcel: Parcel) => Parcel): Pipeline => ({
    ...(pipeline.current ? { current: change(pipeline.current) } : {}),
    queue: pipeline.queue.map(change),
    ended: pipeline.ended.map(change),
  });

  /** The pipeline where the task that is shown is what `change` makes of it. */
  const shownAs = (pipeline: Pipeline, change: (parcel: Parcel) => Parcel): Pipeline =>
    pipeline.current ? { ...pipeline, current: change(pipeline.current) } : { ...pipeline, ended: [change(pipeline.ended[0]), ...pipeline.ended.slice(1)] };

  const states: readonly [Group, Status][] = [
    ["add", "running"],
    ["update", "succeeded"],
    ["remove", "failed"],
    ["updateall", "cancelled"],
    ["add", "queued"],
  ];

  it.each([
    ["target", { target: "/data/sdks" }],
    ["error", { error: "checksum mismatch" }],
    ["environment", { environment: "wsl" }],
    ["progress", { progress: 0.42 }],
    ["stage", { stage: "download" as const }],
  ] as const)("does not draw the %s of a task: every picture of it is the same without", (_, over) => {
    for (const [group, state] of states) {
      const base = home(group, state);
      const plain = picture(base);
      const varied = picture(every(base, (parcel) => ({ ...parcel, ...over })));
      expect(varied.log, `${group} ${state}`).toEqual(plain.log);
      expect(varied.texts, `${group} ${state}`).toEqual(plain.texts);
    }
  });

  it("does not draw the version of a task, which the plugins have none of: it is in no mark of the cloth, only in the words that a task has", () => {
    for (const [group, state] of states) {
      const base = home(group, state);
      const plain = picture(base);
      const varied = picture(every(base, (parcel) => ({ ...parcel, version: "9.9.9" })));
      expect(withoutWords(varied.log), `${group} ${state}`).toEqual(withoutWords(plain.log));
    }
  });

  it("draws the plugin of a task, what it does to it and how it stands: each changes the picture", () => {
    for (const [group, state] of states) {
      const base = home(group, state);
      const plain = picture(base);
      const other = picture(shownAs(base, (parcel) => ({ ...parcel, sdk: "nodejs" })));
      expect(changed(other.log, plain.log), `${group} ${state}: the plugin`).toBeGreaterThan(0);
      if (group !== "updateall") expect(other.texts, `${group} ${state}: the name`).toContain("nodejs");
    }
    const adding = picture(home("add", "succeeded"));
    for (const operation of ["removePlugin", "updatePlugin", "updateAllPlugins"]) {
      const other = picture(shownAs(home("add", "succeeded"), (parcel) => ({ ...parcel, operation })));
      expect(changed(other.log, adding.log), operation).toBeGreaterThan(0);
    }
    for (const status of ["succeeded", "failed", "cancelled"] as const) {
      const other = picture(shownAs(home("add", "running"), (parcel) => ({ ...parcel, status })));
      expect(changed(other.log, picture(home("add", "running")).log), status).toBeGreaterThan(0);
    }
  });

  it("writes only the plugins of its stripes, the line under the picture and how many wait: never the line of vfox, the error, the version or the others", () => {
    const marks = { line: "LINE-MARK", error: "ERROR-MARK", version: "VERSION-MARK", target: "TARGET-MARK", environment: "ENVIRONMENT-MARK" };
    const strange = (parcel: Parcel): Parcel => ({ ...parcel, ...marks, version: "", progress: 0.42, stage: "download" });
    for (const size of [wide, narrow]) {
      for (const [group, state] of states) {
        const pipeline = every(home(group, state), strange);
        const parcel = shownParcel(pipeline)!;
        const allowed = [
          ...[...(pipeline.current ? [pipeline.current] : []), ...pipeline.ended].map((task) => task.sdk).filter((sdk) => sdk !== ""),
          `${parcelTitle(parcel)} · ${statusLabel(parcel.status)}`,
          `${pipeline.queue.length} waiting`,
        ];
        // A line that does not fit is cut with an ellipsis.
        const said = (text: string) => allowed.some((full) => text === full || (text.endsWith("…") && full.startsWith(text.slice(0, -1))));
        const loom = new Loom({ size });
        const written = [...loom.awake(pipeline, 3).texts, ...loom.rest(pipeline).texts];
        for (const text of written) {
          expect(said(text), `${group} ${state} at ${size.w}: "${text}"`).toBe(true);
          for (const mark of Object.values(marks)) expect(text).not.toContain(mark);
        }
      }
    }
  });

  it("writes nothing where there is no task and nothing waits, and the chip of those that wait where some do", () => {
    expect(new Loom().rest(EMPTY).texts).toEqual([]);
    expect(new Loom().rest(REST).texts).toContain("python");
    expect(new Loom().rest(WAITING).texts).toEqual(["2 waiting"]);
    expect(new Loom().rest(home("add", "running")).texts).toContain("2 waiting");
    expect(new Loom().rest(home("add", "succeeded")).texts.some((text) => text.includes("waiting"))).toBe(false);
  });

  it("names a stripe by its plugin where the picture is wide, and not where it is narrow, and the task that updates all has no name", () => {
    const named = new Loom().rest(home("add", "running")).texts;
    for (const sdk of ["golang", "java", "nodejs", "python"]) expect(named).toContain(sdk);
    const small = new Loom({ size: narrow }).rest(home("add", "running")).texts;
    for (const sdk of ["golang", "java", "nodejs", "python"]) expect(small).not.toContain(sdk);
    expect(new Loom().rest(home("updateall", "succeeded")).texts).not.toContain("");
    expect(new Loom().rest(home("updateall", "succeeded")).texts).not.toContain("golang");
  });

  it("says by a bead on the thread that vfox said a line, and never what it said", () => {
    const withLine = (line: string): Pipeline => shownAs(home("add", "running"), (parcel) => ({ ...parcel, line }));
    /** The picture in the frame after the line is said, where `lines` are what vfox said in the frames before. */
    const after = (lines: string[], last: string): Drawn => {
      const loom = new Loom();
      for (const line of lines) loom.awake(withLine(line), 6);
      return loom.awake(withLine(last), 1);
    };
    const same = after(["Fetching golang manifest..."], "Fetching golang manifest...");
    const said = after(["Fetching golang manifest..."], "Downloading golang 42%");
    const other = after(["Fetching golang manifest..."], "A line that is no one else's");
    expect(drew(said.details, DETAIL.pulse)).toBe(true);
    expect(drew(same.details, DETAIL.pulse)).toBe(false);
    // A line is a bead, whatever it says: two lines make the same picture, and the same line makes the same as no new line.
    expect(said.log).toEqual(other.log);
    expect(changed(said.log, same.log)).toBeGreaterThan(0);
    expect(after(["Fetching golang manifest..."], "Fetching golang manifest...").log).toEqual(same.log);
    for (const text of [...said.texts, ...other.texts]) {
      expect(text).not.toContain("Downloading");
      expect(text).not.toContain("no one else's");
    }
    // No bead where nothing runs, or where the bead has come to the shuttle.
    const waits = new Loom();
    waits.awake(shownAs(home("add", "queued"), (parcel) => ({ ...parcel, line: "one" })), 6);
    expect(drew(waits.awake(shownAs(home("add", "queued"), (parcel) => ({ ...parcel, line: "two" })), 1).details, DETAIL.pulse)).toBe(false);
    const late = new Loom();
    late.awake(withLine("one"), 6);
    late.awake(withLine("two"), 1);
    // Four seconds on (frames of 100 ms), the bead has come to the shuttle and is not drawn.
    expect(drew(late.awake(withLine("two"), 40, 1, 100).details, DETAIL.pulse)).toBe(false);
  });

  it("does not make a bead of the line that a task has when it is first shown, nor of one that a task of less motion says", () => {
    const first = new Loom();
    expect(drew(first.awake(home("add", "running"), 1).details, DETAIL.pulse)).toBe(false);
    const calm = new Loom({ still: true });
    calm.rest(shownAs(home("add", "running"), (parcel) => ({ ...parcel, line: "one" })), 0);
    expect(drew(calm.rest(shownAs(home("add", "running"), (parcel) => ({ ...parcel, line: "two" })), 0).details, DETAIL.pulse)).toBe(false);
  });
});

describe("the small detail of the loom", () => {
  /** A scene of one loom, which ends in the frame that is compared. */
  type Scene = (loom: Loom) => Drawn;
  const runningAdd = home("add", "running");
  /** How many frames a task weaves for before the frame that is compared: the springs of the pointer are at their targets in them (a quarter of a second). */
  const WEAVING = 24;
  /** The loom of a task that weaves, and the same with the pointer over it. */
  const busy: Scene = (loom) => loom.awake(runningAdd, WEAVING);
  const under: Scene = (loom) => {
    loom.pointer({ x: 450, y: 200 });
    return loom.awake(runningAdd, WEAVING);
  };

  /** Where each kind of detail is drawn: a scene of its own that the kind changes where it is left out. */
  const HOME: Record<keyof typeof DETAIL, Scene> = {
    wood: busy,
    texture: busy,
    folds: busy,
    sheen: busy,
    shaft: busy,
    motes: busy,
    sway: busy,
    beater: busy,
    weights: busy,
    fray: (loom) => loom.rest(home("add", "cancelled"), 3.7),
    spools: busy,
    trail: busy,
    shed: busy,
    light: under,
    ripple: (loom) => {
      loom.pointer({ x: 450, y: 200 });
      loom.awake(runningAdd, 12);
      loom.pointer({ x: 450, y: 200 }, true);
      return loom.awake(runningAdd, 3);
    },
    selvedge: busy,
    tie: busy,
    lease: busy,
    badge: busy,
    seam: (loom) => loom.rest(home("remove", "succeeded"), 3.7),
    fibres: (loom) => loom.awake(home("remove", "running"), WEAVING),
    pulse: (loom) => {
      loom.awake(runningAdd, 12);
      return loom.awake(saying(runningAdd, "Downloading golang 42%"), 2);
    },
    sweep: (loom) => loom.awake(home("update", "running"), WEAVING),
    shimmer: (loom) => loom.awake(home("updateall", "running"), WEAVING),
    twinkle: (loom) => loom.rest(home("update", "succeeded"), 3.7),
    glow: (loom) => {
      loom.awake(runningAdd, 12);
      return loom.awake(home("add", "succeeded"), 8);
    },
    wash: (loom) => {
      loom.awake(runningAdd, 12);
      return loom.awake(home("add", "failed"), 8);
    },
    motif: busy,
    hem: busy,
    emblem: (loom) => loom.rest(EMPTY, 3.7),
  };

  /** The pipeline where vfox says `line` of the task that runs. */
  function saying(pipeline: Pipeline, line: string): Pipeline {
    return { ...pipeline, current: { ...pipeline.current!, line } };
  }

  it("has a scene for each of the thirty kinds", () => {
    expect(Object.keys(HOME).sort()).toEqual(Object.keys(DETAIL).sort());
    expect(Object.keys(HOME)).toHaveLength(DETAIL_COUNT);
  });

  /** The frame of each scene with every kind drawn; kinds that are drawn in one scene share it, as the frame is the same for all. */
  const whole = new Map<Scene, Drawn>();

  it.each(Object.keys(DETAIL) as (keyof typeof DETAIL)[])("changes the picture where %s is left out, in the scene that it is drawn in", (name) => {
    const kind = DETAIL[name];
    const full = whole.get(HOME[name]) ?? HOME[name](new Loom());
    whole.set(HOME[name], full);
    leaveOut(1 << kind);
    const without = HOME[name](new Loom());
    leaveOut();
    expect(drew(full.details, kind), `${name} is noted in the frame that draws it`).toBe(true);
    expect(drew(without.details, kind), `${name} is not noted in the frame that leaves it out`).toBe(false);
    expect(changed(full.log, without.log), `${name}: what it adds to the frame`).toBeGreaterThan(0);
    // It is the one kind that is left out: the others are as they were.
    expect(kindsOf(full.details & ~(1 << kind))).toEqual(kindsOf(without.details));
  });

  it("draws twenty kinds of small detail at the least where the pointer is over a task that weaves, and the ripple of a press besides", () => {
    const loom = new Loom();
    const hovering = under(loom);
    expect(kindsOf(hovering.details).length, kindsOf(hovering.details).join(", ")).toBeGreaterThanOrEqual(20);
    for (const name of ["sheen", "motes", "sway", "shed", "light", "weights", "beater", "trail", "tie", "lease", "badge", "motif", "hem"]) {
      expect(kindsOf(hovering.details), name).toContain(name);
    }
    expect(drew(hovering.details, DETAIL.ripple)).toBe(false);
    loom.pointer({ x: 450, y: 200 }, true);
    expect(drew(loom.awake(runningAdd, 1).details, DETAIL.ripple)).toBe(true);
  });

  it("draws at rest the kinds that stand still, and none of those that move", () => {
    for (const pipeline of [home("add", "succeeded"), home("update", "failed"), home("remove", "cancelled"), WAITING, REST, EMPTY]) {
      const awakened = new Loom();
      awakened.pointer({ x: 450, y: 200 }, true);
      awakened.awake(pipeline, 8);
      awakened.pointer({ x: 450, y: 200 });
      const moving = awakened.awake(pipeline, 8);
      awakened.pointer(null);
      awakened.tail(pipeline, 8);
      const resting = awakened.rest(pipeline);
      expect(resting.details & ~moving.details, `kinds that the awake loom does not draw: ${kindsOf(resting.details & ~moving.details)}`).toBe(0);
      for (const kind of ["sway", "shed", "light", "ripple", "pulse", "glow", "wash", "fibres", "shimmer", "sweep"]) {
        expect(kindsOf(resting.details), kind).not.toContain(kind);
      }
      expect(kindsOf(resting.details).length, kindsOf(resting.details).join(", ")).toBeGreaterThanOrEqual(8);
    }
  });
});

describe("the loom answers the pointer", () => {
  const runningAdd = home("add", "running");

  it("is lit where the pointer is, and not where it is not", () => {
    const quiet = new Loom();
    const lit = new Loom();
    lit.pointer({ x: 450, y: 200 });
    const without = quiet.awake(runningAdd, 24);
    const with_ = lit.awake(runningAdd, 24);
    expect(drew(without.details, DETAIL.light)).toBe(false);
    expect(drew(with_.details, DETAIL.light)).toBe(true);
    expect(with_.log).not.toEqual(without.log);
    // The light goes with the pointer: it is another picture where the pointer is elsewhere.
    const elsewhere = new Loom();
    elsewhere.pointer({ x: 120, y: 200 });
    expect(elsewhere.awake(runningAdd, 24).log).not.toEqual(with_.log);
    // And it goes when the pointer does.
    lit.pointer(null);
    expect(drew(lit.awake(runningAdd, 30).details, DETAIL.light)).toBe(false);
  });

  it("leans the loose warp and the weights where the pointer is over them, with its light and its press left out", () => {
    leaveOut((1 << DETAIL.light) | (1 << DETAIL.ripple));
    const quiet = new Loom();
    const near = new Loom();
    near.pointer({ x: 450, y: 215 });
    const without = quiet.awake(runningAdd, 24);
    const leaning = near.awake(runningAdd, 24);
    expect(changed(leaning.log, without.log)).toBeGreaterThan(20);
    // Far above the weights it leans nothing: the same picture as where there is no pointer.
    const high = new Loom();
    high.pointer({ x: 450, y: 0 });
    const away = high.awake(runningAdd, 24);
    expect(changed(away.log, without.log)).toBeLessThan(changed(leaning.log, without.log));
  });

  it("leans each weight toward the pointer, as far as it is near them in height, and not where it is far above them", () => {
    /** The weights as the last frame drew them: where each hangs and the angle that its shape is turned by, which is the opposite of its lean. */
    const weights = (at: { x: number; y: number }) => {
      const shape = vi.spyOn(Painter.prototype, "shape");
      const loom = new Loom();
      loom.pointer(at);
      // A clock that has hardly any energy: the swing of the weights by the clock is a hundredth of what the pointer leans them.
      loom.awake(runningAdd, 40, 0.01);
      shape.mockClear();
      loom.awake(runningAdd, 1, 0.01);
      const drawn = shape.mock.calls.filter((call) => call[3] === WEIGHT_SIZE).map((call) => ({ x: call[1], turned: call[4] }));
      shape.mockRestore();
      return drawn;
    };
    const pointer = { x: 450, y: 215 };
    const hanging = weights(pointer);
    expect(hanging.length).toBeGreaterThanOrEqual(3);
    let leaning = 0;
    for (const weight of hanging) {
      if (Math.abs(pointer.x - weight.x) < 60) continue;
      // A weight to the left of the pointer swings right, which turns its shape the other way, and the other way round.
      expect(Math.sign(weight.turned), `the weight at ${weight.x}`).toBe(-Math.sign(pointer.x - weight.x));
      leaning++;
    }
    expect(leaning).toBeGreaterThanOrEqual(2);
    // The nearer the weight to the pointer, the less it leans; the farther, the more, to the limit.
    const far = hanging.filter((weight) => Math.abs(pointer.x - weight.x) > 200).map((weight) => Math.abs(weight.turned));
    const near = hanging.filter((weight) => Math.abs(pointer.x - weight.x) < 120).map((weight) => Math.abs(weight.turned));
    expect(Math.min(...far)).toBeGreaterThan(Math.max(...near));
    // Far above them the pointer leans nothing.
    expect(Math.max(...weights({ x: 450, y: 0 }).map((weight) => Math.abs(weight.turned)))).toBeLessThan(0.01);
  });

  it("sways the loose warp away from the pointer, and not where the pointer is far from it, above or below", () => {
    const sc = scene();
    expect(sway(sc, 0, 350)).toBeLessThan(0);
    expect(sway(sc, 0, 450)).toBeGreaterThan(0);
    expect(Math.abs(sway(sc, 0, 350) + sway(sc, 0, 450))).toBeLessThan(1e-9);
    expect(sway(sc, 0, 500)).toBe(0);
    expect(sway(sc, 0, 300)).toBe(0);
    expect(Math.abs(sway(sc, 0, 440))).toBeGreaterThan(Math.abs(sway(sc, 0, 480)));
    for (const y of [0, 300]) expect(sway(scene({ gazeY: y }), 0, 440)).toBe(0);
    expect(sway(scene({ presence: 0 }), 0, 440)).toBe(0);
  });

  it("sways the loose warp by the clock as far as the energy lets it, and not at all at rest", () => {
    const full = sway(scene({ presence: 0, phase: 0.5, e: 1 }), 2, 440);
    expect(full).not.toBe(0);
    expect(sway(scene({ presence: 0, phase: 0.5, e: 0.5 }), 2, 440)).toBeCloseTo(full / 2, 9);
    expect(sway(scene({ presence: 0, phase: 0.5, e: 0 }), 2, 440)).toBe(0);
  });

  it("sends a ripple out from a press that dies away and is gone after 1.8 s", () => {
    const reach = (age: number) => {
      let most = 0;
      for (let x = 300; x < 700; x++) most = Math.max(most, Math.abs(sway(scene({ presence: 0, pressX: 400, pressAge: age }), 0, x)));
      return most;
    };
    expect(reach(0.2)).toBeGreaterThan(reach(1));
    expect(reach(1)).toBeGreaterThan(reach(1.7));
    expect(reach(1.7)).toBeGreaterThan(0);
    expect(reach(1.8)).toBe(0);
  });

  it("answers a press: it is another picture while the press is held, with the ripple of it, and no ripple is left after it", () => {
    const hovering = new Loom();
    const pressing = new Loom();
    for (const loom of [hovering, pressing]) {
      loom.pointer({ x: 450, y: 200 });
      loom.awake(runningAdd, 12);
    }
    pressing.pointer({ x: 450, y: 200 }, true);
    const held = pressing.awake(runningAdd, 6);
    const free = hovering.awake(runningAdd, 6);
    expect(held.log).not.toEqual(free.log);
    expect(drew(held.details, DETAIL.ripple)).toBe(true);
    expect(drew(free.details, DETAIL.ripple)).toBe(false);
    // Once it is let go the ripple goes on while the press is young, and the cloth springs back with it; then there is none.
    pressing.pointer({ x: 450, y: 200 });
    expect(drew(pressing.awake(runningAdd, 3).details, DETAIL.ripple)).toBe(true);
    // The ripple of the loose warp goes on for 1.8 s of the clock of the picture, and that of the cloth for 1.4 s.
    expect(drew(pressing.awake(runningAdd, 14, 1, 100).details, DETAIL.ripple)).toBe(true);
    expect(drew(pressing.awake(runningAdd, 6, 1, 100).details, DETAIL.ripple)).toBe(false);
  });

  it("throws the weights near a press away from it, as far as they are near it, and strikes the beater", () => {
    // A task that waits: the shuttle has no pass to strike the beater at the end of, so that the beater is still before the press.
    const queued = home("add", "queued");
    const loom = new Loom();
    loom.pointer({ x: 450, y: 200 });
    loom.awake(queued, 30);
    const before = loom.state.v.map((spring) => ({ ...spring }));
    loom.pointer({ x: 450, y: 200 }, true);
    loom.awake(queued, 1);
    const speeds = loom.state.v.slice(L.weight0, L.weight0 + 9).map((spring, g) => spring.v - before[L.weight0 + g].v);
    // The weights hang under the cloth from its left to its right, and the pointer is in the middle of it: those to its left are thrown
    // to the left, those to its right to the right, and those that are far from it are not.
    const thrown = speeds.filter((speed) => Math.abs(speed) > 0.5);
    expect(thrown.length).toBeGreaterThanOrEqual(4);
    expect(thrown.length).toBeLessThan(speeds.length);
    expect(Math.sign(thrown[0])).toBe(-1);
    expect(Math.sign(thrown[thrown.length - 1])).toBe(1);
    expect(speeds[0]).toBeCloseTo(0, 0);
    expect(loom.state.v[L.beat].v - before[L.beat].v, "the beater is struck").toBeGreaterThan(20);
    // A press that is held does not strike again in each frame.
    const struck = loom.state.v[L.beat].v;
    loom.awake(queued, 1);
    expect(loom.state.v[L.beat].v).toBeLessThan(struck);
  });

  it("pushes the springs of a press into the same frame that it is seen in, and goes on as long as the pointer is over", () => {
    const loom = new Loom();
    loom.pointer({ x: 450, y: 200 });
    loom.awake(runningAdd, 12);
    const plain = loom.awake(runningAdd, 1);
    loom.pointer({ x: 450, y: 200 }, true);
    const pressed = loom.awake(runningAdd, 1);
    expect(changed(pressed.log, plain.log)).toBeGreaterThan(0);
    expect(pressed.moving).toBe(true);
  });
});

describe("the loom at rest", () => {
  const SCENES: Record<string, Pipeline> = {
    empty: EMPTY,
    rest: REST,
    waiting: WAITING,
    "add queued": home("add", "queued"),
    "add succeeded": home("add", "succeeded"),
    "remove succeeded": home("remove", "succeeded"),
    "update failed": home("update", "failed"),
    "updateall cancelled": home("updateall", "cancelled"),
  };

  /** What touches a loom: the pointer that passes over it, presses it and is let go, each ending with the pointer gone. */
  const TOUCHES: Record<string, (loom: Loom, pipeline: Pipeline) => void> = {
    "a pointer that passes": (loom, pipeline) => {
      loom.pointer({ x: 100, y: 120 });
      loom.awake(pipeline, 4);
      loom.pointer({ x: 500, y: 205 });
      loom.awake(pipeline, 4);
      loom.pointer(null);
    },
    "a press": (loom, pipeline) => {
      loom.pointer({ x: 500, y: 205 });
      loom.awake(pipeline, 4);
      loom.pointer({ x: 500, y: 205 }, true);
      loom.awake(pipeline, 3);
      loom.pointer({ x: 500, y: 205 });
      loom.awake(pipeline, 2);
      loom.pointer(null);
    },
    "a press that is let go as the pointer leaves": (loom, pipeline) => {
      loom.pointer({ x: 300, y: 215 });
      loom.awake(pipeline, 3);
      loom.pointer({ x: 300, y: 215 }, true);
      loom.awake(pipeline, 2);
      loom.pointer(null);
    },
  };

  /**
   * The tails that follow a touch, as the frames that they are and how far apart: one frame, a few, and a long one of frames that a
   * screen that paints slowly gives. The last frame of a tail still has energy; the frame at rest comes after it.
   */
  const TAILS: readonly (readonly [number, number])[] = [
    [1, 16],
    [6, 50],
  ];

  it.each(Object.keys(SCENES))("is the same picture in the scene %s, whatever touched it, from the first frame of rest on", (name) => {
    const pipeline = SCENES[name];
    const untouched = quietPicture(pipeline);
    expect(untouched.moving).toBe(false);
    for (const [how, touch] of Object.entries(TOUCHES)) {
      for (const [tail, step] of TAILS) {
        const loom = new Loom();
        loom.rest(pipeline, 3.7);
        touch(loom, pipeline);
        loom.tail(pipeline, tail, step);
        // One frame at rest after the tail, as the picture draws the last frame that it asks for: the springs that were on their way
        // are at their targets in it, and it is the picture of the loom that was never touched, call for call.
        const after = loom.rest(pipeline, 3.7);
        expect(after.log, `${how}, a tail of ${tail} frames of ${step} ms`).toEqual(untouched.log);
        expect(after.texts).toEqual(untouched.texts);
        expect(after.moving, `${how}, a tail of ${tail} frames`).toBe(false);
        // And it stays that way.
        expect(loom.rest(pipeline, 3.7).log).toEqual(untouched.log);
      }
    }
  });

  it.each(GROUPS.flatMap((group) => (["succeeded", "failed", "cancelled"] as const).map((state) => [group, state] as const)))(
    "is the picture of a task that %s %s, whatever it did on the way, once it is over",
    (group, state) => {
      const ended = home(group, state);
      const untouched = quietPicture(ended);
      const loom = new Loom();
      loom.pointer({ x: 450, y: 200 });
      loom.awake(home(group, "running"), 12);
      loom.pointer({ x: 450, y: 200 }, true);
      loom.awake(home(group, "running"), 3);
      loom.pointer({ x: 450, y: 200 });
      // The second and a half that its celebration lasts, and some more.
      loom.awake(ended, 30, 1, 60);
      loom.pointer(null);
      loom.tail(ended, 6, 50);
      const after = loom.rest(ended, 3.7);
      expect(after.log).toEqual(untouched.log);
      expect(after.moving).toBe(false);
    },
  );

  it("is the same picture at every phase of the clock that stopped", () => {
    const at = (pipeline: Pipeline, phase: number) => new Loom().rest(pipeline, phase).log;
    // What moves by the clock is multiplied by the energy, which is 0 at rest: the phase it stopped at shows nowhere.
    for (const pipeline of [REST, WAITING, EMPTY, home("add", "succeeded"), home("update", "failed"), home("remove", "cancelled")]) {
      expect(at(pipeline, 9.9)).toEqual(at(pipeline, 1.3));
    }
  });

  it("is the same at every moment with less motion, and the pointer over it changes nothing", () => {
    for (const pipeline of [home("add", "running"), home("add", "succeeded"), home("update", "failed"), REST, EMPTY]) {
      const loom = new Loom({ still: true });
      loom.pointer({ x: 450, y: 200 }, true);
      // The first frame measures the words; the one that comes 45 seconds after the second is the same as it.
      loom.rest(pipeline, 0, 45000);
      const first = loom.rest(pipeline, 0);
      const second = loom.rest(pipeline, 0);
      expect(second.log).toEqual(first.log);
      expect(first.moving).toBe(false);
      expect(drew(first.details, DETAIL.light)).toBe(false);
      expect(drew(first.details, DETAIL.ripple)).toBe(false);
      expect(quietPicture(pipeline, { still: true }, 0).log).toEqual(first.log);
    }
  });

  it("draws nothing that moves with less motion: the picture of a task that ends is the same before and after the time that its motions take", () => {
    const running = home("add", "running");
    const done = home("add", "succeeded");
    const loom = new Loom({ still: true });
    loom.rest(running, 0);
    // The frame in which the task ends, the one that comes 16 ms after it, and the one that comes three seconds after that.
    loom.rest(done, 0);
    const first = loom.rest(done, 0, 3000);
    const later = loom.rest(done, 0);
    expect(later.log).toEqual(first.log);
    expect(first.moving).toBe(false);
    for (const name of ["glow", "wash", "pulse", "shimmer"]) expect(kindsOf(first.details), name).not.toContain(name);
    // No piece of the celebration is thrown.
    const pieces: number[] = [];
    setLoomPiece(() => pieces.push(1));
    loom.rest(done, 0);
    setLoomPiece(null);
    expect(pieces).toEqual([]);
    // No shake of a failure either: the frame 16 ms after the one in which it fails is the one that comes in the middle of the shake.
    const failed = home("add", "failed");
    const still = new Loom({ still: true });
    still.rest(running, 0);
    still.rest(failed, 0);
    const a = still.rest(failed, 0, 40);
    const b = still.rest(failed, 0);
    expect(b.log).toEqual(a.log);
  });

  it("asks for no frame of the screen, and sets no timer, where it is at rest or has less motion", () => {
    vi.useFakeTimers();
    const frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    for (const still of [false, true]) {
      for (const pipeline of [home("add", "succeeded"), home("add", "running"), EMPTY]) {
        const loom = new Loom({ still });
        const repaint = vi.fn();
        loom.state.repaint = repaint;
        loom.pointer({ x: 450, y: 200 }, true);
        for (let i = 0; i < 4; i++) {
          const drawn = loom.rest(pipeline, 2);
          expect(drawn.moving, `still ${still}`).toBe(false);
        }
        expect(repaint, `still ${still}`).not.toHaveBeenCalled();
      }
    }
    // The same for a picture that has been awake: once its last frame is drawn it asks for none, and nothing is waiting to draw.
    const done = home("add", "succeeded");
    const loom = new Loom();
    const repaint = vi.fn();
    loom.state.repaint = repaint;
    loom.pointer({ x: 450, y: 200 }, true);
    loom.awake(done, 6);
    loom.pointer(null);
    loom.tail(done, 8);
    repaint.mockClear();
    for (let i = 0; i < 6; i++) loom.rest(done);
    expect(repaint).not.toHaveBeenCalled();
    expect(frames).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("is awake where a spring has not come to rest, and asks for the frames of the screen only then", () => {
    const done = home("add", "succeeded");
    const loom = new Loom();
    const repaint = vi.fn();
    loom.state.repaint = repaint;
    loom.pointer({ x: 450, y: 200 }, true);
    loom.awake(done, 2);
    expect(repaint).toHaveBeenCalled();
    // A window that is paused is not awake: its springs are not stepped by anything, and ask for nothing.
    repaint.mockClear();
    for (let i = 0; i < 4; i++) loom.frame(done, pausedPulse());
    expect(repaint).not.toHaveBeenCalled();
    // At rest, with every spring at its target, none.
    loom.pointer(null);
    loom.awake(done, 30, 1, 50);
    loom.tail(done, 8, 50);
    repaint.mockClear();
    const quiet = loom.rest(done);
    expect(quiet.moving).toBe(false);
    expect(repaint).not.toHaveBeenCalled();
  });
});

describe("the loom as it changes", () => {
  const runningAdd = home("add", "running");

  it("weaves the stripe of a new task in from nothing, on a spring that overshoots, and then it is the loom of that task at rest", () => {
    const loom = new Loom();
    loom.awake(runningAdd, 12);
    const next: Pipeline = { current: plugin(12, "addPlugin", "ruby", "running"), queue: [], ended: [plugin(9, "addPlugin", "golang", "succeeded"), ...past()] };
    const first = loom.awake(next, 1);
    expect(loom.state.v[L.row].x).toBeLessThan(0.2);
    const second = loom.awake(next, 1);
    expect(second.log).not.toEqual(first.log);
    expect(second.moving).toBe(true);
    // It grows to its height, goes past it and comes back, as the spring of the stripes does.
    const target = 0.72;
    let most = 0;
    for (let i = 0; i < 60; i++) {
      loom.awake(next, 1);
      most = Math.max(most, loom.state.v[L.row].x);
    }
    expect(most).toBeGreaterThan(target);
    expect(most).toBeLessThan(target * 1.2);
    expect(Math.abs(loom.state.v[L.row].x - target)).toBeLessThan(0.01);
    // The same task, drawn by a loom that saw only that, once the clock is at rest: the stripe did not grow, and has the same place.
    loom.tail(next, 6, 50);
    expect(loom.rest(next, 3.7).log).toEqual(quietPicture(next).log);
  });

  it("does not grow the stripe of the first task that it shows, nor with less motion", () => {
    // The first stripe is whole where it is first seen, and goes to its height from there: it does not come from nothing.
    const first = new Loom();
    first.awake(runningAdd, 1);
    expect(first.state.v[L.row].x).toBeGreaterThan(0.9);
    const calm = new Loom({ still: true });
    calm.rest(runningAdd, 0);
    const other = { ...runningAdd, current: plugin(12, "addPlugin", "ruby", "running") };
    // The frame in which the new task is shown, and the one after it.
    calm.rest(other, 0);
    const drawn = calm.rest(other, 0);
    expect(drawn.moving).toBe(false);
    expect(calm.state.v[L.row].x).toBeCloseTo(0.72, 5);
    expect(calm.rest(other, 0).log).toEqual(drawn.log);
  });

  it("goes on from the first frame of a change, which has no energy yet: the stripe of a new task grows from it, and the weights of a success are thrown up in it", () => {
    const settle = (loom: Loom, pipeline: Pipeline) => {
      loom.awake(pipeline, 12);
      loom.tail(pipeline, 6, 50);
      return loom.rest(pipeline, 3.7);
    };
    // A new task is shown in a frame of a picture at rest: what is set going in it is not taken to its target, and asks for the frames after.
    const growing = new Loom();
    const calm = settle(growing, home("add", "succeeded"));
    expect(calm.moving).toBe(false);
    const next: Pipeline = { current: plugin(12, "addPlugin", "ruby", "running"), queue: [], ended: [plugin(9, "addPlugin", "golang", "succeeded"), ...past()] };
    const first = growing.rest(next, 3.7);
    expect(growing.state.v[L.row].x, "the stripe begins from nothing in the frame that has no energy").toBeLessThan(0.2);
    expect(first.moving).toBe(true);
    // And the frames that have energy take it to its height, and are the last of its motion.
    growing.awake(next, 60);
    growing.tail(next, 4, 50);
    expect(Math.abs(growing.state.v[L.row].x - 0.72)).toBeLessThan(0.01);
    // A task that succeeds in such a frame: the weights are thrown up in it, and go on in the frames that follow (which have energy, as
    // the picture asks for them), until the picture is the one of a task that succeeded long ago.
    const cheering = new Loom();
    settle(cheering, home("add", "running"));
    const done = home("add", "succeeded");
    const thrown = cheering.rest(done, 3.7);
    expect(thrown.moving).toBe(true);
    expect(Math.abs(cheering.state.v[L.cheer].v), "the weights are thrown up in the frame that has no energy").toBeGreaterThan(5);
    cheering.awake(done, 40, 1, 50);
    cheering.tail(done, 6, 50);
    expect(cheering.rest(done, 3.7).log).toEqual(quietPicture(done).log);
    // A press waits out that frame: the pointer is not heard where there is no energy, and the picture is the one that is not touched.
    const deaf = new Loom();
    const still = settle(deaf, done);
    deaf.pointer({ x: 450, y: 200 }, true);
    const unheard = deaf.rest(done, 3.7);
    expect(unheard.log).toEqual(still.log);
    expect(unheard.moving).toBe(false);
  });

  it("shakes the cloth where a task fails, as long as that takes and no longer, whatever the clock says", () => {
    const loom = new Loom();
    loom.rest(runningAdd, 0);
    const failed = home("add", "failed");
    loom.now = 1000;
    // The frame in which it fails, and then the pictures at 16 ms, 100 ms and 300 ms of it, which differ, as the shake goes by the time
    // since the failure and not by the clock (the clock is at rest in all of them).
    loom.rest(failed, 0, 16);
    const early = loom.rest(failed, 0, 84).log;
    const middle = loom.rest(failed, 0, 200).log;
    const late = loom.rest(failed, 0, 1200).log;
    expect(middle).not.toEqual(early);
    expect(late).not.toEqual(middle);
    // After 0.6 s it is over, and the loom is as it is at rest: a second and a half after it, with the springs of the failure at their targets.
    expect(loom.rest(failed, 0).log).toEqual(quietPicture(failed, {}, 0).log);
  });

  it("throws the weights up where a task succeeds, as far as it can be seen, and lets them fall back", () => {
    const loom = new Loom();
    const done = home("add", "succeeded");
    /** The height of the highest of the weights in the frame, in pixels from the top: the less, the higher. */
    const highest = (pipeline: Pipeline, step = 16) => {
      const shape = vi.spyOn(Painter.prototype, "shape");
      loom.awake(pipeline, 1, 1, step);
      const heights = shape.mock.calls.filter((call) => call[3] === WEIGHT_SIZE).map((call) => call[2]);
      shape.mockRestore();
      return Math.min(...heights);
    };
    for (let i = 0; i < 24; i++) highest(runningAdd);
    const before = highest(runningAdd);
    let peak = before;
    for (let i = 0; i < 24; i++) peak = Math.min(peak, highest(done));
    expect(before - peak, "pixels that the weights were thrown up").toBeGreaterThan(4);
    // It falls back: a second later the weights hang as they did.
    for (let i = 0; i < 20; i++) highest(done, 50);
    expect(Math.abs(highest(done) - before)).toBeLessThan(1);
  });

  it("lights the cloth for a moment where a task succeeds, and darkens it where one fails, each coming and going in about half a second", () => {
    for (const [spring, state, name] of [
      [L.glow, "succeeded", "light"],
      [L.dim, "failed", "wash"],
    ] as const) {
      const loom = new Loom();
      loom.awake(runningAdd, 12);
      const series: number[] = [];
      const ended = home("add", state);
      for (let i = 0; i < 100; i++) {
        loom.awake(ended, 1);
        series.push(loom.state.v[spring].x);
      }
      const peak = Math.max(...series);
      expect(peak, `the ${name} is seen`).toBeGreaterThan(0.5);
      expect(peak, `the ${name} is not more than the whole of it`).toBeLessThan(1.05);
      const width = series.filter((value) => value > peak / 3).length * 0.016;
      expect(width, `the ${name} is seen for about half a second`).toBeGreaterThan(0.3);
      expect(width, `the ${name} is seen for about half a second`).toBeLessThan(0.75);
      expect(series[series.length - 1], `the ${name} has gone after 1.6 s`).toBeLessThan(peak / 6);
      // Nothing is left of it on its spring.
      expect(Math.abs(series[series.length - 1])).toBeLessThan(0.01);
    }
  });

  it("drops the beater and lets one weight go where a task fails, and stamps the error in the gap, as far as it can be seen", () => {
    const loom = new Loom();
    // The beater is where the clock puts it before and after, almost: the energy is small.
    loom.awake(runningAdd, 30, 0.05);
    const failed = home("add", "failed");
    const beat = loom.state.v[L.beat].x;
    let lowest = beat;
    let stamped = 0;
    let fell = 0;
    for (let i = 0; i < 30; i++) {
      loom.awake(failed, 1, 0.05);
      lowest = Math.min(lowest, loom.state.v[L.beat].x);
      stamped = Math.max(stamped, loom.state.v[L.stamp].x);
      fell = Math.max(fell, loom.state.v[L.fall].x);
    }
    expect((beat - lowest) * 3.5, "pixels that the beater drops by a failure").toBeGreaterThan(2);
    expect(stamped, "the stamp of the error").toBeGreaterThan(0.9);
    expect(fell, "how far the weight that was let go of drops").toBeGreaterThan(5);
  });

  describe("the beater", () => {
    /** Where the beater is: the top of the highest of the pieces of wood that it is made of, each 6 high and part of its width. */
    const beaterAt = (loom: Loom, pipeline: Pipeline, energy: number) => {
      const fill = vi.spyOn(Painter.prototype, "fill");
      loom.awake(pipeline, 1, energy);
      const pieces = fill.mock.calls.filter((call) => call[0].h === 6 && call[0].w > 50 && call[0].w < 140 && call[0].y > 40).map((call) => call[0].y);
      fill.mockRestore();
      return pieces.length ? [Math.min(...pieces), Math.max(...pieces)] : [NaN, NaN];
    };

    it("is struck where a press is made, as far as it can be seen", () => {
      const struck = new Loom();
      const queued = home("add", "queued");
      struck.pointer({ x: 450, y: 200 });
      for (let i = 0; i < 24; i++) struck.awake(queued, 1, 0.05);
      const [level] = beaterAt(struck, queued, 0.05);
      struck.pointer({ x: 450, y: 200 }, true);
      let highest = level;
      for (let i = 0; i < 20; i++) highest = Math.min(highest, beaterAt(struck, queued, 0.05)[0]);
      expect(level - highest, "pixels that the beater is raised by a press").toBeGreaterThan(5);
    });
  });
});

describe("the celebration of a success", () => {
  interface Piece {
    x: number;
    y: number;
    size: number;
    alpha: number;
  }

  const thrown = new Map<string, Piece[][]>();

  /**
   * The pieces that the celebration throws in each of the frames of a task that succeeds, as the loom works them out, before they are held
   * inside the picture. The frames are the same each time, so that they are worked out once for each picture and each group.
   */
  const throwing = (size: Size, group: Group = "add"): Piece[][] => {
    const key = `${size.w}x${size.h} ${group}`;
    const known = thrown.get(key);
    if (known) return known;
    const frames: Piece[][] = [];
    let current: Piece[] = [];
    setLoomPiece((x, y, pieceSize, alpha) => current.push({ x, y, size: pieceSize, alpha }));
    const loom = new Loom({ size });
    loom.awake(home(group, "running"), 6);
    // A frame every 25 ms for 1.6 s, which is longer than the celebration lasts.
    for (let i = 0; i < 64; i++) {
      current = [];
      loom.awake(home(group, "succeeded"), 1, 1, 25);
      frames.push(current);
    }
    setLoomPiece(null);
    thrown.set(key, frames);
    return frames;
  };

  const SIZES: Size[] = [
    { w: 360, h: 260 },
    { w: 700, h: 300 },
    { w: 1280, h: 300 },
  ];

  it.each(SIZES)("stays inside the picture of %o while it is seen, and is no more seen where it would be cut off", (size) => {
    const frames = throwing(size);
    const all = frames.flat();
    expect(all.length).toBeGreaterThan(0);
    let seen = 0;
    for (const found of all) {
      if (found.alpha < 0.05) continue;
      seen++;
      const half = found.size / 2;
      expect(found.x, `a piece of ${found.size.toFixed(1)} at (${found.x.toFixed(1)}, ${found.y.toFixed(1)}) alpha ${found.alpha.toFixed(2)}`).toBeGreaterThanOrEqual(half);
      expect(found.x).toBeLessThanOrEqual(size.w - half);
      expect(found.y).toBeGreaterThanOrEqual(half);
      expect(found.y).toBeLessThanOrEqual(size.h - half);
      expect(found.alpha).toBeLessThanOrEqual(1);
    }
    expect(seen).toBeGreaterThan(all.length / 4);
  });

  it("throws as many pieces in each frame, and as large, as the picture is wide: more and larger where it is wide", () => {
    const counts: number[] = [];
    const means: number[] = [];
    for (const size of SIZES) {
      const frames = throwing(size);
      const perFrame = frames.find((found) => found.length > 0)!;
      // Every frame of its second and a half (the 60 frames of 25 ms) throws the same number.
      expect(frames.filter((found) => found.length === perFrame.length).length).toBe(60);
      counts.push(perFrame.length);
      const seen = frames.flat().filter((found) => found.alpha >= 0.05);
      means.push(seen.reduce((sum, found) => sum + found.size, 0) / seen.length);
    }
    expect(counts[0]).toBeLessThan(counts[1]);
    expect(counts[1]).toBeLessThan(counts[2]);
    expect(means[0]).toBeLessThan(means[1]);
    expect(means[1]).toBeLessThan(means[2]);
    expect(counts[2]).toBeLessThanOrEqual(64);
  });

  it("throws fewer, smaller pieces of dust where a task removed, and sparks as it updated, and none after a second and a half", () => {
    const adds = throwing(SIZES[2], "add");
    const removes = throwing(SIZES[2], "remove");
    const updates = throwing(SIZES[2], "update");
    const perFrame = (frames: Piece[][]) => frames.find((found) => found.length > 0)!.length;
    expect(perFrame(removes)).toBe(Math.trunc(perFrame(adds) / 2));
    expect(perFrame(updates)).toBe(perFrame(adds));
    const largest = (frames: Piece[][]) => Math.max(...frames.flat().map((found) => found.size));
    expect(largest(removes)).toBeLessThan(largest(adds));
    // The frames that come 1.5 s after the success throw nothing.
    for (const frames of [adds, removes, updates]) {
      expect(frames[0].length).toBeGreaterThan(0);
      expect(frames[frames.length - 1]).toEqual([]);
    }
  });

  it("fades a piece before it reaches the lower edge, and before its time is out", () => {
    const frames = throwing(SIZES[1]);
    const first = frames[0][0];
    expect(first.alpha).toBeGreaterThan(0.9);
    const last = frames.filter((found) => found.length > 0).pop()!;
    expect(Math.max(...last.map((found) => found.alpha))).toBeLessThan(0.2);
  });

  it("draws a piece as a shape of the weights, turned and scaled, and not at all where it cannot be seen", () => {
    const { painter } = new Loom().recording;
    const shape = vi.spyOn(Painter.prototype, "shape");
    const sc = { p: painter } as unknown as LoomScene;
    const col = { r: 1, g: 2, b: 3, a: 1 };
    piece(sc, 2, 30, 40, 12, 1.5, col);
    expect(shape).toHaveBeenCalledTimes(1);
    const [cubics, x, y, size, turned, drawnCol] = shape.mock.calls[0];
    expect(cubics).toEqual(painter.res.outline(WEIGHT_SHAPES[2]));
    expect([x, y, size, turned, drawnCol]).toEqual([30, 40, 12, 1.5, col]);
    // The turn is kept to one round, as it is on the desktop.
    piece(sc, 0, 1, 2, 3, 2 * Math.PI + 0.5, col);
    expect(shape.mock.calls[1][4]).toBeCloseTo(0.5, 9);
    // Nothing that is not seen: no colour that is clear, no size that is none.
    piece(sc, 0, 1, 2, 3, 0, { ...col, a: 0 });
    piece(sc, 0, 1, 2, 0, 0, col);
    piece(sc, 0, 1, 2, -4, 0, col);
    expect(shape).toHaveBeenCalledTimes(2);
  });
});

describe("the springs of the loom", () => {
  it("move each part on the spring that the desktop gives it", () => {
    const ease = vi.spyOn(LoomState.prototype, "ease");
    const loom = new Loom();
    loom.pointer({ x: 450, y: 200 });
    loom.awake(home("add", "running"), 3);
    const springs = new Map<number, unknown>();
    for (const [i, , spring] of ease.mock.calls) springs.set(i, spring);
    expect(springs.get(L.presence)).toBe(SPRINGS.fastEffects);
    expect(springs.get(L.gazeX)).toBe(SPRINGS.defaultSpatial);
    expect(springs.get(L.gazeY)).toBe(SPRINGS.defaultSpatial);
    expect(springs.get(L.press)).toBe(SPRINGS.fastSpatial);
    expect(springs.get(L.beat)).toBe(SPRINGS.fastSpatial);
    expect(springs.get(L.fly)).toBe(SPRINGS.fastSpatial);
    expect(springs.get(L.row)).toBe(SPRINGS.fastSpatial);
    expect(springs.get(L.cheer)).toBe(SPRINGS.defaultSpatial);
    expect(springs.get(L.glow)).toBe(GLOW_SPRING);
    expect(springs.get(L.dim)).toBe(GLOW_SPRING);
    expect(springs.get(L.stamp)).toBe(SPRINGS.fastSpatial);
    expect(springs.get(L.fall)).toBe(SPRINGS.fastSpatial);
    expect(springs.get(L.pulse)).toBe(PULSE_SPRING);
    for (let g = 0; g < 3; g++) expect(springs.get(L.weight0 + g), `the weight ${g}`).toBe(SPRINGS.slowSpatial);
    expect(GLOW_SPRING).toEqual({ damping: 1, stiffness: 100 });
    expect(PULSE_SPRING).toEqual({ damping: 1, stiffness: 24 });
  });
});

describe("the loom in every size and theme", () => {
  it("is complete where it is low or narrow, and in the dark: no number that is none, no icon that is lacking", { timeout: 60_000 }, () => {
    const pipelines = [
      EMPTY,
      REST,
      WAITING,
      home("add", "queued"),
      home("add", "running"),
      home("add", "succeeded"),
      home("add", "failed"),
      home("add", "cancelled"),
      home("remove", "running"),
      home("update", "succeeded"),
      home("updateall", "running"),
      home("remove", "failed"),
    ];
    for (const [size, theme] of [[wide, "light"], [narrow, "dark"], [{ w: 200, h: 140 }, "light"], [{ w: 900, h: 60 }, "dark"], [{ w: 60, h: 300 }, "light"]] as const) {
      for (const pipeline of pipelines) {
        const loom = new Loom({ size, theme });
        loom.pointer({ x: size.w * 0.6, y: size.h * 0.7 }, true);
        loom.awake(pipeline, 4);
        loom.pointer({ x: -300, y: 1e6 });
        loom.awake(pipeline, 2);
        loom.pointer(null);
        loom.tail(pipeline, 2);
        loom.rest(pipeline);
        expect(loom.recording.missing, `${size.w}x${size.h}`).toEqual([]);
      }
    }
  });

  it("is complete as a task ends in each way, with the celebration and the shake in it", { timeout: 60_000 }, () => {
    for (const group of GROUPS) {
      for (const state of ["succeeded", "failed", "cancelled"] as const) {
        // The celebration of a success is the widest thing that the loom draws, so that it is seen in both sizes; the others in the narrow.
        for (const size of state === "succeeded" ? [narrow, { w: 1280, h: 300 }] : [narrow]) {
          const loom = new Loom({ size, theme: "dark" });
          loom.awake(home(group, "running"), 6);
          // The second and a half that the celebration lasts, and the shake and the washes of a failure, in frames that a slow screen gives.
          loom.awake(home(group, state), 20, 1, 80);
          loom.rest(home(group, state));
          expect(loom.recording.missing, `${group} ${state}`).toEqual([]);
        }
      }
    }
  });

  it("keeps two stripes at the least where the picture is too low for more, and no more than it has the height for", () => {
    const history: Pipeline = {
      current: plugin(20, "addPlugin", "golang", "running"),
      queue: [],
      ended: ["java", "nodejs", "python", "ruby", "maven", "gradle", "php", "dotnet"].map((sdk, i) => plugin(19 - i, "addPlugin", sdk, "succeeded")),
    };
    const names = ["golang", "java", "nodejs", "python", "ruby", "maven", "gradle", "php", "dotnet"];
    const rows = (height: number) => new Loom({ size: { w: 900, h: height } }).rest(history).texts.filter((text) => names.includes(text)).length;
    expect(rows(60)).toBe(2);
    expect(rows(120)).toBe(2);
    for (let height = 140; height <= 400; height += 20) expect(rows(height)).toBeGreaterThanOrEqual(rows(height - 20));
    expect(rows(400)).toBe(8);
  });
});
