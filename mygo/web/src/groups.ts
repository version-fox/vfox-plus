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
import { ApiError, api, apiIn, inEnvironment, messageOf, showError, snack, unsaved, type Group, type GroupMember, type GroupUse, type Project, type RunRequest } from "./api";
import { countedText } from "./count-text";
import { loadGroups, loadTasks, onTasks, reloadProjectsOf } from "./data";
import { notSending, sendRequest } from "./dialog-send";
import { t, tf, tn } from "./i18n";
import { flip } from "./motion";
import { openMenu, openSheet } from "./overlay";
import { useRequest } from "./project-actions";
import { findProject, namesApart } from "./project-model";
import { dropFrom, forgetDrop } from "./project-motion";
import { renderNow, update } from "./render";
import { navigate } from "./router";
import { RowMemory } from "./row-memory";
import { foldingList, rowClock } from "./rows";
import { state } from "./state";
import { cancelTask, endedIn, queued, queueTask, type Queued } from "./tasks";
import { groupHeader, icon, named, projectTile, tag } from "./ui";

/** The groups of the environment that is shown. */
export const groupsShown = (): Group[] => state.groups ?? [];

/** The name of the group that holds the project in the folder, "" for none. */
export function groupOfProject(path: string): string {
  return groupsShown().find((group) => group.projects.some((member) => member.path === path))?.name ?? "";
}

/** How many projects a group holds, in words: the count of the line of the group, which rolls as projects join the group and leave it. */
const groupProjects = (group: Group): string => tn("projectGroupOne", "projectGroupMany", group.projects.length);

/** The versions that a group keeps, as the line of the group says them after its count (" · nodejs 22, java 21"), and nothing where it keeps none. */
function groupKept(group: Group): string {
  const versions = Object.keys(group.versions)
    .sort()
    .map((sdk) => sdk + " " + group.versions[sdk]);
  return versions.length ? " · " + versions.join(t("listSeparator")) : "";
}

/** What a group holds, in a line: its projects and the versions that it keeps. */
export function groupSummary(group: Group): string {
  return groupProjects(group) + groupKept(group);
}

/** Why a project of a group cannot take its versions, in words, "" where it can. */
export function problemText(member: GroupMember): string {
  return member.problem === "missing" ? t("projectGroupMissing") : member.problem === "readonly" ? t("projectGroupReadOnly") : "";
}

// ---- asking the computer ----

/** The rows of the groups and of the members of the group that is open, as the page draws them: those that change place as the groups change glide to it. */
const glidingRows = (): Iterable<HTMLElement> => globalThis.document?.querySelectorAll?.<HTMLElement>("#groupList .item, #groupMembers .item") ?? [];

/**
 * Asks for a change of the groups, which answers them as they are then; what the computer refused with, in its words, or null where it took it.
 * `of` is the environment of the groups where it is not the shown one, whose groups the page then does not show. Every request of the change
 * is about its environment, whatever the page shows by then.
 */
async function change(path: string, method: "POST" | "PUT" | "DELETE", body?: unknown, of?: string): Promise<string | null> {
  const environment = of ?? state.environment;
  let answer: { groups?: Group[] } | undefined;
  try {
    answer = (await apiIn(environment, path, { method, ...(body === undefined ? {} : { body: JSON.stringify(body) }) })) as { groups?: Group[] };
  } catch (error) {
    if (!unsaved(error)) {
      void loadGroups();
      return messageOf(error);
    }
    // The computer made the change and could not write the settings that say so: it is said, and the page goes on as for a change that was saved,
    // with its Undo, as the desktop does (mygo/ui/groups.go). The answer holds no groups, which are read and shown as those of an answer are.
    showError(inEnvironment(environment, messageOf(error)));
    answer = await (apiIn(environment, "/api/groups") as Promise<{ groups?: Group[] }>).catch(() => undefined);
  }
  if (environment === state.environment && answer?.groups) {
    const groups = answer.groups;
    // The page is drawn at once, so that the rows that the change puts in other places can glide to them (FLIP) and do not jump.
    flip(glidingRows, () => {
      state.groups = groups;
      renderNow();
    });
  }
  update();
  return null;
}

/** Makes a group; what the computer refused with, or null. */
export const createGroup = (name: string) => change("/api/groups", "POST", { name });

