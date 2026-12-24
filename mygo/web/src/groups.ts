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

// The groups of the projects: projects that are kept on the same versions, which the page of the projects lists below them,
// and whose sheet adds and takes out projects and sets the versions of the group (docs/en/dev/remote-protocol.md, "Groups
// of projects"; the desktop's mygo/ui/groups.go does the same).

import { html, nothing } from "lit-html";
import { repeat } from "lit-html/directives/repeat.js";
import { api, messageOf, showError, snack, type Group, type GroupMember, type GroupUse, type Project, type RunRequest } from "./api";
import { loadGroups, onTasks, reloadProjects } from "./data";
import { notSending, sendRequest } from "./dialog-send";
import { t, tf, tn } from "./i18n";
import { flip } from "./motion";
import { openMenu, openSheet } from "./overlay";
import { findProject } from "./project-model";
import { dropFrom } from "./project-motion";
import { renderNow, update } from "./render";
import { RowMemory } from "./row-memory";
import { foldingList, rowClock } from "./rows";
import { state } from "./state";
import { cancelTask, isActive, runTask } from "./tasks";
import { groupHeader, icon, named, projectTile, tag } from "./ui";

/** The groups of the environment that is shown. */
export const groupsShown = (): Group[] => state.groups ?? [];

/** The name of the group that holds the project in the folder, "" for none. */
export function groupOfProject(path: string): string {
  return groupsShown().find((group) => group.projects.some((member) => member.path === path))?.name ?? "";
}

/** What a group holds, in a line: its projects and the versions that it keeps. */
export function groupSummary(group: Group): string {
  const versions = Object.keys(group.versions)
    .sort()
    .map((sdk) => sdk + " " + group.versions[sdk]);
  return [tn("projectGroupOne", "projectGroupMany", group.projects.length), ...(versions.length ? [versions.join(", ")] : [])].join(" · ");
}

/** Why a project of a group cannot take its versions, in words, "" where it can. */
export function problemText(member: GroupMember): string {
  return member.problem === "missing" ? t("projectGroupMissing") : member.problem === "readonly" ? t("projectGroupReadOnly") : "";
}

// ---- asking the computer ----

/** The rows of the groups and of the members of the group that is open, as the page draws them: those that change place as the groups change glide to it. */
const glidingRows = (): Iterable<HTMLElement> => globalThis.document?.querySelectorAll?.<HTMLElement>("#groupList .item, #groupMembers .item") ?? [];

/** Asks for a change of the groups, which answers them as they are then; what the computer refused with, in its words, or null where it took it. */
async function change(path: string, method: "POST" | "PUT" | "DELETE", body?: unknown): Promise<string | null> {
  const environment = state.environment;
  try {
    const answer = (await api(path, { method, ...(body === undefined ? {} : { body: JSON.stringify(body) }) })) as { groups?: Group[] };
    if (environment === state.environment && answer?.groups) {
      const groups = answer.groups;
      // The page is drawn at once, so that the rows that the change puts in other places can glide to them (FLIP) and do not jump.
      flip(glidingRows, () => {
        state.groups = groups;
        renderNow();
      });
    }
  } catch (error) {
    void loadGroups();
    return messageOf(error);
  }
  update();
  return null;
}

/** Makes a group; what the computer refused with, or null. */
export const createGroup = (name: string) => change("/api/groups", "POST", { name });

/** Renames a group; what the computer refused with, or null. */
export const renameGroup = (name: string, newName: string) => change("/api/groups", "PUT", { name, newName });

/** Puts the project in a group, which takes it out of the one it was in. */
const addMember = (name: string, path: string) => change("/api/groups/members", "PUT", { name, path });

/** Takes the project out of its group. */
const removeMember = (path: string) => change("/api/groups/members?path=" + encodeURIComponent(path), "DELETE");

const projectName = (path: string): string => state.projects?.projects.find((project) => project.path === path)?.name ?? path.replace(/[/\\]+$/, "").split(/[/\\]/).pop() ?? path;

