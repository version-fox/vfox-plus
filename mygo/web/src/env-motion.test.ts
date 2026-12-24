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

// What the choice of another environment moves (env-motion.ts): which way the lists slide, when the pages have something to show, how the
// tile of the switcher turns, and for how long a choice is remembered. No page here: these are the decisions, on a clock that a test sets.

import { describe, expect, it } from "vitest";
import { Arrival, SLIDE_LIFE, slideOf, TILE_SCALE, TILE_TURN } from "./env-motion";
import { SPIN_FROM, SPIN_SCALE } from "./icon-motion";

const LIST = ["local", "wsl:Ubuntu", "devcontainer:node", "ssh:build"];

describe("the way that the lists slide", () => {
  it("is forward to an environment that comes later in the switcher, and back to one that comes earlier", () => {
    expect(slideOf(LIST, "local", "wsl:Ubuntu")).toBe("forward");
    expect(slideOf(LIST, "local", "ssh:build")).toBe("forward");
    expect(slideOf(LIST, "ssh:build", "local")).toBe("back");
    expect(slideOf(LIST, "devcontainer:node", "wsl:Ubuntu")).toBe("back");
  });

  it("is forward where either is not in the list: an environment that is not listed (yet, or any more) has no place in the line", () => {
    expect(slideOf(LIST, "gone", "local")).toBe("forward");
    expect(slideOf(LIST, "local", "gone")).toBe("forward");
    expect(slideOf([], "local", "wsl:Ubuntu")).toBe("forward");
    expect(slideOf(LIST, "local", "local")).toBe("forward");
  });
});

describe("the tile of the switcher", () => {
  it("turns in by less than the icon of the toggle of the rail turns, and from smaller", () => {
    expect(TILE_TURN).toBeLessThan(SPIN_FROM);
    expect(TILE_SCALE).toBeLessThan(SPIN_SCALE);
    expect(TILE_SCALE).toBeGreaterThan(0);
  });

  it("does not turn the first time that it draws an environment, nor while it is the one that it showed", () => {
    const arrival = new Arrival();
    expect(arrival.tile("local")).toBe(0);
    expect(arrival.tile("local")).toBe(0);
    expect(arrival.tile("local")).toBe(0);
  });

  it("turns the way that the choice went: forward for one that is later, back for one that is earlier, once for each choice", () => {
    const arrival = new Arrival();
    arrival.tile("local");
    arrival.choose("forward", 100);
    expect(arrival.tile("wsl:Ubuntu")).toBe(1);
    expect(arrival.tile("wsl:Ubuntu")).toBe(0);
    arrival.choose("back", 200);
    expect(arrival.tile("local")).toBe(-1);
    expect(arrival.tile("local")).toBe(0);
  });

  it("turns forward for an environment that came with no choice, such as the one that a person was left in when theirs was gone", () => {
    const arrival = new Arrival();
    arrival.tile("wsl:Ubuntu");
    expect(arrival.tile("local")).toBe(1);
  });
});

describe("the pages that slide", () => {
  it("come in the way of the choice, once the pages have something to show, and only once", () => {
    const arrival = new Arrival();
    arrival.choose("back", 1000);
    // Nothing to show yet: the inventory is not read, and nothing says why.
    expect(arrival.pages(1100, false)).toBeNull();
    expect(arrival.pages(1900, false)).toBeNull();
    // It is there: they come, in the way of the choice.
    expect(arrival.pages(2000, true)).toBe("back");
    // And not again, for the pages that are drawn after them.
    expect(arrival.pages(2100, true)).toBeNull();
    arrival.choose("forward", 3000);
    expect(arrival.pages(3050, true)).toBe("forward");
  });

  it("do not come for a choice that is none", () => {
    const arrival = new Arrival();
    expect(arrival.pages(0, true)).toBeNull();
    expect(arrival.pages(10_000, true)).toBeNull();
  });

  it("do not come for a choice whose pages never did, after SLIDE_LIFE: it is not played, much later, for what is shown then", () => {
    const arrival = new Arrival();
    arrival.choose("forward", 1000);
    expect(arrival.pages(1000 + SLIDE_LIFE, true)).toBe("forward");
    arrival.choose("forward", 1000);
    expect(arrival.pages(1000 + SLIDE_LIFE + 1, true)).toBeNull();
    // It is forgotten, not put off: when the pages are there at last, nothing comes.
    expect(arrival.pages(1000 + SLIDE_LIFE + 100, true)).toBeNull();
    arrival.choose("back", 20_000);
    expect(arrival.pages(20_100, true)).toBe("back");
  });

  it("are those of the last choice, where another was made before they came", () => {
    const arrival = new Arrival();
    arrival.choose("forward", 100);
    arrival.choose("back", 200);
    expect(arrival.pages(300, true)).toBe("back");
    expect(arrival.pages(400, true)).toBeNull();
  });
});