/** Renames a group; what the computer refused with, or null. */
export const renameGroup = (name: string, newName: string) => change("/api/groups", "PUT", { name, newName });

/** Puts the project in a group, which takes it out of the one it was in. `of` is as in `change`. */
const addMember = (name: string, path: string, of?: string) => change("/api/groups/members", "PUT", { name, path }, of);

/** Takes the project out of its group. `of` is as in `change`. */
const removeMember = (path: string, of?: string) => change("/api/groups/members?path=" + encodeURIComponent(path), "DELETE", undefined, of);

const projectName = (path: string, projects = state.projects?.projects): string => projects?.find((project) => project.path === path)?.name ?? path.replace(/[/\\]+$/, "").split(/[/\\]/).pop() ?? path;

/**
 * The name of the project in the folder among the projects of a group, whose members are given: its own, and where another project of the
 * group is called the same, the folders that tell them apart (`app · a`, `app · b`; project-model.ts: namesApart), as the desktop names it
 * (mygo/ui/groups.go: nameAmong). A message that says what became of a project is read beside the list of its group, which has both of
 * them, so that the bare name of one would read as the other. A name that no other of the group has stays bare, and a project that is not
 * among the members has the name that it is known by (`fallback`).
 */
function nameAmong(members: GroupMember[], path: string, fallback = projectName(path)): string {
  const at = members.findIndex((member) => member.path === path);
  return at >= 0 ? namesApart(members)[at] : fallback;
}

/** The members of the group of that name, as the page has them now. */
const membersOf = (group: string): GroupMember[] => groupsShown().find((one) => one.name === group)?.projects ?? [];

/** Says what a refusal of a change of the groups of `environment` was, in a message. */
function say(refusal: string | null, environment: string): boolean {
  if (refusal !== null) showError(inEnvironment(environment, refusal));
  return refusal === null;
}

// A change of the groups is offered to be taken back, wherever the person is once the computer answers, and the Undo asks the environment that
// it was made in (as with `runUndoable`).

/** Takes the project out of its group, and says so with the button that puts it back. */
export async function leaveGroup(path: string): Promise<void> {
  const environment = state.environment;
  const from = groupOfProject(path);
  // The project is named among the projects of the group as they were, which it was one of: the groups that the computer answers with do not have it.
  const held = membersOf(from);
  if (!from || !say(await removeMember(path), environment)) return;
  snack(tf("projectGroupLeft", { project: nameAmong(held, path), group: from }), t("actionUndo"), () => void addMember(from, path, environment).then((refusal) => say(refusal, environment)), false, environment);
}

/** Puts the project in the group, and says so with the button that puts it back where it was. */
export async function joinGroup(name: string, path: string): Promise<void> {
  const environment = state.environment;
  const from = groupOfProject(path);
  // As it would be named among the projects of the group as they are, for where the page shows another environment once the computer answers.
  const joining = nameAmong([...membersOf(name), { path, name: projectName(path) }], path);
  if (!say(await addMember(name, path), environment)) {
    // The row that the menu would have flown in does not come: the place of its button is none of a row that comes later.
    forgetDrop("member:" + path);
    return;
  }
  // The project is named among the projects of the group as the computer answered them, which has it.
  const project = environment === state.environment ? nameAmong(membersOf(name), path) : joining;
  snack(
    from ? tf("projectGroupMoved", { project, from, group: name }) : tf("projectGroupJoined", { project, group: name }),
    t("actionUndo"),
    () => void (from ? addMember(from, path, environment) : removeMember(path, environment)).then((refusal) => say(refusal, environment)),
    false,
    environment,
  );
}

/** Forgets a group, whose projects stay, and says so with the button that puts it back as it was. */
export async function deleteGroup(name: string): Promise<void> {
  const environment = state.environment;
  const shown = groupsShown();
  const index = shown.findIndex((one) => one.name === name);
  const group = shown[index];
  // Its place, counted from 0, is always in the request that puts it back, the first place too: a group that held no project and no
  // version has nothing else to tell the computer that this puts a group back, and the place is what does. A group that this page
  // did not know has no place to go back to: it goes last, as one that is made does, and not first.
  const place = index >= 0 ? index : shown.length;
  if (!say(await change("/api/groups?name=" + encodeURIComponent(name), "DELETE"), environment)) return;
  snack(
    tf("projectGroupDeleted", { name }),
    t("actionUndo"),
    // One request puts it back whole: its projects in their order, the versions that it held, and its place.
    () => void change("/api/groups", "POST", { name, projects: (group?.projects ?? []).map((member) => member.path), versions: group?.versions ?? {}, index: place }, environment).then((refusal) => say(refusal, environment)),
    false,
    environment,
  );
}

