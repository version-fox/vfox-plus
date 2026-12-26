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

// What the pages read from the application: the inventory, the projects and the
// doctor of the environment that is shown, and the tasks of every environment.
// The events of the application say what changed, and a burst of them reads each
// once more, not once for each.

import { api, ApiError, apiIn, messageOf, showError, type DoctorReport, type Group, type Inventory, type Notices, type Projects, type Shells, type StorageFolder, type SystemSDKs, type Task } from "./api";
import { scenePicture } from "./family";
import { normalizeNotices } from "./notices-model";
import { update } from "./render";
import type { Scene } from "./scene";
import { inOrder } from "./serial";
import { state, type Read } from "./state";
import { applyTheme, type Theme } from "./theme";

/**
 * Runs `load` once at a time for what `key` names, such as the environment that is shown: a call while it runs makes it
 * run once more when it is done, for what changed meanwhile, and a call for another key runs at once, without waiting
 * for a slow answer about the last one. A call answers what the run that it waited for answered, the last one of it.
 */
export function coalesced<T>(load: () => Promise<T>, key: () => string = () => ""): () => Promise<T> {
  const runs = new Map<string, { again: boolean; done?: Promise<T> }>();
  return () => {
    const name = key();
    const running = runs.get(name);
    if (running) {
      running.again = true;
      return running.done!;
    }
    const run: { again: boolean; done?: Promise<T> } = { again: false };
    runs.set(name, run);
    run.done = (async () => {
      try {
        let answer: T;
        do {
          run.again = false;
          answer = await load();
        } while (run.again && key() === name);
        return answer;
      } finally {
        runs.delete(name);
      }
    })();
    return run.done;
  };
}

// What the loads of the environment that is shown are named by.
const shownEnvironment = () => state.environment;

/** The inventory with an empty list in the place of the versions that a plugin without any has none of (null). */
export function normalizeInventory(inventory: Inventory): Inventory {
  for (const sdk of inventory.installed?.value ?? []) sdk.Versions ??= [];
  return inventory;
}

type Listener = () => void;

const inventoryListeners: Listener[] = [];
const taskListeners: ((tasks: Task[], read: number) => void)[] = [];

/** Calls `listener` after each inventory that was read. */
export function onInventory(listener: Listener): void {
  inventoryListeners.push(listener);
}

/** Calls `listener` with each list of the tasks, before the page shows it, and the number of the read that it came from (`taskReadsSoFar`). */
export function onTasks(listener: (tasks: Task[], read: number) => void): void {
  taskListeners.push(listener);
}

// The reads of the list of the tasks are numbered as they are sent. A change that queued tasks notes how many had been sent when the computer
// answered it, and so tells the lists that were asked for after the answer, which hold every task that is not gone, from those that were
// asked for before it and are handled after it, which may not hold them yet (tasks.ts: endedIn).
let taskReadsSent = 0;

/** How many reads of the list of the tasks have been sent: the number of the last, and a read that is sent from now on has a greater one. */
export function taskReadsSoFar(): number {
  return taskReadsSent;
}

// The reads of the inventory and of the projects are numbered as they are sent. An answer that comes back after a
// later read of the same environment was applied is not applied, so that an old answer never shows the state from
// before a change. The call that asked for it gets it all the same where the page shows what a later read said,
// which is then as new: not where the page shows nothing newer, as where the later read failed, or where the page
// dropped what it showed as the environment was switched. The reads of another environment are no later ones of
// this one: each environment has its own latest answer.
interface Latest {
  /** The number of the last read that was answered, with what it read or with a failure. */
  applied: number;
  /** The number of the last read whose answer the page took. */
  shown: number;
}

let readsSent = 0;
const inventoryLatest = new Map<string, Latest>();
const projectsLatest = new Map<string, Latest>();

function latestOf(reads: Map<string, Latest>, environment: string): Latest {
  let latest = reads.get(environment);
  if (!latest) reads.set(environment, (latest = { applied: 0, shown: 0 }));
  return latest;
}

