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
import { afterEach, describe, expect, it } from "vitest";
import { ACTIVITY_MODES } from "./activity-view";
import {
  choosePicture,
  doingSays,
  FAMILIES,
  FAMILY_MODES,
  familyOf,
  isPictured,
  modeOf,
  OPERATION_FAMILIES,
  parcelTitle,
  pictureSays,
  pipelineOf,
  scenePicture,
  type Family,
} from "./family";
import { setLang } from "./i18n";
import type { Parcel, Pipeline } from "./scene";

afterEach(() => setLang("en"));

const parcelOf = (task: number, operation: string | undefined, status: Parcel["status"], over: Partial<Parcel> = {}): Parcel => ({
  task,
  environment: "local",
  sdk: "go",
  version: "1.24",
  status,
  ...(operation === undefined ? {} : { operation }),
  ...over,
});
const pipeline = (over: Partial<Pipeline> = {}): Pipeline => ({ queue: [], ended: [], ...over });
const tasks = (parcels: Parcel[]): number[] => parcels.map((parcel) => parcel.task);

// The default mapping that the person decided (mygo/core/scene.OperationFamilies, which its own test keeps equal to this table).
describe("the pictures of the functions", () => {
  it("give each operation of vfox its family", () => {
    expect(OPERATION_FAMILIES).toEqual({
      install: "install",
      installUse: "install",
      use: "use",
      unuse: "use",
      addPlugin: "plugins",
      removePlugin: "plugins",
      updatePlugin: "plugins",
      updateAllPlugins: "plugins",
      migrate: "migrate",
      uninstall: "uninstall",
      link: "",
      linkDetect: "",
      aliasSet: "",
      aliasUnset: "",
      doctorAdopt: "",
    });
  });

  it("give each family its picture, which is the conveyor for the installations and another for each of the others", () => {
    expect(FAMILY_MODES).toEqual({ install: "conveyor", use: "orbit", plugins: "loom", migrate: "locks", uninstall: "rhythm" });
    // Every family has one picture, and every picture one family: in the order of the families.
    expect(FAMILIES.map((family) => FAMILY_MODES[family])).toEqual(ACTIVITY_MODES.map((entry) => entry.mode));
    expect(new Set(Object.values(FAMILY_MODES)).size).toBe(FAMILIES.length);
    for (const family of FAMILIES) expect(Object.values(OPERATION_FAMILIES), family).toContain(family);
  });

  it("are chosen by the name of the operation, and the missing name of a parcel is an installation", () => {
    expect(familyOf(undefined)).toBe("install");
    expect(familyOf("")).toBe("install");
    expect(familyOf("use")).toBe("use");
    // What a newer computer sends and this version does not know has no picture; neither has what the prototype has.
    for (const unknown of ["teleport", "Use", "constructor", "toString", "__proto__", "hasOwnProperty"]) expect(familyOf(unknown), unknown).toBe("");
    expect(modeOf("")).toBe("conveyor");
    for (const family of FAMILIES) expect(modeOf(family)).toBe(FAMILY_MODES[family]);
  });

  // The tables of the three implementations are one: the desktop, the phone app and the web interface read the same mapping.
  it("are those of the Go tables of the desktop and the phone app", () => {
    const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");
    const operations = read("../../core/scene/family.go");
    const body = /var OperationFamilies = map\[string\]Family\{([\s\S]*?)\n\}/.exec(operations)?.[1] ?? "";
    const go: Record<string, string> = {};
    const names: Record<string, string> = { FamilyInstall: "install", FamilyUse: "use", FamilyPlugins: "plugins", FamilyMigrate: "migrate", FamilyUninstall: "uninstall", FamilyNone: "" };
    for (const [, operation, family] of body.matchAll(/"(\w+)":\s*(Family\w+),/g)) go[operation] = names[family];
    expect(go).toEqual(OPERATION_FAMILIES);
    const pictures = read("../../ui/picture/families.go");
    const modes = /var FamilyModes = map\[scene\.Family\]Mode\{([\s\S]*?)\n\}/.exec(pictures)?.[1] ?? "";
    const modeNames: Record<string, string> = { ModeConveyor: "conveyor", ModeOrbit: "orbit", ModeLoom: "loom", ModeLocks: "locks", ModeRhythm: "rhythm" };
    const picture: Record<string, string> = {};
    for (const [, family, mode] of modes.matchAll(/scene\.(Family\w+):\s*(Mode\w+),/g)) picture[names[family]] = modeNames[mode];
    expect(picture).toEqual(FAMILY_MODES);
  });
});

