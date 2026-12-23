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

import { describe, expect, it } from "vitest";
import { noteLines, releaseSummary } from "./release";

describe("the notes of a release", () => {
  it("are told by the mark of a line, which is not shown, and never become markup", () => {
    expect(noteLines(["## New", "", "- <img src=x onerror=alert(1)>", "* two", "plain **text**"])).toEqual([
      { kind: "heading", text: "New" },
      { kind: "gap", text: "" },
      { kind: "bullet", text: "<img src=x onerror=alert(1)>" },
      { kind: "bullet", text: "two" },
      { kind: "text", text: "plain **text**" },
    ]);
  });

  it("say whether a newer release is out", () => {
    expect(releaseSummary({ current: "0.1.0", version: "0.2.0", newer: true, notes: [] })).toBe("Update 0.2.0 available");
    expect(releaseSummary({ current: "0.2.0", version: "0.2.0", newer: false, notes: [] })).toBe("Up to date");
  });
});
