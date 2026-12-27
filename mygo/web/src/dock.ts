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

// The task dock: a card at the bottom of the pages that says what runs wherever
// the person is, and opens the list of the tasks. It collapses away when there is
// nothing to say. It is one card for a task that goes on, one that failed and one that has just succeeded (mygo/ui/pages/dock.go
// does the same), so that its mark, its stages and its wave follow the task and animate as it changes from one state to the next:
// the mark rings its check where the task succeeds, and shakes where it fails. The last task that ends well is not said away at once:
// the dock stays on it for the afterglow, and then folds away.

import { html, nothing, render } from "lit-html";
import { repeat } from "lit-html/directives/repeat.js";
import type { Task } from "./api";
import { counted } from "./dock-count";
import { dockModel, dockPage, SeenFailures, type DockModel, type Memory } from "./dock-model";
import { taskPlace } from "./environment-text";
import { formatCount, t, tf, type Key } from "./i18n";
import { update } from "./render";
import { navigate } from "./router";
import { state } from "./state";
import { AFTERGLOW } from "./task-motion";
import { isInstall, lookOfTask, taskMark, taskStages, taskWave } from "./task-parts";
import { failureText, progressText, taskTitle } from "./task-text";
import { cancelTask } from "./tasks";
import { icon } from "./ui";

function memory(): Memory | null {
  try {
    return localStorage;
  } catch {
    return null; /* private mode */
  }
}

let seen: SeenFailures | null = null;

/** The failures that the person has seen. */
export function seenFailures(): SeenFailures {
  seen ??= new SeenFailures(memory());
  return seen;
}

function dismiss(): void {
  seenFailures().see(state.tasks);
  update();
}

/** What the dock says: a task that goes on, one that failed, or one that has just succeeded, which the dock stays on for a moment. */
export interface Said extends Omit<DockModel, "kind"> {
  kind: DockModel["kind"] | "done";
}

/** What separates what the line under the title says. */
const SEPARATOR = " · ";
/** Stands for the number of a count while its words are split round it. */
const NUMBER = "\u0000";

/** A piece of the line under the title: words, with a number among them that rolls where it has one. */
export interface Piece {
  /** What the piece is, which keeps its number where it is as the others come and go. */
  key: "doing" | "running" | "queued";
  before: string;
  number?: number;
  after: string;
}

/**
 * The words of a count, split round its number, so that a language that puts the number inside the sentence reads right ("another {n} are
 * running" is "another ", the number, and " are running"). The words of a language that has no place for the number are all text.
 */
function countPiece(key: Piece["key"] & ("running" | "queued"), words: Key, n: number): Piece {
  const [before, after, ...rest] = tf(words, { n: NUMBER }).split(NUMBER);
  if (after === undefined || rest.length) return { key, before: tf(words, { n }), after: "" };
  return { key, before, number: n, after };
}

/**
 * What the line under the title of a task that goes on says: how it stands, how many others run, and how many wait. A count of none is not
 * there, and the separator is the end of the piece before it, not a text of its own, so that a piece comes and goes whole.
 */
export function dockLine(model: Pick<Said, "task" | "running" | "queued">): Piece[] {
  const pieces: Piece[] = [{ key: "doing", before: progressText(model.task), after: "" }];
  if (model.running) pieces.push(countPiece("running", "nRunning", model.running));
  if (model.queued) pieces.push(countPiece("queued", "nQueued", model.queued));
  for (const piece of pieces.slice(0, -1)) piece.after += SEPARATOR;
  return pieces;
}

/** What a piece says of its number: the count as every other count of the page is written, with the separators of its groups of digits where it is a thousand and more. */
const numberOf = (piece: Piece): string => (piece.number === undefined ? "" : formatCount(piece.number));

/** The line whole, as assistive technology reads it. */
export const lineOf = (pieces: Piece[]): string => pieces.map((piece) => piece.before + numberOf(piece) + piece.after).join("");

// A piece of the line: its words, and its number in a counter that rolls from the number that was there (the counter of motion.ts keeps one for the element that
// the page keeps, so that the number that stays rolls and the one that is new is there at once).
const said = (piece: Piece) =>
  html`${piece.before}${piece.number === undefined ? nothing : html`<span class="dockcount" ${counted(numberOf(piece))}></span>`}${piece.after}`;

/** The line under the title of a task that goes on: whole for assistive technology, in a text that is not seen, and its pieces, which it does not see. */
const line = (pieces: Piece[]) =>
  html`<span class="dockspoken">${lineOf(pieces)}</span><span aria-hidden="true">${repeat(pieces, (piece) => piece.key, said)}</span>`;

