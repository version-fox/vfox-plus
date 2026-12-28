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

// The end of the row of a tool of a project turns into the next one (docs/en/dev/design-system.md#the-tasks-and-the-dock): the progress of
// its task turns into the check that the tool is in effect, or into the button that offers what it needs, and an offer into the next offer,
// as the desktop's row does (mygo/ui/pages/tools.go: endMotion, whose numbers these are). For the end of a row is one thing that turns
// into another, and not one that goes and another that comes:
//
//   - what comes pops in from nothing on the fast spatial spring, which goes past its size a little and settles, as the marks of the
//     page pop (`popFrames`); a bar that begins as its task does is there at once, as it was, and so is the page that comes with its rows
//     drawn, since nothing was there to turn into them;
//   - what goes shrinks to nothing along a cubic that eases out, as long as that spring takes to settle and with none of its overshoot,
//     for a spring that goes past nothing would turn a bar inside out for a few frames (`goFrames`).
//
// Both moves are `transform` alone: a fade of what is as wide as a bar would be drawn into a layer as large as it for as long as it fades
// (docs/en/dev/memory.md#motion-and-memory). The room is not part of it. What goes is kept as a copy of it, which takes no room (it is out
// of the line, over where it was, and is the last of the row, so that what is live is the first match for what the row holds), takes no input
// and is not in the tree that assistive technology reads, and which the page removes where its shrinking ends; what comes has its room at
// once, and is drawn over it. The row is laid out as it is to be from the first frame, so that it does not wrap
// what comes under what goes, which would make it higher and lower again in a window that is too narrow for both.
//
// Nothing runs at rest: each move is a Web Animation whose keyframes are the spring or the curve itself, which the compositor draws with
// no script, and the only wait is the microtask after the drawing, in which the copy is put in its place. A person who asks for less
// motion sees the end change at once, with no copy and nothing played.

import { noChange, nothing } from "lit-html";
import { Directive, directive, PartType, type ElementPart, type PartInfo } from "lit-html/directive.js";
import { SPRINGS } from "./spring";
import { clamp01, eased, px, round, springFrames, timeOf, within } from "./spring-frames";
import { lessMotion } from "./transition";

/** The attribute of the menu of a tool, which stays where it is as the end changes: it is made again with what is made again, and is the same. */
const MENU = "data-tool-menu";

/** How long what goes takes to be gone, and what comes to settle, in milliseconds: the fast spatial spring takes to come to rest. */
export function endTime(): number {
  return timeOf(SPRINGS.fastSpatial);
}

/**
 * The scale that what goes has `seconds` after it set off: from 1 to 0 along `1 - EaseOut(t)` of the desktop, a cubic, over `endTime`,
 * and exactly 0 once that is over.
 */
export function goesAt(seconds: number): number {
  const left = 1 - clamp01((seconds * 1000) / endTime());
  return left * left * left;
}

/** The keyframes of what goes: its scale from 1 to 0 on a curve that eases out, with none of the overshoot of a spring. */
export function goFrames(): Keyframe[] {
  return springFrames(endTime(), (seconds) => ({ transform: `scale(${round(goesAt(seconds), 5)})` }));
}

/** The keyframes of what comes: its scale from 0 to 1 on the fast spatial spring, which goes past 1 a little before it settles at 1. */
export function popFrames(): Keyframe[] {
  const spring = SPRINGS.fastSpatial;
  return springFrames(endTime(), (seconds) => ({ transform: `scale(${round(eased(spring, seconds), 5)})` }));
}

/** What the end of a row that goes keeps of what it was: its copy, and how far its animations of the style sheet were. */
interface Leaving {
  copy: HTMLElement;
  /** How long each animation of the style sheet had run, by its name: the copy starts them over, and is given their time back. */
  times: Map<string, number>;
}

/** The elements of the row's end: all that it holds but the menu of the tool and the copies of what went that are still shrinking. */
function endsOf(trail: HTMLElement): HTMLElement[] {
  return (Array.from(trail.children) as HTMLElement[]).filter((child) => child.getAttribute(MENU) === null && !child.classList.contains("leaving"));
}

/**
 * The copy of an element of the end that is there now, kept before the template draws what takes its place: out of the line, over the
 * box that the element has in the row, which no input reaches and assistive technology does not see.
 */
