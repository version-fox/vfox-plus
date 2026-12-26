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

// The projects: the folders whose .vfox.toml names the versions that they use,
// with the details of one beside the list, or on a page of their own where there
// is no room for both.

import { html, nothing } from "lit-html";
import { keyed } from "lit-html/directives/keyed.js";
import { repeat } from "lit-html/directives/repeat.js";
import { copyText, type InstalledSdk, type Project, type ProjectTool } from "./api";
import { countedText } from "./count-text";
import { loadProjects, reloadProjects } from "./data";
import { t, tf } from "./i18n";
import { twoPanes } from "./layout";
import { openMenu, openSheet } from "./overlay";
import { adjacent, quoted } from "./dom";
import { returnTo } from "./page-focus";
import { notSending, sendRequest } from "./dialog-send";
import { groupMenuItems, groupSection, groupsShown, groupTag, openNewGroup } from "./groups";
import { addProject, installing, installMissing, installTool, isRetrying, openProject, removeProject, removeTool, requestProject, retryProject, useInProject, useRequest } from "./project-actions";
import {
  defaultProject,
  findProject,
  installableTools,
  isInstallable,
  isMissing,
  missingTools,
  projectState,
  toolDetail,
  toolTask,
} from "./project-model";
import { ended } from "./end-motion";
import { dropFrom, rolled } from "./project-motion";
import { renderNow, update } from "./render";
import { goUp, navigate } from "./router";
import { RowMemory } from "./row-memory";
import { foldingList, rowClock } from "./rows";
import { readOnly, state } from "./state";
import { cancelTask, queueTask } from "./tasks";
import { progressText, taskTitle } from "./task-text";
import { growFrom } from "./transition";
import { avatar, groupHeader, headTile, icon, named, pageHeader, projectTile, spinner, stateBlock, tag, wavy } from "./ui";

/**
 * The folder of the project that the details show: the open one, or beside the list the one that they showed, else a
 * default.
 */
function shownProject(): string | null {
  const route = state.route.page === "projects" ? state.route.project : null;
  if (route !== null || !twoPanes()) {
    if (route !== null) state.shownProject = route;
    return route;
  }
  if (!findProject(state.projects, state.shownProject)) state.shownProject = defaultProject(state.projects)?.path ?? null;
  return state.shownProject;
}

/** Leaves a project that is not listed (any more). */
export function reconcileProjects(): void {
  if (state.route.page !== "projects" || state.route.project === null || !state.projects) return;
  if (!findProject(state.projects, state.route.project)) navigate({ page: "projects", project: null }, { replace: true });
}

// The rows of the list of the projects and of the tools of one, as they were drawn last: those that go fold away.
const projectRows = new RowMemory<Project>(rowClock);
const toolRows = new RowMemory<ProjectTool>(rowClock);

const containerTag = (project: Project) => (project.source === "container" ? tag(t("devContainer")) : nothing);

// The row of a project is alive (project-motion.ts): its tile breathes while the row is touched, leans out of it, sinks and turns while it
// is pressed, and shakes once where the project misses tools, which its `data-missing` says.
function listRow(project: Project, selected: boolean) {
  const line = projectState(project);
  const container = project.source === "container" ? t("devContainer") : "";
  return html`<div class=${selected ? "item linkrow selected" : "item linkrow"} data-container data-living data-missing=${missingTools(project).length ? "true" : nothing} data-project=${project.path}>
    <button type="button" class="rowopen" aria-current=${selected} aria-label=${[project.name, container, project.path, line.text].filter(Boolean).join(", ")}
      @click=${(event: Event) => openProject(project.path, event.currentTarget)}></button>
    ${projectTile(project.name)}
    <span class="grow">
      <span class="titleline"><b>${project.name}</b>${containerTag(project)}${groupTag(project.path)}</span>
      <span class="muted t-label pathline" title=${project.path}>${project.path}</span>
      <span class=${line.error ? "t-body stateline bad" : "t-body stateline muted"} title=${line.text}>${line.count === undefined ? line.text : keyed(line.counts, countedText(line.text, line.count))}</span>
    </span>
    ${icon("chevron-right", "sm muted chevron")}
  </div>`;
}

// Whether the projects are read anew, which the refresh button of one says.
let reloading = false;

async function refreshProjects(): Promise<void> {
  if (reloading) return;
  reloading = true;
  update();
  try {
    await reloadProjects();
  } finally {
    reloading = false;
    update();
  }
}

