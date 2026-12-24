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
import { api, ApiError, showError, snack, type Task, type TaskStatus } from "./api";
import { loadTasks } from "./data";
import { dockSays } from "./dock";
import { bound, drawn, FakePage } from "./fake-page";
import { setRenderer } from "./render";
import { forgetRows } from "./row-memory";
import { state } from "./state";
import { AFTERGLOW } from "./task-motion";
import { atEnd, atWork, clearFinished, dismissResults, followLogs, installVersions, logScrolled, orderTasks, queueTask, runTask, runUndoable, taskList, taskRow, toggleOutput, waitingPlaces, watchTasks } from "./tasks";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), snack: vi.fn(), showError: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadTasks: vi.fn(async () => {}) }));
vi.mock("./dock", () => ({ dockSays: vi.fn(() => false) }));

const task = (status: TaskStatus, errorMessage = ""): Task =>
  ({ id: 1, operation: "install", sdk: "java", version: "21", status, errorMessage, environment: "local" }) as Task;

/** What the snack bars say as a running task ends as `ended`, on `page`. */
function says(ended: Task, page: "overview" | "tasks" = "overview") {
  vi.mocked(snack).mockReset();
  state.route = { page };
  state.prevTasks = { 1: "running" };
  watchTasks([ended]);
  return vi.mocked(snack).mock.calls.map(([message, , , stays]) => [message, !!stays]);
}

describe("how a task ended", () => {
  beforeEach(() => vi.mocked(dockSays).mockReturnValue(false));

  it("says a success, which goes by itself, unless the list of the tasks shows it", () => {
    expect(says(task("succeeded"))).toEqual([["Install java@21: done", false]]);
    expect(says(task("succeeded"), "tasks")).toEqual([]);
  });

  it("says nothing of what the person cancelled", () => {
    expect(says(task("cancelled"))).toEqual([]);
  });

  it("says a failure, with vfox's words, until it is dismissed, unless the dock or the list of the tasks says it", () => {
    const [[message, stays]] = says(task("failed", "no such version"));
    expect(message).toContain("java@21");
    expect(message).toContain("\nno such version");
    expect(stays).toBe(true);
    // A message that stayed on the list of the tasks offered to open the list that the person was on.
    expect(says(task("failed", "no such version"), "tasks")).toEqual([]);
    vi.mocked(dockSays).mockReturnValue(true);
    expect(says(task("failed", "no such version"))).toEqual([]);
  });

  // A success too, whose button opened the list that the person had come to meanwhile.
  it("takes away the messages of how tasks ended once the list of the tasks is shown", () => {
    const dismissed = vi.fn();
    dismissResults();
    vi.mocked(snack).mockReset().mockReturnValue(dismissed);
    state.route = { page: "overview" };
    state.prevTasks = { 1: "running", 2: "running" };
    watchTasks([task("failed", "no such version"), { ...task("succeeded"), id: 2 }]);
    expect(dismissed).not.toHaveBeenCalled();
    dismissResults();
    dismissResults();
    expect(dismissed).toHaveBeenCalledTimes(2);
  });

  it("answers the tasks that just ended, which others act on, such as the details of an updated plugin", () => {
    state.route = { page: "tasks" };
    state.tasksLoaded = true;
    state.prevTasks = { 1: "running", 2: "succeeded" };
    const ended = watchTasks([task("cancelled"), { ...task("succeeded"), id: 2 }, { ...task("running"), id: 3 }]);
    expect(ended.map((one) => one.id)).toEqual([1]);
  });
});

