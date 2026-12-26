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
//
// The number is the whole of what the text writes for it, with the separators of its groups of three digits where it is a thousand and more
// (`1,234 versions`, `版本（1,234）`: i18n.ts writes them, as the desktop and the phone do): it rolls place by place from the right, as one
// without them does, the separators standing where they are while the digits around them change, and a separator that comes with a new
// thousand comes with its digit, as one that goes goes with it (motion.ts, as kit.Counter does).

import { html, nothing, type TemplateResult } from "lit-html";
import { counted } from "./dock-count";

/** A text that says a count, split round the number: the words before it, the number, and the words after it. */
export interface Counting {
  before: string;
  /** The number as the text writes it, with the separators of its groups of digits ("1,234"); none where the text has no number to roll, which is then all words. */
  number?: string;
  after: string;
}

const isDigit = (char: string | undefined): boolean => char !== undefined && char >= "0" && char <= "9";

/** A character that a language puts between the groups of three digits of a number: a comma or a point, or a space that does not break (U+202F, U+00A0). */
const separatesGroups = (char: string | undefined): boolean => char === "," || char === "." || char === "\u202f" || char === "\u00a0";

/**
 * Where the number that starts at `from`, at a digit, ends: after its digits, and after each separator that a digit comes after and another
 * follows, so that `1.5`, `1,234.5` and `1.2.3` are each one number, and a sentence that ends in `5.` or goes on `5, 6` is not.
 */
function numberEnd(text: string, from: number): number {
  let end = from;
  for (;;) {
    while (isDigit(text[end])) end++;
    if (!separatesGroups(text[end]) || !isDigit(text[end + 1])) return end;
    end++;
  }
}

/**
 * Whether `run`, which is digits and the separators between them, is how a text writes the number whose digits are `digits`: its digits are
 * those, and where it has separators they are one character, which cuts the digits into groups of three from the right, the first of which
 * may be shorter.
 */
function writes(run: string, digits: string): boolean {
  let at = 0;
  let groups = 0;
  let size = 0;
  let separator = "";
  for (const char of run) {
    if (isDigit(char)) {
      if (digits[at] !== char) return false;
      at++;
      size++;
      continue;
    }
    // A separator ends a group: the first has one to three digits, and the others three.
    if (size === 0 || size > 3 || (groups > 0 && size !== 3) || (separator !== "" && char !== separator)) return false;
    separator = char;
    groups++;
    size = 0;
  }
  return at === digits.length && (groups === 0 || size === 3);
}

/**
 * Splits `text`, which says the count `n`, round that number as the text writes it: the run of digits in it that is the number whole, where
 * the text has exactly one ("12" in "Versions (12)", not in "Versions (112)", nor the "5" of "1.5 GB" or of "1,500", where a point or a comma
 * stands between digits; the "1,234" of "1,234 versions", whose separators are part of the number, and not the "234" in it; the "1" of
 * "1 version", which the message has no {n} for). A text that does not have it, such as the words of an error, or a number that is not a
 * count, is all words. So is one that writes it in more than one number, as `jdk21 (21)` does for 21: nothing in the words tells the count from
 * the digits of a name, so that there is none to roll, until the count is one that the text writes once, as `jdk21 (22)` does (the same rule as
 * kit.SplitNumber of the desktop, mygo/ui/kit/counted.go).
 */
export function counting(text: string, n: number): Counting {
  if (!Number.isSafeInteger(n) || n < 0) return { before: text, after: "" };
  const digits = String(n);
  let start = -1;
  let stop = -1;
  for (let from = 0; from < text.length; ) {
    if (!isDigit(text[from])) {
      from++;
      continue;
    }
    const end = numberEnd(text, from);
    if (writes(text.slice(from, end), digits)) {
      // A second number that writes the count leaves none, whatever comes after.
      if (start >= 0) return { before: text, after: "" };
      start = from;
      stop = end;
    }
    from = end;
  }
  if (start < 0) return { before: text, after: "" };
  return { before: text.slice(0, start), number: text.slice(start, stop), after: text.slice(stop) };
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
  return html`<span class="countspoken">${text}</span><span aria-hidden="true">${before}${number === undefined ? nothing : html`<span class="countnum" ${counted(number)}></span>`}${after}</span>`;
}