// The folders that the computer suggests: the projects of development containers.
function suggestionRow<R>(path: string, add: () => R, busy = false) {
  const name = path.replace(/[/\\]+$/, "").split(/[/\\]/).pop() || path;
  // The project that this makes drops into the list from this button, which goes with its row or with the sheet that holds it.
  const press = (event?: Event) => {
    dropFrom("project:" + path, event?.currentTarget as Element | null | undefined);
    return add();
  };
  return html`<div class="item suggestion" data-living>
    ${projectTile(name)}
    <span class="grow"><b>${name}</b><code class="path">${path}</code></span>
    <button type="button" class="btn tonal" data-suggestion=${path} aria-label=${named(t("addSuggested"), name)} ?disabled=${busy} @click=${press}>${t("addSuggested")}</button>
  </div>`;
}

function suggestions(list: string[]) {
  if (!list.length) return nothing;
  return html`<section class="group">
    ${groupHeader(t("foundInContainers"), nothing, "h-suggestions")}
    <div class="list" id="suggestionList">${repeat(list, (path) => path, (path) => suggestionRow(path, () => void addProject(path)))}</div>
  </section>`;
}

export function openAddProject(): void {
  const sending = notSending();
  openSheet({
    title: () => t("addProject"),
    icon: "create-new-folder",
    onClose: () => (sending.closed = true),
    body: (close) => {
      const list = state.projects?.suggestions ?? [];
      // The sheet stays until the computer has taken the folder, and says why where it did not: a folder that is gone is refused.
      return html`${sending.refusal ? html`<p class="t-body bad" id="addProjectProblem" role="alert">${sending.refusal}</p>` : nothing}
        ${list.length
          ? html`<div class="list choices" id="addProjectList">${repeat(list, (path) => path, (path) =>
              suggestionRow(path, () => sendRequest(sending, () => requestProject(path), close), sending.busy),
            )}</div>`
          : html`<p class="t-body muted">${t("addProjectHint")}</p>`}
        <div class="actions"><button type="button" class="btn text" data-autofocus @click=${close}>${t("close")}</button></div>`;
    },
  });
  void loadProjects();
}

// Where there are no groups yet, the page offers to make one; once there are, the group below the list does.
const newGroupButton = () =>
  readOnly() || groupsShown().length
    ? nothing
    : html`<button type="button" class="btn text" id="newGroupFirst" @click=${() => openNewGroup()}>${icon("workspaces", "sm")}<span>${t("projectGroupNew")}</span></button>`;

const addButton = (id: string, kind: string) =>
  html`<button type="button" class=${"btn " + kind} id=${id} @click=${openAddProject}>${icon("create-new-folder", "sm")}<span>${t("addProject")}</span></button>`;

function list(shown: string | null) {
  const projects = state.projects;
  if (!projects) {
    if (!state.projectsError) return spinner();
    return stateBlock({
      error: true,
      icon: "error",
      title: t("failed"),
      body: state.projectsError,
      actions: html`<button type="button" class="btn" @click=${() => void reloadProjects()}>${t("retry")}</button>`,
    });
  }
  if (!projects.projects.length) {
    return html`${stateBlock({ icon: "folder-code", title: t("noProjects"), body: t("noProjectsBody"), actions: addButton("addFirstProject", "primary") })}
      ${suggestions(projects.suggestions)}`;
  }
  return html`<div class="list nlist" id="projectList">${foldingList(projectRows, projects.projects, (p) => p.path, (p) => listRow(p, p.path === shown))}</div>
    ${groupSection()}
    ${suggestions(projects.suggestions)}`;
}

// ---- the details ----

function openTool(tool: ProjectTool, event: Event): void {
  growFrom(event.currentTarget);
  navigate({ page: "toolchain", sdk: tool.sdk, download: false });
}

/**
 * Which end the row of a tool shows: the progress of the task that works on the tool, the check of a tool that is in effect, the
 * offer to install it or to use a version that is installed, or nothing where there is nothing to offer. The row turns one into
 * another (end-motion.ts), which is what the kinds are for: two ends of one kind are drawn by one template.
 */
export type EndKind = "task" | "fine" | "install" | "use" | "none";

/**
 * The end of the row of a tool, which kind of end it is, and whether it pops in as the row turns into it: the check and the offers do,
 * a bar does not (it is there at once, as its task begins) and nothing has nothing to pop.
 */
