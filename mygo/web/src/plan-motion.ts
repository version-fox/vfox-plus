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

// The sheet of the plan moves as its step changes (docs/en/dev/design-system.md#motion), as the dialog of the desktop and of the phone
// do (mygo/ui/pages/dialog_steps.go, mygo/ui/plan_motion_test.go, mygo/phone/screens/plan_motion_test.go):
//
//   - its height goes from what the step before had to what the step has, on the default spring of space (`grow`): the sheet is a
//     box that the content of the step sets the height of, and its edge is where the spring takes it;
//   - its buttons cross-fade: the buttons of the step that goes stay where they were and fade out on the default spring of effects,
//     and those of the step that comes fade in at the same place (`crossfade`), where they would have changed at once.
//
// Nothing runs at rest: both are Web Animations (spring-frames.ts), and what watches the sheet is an observer of the page, which is
// called when the sheet changes and at no other time. A person who asks for less motion sees the sheet change at once.

import { SPRINGS } from "./spring";
import { clamp01, eased, px, round, springFrames, timeOf } from "./spring-frames";
import { lessMotion } from "./transition";

/**
 * Has the element grow from the height `from` to the height `to`, in pixels, on the default spring of space: the content is cut at its
 * edge while it does, so that it neither shows past the sheet nor makes it scroll. It plays nothing, and gives none, where the height
 * does not change and for a person who asks for less motion.
 */
export function grow(element: HTMLElement, from: number, to: number): Animation | undefined {
  if (lessMotion() || Math.abs(from - to) < 0.5 || typeof element.animate !== "function") return undefined;
  const spatial = SPRINGS.defaultSpatial;
  const duration = timeOf(spatial);
  const cut = element.style.overflow;
  element.style.overflow = "hidden";
  const growing = element.animate(
    springFrames(duration, (seconds) => ({ height: px(from + (to - from) * eased(spatial, seconds)) })),
    { duration },
  );
  const over = () => {
    element.style.overflow = cut;
  };
  growing.onfinish = over;
  growing.oncancel = over;
  return growing;
}

/**
 * Has the row of buttons of the step that went fade out where it was, and the buttons of the row of the step that came fade in:
 * a copy of the old row lies over the new one and loses its opacity on the default spring of effects, which does not overshoot, while
 * each button of the new row gains it. The copy takes no input and assistive technology does not see it. It plays nothing, and gives
 * none, for a person who asks for less motion.
 */
export function crossfade(old: HTMLElement, current: HTMLElement): Animation[] {
  if (lessMotion() || typeof current.animate !== "function" || typeof old.cloneNode !== "function") return [];
  const effects = SPRINGS.defaultEffects;
  const duration = timeOf(effects);
  const copy = old.cloneNode(true) as HTMLElement;
  copy.setAttribute("aria-hidden", "true");
  copy.inert = true;
  const style = copy.style;
  style.position = "absolute";
  style.left = "0";
  style.right = "0";
  style.top = "0";
  style.margin = "0";
  style.pointerEvents = "none";
  const own = Array.from(current.children) as HTMLElement[];
  const before = current.style.position;
  current.style.position = "relative";
  current.append(copy);
  const going = copy.animate(
    springFrames(duration, (seconds) => ({ opacity: round(1 - clamp01(eased(effects, seconds)), 4) })),
    { duration, fill: "both" },
  );
  const gone = () => {
    copy.remove();
    current.style.position = before;
  };
  going.onfinish = gone;
  going.oncancel = gone;
  const coming = own
    .filter((button) => typeof button.animate === "function")
    .map((button) => button.animate(springFrames(duration, (seconds) => ({ opacity: round(clamp01(eased(effects, seconds)), 4) })), { duration, fill: "backwards" }));
  return [going, ...coming];
}

/** The row of buttons of a step of the sheet: what the dialog of the style sheet calls its actions. */
const ACTIONS = ".actions";

/** The step that a node of the sheet is, if it is one (`.sheetstep` of the style sheet). */
const stepOf = (node: Node): HTMLElement | null => {
  const element = node as HTMLElement;
  return element.nodeType === 1 && typeof element.matches === "function" && element.matches(".sheetstep") ? element : null;
};

/** How long after a step changed the size that the dialog takes is the step's, in milliseconds: the layout of that frame comes before the next. */
export const STEP_FRAME = 100;

/** What a watch of the sheet needs of the page, which a test gives its own. */
export interface Watching {
  /** The time, in milliseconds. */
  now: () => number;
  /** Calls `changed` with the nodes that a change of the sheet removed and added, and returns what stops it. */
  steps: (body: HTMLElement, changed: (removed: Node[], added: Node[]) => void) => () => void;
  /** Calls `resized` with the height of the dialog each time it changes, and returns what stops it. */
  heights: (dialog: HTMLElement, resized: (height: number) => void) => () => void;
}

/** What watches in a browser: the observers of the page. */
export const browserWatching: Watching = {
  now: () => performance.now(),
  steps(body, changed) {
    if (typeof MutationObserver !== "function") return () => {};
    const watching = new MutationObserver((records) => {
      const removed: Node[] = [];
      const added: Node[] = [];
      for (const record of records) {
        removed.push(...Array.from(record.removedNodes));
        added.push(...Array.from(record.addedNodes));
      }
      changed(removed, added);
    });
    watching.observe(body, { childList: true });
    return () => watching.disconnect();
  },
  heights(dialog, resized) {
    if (typeof ResizeObserver !== "function") return () => {};
    const watching = new ResizeObserver((entries) => {
      for (const entry of entries) resized(entry.borderBoxSize?.[0]?.blockSize ?? entry.target.getBoundingClientRect().height);
    });
    watching.observe(dialog);
    return () => watching.disconnect();
  },
};

/**
 * Watches the sheet of the page, whose steps are drawn in `body` (`#sheetBody`) inside `dialog`: as a step takes the place of another,
 * the buttons of the two cross-fade, and the height of the dialog goes to that of the new step on its spring. The step that the sheet
 * opens with is no change. Returns what stops the watch, which the sheet's end calls.
 */
export function watchSheet(dialog: HTMLElement, body: HTMLElement, watching: Watching = browserWatching): () => void {
  let height = dialog.getBoundingClientRect().height;
  // When a step took the place of another: a size that the dialog takes in the frame of that change is the step's. A size that changes
  // for any other reason (the field that wraps its text, the window that is resized) follows the content at once.
  let changedAt = -Infinity;
  const stopSteps = watching.steps(body, (removed, added) => {
    const old = removed.map(stepOf).find((one) => one !== null);
    const now = added.map(stepOf).find((one) => one !== null);
    if (!old || !now) return;
    changedAt = watching.now();
    const before = old.querySelector<HTMLElement>(ACTIONS);
    const after = now.querySelector<HTMLElement>(ACTIONS);
    if (before && after) crossfade(before, after);
  });
  const stopHeights = watching.heights(dialog, (next) => {
    const from = height;
    height = next;
    if (watching.now() - changedAt > STEP_FRAME) return;
    changedAt = -Infinity;
    grow(dialog, from, next);
  });
  return () => {
    stopSteps();
    stopHeights();
  };
}
