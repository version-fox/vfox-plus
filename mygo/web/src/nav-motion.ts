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

// The two small motions of the destinations of the navigation (docs/en/dev/design-system.md#the-motion-of-the-frame), which the rail and the
// bar of a phone have alike: the badge of a destination (the notices that are new, on the overview) pops in where it comes and out where
// it goes, and the icon of the destination that becomes the open one bounces. Both are Web Animations whose keyframes are the springs
// themselves (spring-frames.ts), and both play once, when the navigation is drawn: nothing runs while it is at rest. A number that changes
// while the badge stays is not a pop but a roll, which the badge says in its template (chrome.ts, `counted`). With less motion the badge is
// there, or gone, at once, and the icon is not bounced.

import { SPRINGS } from "./spring";
import { eased, round, springFrames, timeOf } from "./spring-frames";
import { lessMotion } from "./transition";

/** How small the icon of the destination that opens is as it sets off, as a share of its size: it grows to its size and a little past it, on the quick spring of space (about 3 % past, of the 30 % that it grows). */
export const NAV_BOUNCE_FROM = 0.7;

const POP = SPRINGS.fastSpatial;

/** How large a badge is `seconds` after it pops in: from nothing to its size and a little past it (9.5 %), which it settles to. */
export function badgeIn(seconds: number): number {
  return Math.max(eased(POP, seconds), 0);
}

/** How large a badge is `seconds` after it pops out: from its size to nothing, and not past nothing, where the spring would take it. */
export function badgeOut(seconds: number): number {
  return Math.max(1 - eased(POP, seconds), 0);
}

/** How large the icon of the destination that opened is `seconds` after it set off, as a share of its size: from NAV_BOUNCE_FROM to its size and a little past it. */
export function bounceAt(seconds: number): number {
  return NAV_BOUNCE_FROM + (1 - NAV_BOUNCE_FROM) * eased(POP, seconds);
}

/** What a destination keeps of its badge: the one that its template drew last, and the one that is on its way out, which is no longer in its template. */
interface Mark {
  badge: HTMLElement | null;
  leaving: { element: HTMLElement; animation: Animation } | null;
}

const marks = new WeakMap<HTMLElement, Mark>();

/** The destination that was open when a navigation was last drawn. A navigation that has none was not drawn before: all that it shows is there at once. */
const opened = new WeakMap<HTMLElement, string>();

const shown = (element: HTMLElement): boolean => {
  const box = element.getBoundingClientRect();
  return box.width > 0 && box.height > 0;
};

/** Takes what pops out away, where it is, and puts an end to its animation. */
function dismiss(mark: Mark): void {
  const leaving = mark.leaving;
  if (!leaving) return;
  mark.leaving = null;
  leaving.animation.cancel();
  leaving.element.remove();
}

function pop(element: HTMLElement): void {
  const duration = timeOf(POP);
  element.animate(springFrames(duration, (seconds) => ({ transform: `scale(${round(badgeIn(seconds), 4)})` })), { duration });
}

/**
 * The badge went from the template, which took it out of the destination: it is put back where it was, and shrinks to nothing from where it
 * is, and is taken away once it has. It is the element that was there, which shows the number that it had.
 */
function shrink(pill: HTMLElement, mark: Mark, element: HTMLElement): void {
  pill.append(element);
  const duration = timeOf(POP);
  // It holds at nothing where the spring would take it past.
  const animation = element.animate(springFrames(duration, (seconds) => ({ transform: `scale(${round(badgeOut(seconds), 4)})` })), { duration, fill: "forwards" });
  const over = () => {
    if (mark.leaving?.animation !== animation) return;
    mark.leaving = null;
    element.remove();
  };
  animation.onfinish = over;
  animation.oncancel = over;
  mark.leaving = { element, animation };
}

/** Has the badge of a destination pop in where it came and out where it went, as the navigation was drawn; `live` says whether anything plays. */
function settleBadge(pill: HTMLElement, live: boolean, first: boolean): void {
  let mark = marks.get(pill);
  if (!mark) {
    mark = { badge: null, leaving: null };
    marks.set(pill, mark);
  }
  const held = mark.leaving?.element;
  // The badge that the template drew is the one that is there and is not on its way out.
  const now = Array.from(pill.querySelectorAll<HTMLElement>(".badge")).find((badge) => badge !== held) ?? null;
  if (now === mark.badge) return;
  const before = mark.badge;
  mark.badge = now;
  if (now) {
    // One that comes while another goes takes its place at once.
    dismiss(mark);
    if (live && !first) pop(now);
    return;
  }
  if (before && live && !first && typeof before.animate === "function") shrink(pill, mark, before);
}

/** Has the icon of the destination that opened, which is the glyph that the line and the fill are, grow from NAV_BOUNCE_FROM to its size. */
function bounceIcons(pill: HTMLElement): void {
  const duration = timeOf(POP);
  for (const icon of Array.from(pill.querySelectorAll<HTMLElement>(".ic"))) {
    if (typeof icon.animate !== "function") continue;
    // The `scale` of the icon is a property of its own: it is carried with the lift under the pointer (`transform`) and the lean toward it (`translate`, rail-life.ts), which it does not take over.
    icon.animate(springFrames(duration, (seconds) => ({ scale: String(round(bounceAt(seconds), 5)) })), { duration });
  }
}

/**
 * Has the navigation, as it was just drawn (chrome.ts), play what its destinations do: the badge of one pops in where it came (and
 * out where it went), and the icon of the one that became the open destination bounces. The navigation that was not drawn before
 * plays nothing, nor does one that is drawn again with the same destination open and the badges that it had, nor does one that
 * is not shown, nor a person who asks for less motion. It plays only what is new, once: a badge that stays does not pop again.
 */
export function settleNav(nav: HTMLElement | null): void {
  if (!nav || typeof nav.querySelectorAll !== "function") return;
  const destinations = Array.from(nav.querySelectorAll<HTMLElement>(".dest"));
  if (destinations.length === 0) return;
  const first = !opened.has(nav);
  const current = nav.querySelector<HTMLElement>('.dest[aria-current="page"]')?.dataset.tab ?? "";
  const was = opened.get(nav);
  opened.set(nav, current);
  const live = !lessMotion() && shown(nav);
  for (const destination of destinations) {
    const pill = destination.querySelector<HTMLElement>(".pill");
    if (!pill) continue;
    settleBadge(pill, live, first);
    if (live && !first && was !== current && destination.dataset.tab === current) bounceIcons(pill);
  }
}
