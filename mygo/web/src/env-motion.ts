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

// What the choice of another environment moves (docs/en/dev/design-system.md#the-motion-of-the-frame): the lists slide in along the
// line of the environments, forward to one that comes later in the switcher and back to one that comes earlier, and the tile of the
// switcher turns in as the one of the environment. This holds the decisions, which have no page: which way, when the pages have
// something to show, and for how long a choice is remembered. environments.ts plays what they say.

/** The ways that the lists slide: along the line of the environments toward its end, and toward its start. */
export type Slide = "forward" | "back";

/** How long a choice is remembered, in milliseconds: one whose pages never come does not play, much later, for what is shown then. */
export const SLIDE_LIFE = 5000;

/** How far the tile of the switcher turns in as the one of the environment that came, in degrees, and how small it is, as a share of its size. */
export const TILE_TURN = 40;
export const TILE_SCALE = 0.5;

/** The way that the lists slide for a choice of `to` while `from` is shown, among the environments in the order of the switcher: back to one that comes earlier, forward to any other. */
export function slideOf(ids: readonly string[], from: string, to: string): Slide {
  const before = ids.indexOf(from);
  const after = ids.indexOf(to);
  return before >= 0 && after >= 0 && after < before ? "back" : "forward";
}

/** The choices of an environment, and what each moves once. */
export class Arrival {
  private choice: { motion: Slide; at: number } | null = null;
  private shown = "";

  /** Says that another environment was chosen, `at` milliseconds of the clock of the page, and which way its lists slide. */
  choose(motion: Slide, at: number): void {
    this.choice = { motion, at };
  }

  /**
   * How the tile of the switcher turns as it draws `environment`: 0 while it is the one that it showed (and the first time that it
   * draws any: nothing came), 1 where the choice went forward and -1 where it went back.
   */
  tile(environment: string): 1 | -1 | 0 {
    if (environment === this.shown) return 0;
    const first = this.shown === "";
    this.shown = environment;
    if (first) return 0;
    return this.choice?.motion === "back" ? -1 : 1;
  }

  /**
   * The way that the pages come in, once, at `now` milliseconds: it is none while a choice is not made, and while the pages have
   * nothing to show (`ready` is false: the inventory is not read, and nothing says why). A choice that waited longer than SLIDE_LIFE
   * is forgotten.
   */
  pages(now: number, ready: boolean): Slide | null {
    const choice = this.choice;
    if (!choice) return null;
    if (now - choice.at > SLIDE_LIFE) {
      this.choice = null;
      return null;
    }
    if (!ready) return null;
    this.choice = null;
    return choice.motion;
  }
}
