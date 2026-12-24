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

// A count that stands among words and rolls where it changes: the "12 versions" of a list and of the plugins that are installed, the
// "Versions (12)" of a tab, the "3 missing" of a project (the desktop rolls these with kit.Counter, mygo/ui/pages/dock.go and
// mygo/ui/projects_motion.go). The words are a message of the catalog, which says where its number stands and in which language it
// does ("{n} versions", "{n} 个版本", "缺 {n} 个版本", "Versions ({n})"), and the one for one has the number in it as a 1 and no {n}
// ("1 version"), so the text that is drawn is split round the number and not built from it: what is before it, the number, what is
// after it. The number is a counter of motion.ts, in the markup as the dock has it (dock.ts: the words whole in a text that is not
// seen, and its pieces, which assistive technology does not see).

import { html, nothing, type TemplateResult } from "lit-html";
import { counted } from "./dock-count";

/** A text that says a count, split round the number: the words before it, the number, and the words after it. */
export interface Counting {
  before: string;
  /** None where the text has no number to roll, which is then all words. */
  number?: number;
  after: string;
}

/**
 * Splits `text`, which says the count `n`, round that number: the first run of digits in it that is the number whole ("12" in "Versions
 * (12)", not in "Versions (112)", nor the "5" of "1.5 GB" or of "1,500", where a point or a comma stands between digits; the "1" of
 * "1 version", which the message has no {n} for). A text that does not have it, such as the words of an error, or a number that is
 * not a count, is all words (the same rule as pages.SplitAtNumber of the desktop).
 */
export function counting(text: string, n: number): Counting {
  if (!Number.isInteger(n) || n < 0) return { before: text, after: "" };
  const found = new RegExp(`(?<!\\d|\\d[.,])${n}(?!\\d|[.,]\\d)`).exec(text);
  if (!found) return { before: text, after: "" };
  return { before: text.slice(0, found.index), number: n, after: text.slice(found.index + found[0].length) };
}

/**
 * The text that says the count `n`, drawn with its number rolled: the words whole in a text that is not seen (what assistive technology
 * reads, and what a live region that holds it announces when it changes), and the words with the number in a counter that rolls from
 * the number that the element showed, which assistive technology does not see. The elements that hold it are kept by the page, as the
 * nodes of a template that is rendered again are, so that a number that changes rolls and one that is new is there at once.
 *
 *     <span id="count">${countedText(tn("oneVersion", "nVersions", n), n)}</span>
 */
export function countedText(text: string, n: number): TemplateResult {
  const { before, number, after } = counting(text, n);
  return html`<span class="countspoken">${text}</span><span aria-hidden="true">${before}${number === undefined ? nothing : html`<span class="countnum" ${counted(String(number))}></span>`}${after}</span>`;
}