export function trailing(project: Project, tool: ProjectTool): { kind: EndKind; pops: boolean; view: unknown } {
  const task = toolTask(state.tasks, state.environment, tool, project.path);
  if (task) {
    const name = tool.sdk + " " + tool.required;
    return {
      kind: "task",
      pops: false,
      view: html`<span class="busy">
        <span class="progressline">
          ${wavy(task.status === "running" ? (task.progress ?? null) : null, taskTitle(task))}
          <span class="t-label muted">${progressText(task)}</span>
        </span>
        <button type="button" class="iconbtn sm" data-cancel-tool=${task.id} aria-label=${named(t("cancel"), name)} title=${t("cancel")}
          @click=${() => void cancelTask(task.id)}>${icon("close", "sm")}</button>
      </span>`,
    };
  }
  if (!isMissing(tool)) {
    return { kind: "fine", pops: true, view: html`<span class="fine" role="img" aria-label=${t("toolInEffect")}>${icon("check-circle")}</span>` };
  }
  if (readOnly()) return { kind: "none", pops: false, view: nothing };
  if (isInstallable(tool)) {
    return {
      kind: "install",
      pops: true,
      view: html`<button type="button" class="btn tonal" data-install-tool=${tool.sdk} aria-label=${named(t("install"), tool.sdk + " " + tool.required)} @click=${() => void installTool(tool)}>${t("install")}</button>`,
    };
  }
  // Without a candidate, vfox may not be asked for the tool, and the line under its name says why.
  return tool.candidates?.length
    ? { kind: "use", pops: true, view: useCandidate(project, tool.sdk, tool.candidates) }
    : { kind: "none", pops: false, view: nothing };
}

// The use of the installed versions that the version of a tool stands for: the newest of them, and the others in the menu of
// a split button.
function useCandidate(project: Project, sdk: string, candidates: string[]) {
  const use = (version: string) => void useInProject(project.path, sdk, version);
  const newest = html`<button type="button" class="btn tonal" data-use-tool=${sdk} aria-label=${named(tf("useVersion", { version: candidates[0] }), sdk)} @click=${() => use(candidates[0])}>${tf("useVersion", { version: candidates[0] })}</button>`;
  if (candidates.length === 1) return newest;
  const open = (event: Event) =>
    openMenu(
      event.currentTarget as Element,
      candidates.map((version) => ({ icon: "check", label: tf("useVersion", { version }), onclick: () => use(version) })),
    );
  return html`<span class="split">${newest}<button type="button" class="btn tonal" data-use-more=${sdk} aria-haspopup="menu" aria-expanded="false" aria-label=${named(t("moreVersions"), sdk)} title=${t("moreVersions")} @click=${open}>${icon("keyboard-arrow-down", "sm")}</button></span>`;
}

// The menu of a tool that vfox can take out of the project: one of the .vfox.toml whose plugin is added, while no task works on it.
// A version file such as .nvmrc is not vfox's to change.
function toolMenu(project: Project, tool: ProjectTool) {
  if (!tool.plugin || tool.legacy || readOnly() || toolTask(state.tasks, state.environment, tool, project.path)) return nothing;
  const open = (event: Event) =>
    openMenu(event.currentTarget as Element, [
      { id: "remove-tool", icon: "close", label: t("removeTool"), onclick: () => void removeTool(project, tool) },
    ]);
  return html`<button type="button" class="iconbtn" data-tool-menu=${tool.sdk} aria-haspopup="menu" aria-label=${named(t("actions"), tool.sdk)} title=${t("actions")} @click=${open}>${icon("more-vert")}</button>`;
}

function toolRow(project: Project, tool: ProjectTool) {
  const end = trailing(project, tool);
  return html`<div class=${tool.plugin ? "item linkrow" : "item"} data-container data-tool=${tool.sdk}>
    ${tool.plugin
      ? html`<button type="button" class="rowopen" aria-label=${tool.sdk + " " + tool.required + ", " + toolDetail(tool)} @click=${(event: Event) => openTool(tool, event)}></button>`
      : nothing}
    ${avatar(tool.sdk)}
    <span class="grow">
      <b><code>${tool.sdk}</code> <span class="ver" ${rolled(tool.required)}></span></b>
      <span class=${isMissing(tool) ? "t-body bad" : "t-body muted"}>${tool.legacy ? icon("description", "sm") : nothing}${toolDetail(tool)}</span>
    </span>
    <span class="trail toolend" ${ended({ kind: end.kind, pops: end.pops })}>${end.view}${toolMenu(project, tool)}</span>
  </div>`;
}