// A vfox that fails at once ends a task before the page asks for the list again: the page never saw it run, and a failure
// that nobody was told of left a row "Failed" at the foot of the overview and nothing else.
describe("a task that ended before the page saw it run", () => {
  beforeEach(() => vi.mocked(dockSays).mockReturnValue(false));

  /** What the snack bars say of a list in which `ended` is new, after a list in which it was not. */
  function sayingOfNew(ended: Task, { listed = true, page = "overview" as "overview" | "tasks" } = {}) {
    vi.mocked(snack).mockReset();
    state.route = { page };
    state.tasksLoaded = listed;
    state.prevTasks = { 7: "succeeded" };
    watchTasks([ended]);
    return vi.mocked(snack).mock.calls.map(([message, , , stays]) => [message, !!stays]);
  }

  it("is said when it failed, until it is dismissed", () => {
    const [[message, stays]] = sayingOfNew(task("failed", "vfox cannot download it"));
    expect(message).toContain("java@21");
    expect(message).toContain("\nvfox cannot download it");
    expect(stays).toBe(true);
  });

  it("is said when it succeeded, too", () => {
    expect(sayingOfNew(task("succeeded"))).toEqual([["Install java@21: done", false]]);
  });

  it("is not said where the person cancelled it, or where the dock says the failure", () => {
    expect(sayingOfNew(task("cancelled"))).toEqual([]);
    vi.mocked(dockSays).mockReturnValue(true);
    expect(sayingOfNew(task("failed", "no such version"))).toEqual([]);
  });

  it("is not said where it is in the first list that the page reads: those ended before the page was there", () => {
    expect(sayingOfNew(task("failed", "old news"), { listed: false })).toEqual([]);
  });

  it("is said once, not each time that the list is read", () => {
    sayingOfNew(task("failed", "no such version"));
    vi.mocked(snack).mockReset();
    watchTasks([task("failed", "no such version")]);
    expect(snack).not.toHaveBeenCalled();
  });

  it("is not said while it is queued or runs", () => {
    expect(sayingOfNew(task("queued"))).toEqual([]);
    expect(sayingOfNew(task("running"))).toEqual([]);
  });
});

// The row of a failed task said only "Failed", and its output did not say why, though the task had the message of vfox.
describe("a task that failed, in a list", () => {
  const failed = { ...task("failed", "failed to download nodejs 99.0.0: the server did not answer"), id: 3, progress: null } as Task;

  it("says what vfox said in its row, in the colour of errors", () => {
    const row = drawn(taskRow(failed));
    expect(row).toContain("Failed · failed to download nodejs 99.0.0: the server did not answer");
    expect(row).toContain("muted failure");
  });

  it("says nothing of a message in the row of a task that did not fail", () => {
    const row = drawn(taskRow({ ...task("succeeded", "left over"), id: 4, progress: null } as Task));
    expect(row).toContain("Done");
    expect(row).not.toContain("left over");
    expect(row).not.toContain("failure");
  });

  it("says the message whole above the output once the row is open", async () => {
    vi.mocked(api).mockResolvedValue({ ...failed, commandLine: "vfox install --yes nodejs@99.0.0", log: ["Downloading…"], droppedLines: 0, hasFullLog: false });
    toggleOutput(3);
    await vi.waitFor(() => expect(drawn(taskRow(failed))).toContain("Downloading…"));
    const open = drawn(taskRow(failed));
    expect(open).toContain('<p class="failure">failed to download nodejs 99.0.0: the server did not answer</p>');
    expect(open.indexOf('class="failure"')).toBeLessThan(open.indexOf("Downloading…"));
    toggleOutput(3);
  });
});

// The buttons of a task were in its output alone, which had to be opened before one could cancel or retry it.
describe("the buttons of a row of a task", () => {
  it("cancel one that waits or runs, and retry one that failed or was cancelled, without opening it", () => {
    vi.mocked(api).mockReset().mockResolvedValue({});
    const row = (status: TaskStatus) => taskRow({ ...task(status), progress: null });
    (bound(row("running"), "data-cancel=", "@click=") as () => void)();
    expect(api).toHaveBeenCalledWith("/api/tasks/1/cancel", { method: "POST" });
    expect(drawn(row("queued"))).toContain("data-cancel=1");
    (bound(row("failed"), "data-retry=", "@click=") as () => void)();
    expect(api).toHaveBeenCalledWith("/api/tasks/1/retry", { method: "POST" });
    expect(drawn(row("cancelled"))).toContain("data-retry=1");
    expect(drawn(row("succeeded"))).not.toContain("data-retry");
    expect(drawn(row("succeeded"))).not.toContain("data-cancel");
  });
});

