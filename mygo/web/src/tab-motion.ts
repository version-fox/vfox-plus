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

// The rows of a tab that goes leave together with the rows of the tab that comes (docs/en/dev/design-system.md#the-plugins-in-motion): the
// rows of the tab that the person chose come in from the side that the tab is on, the first eight, STAGGER_STEP apart (toolchain-motion.ts:
// `slideIn`), and the rows of the tab that was shown leave to the other side at the same turns (`slideOut`), each as the row that takes its
// place sets off, so that the tab is handed over row by row. The page draws the tab that comes at once, as it always did, so that what leaves
// is a copy of the tab that was there:
//
//   - it is over the box that the tab had, out of the line, so that the new tab has its room from the first frame;
//   - it shows only the rows that leave, the first eight that were on the screen: the rest of the tab (its search, its heads, the rows below
//     the eighth) is gone as it was before, and is not copied, so that a list of two hundred versions is not made again to be seen for
//     half a second;
//   - it takes no input and is not in the tree that assistive technology reads (`inert`, `aria-hidden`), and the page takes it away once
//     the last of its rows has left, so that nothing of the old tab is in the page after the change.
//
// Nothing runs at rest: each row is a Web Animation whose keyframes are the springs themselves, and the only wait is the microtask after
// the drawing, in which the copy is put in its place. A person who asks for less motion sees the tab change at once, with no copy and
// nothing played, and a tab that is shown by the page (a plugin that is opened on its options) is no change of tab: it moves nothing.

import { noChange, nothing } from "lit-html";
import { Directive, directive, PartType, type ElementPart, type PartInfo } from "lit-html/directive.js";
import { UNITS, unitsOf } from "./page-motion";
import { px, within } from "./spring-frames";
import { slideOut } from "./toolchain-motion";
import { lessMotion } from "./transition";

/** What a tab that is shown is: which tab, and which side of the tab that was shown it is on (1 for the end, -1 for the start, 0 for none). */
export interface Swap {
  tab: string;
  side: number;
}

/** What a tab that goes keeps of what it was: its copy, and the rows of the copy that leave. */
interface Leaving {
  copy: HTMLElement;
  rows: HTMLElement[];
}

/** The pane of the tab that is shown: the first element of the body that is no copy of a tab that went. */
function paneOf(body: HTMLElement): HTMLElement | null {
  return (Array.from(body.children) as HTMLElement[]).find((child) => !child.classList.contains("leaving")) ?? null;
}

/**
 * The copy of the pane of the tab that goes, kept before the page draws the tab that comes: over the box that the pane has in the body, with
 * the rows that leave (the first STAGGER_MAX that are on the screen, as those that come are) drawn and the rest of it hidden, and none of what
 * lies below the last of them, which would be made and laid out for nothing. None where there is no row that leaves.
 */
function leavingCopy(body: HTMLElement, pane: HTMLElement): Leaving | null {
  const all = Array.from(pane.querySelectorAll<HTMLElement>(UNITS));
  const taking = unitsOf(pane).map((unit) => all.indexOf(unit));
  if (taking.length === 0) return null;
  const box = within(pane, body);
  const copy = pane.cloneNode(true) as HTMLElement;
  const same = Array.from(copy.querySelectorAll<HTMLElement>(UNITS));
  // A unit after the last that leaves is not an ancestor of one that does (an ancestor comes before what it holds), so that it goes alone.
  const last = Math.max(...taking);
  same.forEach((unit, index) => {
    if (index > last) unit.remove();
  });
  const rows = taking.map((index) => same[index]);
  copy.classList.add("leaving");
  copy.setAttribute("aria-hidden", "true");
  copy.inert = true;
  copy.style.position = "absolute";
  copy.style.margin = "0";
  copy.style.left = px(box.left);
  copy.style.top = px(box.top);
  copy.style.width = px(box.width);
  copy.style.height = px(box.height);
  // What stays of the tab is not seen, and the rows that leave are: a descendant that is visible shows where its parent is hidden.
  copy.style.visibility = "hidden";
  for (const row of rows) row.style.visibility = "visible";
  return { copy, rows };
}

/** Puts the copy in its place, after the pane that the page has drawn (so that the identifiers stay the pane's), and has its rows leave. */
function leave(body: HTMLElement, going: Leaving, side: number): void {
  // The page may have gone on to another before the microtask: what is not in the document is not drawn, and plays nothing.
  if (!body.isConnected) return;
  body.append(going.copy);
  const playing = slideOut(going.rows, side);
  if (playing.length === 0) {
    going.copy.remove();
    return;
  }
  let left = playing.length;
  const done = () => {
    if (--left === 0) going.copy.remove();
  };
  for (const animation of playing) {
    animation.onfinish = done;
    animation.oncancel = done;
  }
}

class Swapped extends Directive {
  /** The tab that was drawn the last time: none before the first drawing, which is no change, as the tab of a page that comes is in its place. */
  private was: string | undefined;

  constructor(info: PartInfo) {
    super(info);
    if (info.type !== PartType.ELEMENT) throw new Error("swapped belongs on an element");
  }

  render(_swap: Swap): typeof nothing {
    return nothing;
  }

  override update(part: ElementPart, [{ tab, side }]: [Swap]): typeof noChange {
    const body = part.element as HTMLElement;
    const was = this.was;
    this.was = tab;
    // A tab that the page shows, with no choice of the person's, is no change of tab (side 0): its rows come with the page, if they come.
    if (was === undefined || was === tab || side === 0) return noChange;
    if (lessMotion() || !body.isConnected || typeof body.append !== "function") return noChange;
    // The part of an element is set before the parts inside it, so that the pane that the body holds now is the tab that goes: it is copied
    // here, and the microtask puts the copy in once the page has drawn the tab that comes.
    const pane = paneOf(body);
    const going = pane ? leavingCopy(body, pane) : null;
    if (going) queueMicrotask(() => leave(body, going, side));
    return noChange;
  }
}

/**
 * On the element that holds the pane of a tab: `tab` says which tab is shown now, and `side` which side of the tab that was shown it is on
 * (1 for the end, -1 for the start) where the person chose it, and 0 where the page shows it. When the tab changes by the person's choice,
 * the rows of the tab that was there leave as the rows of the tab that is there now come in. The first drawing, a drawing of the same tab
 * and a tab that the page shows move nothing. It takes one value, an object, so that what a test prints of a template reads no more than
 * the template says.
 */
export const swapped = directive(Swapped);
