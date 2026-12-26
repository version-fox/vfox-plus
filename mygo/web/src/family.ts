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

// The pictures of the functions (docs/en/dev/design-system.md#the-pictures-of-the-functions): the picture of the overview is not
// chosen by the person but by the family of the task that it shows. This is mygo/core/scene/family.go and
// mygo/ui/picture/families.go in another language, and the tables of the three are kept equal by tests (family.test.ts, and
// family_web_test.go of those packages, which read this file).

import type { ActivityMode } from "./activity-view";
import type { Task } from "./api";
import { t, tf } from "./i18n";
import { pipelineSays, shownParcel, type Parcel, type Pipeline, type Scene } from "./scene";
import { taskTitle } from "./task-text";

/** A kind of work that has a picture of its own: the installation of a version, the switch of the version in use, the work on the
 * plugins, the move of the folder of the versions, and the removal of a version. */
export type Family = "install" | "use" | "plugins" | "migrate" | "uninstall";

/** The families that have a picture, in the order that the choice of the picture looks at them (scene.Families). */
export const FAMILIES: readonly Family[] = ["install", "use", "plugins", "migrate", "uninstall"];

/**
 * The family of each operation of vfox that the application runs as a task, by the name that the task gives the operation
 * (scene.OperationFamilies): the one table that says which function has which picture. An operation with no picture is listed all
 * the same, with the empty family, so that a new operation that is in no list fails a test.
 */
export const OPERATION_FAMILIES: Readonly<Record<string, Family | "">> = {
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
};

/** The picture that each family has (picture.FamilyModes). */
export const FAMILY_MODES: Readonly<Record<Family, ActivityMode>> = {
  install: "conveyor",
  use: "orbit",
  plugins: "loom",
  migrate: "locks",
  uninstall: "rhythm",
};

/**
 * The family of an operation: the installation for the missing name of a parcel of the conveyor, and none (the empty family) for an
 * operation that has no picture or that this version does not know, as of a newer computer (scene.FamilyOf).
 */
export function familyOf(operation: string | undefined): Family | "" {
  if (!operation) return "install";
  return Object.prototype.hasOwnProperty.call(OPERATION_FAMILIES, operation) ? OPERATION_FAMILIES[operation] : "";
}

/** What the picture of the overview shows: the family of the work that it pictures, and the parcels of that family, as the conveyor
 * gets them. The family is empty where there is nothing to picture (scene.Picture). */
export interface Pictured {
  family: Family | "";
  pipeline: Pipeline;
}

const emptyPipeline = (): Pipeline => ({ queue: [], ended: [] });

// The parcel that runs and was started last, of a family that has a picture of its own and is no installation.
function newestRunning(doing: Pipeline): Parcel | null {
  let best: Parcel | null = null;
  for (const parcel of [...(doing.current ? [doing.current] : []), ...doing.queue]) {
    const family = familyOf(parcel.operation);
    if (parcel.status !== "running" || family === "" || family === "install") continue;
    if (!best || parcel.task > best.task) best = parcel;
  }
  return best;
}

/**
 * The pipeline of the parcels of one family, as the conveyor gets them: the one that runs and was started last as the current one,
 * the others that run or wait after it, the oldest first, and those that ended, the newest first. The parcels of the others are
 * left out (scene.Pipeline.Of).
 */
export function pipelineOf(pipeline: Pipeline, family: Family): Pipeline {
  const active = [...(pipeline.current ? [pipeline.current] : []), ...pipeline.queue].filter((parcel) => familyOf(parcel.operation) === family);
  // What runs and was started last is current, as the conveyor of the installations has it.
  let at = -1;
  active.forEach((parcel, i) => {
    if (parcel.status === "running" && (at < 0 || parcel.task > active[at].task)) at = i;
  });
  const of: Pipeline = { queue: active.filter((_, i) => i !== at), ended: pipeline.ended.filter((parcel) => familyOf(parcel.operation) === family) };
  if (at >= 0) of.current = active[at];
  return of;
}

function pictureOf(family: Family | "", installs: Pipeline, doing: Pipeline): Pictured {
  if (family === "install") return { family, pipeline: installs };
  return family === "" ? { family, pipeline: emptyPipeline() } : { family, pipeline: pipelineOf(doing, family) };
}