/** Says what a refusal was, in a message. */
function say(refusal: string | null): boolean {
  if (refusal !== null) showError(refusal);
  return refusal === null;
}

/** Takes the project out of its group, and says so with the button that puts it back. */
export async function leaveGroup(path: string): Promise<void> {
  const from = groupOfProject(path);
  if (!from || !say(await removeMember(path))) return;
  snack(tf("projectGroupLeft", { project: projectName(path), group: from }), t("actionUndo"), () => void addMember(from, path).then(say), false, true);
}

/** Puts the project in the group, and says so with the button that puts it back where it was. */
export async function joinGroup(name: string, path: string): Promise<void> {
  const from = groupOfProject(path);
  if (!say(await addMember(name, path))) return;
  const project = projectName(path);
  snack(
    from ? tf("projectGroupMoved", { project, from, group: name }) : tf("projectGroupJoined", { project, group: name }),
    t("actionUndo"),
    () => void (from ? addMember(from, path) : removeMember(path)).then(say),
    false,
    true,
  );
}

/** Forgets a group, whose projects stay, and says so with the button that puts it back as it was. */
export async function deleteGroup(name: string): Promise<void> {
  const shown = groupsShown();
  const index = shown.findIndex((one) => one.name === name);
  const group = shown[index];
  // Its place, counted from 0, is always in the request that puts it back, the first place too: a group that held no project and no
  // version has nothing else to tell the computer that this puts a group back, and the place is what does. A group that this page
  // did not know has no place to go back to: it goes last, as one that is made does, and not first.
  const place = index >= 0 ? index : shown.length;
  if (!say(await change("/api/groups?name=" + encodeURIComponent(name), "DELETE"))) return;
  snack(
    tf("projectGroupDeleted", { name }),
    t("actionUndo"),
    // One request puts it back whole: its projects in their order, the versions that it held, and its place.
    () => void change("/api/groups", "POST", { name, projects: (group?.projects ?? []).map((member) => member.path), versions: group?.versions ?? {}, index: place }).then(say),
    false,
    true,
  );
}

// ---- using a version in the group ----

/** A change of a version of a group, whose tasks have not all ended. */
interface Pending {
  environment: string;
  group: string;
  sdk: string;
  version: string;
  tasks: number[];
  before: Record<string, string>;
}

const pending: Pending[] = [];

/**
 * Uses a version of a plugin in every project of the group that can take it, as a task for each, and says what it queued with
 * the button that cancels what has not run; what it did, once the tasks have ended, with the button that undoes it.
 */
export async function useInGroup(group: string, sdk: string, version: string): Promise<string | null> {
  const environment = state.environment;
  let use: GroupUse;
  try {
    use = (await api("/api/groups/use", { method: "POST", body: JSON.stringify({ name: group, sdk, version }) })) as GroupUse;
  } catch (error) {
    return messageOf(error);
  }
  void loadGroups();
  if (environment !== state.environment) return null;
  if (use.skipped?.length) {
    const left = use.skipped.map((one) => tf("projectGroupSkip", { name: one.name, reason: problemText(one) })).join("; ");
    showError(tf("projectGroupSkipped", { list: left }));
  }
  const tasks = use.tasks ?? [];
  if (!tasks.length) return null;
  pending.push({ environment, group, sdk, version, tasks: tasks.map((task) => task.id), before: use.before ?? {} });
  snack(
    tn("projectGroupUsingOne", "projectGroupUsingMany", tasks.length, { sdk, version }),
    t("cancel"),
    () => void Promise.all(tasks.map((task) => cancelTask(task.id))),
    false,
    true,
  );
  return null;
}

