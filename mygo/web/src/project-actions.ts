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

import { api, ApiError, messageOf, showError, snack, type Project, type Projects, type ProjectTool, type RunRequest } from "./api";
import { loadProjects, loadTasks, reloadProjects } from "./data";
import { t, tf } from "./i18n";
import { installableTools, toolTask } from "./project-model";
import { update } from "./render";
import { navigate } from "./router";
import { state } from "./state";
import { runTask } from "./tasks";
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
export const useRequest = (path: string, sdk: string, version: string): RunRequest => ({ operation: "use", sdk, version, scope: "project", path });

/** Queues the use of a version in a project. */
export function useInProject(path: string, sdk: string, version: string): Promise<boolean> {
  return runTask(useRequest(path, sdk, version));
}

/** Queues the removal of a tool from the .vfox.toml of a project. */
export function removeTool(path: string, sdk: string): Promise<boolean> {
  return runTask({ operation: "unuse", sdk, scope: "project", path });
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
    if (!(error instanceof ApiError && error.code === "settingsNotSaved")) return messageOf(error);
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
