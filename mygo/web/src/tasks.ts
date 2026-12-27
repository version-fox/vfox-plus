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

// The tasks of vfox: their rows with the output, the list of all of them, and
// what the page asks the application to do.

import { html, nothing } from "lit-html";
import "./tasks.css";
import { api, ApiError, apiIn, copyText, inEnvironment, messageOf, showError, snack, type RunRequest, type Task, type TaskOperation } from "./api";
import { countedText } from "./count-text";
import { loadTasks, taskReadsSoFar } from "./data";
import { dockSays } from "./dock";
import { taskPlace } from "./environment-text";
import { t, tf, tn } from "./i18n";
import { update } from "./render";
import { goBack, navigate } from "./router";
import { RowMemory } from "./row-memory";
import { foldingList, rowClock } from "./rows";
import { readOnlyIn, serverHas, state } from "./state";
import { isInstall, Linger, lookOfTask, taskMark, taskStages, taskWave } from "./task-parts";
import { failureText, statusLine, taskTitle } from "./task-text";
import { lessMotion } from "./transition";
import { icon, named, pageHeader, spinner, stateBlock } from "./ui";
import { INSTALLS, versionTask } from "./version-model";

export function isActive(task: Pick<Task, "status">): boolean {
  return task.status === "queued" || task.status === "running";
}

/** A change that queued tasks, which a page follows until they have ended, to say what it did. */
export interface Queued {
  /** The ids of the tasks that the change queued, in the order that the computer queued them. */
  tasks: number[];
  /** What the lists held of them, by id: the last that a list held of each, which is what a task was that a list has forgotten since. */
  seen: Map<number, Task>;
  /** How many reads of the list had been sent when the computer answered the change: a read numbered after it was asked for when the tasks existed. */
  after: number;
}

/** The change that the answer of the computer says queued these tasks: call it where the answer is handled, before the page asks for a list. */
export function queued(tasks: number[]): Queued {
  return { tasks, seen: new Map(), after: taskReadsSoFar() };
}

/**
 * The tasks of the change that have ended, once all of them have, in the order that they were queued, and null while the change waits: for
 * a task that runs or waits, for one that was cancelled and has not stopped (`hasEnded`), and for one that no list has told of yet.
 *
 * A list that was asked for before the computer answered the change can be handled after the answer, when the two cross; it holds none of
 * the tasks, which is not their end. A list that was asked for after the answer (its `read` is after `change.after`) holds every task that
 * is not gone: the computer keeps 50 that have ended, and "Clear finished" takes them all, so that a run that ends and drops its first tasks
 * between two lists, or is cleared first, has tasks that are in none, and a change that waited for them would wait for ever. Those are gone.
 * Of a task that a list held and has forgotten since, the last that it held is what it was, where it had ended by then; a task whose end no
 * list showed is left out of what is given, as nothing is known of how it ended.
 */
export function endedIn(change: Queued, list: Task[], read: number): Task[] | null {
  const held = new Map(list.map((task) => [task.id, task] as const));
  const mine: Task[] = [];
  let untold = 0;
  for (const id of change.tasks) {
    const task = held.get(id);
    if (task) {
      change.seen.set(id, task);
      mine.push(task);
      continue;
    }
    const last = change.seen.get(id);
    if (!last) untold++;
    else if (hasEnded(last)) mine.push(last);
  }
  // A task that a list told of runs until a list tells that it has ended; it does not go from the lists before it has.
  if (mine.some((task) => !hasEnded(task))) return null;
  return untold > 0 && read <= change.after ? null : mine;
}

/** Whether a task has ended: one that was cancelled while it ran has once vfox has too, which the computer says with finishedAt. */
export function hasEnded(task: Pick<Task, "status" | "finishedAt">): boolean {
  return !isActive(task) && (task.status !== "cancelled" || !!task.finishedAt);
}

/** Whether a task of the environment that is shown adds the plugin of this name, and waits or runs. */
export function addingPlugin(name: string): boolean {
  return state.tasks.some((task) => isActive(task) && (task.environment || "local") === state.environment && task.operation === "addPlugin" && task.sdk === name);
}