// A row of a task was led by an icon, or by the avatar of its plugin, and said how far a task had come in a bar that was there while the task ran. It is led by the
// mark of the task now (task-parts.ts), and the stages of an installation and a wave, which fold in as the task runs and fold away a moment after it ended, are
// under what it says (mygo/ui/tasks.go has the same row). The parts are pictures, which the page draws; what the row has of them is read here.
describe("the row of a task", () => {
  // Each test its own tasks: the page remembers which have run, and for how long what they show stays.
  let next = 600;
  const make = (status: TaskStatus, extra: Partial<Task> = {}): Task => ({ ...task(status), id: ++next, progress: null, stage: "download", ...extra }) as Task;
  const marks = (row: string) => row.match(/<vfox-task-mark/g)?.length ?? 0;

  beforeEach(() => {
    vi.useFakeTimers();
    forgetRows();
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    setRenderer(() => {});
  });

  it("is touched and shaken as a whole: the page wakes what it shows where the pointer or the keyboard comes to it, and its mark shakes it as the task fails", () => {
    for (const status of ["queued", "running", "succeeded", "failed", "cancelled"] as const) expect(drawn(taskRow(make(status)))).toContain('<div class="taskline" data-touch data-shake>');
  });

  it("is led by the mark of the task, which has a face for each way that a task can stand, and by no icon or avatar", () => {
    for (const status of ["queued", "running", "succeeded", "failed", "cancelled"] as const) {
      const row = drawn(taskRow(make(status, { progress: status === "running" ? 0.42 : null })));
      expect(marks(row), status).toBe(1);
      expect(row).toContain(`status=${status}`);
      expect(row).toContain("size=32");
      expect(row).toContain('aria-hidden="true"');
      // What the row had before the mark: the icon of the status and the avatar of the plugin.
      expect(row).not.toContain("#i-schedule");
      expect(row).not.toContain("#i-task-alt");
      expect(row).not.toContain("class=av ");
    }
    expect(drawn(taskRow(make("running", { progress: 0.42 })))).toContain("progress=0.42");
  });

  it("is led by its place in line, in a disc, where it waits in a line, and by its mark where it waits and has no place", () => {
    const waiting = drawn(taskRow(make("queued"), 2));
    expect(waiting).toContain('<span class="tstatus place" aria-hidden="true">2</span>');
    expect(marks(waiting)).toBe(0);
    const unplaced = drawn(taskRow(make("queued")));
    expect(marks(unplaced)).toBe(1);
    expect(unplaced).toContain("status=queued");
    expect(unplaced).not.toContain("tstatus place");
  });

  // The checks of the page (shared/tooling/internal/gatewaycheck) find the row that failed by this class, and that which succeeded by its not having it.
  it("has the class that the checks of the page find a failure by on the mark of a task that failed, and on no other", () => {
    const failed = drawn(taskRow(make("failed", { errorMessage: "no such version" })));
    expect(failed).toContain("class=taskmark tstatus failed");
    for (const status of ["queued", "running", "succeeded", "cancelled"] as const) expect(drawn(taskRow(make(status)))).not.toContain("tstatus");
    // The line that says it is the first that is muted, in what grows.
    const done = drawn(taskRow(make("succeeded")));
    expect(done.indexOf('<span class="grow">')).toBeLessThan(done.indexOf("muted>Done</span>"));
    expect(done.slice(done.indexOf('<span class="grow">')).match(/muted>/g)).toHaveLength(1);
  });

  it("shows the stages of an installation, and a wave that is a progress bar named for the task, while the task runs", () => {
    const row = drawn(taskRow(make("running", { progress: 0.42 })));
    expect(row).toContain("class=taskfold open");
    expect(row).toContain("<vfox-task-stages");
    // The stages are a picture with no tooltip: no word is added to the row.
    const stages = row.slice(row.indexOf("<vfox-task-stages"), row.indexOf("</vfox-task-stages>"));
    expect(stages).not.toMatch(/\stitle=/);
    expect(row).toContain("<vfox-task-wave");
    expect(row).toContain('role="progressbar"');
    expect(row).toContain("aria-label=Install java@21");
    expect(row).toContain("aria-valuemin=0");
    expect(row).toContain("aria-valuemax=100");
    expect(row).toContain("aria-valuenow=42");
    // They are under what the row says, in what grows, and no longer a bar of the old kind.
    expect(row.indexOf("muted>Running")).toBeLessThan(row.indexOf("<vfox-task-wave"));
    expect(row).not.toContain("wavy");
    // A wave that does not know how far the task has come says no number.
    expect(drawn(taskRow(make("running", { progress: null })))).not.toContain("aria-valuenow=4");
    expect(drawn(taskRow(make("running", { progress: null })))).toContain('role="progressbar"');
  });

  it("has no stages for a task that is no installation, which has its wave", () => {
    const row = drawn(taskRow(make("running", { operation: "use", progress: 0.2 })));
    expect(row).not.toContain("<vfox-task-stages");
    expect(row).toContain("<vfox-task-wave");
    expect(row).toContain("class=taskfold open");
  });

  it("has room made for them folded where the task waits, and none where the task only ever was done: the rows of the history have no parts to draw", () => {
    const waiting = drawn(taskRow(make("queued")));
    expect(waiting).toContain("class=taskfold>");
    expect(waiting).not.toContain("class=taskfold open");
    for (const status of ["succeeded", "failed", "cancelled"] as const) expect(drawn(taskRow(make(status))), status).not.toContain("taskfold");
  });

  it("keeps them for the afterglow once the task has succeeded, while its mark rings the check, and folds them away after, asking for the page to be drawn", async () => {
    const draws = vi.fn();
    setRenderer(draws);
    const running = make("running", { progress: 0.9 });
    expect(drawn(taskRow(running))).toContain("class=taskfold open");
    const ended = { ...running, status: "succeeded", progress: 1 } as Task;
    expect(AFTERGLOW).toBe(1400);
    expect(drawn(taskRow(ended))).toContain("class=taskfold open");
    expect(drawn(taskRow(ended))).toContain("status=succeeded");
    await vi.advanceTimersByTimeAsync(AFTERGLOW - 1);
    expect(drawn(taskRow(ended))).toContain("class=taskfold open");
    expect(draws).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(2);
    expect(draws).toHaveBeenCalledTimes(1);
    const folded = drawn(taskRow(ended));
    expect(folded).toContain("class=taskfold>");
    // They stay in the row, folded away, with nothing left to run.
    expect(folded).toContain("<vfox-task-wave");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("keeps them for a task that failed, too, while its mark shakes", async () => {
    const running = make("running", { progress: 0.5 });
    drawn(taskRow(running));
    const failed = { ...running, status: "failed", errorMessage: "boom" } as Task;
    expect(drawn(taskRow(failed))).toContain("class=taskfold open");
    expect(drawn(taskRow(failed))).toContain("class=taskmark tstatus failed");
    await vi.advanceTimersByTimeAsync(AFTERGLOW + 1);
    expect(drawn(taskRow(failed))).toContain("class=taskfold>");
  });

  it("folds them away at once for a person who asks for less motion, with no timer", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    const running = make("running", { progress: 0.9 });
    expect(drawn(taskRow(running))).toContain("class=taskfold open");
    const row = drawn(taskRow({ ...running, status: "succeeded", progress: 1 } as Task));
    expect(row).toContain("class=taskfold>");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("starts the afterglow again where the task runs again, and keeps one timer for it", async () => {
    const running = make("running", { progress: 0.3 });
    drawn(taskRow(running));
    drawn(taskRow({ ...running, status: "failed" } as Task));
    expect(vi.getTimerCount()).toBe(1);
    await vi.advanceTimersByTimeAsync(AFTERGLOW / 2);
    drawn(taskRow({ ...running, status: "running" } as Task));
    expect(vi.getTimerCount()).toBe(0);
    drawn(taskRow({ ...running, status: "succeeded" } as Task));
    expect(vi.getTimerCount()).toBe(1);
    await vi.advanceTimersByTimeAsync(AFTERGLOW - 1);
    expect(drawn(taskRow({ ...running, status: "succeeded" } as Task))).toContain("class=taskfold open");
    await vi.advanceTimersByTimeAsync(2);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("rises into its place, on the springs of the page, where it comes after the list was shown, and not in the list as the page shows it first", () => {
    const first = make("running", { progress: 0.1 });
    const shown = drawn(taskList([first]));
    expect(shown).toContain("class=nrow ?inert");
    expect(shown).not.toContain("arriving");
    const second = make("queued");
    const later = drawn(taskList([first, second]));
    expect(later.match(/class=nrow arriving/g)).toHaveLength(1);
    expect(later.indexOf("class=nrow arriving")).toBeGreaterThan(later.indexOf(`data-open=${first.id}`));
    // The row that was there before does not arrive again.
    expect(drawn(taskList([first, second])).match(/class=nrow arriving/g)).toHaveLength(1);
  });

  it("does not arrive where the person asks for less motion", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    const first = make("running", { progress: 0.1 });
    drawn(taskList([first]));
    expect(drawn(taskList([first, make("queued")]))).not.toContain("arriving");
  });
});

// The log of a task that runs stayed at its top while the lines arrived below what it shows.
describe("the log of a task", () => {
  // A log as the browser has it: a box of 320 that shows a part of its lines, and is never scrolled beyond the last of them.
  const log = (top: number, height: number, client = 320) => ({
    scrollHeight: height,
    clientHeight: client,
    dataset: {} as Record<string, string>,
    shown: top,
    get scrollTop() {
      return this.shown;
    },
    set scrollTop(to: number) {
      this.shown = Math.max(0, Math.min(to, this.scrollHeight - this.clientHeight));
    },
  });
  const draw = (...logs: ReturnType<typeof log>[]) => {
    const page = new FakePage();
    page.all.set("pre.log", logs as never);
    vi.stubGlobal("document", page);
  };
  const scrolledTo = (box: ReturnType<typeof log>, top: number) => {
    box.scrollTop = top;
    logScrolled({ currentTarget: box } as unknown as Event);
  };

  afterEach(() => vi.unstubAllGlobals());

  it("is at its end where less than a line is left below what it shows", () => {
    expect(atEnd(log(1175, 1495))).toBe(true);
    expect(atEnd(log(1172, 1495))).toBe(true);
    expect(atEnd(log(1000, 1495))).toBe(false);
    expect(atEnd(log(0, 255, 255))).toBe(true);
  });

  it("follows its end as lines arrive, from the first that it shows", () => {
    const box = log(0, 255);
    draw(box);
    followLogs();
    // All that there is shows: there is nothing to follow yet.
    expect(box.scrollTop).toBe(0);
    box.scrollHeight = 423;
    followLogs();
    expect(box.scrollTop).toBe(103);
    box.scrollHeight = 591;
    followLogs();
    expect(box.scrollTop).toBe(271);
  });

  it("stays where the person scrolled it up to", () => {
    const box = log(591, 911);
    draw(box);
    scrolledTo(box, 100);
    box.scrollHeight = 1079;
    followLogs();
    expect(box.scrollTop).toBe(100);
  });

  it("follows again once the person scrolls it back to its end", () => {
    const box = log(591, 911);
    draw(box);
    scrolledTo(box, 100);
    scrolledTo(box, 591);
    box.scrollHeight = 1079;
    followLogs();
    expect(box.scrollTop).toBe(759);
  });

  it("follows each log on its own", () => {
    const [up, down] = [log(591, 911), log(591, 911)];
    draw(up, down);
    scrolledTo(up, 0);
    up.scrollHeight = down.scrollHeight = 1079;
    followLogs();
    expect([up.scrollTop, down.scrollTop]).toEqual([0, 759]);
  });

  it("is told of the scrolling of the person by the log that the row shows", async () => {
    vi.mocked(api).mockResolvedValue({ id: 5, status: "running", commandLine: "vfox install", log: ["a", "b"], droppedLines: 0, hasFullLog: false });
    const running = { ...task("running"), id: 5, progress: null } as Task;
    toggleOutput(5);
    await vi.waitFor(() => expect(drawn(taskRow(running))).toContain('class="log"'));
    expect(bound(taskRow(running), 'class="log"', "@scroll=")).toBe(logScrolled);
    toggleOutput(5);
  });
});

// A dialog that asks for a task needs the reason that the application refused it with, to say it where the person typed what
// was refused; the rest says it in a message.
describe("asking the application for a task", () => {
  const request = { operation: "link", sdk: "go", version: "1.22.0", path: "/usr/local/go" };

  beforeEach(() => {
    vi.mocked(api).mockReset();
    vi.mocked(loadTasks).mockClear();
    vi.mocked(showError).mockReset();
  });

  it("answers nothing, and has the tasks read again, where the application took it", async () => {
    vi.mocked(api).mockResolvedValue({ id: 9 });
    expect(await queueTask(request)).toBeNull();
    expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify(request) });
    expect(loadTasks).toHaveBeenCalledTimes(1);
  });

  it("answers the reason where it refused, in its words, and says nothing itself", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("go already has a version 1.22.0 installed", 400, "linkNameInstalled"));
    expect(await queueTask(request)).toBe("go already has a version 1.22.0 installed");
    expect(loadTasks).not.toHaveBeenCalled();
    expect(showError).not.toHaveBeenCalled();
  });

  it("is said in a message by what asks for a task without a dialog", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("vfox is too old", 400));
    expect(await runTask(request)).toBe(false);
    expect(showError).toHaveBeenCalledWith("vfox is too old");
    vi.mocked(api).mockResolvedValue({ id: 10 });
    expect(await runTask(request)).toBe(true);
  });
});

