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

// The transitions of the pages (docs/en/dev/design-system.md#transitions), drawn
// with the View Transitions API: the style sheet says how each moves, on the
// springs. A browser without the API gets a plain animation of the new page, and
// a person who asks for less motion gets none.

import { motionChoice } from "./theme";

/**
 * How a change of page moves: between destinations they fade through; from a
 * list to its details and back they share the horizontal axis, and the item that
 * was opened grows into the details; in the details pane beside a list, the
 * details fade through.
 */
export type Motion = "destination" | "forward" | "back" | "detail" | "none";

/** The element that grows from the old page into the new one. */
export interface Container {
  from: HTMLElement | null;
  to: () => HTMLElement | null;
}

type ViewTransition = { finished: Promise<void>; ready: Promise<void>; updateCallbackDone: Promise<void> };
type StartViewTransition = (update: () => void) => ViewTransition;

const NAME = "container";

// The item that opens a page, which the next change of page grows from it.
let opening: HTMLElement | null = null;
// How many transitions the page started: the last one cleans up what they set.
let started = 0;

/** Says that the next change of page opens from this element. */
export function growFrom(element: EventTarget | null): void {
  opening = element instanceof Element ? element.closest<HTMLElement>("[data-container]") : null;
}

/** The element that was set with growFrom, once. */
export function takeOpening(): HTMLElement | null {
  const element = opening;
  opening = null;
  return element?.isConnected ? element : null;
}

const REDUCE = "(prefers-reduced-motion: reduce)";

// The query that says whether the system asks for less motion, made once and kept. Every channel of every picture asks at each of its
// frames, and the browser parses a query and makes an object for each time that it is asked one, while the `matches` of an object that
// it made is live and follows what the person sets. It is kept for the `matchMedia` that made it, so that a window that has another (a
// test gives one) is asked anew; a test that changes what its stub answers has the query forgotten (`forgetMotionQuery`).
let systemQuery: { ask: unknown; query: MediaQueryList | null } | null = null;

/** Has `lessMotion` ask the browser for its query anew, as a test that changes what its stub of `matchMedia` answers does. */
export function forgetMotionQuery(): void {
  systemQuery = null;
}

/** Whether the person asks for less motion, of this browser or of the system: what moves then is in place at once. */
export function lessMotion(): boolean {
  const chosen = motionChoice();
  if (chosen !== "system") return chosen === "reduced";
  const ask = globalThis.matchMedia;
  if (typeof ask !== "function") return false;
  if (systemQuery?.ask !== ask) systemQuery = { ask, query: ask.call(globalThis, REDUCE) ?? null };
  return systemQuery.query?.matches ?? false;
}

/**
 * How long a spring of the style sheet takes to settle, in milliseconds, by its name (`default-spatial`, `fast-effects`): the
 * `--sp-<name>-t` of the page. What the script waits for is what the style sheet moves for; none where the page has no such spring.
 */
export function springTime(name: string): number {
  const time = parseFloat(globalThis.getComputedStyle?.(document.documentElement).getPropertyValue("--sp-" + name + "-t") ?? "");
  return Number.isFinite(time) ? time : 0;
}

/**
 * Plays the leaving of what is closed, such as a dialog, a sheet, a menu or a message: the element itself goes at once, as the
 * page needs it to, and a copy of it, which takes no input and which assistive technology does not see, moves away by the
 * `leaving` class of the style sheet in its place. The copy comes after the element, so that its identifiers stay the element's.
 */
export function leaveCopy(element: HTMLElement): void {
  if (typeof element.cloneNode !== "function" || !element.isConnected || lessMotion()) return;
  const copy = element.cloneNode(true) as HTMLElement;
  // What was typed is what the copy shows while it goes: a copy of a node has the values of its attributes alone.
  const typed = element.querySelectorAll<HTMLInputElement>("input, textarea, select");
  copy.querySelectorAll<HTMLInputElement>("input, textarea, select").forEach((field, at) => {
    if (field.type !== "file") field.value = typed[at]?.value ?? "";
  });
  copy.classList.add("leaving");
  copy.setAttribute("aria-hidden", "true");
  copy.inert = true;
  element.after(copy);
  window.setTimeout(() => copy.remove(), springTime("fast-spatial"));
}

/** Makes the change of the page that `apply` draws, moving as `motion` says. */
export function transition(motion: Motion, apply: () => void, container?: Container): void {
  if (motion === "none" || lessMotion()) {
    apply();
    return;
  }
  const start = (document as unknown as { startViewTransition?: StartViewTransition }).startViewTransition;
  if (!start) {
    apply();
    animate(motion);
    return;
  }
  const root = document.documentElement;
  const mine = ++started;
  root.dataset.motion = motion;
  const from = container?.from ?? null;
  let to: HTMLElement | null = null;
  if (from) from.style.setProperty("view-transition-name", NAME);
  const running = start.call(document, () => {
    from?.style.removeProperty("view-transition-name");
    apply();
    to = from ? (container?.to() ?? null) : null;
    to?.style.setProperty("view-transition-name", NAME);
  });
  // A transition that the browser skips, such as in a hidden tab, rejects these.
  running.ready.catch(() => {});
  running.updateCallbackDone.catch(() => {});
  running.finished
    .catch(() => {})
    .finally(() => {
      to?.style.removeProperty("view-transition-name");
      if (mine === started) delete root.dataset.motion;
    });
}

// The plain fallback: the new page moves in by the animation that the style sheet gives the motion.
// Stops waiting for the animation that is running, if it has not ended: one wait is kept at a time.
let stopWaiting: (() => void) | undefined;

function animate(motion: Motion): void {
  const pages = document.getElementById("pages");
  if (!pages) return;
  const name = "enter-" + motion;
  stopWaiting?.();
  pages.classList.remove("enter-destination", "enter-forward", "enter-back", "enter-detail");
  // Reading the layout restarts an animation that still runs.
  void pages.offsetWidth;
  pages.classList.add(name);
  const done = (event: AnimationEvent) => {
    if (event.target !== pages) return;
    pages.classList.remove(name);
    stopWaiting?.();
  };
  pages.addEventListener("animationend", done);
  stopWaiting = () => {
    pages.removeEventListener("animationend", done);
    stopWaiting = undefined;
  };
}