/** The output of a task whose row is open: the answer of the application, or why there is none. */
interface Output {
  task: Task | null;
  error: string;
  loading: boolean;
  again: boolean;
}

const outputs = new Map<number, Output>();

async function readOutput(id: number): Promise<void> {
  const output = outputs.get(id);
  if (!output) return;
  if (output.loading) {
    output.again = true;
    return;
  }
  output.loading = true;
  try {
    output.task = (await api("/api/tasks/" + id)) as Task;
    output.error = "";
  } catch (error) {
    output.error = messageOf(error);
  }
  output.loading = false;
  update();
  if (output.again) {
    output.again = false;
    await readOutput(id);
  }
}

/** Opens the output of a task, or closes it. */
export function toggleOutput(id: number): void {
  if (outputs.delete(id)) {
    update();
    return;
  }
  outputs.set(id, { task: null, error: "", loading: false, again: false });
  update();
  void readOutput(id);
}

/** Reads the output of the open rows again where the tasks changed, and forgets that of the tasks that are gone. */
export function refreshOutputs(tasks: Task[]): void {
  for (const [id, output] of outputs) {
    const task = tasks.find((other) => other.id === id);
    if (!task) outputs.delete(id);
    else if (isActive(task) || output.task?.status !== task.status) void readOutput(id);
  }
}

// A log follows its end, so that the lines that arrive show, until the person scrolls it up from there, and follows it again
// once they scroll it back (mygo/ui/tasks.go does the same). A log that the person left is marked, and is where they put it.
const STAYING = "stay";

/** Whether a log shows its end: what is left below what it shows is less than a line. */
export function atEnd(log: Pick<HTMLElement, "scrollTop" | "clientHeight" | "scrollHeight">): boolean {
  return log.scrollHeight - log.scrollTop - log.clientHeight < 4;
}

/** Notes where the person scrolled a log to: up from its end it stays, at its end it follows. */
export function logScrolled(event: Event): void {
  const log = event.currentTarget as HTMLElement;
  if (atEnd(log)) delete log.dataset[STAYING];
  else log.dataset[STAYING] = "";
}

/** Scrolls the logs that follow their end to it, once the page has drawn the lines that arrived. */
export function followLogs(): void {
  for (const log of document.querySelectorAll<HTMLElement>("pre.log")) {
    if (!(STAYING in log.dataset) && !atEnd(log)) log.scrollTop = log.scrollHeight;
  }
}

function outputView(task: Task, output: Output) {
  const detail = output.task;
  if (!detail) {
    return html`<div class="tasklog">${output.error ? html`<p class="bad">${output.error}</p>` : spinner(t("loading"), true)}</div>`;
  }
  const log = (detail.log ?? []).join("\n");
  return html`<div class="tasklog">
    ${detail.status === "failed" && failureText(detail) ? html`<p class="failure">${failureText(detail)}</p>` : nothing}
    <p class="muted"><code>${detail.commandLine}</code></p>
    ${detail.droppedLines ? html`<p class="muted">${tn("droppedOne", "droppedMany", detail.droppedLines)}</p>` : nothing}
    ${detail.hasFullLog
      ? html`<div class="row"><a class="btn text" download href=${"/api/tasks/" + task.id + "/log"}>${t("downloadLog")}</a></div>`
      : nothing}
    ${log ? html`<pre class="log" tabindex="0" @scroll=${logScrolled}>${log}</pre>` : nothing}
    <div class="row">
      <span class="grow"></span>
      <button type="button" class="iconbtn sm" aria-label=${t("copy")} title=${t("copy")} @click=${() => copyText(log)}>${icon("content-copy", "sm")}</button>
    </div>
  </div>`;
}

/**
 * The tasks, listed the newest first, as the lists show them (core.OrderTasks of the application): those that run, then
 * those that wait, in the order that they start in, then those that ended, the newest first.
 */
export function orderTasks(tasks: Task[]): Task[] {
  const running = tasks.filter((task) => task.status === "running");
  const waiting = tasks.filter((task) => task.status === "queued").reverse();
  return [...running, ...waiting, ...tasks.filter((task) => !isActive(task))];
}