// ---- using a version in the group ----

/** A change of a version of a group, whose tasks have not all ended. */
interface Pending extends Queued {
  environment: string;
  group: string;
  sdk: string;
  version: string;
  /** What each queued project used before, by its folder: "" for none. A project that is not here has no known version, and Undo leaves it. */
  before: Record<string, string>;
  /** The projects of `before` that used the version without creating a symlink. */
  unlink: Record<string, true>;
  /** The queued projects whose version before was read and cannot be written back as it was, by their folders: Undo leaves them, and says so. */
  unwritable: Record<string, true>;
  /** The version that the group held for the plugin before, "" where it held none. */
  remembered: string;
  /** The name of the change that the computer keeps to take it back whole; absent where the computer is older and keeps none. */
  id?: string;
}

const pending: Pending[] = [];

// The changes of a version that were asked for of the computer, which has not answered yet.
const asking: { environment: string; group: string }[] = [];

/** Whether the group has a version being changed: the computer is asked to, or the tasks that it queued have not all ended. */
export function changing(group: string): boolean {
  const mine = (one: { environment: string; group: string }) => one.group === group && one.environment === state.environment;
  return asking.some(mine) || pending.some(mine);
}

/**
 * Uses a version of a plugin in every project of the group that can take it, as a task for each, and says what it queued with
 * the button that cancels what has not run; what it did, once the tasks have ended, with the button that undoes it.
 */
export async function useInGroup(group: string, sdk: string, version: string): Promise<string | null> {
  // The sheet shows that the group is busy from the moment that it is asked, not from the moment that the computer answers.
  const asked = { environment: state.environment, group };
  asking.push(asked);
  update();
  try {
    return await queueUse(asked.environment, group, sdk, version);
  } finally {
    asking.splice(asking.indexOf(asked), 1);
    update();
  }
}

async function queueUse(environment: string, group: string, sdk: string, version: string): Promise<string | null> {
  // The projects of the group as it is asked, which name those that it leaves out: the page may show another environment once the computer answers.
  const held = membersOf(group);
  let use: GroupUse;
  try {
    use = (await api("/api/groups/use", { method: "POST", body: JSON.stringify({ name: group, sdk, version }) })) as GroupUse;
  } catch (error) {
    return messageOf(error);
  }
  // The change is noted as it stands when the computer answered it: a list of the tasks that is asked for from now on is asked for after they exist.
  const change = queued((use.tasks ?? []).map((task) => task.id));
  void loadGroups();
  if (use.skipped?.length) {
    // Each is named among the projects of the group, which has them all: two of one name are told apart by where they are. The reasons
    // are sentences, which the separator of the language follows: they lose their full stop in a list (as on the desktop).
    const left = use.skipped
      .map((one) => tf("projectGroupSkip", { name: nameAmong(held, one.path, one.name), reason: problemText(one).replace(/[.。]+$/, "") }))
      .join(t("listSeparator"));
    showError(inEnvironment(environment, tf("projectGroupSkipped", { list: left })));
  }
  const tasks = use.tasks ?? [];
  if (!tasks.length) return null;
  pending.push({
    environment,
    group,
    sdk,
    version,
    ...change,
    before: use.before ?? {},
    unlink: use.unlink ?? {},
    unwritable: use.unwritable ?? {},
    remembered: use.remembered ?? "",
    id: use.id,
  });
  // The list is asked for as well as waited for: the tasks may all have ended, and been read, before the answer came, which would leave the group
  // busy until the next event of a task.
  void loadTasks();
  snack(
    tn("projectGroupUsingOne", "projectGroupUsingMany", tasks.length, { sdk, version }),
    t("cancel"),
    () => void Promise.all(tasks.map((task) => cancelTask(task.id, environment))),
    false,
    environment,
  );
  return null;
}