// What the tasks of a change of the group say once they all ended: the Undo of what was done.
onTasks((tasks) => {
  for (let at = pending.length - 1; at >= 0; at--) {
    const one = pending[at];
    const mine = tasks.filter((task) => one.tasks.includes(task.id));
    if (mine.some((task) => isActive(task))) continue;
    pending.splice(at, 1);
    const done = mine.filter((task) => task.status === "succeeded" && task.path);
    if (!done.length || one.environment !== state.environment) continue;
    const paths = done.map((task) => task.path!);
    snack(
      tn("projectGroupUsedOne", "projectGroupUsedMany", done.length, { sdk: one.sdk, version: one.version }),
      t("actionUndo"),
      () => void undoGroupUse(one, paths),
      false,
      true,
    );
  }
});

// Has each project use what it used before, unless its file asks for something else by now: the files of the projects are read
// anew first, as they change by hand, too. A project that used nothing has the tool taken out again.
async function undoGroupUse(one: Pending, paths: string[]): Promise<void> {
  const environment = state.environment;
  const read = await reloadProjects();
  if (environment !== state.environment) return;
  if (!read) {
    snack(t("undoUnchecked"));
    return;
  }
  let undone = 0;
  for (const path of paths) {
    const project: Project | undefined = findProject(read, path);
    const tool = project?.tools.find((entry) => entry.sdk === one.sdk);
    if (!project || project.error || tool?.required !== one.version) continue;
    const before = one.before[path];
    const request: RunRequest = before ? { operation: "use", sdk: one.sdk, version: before, scope: "project", path } : { operation: "unuse", sdk: one.sdk, scope: "project", path };
    if (await runTask(request)) undone++;
  }
  if (!undone) snack(t("undoChangedSince"));
}

// ---- the page of the projects ----

// The sheet of a group, or of a name that is asked.
interface Sheeted {
  name: string;
  view: "group" | "name" | "version";
  /** The view that the sheet opened with, which is its first step: a group that is made asks for its name first. */
  home: "group" | "name";
  /** The group that is renamed, "" where one is made. */
  from: string;
  text: string;
  plugin: string;
  version: string;
  /** What goes on once a group that was asked for exists. */
  then?: (name: string) => void;
  sending: ReturnType<typeof notSending>;
}

// What the lists of the groups drew last, so that a row that goes folds away and one that comes grows in (rows.ts): on the page of the
// projects the groups, and the section that holds them, which is a row of its own; in the sheet of a group its projects, the versions
// that it keeps, and the line that says it holds no project.
const sectionRows = new RowMemory<Group[]>(rowClock);
const groupRows = new RowMemory<Group>(rowClock);
const memberRows = new RowMemory<GroupMember>(rowClock);
const versionRows = new RowMemory<string>(rowClock);
const emptyRows = new RowMemory<string>(rowClock);

/** Has the lists of a sheet forget what they drew: what the sheet shows then is no arrival, and no row of another group leaves in it. */
function forgetSheetRows(): void {
  memberRows.forget();
  versionRows.forget();
  emptyRows.forget();
}

// A group of the page of the projects: it opens its sheet.
const groupRow = (group: Group) => html`<div class="item linkrow" data-group=${group.name}>
  <button type="button" class="rowopen" aria-label=${group.name + ", " + groupSummary(group)} @click=${() => openGroup(group.name)}></button>
  <span class="icon-tile">${icon("workspaces")}</span>
  <span class="grow"><b>${group.name}</b><span class="muted t-body">${groupSummary(group)}</span></span>
  ${icon("chevron-right", "sm muted chevron")}
</div>`;

const groupsCard = (groups: Group[]) => html`<section class="group" id="groupsCard">
  ${groupHeader(
    t("projectGroups"),
    html`<button type="button" class="btn text" id="newGroup" @click=${() => openNewGroup()}>${icon("add", "sm")}<span>${t("projectGroupNew")}</span></button>`,
    "h-groups",
  )}
  <div class="list nlist" id="groupList">${foldingList(groupRows, groups, (group) => group.name, groupRow)}</div>
</section>`;

/**
 * The groups under the list of the projects, nothing where there are none: the section grows in as the first group is made, and folds
 * away as the last one goes, and a group in it does the same (docs/en/dev/ui-spec.md#groups-of-projects).
 */