/** The places in line of the tasks that wait, from 1, by their IDs, in each environment on its own; of ordered tasks. */
export function waitingPlaces(ordered: Task[]): Map<number, number> {
  const next = new Map<string, number>();
  const places = new Map<number, number>();
  for (const task of ordered) {
    if (task.status !== "queued") continue;
    const line = task.environment ?? "";
    next.set(line, (next.get(line) ?? 0) + 1);
    places.set(task.id, next.get(line)!);
  }
  return places;
}

/** How many tasks that wait a list of the tasks at work names. */
const WAITING_LISTED = 2;

/**
 * What the overview lists of the tasks that run and wait (core.AtWork of the application): all that run and the first few
 * that wait, and how many more wait. One more task is listed rather than counted.
 */
export function atWork(tasks: Task[]): { listed: Task[]; more: number } {
  const ordered = orderTasks(tasks).filter(isActive);
  const waiting = ordered.filter((task) => task.status === "queued").length;
  let shown = Math.min(waiting, WAITING_LISTED);
  if (waiting - shown === 1) shown = waiting;
  return { listed: ordered.slice(0, ordered.length - waiting + shown), more: waiting - shown };
}

// What a row of a task starts with: its place in line while it waits, and else its mark (task-parts.ts), which says in a face of its own whether the
// task waits, runs, succeeded, failed or was cancelled, and rings its check or shakes as the task ends (mygo/ui/tasks.go does the same).
function leading(task: Task, place: number | undefined) {
  if (task.status === "queued" && place) return html`<span class="tstatus place" aria-hidden="true">${place}</span>`;
  return taskMark(lookOfTask(task));
}

// What shows how far a task has come stays for a moment after the task ended, while its mark rings the check or shakes, and folds away after
// (pages.Linger of the desktop). The tasks that have had it show, so that it can fold away: those that only ever were done have no room made for it.
const afterglow = new Linger(
  { set: (run, ms) => globalThis.setTimeout(run, ms), clear: (timer) => globalThis.clearTimeout(timer as ReturnType<typeof setTimeout>) },
  () => update(),
  lessMotion,
);
const folded = new Set<number>();

/**
 * Forgets what is kept of the tasks that the computer does not list any more (cleared, or no longer held by it): the room that was made for
 * what they show, and the time that it is held for. Those that it lists keep theirs, so that a row that folded away does not make room again,
 * and so does a row that is leaving, which draws what it had until it has folded away: it is forgotten once it has gone, at the drawing that
 * follows. `shown` are the tasks that the list that is drawn has, which the computer may not have listed yet.
 */
function forgetGone(shown: Task[]): void {
  if (folded.size === 0) return;
  const listed = new Set([...state.tasks, ...shown].map((task) => task.id));
  for (const id of [...folded]) {
    if (listed.has(id) || [...taskRows.values()].some((rows) => rows.holds(String(id)))) continue;
    folded.delete(id);
    afterglow.forget(id);
  }
}

/** How many tasks have room made for what they show: the ones that have run, and the ones that wait. */
export const foldsKept = (): number => folded.size;

/** The stages of an installation and the wave of a task, which fold in under its status while it runs and a moment after. */
function progressRow(task: Task, title: string) {
  afterglow.follow(task.id, task.status === "running");
  const open = task.status === "running" || afterglow.holds(task.id);
  if (isActive(task) || open) folded.add(task.id);
  if (!folded.has(task.id)) return nothing;
  const look = lookOfTask(task);
  return html`<div class=${open ? "taskfold open" : "taskfold"}><div><div class="taskrun">${isInstall(task) ? taskStages(look) : nothing}${taskWave(look, title)}</div></div></div>`;
}

// What a row of a task ends with: the button that cancels one that waits or runs, or retries one that failed or was cancelled.
function rowAction(task: Task, title: string) {
  if (isActive(task)) {
    return html`<button type="button" class="iconbtn sm taskact" data-cancel=${task.id} aria-label=${named(t("cancel"), title)} title=${t("cancel")}
      @click=${() => cancelTask(task.id)}>${icon("close", "sm")}</button>`;
  }
  if (task.status !== "failed" && task.status !== "cancelled") return nothing;
  // A vfox that is only read takes no task again.
  if (readOnlyIn(task.environment || "local")) return nothing;
  return html`<button type="button" class="iconbtn sm taskact" data-retry=${task.id} aria-label=${named(t("retry"), title)} title=${t("retry")}
    @click=${() => retryTask(task.id)}>${icon("replay", "sm")}</button>`;
}