// What the tasks of a change of the group say once they all ended: the Undo of what was done.
onTasks((tasks, read) => {
  for (let at = pending.length - 1; at >= 0; at--) {
    const one = pending[at];
    const mine = endedIn(one, tasks, read);
    if (!mine) continue;
    pending.splice(at, 1);
    const done = mine.filter((task) => task.status === "succeeded" && task.path);
    if (!done.length) continue;
    const paths = done.map((task) => task.path!);
    // What vfox wrote in the file of each, which is the installed version that the name of the change stands for (`22` as `22.21.0`): the name itself
    // where the computer does not say.
    const wrote = Object.fromEntries(done.map((task) => [task.path!, task.wrote || one.version]));
    snack(
      tn("projectGroupUsedOne", "projectGroupUsedMany", done.length, { sdk: one.sdk, version: one.version }),
      t("actionUndo"),
      () => void undoGroupUse(one, paths, wrote),
      false,
      one.environment,
    );
  }
});

/**
 * What the file of a project asks for of a plugin, as the desktop reads it (`askedFor` of mygo/state/groups.go): the version that the file writes,
 * "" where it asks for none, and null where nothing is known of it. That is a project that the page does not list, one whose file cannot be read,
 * and one that the computer is still reading, which shows no tools yet or those of the reading before: nothing says that it still asks for what
 * the change set (the desktop has no such state, as it waits for its reading). A version that another version file asks for, such as an .nvmrc,
 * is none that `vfox use --project` writes and is not counted (its row is `legacy`), so that a project whose .vfox.toml no longer names the plugin
 * asks for none, whatever its .nvmrc says. The plugin is told by its name whatever the case, and where more than one row names it the last counts,
 * as it does there.
 */
function askedFor(project: Project | undefined, sdk: string): string | null {
  if (!project || project.error || project.loading) return null;
  let version = "";
  for (const tool of project.tools) if (!tool.legacy && tool.sdk.toLowerCase() === sdk.toLowerCase()) version = tool.required;
  return version;
}

/** A project that the computer refused to put back, and what it said of it, in the language of the page. */
interface Refused {
  path: string;
  message: string;
}

// What the computer refused with, as it stands in a list: on one line, as the snack bar keeps the line breaks of what it shows, which would cut
// the list in pieces, and without its full stop, as the sentences of a list lose theirs (the Undo of a plan and the projects that a use left
// out are said so, too).
const asReason = (message: string): string => message.split(/\s+/).filter(Boolean).join(" ").replace(/[.。]+$/, "");

/** How many of the projects that an undo left as they are one kind of them lists, as the desktop does and as many as the Undo of a plan lists. */
const MAX_LISTED = 4;

// The first of what a kind lists, and, where there are more, how many more, as the last item of the list: a group holds as many projects as the person
// put in it, and the message stays until it is closed.
function listed(items: string[]): string {
  const shown = items.slice(0, MAX_LISTED);
  if (items.length > MAX_LISTED) shown.push(tf("groupUndoMore", { count: items.length - MAX_LISTED }));
  return shown.join(t("listSeparator"));
}

/**
 * Says which projects the undo of a change of a group left as they are, and why, as the desktop does (`undoProjectsText` of mygo/ui/parts.go): those
 * whose version before the change was not read, those whose version cannot be written back as it was, those that were changed since, those that were
 * removed from the list since (which only this page says: the desktop reads the folder of such a project), and those that the computer refused to put
 * back, for the version that their file held before is none that vfox takes (`22.*`), which the desktop says as a line of its own, too. Each kind is a
 * line, in this order, and the lines are those of one message (the snack bar keeps its line breaks). A refusal is said as the
 * Undo of a plan says a command that it left as it is, the project for the command and what the computer said for the reason, in the words of the page.
 * The projects are told apart by the folders that tell them apart among all that the message names, which is one reading of the five lists, so that two
 * projects of one name, of whatever kinds, are not all left as the same "app". Nothing is said where there is none.
 */