export function groupSection() {
  const groups = state.groups;
  // What the page draws before the groups are read is no arrival, and the groups that come back after the last went are a new list.
  if (!groups || !groups.length) groupRows.forget();
  if (!groups) {
    sectionRows.forget();
    return nothing;
  }
  return foldingList(sectionRows, groups.length ? [groups] : [], () => "groups", groupsCard);
}

/** The mark of the group that holds a project, in the row of the list of the projects. */
export function groupTag(path: string) {
  const name = groupOfProject(path);
  return name ? tag(name) : nothing;
}

/** The entries of the menu of a project that put it in a group or take it out of its own, with the one that makes a group for it. */
export function groupMenuItems(path: string) {
  const own = groupOfProject(path);
  return [
    ...groupsShown()
      .filter((group) => group.name !== own)
      .map((group) => ({ id: "group-add", icon: "workspaces", label: tf("projectGroupMenuAdd", { name: group.name }), onclick: () => void joinGroup(group.name, path) })),
    ...(own ? [{ id: "group-leave", icon: "folder-off", label: tf("projectGroupMenuLeave", { name: own }), onclick: () => void leaveGroup(path) }] : []),
    { id: "group-new", icon: "add", label: t("projectGroupNew"), onclick: () => openNewGroup((name) => void joinGroup(name, path)) },
  ];
}

/** Asks for the name of a group, makes it, and opens it. */
export function openNewGroup(then?: (name: string) => void): void {
  openGroupSheet({ name: "", view: "name", home: "name", from: "", text: "", plugin: "", version: "", then, sending: notSending() });
}

/** Opens the sheet of a group. */
export function openGroup(name: string): void {
  openGroupSheet({ name, view: "group", home: "group", from: "", text: "", plugin: "", version: "", sending: notSending() });
}

/**
 * Where the view of the sheet lies in its flow, which the sheet moves by (overlay.ts): a group that is made is asked for its name
 * first and then shown, and what asks about a group (its name again, the version to use) comes after it.
 */
export function groupStep(sheet: { view: "group" | "name" | "version"; home: "group" | "name"; from: string }): number {
  const named = sheet.home === "name" ? 1 : 0;
  if (sheet.view === "group") return named;
  if (sheet.view === "name" && !sheet.from) return 0;
  return named + 1;
}

function openGroupSheet(sheet: Sheeted): void {
  // The lists of the sheet are those of its group: what the sheet before drew of another group is no part of them.
  forgetSheetRows();
  let shown = sheet.view;
  openSheet({
    title: () => (sheet.view === "name" ? t(sheet.from ? "projectGroupRenameTitle" : "projectGroupNew") : sheet.view === "version" ? tf("projectGroupVersionTitle", { name: sheet.name }) : sheet.name),
    icon: "workspaces",
    onClose: () => (sheet.sending.closed = true),
    step: () => groupStep(sheet),
    body: (close) => {
      // A view that comes is made anew, with its rows: they are no arrival, nor do the rows of the view before leave in it.
      if (sheet.view !== shown) {
        shown = sheet.view;
        forgetSheetRows();
      }
      return sheet.view === "name" ? nameView(sheet, close) : sheet.view === "version" ? versionView(sheet) : groupView(sheet, close);
    },
  });
}

