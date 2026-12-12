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

// The rows of the lists that fold their height away as they leave and grow it as they arrive (row-memory.ts keeps which are
// which, and .nrow of the style sheet moves them): the notices, the versions of a plugin, the projects and their tools, and
// the tasks.

import { html, nothing } from "lit-html";
import { repeat } from "lit-html/directives/repeat.js";
import { update } from "./render";
import { RowMemory, type Clock, type Drawn } from "./row-memory";
import { lessMotion, springTime } from "./transition";

/** What the lists of rows need of the page: motion that follows the person's choice, and the time that the style sheet gives a fold. */
export const rowClock: Clock = {
  still: () => lessMotion(),
  fold: () => springTime("default-spatial"),
  // The timer of the page, and that of what runs it where it is no browser's.
  after: (run, milliseconds) => void (globalThis.window ?? globalThis).setTimeout(run, milliseconds),
  changed: update,
};

/**
 * A row of a list that folds its height away as it leaves and grows it as it arrives (.nrow of the style sheet): the rows below
 * follow. What leaves is kept for the time of its fold, and cannot be pressed meanwhile.
 */
export function folding(drawn: Pick<Drawn<unknown>, "leaving" | "arriving">, content: unknown, extra = "") {
  const classes = "nrow" + (extra ? " " + extra : "") + (drawn.leaving ? " leaving" : "") + (drawn.arriving ? " arriving" : "");
  return html`<div class=${classes} ?inert=${drawn.leaving} aria-hidden=${drawn.leaving ? "true" : nothing}><div class="nclip">${content}</div></div>`;
}

/** The rows of a list that fold, drawn from the items that it holds, each by its key. */
export function foldingList<T>(memory: RowMemory<T>, items: T[], key: (item: T) => string, row: (item: T) => unknown) {
  const drawn = memory.draw(items.map((item) => ({ key: key(item), value: item })));
  return repeat(
    drawn,
    (one) => one.key,
    (one) => folding(one, row(one.value)),
  );
}