// Reads the inventory: what it read, or null where it could not, or where another environment is shown by then. `of` is an environment whose
// inventory is read whatever the page shows, for what goes on there, and given also where the page shows another one by then; the page takes
// it where it still shows that one.
async function readInventory(query = "", of?: string): Promise<Inventory | null> {
  const environment = of ?? state.environment;
  const sent = ++readsSent;
  const latest = latestOf(inventoryLatest, environment);
  try {
    const path = `/api/inventory${query}`;
    const inventory = normalizeInventory((await (of === undefined ? api(path) : apiIn(of, path))) as Inventory);
    // An answer about another environment than the one that is shown by then is none of the page's, and is for the caller that asked for
    // that environment, unless a later read of it was answered meanwhile, which may say something else.
    if (environment !== state.environment) return of === undefined || sent < latest.applied ? null : inventory;
    // As with the projects (readProjects): the event of the reading that a refresh asks for has the page read the inventory again, which may be
    // answered first.
    if (sent < latest.applied) return sent < latest.shown && state.inventory ? inventory : null;
    latest.applied = latest.shown = sent;
    state.inventory = inventory;
    state.inventoryError = "";
    inventoryListeners.forEach((listener) => listener());
    update();
    return inventory;
  } catch (error) {
    if (environment !== state.environment || sent < latest.applied) return null;
    latest.applied = sent;
    showError(messageOf(error));
    // Where nothing was read, the pages say why, with a way to ask again, and not that they are still reading.
    if (!state.inventory) {
      state.inventoryError = messageOf(error);
      update();
    }
    return null;
  }
}

/**
 * What an Undo may go by once the read that it waited for is answered: what that read says, and what the page shows by then, which is what a later
 * read said where one was answered first. Neither stands for the other: an Undo writes only where both leave room for it. Null where either of them
 * does not say what a section holds: there is none, vfox does not run, or the section was not read to its end without an error. `environment` is that
 * of the change, where the Undo goes on there: the page has nothing of it where it shows another one, so that what was read alone says.
 */
export function knownNow(read: Inventory | null | undefined, section: "installed" | "config", environment = state.environment): Inventory[] | null {
  const says = (inventory: Inventory | null | undefined): inventory is Inventory =>
    !!inventory && inventory.vfox.availability === "ready" && !inventory[section].loading && !inventory[section].error;
  const counted = environment === state.environment ? [read, state.inventory] : [read];
  return counted.every(says) ? counted : null;
}

export const loadInventory = coalesced(() => readInventory(), shownEnvironment);
/** Reads the installed plugins anew, as the application asks vfox again, such as after a change that it did not make. */
export const reloadInstalled = coalesced(() => readInventory("?refresh=installed"), shownEnvironment);
/** `reloadInstalled` for an environment that the page may no longer show by then, as an Undo that goes on there reads its versions. */
export const reloadInstalledOf = (environment: string): Promise<Inventory | null> => readInventory("?refresh=installed", environment);
/**
 * Reads the configuration of vfox anew, which a terminal may have changed, in an environment that the page may no longer show by then, as an
 * Undo that goes on there does.
 */
export const reloadConfigOf = (environment: string): Promise<Inventory | null> => readInventory("?refresh=config", environment);
/** Reads the plugin registry anew, and the installed plugins with it. */
export const reloadRegistry = coalesced(() => readInventory("?refresh=registry"), shownEnvironment);

/** Reads the tasks: what it read, or null where it could not. */
export const loadTasks = coalesced(async (): Promise<Task[] | null> => {
  const read = ++taskReadsSent;
  try {
    const tasks = (await api("/api/tasks")) as Task[];
    taskListeners.forEach((listener) => listener(tasks, read));
    state.tasks = tasks;
    state.tasksLoaded = true;
    update();
    return tasks;
  } catch (error) {
    showError(messageOf(error));
    return null;
  }
});