function nameView(sheet: Sheeted, close: () => void) {
  const submit = (event: Event) => {
    event.preventDefault();
    const text = sheet.text.trim();
    if (sheet.from && text === sheet.from) {
      sheet.view = "group";
      update();
      return;
    }
    return sendRequest(
      sheet.sending,
      () => (sheet.from ? renameGroup(sheet.from, text) : createGroup(text)),
      () => {
        sheet.name = text;
        sheet.view = "group";
        sheet.then?.(text);
        update();
      },
    );
  };
  const back = () => (sheet.from ? ((sheet.view = "group"), (sheet.sending.refusal = ""), update()) : close());
  return html`<form @submit=${submit} aria-busy=${sheet.sending.busy}>
    <div class="field"><label for="groupName">${t("projectGroupNameLabel")}</label>
      <input id="groupName" data-autofocus autocomplete="off" .value=${sheet.text}
        @input=${(event: Event) => {
          sheet.text = (event.target as HTMLInputElement).value;
          sheet.sending.refusal = "";
          update();
        }}></div>
    ${sheet.sending.refusal ? html`<p class="t-label bad" id="groupProblem" role="alert">${sheet.sending.refusal}</p>` : nothing}
    <div class="actions">
      <button type="button" class="btn text" @click=${back}>${t("cancel")}</button>
      <button type="submit" class="btn primary" id="groupOk" ?disabled=${sheet.sending.busy}>${t(sheet.from ? "projectGroupRename" : "projectGroupCreate")}</button>
    </div>
  </form>`;
}

function versionView(sheet: Sheeted) {
  const sdks = (state.inventory?.installed.value ?? []).filter((sdk) => sdk.Versions?.length);
  const held = groupsShown().find((group) => group.name === sheet.name)?.versions ?? {};
  const pick = (name: string) => {
    sheet.plugin = name;
    const sdk = sdks.find((one) => one.Name === name);
    const kept = held[name];
    sheet.version = (kept && sdk?.Versions.includes(kept) ? kept : sdk?.HasCurrent ? sdk.Current : sdk?.Versions[0]) ?? "";
  };
  if (!sdks.some((sdk) => sdk.Name === sheet.plugin)) pick(sdks[0]?.Name ?? "");
  const sdk = sdks.find((one) => one.Name === sheet.plugin);
  if (!sdk) {
    return html`<p class="t-body muted">${t("noVersions")}</p>
      <div class="actions"><button type="button" class="btn text" data-autofocus @click=${() => ((sheet.view = "group"), update())}>${t("cancel")}</button></div>`;
  }
  if (!sdk.Versions.includes(sheet.version)) pick(sheet.plugin);
  const submit = (event: Event) => {
    event.preventDefault();
    return sendRequest(sheet.sending, () => useInGroup(sheet.name, sheet.plugin, sheet.version), () => ((sheet.view = "group"), update()));
  };
  return html`<form @submit=${submit} aria-busy=${sheet.sending.busy}>
    <div class="field"><label for="groupPlugin">${t("plugin")}</label>
      <select id="groupPlugin" data-autofocus @change=${(event: Event) => (pick((event.target as HTMLSelectElement).value), update())}>
        ${repeat(sdks, (one) => one.Name, (one) => html`<option value=${one.Name} .selected=${one.Name === sheet.plugin}>${one.Name}</option>`)}
      </select></div>
    <div class="field"><label for="groupVersion">${t("version")}</label>
      <select id="groupVersion" @change=${(event: Event) => ((sheet.version = (event.target as HTMLSelectElement).value), update())}>
        ${repeat(sdk.Versions, (v) => v, (v) => html`<option value=${v} .selected=${v === sheet.version}>${v}</option>`)}
      </select></div>
    ${sheet.sending.refusal ? html`<p class="t-label bad" id="groupProblem" role="alert">${sheet.sending.refusal}</p>` : nothing}
    <div class="actions">
      <button type="button" class="btn text" @click=${() => ((sheet.view = "group"), (sheet.sending.refusal = ""), update())}>${t("cancel")}</button>
      <button type="submit" class="btn primary" id="groupApply" ?disabled=${sheet.sending.busy}>${t("projectGroupApply")}</button>
    </div>
  </form>`;
}