/** A task as a row of a list, with the button that cancels or retries it, and its output when the row is open. */
export function taskRow(task: Task, place?: number) {
  const output = outputs.get(task.id);
  const line = statusLine(task, taskPlace(state.environments, task.environment));
  const title = taskTitle(task);
  return html`<div class="taskline" data-touch data-shake>
      <button type="button" class="taskrow" data-open=${task.id} aria-expanded=${!!output} @click=${() => toggleOutput(task.id)}>
        ${leading(task, place)}
        <span class="grow">
          <b>${title}</b>
          <span class=${task.status === "failed" ? "t-body muted failure" : "t-body muted"}>${line}</span>
          ${progressRow(task, title)}
        </span>
        ${icon("keyboard-arrow-down", "sm muted turn")}
      </button>
      ${rowAction(task, title)}
    </div>
    ${output ? outputView(task, output) : nothing}`;
}

// The rows of each list of tasks as they were drawn last, by the name of the list: those that go fold away.
const taskRows = new Map<string, RowMemory<Task>>();

/**
 * The list of the tasks, or of some of them, those that wait with their places in line, and at its end how many more are
 * queued than it lists, which leads to all of them; none for 0.
 */
export function taskList(tasks: Task[], id?: string, more = 0) {
  const places = waitingPlaces(orderTasks(state.tasks));
  const rest = more
    ? html`<button type="button" class="taskrow" data-more-queued @click=${() => navigate({ page: "tasks" })}>
        <span class="tstatus queued">${icon("hourglass-empty")}</span><span class="grow"><b>${countedText(tf("tasksMoreQueued", { n: more }), more)}</b></span>${icon("chevron-right", "sm muted")}
      </button>`
    : nothing;
  const name = id ?? "taskList";
  let rows = taskRows.get(name);
  if (!rows) taskRows.set(name, (rows = new RowMemory(rowClock)));
  forgetGone(tasks);
  return html`<div class="list grouped tasklist" id=${name}>${foldingList(rows, tasks, (task) => String(task.id), (task) => taskRow(task, places.get(task.id)))}${rest}</div>`;
}

/** The list of all tasks, which a back button leaves to where it was opened from. */
export function tasksPage() {
  const finished = state.tasks.some(hasEnded);
  return html`${pageHeader({
    title: t("tasks"),
    back: () => goBack({ page: "overview" }),
    actions: html`<button type="button" class="btn text" id="clearBtn" ?disabled=${!finished} @click=${clearFinished}>
      ${icon("check-circle", "sm")}<span>${t("clear")}</span>
    </button>`,
  })}
  ${!state.tasksLoaded ? spinner() : state.tasks.length ? taskList(orderTasks(state.tasks)) : stateBlock({
          icon: "pending-actions",
          title: t("noTasks"),
          // What fills the list: a plugin, whose versions are installed.
          actions: readOnlyIn(state.environment) ? undefined : html`<button type="button" class="btn tonal" id="noTasksNext" @click=${() => navigate({ page: "registry" })}>${icon("add", "sm")}<span>${t("registryBrowse")}</span></button>`,
        })}`;
}

/** What Undo looks at of a task, or of one that is asked for. */
type Written = Pick<Task, "operation" | "sdk" | "version" | "alias" | "path" | "unlink">;

/** A task that the page asked for and that its list of tasks may not have yet. */
interface Asked {
  environment: string;
  task: Written;
  /** The number that the computer gave it, once it answered. */
  id?: number;
}

const asked = new Set<Asked>();

