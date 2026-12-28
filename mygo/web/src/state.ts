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

import type { Device, DoctorReport, Environments, Group, Installer, Inventory, Notices, Pairing, Projects, Shells, StorageFolder, SystemSDKs, Task, TaskStatus, WebState } from "./api";
import type { Route } from "./route";
import type { Pictured } from "./family";
import type { Pipeline, Scene } from "./scene";
import { LOCAL } from "./scope";
import type { DetailState } from "./sdk-data";

/** What the doctor of vfox said of the environment last. */
export interface Doctor {
  report: DoctorReport | null;
  error: string;
  loading: boolean;
  /** Whether something changed since the report, which the page asks for again once it shows it. */
  stale: boolean;
}

export function emptyDoctor(): Doctor {
  return { report: null, error: "", loading: false, stale: true };
}

/** A mark of notices that was asked of the computer and has no answer yet, which the page shows as done already. */
export interface NoticeMark {
  /** The notices that the mark changes, by what the page showed when it was made. */
  ids: string[];
  /** Whether it marks them as read, and else as new again. */
  read: boolean;
  /** When it was made, as the computer writes a time (RFC 3339): the time of reading that the page shows meanwhile. */
  at: string;
}

/**
 * The notices of the environment: what the computer said of them last, and the marks that it has not answered yet. The page shows
 * the marks applied to what the computer said (noticesOf), so that a mark is seen at once, a mark that failed is put back by
 * dropping it, and what the computer says again meanwhile, which may be older than a mark, does not undo it.
 */
export interface NoticeStore {
  /** What the computer answered last, null until it answers. */
  confirmed: Notices | null;
  /** The marks that wait for their answer, in the order that they were asked in. */
  marks: NoticeMark[];
  /** Why the computer could not say them; empty where it did. */
  error: string;
  loading: boolean;
  /** Whether the computer has no notices (a vfox+ older than this page): the pages say so, and work out none of their own. */
  old: boolean;
}

export function emptyNotices(): NoticeStore {
  return { confirmed: null, marks: [], error: "", loading: false, old: false };
}

/** What a read of the shells or of the SDKs of the system answered last, as the doctor's. */
export interface Read<T> {
  value: T | null;
  error: string;
  loading: boolean;
  /** Whether something changed since, which the page asks for again once it shows it. */
  stale: boolean;
  /** Whether the next read has the application look again. */
  anew: boolean;
  /** The version of vfox that the next read has the computer plan, "" for the latest, or null for none asked. */
  choose?: string | null;
}

export function emptyRead<T>(): Read<T> {
  return { value: null, error: "", loading: false, stale: true, anew: false, choose: null };
}

// The mutable session state of the single page. One object on purpose: every
// page reads the same inventory, tasks and projects, like the single page it is.
export const state = {
  route: { page: "overview" } as Route,
  /** The destination that the navigation marks, which the tasks keep from where they were opened. */
  destination: "overview" as "overview" | "projects" | "toolchain" | "settings",
  /** The ID of the environment whose vfox the page shows. */
  environment: LOCAL as string,
  environments: null as Environments | null,
  inventory: null as Inventory | null,
  /** Why the inventory could not be read, where none was read; empty where it was. */
  inventoryError: "",
  tasks: [] as Task[],
  tasksLoaded: false,
  prevTasks: {} as Record<number, TaskStatus>,
  projects: null as Projects | null,
  projectsError: "",
  /** The groups of the projects of the environment, or null before they are read. */
  groups: null as Group[] | null,
  /** The folder of the project that the details showed last, which they keep while it is listed. */
  shownProject: null as string | null,
  /** The installations of the conveyor, those of every environment, as the scene said them last. */
  pipeline: null as Pipeline | null,
  /** The tasks of the other functions that have a picture, those of every environment, as the scene said them last. */
  doing: null as Pipeline | null,
  /** The picture of the overview, which the family of the task that it shows chooses (family.ts), made once as the scene is read. */
  picture: null as Pictured | null,
  /** What the pictures of the overview show of the environment, and whether it could not be read. */
  scene: null as Scene | null,
  sceneFailed: false,
  /** Whether something changed since the scene was read, which the overview asks for again once it shows. */
  sceneStale: true,
  doctor: emptyDoctor(),
  /** What needs attention in the environment, and what became of it, as the computer decides it. */
  notices: emptyNotices(),
  /** The shells of the environment, and the SDKs of its system that vfox does not manage yet. */
  shells: emptyRead<Shells>(),
  system: emptyRead<SystemSDKs>(),
  /** The folder of the installed versions, which the settings read. */
  storage: emptyRead<StorageFolder>(),
  /** Installing vfox in the environment, which the dialog of the installer reads. */
  installer: emptyRead<Installer>(),
  /** Whether the computer installs vfox, which an older vfox+ does not; null until it says. */
  installable: null as boolean | null,
  /** The plugin whose details the toolchain shows. */
  detail: null as DetailState | null,
  web: null as WebState | null,
  /** The devices that are paired with the computer, as it said them last; null until it says. */
  devices: null as Device[] | null,
  /** Why the computer could not say them; empty where it did. */
  devicesError: "",
  /** Whether the computer has no list of the paired devices (an older vfox+), which the settings then leave out. */
  devicesUnsupported: false,
  /** Whether the session of this browser ended, which the page said: it does not try to reconnect to what is gone. */
  ended: false,
  /**
   * How many revocations of paired devices that this page asked for are on their way. The computer ends what it revokes before it
   * answers, which may be the session of this page: only the answer may say so meanwhile (session.ts).
   */
  revoking: 0,
  pairing: null as Pairing | null,
  live: false,
  langMode: "system" as string,
};

/** What the pages showed of an environment, which another one starts anew. */
export function forgetEnvironmentData(): void {
  state.inventory = null;
  state.inventoryError = "";
  state.projects = null;
  state.projectsError = "";
  state.groups = null;
  state.shownProject = null;
  state.scene = null;
  state.sceneFailed = false;
  state.sceneStale = true;
  state.doctor = emptyDoctor();
  state.notices = emptyNotices();
  state.shells = emptyRead();
  state.system = emptyRead();
  state.storage = emptyRead();
  state.installer = emptyRead();
  state.detail = null;
}

/**
 * Whether the vfox of the environment is older than vfox+ changes anything with: the pages show what it lists and offer no
 * change (docs/en/dev/ui-spec.md#environments).
 */
export function readOnly(): boolean {
  return state.inventory?.vfox.availability === "outdated";
}

/** Whether the vfox of the environment with this ID is only read, as far as the page knows: of one that is not shown, as the environments say. */
export function readOnlyIn(environment: string): boolean {
  if (environment === state.environment) return readOnly();
  return state.environments?.environments.find((one) => one.id === environment)?.vfox?.availability === "outdated";
}

/**
 * Whether the computer does what the page cannot tell by trying it (docs/en/dev/remote-protocol.md#inventory): an older vfox+
 * takes the request as if it had understood, so that nothing of it is offered unless the inventory names it.
 */
export function serverHas(feature: "installCopy" | "restoreClearedTasks" | "ignoreFindings" | "moveStorage"): boolean {
  return !!state.inventory?.features?.includes(feature);
}

// setLive notes whether the events of the application arrive; while they do not,
// the page says that it reconnects, unless its session ended: the page said so, and there is nothing to reconnect to.
export function setLive(v: boolean): void {
  state.live = v;
  const offline = document.getElementById("offline");
  if (offline) offline.hidden = v || state.ended;
}