function view(model: Said) {
  const { task } = model;
  const failed = model.kind === "failed";
  const done = model.kind === "done";
  const title = failed
    ? tf("taskFailedTitle", { title: taskTitle(task) })
    : [taskTitle(task), taskPlace(state.environments, task.environment)].filter(Boolean).join(" · ");
  const pieces = failed || done ? [] : dockLine(model);
  const detail = failed ? failureText(task) || "" : done ? t("statusDone") : lineOf(pieces);
  const open = () => navigate({ page: "tasks" });
  const look = lookOfTask(task);
  // How far it has come shows while the task runs and as it ends well.
  const progress = task.status === "running" || task.status === "succeeded";
  return html`<div class=${"dock " + model.kind} role="region" aria-label=${t("tasks")} data-touch>
    <button type="button" class="dockopen" aria-label=${detail ? title + ", " + detail : title} @click=${open}></button>
    <span class="docklead">${taskMark(look)}</span>
    <span class="docktext">
      <b class="docktitle" aria-live="polite">${title}</b>
      ${detail ? html`<span class="dockdetail">${pieces.length ? line(pieces) : detail}</span>` : nothing}
    </span>
    <span class="dockactions">
      ${failed || done
        ? nothing
        : html`<button type="button" class="iconbtn sm dockcancel" aria-label=${t("cancel")} title=${t("cancel")} @click=${() => cancelTask(task.id)}>${icon("close", "sm")}</button>`}
      <button type="button" class="btn text dockview" @click=${open}>${t("view")}</button>
      ${failed
        ? html`<button type="button" class="iconbtn sm dockdismiss" aria-label=${t("dismiss")} title=${t("dismiss")} @click=${dismiss}>${icon("close", "sm")}</button>`
        : nothing}
    </span>
    <div class=${progress ? "taskfold open" : "taskfold"}><div><div class="taskrun">${isInstall(task) ? taskStages(look) : nothing}${taskWave(look, taskTitle(task))}</div></div></div>
  </div>`;
}

/** Whether the dock of the page says that the task failed, among `tasks`: a snack bar would only say it again. */
export function dockSays(tasks: Task[], task: Task): boolean {
  if (!dockPage(state.route.page)) return false;
  const model = dockModel(tasks, seenFailures().has);
  return model?.kind === "failed" && model.task.id === task.id;
}

// What the dock showed last, which it keeps while it collapses.
let last: Said | null = null;
// The task that the dock said goes on the last time that it was drawn, and the one that has just succeeded, which it stays on for the afterglow.
let going: number | null = null;
let glowing: number | null = null;
let timer: ReturnType<typeof setTimeout> | undefined;

function stopGlow(): void {
  if (timer !== undefined) clearTimeout(timer);
  timer = undefined;
  glowing = null;
}

/**
 * What the dock says: what `live` is, or where there is nothing to say and the last task that it said goes on has just succeeded, that task, for the
 * afterglow (Afterglow of the desktop's mygo/ui/pages/dock.go). A task that was cancelled leaves the dock at once, and so does one that succeeds
 * while another waits or runs, which the dock goes on to; a failure stays until it is dismissed.
 */
function says(live: DockModel | null, here: boolean): Said | null {
  if (live) {
    stopGlow();
    going = live.kind === "active" ? live.task.id : null;
    return live;
  }
  const was = going;
  going = null;
  if (!here) stopGlow();
  else if (was !== null && glowing === null && state.tasks.find((task) => task.id === was)?.status === "succeeded") {
    glowing = was;
    timer = setTimeout(() => {
      timer = undefined;
      glowing = null;
      update();
    }, AFTERGLOW);
  }
  const task = glowing === null ? undefined : state.tasks.find((one) => one.id === glowing);
  if (glowing !== null && !task) stopGlow();
  return task ? { kind: "done", task, running: 0, queued: 0 } : null;
}

export function renderDock(): void {
  const dock = document.getElementById("dock");
  const content = document.getElementById("dockContent");
  if (!dock || !content) return;
  const here = dockPage(state.route.page);
  const model = says(here ? dockModel(state.tasks, seenFailures().has) : null, here);
  if (model) last = model;
  dock.classList.toggle("open", !!model);
  dock.inert = !model;
  render(last ? view(model ?? last) : nothing, content);
}

/** Forgets what the dock said and the time that it stays on a task, as a page that is left does: for the tests. */
export function forgetDock(): void {
  stopGlow();
  last = null;
  going = null;
}
