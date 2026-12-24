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

// The page that comes (docs/en/dev/design-system.md#the-motion-of-the-frame): its elements enter one after the other, along the
// axis of the change, and the page itself only fades. A step forward brings them in from the end of the line, a step back from
// its start (a shared axis, 28 px), and a destination, or the details beside a list, rise into place (a fade through); the first
// STAGGER_MAX that are on the screen take part, STAGGER_STEP apart, each on the default spring of space with its fade on the one of
// effects. A browser that has no view transitions has the style sheet move the whole page instead, and gets nothing from here.

import { enter, STAGGER_MAX, staggerDelay } from "./motion";
import { SPRINGS } from "./spring";
import { clamp01, eased, px, round, springFrames, timeOf } from "./spring-frames";
import { lessMotion } from "./transition";

/** How far an element comes along the axis of a step forward or back, in pixels. */
export const SHIFT = 28;

/**
 * The elements of a page that enter, as the page draws them: its heads and the heads of its groups, the note that stands under a head
 * (`.note`: what a group says of how its rows came to be in it; left out, it would come at once, a line alone on a page whose head and rows
 * are still waiting), its search, and the rows of its lists and the parts of its details.
 */
export const UNITS = ".pagehead, .grouphead, .search, .note, .list > *, .detail > *";

/**
 * The elements of `scope` that take part: the first STAGGER_MAX, in the order of the page, of those that are drawn on the screen and that
 * no other of them holds. What a fold that is closed holds is none of them: the fold gives it no height and hides it (`visibility`), but
 * the browser lays it out all the same, and gives its rows boxes that are not empty, which would take the turns of the rows that are seen.
 */
export function unitsOf(scope: ParentNode): HTMLElement[] {
  const found = Array.from(scope.querySelectorAll<HTMLElement>(UNITS));
  const all = new Set(found);
  const height = typeof window !== "undefined" ? window.innerHeight : Infinity;
  const units: HTMLElement[] = [];
  for (const unit of found) {
    let skipped = false;
    for (let parent = unit.parentElement; parent && parent !== scope; parent = parent.parentElement) {
      if (all.has(parent) || (parent.classList.contains("fold") && !parent.classList.contains("open"))) {
        skipped = true;
        break;
      }
    }
    if (skipped || typeof unit.getBoundingClientRect !== "function") continue;
    const box = unit.getBoundingClientRect();
    if (box.width <= 0 || box.height <= 0 || box.top >= height) continue;
    units.push(unit);
    if (units.length === STAGGER_MAX) break;
  }
  return units;
}

/**
 * Has the elements of the page that came enter, for the `motion` of the change (`dataset.motion` of the document, which a change of
 * page by a view transition sets): along the axis for `forward` and `back`, rising for `destination` and `detail` (the details beside
 * the list alone, which is the part that changes). Call it once the page is drawn, as the page comes. It plays nothing, and gives
 * none, for a change that is not one of these, for a page that the style sheet moves as a whole, and for a person who asks for less
 * motion.
 */
export function enterPage(pages: HTMLElement | null, motion: string | undefined): Animation[] {
  if (!pages || !motion || lessMotion()) return [];
  if (motion !== "forward" && motion !== "back" && motion !== "destination" && motion !== "detail") return [];
  if (/(^|\s)enter-/.test(pages.className ?? "")) return [];
  const page = pages.querySelector<HTMLElement>(".page.active");
  const scope = motion === "detail" ? page?.querySelector<HTMLElement>(".pane-detail") : page;
  if (!scope) return [];
  const playing: Animation[] = [];
  const sign = motion === "forward" ? 1 : -1;
  const spatial = SPRINGS.defaultSpatial;
  const effects = SPRINGS.defaultEffects;
  const duration = timeOf(spatial, effects);
  unitsOf(scope).forEach((unit, index) => {
    if (typeof unit.animate !== "function") return;
    if (motion === "destination" || motion === "detail") {
      const rising = enter(unit, index);
      if (rising) playing.push(rising);
      return;
    }
    const delay = staggerDelay(index);
    if (delay === undefined) return;
    playing.push(
      unit.animate(
        springFrames(duration, (seconds) => ({
          transform: `translateX(${px(sign * SHIFT * (1 - eased(spatial, seconds)))})`,
          opacity: round(clamp01(eased(effects, seconds)), 4),
        })),
        // It holds where it starts while it waits for its turn.
        { duration, delay, fill: "backwards" },
      ),
    );
  });
  return playing;
}