function undoProjectsText(unknown: string[], unwritable: string[], changed: string[], removed: string[], refused: Refused[], projects: Project[]): string {
  const names = namesOf([...unknown, ...unwritable, ...changed, ...removed, ...refused.map((one) => one.path)], projects);
  const list = (from: number, to: number) => listed(names.slice(from, to));
  const lines: string[] = [];
  if (unknown.length) lines.push(tf("undoUnknown", { projects: list(0, unknown.length) }));
  const unread = unknown.length;
  if (unwritable.length) lines.push(tf("undoUnwritable", { projects: list(unread, unread + unwritable.length) }));
  const kept = unread + unwritable.length;
  if (changed.length) lines.push(tf("undoChangedProjects", { projects: list(kept, kept + changed.length) }));
  const listedStill = kept + changed.length;
  if (removed.length) lines.push(tf("undoRemovedProjects", { projects: list(listedStill, listedStill + removed.length) }));
  if (refused.length) {
    const skipped = refused.map((one, at) => tf("planUndoSkip", { line: names[listedStill + removed.length + at], reason: asReason(one.message) }));
    lines.push(tf("planUndoSkipped", { list: listed(skipped) }));
  }
  return lines.join("\n");
}

// What an undo says once it is done, and whether the person has to see it, so that it stays until it is dismissed.
interface Ending {
  text: string;
  stays: boolean;
}

// Puts back what the change did, on the two guards that the desktop's undo has (`state.UndoGroupUse`, mygo/state/groups.go), which these are the
// same as: each project uses what it used before, with the option that it had, only while its file still asks for the version that the change
// set, as vfox wrote it there (the files of the projects are read anew first, as they change by hand, on another device and by a later change of
// the group, too), and
// the group holds the version that it held only while it still holds the one that the change gave it (`restoreVersion`). So the undo of an
// older change does not overwrite a later one. A project that used nothing has the tool taken out again. Five kinds of project are left as they
// are, and the message says which (`undoProjectsText`): one whose version before the change is not known, as the computer could not read it
// (putting back none would take away a version that may be there), one whose version before cannot be written back as it was, such as that of a
// .tool-versions that a use would not write back, one that was changed since, whose file asks for another version by
// now, or none, or cannot be read (`askedFor`), one that was removed from the list since, whose file a browser cannot read, as it names no folder
// that the computer does not list (`serveProjects` of mygo/pair), where the desktop reads the folder, and one that the computer refused to put
// back. The tasks that it queues are shown on the page of the tasks, as on the desktop, before that is said.
//
// The press is answered at once, as the reading of the projects takes a while for a group, and for an environment over a network, and the snack bar
// that offered the Undo is gone: "Undoing…" is there until the undo is done, and what it ends with takes its place, said after that is taken away,
// and nothing is left of it on any way out (a read that failed, no word to say). A switch of the environment leaves the undo to go on in the
// environment of the change, as the desktop does (`groupUsed` of mygo/ui/groups.go keeps the model of that environment): every request is about
// that environment, whatever the page shows by then, and what is read there is not shown on the page of another. "Undoing…" stays, and so is what
// it ends with said; the page of the tasks is not gone to where another environment is shown.
async function undoGroupUse(one: Pending, paths: string[], wrote: Record<string, string>): Promise<void> {
  const running = snack(t("undoRunning"), undefined, undefined, true, one.environment);
  let ending: Ending | null = null;
  try {
    // The computer takes the change back whole where it keeps it; a computer that does not keep it (no route, or the change forgotten)
    // is asked project by project, as before.
    const taken = one.id ? await takeBackOnComputer(one) : null;
    ending = taken ? taken.ending : await putBackGroupUse(one, paths, wrote);
  } finally {
    running();
  }
  if (ending) snack(ending.text, undefined, undefined, ending.stays, one.environment);
}

/** What the computer answered an undo of a change of a group with: the tasks that put the projects back, and the projects it left as they are. */
interface GroupUndo {
  tasks?: unknown[];
  left?: { path: string; reason: "unknown" | "unwritable" | "changed" | "refused"; message?: string }[];
}

/**
 * Takes the change back on the computer, in one request that the computer finishes even where the page is gone by then (`POST
 * /api/groups/use/undo`, which is what the desktop's undo does, `UndoGroupUse`), and says what it left as it is. It is null where the
 * computer does not answer that route, or has forgotten the change: the projects are then put back one by one, as before.
 */