// Reads the projects: what it read, or null where it could not, or where another environment is shown by then. `of` is an environment whose
// projects are read whatever the page shows, for what goes on there, and given also where the page shows another one by then; the page takes
// them where it still shows that one.
async function readProjects(query = "", of?: string): Promise<Projects | null> {
  const environment = of ?? state.environment;
  const sent = ++readsSent;
  const latest = latestOf(projectsLatest, environment);
  let projects: Projects | null = null;
  try {
    const path = `/api/projects${query}`;
    projects = (await (of === undefined ? api(path) : apiIn(of, path))) as Projects;
    // As with the inventory (readInventory): none of the page's, and for the caller that asked for the environment unless a later read of it
    // was answered meanwhile.
    if (environment !== state.environment) return of === undefined || sent < latest.applied ? null : projects;
    // A read that was sent later was answered first, as one that an event has the page make while the computer reads what a refresh asked for:
    // the page keeps that one. What the computer read for this call is still what its caller asked for, which an Undo goes by.
    if (sent < latest.applied) return sent < latest.shown && state.projects ? projects : null;
    latest.applied = latest.shown = sent;
    state.projects = projects;
    state.projectsError = "";
    void loadGroups();
  } catch (error) {
    if (environment !== state.environment || sent < latest.applied) return null;
    latest.applied = sent;
    state.projectsError = messageOf(error);
  }
  update();
  return projects;
}

/** Reads the groups of the projects: a computer without them (an older vfox+) has none to show. */
export const loadGroups = coalesced(async (): Promise<Group[] | null> => {
  const environment = state.environment;
  try {
    const answer = (await api("/api/groups")) as { groups?: Group[] };
    if (environment !== state.environment) return null;
    state.groups = answer.groups ?? [];
  } catch {
    if (environment !== state.environment) return null;
    state.groups ??= [];
  }
  update();
  return state.groups;
}, shownEnvironment);

export const loadProjects = coalesced(() => readProjects(), shownEnvironment);
/** Reads the projects anew, with what their .vfox.toml files say now: they change by hand, too. */
export const reloadProjects = coalesced(() => readProjects("?refresh=true"), shownEnvironment);
/** `reloadProjects` for an environment that the page may no longer show by then, as an Undo that goes on there reads its projects. */
export const reloadProjectsOf = (environment: string): Promise<Projects | null> => readProjects("?refresh=true", environment);

export const loadDoctor = coalesced(async () => {
  const environment = state.environment;
  const doctor = state.doctor;
  doctor.loading = true;
  doctor.stale = false;
  update();
  try {
    const report = (await api("/api/doctor")) as DoctorReport;
    if (environment !== state.environment || doctor !== state.doctor) return;
    doctor.report = report;
    doctor.error = "";
  } catch (error) {
    if (environment !== state.environment || doctor !== state.doctor) return;
    doctor.report = null;
    doctor.error = messageOf(error);
  }
  doctor.loading = false;
  update();
}, shownEnvironment);

/** The line that the requests about the notices of an environment wait in: a read does not overtake a mark that was asked before it. */
export const noticeLine = (environment: string) => "notices:" + environment;

/** Whether an error says that the computer has no notices: a vfox+ older than this page has no such route, and the environment is there. */
export function isOldComputer(error: unknown): boolean {
  return error instanceof ApiError && error.status === 404 && error.code !== "noSuchEnvironment";
}

// The environment that was shown when a read of the notices was asked is not the one that is shown by the time that it is its turn: its
// answer is none of this page's, and the request is not made.
class Superseded extends Error {}

/**
 * Asks the computer for the notices of an environment, once the requests that were asked before it are over. A read is not made where the page
 * shows another environment by then. A mark (`marking`), which the person asked for, is made all the same: its request names its environment.
 */
export function askNotices(environment: string, request: () => Promise<Notices>, marking = false): Promise<Notices> {
  return inOrder(noticeLine(environment), async () => {
    if (!marking && environment !== state.environment) throw new Superseded();
    return normalizeNotices(await request());
  });
}

/** Whether an error is that of a request that was not made, as the environment that it was for is not shown any more. */
export const wasSuperseded = (error: unknown): boolean => error instanceof Superseded;

/**
 * Reads the notices of the environment that is shown: what needs attention, and what became of it, as the computer decides it. The
 * page shows what the computer said with the marks that it has not answered yet, so that an answer that is older than a mark does
 * not take it back (docs/en/dev/ui-spec.md#notices). A computer that has no such route is said to be old; what was read before
 * stays where reading fails.
 */
