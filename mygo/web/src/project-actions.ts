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

// What the pages ask the application to do with the projects.

import { api, ApiError, confirmDlg, messageOf, showError, snack, type Project, type Projects, type ProjectTool, type RunRequest } from "./api";
import { loadProjects, loadTasks, reloadProjects } from "./data";
import { t, tf } from "./i18n";
import { findProject, installableTools, toolTask } from "./project-model";
import { forgetDrop } from "./project-motion";
import { update } from "./render";
import { navigate } from "./router";
import { state } from "./state";
import { askedSince, isActive, runTask, runUndoable, type UndoTaken } from "./tasks";
import { growFrom } from "./transition";

/** Opens a project, growing from the element that was activated. */
export function openProject(path: string, from: EventTarget | null = null): void {
  growFrom(from);
  navigate({ page: "projects", project: path });
}

// The folders of the projects that are read again.
const retrying = new Set<string>();

/** Whether a project that could not be read is being read again. */
export const isRetrying = (path: string): boolean => retrying.has(path);

/** Has the application read the projects again, with what their .vfox.toml files say now, after the one of this folder could not be read. */
export async function retryProject(path: string): Promise<void> {
  if (retrying.has(path)) return;
  retrying.add(path);
  update();
  try {
    await reloadProjects();
  } finally {
    retrying.delete(path);
    update();
  }
}

/** Queues the installation of every version of a project that only installing puts right. */
export async function installMissing(path: string): Promise<void> {
  try {
    await api("/api/projects/install", { method: "POST", body: JSON.stringify({ path }) });
  } catch (error) {
    showError(messageOf(error));
  }
  await loadTasks();
}

/** Whether every version that installing puts right is being installed. */
export function installing(project: Project): boolean {
  const tools = installableTools(project);
  return tools.length > 0 && tools.every((tool) => !!toolTask(state.tasks, state.environment, tool, project.path));
}

export function installTool(tool: ProjectTool): Promise<boolean> {
  return runTask({ operation: "install", sdk: tool.sdk, version: tool.required });
}

/** The task that has a project use a version. */
export const useRequest = (path: string, sdk: string, version: string, unlink = false): RunRequest => ({
  operation: "use", sdk, version, scope: "project", path, ...(unlink ? { unlink: true } : {}),
});

/** Queues the use of a version in a project. */
export function useInProject(path: string, sdk: string, version: string, unlink = false): Promise<boolean> {
  return runTask(useRequest(path, sdk, version, unlink));
}

/**
 * Takes a tool out of the .vfox.toml of a project. Where its version is in effect, it is done at once, with Undo that has the
 * project use the version again; one that is not installed could not be put back, and is asked about first.
 */
export async function removeTool(project: Project, tool: ProjectTool): Promise<void> {
  const request = { operation: "unuse", sdk: tool.sdk, scope: "project", path: project.path };
  if (!tool.current) {
    if (await confirmDlg(tf("removeToolTitle", { name: tool.sdk }), t("removeToolBody"), t("removeTool"), true)) await runTask(request);
    return;
  }
  await runUndoable(request, tf("projectsToolRemoved", { name: tool.sdk, project: project.name }), (since, taken) => void useAgain(project.path, tool, since, taken));
}

