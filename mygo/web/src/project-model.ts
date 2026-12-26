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

// What the pages say of the projects: the versions that their .vfox.toml asks
// for, which of them vfox puts in effect, and what puts the others right.

import type { Project, ProjectTool, Projects, Task } from "./api";
import { t, tf, tn } from "./i18n";
import { LOCAL } from "./scope";

/** Whether vfox cannot put a version in effect. */
export function isMissing(tool: ProjectTool): boolean {
  return !tool.current;
}

/**
 * Whether installing the required version puts the tool right: it is missing, no installed version stands for it, and
 * vfox may be asked for it.
 */
export function isInstallable(tool: ProjectTool): boolean {
  return isMissing(tool) && !tool.candidates?.length && !tool.refused;
}

export function missingTools(project: Project): ProjectTool[] {
  return project.tools.filter(isMissing);
}

export function installableTools(project: Project): ProjectTool[] {
  return project.tools.filter(isInstallable);
}

/** The state of a project in the list of projects. */
export interface ProjectState {
  text: string;
  /** Whether it is something to put right, which the error colour marks. */
  error: boolean;
  /**
   * The number that the text counts where it counts what is missing or the tools, which rolls as the project comes to miss more or less, or as
   * a tool is added to it or taken out (count-text.ts).
   */
  count?: number;
  /**
   * What the count counts, so that a number rolls only into another number of the same thing: a project that comes to miss nothing says how
   * many tools it has, which is no number that the missing ones came to.
   */
  counts?: "missing" | "tools";
}

export function projectState(project: Project): ProjectState {
  if (project.error) return { text: project.error, error: true };
  if (project.loading && !project.tools.length) return { text: t("loading"), error: false };
  if (!project.file && !project.tools.length) return { text: t("noProjectFile"), error: false };
  const missing = missingTools(project).length;
  if (missing) return { text: tf("nMissing", { n: missing }), error: true, count: missing, counts: "missing" };
  return { text: tn("oneTool", "nTools", project.tools.length), error: false, count: project.tools.length, counts: "tools" };
}

/** How many tools of a project a row names before it counts the rest. */
const TOOLS_NAMED = 3;

/** The first of the items that a row names, and how many more it counts (core.Summarize of the application): up to
 * three, or all of them where only one more would be counted. */
export function summarize<T>(items: T[]): { named: T[]; more: number } {
  if (items.length <= TOOLS_NAMED + 1) return { named: items, more: 0 };
  return { named: items.slice(0, TOOLS_NAMED), more: items.length - TOOLS_NAMED };
}

/** The tools of a project in the order of the "In use" list: those that are missing first, then those in effect. */
export function toolsInOrder(tools: ProjectTool[]): ProjectTool[] {
  return [...tools.filter(isMissing), ...tools.filter((tool) => !isMissing(tool))];
}

/** A tool as the "In use" list says it: the version in effect, or the one that is required and missing. */
export function toolInUse(tool: ProjectTool): { text: string; missing: boolean } {
  return { text: tool.sdk + " " + (tool.current || tool.required), missing: isMissing(tool) };
}

/** The projects that ask for versions, in a .vfox.toml or in version files, which "In use" lists. */
export function projectsWithTools(projects: Projects | null): Project[] {
  return (projects?.projects ?? []).filter((p) => (p.file || p.tools.length > 0) && !p.error);
}

/**
 * The second line of a tool in the details of a project: how the version that is asked for stands, what a terminal uses in its
 * place where it is missing, and where a version file such as .nvmrc asks for it rather than the .vfox.toml.
 */
export function toolDetail(tool: ProjectTool): string {
  return [
    toolStands(tool),
    tool.fallback ? tf("projectToolFallback", { version: tool.fallback }) : "",
    tool.legacy ? t("projectToolLegacy") : "",
  ]
    .filter(Boolean)
    .join(" · ");
}

function toolStands(tool: ProjectTool): string {
  if (!isMissing(tool)) return tf("toolUses", { version: tool.current || "" });
  if (tool.candidates?.length) return tf("toolCandidates", { versions: tool.candidates.join(t("listSeparator")) });
  if (tool.refused) return t(tool.refused === "path" ? "toolRefusedPath" : "toolRefusedName");
  return t(tool.plugin ? "toolNotInstalled" : "toolPluginNotAdded");
}

const ACTIVE = new Set(["queued", "running"]);

/**
 * The task of a tool of the project in `path`, if one is queued or runs in the
 * environment: the installation of the required version, the use of one of the
 * candidates in the project, or the removal of the tool from it.
 */
export function toolTask(tasks: Task[], environment: string, tool: ProjectTool, path: string): Task | undefined {
  return tasks.find(
    (task) =>
      ACTIVE.has(task.status) &&
      (task.environment || LOCAL) === environment &&
      task.sdk === tool.sdk &&
      (((task.operation === "install" || task.operation === "installUse") && task.version === tool.required) ||
        (task.operation === "use" && task.path === path && !!tool.candidates?.includes(task.version)) ||
        (task.operation === "unuse" && task.path === path)),
  );
}

/** The names of the projects that use a version of a plugin. */
export function projectsUsing(projects: Projects | null, sdk: string, version: string): string[] {
  return (projects?.projects ?? [])
    .filter((p) => p.tools.some((tool) => tool.sdk === sdk && tool.current === version))
    .map((p) => p.name);
}

/** The names of the projects that ask for a version of a plugin that is not installed. */
export function neededBy(projects: Projects | null, sdk: string, version: string): string[] {
  return (projects?.projects ?? [])
    .filter((p) => p.tools.some((tool) => tool.sdk === sdk && tool.required === version && !tool.current))
    .map((p) => p.name);
}

/** The project of a folder. */
export function findProject(projects: Projects | null, path: string | null): Project | undefined {
  return path === null ? undefined : projects?.projects.find((p) => p.path === path);
}

// The folders that hold the project in a folder, from the root: "/work/a/app" is held by "work" and "a".
const holders = (path: string): string[] =>
  path
    .replace(/[/\\]+$/, "")
    .split(/[/\\]+/)
    .slice(0, -1)
    .filter(Boolean);

/**
 * The names that tell the projects of a list apart, in the order of the projects: the name of each, and for projects of one name
 * (`~/a/app` and `~/b/app`) the folders that hold it after the name, as few as make them differ and the whole of them where no fewer do.
 * A list that shows the bare names of two such projects shows one twice.
 */
export function namesApart(projects: Pick<Project, "path" | "name">[]): string[] {
  const named = new Map<string, number[]>();
  projects.forEach((project, at) => named.set(project.name, [...(named.get(project.name) ?? []), at]));
  const names = projects.map((project) => project.name);
  for (const same of named.values()) {
    if (same.length < 2) continue;
    const folders = same.map((at) => holders(projects[at].path));
    const deepest = Math.max(...folders.map((held) => held.length));
    for (let depth = 1; depth <= deepest; depth++) {
      const tails = folders.map((held) => held.slice(-depth).join("/"));
      if (depth < deepest && new Set(tails).size < tails.length) continue;
      same.forEach((at, one) => {
        if (tails[one]) names[at] += " · " + tails[one];
      });
      break;
    }
  }
  return names;
}

/** The project that the details show beside the list when none was chosen: the first that misses a version, else the first. */
export function defaultProject(projects: Projects | null): Project | undefined {
  const list = projects?.projects ?? [];
  return list.find((p) => !p.error && missingTools(p).length > 0) ?? list[0];
}
