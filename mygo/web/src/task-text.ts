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

// What the page says of a task.

import type { Task } from "./api";
import { t, tf, type Key } from "./i18n";

// The operations whose message has their own name, and those on plugins, which the
// tasks name in full and the messages by the request that starts them.
const OPERATIONS: Record<string, Key> = {
  install: "install",
  installUse: "installUse",
  uninstall: "uninstall",
  // The use of a version is of the global scope, or of a project.
  use: "taskUse",
  unuse: "unuse",
  addPlugin: "add",
  removePlugin: "remove",
  updatePlugin: "update",
  updateAllPlugins: "updateAll",
  link: "link",
  linkDetect: "linkDetect",
  doctorAdopt: "doctorAdopt",
};

/** The folder that a task of `vfox migrate <folder>` moves the installed versions to, which its command line ends with. */
export function migrationTarget(task: Pick<Task, "commandLine">): string {
  return (task.commandLine ?? "").replace(/^\S+ migrate /, "");
}

/** "install nodejs@24.11.0" -> "Install nodejs@24.11.0" */
export function taskTitle(task: Pick<Task, "operation" | "sdk" | "version" | "alias"> & Partial<Pick<Task, "copyOf" | "commandLine">>): string {
  const op = task.operation || "";
  if (op === "migrate") return tf("taskMigrate", { path: migrationTarget({ commandLine: task.commandLine ?? "" }) });
  // An install of a second copy has the name of the copy as its version.
  if (task.copyOf) return tf("taskInstallCopy", { name: task.sdk, version: task.copyOf, copy: task.version });
  const subject = task.sdk ? task.sdk + (task.version ? "@" + task.version : "") : "";
  if (op === "aliasSet" || op === "aliasUnset") {
    return t(op === "aliasSet" ? "taskAliasSet" : "taskAliasUnset")
      .replace("{alias}", () => task.alias || "")
      .replace("{subject}", () => subject);
  }
  const label = OPERATIONS[op] ? t(OPERATIONS[op]) : op;
  return (label.charAt(0).toUpperCase() + label.slice(1) + (subject ? " " + subject : "")).trim();
}

const STATUSES: Record<string, Key> = {
  queued: "statusQueued",
  running: "statusRunning",
  succeeded: "statusDone",
  failed: "statusFailed",
  cancelled: "statusCancelled",
};

/** The status as the page says it, not as the API names it. */
export function statusLabel(status: string): string {
  return STATUSES[status] ? t(STATUSES[status]) : status;
}

/** How far a task that waits or runs is, as the dock and the rows of the versions say it: queued, a share of the download, or running. */
export function progressText(task: Pick<Task, "status" | "progress">): string {
  if (task.status === "queued") return t("statusQueued");
  return task.progress != null ? tf("downloading", { percent: Math.round(task.progress * 100) }) : t("running");
}

// The codes of a failure that the page says in its own words (the reasons of an undo that did not run, see state.TaskCodeUndoInUse).
const FAILURE_WORDS: Record<string, Key> = {
  planUndoRunInUse: "planUndoRunInUse",
  planUndoRunUnread: "planUndoRunUnread",
};

/**
 * What the page says of why a task failed: the words of its code in the language of the page, and what vfox+ said of the failure
 * where it has no code that the page knows.
 */
export function failureText(task: Pick<Task, "errorMessage" | "errorCode">): string {
  const key = task.errorCode ? FAILURE_WORDS[task.errorCode] : undefined;
  return key ? t(key) : task.errorMessage;
}

/**
 * The line under the title of a task, as the lists show it: where it runs (`place`, which is empty on a computer with one
 * environment), how it stands, how far it is while it runs, and for a failure what vfox said of it.
 */
export function statusLine(task: Pick<Task, "status" | "progress" | "errorMessage" | "errorCode">, place: string): string {
  const percent = task.status === "running" && task.progress != null ? Math.round(task.progress * 100) + "%" : "";
  const message = task.status === "failed" ? failureText(task) : "";
  return [place, statusLabel(task.status), percent, message].filter(Boolean).join(" · ");
}
