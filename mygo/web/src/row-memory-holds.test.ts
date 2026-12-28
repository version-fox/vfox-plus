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

import { describe, expect, it, vi } from "vitest";
import { RowMemory } from "./row-memory";

// A list that is drawn again remembers the rows that it drew; what holds a row says whether it still has it, one that is leaving too.

describe("the rows that a memory holds", () => {
  const clock = () => {
    const later: (() => void)[] = [];
    return {
      later,
      clock: { still: () => false, fold: () => 300, after: (run: () => void) => void later.push(run), changed: vi.fn() },
    };
  };

  it("are those that the last drawing has, and the one that is leaving until its fold is over", () => {
    const { clock: time, later } = clock();
    const rows = new RowMemory<number>(time);
    expect(rows.holds("1")).toBe(false);
    rows.draw([1, 2].map((n) => ({ key: String(n), value: n })));
    expect(rows.holds("1") && rows.holds("2")).toBe(true);
    expect(rows.holds("3")).toBe(false);
    // The second goes: it is drawn, leaving, until its fold is over.
    rows.draw([{ key: "1", value: 1 }]);
    expect(rows.holds("2")).toBe(true);
    later.forEach((run) => run());
    expect(rows.holds("2")).toBe(false);
    expect(rows.holds("1")).toBe(true);
  });

  it("are none where the memory forgot what it drew", () => {
    const { clock: time } = clock();
    const rows = new RowMemory<number>(time);
    rows.draw([{ key: "1", value: 1 }]);
    rows.forget();
    expect(rows.holds("1")).toBe(false);
  });
});
