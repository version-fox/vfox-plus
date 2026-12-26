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

import { beforeEach, describe, expect, it, vi } from "vitest";
import { forgetRows, RowMemory, type Clock, type Drawn } from "./row-memory";

// A clock that the test runs by hand: the timers that rows ask for wait until it says that their time came.
function clockOf() {
  const timers: { run: () => void; at: number }[] = [];
  let now = 0;
  const clock = {
    still: false,
    folding: 487,
    changed: vi.fn(),
    advance(milliseconds: number) {
      now += milliseconds;
      for (const timer of timers.filter((one) => one.at <= now)) {
        timers.splice(timers.indexOf(timer), 1);
        timer.run();
      }
    },
    timers: () => timers.length,
  };
  const api: Clock = {
    still: () => clock.still,
    fold: () => clock.folding,
    after: (run, milliseconds) => void timers.push({ run, at: now + milliseconds }),
    changed: () => clock.changed(),
  };
  return { clock, api };
}

const rows = (...keys: string[]) => keys.map((key) => ({ key, value: key.toUpperCase() }));
// What a drawing is, in a line: a - before the row that leaves and a + before the row that arrives.
const line = (drawn: Drawn<string>[]) => drawn.map((row) => (row.leaving ? "-" : row.arriving ? "+" : "") + row.key).join(" ");

let test: ReturnType<typeof clockOf>;
let memory: RowMemory<string>;
beforeEach(() => {
  test = clockOf();
  memory = new RowMemory<string>(test.api);
});

describe("the first drawing", () => {
  it("has no row that arrives, whatever the list holds", () => {
    expect(line(memory.draw(rows("a", "b", "c")))).toBe("a b c");
    expect(test.clock.timers()).toBe(0);
  });

  it("is the one after a list was forgotten, as the page it was on changed", () => {
    memory.draw(rows("a", "b"));
    memory.forget();
    expect(line(memory.draw(rows("c")))).toBe("c");
  });
});

describe("a row that the list does not hold any more", () => {
  it("stays where it was, leaving, with what it was drawn with, until its time to fold is over", () => {
    memory.draw(rows("a", "b", "c"));
    const drawn = memory.draw([rows("a", "c")[0], { key: "c", value: "NEW C" }]);
    expect(line(drawn)).toBe("a -b c");
    expect(drawn[1].value).toBe("B");
    expect(drawn[2].value).toBe("NEW C");
    test.clock.advance(486);
    expect(test.clock.changed).not.toHaveBeenCalled();
    expect(line(memory.draw(rows("a", "c")))).toBe("a -b c");
    test.clock.advance(1);
    expect(test.clock.changed).toHaveBeenCalledTimes(1);
    expect(line(memory.draw(rows("a", "c")))).toBe("a c");
  });

  it("stays where it was among the rows that stay, the first and the last of them too", () => {
    memory.draw(rows("a", "b", "c", "d"));
    expect(line(memory.draw(rows("b", "d")))).toBe("-a b -c d");
    memory.forget();
    memory.draw(rows("a", "b", "c"));
    expect(line(memory.draw(rows("a")))).toBe("a -b -c");
    memory.forget();
    memory.draw(rows("a", "b"));
    expect(line(memory.draw([]))).toBe("-a -b");
  });

  it("starts its timer once, however often the list is drawn while it folds", () => {
    memory.draw(rows("a", "b"));
    memory.draw(rows("a"));
    memory.draw(rows("a"));
    memory.draw(rows("a"));
    expect(test.clock.timers()).toBe(1);
  });

  it("goes by its own time, not by that of the rows that left with it or before it", () => {
    memory.draw(rows("a", "b", "c"));
    memory.draw(rows("b", "c"));
    test.clock.advance(200);
    memory.draw(rows("c"));
    expect(line(memory.draw(rows("c")))).toBe("-a -b c");
    test.clock.advance(287);
    expect(line(memory.draw(rows("c")))).toBe("-b c");
    test.clock.advance(200);
    expect(line(memory.draw(rows("c")))).toBe("c");
  });

  it("stops leaving where the list holds it again, and does not go by the timer of the first time", () => {
    memory.draw(rows("a", "b"));
    memory.draw(rows("a"));
    test.clock.advance(100);
    expect(line(memory.draw(rows("a", "b")))).toBe("a b");
    // It leaves again, later: the first timer, which comes before the end of this fold, takes nothing away.
    test.clock.advance(100);
    expect(line(memory.draw(rows("a")))).toBe("a -b");
    test.clock.advance(300);
    expect(line(memory.draw(rows("a")))).toBe("a -b");
    test.clock.advance(187);
    expect(line(memory.draw(rows("a")))).toBe("a");
  });
});