function memberRow(member: GroupMember) {
  const problem = problemText(member);
  return html`<div class="item" data-living data-member=${member.path}>
    ${projectTile(member.name)}
    <span class="grow"><b>${member.name}</b>
      <span class="muted t-label pathline" title=${member.path}>${member.path}</span>
      ${problem ? html`<span class="bad t-body">${problem}</span>` : nothing}</span>
    <button type="button" class="iconbtn sm" data-leave=${member.path} aria-label=${named(t("projectGroupRemoveMember"), member.name)} title=${t("projectGroupRemoveMember")}
      @click=${() => void leaveGroup(member.path)}>${icon("folder-off", "sm")}</button>
  </div>`;
}

// A version that a group keeps, which is used again for its projects.
function versionRow(group: Group, sdk: string) {
  return html`<div class="item" data-version-of=${sdk}>
    <span class="icon-tile">${icon("layers")}</span>
    <span class="grow"><b>${sdk}</b><span class="muted t-body">${group.versions[sdk] ?? ""}</span></span>
    <button type="button" class="iconbtn sm" data-again=${sdk} aria-label=${named(t("projectGroupUseAgain"), sdk)} title=${t("projectGroupUseAgain")} ?disabled=${!group.projects.length}
      @click=${() => void useInGroup(group.name, sdk, group.versions[sdk]).then(say)}>${icon("refresh", "sm")}</button>
  </div>`;
}

function groupView(sheet: Sheeted, close: () => void) {
  const group = groupsShown().find((one) => one.name === sheet.name);
  if (!group) return nothing;
  const free = (state.projects?.projects ?? []).filter((project) => !group.projects.some((member) => member.path === project.path));
  const add = (event: Event) => {
    const button = event.currentTarget as Element;
    return openMenu(
      button,
      free.map((project) => {
        const other = groupOfProject(project.path);
        return {
          id: "member-add",
          icon: "folder-code",
          label: other ? tf("projectGroupAddFrom", { name: project.name, group: other }) : project.name,
          // The member that this makes flies into its place in the list from the button that opened the menu.
          onclick: () => {
            dropFrom("member:" + project.path, button);
            void joinGroup(group.name, project.path);
          },
        };
      }),
    );
  };
  const versions = Object.keys(group.versions).sort();
  // The rows are drawn for each drawing of the sheet, whether or not the list that holds them is: what a list does not hold any more folds
  // away in it, and the line that says there is none grows in as the last of them goes, the other way round as the first one comes.
  const members = foldingList(memberRows, group.projects, (member) => member.path, (member) => memberRow(member));
  const kept = foldingList(versionRows, versions, (sdk) => sdk, (sdk) => versionRow(group, sdk));
  const empty = foldingList(emptyRows, group.projects.length ? [] : ["empty"], (one) => one, () => html`<p class="t-body muted">${t("projectGroupEmpty")}</p>`);
  return html`<div class="row">
      <button type="button" class="btn tonal" id="groupAddProject" aria-haspopup="menu" ?disabled=${!free.length} @click=${add}>${icon("add", "sm")}<span>${t("projectGroupAddProject")}</span></button>
      <button type="button" class="btn tonal" id="groupSetVersion" @click=${() => ((sheet.view = "version"), update())}>${icon("layers", "sm")}<span>${t("projectGroupSetVersion")}</span></button>
    </div>
    ${memberRows.drawing ? html`<div class="list nlist" id="groupMembers">${members}</div>` : nothing}
    ${empty}
    ${versionRows.drawing ? html`<div class="list nlist" id="groupVersions">${kept}</div>` : nothing}
    <div class="actions">
      <button type="button" class="btn text" id="groupDelete" @click=${() => (close(), void deleteGroup(group.name))}>${icon("delete", "sm")}<span>${t("projectGroupDelete")}</span></button>
      <button type="button" class="btn text" id="groupRename" @click=${() => ((sheet.view = "name"), (sheet.from = group.name), (sheet.text = group.name), (sheet.sending.refusal = ""), update())}>${icon("edit", "sm")}<span>${t("projectGroupRename")}</span></button>
      <button type="button" class="btn text" id="groupClose" data-autofocus @click=${close}>${t("close")}</button>
    </div>`;
}