// The scenarios of the test of scene.Choose, which this is the twin of.
describe("the picture that the overview draws", () => {
  it("is of the task that runs, an installation before another kind", () => {
    const installs = pipeline({ current: parcelOf(4, undefined, "running"), ended: [parcelOf(2, undefined, "succeeded")] });
    const doing = pipeline({ current: parcelOf(5, "use", "running"), ended: [parcelOf(3, "migrate", "succeeded")] });
    // Both run: the installation, though the other was started later.
    expect(choosePicture(installs, doing)).toEqual({ family: "install", pipeline: installs });
    // Only the other kind runs: its family, with its parcels only.
    const picture = choosePicture({ ...installs, current: undefined }, doing);
    expect([picture.family, picture.pipeline.current?.task, picture.pipeline.ended.length]).toEqual(["use", 5, 0]);
  });

  it("is of the task that was started last, of several that run", () => {
    const older = parcelOf(6, "migrate", "running");
    const newer = parcelOf(9, "addPlugin", "running");
    for (const doing of [pipeline({ current: newer, queue: [older] }), pipeline({ current: older, queue: [newer] }), pipeline({ queue: [older, newer] })]) {
      const picture = choosePicture(pipeline(), doing);
      expect([picture.family, picture.pipeline.current?.task, picture.pipeline.queue.length]).toEqual(["plugins", 9, 0]);
    }
  });

  it("is, where nothing runs and no parcel says when it ended, of the task that was started last of those that ended", () => {
    const installs = pipeline({ ended: [parcelOf(7, undefined, "failed"), parcelOf(2, undefined, "succeeded")] });
    // The newest that ended first, as the pipelines list them: a task that was started earlier may end later (5 ended after 8).
    const ended = [
      parcelOf(5, "uninstall", "succeeded"),
      parcelOf(8, "use", "succeeded"),
      parcelOf(6, "unuse", "failed"),
      parcelOf(3, "uninstall", "succeeded"),
    ];
    const cases: [string, Pipeline, Pipeline, Family, number][] = [
      ["an installation is the last", installs, pipeline({ ended: [ended[0]] }), "install", 7],
      ["another kind is the last", installs, pipeline({ ended }), "use", 8],
      ["only another kind", pipeline(), pipeline({ ended: ended.slice(0, 1) }), "uninstall", 5],
      ["two of another kind", pipeline(), pipeline({ ended: ended.slice(2) }), "use", 6],
    ];
    for (const [name, one, other, family, shown] of cases) {
      const picture = choosePicture(one, other);
      const parcel = picture.pipeline.current ?? picture.pipeline.ended[0];
      expect([name, picture.family, parcel?.task]).toEqual([name, family, shown]);
      for (const parcel of picture.pipeline.ended) expect(familyOf(parcel.operation), name).toBe(family);
    }
  });

  // A task that was started first may end last, as the tasks of other environments run beside each other: where the parcels say when
  // their tasks ended, the picture is of the one that ended last, and where one says none, the numbers decide.
  it("is, where the parcels say when they ended, of the task that ended last", () => {
    const install = parcelOf(4, undefined, "failed");
    const use = parcelOf(5, "use", "succeeded");
    const migrate = parcelOf(6, "migrate", "succeeded");
    const at = (parcel: Parcel, ended: number): Parcel => ({ ...parcel, ended });
    const bare = (one: Pipeline): Pipeline => ({ ...one, ended: one.ended.map(({ ended: _ended, ...parcel }) => parcel) });
    const cases: [string, Pipeline, Pipeline, Family, number, Family][] = [
      ["the installation was started first and ended last", pipeline({ ended: [at(install, 9000)] }), pipeline({ ended: [at(use, 5000)] }), "install", 4, "use"],
      ["the use was started last and ended last", pipeline({ ended: [at(install, 5000)] }), pipeline({ ended: [at(use, 9000)] }), "use", 5, "use"],
      ["of two kinds, the one that was started first ended last", pipeline(), pipeline({ ended: [at(use, 9000), at(migrate, 4000)] }), "use", 5, "migrate"],
      ["one says its end and the other does not", pipeline({ ended: [at(install, 9000)] }), pipeline({ ended: [use] }), "use", 5, "use"],
      ["both end in the same millisecond", pipeline({ ended: [at(install, 7000)] }), pipeline({ ended: [at(use, 7000)] }), "use", 5, "use"],
    ];
    for (const [name, one, other, family, shown, ofTheNumbers] of cases) {
      const picture = choosePicture(one, other);
      expect([name, picture.family, picture.pipeline.ended[0]?.task]).toEqual([name, family, shown]);
      // Told apart from the numbers, which the same parcels without their ends would be chosen by.
      expect([name, choosePicture(bare(one), bare(other)).family]).toEqual([name, ofTheNumbers]);
    }
  });

  it("is of what waits only where nothing runs or ended", () => {
    const waiting = pipeline({ queue: [parcelOf(3, "migrate", "queued")] });
    expect(choosePicture(pipeline(), waiting).family).toBe("migrate");
    const installing = pipeline({ queue: [parcelOf(2, undefined, "queued")] });
    expect(choosePicture(installing, waiting).family).toBe("install");
    // What ended is shown before what waits, as the conveyor does.
    expect(choosePicture(installing, { ...waiting, ended: [parcelOf(1, "use", "succeeded")] }).family).toBe("use");
    const nothing = choosePicture(pipeline(), pipeline());
    expect([nothing.family, isPictured(nothing), nothing.pipeline]).toEqual(["", false, pipeline()]);
  });

  it("ignores what this version does not know, and does not let it hide what it does", () => {
    const strange = parcelOf(9, "teleport", "running");
    const doing = pipeline({
      current: strange,
      queue: [parcelOf(8, "teleport", "queued")],
      ended: [parcelOf(10, "teleport", "succeeded"), parcelOf(4, "use", "succeeded")],
    });
    const picture = choosePicture(pipeline(), doing);
    expect([picture.family, picture.pipeline.current, picture.pipeline.queue.length, picture.pipeline.ended.length]).toEqual(["use", undefined, 0, 1]);
    expect(choosePicture(pipeline(), pipeline({ current: strange, ended: [parcelOf(10, "teleport", "succeeded")] })).family).toBe("");
  });

  it("is the conveyor of the installations where the computer says only those", () => {
    const old = { pipeline: pipeline({ current: parcelOf(4, undefined, "running", { stage: "download", progress: 0.4 }), queue: [parcelOf(5, undefined, "queued")] }) };
    const picture = scenePicture(old);
    expect([picture.family, picture.pipeline]).toEqual(["install", old.pipeline]);
    expect(scenePicture({ pipeline: pipeline() }).family).toBe("");
  });

  it("does not make a new pipeline for an installation, so that the picture is not woken by what it has seen", () => {
    const installs = pipeline({ ended: [parcelOf(2, undefined, "succeeded")] });
    expect(choosePicture(installs, pipeline()).pipeline).toBe(installs);
  });
});

