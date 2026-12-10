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
// read that came meanwhile does not undo a mark: the marks that wait are applied to it too.

import { api, messageOf, showError, snack, type Notices } from "./api";
import { askNotices, wasSuperseded } from "./data";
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

// Takes the snack bar of the last mark away, which a newer one replaces: the last mark is the one that can be undone.
let forgetSnack: () => void = () => {};

// What the page does as an undo is pressed, to give the focus back: the button that was pressed goes with the snack bar.
let undone: (ids: string[], read: boolean) => void = () => {};

/** Has `run` called as an undo is pressed, once its mark is shown, with the notices that it changes and whether it marks them as read. */
export function onUndone(run: (ids: string[], read: boolean) => void): void {
  undone = run;
}

function say(read: boolean, changed: string[]): void {
  forgetSnack();
  forgetSnack = () => {};
  // What no request changed, such as notices that another device marked first, has nothing to undo.
  if (!changed.length) return;
  const undo = () => {
    void markNotices(changed, !read);
    undone(changed, !read);
  };
  forgetSnack = snack(marked(read, changed.length), t("actionUndo"), undo, false, true) ?? forgetSnack;
}

function drop(store: NoticeStore, mark: NoticeMark): void {
  const at = store.marks.indexOf(mark);
  if (at >= 0) store.marks.splice(at, 1);
}

async function send(request: MarkRequest, read: boolean, ids: string[]): Promise<void> {
  const environment = state.environment;
  const store = state.notices;
  const shown = noticesOf(store);
  if (!shown) return;
  // Those that the page shows as they are would be changed. The notices that are no longer as the page shows them are the
  // computer's to tell, which it does with its answer.
  const targets = changing(shown, ids, read);
  if (!targets.length) return;
  const mark: NoticeMark = { ids: targets, read, at: new Date().toISOString() };
  store.marks.push(mark);
  update();
  let answer: Notices;
  try {
    answer = await askNotices(environment, () => api("/api/notices", { method: "POST", body: JSON.stringify(request) }) as Promise<Notices>);
  } catch (error) {
    // Another environment is shown by now: what was asked of this one is none of its page's.
    if (environment !== state.environment || store !== state.notices || wasSuperseded(error)) return;
    drop(store, mark);
    update();
    showError(messageOf(error));
    return;
  }
  if (environment !== state.environment || store !== state.notices) return;
  // The answer is what the computer has now, and it holds the mark: the two are swapped in one step, so that nothing flickers.
  drop(store, mark);
  store.confirmed = answer;
  store.error = "";
  store.old = false;
  update();
  say(read, answer.changed);
}

/** Marks notices as read, or as new again. The snack bar that says it has Undo, which marks exactly those that changed the other way. */
export function markNotices(ids: string[], read: boolean): Promise<void> {
  return send({ action: read ? "read" : "unread", ids: [...ids] }, read, ids);
}

/** Marks every notice that is new as read, with one snack bar. */
export function markAllRead(): Promise<void> {
  const shown = noticesOf(state.notices);
  return shown ? send({ action: "read", all: true }, true, newIds(shown)) : Promise.resolve();
}