// The order of the rows was made by looking up, for each row that stays, its place in the list that the rows that leave had been put
// in already, which takes a time that grows with the square of the rows. It is made in one pass now, and is the same order.
describe("the order of the rows that stay among those that are drawn now", () => {
  // The order that the search for the place of each row made: each row that leaves goes after the last row of those that were drawn
  // before it that is held still, as that is in the list so far, and first where there is none.
  function bySearch(before: string[], now: string[]): string[] {
    const result = [...now];
    const held = new Set(now);
    let at = 0;
    for (const key of before) {
      if (held.has(key)) {
        at = result.indexOf(key) + 1;
        continue;
      }
      result.splice(at++, 0, "-" + key);
    }
    return result;
  }
  const made = (before: string[], now: string[]) => {
    const memory = new RowMemory<string>(clockOf().api);
    memory.draw(rows(...before));
    return memory.draw(rows(...now)).map((row) => (row.leaving ? "-" : "") + row.key);
  };

  it("is the one that the search made, for the lists that come in another order, grow, shrink and go", () => {
    // A generator of numbers that gives the same cases at each run.
    let seed = 20260101;
    const next = (below: number) => (seed = (seed * 1103515245 + 12345) % 2147483648) % below;
    const some = () => {
      const keys = [..."abcdefghij"].filter(() => next(3) > 0);
      for (let at = keys.length - 1; at > 0; at--) {
        const other = next(at + 1);
        [keys[at], keys[other]] = [keys[other], keys[at]];
      }
      return keys;
    };
    for (let round = 0; round < 500; round++) {
      const [before, now] = [some(), some()];
      expect(made(before, now), `${before.join("")} -> ${now.join("")}`).toEqual(bySearch(before, now));
    }
  });

  it("puts the rows that leave behind the row that stays before them, and first where none does, in the order that they were drawn in", () => {
    expect(made(["x", "a", "y", "b", "z"], ["b", "a"])).toEqual(["-x", "b", "-z", "a", "-y"]);
    expect(made(["a", "x", "y", "b"], ["b", "a"])).toEqual(["b", "a", "-x", "-y"]);
  });

  it("is made without a search of the list for each row that stays", () => {
    const finds = vi.spyOn(Array.prototype, "findIndex");
    const indexes = vi.spyOn(Array.prototype, "indexOf");
    try {
      const keys = Array.from({ length: 300 }, (_, at) => "k" + at);
      made(keys, keys.filter((_, at) => at % 2));
      expect([finds.mock.calls.length, indexes.mock.calls.length]).toEqual([0, 0]);
    } finally {
      finds.mockRestore();
      indexes.mockRestore();
    }
  });
});

describe("a row that the list did not hold when it was drawn", () => {
  it("arrives, and is said to arrive for as long as it is there, as the animation that the page gave it is not to be cut short", () => {
    memory.draw(rows("a"));
    expect(line(memory.draw(rows("a", "b")))).toBe("a +b");
    expect(line(memory.draw(rows("a", "b")))).toBe("a +b");
    expect(line(memory.draw(rows("c", "a", "b")))).toBe("+c a +b");
  });

  it("does not arrive again where it comes back while it was leaving", () => {
    memory.draw(rows("a", "b"));
    memory.draw(rows("a"));
    expect(line(memory.draw(rows("a", "b")))).toBe("a b");
  });

  it("is a row that is gone for good, once it left, and comes back as an arrival", () => {
    memory.draw(rows("a", "b"));
    memory.draw(rows("a"));
    test.clock.advance(487);
    memory.draw(rows("a"));
    expect(line(memory.draw(rows("a", "b")))).toBe("a +b");
  });
});

describe("a list that changes in place", () => {
  it("is drawn as it is held, and nothing leaves or arrives, while the person asks for less motion", () => {
    memory.draw(rows("a", "b"));
    test.clock.still = true;
    expect(line(memory.draw(rows("b", "c")))).toBe("b c");
    expect(test.clock.timers()).toBe(0);
    test.clock.still = false;
    // What was drawn is what it is: a row of the list does not arrive for having been there while motion was off.
    expect(line(memory.draw(rows("b", "c", "d")))).toBe("b c +d");
  });

  it("forgets the rows that were leaving, which no timer takes away", () => {
    memory.draw(rows("a", "b"));
    memory.draw(rows("a"));
    test.clock.still = true;
    expect(line(memory.draw(rows("a")))).toBe("a");
    test.clock.advance(487);
    expect(test.clock.changed).not.toHaveBeenCalled();
  });

  it("is forgotten by the page that changes, with the lists of the other modules", () => {
    const other = new RowMemory<string>(test.api);
    memory.draw(rows("a"));
    other.draw(rows("x"));
    forgetRows();
    expect(line(memory.draw(rows("b")))).toBe("b");
    expect(line(other.draw(rows("y")))).toBe("y");
  });
});

// What holds the rows of a list (the list of the projects of a group in its sheet) is left out where there is none, and stays for as long as
// the last row folds away.
describe("whether a list draws a row", () => {
  it("is not before the first drawing, nor for a list that holds none", () => {
    expect(memory.drawing).toBe(false);
    memory.draw([]);
    expect(memory.drawing).toBe(false);
  });

  it("is for the rows that it holds, and for the last one that folds away, until its fold is over", () => {
    memory.draw(rows("a"));
    expect(memory.drawing).toBe(true);
    memory.draw([]);
    expect(line(memory.draw([]))).toBe("-a");
    expect(memory.drawing).toBe(true);
    test.clock.advance(487);
    expect(memory.drawing).toBe(false);
  });

  it("is not for a list that was forgotten", () => {
    memory.draw(rows("a"));
    memory.forget();
    expect(memory.drawing).toBe(false);
  });
});