describe("the pipeline of a family", () => {
  it("holds its parcels only: the one that runs, those that wait, and those that ended", () => {
    const doing = pipeline({
      current: parcelOf(9, "removePlugin", "running"),
      queue: [parcelOf(5, "use", "running"), parcelOf(6, "addPlugin", "queued"), parcelOf(7, "use", "queued"), parcelOf(8, "updateAllPlugins", "queued")],
      ended: [parcelOf(4, "unuse", "failed"), parcelOf(3, "updatePlugin", "succeeded"), parcelOf(2, "use", "cancelled")],
    });
    const plugins = pipelineOf(doing, "plugins");
    expect([plugins.current?.task, tasks(plugins.queue), tasks(plugins.ended)]).toEqual([9, [6, 8], [3]]);
    // A task that runs beside another that was started later is the current one, where the other is of another family.
    const use = pipelineOf(doing, "use");
    expect([use.current?.task, tasks(use.queue), tasks(use.ended)]).toEqual([5, [7], [4, 2]]);
    expect(pipelineOf(doing, "migrate")).toEqual({ queue: [], ended: [] });
    // What was cut leaves the pipeline as it was.
    expect([doing.current?.task, doing.queue.length, doing.ended.length]).toEqual([9, 4, 3]);
  });
});

describe("what a picture says of itself", () => {
  it("is, for an installation, what the conveyor says", () => {
    const installs = pipeline({ current: parcelOf(4, undefined, "running", { sdk: "java", version: "25" }) });
    expect(pictureSays(choosePicture(installs, pipeline()))).toBe("Installing java 25");
    expect(pictureSays({ family: "install", pipeline: pipeline({ queue: [parcelOf(1, undefined, "queued")] }) })).toBe("1 waiting");
  });

  it("is, for another family, its task in the words of the tasks", () => {
    const say = (operation: string, status: Parcel["status"], over: Partial<Parcel> = {}) => {
      const parcel = parcelOf(5, operation, status, over);
      const doing = status === "running" ? pipeline({ current: parcel }) : status === "queued" ? pipeline({ queue: [parcel] }) : pipeline({ ended: [parcel] });
      return pictureSays(choosePicture(pipeline(), doing));
    };
    expect(say("use", "running")).toBe("Use go@1.24");
    expect(say("unuse", "succeeded")).toBe("Unuse go@1.24: done");
    expect(say("uninstall", "failed", { version: "1.22" })).toBe("Uninstall go@1.22 failed");
    expect(say("addPlugin", "queued", { sdk: "golang", version: "" })).toBe("Add plugin golang · Queued");
    expect(say("updatePlugin", "cancelled", { sdk: "golang", version: "" })).toBe("Update golang · Cancelled");
    expect(say("migrate", "running", { sdk: "", version: "", target: "/data/sdks" })).toBe("Move installed versions to /data/sdks");
    setLang("zh");
    expect(say("use", "succeeded")).toContain("go@1.24");
    expect(say("use", "succeeded")).toContain("已完成");
  });

  it("says nothing of a stage, which only an installation has", () => {
    expect(parcelTitle(parcelOf(5, "use", "running"))).toBe("Use go@1.24");
    expect(parcelTitle(parcelOf(5, undefined, "running"))).toBe("Install go@1.24");
    expect(doingSays("Use go@1.24", "running")).toBe("Use go@1.24");
  });
});