// What the computer names the task of a request, which for some is not what the request says.
function operationOf(request: RunRequest): TaskOperation {
  switch (request.operation) {
    case "add":
    case "addAndLink":
      return "addPlugin";
    case "remove":
      return "removePlugin";
    case "update":
      return request.sdk ? "updatePlugin" : "updateAllPlugins";
    case "install":
      return request.use ? "installUse" : "install";
    default:
      return request.operation as TaskOperation;
  }
}

// The task that a request asks for. Its path is that of a project only in the scope of one.
function writtenBy(request: RunRequest): Written {
  const text = (value: RunRequest[string] | undefined) => (typeof value === "string" ? value : "");
  return {
    operation: operationOf(request),
    sdk: text(request.sdk),
    version: text(request.as) || text(request.version),
    alias: text(request.alias) || undefined,
    path: request.scope === "project" ? text(request.path) : undefined,
    unlink: !!request.unlink,
  };
}

// Asks the computer for a task, calls `answered` with what it answers, and reads the tasks, which have it then: until
// they are read, it counts as asked for.
async function ask(request: RunRequest, answered: (task: Task | null) => void = () => {}, of?: string): Promise<void> {
  const one: Asked = { environment: of ?? state.environment, task: writtenBy(request) };
  asked.add(one);
  try {
    const send = { method: "POST", body: JSON.stringify(request) };
    const task = (await (of === undefined ? api("/api/tasks", send) : apiIn(of, "/api/tasks", send))) as Task | null;
    one.id = task?.id;
    answered(task);
    await loadTasks();
  } finally {
    asked.delete(one);
  }
}

/**
 * Queues a task, and answers what the application refused it with, in its words and the language of the page, or null where it
 * took it. A dialog that asked for the task says the refusal where the person typed what it refused. `environment` is the one that
 * the task is for where it is not the shown one.
 */
export async function queueTask(request: RunRequest, environment?: string): Promise<string | null> {
  try {
    await ask(request, undefined, environment);
  } catch (error) {
    return messageOf(error);
  }
  return null;
}

// The tasks that can be taken back, with what takes away the snack bar that offers it.
const undoable = new Map<number, () => void>();

/** The value an Undo writes back, from the computer that took it, or a legacy server without that read. */
export type UndoTaken = { kind: "known"; version: string; unlink: boolean } | { kind: "legacy" };

// The task can be answered before it reaches the front of the queue and reads what it takes away. Undo waits for that read,
// rather than using a blank value from the answer that only queued it.
async function takenForUndo(task: Task | null): Promise<UndoTaken | null> {
  if (!task) return { kind: "legacy" };
  try {
    const current = (await api(`/api/tasks/${task.id}?wait=taken`)) as Task;
    if (current.takenReady === undefined) return { kind: "legacy" };
    if (!current.takenReady || !current.takenKnown) return null;
    return { kind: "known", version: current.taken ?? "", unlink: !!current.takenUnlink };
  } catch (error) {
    // Older servers omit the task once it has been cleared. Keep their former
    // behavior, but never trust a stale page value when a new server has lost it.
    if (error instanceof ApiError && error.status === 404 && task.takenReady === undefined) return { kind: "legacy" };
    return null;
  }
}

/**
 * Says why an Undo leaves what `item` names as it is, of `environment`, that of the change, which is named where the page shows another one.
 * It stays until dismissed, as the desktop keeps it: what was not taken back would pass for what was.
 */
export function notUndone(environment: string, item: string, why: string): void {
  snack(tf("undoAbout", { name: item, reason: why }), undefined, undefined, true, environment);
}

/** Queues the task that an Undo writes with, in the environment of the change; where the computer refuses it, says so of `item`. */
export async function putBack(environment: string, item: string, request: RunRequest): Promise<void> {
  const refusal = await queueTask(request, environment === state.environment ? undefined : environment);
  if (refusal !== null) notUndone(environment, item, refusal);
}

/**
 * Queues a task that can be taken back: it is done without a question, and a snack bar says what it does, with Undo. Where the
 * task fails the offer goes with it, and where it succeeds it is not said done a second time. Undo gets the environment of the task,
 * where it goes on whatever the page shows by then, the number of the task, which tells what was asked for since, and the value that
 * the task actually took, which it writes back instead of what the page showed where the computer said one. `item` names what the
 * task takes away, for what is said where Undo leaves it.
 */