function leavingCopy(end: HTMLElement, trail: HTMLElement): Leaving {
  const box = within(end, trail);
  const times = new Map<string, number>();
  // An indeterminate bar slides its fill by an animation of the style sheet, which the copy would play from its start (the fill would jump
  // back as the bar begins to shrink), so that what time it was at is kept to be given back.
  if (typeof end.getAnimations === "function") {
    for (const running of end.getAnimations({ subtree: true })) {
      const name = (running as CSSAnimation).animationName;
      if (name !== undefined && typeof running.currentTime === "number" && !times.has(name)) times.set(name, running.currentTime);
    }
  }
  const copy = end.cloneNode(true) as HTMLElement;
  copy.classList.add("leaving");
  copy.setAttribute("aria-hidden", "true");
  copy.inert = true;
  copy.style.position = "absolute";
  copy.style.left = px(box.left);
  copy.style.top = px(box.top);
  copy.style.width = px(box.width);
  copy.style.height = px(box.height);
  return { copy, times };
}

/** Gives the animations of the style sheet that the copy started over the time that the end had run them for. */
function resume(copy: HTMLElement, times: Map<string, number>): void {
  if (times.size === 0 || typeof copy.getAnimations !== "function") return;
  for (const running of copy.getAnimations({ subtree: true })) {
    const was = times.get((running as CSSAnimation).animationName);
    if (was !== undefined) running.currentTime = was;
  }
}

/** Puts what went in its place and plays it away, and plays what comes: the page has drawn the row by now. */
function turn(trail: HTMLElement, going: Leaving[], pops: boolean): void {
  // The page may have gone on to another before the microtask: what is not in the document is not drawn, and plays nothing.
  if (!trail.isConnected) return;
  for (const { copy, times } of going) {
    // The copy goes in after the rest of the end, as the copy of a tab does (tab-motion.ts): what it holds is the same as what is live (the
    // identifiers `data-install-tool`, `data-use-tool`, `data-cancel-tool`, ...), and a query for one finds the first of them, which has to be
    // the button that is live, with its listeners: a copy has none, as cloning copies none. That what comes is drawn over the copy, wherever the
    // copy is in the row, is for the style sheet (.toolend).
    trail.append(copy);
    resume(copy, times);
    const shrinking = copy.animate(goFrames(), { duration: endTime(), fill: "forwards" });
    const gone = () => copy.remove();
    shrinking.onfinish = gone;
    shrinking.oncancel = gone;
  }
  if (!pops) return;
  for (const end of endsOf(trail)) end.animate(popFrames(), { duration: endTime(), fill: "backwards" });
}

/** What the end of a row is now: which end it is, and whether what is drawn comes in with a pop (a bar does not, nor does nothing). */
export interface End {
  kind: string;
  pops: boolean;
}

class Ended extends Directive {
  /** What the end was drawn as the last time: none before the first drawing, which is no change, as the end of a row that comes is in its place. */
  private was: string | undefined;

  constructor(info: PartInfo) {
    super(info);
    if (info.type !== PartType.ELEMENT) throw new Error("ended belongs on an element");
  }

  render(_end: End): typeof nothing {
    return nothing;
  }

  override update(part: ElementPart, [{ kind, pops }]: [End]): typeof noChange {
    const trail = part.element as HTMLElement;
    const was = this.was;
    this.was = kind;
    if (was === undefined || was === kind) return noChange;
    if (lessMotion() || !trail.isConnected || typeof trail.animate !== "function" || typeof trail.cloneNode !== "function") return noChange;
    // The part of an element is set before the parts inside it, so that what the row holds now is the end that is about to go: it is copied
    // here, and the microtask puts the copy in once the template has drawn the end that takes its place.
    const going = endsOf(trail).map((end) => leavingCopy(end, trail));
    if (going.length === 0 && !pops) return noChange;
    queueMicrotask(() => turn(trail, going, pops));
    return noChange;
  }
}

/**
 * On the element that holds the end of the row of a tool: `kind` says which end the row shows now (the progress of a task, the check,
 * an offer, nothing), and `pops` whether what is drawn comes in with a pop, which a bar does not. When the kind changes from one that the
 * row showed, what was there shrinks away as what is there now pops in. The first drawing, and a drawing of the same kind, move nothing.
 * It takes one value, an object, so that what a test prints of a template reads no more than the template says.
 */
export const ended = directive(Ended);
