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

// What the pages ask the computer to do with the notices: mark them as read, or as new again (docs/en/dev/ui-spec.md#notices,
// "Marking"). Marking is never a question: it is done, shown at once, and undone with a button of the snack bar that says it.
//
// A mark is shown before the computer answers it: it is kept with the notices that the computer said last, and the page shows
// them with the marks applied (noticesOf). The answer of the computer, which has the last word, takes the place of what it said
// before, and the mark with it; a mark that failed is dropped, which puts the notices back, and the failure is said. The requests
// of an environment go one after the other, so that no answer is older than a mark that was asked before it, and an answer to a
// read that came meanwhile does not undo a mark: the marks that wait are applied to it too. A mark is made in the environment
// where the person pressed it, also where the page shows another one by the time that its turn comes.

import { api, apiIn, inEnvironment, messageOf, showError, snack, type Notices } from "./api";
import { askNotices } from "./data";
import { t } from "./i18n";
import { changing, marked, newIds, noticesOf } from "./notices-model";
import { update } from "./render";
import { state, type NoticeMark, type NoticeStore } from "./state";

/** What a request that marks notices says: the action, and the notices that it marks, or all of those that are new. */
interface MarkRequest {
  action: "read" | "unread";
  ids?: string[];
  all?: boolean;
}

// Takes away the snack bar of the last mark of each environment, which a newer one of that environment replaces: the last mark of an
// environment is the one that can be undone there.
const forgetSnacks = new Map<string, () => void>();

// What the page does as an undo is pressed, to give the focus back: the button that was pressed goes with the snack bar.
let undone: (ids: string[], read: boolean) => void = () => {};

/**
 * Has `run` called as an undo is pressed, once its mark is shown, with the notices that it changes and whether it marks them as read. Where the
 * page shows another environment, none of its notices are those: `run` gets none of them, as for notices that leave.
 */
export function onUndone(run: (ids: string[], read: boolean) => void): void {
  undone = run;
}

function say(environment: string, read: boolean, changed: string[]): void {
  forgetSnacks.get(environment)?.();
  forgetSnacks.delete(environment);
  // What no request changed, such as notices that another device marked first, has nothing to undo.
  if (!changed.length) return;
  // The Undo goes to the environment of the mark, whatever the page shows as it is pressed.
  const undo = () => {
    // The page of another environment may show notices of the same names, which are others: the focus goes to none of them.
    const here = environment === state.environment;
    void send({ action: read ? "unread" : "read", ids: [...changed] }, !read, changed, environment);
    if (here) undone(changed, !read);
    else undone([], true);
  };
  const dismiss = snack(marked(read, changed.length), t("actionUndo"), undo, false, environment);
  if (dismiss) forgetSnacks.set(environment, dismiss);
}

function drop(store: NoticeStore, mark: NoticeMark): void {
  const at = store.marks.indexOf(mark);
  if (at >= 0) store.marks.splice(at, 1);
}

// Marks the notices of `environment`: that which is shown as the person presses, or that of the mark that an Undo takes back. The request waits
// its turn behind those that were asked before it and is made there, whatever the page shows by then; one that fails is put back where the
// page still shows it, and said wherever the person is.
async function send(request: MarkRequest, read: boolean, ids: string[], environment = state.environment): Promise<void> {
  // What the page holds of the notices of that environment: nothing where it shows another one, whose notices are others.
  const store = environment === state.environment ? state.notices : null;
  const shown = store && noticesOf(store);
  // Those that the page shows as they are would be changed. The notices that are no longer as the page shows them are the
  // computer's to tell, which it does with its answer. What an Undo takes back is asked for where the page holds none of it.
  const targets = shown ? changing(shown, ids, read) : ids;
  if (!targets.length) return;
  const mark: NoticeMark = { ids: targets, read, at: new Date().toISOString() };
  if (store) {
    store.marks.push(mark);
    update();
  }
  let answer: Notices;
  try {
    const post = { method: "POST", body: JSON.stringify(request) };
    const ask = () => (environment === state.environment ? api("/api/notices", post) : apiIn(environment, "/api/notices", post)) as Promise<Notices>;
    answer = await askNotices(environment, ask, true);
  } catch (error) {
    if (store && store === state.notices) {
      drop(store, mark);
      update();
    }
    showError(inEnvironment(environment, messageOf(error)));
    return;
  }
  // The answer is what the computer has now, and it holds the mark: the two are swapped in one step, so that nothing flickers. A page that
  // shows another environment by now, or has read this one anew, has none of it to swap.
  if (store && store === state.notices) {
    drop(store, mark);
    store.confirmed = answer;
    store.error = "";
    store.old = false;
    update();
  }
  say(environment, read, answer.changed);
}

/** Marks notices as read, or as new again. The snack bar that says it has Undo, which marks exactly those that changed the other way. */
export function markNotices(ids: string[], read: boolean): Promise<void> {
  // Nothing is marked of what the computer has not said yet.
  return noticesOf(state.notices) ? send({ action: read ? "read" : "unread", ids: [...ids] }, read, ids) : Promise.resolve();
}

/** Marks every notice that is new as read, with one snack bar. */
export function markAllRead(): Promise<void> {
  const shown = noticesOf(state.notices);
  return shown ? send({ action: "read", all: true }, true, newIds(shown)) : Promise.resolve();
}
