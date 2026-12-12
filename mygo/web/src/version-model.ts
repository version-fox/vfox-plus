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

// What a row of the installed versions of a plugin says besides its name.

import type { InstalledSdk, Projects, Task } from "./api";
import { aliasesOf, type VersionAlias } from "./dom";
import { t, tf, tn } from "./i18n";
import { projectsUsing } from "./project-model";
import { LOCAL } from "./scope";

export interface VersionTag {
  /** What the tag says: that the version is the global one, that a project uses it, how it came, or an alias. */
  kind: "global" | "project" | "linked" | "copy" | "alias";
  label: string;
}

/** Whether a version is the one in use globally. */
export function isGlobal(sdk: InstalledSdk, version: string): boolean {
  return sdk.HasCurrent && sdk.Current === version;
}

/**
 * The plugin with the global version as the pages show it: the one that a task is making global, or none where a task gives it
 * up, as soon as it waits or runs, so that the page does not wait for a queue to say what was chosen; else as vfox says it.
 */
export function withPendingGlobal(sdk: InstalledSdk, tasks: Task[], environment: string): InstalledSdk {
  // The tasks are listed the newest first: the one that was asked for last decides.
  const task = tasks.find(
    (task) =>
      ACTIVE.has(task.status) &&
      (task.environment || LOCAL) === environment &&
      task.sdk === sdk.Name &&
      !task.path &&
      (task.operation === "use" || task.operation === "unuse"),
  );
  if (!task) return sdk;
  const version = task.operation === "use" ? task.version : "";
  return { ...sdk, HasCurrent: !!version, Current: version };
}

/** The directory that a linked version points to, if it is one. */
export function linkedTarget(sdk: InstalledSdk, version: string): string {
  return sdk.Marks?.[version]?.LinkedTo ?? "";
}

/** Whether vfox can replace a version with a fresh copy: not one that links to a directory, which is not vfox's. */
export function canReinstall(sdk: InstalledSdk, version: string): boolean {
  return linkedTarget(sdk, version) === "";
}

// The line of a question that names the projects that lose what is removed.
const usedBy = (projects: string[]) => (projects.length ? "\n" + tf("usedByProjects", { projects: projects.join(t("listSeparator")) }) : "");

/**
 * What the question before a plugin is removed says is lost: the plugin, the installed versions that go with it, and the
 * projects that use one of them, which `projects` names.
 */
export function removePluginBody(versions: number, projects: string[] = []): string {
  return (versions === 0 ? t("sdkRemoveBodyNone") : tn("sdkRemoveBodyOne", "sdkRemoveBodyMany", versions)) + usedBy(projects);
}

/**
 * What the question before a version is uninstalled says is lost: its files, for the version in use, that vfox switches, and
 * the projects that use it.
 */
export function uninstallBody(sdk: InstalledSdk, version: string, projects: Projects | null = null): string {
  return (isGlobal(sdk, version) ? t("versionUninstallCurrentBody") : t("versionUninstallBody")) + usedBy(projectsUsing(projects, sdk.Name, version));
}

/** The tags of an installed version: Global, the projects that use it, Linked, Copy of, and its aliases. */
export function versionTags(sdk: InstalledSdk, version: string, projects: Projects | null, aliases: VersionAlias[]): VersionTag[] {
  const tags: VersionTag[] = [];
  const marks = sdk.Marks?.[version];
  if (isGlobal(sdk, version)) tags.push({ kind: "global", label: t("global") });
  for (const name of projectsUsing(projects, sdk.Name, version)) tags.push({ kind: "project", label: tf("inProject", { project: name }) });
  if (marks?.LinkedTo) tags.push({ kind: "linked", label: t("linked") });
  if (marks?.CopyOf) tags.push({ kind: "copy", label: tf("copyOf", { version: marks.CopyOf }) });
  // vfox lists an alias on the version that it names, and `vfox alias list` too: each is said once.
  const names = new Set([...(marks?.Aliases ?? []), ...aliasesOf(aliases, sdk.Name, version)]);
  for (const alias of names) tags.push({ kind: "alias", label: "@" + alias });
  return tags;
}

const ACTIVE = new Set(["queued", "running"]);

/**
 * Whether a task that was cancelled has not ended: its status says so at once, while its process still puts back what it did,
 * as a move of the installed versions does.
 */
export const isEnding = (task: Task): boolean => task.status === "cancelled" && !task.finishedAt;

/** The operations that install a version. */
export const INSTALLS: ReadonlySet<string> = new Set(["install", "installUse"]);

/**
 * The task that is queued or runs on a version of a plugin of an environment, if one is; one of `operations`, such as those that
 * install it, where they are given.
 */
export function versionTask(tasks: Task[], environment: string, sdk: string, version: string, operations?: ReadonlySet<string>): Task | undefined {
  return tasks.find(
    (task) =>
      ACTIVE.has(task.status) &&
      (task.environment || LOCAL) === environment &&
      task.sdk === sdk &&
      task.version === version &&
      (!operations || operations.has(task.operation)),
  );
}