// Has a project use the version again, as Undo of taking its tool out with the task `since` does, unless anything was asked
// for since that changes the tool or removes the version, the project file asks for another one by now, or a use of another
// one waits. The files of the projects are read anew first: they change by hand, too. Nothing is written where the tasks or
// the project cannot be read.
async function useAgain(path: string, tool: ProjectTool, since: number | undefined, taken: UndoTaken): Promise<void> {
  // The version that the project file asked for as the task ran, which a terminal may have changed before the task,
  // wins over what the page showed. Newer servers decline an undo if they could not read it; the legacy variant falls back.
  const required = taken.kind === "known" ? taken.version : tool.required;
  const unlink = taken.kind === "known" ? taken.unlink : !!tool.unlink;
  const environment = state.environment;
  // The tasks first: what one that ends meanwhile wrote shows in the projects that are read after.
  const tasks = await loadTasks();
  const read = tasks && (await reloadProjects());
  if (environment !== state.environment) return;
  const project = read ? findProject(read, path) : undefined;
  if (!project || project.loading || project.error) {
    snack(t("undoUnchecked"));
    return;
  }
  const now = project.tools.find((one) => one.sdk === tool.sdk);
  const waiting = state.tasks.some(
    (task) =>
      isActive(task) &&
      (task.environment || "local") === environment &&
      task.operation === "use" &&
      task.path === path &&
      task.sdk === tool.sdk &&
      (task.version !== required || !!task.unlink !== unlink),
  );
  const changed = askedSince(
    since,
    (task) =>
      task.sdk === tool.sdk &&
      (task.path === path
        ? task.operation === "unuse" ||
          ((task.operation === "use" || task.operation === "installUse") && (task.version !== required || !!task.unlink !== unlink))
        : task.operation === "removePlugin" || (task.operation === "uninstall" && task.version === required)),
  );
  // What a version file such as .nvmrc asks for is none of the project file.
  if (changed || waiting || (now && !now.legacy && (now.required !== required || !!now.unlink !== unlink))) snack(t("undoChangedSince"));
  else await useInProject(path, tool.sdk, required, unlink);
}

/** Adds a folder that the computer suggests, and opens it; what the computer refused with, in its words, or null where it took it. */
export async function requestProject(path: string): Promise<string | null> {
  const environment = state.environment;
  let projects: Projects;
  try {
    projects = (await api("/api/projects", { method: "POST", body: JSON.stringify({ path }) })) as Projects;
  } catch (error) {
    await loadProjects();
    // The computer added it and could not write the settings that say so: it is there all the same, as the desktop says it, so
    // what failed is said and it is opened.
    if (!(error instanceof ApiError && error.code === "settingsNotSaved")) {
      // The row that the button would have made does not come: the place of the button is none of a row that comes later.
      forgetDrop("project:" + path);
      return messageOf(error);
    }
    showError(messageOf(error));
    if (environment === state.environment) openProject(path);
    return null;
  }
  // The computer took it. Another environment is shown by now: its projects are none of this answer's.
  if (environment !== state.environment) return null;
  state.projects = projects;
  update();
  openProject(path);
  return null;
}

/** Adds a folder that the computer suggests, and opens it; whether the computer took it. A refusal is said in a message. */
export async function addProject(path: string): Promise<boolean> {
  const refusal = await requestProject(path);
  if (refusal !== null) showError(refusal);
  return refusal === null;
}

/**
 * Forgets a project that was added; its files stay. It asks nothing: a snack bar says that the project is gone, and has the
 * button that puts it back, which the computer allows for a while (it takes the folder of a project that was removed lately), and
 * which opens the project again.
 */
export async function removeProject(path: string): Promise<void> {
  // The project that Undo puts back rises into its place: it has no button that added it, and none of an earlier adding is left for it.
  forgetDrop("project:" + path);
  const environment = state.environment;
  const listed = state.projects?.projects ?? [];
  const project = listed.find((one) => one.path === path);
  // Two folders of one name, whose snack bars would read the same, are told apart by where they are.
  const name = !project || listed.some((one) => one !== project && one.name === project.name) ? path : project.name;
  // Once the computer has forgotten it: its own page is left for the list, and the snack bar offers to put it back.
  const removed = () => {
    if (state.route.page === "projects" && state.route.project === path) navigate({ page: "projects", project: null }, { replace: true, back: true });
    snack(tf("projectRemoved", { name }), t("actionUndo"), () => void addProject(path), false, true);
  };
  try {
    const projects = (await api("/api/projects?path=" + encodeURIComponent(path), { method: "DELETE" })) as Projects;
    if (environment !== state.environment) return;
    state.projects = projects;
    update();
    removed();
  } catch (error) {
    showError(messageOf(error));
    await loadProjects();
    // The computer forgot the project and could not write the settings that say so: it is gone all the same, as the desktop says
    // it, and is put back the same.
    if (error instanceof ApiError && error.code === "settingsNotSaved" && environment === state.environment) removed();
  }
}