/** The dialog that picks an installed version of a plugin, which the project uses then. */
function openAddTool(project: Project): void {
  let plugin = "";
  let version = "";
  const choices = (): InstalledSdk[] => (state.inventory?.installed.value ?? []).filter((sdk) => sdk.Versions?.length);
  // The plugin that the project does not use yet comes first, and the version in use globally.
  const pick = (name: string) => {
    plugin = name;
    const sdk = choices().find((s) => s.Name === name);
    version = (sdk?.HasCurrent ? sdk.Current : sdk?.Versions[0]) ?? "";
  };
  const sending = notSending();
  openSheet({
    title: () => t("addTool"),
    icon: "add",
    onClose: () => (sending.closed = true),
    body: (close) => {
      // The installed versions may still be read, as on a page that is opened by its address.
      if (!state.inventory) return spinner();
      const sdks = choices();
      if (!sdks.some((s) => s.Name === plugin)) {
        const fresh = sdks.find((s) => !project.tools.some((tool) => tool.sdk === s.Name)) ?? sdks[0];
        if (fresh) pick(fresh.Name);
      }
      const sdk = sdks.find((s) => s.Name === plugin);
      if (!sdk) {
        return html`<p class="t-body muted">${t("noVersions")}</p>
          <div class="actions"><button type="button" class="btn text" data-autofocus @click=${close}>${t("close")}</button></div>`;
      }
      if (!sdk.Versions.includes(version)) pick(plugin);
      // The dialog stays until the computer has taken the task, and says why where it did not.
      const submit = (event: Event) => {
        event.preventDefault();
        return sendRequest(sending, () => queueTask(useRequest(project.path, plugin, version)), close);
      };
      const changed = (change: () => void) => () => {
        change();
        sending.refusal = "";
        update();
      };
      return html`<form @submit=${submit} aria-busy=${sending.busy}>
        <div class="field"><label for="toolPlugin">${t("plugin")}</label>
          <select id="toolPlugin" data-autofocus @change=${(event: Event) => changed(() => pick((event.target as HTMLSelectElement).value))()}>
            ${repeat(sdks, (s) => s.Name, (s) => html`<option value=${s.Name} .selected=${s.Name === plugin}>${s.Name}</option>`)}
          </select>
        </div>
        <div class="field"><label for="toolVersion">${t("version")}</label>
          <select id="toolVersion" @change=${(event: Event) => changed(() => (version = (event.target as HTMLSelectElement).value))()}>
            ${repeat(sdk.Versions, (v) => v, (v) => html`<option value=${v} .selected=${v === version}>${v}</option>`)}
          </select>
        </div>
        ${sending.refusal ? html`<p class="t-label bad" id="toolProblem" role="alert">${sending.refusal}</p>` : nothing}
        <div class="actions">
          <button type="button" class="btn text" @click=${close}>${t("cancel")}</button>
          <button type="submit" class="btn primary" id="toolOk" ?disabled=${sending.busy}>${t("useInProject")}</button>
        </div>
      </form>`;
    },
  });
}

const addToolButton = (project: Project) =>
  readOnly()
    ? nothing
    : html`<button type="button" class="btn tonal" id="addTool" @click=${() => openAddTool(project)}>${icon("add", "sm")}<span>${t("addTool")}</span></button>`;

/**
 * The label of the button that installs what a project misses: "Install missing (3)", whose number rolls as the tools are installed one by
 * one (count-text.ts). The button is named by the whole label, as before.
 */
export function installMissingLabel(missing: number) {
  return countedText(tf("installMissing", { n: missing }), missing);
}

function body(project: Project) {
  if (project.error) {
    // The file may be put right and the folder asked again, which is what the person does first. Only a folder that was
    // added is forgotten: that of a development container is the container's.
    return stateBlock({
      error: true,
      icon: "error",
      title: t("projectError"),
      body: project.error,
      // Each comes in on a turn of its own (ui.ts: stateBlock).
      actions: [
        html`<button type="button" class="btn tonal" id="retryProject" ?disabled=${isRetrying(project.path)} @click=${() => retryProject(project.path)}>${t("retry")}</button>`,
        project.source === "added"
          ? html`<button type="button" class="btn danger" id="removeFailed" @click=${() => void removeProject(project.path)}>${t("removeFromList")}</button>`
          : nothing,
      ],
    });
  }
  if (project.loading && !project.file && !project.tools.length) return spinner();
  // What version files ask for is listed where there is no .vfox.toml, which "Add tool" writes.
  if (!project.file && !project.tools.length) return stateBlock({ icon: "folder-code", title: t("noProjectFileYet"), actions: addToolButton(project) });
  const installable = readOnly() ? [] : installableTools(project);
  return html`${installable.length
      ? installing(project)
        ? html`<div class="installing">${spinner(project.name, true)}<span class="t-body muted">${t("running")}</span></div>`
        : html`<button type="button" class="btn primary" id="installMissing" @click=${() => void installMissing(project.path)}>
            ${icon("download", "sm")}<span>${installMissingLabel(installable.length)}</span></button>`
      : nothing}
    ${project.tools.length
      ? html`<div class="list nlist" id="toolList">${foldingList(toolRows, project.tools, (tool) => project.path + "\n" + tool.sdk, (tool) => toolRow(project, tool))}</div>`
      : nothing}
    <div class="row">${addToolButton(project)}</div>`;
}