async function takeBackOnComputer(one: Pending): Promise<{ ending: Ending | null } | null> {
  let reply: GroupUndo;
  try {
    reply = (await apiIn(one.environment, "/api/groups/use/undo", { method: "POST", body: JSON.stringify({ id: one.id }) })) as GroupUndo;
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) return null;
    return { ending: { text: messageOf(error), stays: false } };
  }
  // What was put back is on the page of the tasks, as on the desktop, and what was left as it is is said after it, as the undo one by one says it.
  if ((reply.tasks ?? []).length && state.environment === one.environment) navigate({ page: "tasks" });
  const left = reply.left ?? [];
  if (!left.length) return { ending: null };
  const read = await reloadProjectsOf(one.environment);
  const projects = read ? read.projects : [];
  const kinds = (reason: string) => left.filter((item) => item.reason === reason).map((item) => item.path);
  const refused: Refused[] = left.filter((item) => item.reason === "refused").map((item) => ({ path: item.path, message: item.message ?? "" }));
  const text = undoProjectsText(kinds("unknown"), kinds("unwritable"), kinds("changed"), [], refused, projects);
  return { ending: { text, stays: true } };
}

async function putBackGroupUse(one: Pending, paths: string[], wrote: Record<string, string>): Promise<Ending | null> {
  const read = await reloadProjectsOf(one.environment);
  // Where the page shows the environment of the change, what it shows counts beside what was read: it is what a later read said where one was
  // answered first. Where it shows another one, it has nothing of the projects to count.
  const shown = state.environment === one.environment ? state.projects : read;
  if (!read || !shown) return { text: t("undoUnchecked"), stays: false };
  const unknown: string[] = [];
  const unwritable: string[] = [];
  const changed: string[] = [];
  const removed: string[] = [];
  const putBack: string[] = [];
  for (const path of paths) {
    if (Object.prototype.hasOwnProperty.call(one.unwritable, path)) {
      unwritable.push(path);
      continue;
    }
    if (!Object.prototype.hasOwnProperty.call(one.before, path)) {
      unknown.push(path);
      continue;
    }
    const found = [read, shown].map((projects) => findProject(projects, path));
    if (found.includes(undefined)) {
      removed.push(path);
      continue;
    }
    // A project that is not known to ask for the version that the change set is left as it is, as one that asks for another or for none.
    (found.every((project) => askedFor(project, one.sdk) === wrote[path]) ? putBack : changed).push(path);
  }
  // How many tasks the computer took, and which it refused, with what it said (a red banner that goes by itself would be too little for a project that
  // is left as it was): a task that was refused is none that the page of the tasks could show, and the project is named in what is said at the end.
  let taken = 0;
  const refused: Refused[] = [];
  for (const path of putBack) {
    const before = one.before[path];
    const request: RunRequest = before ? useRequest(path, one.sdk, before, one.unlink[path] === true) : { operation: "unuse", sdk: one.sdk, scope: "project", path };
    const refusal = await queueTask(request, one.environment);
    if (refusal === null) taken++;
    else refused.push({ path, message: refusal });
  }
  // What was put back is on the page of the tasks, as the desktop shows it (`a.navigate(destTasks)` of mygo/ui/groups.go), and before what was
  // left as it is is said, so that this stays on that page. Where no task was queued, as where every project was left as it is, the page stays.
  if (taken && state.environment === one.environment) navigate({ page: "tasks" });
  await restoreVersion(one);
  // What was left as it is is said whatever else was put back, and the person has to see which, so that the message stays until it is
  // dismissed (the desktop keeps it, too, after the tasks that it queued).
  const left = undoProjectsText(unknown, unwritable, changed, removed, refused, read.projects);
  return left ? { text: left, stays: true } : null;
}

/** The names of the projects of these folders, which tells two projects of one name apart by where they are (`app · a`, `app · b`). */
const namesOf = (paths: string[], projects: Project[]): string[] => namesApart(paths.map((path) => ({ path, name: projectName(path, projects) })));