export async function runUndoable(request: RunRequest, said: string, item: string, undo: (environment: string, since: number | undefined, taken: UndoTaken) => void): Promise<boolean> {
  const environment = state.environment;
  try {
    await ask(request, (task) => {
      // It is offered wherever the person is by then: what takes it back goes on in the environment of the change.
      const dismiss = snack(said, t("actionUndo"), () => {
        // The computer answers this once the tasks before are done, and another environment may be shown by then: what takes the change back
        // goes on in that of the change, as the desktop does.
        void takenForUndo(task).then((taken) => {
          if (!taken) notUndone(environment, item, t("undoUnchecked"));
          else if (taken.kind === "known" && !taken.version) notUndone(environment, item, t("undoNothingToRestore"));
          else undo(environment, task?.id, taken);
        });
      }, false, environment);
      if (task?.id !== undefined) undoable.set(task.id, dismiss ?? (() => {}));
    });
  } catch (error) {
    showError(inEnvironment(environment, messageOf(error)));
    return false;
  }
  return true;
}

/**
 * Whether a task that was asked for after the task `since` concerns the same thing, in `environment`, the shown one unless the
 * caller goes on in another: it is not answered yet, or waits, runs or is done, and what takes the first back would write over
 * it. One that failed or was cancelled changed nothing.
 */
export function askedSince(since: number | undefined, concerns: (task: Written) => boolean, environment = state.environment): boolean {
  if (since === undefined) return false;
  const after = (id: number | undefined) => id === undefined || id > since;
  return (
    [...asked].some((one) => after(one.id) && one.environment === environment && concerns(one.task)) ||
    state.tasks.some(
      (task) => task.id > since && task.status !== "failed" && task.status !== "cancelled" && (task.environment || "local") === environment && concerns(task),
    )
  );
}

/**
 * Queues a task; whether the application took it. A refusal is said in a message, with the name of the environment that was asked
 * where another one is shown by then. The dock and the rows then show the task.
 */
export async function runTask(request: RunRequest): Promise<boolean> {
  const environment = state.environment;
  const refusal = await queueTask(request);
  if (refusal !== null) showError(inEnvironment(environment, refusal));
  return refusal === null;
}

/** A version that is missing: the plugin and the version as the file writes it. */
interface Missing {
  sdk: string;
  required: string;
}

// The versions that no task installs in the environment that is shown.
const notInstalling = (versions: Missing[]) => versions.filter((one) => !versionTask(state.tasks, state.environment, one.sdk, one.required, INSTALLS));

/** Whether each of these versions is being installed in the environment that is shown. */
export function installingAll(versions: Missing[]): boolean {
  return versions.length > 0 && notInstalling(versions).length === 0;
}

/**
 * Queues the installation of each of the versions that no task installs already, in the environment that was shown as it began.
 * It stops, and says so, when another environment is shown meanwhile (the rest would be asked of the wrong one), and at the first
 * that the application refuses, whose reason is said once.
 */
export async function installVersions(versions: Missing[]): Promise<void> {
  const environment = state.environment;
  for (const one of notInstalling(versions)) {
    if (state.environment !== environment) {
      showError(inEnvironment(environment, t("errPlaceChanged")));
      return;
    }
    if (!(await runTask({ operation: "install", sdk: one.sdk, version: one.required }))) return;
  }
}

// The environment of a task of the list, and the one that is shown for a task that the list does not hold yet.
function environmentOfTask(id: number): string {
  const task = state.tasks.find((one) => one.id === id);
  return task ? task.environment || "local" : state.environment;
}

// A refusal is said with the name of the environment of the task where another one is shown.
async function change(path: string, environment: string): Promise<void> {
  try {
    await api(path, { method: "POST" });
  } catch (error) {
    showError(inEnvironment(environment, messageOf(error)));
  }
  await loadTasks();
}

/** Cancels a task; `environment` is that of the task, for a caller that knows it before the list holds the task. */
export function cancelTask(id: number, environment = environmentOfTask(id)): Promise<void> {
  return change("/api/tasks/" + id + "/cancel", environment);
}