// Removes a project from the list, and gives the focus to the row beside it, which the change to the list does too.
async function removeFromList(project: Project): Promise<void> {
  const beside = adjacent(state.projects?.projects ?? [], project);
  const selector = beside ? `#projectList [data-project="${quoted(beside.path)}"] .rowopen` : "#addFirstProject, #addProject";
  const row = () => globalThis.document?.querySelector<HTMLElement>(selector) ?? null;
  const next = row();
  if (next) returnTo({ page: "projects", project: null }, next);
  await removeProject(project.path);
  renderNow();
  // Only where the focus fell to the body with the row: not from what the person went to meanwhile.
  const active = globalThis.document?.activeElement;
  if (!active || active === document.body) row()?.focus({ preventScroll: true });
}

// A path in one line, whose middle gives way to an ellipsis, so that its start and its folder stay, with the button that
// copies it.
function pathLine(path: string) {
  const at = path.replace(/[\\/]+$/, "").search(/[^\\/]*$/);
  const [head, tail] = at > 0 ? [path.slice(0, at), path.slice(at)] : ["", path];
  return html`<div class="midpathline">
    <code class="path midpath" title=${path}><span class="pathhead">${head}</span><span class="pathtail">${tail}</span></code>
    <button type="button" class="iconbtn sm" id="copyProjectPath" aria-label=${t("copyPath")} title=${t("copyPath")} @click=${() => void copyText(path)}>${icon("content-copy", "sm")}</button>
  </div>`;
}

function detail(path: string | null) {
  if (path === null) return nothing;
  const project = findProject(state.projects, path);
  if (!project) return state.projects ? nothing : spinner();
  const items = () => [
    ...(readOnly() ? [] : groupMenuItems(project.path)),
    ...(project.source === "added"
      ? [{ id: "remove", icon: "close", label: t("removeFromList"), danger: true, onclick: () => void removeFromList(project) }]
      : []),
  ];
  const menu = (event: Event) => openMenu(event.currentTarget as Element, items());
  return html`<div class="detail" id="projectDetail" data-path=${project.path}>
    <div class="detailhead">
      <button type="button" class="iconbtn back" id="projectBack" aria-label=${t("back")} title=${t("back")}
        @click=${() => goUp({ page: "projects", project: null })}>${icon("arrow-back")}</button>
      <!-- A tile for each project, so that the page of another project has its tile awake for its entrance, as its row has. -->
      ${keyed(project.path, headTile(project.name))}
      <div class="headtext">
        <h2 class="t-title-l">${project.name}</h2>
        ${project.source === "container" ? html`<div class="headtags">${containerTag(project)}</div>` : nothing}
        ${pathLine(project.path)}
      </div>
      <div class="headactions">
        ${reloading
          ? spinner(t("refresh"), true)
          : html`<button type="button" class="iconbtn" id="projectRefresh" aria-label=${t("refresh")} title=${t("refresh")} @click=${() => void refreshProjects()}>${icon("refresh")}</button>`}
        ${items().length
          ? html`<button type="button" class="iconbtn" id="projectMenu" aria-haspopup="menu" aria-label=${t("actions")} title=${t("actions")} @click=${menu}>${icon("more-vert")}</button>`
          : nothing}
      </div>
    </div>
    ${body(project)}
  </div>`;
}

export function projectsPage() {
  const shown = shownProject();
  const open = state.route.page === "projects" && state.route.project !== null;
  const empty = !!state.projects && !state.projects.projects.length;
  return html`<div class=${"listdetail" + (open ? " detail-open" : "") + (empty ? " none" : "")} id="projectsGrid">
    <div class="listhead">${pageHeader({ title: t("projects"), actions: empty ? undefined : html`${newGroupButton()}${addButton("addProject", "tonal")}` })}</div>
    <div class="pane-list">${list(shown)}</div>
    <div class="pane-detail">${detail(shown)}</div>
  </div>`;
}