describe("the order of the tasks", () => {
  const queued = (id: number, environment = "local") => ({ ...task("queued"), id, environment }) as Task;
  // The newest first, as the application lists them.
  const newest = [queued(8), { ...task("running"), id: 7 }, { ...task("failed"), id: 6 }, queued(5, "wsl:Ubuntu"), queued(4), { ...task("succeeded"), id: 3 }, queued(1)];

  it("is that of what runs, then of what waits in the order that it starts in, then of what ended", () => {
    expect(orderTasks(newest).map((t) => t.id)).toEqual([7, 1, 4, 5, 8, 6, 3]);
    expect(waitingPlaces(orderTasks(newest))).toEqual(new Map([[1, 1], [4, 2], [5, 1], [8, 3]]));
  });

  it("names the first that wait on the overview, and counts the rest", () => {
    expect(atWork(newest).listed.map((t) => t.id)).toEqual([7, 1, 4]);
    expect(atWork(newest).more).toBe(2);
    // One more is listed rather than counted.
    expect(atWork(newest.slice(1))).toMatchObject({ more: 0 });
    expect(atWork(newest.slice(1)).listed).toHaveLength(4);
  });
});

// What can be taken back is done at once, and the snack bar that offers to take it back says that it is done.
describe("a task that can be taken back", () => {
  const ran = (status: TaskStatus) => ({ id: 9, operation: "unuse", sdk: "java", version: "", status, errorMessage: "no such SDK", environment: "local" }) as Task;

  async function queued() {
    const dismiss = vi.fn();
    vi.mocked(api).mockReset().mockResolvedValue({ id: 9 });
    vi.mocked(snack).mockReset().mockReturnValue(dismiss);
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", undo);
    expect(vi.mocked(snack).mock.lastCall!.slice(0, 2)).toEqual(["java has no global version now", "Undo"]);
    state.tasksLoaded = true;
    state.prevTasks = {};
    state.route = { page: "overview" };
    vi.mocked(snack).mockClear();
    return dismiss;
  }

  it("is not said done a second time once it ran", async () => {
    const dismiss = await queued();
    watchTasks([ran("succeeded")]);
    expect(snack).not.toHaveBeenCalled();
    expect(dismiss).not.toHaveBeenCalled();
  });

  it("takes the offer to undo it back where it failed, and says the failure", async () => {
    const dismiss = await queued();
    vi.mocked(dockSays).mockReturnValue(false);
    watchTasks([ran("failed")]);
    expect(dismiss).toHaveBeenCalled();
    expect(snack).toHaveBeenCalled();
  });

  it("waits for the computer's actual value when Undo is pressed", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9, takenReady: false }).mockResolvedValueOnce({
      id: 9, taken: "21", takenUnlink: true, takenReady: true, takenKnown: true,
    });
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", undo);
    const [, , onUndo] = vi.mocked(snack).mock.lastCall!;
    onUndo!();
    await vi.waitFor(() => expect(undo).toHaveBeenCalledWith(9, { kind: "known", version: "21", unlink: true }));
    expect(api).toHaveBeenNthCalledWith(2, "/api/tasks/9?wait=taken");
  });

  it("does not undo a value the computer could not read", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9 }).mockResolvedValueOnce({
      id: 9, takenReady: true, takenKnown: false,
    });
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", undo);
    const [, , onUndo] = vi.mocked(snack).mock.lastCall!;
    onUndo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Could not check it, so it was not undone."));
    expect(undo).not.toHaveBeenCalled();
  });

  it("does not restore when the computer read that there was no value", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9 }).mockResolvedValueOnce({
      id: 9, taken: "", takenReady: true, takenKnown: true,
    });
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", undo);
    const [, , onUndo] = vi.mocked(snack).mock.lastCall!;
    onUndo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("There was no value to restore."));
    expect(undo).not.toHaveBeenCalled();
  });

  it("keeps the previous fallback when an older computer has cleared the task", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9 }).mockRejectedValueOnce(new ApiError("missing", 404));
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", undo);
    vi.mocked(snack).mock.lastCall![2]!();
    await vi.waitFor(() => expect(undo).toHaveBeenCalledWith(9, { kind: "legacy" }));
  });

  it("does not fall back when a newer computer has cleared the task", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9, takenReady: false }).mockRejectedValueOnce(new ApiError("missing", 404));
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", undo);
    vi.mocked(snack).mock.lastCall![2]!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Could not check it, so it was not undone."));
    expect(undo).not.toHaveBeenCalled();
  });
});