// Has the group hold the version that it held before the change, "" for none, where it holds the one that the change gave it: a later
// change of it is not undone with this one. The computer replaces all the versions of the group at once, so the others are sent as the
// group holds them now, read anew. Both requests are about the environment of the change, whatever the page shows by then.
//
// That is a known trade-off: the group is read and then written as two requests, where the desktop's undo changes it in one step under the
// lock of the groups, so that a change of another plugin of the group by another device between the two is written over. The window is the
// one round trip of the write, since the group was read just now, and the check that it still holds the version of the change narrows it:
// a change of this plugin, which is the one that matters to this undo, is not written over. A route that takes the one version and changes
// it under the lock would close it, and a window that small does not call for a route of its own.
async function restoreVersion(one: Pending): Promise<void> {
  if (one.remembered === one.version) return;
  let groups: Group[];
  try {
    groups = ((await apiIn(one.environment, "/api/groups")) as { groups?: Group[] }).groups ?? [];
  } catch (error) {
    showError(inEnvironment(one.environment, messageOf(error)));
    return;
  }
  const group = groups.find((entry) => entry.name === one.group);
  if (group && group.versions[one.sdk] === one.version) {
    say(await change("/api/groups/versions", "PUT", { name: one.group, versions: { ...group.versions, [one.sdk]: one.remembered } }, one.environment), one.environment);
  }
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
  <span class="grow"><b>${group.name}</b><span class="muted t-body">${countedText(groupProjects(group), group.projects.length)}${groupKept(group)}</span></span>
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

// The row says the folder under the name, which tells two members of one name apart to the eye. What reads the button of the row hears its
// name and not the row, so that the name of the button tells them apart too (`apart`); the tooltip says what the button does, as every row has it.
function memberRow(member: GroupMember, apart: string) {
  const problem = problemText(member);
  return html`<div class="item" data-living data-member=${member.path}>
    ${projectTile(member.name)}
    <span class="grow"><b>${member.name}</b>
      <span class="muted t-label pathline" title=${member.path}>${member.path}</span>
      ${problem ? html`<span class="bad t-body">${problem}</span>` : nothing}</span>
    <button type="button" class="iconbtn sm" data-leave=${member.path} aria-label=${named(t("projectGroupRemoveMember"), apart)} title=${t("projectGroupRemoveMember")}
      @click=${() => void leaveGroup(member.path)}>${icon("folder-off", "sm")}</button>
  </div>`;
}

// A version that a group keeps, which is used again for its projects. Not while the group is being changed: a second press queues the
// same tasks again, with an Undo of its own that restores nothing, as the first change has put the version there already. The press
// asks again whether the group is busy, as the button is disabled only once the page is drawn again.
function versionRow(group: Group, sdk: string) {
  return html`<div class="item" data-version-of=${sdk}>
    <span class="icon-tile">${icon("layers")}</span>
    <span class="grow"><b>${sdk}</b><span class="muted t-body">${group.versions[sdk] ?? ""}</span></span>
    <button type="button" class="iconbtn sm" data-again=${sdk} aria-label=${named(t("projectGroupUseAgain"), sdk)} title=${t("projectGroupUseAgain")} ?disabled=${!group.projects.length || changing(group.name)}
      @click=${() => {
        const environment = state.environment;
        if (!changing(group.name)) void useInGroup(group.name, sdk, group.versions[sdk]).then((refusal) => say(refusal, environment));
      }}>${icon("refresh", "sm")}</button>
  </div>`;
}

function groupView(sheet: Sheeted, close: () => void) {
  const group = groupsShown().find((one) => one.name === sheet.name);
  if (!group) return nothing;
  const free = (state.projects?.projects ?? []).filter((project) => !group.projects.some((member) => member.path === project.path));
  const add = (event: Event) => {
    const button = event.currentTarget as Element;
    // Two folders of one name (`~/a/app`, `~/b/app`) are told apart by where they are, which the label says and the key is.
    const names = namesApart(free);
    return openMenu(
      button,
      free.map((project, at) => {
        const other = groupOfProject(project.path);
        return {
          id: "member-add",
          key: project.path,
          icon: "folder-code",
          label: other ? tf("projectGroupAddFrom", { name: names[at], group: other }) : names[at],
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
  // A member that is leaving is no more among the others: it is named as it is known by.
  const names = namesApart(group.projects);
  const apart = new Map(group.projects.map((member, at) => [member.path, names[at]]));
  const members = foldingList(memberRows, group.projects, (member) => member.path, (member) => memberRow(member, apart.get(member.path) ?? member.name));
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