export function retryTask(id: number): Promise<void> {
  return change("/api/tasks/" + id + "/retry", environmentOfTask(id));
}

/**
 * Forgets the finished tasks, which a snack bar says, with Undo that gives them back where the computer can: an older vfox+ has
 * forgotten them for good.
 */
export async function clearFinished(): Promise<void> {
  const count = state.tasks.filter(hasEnded).length;
  // The number of the clearing, which its Undo names: none from an older vfox+, which numbers none.
  let clearing: number | undefined;
  try {
    clearing = ((await api("/api/tasks/finished", { method: "DELETE" })) as { clearing?: number } | null)?.clearing;
  } catch (error) {
    showError(messageOf(error));
    await loadTasks();
    return;
  }
  await loadTasks();
  // 0 says that nothing was cleared, as where another device cleared the tasks first: there is nothing to say, and Undo would
  // give back what that device cleared.
  if (!count || clearing === 0) return;
  const said = tn("tasksClearedOne", "tasksCleared", count);
  if (serverHas("restoreClearedTasks")) snack(said, t("actionUndo"), () => void restoreCleared(clearing));
  else snack(said);
}

// Puts back what the clearing of the number took, which nothing does where tasks were cleared again since, as from another
// device: the page says so.
async function restoreCleared(clearing: number | undefined): Promise<void> {
  try {
    const path = "/api/tasks/finished/restore" + (clearing ? "?clearing=" + clearing : "");
    const answer = (await api(path, { method: "POST" })) as { restored?: number } | null;
    if (answer?.restored === 0) snack(t("tasksNotRestored"));
  } catch (error) {
    showError(messageOf(error));
  }
  await loadTasks();
}

// What takes away the messages that say how tasks ended, which the list of the tasks says of each of them.
let results: (() => void)[] = [];

/** Takes away the messages that say how a task ended. */
export function dismissResults(): void {
  for (const dismiss of results) dismiss();
  results = [];
}

/**
 * Says in a snack bar how the tasks that went on ended, and answers those that did: a success, which goes by itself; a
 * failure, which stays, unless the dock of the page says it. Neither is said on the list of the tasks, which shows them all, and a
 * cancellation, which the person asked for, never.
 *
 * A task that the list has for the first time, after the first list, was queued since the list before: it may have run and
 * ended in between, as the task of a vfox that fails at once does, so that no list showed it active. It went on as well.
 */
export function watchTasks(tasks: Task[]): Task[] {
  const ended: Task[] = [];
  for (const task of tasks) {
    const previous = state.prevTasks[task.id] ?? (state.tasksLoaded ? "queued" : undefined);
    if (!previous || !isActive({ status: previous }) || isActive(task)) continue;
    ended.push(task);
    const offered = undoable.get(task.id);
    if (offered) {
      undoable.delete(task.id);
      // The snack bar that offers to take it back said what it does, and goes where it did not come to pass.
      if (task.status === "succeeded") continue;
      offered();
    }
    if (task.status === "cancelled" || state.route.page === "tasks") continue;
    const failed = task.status === "failed";
    if (failed && dockSays(tasks, task)) continue;
    // What every interface says of a task that ended: what it was, as done or failed, and for a failure what vfox said, on the next line.
    const title = taskTitle(task);
    const message = failed ? [tf("taskFailedTitle", { title }), failureText(task)].filter(Boolean).join("\n") : tf("taskSucceeded", { title });
    // Its environment is named on a computer with more than one. One that lists only its own names it where the page shows another all the
    // same: as the message comes, and, on a failure, which stays, also as the page goes to another later. A success is soon gone, and takes
    // the place of one that reads the same, which one that is renamed does not.
    const environment = task.environment || "local";
    const place = taskPlace(state.environments, environment);
    const said = place ? place + ": " + message : failed ? message : inEnvironment(environment, message);
    const dismiss = snack(said, t("view"), () => navigate({ page: "tasks" }), failed, failed && !place ? environment : undefined);
    if (dismiss) results.push(dismiss);
  }
  state.prevTasks = Object.fromEntries(tasks.map((task) => [task.id, task.status]));
  return ended;
}