describe("clearing the finished tasks", () => {
  // What the inventory of a computer says; an older vfox+ names no features.
  const computer = (features?: string[]) => ({ vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] }, features });

  /** Clears the finished tasks of a computer, and answers what the snack bar was given. */
  async function cleared(features?: string[]) {
    state.inventory = computer(features);
    vi.mocked(api).mockReset().mockResolvedValue({ cleared: true });
    vi.mocked(snack).mockReset();
    state.tasks = [task("succeeded"), { ...task("failed"), id: 2 }, { ...task("running"), id: 3 }];
    await clearFinished();
    expect(api).toHaveBeenCalledWith("/api/tasks/finished", { method: "DELETE" });
    state.tasks = [];
    state.inventory = null;
    return vi.mocked(snack).mock.lastCall!;
  }

  it("says how many were cleared, with Undo that gives them back", async () => {
    const [message, action, undo] = await cleared(["installCopy", "restoreClearedTasks"]);
    expect([message, action]).toEqual(["2 tasks cleared", "Undo"]);
    undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks/finished/restore", { method: "POST" }));
  });

  it("name the clearing that their Undo takes back, and say where another came since", async () => {
    state.inventory = computer(["restoreClearedTasks"]);
    vi.mocked(api).mockReset().mockResolvedValue({ cleared: true, clearing: 7 });
    vi.mocked(snack).mockReset();
    state.tasks = [task("succeeded")];
    await clearFinished();
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    vi.mocked(api).mockResolvedValue({ restored: 0 });
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("The tasks were cleared again since, so they could not be put back."));
    expect(api).toHaveBeenCalledWith("/api/tasks/finished/restore?clearing=7", { method: "POST" });
    state.tasks = [];
    state.inventory = null;
  });

  // A task that was cancelled while it ran is not cleared before its command has ended, which its finishedAt says.
  it("does not count a cancelled task whose command has not ended", async () => {
    state.inventory = computer(["restoreClearedTasks"]);
    vi.mocked(api).mockReset().mockResolvedValue({ cleared: true, clearing: 3 });
    vi.mocked(snack).mockReset();
    state.tasks = [task("succeeded"), { ...task("cancelled"), id: 2 }, { ...task("cancelled"), id: 3, finishedAt: "2026-12-11T09:00:00Z" }];
    await clearFinished();
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("2 tasks cleared");
    state.tasks = [];
    state.inventory = null;
  });

  // Another device had cleared them already: the page said that it had cleared them, and its Undo, which named no clearing,
  // gave back what that device cleared.
  it("says nothing, and offers no Undo, where nothing was cleared", async () => {
    state.inventory = computer(["restoreClearedTasks"]);
    vi.mocked(api).mockReset().mockResolvedValue({ cleared: true, clearing: 0 });
    vi.mocked(snack).mockReset();
    state.tasks = [task("succeeded")];
    await clearFinished();
    expect(snack).not.toHaveBeenCalled();
    state.tasks = [];
    state.inventory = null;
  });

  // An older vfox+ forgets them for good, and answered the Undo with "No such task."
  it("offers no Undo where the computer cannot give them back", async () => {
    const [message, action, undo] = await cleared();
    expect([message, action, undo]).toEqual(["2 tasks cleared", undefined, undefined]);
  });
});

