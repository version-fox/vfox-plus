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

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, snack, showError, type Task, type TaskStatus } from "./api";
import { drawn } from "./fake-page";
import { setRenderer } from "./render";
import { forgetRows } from "./row-memory";
import { state } from "./state";
import { AFTERGLOW } from "./task-motion";
import { foldsKept, taskList, taskRow } from "./tasks";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), snack: vi.fn(), showError: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadTasks: vi.fn(async () => {}) }));
vi.mock("./dock", () => ({ dockSays: vi.fn(() => false) }));

// What a row of a task keeps (tasks.ts): the room that is made for what it shows while it runs, which stays for a task that was seen to run
// (a row that folded away does not make room again), and the time that it is held for after the task ended. They are kept for the tasks that
// the computer lists, and for a row that leaves until it is gone: a task that is cleared is forgotten, where a page that stays open for days
// would keep every task that ever ran.

let next = 900;
const make = (status: TaskStatus, extra: Partial<Task> = {}): Task =>
  ({ id: ++next, operation: "install", sdk: "java", version: "21", status, errorMessage: "", environment: "local", progress: null, stage: "download", ...extra }) as Task;
const list = (tasks: Task[]) => drawn(taskList(tasks, "forgetList"));

describe("the tasks that a row keeps room for", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    forgetRows();
    state.tasks = [];
    vi.mocked(api).mockReset();
    vi.mocked(snack).mockReset();
    vi.mocked(showError).mockReset();
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    setRenderer(() => {});
    state.tasks = [];
    forgetRows();
    // What the last test left is forgotten at the drawing that follows it, as the page does.
    drawn(taskList([], "forgetList"));
  });

  it("is forgotten once the computer does not list the task any more and its row has folded away, and the room is not made again for it", async () => {
    const base = foldsKept();
    const running = make("running", { progress: 0.4 });
    state.tasks = [running];
    expect(list([running])).toContain("class=taskfold open");
    expect(foldsKept()).toBe(base + 1);

    // The task ended and was cleared, with the row on the page: it leaves, drawing what it had until it has folded away.
    const ended = { ...running, status: "succeeded", progress: 1 } as Task;
    state.tasks = [ended];
    list([ended]);
    state.tasks = [];
    expect(list([])).toContain("taskfold");
    expect(list([])).toContain("nrow leaving");
    expect(foldsKept(), "a row that leaves draws what it had").toBe(base + 1);

    await vi.advanceTimersByTimeAsync(2000);
    // Its row is gone; it is the drawing that follows that forgets the task.
    expect(list([])).not.toContain("nrow");
    expect(foldsKept()).toBe(base);
    // A task of the same number that is done has no room made for it: it never was seen to run.
    expect(drawn(taskRow({ ...ended, status: "succeeded" } as Task))).not.toContain("taskfold");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("is forgotten with the time that it was held for, where the task is cleared while its row still shows how far it came", async () => {
    const base = foldsKept();
    const running = make("running", { progress: 0.9 });
    state.tasks = [running];
    list([running]);
    const ended = { ...running, status: "succeeded", progress: 1 } as Task;
    state.tasks = [ended];
    expect(list([ended])).toContain("class=taskfold open");
    // The afterglow runs a timer, which is not the time of the fold of the row that leaves.
    expect(vi.getTimerCount()).toBe(1);
    state.tasks = [];
    list([]);
    // The row has folded away, and the afterglow has not ended.
    await vi.advanceTimersByTimeAsync(AFTERGLOW / 2);
    list([]);
    expect(foldsKept()).toBe(base);
    expect(vi.getTimerCount(), "the timer of what was held for a task that is gone").toBe(0);
  });

  it("is kept for the tasks that the computer lists, however often the list is drawn, so that a row that folded away does not make room again", async () => {
    const base = foldsKept();
    const running = make("running", { progress: 0.9 });
    state.tasks = [running];
    list([running]);
    const ended = { ...running, status: "succeeded", progress: 1 } as Task;
    state.tasks = [ended];
    list([ended]);
    await vi.advanceTimersByTimeAsync(AFTERGLOW + 1);
    for (let i = 0; i < 5; i++) expect(list([ended]), `drawing ${i}`).toContain("class=taskfold>");
    expect(foldsKept()).toBe(base + 1);
    // Other lists of the page, which draw other tasks, do not forget it.
    const other = make("queued");
    state.tasks = [ended, other];
    drawn(taskList([other], "otherList"));
    expect(foldsKept()).toBe(base + 2);
    expect(list([ended])).toContain("class=taskfold>");
    drawn(taskList([], "otherList"));
  });

  it("is kept for a task that the list draws before the computer lists it, and for a task that another list draws as it leaves this one", async () => {
    const base = foldsKept();
    const running = make("running", { progress: 0.2 });
    // The computer has not listed it: the list that draws it has it.
    expect(state.tasks).toEqual([]);
    list([running]);
    list([running]);
    expect(foldsKept()).toBe(base + 1);
    // It is listed and drawn by the list of the history now, and not by the one that left it: it is held, and so kept.
    state.tasks = [running];
    drawn(taskList([running], "recentList"));
    list([]);
    await vi.advanceTimersByTimeAsync(2000);
    list([]);
    expect(foldsKept()).toBe(base + 1);
    // The computer lists it no more, and the row of the other list is gone with it.
    state.tasks = [];
    drawn(taskList([], "recentList"));
    await vi.advanceTimersByTimeAsync(2000);
    drawn(taskList([], "recentList"));
    list([]);
    expect(foldsKept()).toBe(base);
  });

  it("does not pile up where the page lists a task after another all day", async () => {
    const base = foldsKept();
    for (let i = 0; i < 60; i++) {
      const running = make("running", { progress: 0.5 });
      state.tasks = [running];
      list([running]);
      state.tasks = [];
      list([]);
      await vi.advanceTimersByTimeAsync(2000);
      list([]);
      expect(foldsKept(), `after ${i + 1} tasks`).toBeLessThanOrEqual(base + 1);
    }
    list([]);
    expect(foldsKept()).toBe(base);
    expect(vi.getTimerCount()).toBe(0);
  });
});