/**
 * Whether the task of the parcel ended after that of the other: by the time that each says it ended at, and by the task numbers,
 * which grow as tasks are started, where one of them says none or both say the same. A task that was started first may end last, as
 * the tasks of other environments run beside each other, and then its end is what the picture is to show (scene.endedAfter).
 */
function endedAfter(parcel: Parcel, other: Parcel): boolean {
  if (parcel.ended && other.ended && parcel.ended !== other.ended) return parcel.ended > other.ended;
  return parcel.task > other.task;
}

/**
 * The picture of the overview for the installations and the other tasks of the computer, which no person chooses: the family of the
 * task that runs, an installation before another kind and, of several that run, the one that was started last; else the family of
 * the task that ended last (see endedAfter), each family counted by the parcel that it shows; else the family of the first that
 * waits. The parcels of the picture are those of that family only (scene.Choose).
 */
export function choosePicture(installs: Pipeline, doing: Pipeline = emptyPipeline()): Pictured {
  if (installs.current) return { family: "install", pipeline: installs };
  const running = newestRunning(doing);
  if (running) return pictureOf(familyOf(running.operation), installs, doing);
  // The parcel that each family shows is the first that ended of it, as the conveyor shows it.
  let best: Parcel | undefined = installs.ended[0];
  const seen = new Set<Family>();
  for (const parcel of doing.ended) {
    const family = familyOf(parcel.operation);
    if (family === "" || family === "install" || seen.has(family)) continue;
    seen.add(family);
    if (!best || endedAfter(parcel, best)) best = parcel;
  }
  if (best) return pictureOf(familyOf(best.operation), installs, doing);
  if (installs.queue.length) return { family: "install", pipeline: installs };
  for (const parcel of doing.queue) {
    const family = familyOf(parcel.operation);
    if (family !== "" && family !== "install") return pictureOf(family, installs, doing);
  }
  return { family: "", pipeline: emptyPipeline() };
}

/** The picture of the overview that a scene says (what a computer that says only the installations has is the conveyor, as before). */
export function scenePicture(scene: Pick<Scene, "pipeline" | "doing">): Pictured {
  return choosePicture(scene.pipeline, scene.doing);
}

/** The picture of a family: its mode, or the conveyor where there is no family (the picture of nothing is not drawn). */
export function modeOf(family: Family | ""): ActivityMode {
  return family === "" ? "conveyor" : FAMILY_MODES[family];
}

/** Whether there is a picture to draw: the work of some family that the person can see. */
export function isPictured(picture: Pictured): boolean {
  return picture.family !== "";
}

/** What the task of a parcel does as the lists of the tasks name it: "Install nodejs@24.11.0", "Use go@1.24",
 * "Move installed versions to /data/sdks". */
export function parcelTitle(parcel: Parcel): string {
  return taskTitle({
    // An operation that this version does not know, of a newer computer, is said by its name, as the lists of the tasks say it.
    operation: (parcel.operation || "install") as Task["operation"],
    sdk: parcel.sdk,
    version: parcel.version,
    // The folder that the versions move to is what the command line of the task ends with.
    commandLine: parcel.operation === "migrate" ? "vfox migrate " + (parcel.target ?? "") : "",
  });
}

/**
 * What a task that is no installation does, or did, as the snack bar says it: its title, as done (taskSucceeded) or as failed
 * (taskFailedTitle) where it ended so, and with how it stands after it where it waits or was cancelled. A task that runs is its
 * title (picture.DoingSays).
 */
export function doingSays(title: string, status: Parcel["status"]): string {
  switch (status) {
    case "succeeded":
      return tf("taskSucceeded", { title });
    case "failed":
      return tf("taskFailedTitle", { title });
    case "queued":
      return title + " · " + t("statusQueued");
    case "cancelled":
      return title + " · " + t("statusCancelled");
    default:
      return title;
  }
}

/**
 * What a picture says of itself, its accessible name: of an installation what the conveyor says, of another family what its task
 * says in the words of the tasks, and, where no parcel is shown, how many wait. Where only tasks of another family wait, the first
 * of them is what the picture says (picture.Says).
 */
export function pictureSays(picture: Pictured): string {
  const { family, pipeline } = picture;
  if (family === "install" || family === "") return pipelineSays(pipeline);
  const parcel = shownParcel(pipeline) ?? pipeline.queue[0];
  if (!parcel) return tf("conveyorQueued", { count: pipeline.queue.length });
  return doingSays(parcelTitle(parcel), parcel.status);
}