describe("installing the versions that are missing", () => {
  const missing = [
    { sdk: "java", required: "21" },
    { sdk: "node", required: "22" },
    { sdk: "go", required: "1.22" },
  ];
  const posted = () => vi.mocked(api).mock.calls.filter(([path]) => path === "/api/tasks").map(([, init]) => JSON.parse(String(init?.body)).sdk);

  beforeEach(() => {
    vi.mocked(api).mockReset();
    vi.mocked(showError).mockReset();
    state.environment = "local";
    state.tasks = [];
  });

  it("asks for each, one by one", async () => {
    vi.mocked(api).mockResolvedValue({ id: 1 });
    await installVersions(missing);
    expect(posted()).toEqual(["java", "node", "go"]);
    expect(showError).not.toHaveBeenCalled();
  });

  it("leaves the rest where another environment is shown meanwhile, and says so", async () => {
    vi.mocked(api).mockImplementation(async () => {
      state.environment = "wsl:Ubuntu";
      return { id: 1 };
    });
    await installVersions(missing);
    expect(posted()).toEqual(["java"]);
    expect(showError).toHaveBeenCalledTimes(1);
    expect(showError).toHaveBeenCalledWith("You switched to another environment meanwhile, so the rest of this was left undone.");
  });

  it("stops at the first that the application refuses, and says its reason once", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("vfox is too old", 400));
    await installVersions(missing);
    expect(posted()).toEqual(["java"]);
    expect(vi.mocked(showError).mock.calls).toEqual([["vfox is too old"]]);
  });
});
