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

import { afterEach, describe, expect, it } from "vitest";
import { CHECK_WINDOW, forgetToolchain, noteWork, workedRecently, workKept } from "./toolchain-motion";

// The versions that were worked on lately, which the check that their rows have comes where the progress was (toolchain-motion.ts): what ended
// longer ago than CHECK_WINDOW is no work that the check waits for, and is not kept: a page that stays open for days has installed many versions.

describe("the work that the rows of the versions remember", () => {
  afterEach(forgetToolchain);

  it("is kept for the window that the check waits for, and not after it, once it is asked for", () => {
    noteWork("nodejs@22", 1000);
    expect(workKept()).toBe(1);
    expect(workedRecently("nodejs@22", 1000 + CHECK_WINDOW - 1)).toBe(true);
    expect(workKept()).toBe(1);
    expect(workedRecently("nodejs@22", 1000 + CHECK_WINDOW)).toBe(false);
    expect(workKept()).toBe(0);
  });

  it("is forgotten as other work is noted, for the work that ended before the window: the rows that were never asked again do not keep it", () => {
    noteWork("nodejs@20", 0);
    noteWork("nodejs@21", 1000);
    noteWork("nodejs@22", 2000);
    expect(workKept()).toBe(3);
    // A moment before the first has been over for the window: all three are kept.
    noteWork("java@21", CHECK_WINDOW - 1);
    expect(workKept()).toBe(4);
    // The first has been over for the window, and the second is a second from it.
    noteWork("java@17", CHECK_WINDOW + 1);
    expect(workKept()).toBe(4);
    expect(workedRecently("nodejs@20", CHECK_WINDOW + 1)).toBe(false);
    noteWork("go@1.23", CHECK_WINDOW + 5000);
    // Only the last two are not over the window.
    expect(workKept()).toBe(2);
    expect(workedRecently("java@17", CHECK_WINDOW + 5000)).toBe(true);
    expect(workedRecently("go@1.23", CHECK_WINDOW + 5000)).toBe(true);
  });

  it("does not pile up where a page installs one version after another all day", () => {
    let now = 0;
    for (let i = 0; i < 500; i++) {
      noteWork(`nodejs@${i}`, (now += 1000));
      expect(workKept(), `after ${i + 1} versions`).toBeLessThanOrEqual(Math.ceil(CHECK_WINDOW / 1000));
    }
  });

  it("keeps the work that is noted again, from the time that it was noted last", () => {
    noteWork("nodejs@22", 0);
    noteWork("nodejs@22", CHECK_WINDOW - 100);
    noteWork("java@21", CHECK_WINDOW + 100);
    expect(workedRecently("nodejs@22", CHECK_WINDOW + 100)).toBe(true);
    expect(workKept()).toBe(2);
  });

  it("is forgotten whole as the environment changes", () => {
    noteWork("nodejs@22", 0);
    forgetToolchain();
    expect(workKept()).toBe(0);
    expect(workedRecently("nodejs@22", 1)).toBe(false);
  });
});
