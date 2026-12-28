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

import { afterEach, describe, expect, it, vi } from "vitest";
import { ACTIVITY_MODES, forgetRetiredChoice, parseMode } from "./activity-view";

describe("the pictures of the overview", () => {
  it("are the five of the desktop, in the order of the families that they show", () => {
    expect(ACTIVITY_MODES.map((entry) => entry.mode)).toEqual(["conveyor", "orbit", "loom", "locks", "rhythm"]);
  });

  it("are read by their names, and anything else is the conveyor", () => {
    for (const { mode } of ACTIVITY_MODES) expect(parseMode(mode)).toBe(mode);
    for (const other of ["", "Orbit", "x", "map", null, undefined, 3]) expect(parseMode(other)).toBe("conveyor");
  });
});

/** A storage that keeps what it is given, and one that refuses everything. */
function memory(stored: Record<string, string> = {}) {
  return {
    stored,
    getItem: (key: string) => stored[key] ?? null,
    setItem: (key: string, value: string) => void (stored[key] = value),
    removeItem: (key: string) => void delete stored[key],
  };
}

const refusing = {
  getItem: () => {
    throw new Error("refused");
  },
  setItem: () => {
    throw new Error("refused");
  },
  removeItem: () => {
    throw new Error("refused");
  },
};

// Nobody chooses the picture of the installations any more: the family of the task that the overview shows says it. A browser that
// kept the choice of an older version is cleaned of it, and nothing of it is read or written again.
describe("the choice that older versions kept in the browser", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("is removed, and nothing else is", () => {
    const kept = memory({ "vfox-plus-activity-view": "locks", "vfox-plus-overview-view": "list", other: "x" });
    vi.stubGlobal("localStorage", kept);
    forgetRetiredChoice();
    expect(kept.stored).toEqual({ "vfox-plus-overview-view": "list", other: "x" });
    // Once it is gone there is nothing to do.
    forgetRetiredChoice();
    expect(kept.stored).toEqual({ "vfox-plus-overview-view": "list", other: "x" });
  });

  it("is removed whatever it held", () => {
    for (const value of ["carousel", "", "conveyor"]) {
      const kept = memory({ "vfox-plus-activity-view": value });
      vi.stubGlobal("localStorage", kept);
      forgetRetiredChoice();
      expect(kept.stored, value).toEqual({});
    }
  });

  it("is left where no storage keeps anything, or refuses", () => {
    vi.stubGlobal("localStorage", refusing);
    expect(() => forgetRetiredChoice()).not.toThrow();
    vi.stubGlobal("localStorage", undefined);
    expect(() => forgetRetiredChoice()).not.toThrow();
  });

  it("is not written by the page: the module has no way to choose a mode or to read the one that was chosen", async () => {
    const view: Record<string, unknown> = await import("./activity-view");
    expect([view.chooseMode, view.chosenMode]).toEqual([undefined, undefined]);
  });
});
