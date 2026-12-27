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

import { readFileSync } from "node:fs";
import { afterEach, describe, expect, it } from "vitest";
import { TASK_OPERATIONS } from "./api";
import { setLang } from "./i18n";
import { failureText, progressText, statusLabel, statusLine, taskTitle } from "./task-text";

describe("taskTitle", () => {
  it("says what a task does", () => {
    expect(taskTitle({ operation: "install", sdk: "nodejs", version: "24.11.0" })).toBe("Install nodejs@24.11.0");
    expect(taskTitle({ operation: "updatePlugin", sdk: "nodejs", version: "" })).toBe("Update nodejs");
    expect(taskTitle({ operation: "updateAllPlugins", sdk: "", version: "" })).toBe("Update all");
    expect(taskTitle({ operation: "aliasSet", sdk: "java", version: "21-tem", alias: "j21" })).toContain("j21");
  });
  it("has words for every operation that the application names", () => {
    const names = [...readFileSync(new URL("../../core/vfox/command.go", import.meta.url), "utf8").matchAll(/Operation\w+\s+VfoxOperation = "(\w+)"/g)].map(
      (m) => m[1],
    );
    // The compiler holds the page to these names, such as removePlugin where the request says remove.
    expect([...TASK_OPERATIONS].sort()).toEqual([...names].sort());
    // A name without words would show as it is, such as "UpdatePlugin x@1".
    for (const operation of TASK_OPERATIONS) {
      expect(taskTitle({ operation, sdk: "x", version: "1", alias: "a" }), operation).not.toMatch(/[a-z][A-Z]|\{/);
    }
  });
  it("says the statuses", () => {
    expect(statusLabel("succeeded")).toBe("Done");
    expect(statusLabel("other")).toBe("other");
  });
});

// The row of a failed task said only "Failed": the list never showed why, though the task had vfox's message.
describe("statusLine", () => {
  const task = (status: "queued" | "running" | "succeeded" | "failed" | "cancelled", progress: number | null = null, errorMessage = "") => ({ status, progress, errorMessage });

  it("says what vfox said of a task that failed, after where it ran", () => {
    expect(statusLine(task("failed", null, "failed to download nodejs 99.0.0: the server did not answer"), "")).toBe(
      "Failed · failed to download nodejs 99.0.0: the server did not answer",
    );
    expect(statusLine(task("failed", null, "no such version"), "Ubuntu")).toBe("Ubuntu · Failed · no such version");
  });

  it("says only that a task failed where vfox said nothing", () => {
    expect(statusLine(task("failed"), "")).toBe("Failed");
  });

  it("says how far a task that runs is, and no message of a task that did not fail", () => {
    expect(statusLine(task("running", 0.456), "")).toBe("Running · 46%");
    expect(statusLine(task("running"), "Ubuntu")).toBe("Ubuntu · Running");
    expect(statusLine(task("succeeded", null, "left over"), "")).toBe("Done");
    expect(statusLine(task("cancelled", null, "left over"), "")).toBe("Cancelled");
  });
});

describe("progressText", () => {
  it("says that a task waits, how far its download is, or that it runs", () => {
    expect(progressText({ status: "queued", progress: null })).toBe("Queued");
    expect(progressText({ status: "running", progress: 0.456 })).toBe("Downloading 46%");
    expect(progressText({ status: "running", progress: null })).toBe("Running");
    // A task that waits has no download to say.
    expect(progressText({ status: "queued", progress: 0.5 })).toBe("Queued");
  });
});

// An undo that did not run says why by its code, in the language of the page; what vfox+ said in English stays for a failure without one.
describe("the failure of an undo that did not run", () => {
  afterEach(() => setLang("en"));
  const failed = (errorCode?: string) => ({
    status: "failed" as const,
    progress: null,
    errorMessage: errorCode === "planUndoRunUnread" ? "not run: it could not be checked" : "not run: it is still in use",
    errorCode,
  });

  it("says the words of its code in Chinese", () => {
    setLang("zh");
    expect(statusLine(failed("planUndoRunInUse"), "")).toBe("失败 · 未运行：它还在被使用");
    expect(statusLine(failed("planUndoRunUnread"), "Ubuntu")).toBe("Ubuntu · 失败 · 未运行：无法核对");
    expect(failureText(failed("planUndoRunInUse"))).not.toMatch(/not run/);
  });

  it("keeps the English of the code in English, and what vfox+ said where there is no code", () => {
    expect(statusLine(failed("planUndoRunInUse"), "")).toBe("Failed · not run: it is still in use");
    setLang("zh");
    expect(failureText(failed())).toBe("not run: it is still in use");
  });
});