export const loadNotices = coalesced(async () => {
  const environment = state.environment;
  const store = state.notices;
  store.loading = true;
  update();
  try {
    const answer = await askNotices(environment, () => api("/api/notices") as Promise<Notices>);
    if (environment !== state.environment || store !== state.notices) return;
    store.confirmed = answer;
    store.error = "";
    store.old = false;
  } catch (error) {
    if (environment !== state.environment || store !== state.notices || wasSuperseded(error)) return;
    if (isOldComputer(error)) {
      store.old = true;
      store.error = "";
      store.confirmed = null;
    } else {
      store.error = messageOf(error);
    }
  }
  store.loading = false;
  update();
}, shownEnvironment);

// Reads what `of` keeps of the environment, from `path`, or has the application look again where it is asked to; what was
// read stays where that fails.
function read<T>(of: () => Read<T>, path: string): () => Promise<void> {
  return coalesced(async () => {
    const environment = state.environment;
    const kept = of();
    const anew = kept.anew;
    const query = anew ? "?refresh=true" : "";
    kept.loading = true;
    kept.stale = false;
    kept.anew = false;
    update();
    try {
      const value = (await api(path + query)) as T;
      if (environment !== state.environment || kept !== of()) {
        // The answer is dropped, so the read that was asked anew is still owed: the next one of the environment asks again.
        if (anew) kept.anew = true;
        return;
      }
      kept.value = value;
      kept.error = "";
    } catch (error) {
      if (environment !== state.environment || kept !== of()) {
        if (anew) kept.anew = true;
        return;
      }
      kept.error = messageOf(error);
    }
    kept.loading = false;
    update();
  }, shownEnvironment);
}

/** Reads the shells of the environment, and where vfox is activated in them. */
export const loadShells = read<Shells>(() => state.shells, "/api/shells");
/** Reads the SDKs of the system, which the application looks for in the background. */
export const loadSystem = read<SystemSDKs>(() => state.system, "/api/system");
/** Reads where the versions are installed, and whether a move of them was interrupted. */
export const loadStorage = read<StorageFolder>(() => state.storage, "/api/storage");

/** Has the pages read the shells, the SDKs of the system or the folder of the versions again, as soon as they show them. */
export function outdate(...reads: ("shells" | "system" | "storage")[]): void {
  for (const name of reads) state[name].stale = true;
  update();
}

/** Has the application look again for the shells or the SDKs of the system, and reads them. */
export function lookAgain(name: "shells" | "system"): void {
  state[name].anew = true;
  void (name === "shells" ? loadShells() : loadSystem());
}

/** Reads what the pictures of the overview show of the environment; the one that was read stays where that fails. */
export const loadScene = coalesced(async () => {
  const environment = state.environment;
  try {
    const scene = (await api("/api/scene")) as Scene;
    if (environment !== state.environment) return;
    state.scene = scene;
    state.pipeline = scene.pipeline;
    // A computer that says only the installations has no `doing`: its picture is the conveyor, as before.
    state.doing = scene.doing ?? null;
    state.picture = scenePicture(scene);
    state.sceneFailed = false;
  } catch {
    if (environment !== state.environment) return;
    state.sceneFailed = true;
  }
  update();
}, shownEnvironment);

/** Has the overview read the scene again, as soon as it shows it. */
export function sceneChanged(): void {
  state.sceneStale = true;
  update();
}

/** Reads the colours of the application, which the page takes on. */
export const loadTheme = coalesced(async () => {
  try {
    applyTheme((await api("/api/theme")) as Theme);
  } catch {
    /* the page keeps its colours */
  }
});

/** Reads everything that the pages show again; anew has the application read the projects again, too. */
export function refreshAll(anew = false): Promise<unknown> {
  state.doctor.stale = true;
  state.sceneStale = true;
  state.shells.stale = true;
  state.system.stale = true;
  state.storage.stale = true;
  state.shells.anew ||= anew;
  state.system.anew ||= anew;
  update();
  return Promise.all([anew ? reloadInstalled() : loadInventory(), loadTasks(), anew ? reloadProjects() : loadProjects(), loadNotices()]);
}
