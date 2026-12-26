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
import { Counters, expectRollFrameByFrame, numbersIn, placesOf, rolls, spokenOf } from "./count-fake";
import { loadTasks, taskReadsSoFar } from "./data";
import { dockSays } from "./dock";
import { bound, drawn, FakePage } from "./fake-page";
import { setLang } from "./i18n";
import { setRenderer } from "./render";
import { forgetRows } from "./row-memory";
import { state } from "./state";
import { AFTERGLOW } from "./task-motion";
import { atEnd, atWork, clearFinished, dismissResults, endedIn, followLogs, installVersions, logScrolled, orderTasks, queued, queueTask, runTask, runUndoable, taskList, taskRow, toggleOutput, waitingPlaces, watchTasks, type Queued } from "./tasks";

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
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", "Global version of java", undo);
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
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", "Global version of java", undo);
    const [, , onUndo] = vi.mocked(snack).mock.lastCall!;
    onUndo!();
    await vi.waitFor(() => expect(undo).toHaveBeenCalledWith("local", 9, { kind: "known", version: "21", unlink: true }));
    expect(api).toHaveBeenNthCalledWith(2, "/api/tasks/9?wait=taken");
  });

  // The computer answers what the task took once the tasks before it are done, which takes as long as they do, and another environment may be
  // shown by then. What was pressed stays undone in no one's eyes: Undo goes on in the environment of the task (undo-environment.test.ts), or
  // says what it left, with the environment and what it was about.
  it.each([
    ["goes on in the environment of the task", { id: 9, taken: "21", takenReady: true, takenKnown: true }, []],
    ["says that it was not checked", { id: 9, takenReady: true, takenKnown: false }, [["Global version of java \u00b7 Could not check it, so it was not undone.", undefined, undefined, true, "local"]]],
    ["says that there was nothing to restore", { id: 9, taken: "", takenReady: true, takenKnown: true }, [["Global version of java \u00b7 There was no value to restore.", undefined, undefined, true, "local"]]],
  ])("%s where the environment is switched while the computer reads what the task took", async (_, taken, said) => {
    let read!: (task: unknown) => void;
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9, takenReady: false }).mockImplementationOnce(() => new Promise((resolve) => (read = resolve)));
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", "Global version of java", undo);
    vi.mocked(snack).mock.lastCall![2]!();
    vi.mocked(snack).mockClear();
    state.environments = { environments: [{ id: "local", kind: "local", name: "", running: true }, { id: "wsl:Ubuntu", kind: "wsl", name: "Ubuntu", running: true }], discovering: false };
    try {
      state.environment = "wsl:Ubuntu";
      read(taken);
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(vi.mocked(snack).mock.calls).toEqual(said);
      if (said.length) expect(undo).not.toHaveBeenCalled();
      else expect(undo).toHaveBeenCalledWith("local", 9, { kind: "known", version: "21", unlink: false });
    } finally {
      state.environment = "local";
      state.environments = null;
    }
  });

  it("does not undo a value the computer could not read", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9 }).mockResolvedValueOnce({
      id: 9, takenReady: true, takenKnown: false,
    });
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", "Global version of java", undo);
    const [, , onUndo] = vi.mocked(snack).mock.lastCall!;
    onUndo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of java \u00b7 Could not check it, so it was not undone.", undefined, undefined, true, "local"));
    expect(undo).not.toHaveBeenCalled();
  });

  it("does not restore when the computer read that there was no value", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9 }).mockResolvedValueOnce({
      id: 9, taken: "", takenReady: true, takenKnown: true,
    });
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", "Global version of java", undo);
    const [, , onUndo] = vi.mocked(snack).mock.lastCall!;
    onUndo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of java \u00b7 There was no value to restore.", undefined, undefined, true, "local"));
    expect(undo).not.toHaveBeenCalled();
  });

  it("keeps the previous fallback when an older computer has cleared the task", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9 }).mockRejectedValueOnce(new ApiError("missing", 404));
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", "Global version of java", undo);
    vi.mocked(snack).mock.lastCall![2]!();
    await vi.waitFor(() => expect(undo).toHaveBeenCalledWith("local", 9, { kind: "legacy" }));
  });

  it("does not fall back when a newer computer has cleared the task", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 9, takenReady: false }).mockRejectedValueOnce(new ApiError("missing", 404));
    vi.mocked(snack).mockReset();
    const undo = vi.fn();
    await runUndoable({ operation: "unuse", sdk: "java" }, "java has no global version now", "Global version of java", undo);
    vi.mocked(snack).mock.lastCall![2]!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of java \u00b7 Could not check it, so it was not undone.", undefined, undefined, true, "local"));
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
    // It names the environment that was left undone, the computer's own, also where the page has no list of others to tell it from.
    expect(showError).toHaveBeenCalledWith("This computer: You switched to another environment meanwhile, so the rest of this was left undone.");
  });

  it("stops at the first that the application refuses, and says its reason once", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("vfox is too old", 400));
    await installVersions(missing);
    expect(posted()).toEqual(["java"]);
    expect(vi.mocked(showError).mock.calls).toEqual([["vfox is too old"]]);
  });
});

// What a change that queued tasks waits for before it says what it did (groups.ts, plan.ts).
describe("the tasks of a change that was queued", () => {
  const listed = (id: number, status: TaskStatus, over: Partial<Task> = {}) => ({ ...task(status), id, ...over }) as Task;
  const ids = (list: Task[] | null) => list?.map((one) => one.id);
  const finished = "2026-12-11T17:00:00Z";
  // The change as the computer answered it, and the numbers of the reads of the list that were sent before the answer and after it.
  const change = (tasks = [3, 4]) => queued(tasks);
  const early = (one: Queued) => one.after;
  const late = (one: Queued) => one.after + 1;

  it("notes how many reads of the list had been sent when the computer answered", () => {
    expect(change().after).toBe(taskReadsSoFar());
    expect(change().seen.size).toBe(0);
    expect(change([5, 6]).tasks).toEqual([5, 6]);
  });

  it("are its own once each has been in a list and none runs or waits", () => {
    const one = change();
    expect(ids(endedIn(one, [listed(3, "succeeded"), listed(9, "running"), listed(4, "failed")], late(one)))).toEqual([3, 4]);
  });

  it("are given in the order that they were queued, whatever the order of the list", () => {
    const one = change();
    expect(ids(endedIn(one, [listed(4, "failed"), listed(3, "succeeded")], late(one)))).toEqual([3, 4]);
  });

  it("are waited for while a task runs, or waits", () => {
    const one = change();
    expect(endedIn(one, [listed(3, "succeeded"), listed(4, "running")], late(one))).toBeNull();
    expect(endedIn(one, [listed(3, "queued"), listed(4, "succeeded")], late(one))).toBeNull();
  });

  // A list that was asked for before the change was queued can be handled after the answer that queued it.
  it("are waited for while a task has been in no list, where the lists were asked for before the answer, and the lists that held some of them count together", () => {
    const one = change();
    expect(endedIn(one, [], early(one))).toBeNull();
    expect(endedIn(one, [listed(9, "succeeded")], early(one))).toBeNull();
    expect(endedIn(one, [listed(3, "succeeded")], early(one))).toBeNull();
    // The second is in this list, and the first, which ended, as the list before said.
    expect(ids(endedIn(one, [listed(4, "succeeded")], early(one)))).toEqual([3, 4]);
  });

  it("are waited for where the list that lacks a task was asked for with the answer too: the computer may not have queued it by then", () => {
    const one = change();
    expect(endedIn(one, [listed(3, "succeeded")], one.after)).toBeNull();
    expect(endedIn(one, [listed(3, "succeeded")], 0)).toBeNull();
  });

  // The computer keeps 50 tasks that have ended, and "Clear finished" takes them all: a task that ended between two lists is in none.
  it("are not waited for where a list that was asked for after the answer lacks a task that no list held: it ended and was forgotten", () => {
    const one = change();
    // A run that finishes and drops its first tasks between two reads: the first task is in no list, the second runs, and then ends.
    expect(endedIn(one, [listed(4, "running")], late(one))).toBeNull();
    expect(ids(endedIn(one, [listed(4, "succeeded")], late(one)))).toEqual([4]);
  });

  it("are all gone where the list that was asked for after the answer holds none: the change is over, and none is told as done", () => {
    const one = change();
    expect(endedIn(one, [], late(one))).toEqual([]);
    const another = change();
    expect(endedIn(another, [listed(9, "running")], late(another))).toEqual([]);
  });

  it("are given with the task that ended in a list and was cleared from the next, as the last list that held it says", () => {
    const one = change();
    // "Clear finished" empties the list of what ended: the first task was in the list when it had ended, and is not in the lists after.
    expect(endedIn(one, [listed(3, "succeeded"), listed(4, "running")], late(one))).toBeNull();
    expect(endedIn(one, [listed(4, "running")], late(one))).toBeNull();
    expect(ids(endedIn(one, [listed(4, "failed")], late(one)))).toEqual([3, 4]);
    expect(endedIn(one, [listed(4, "failed")], late(one))?.[0].status).toBe("succeeded");
  });

  it("are given without a task that a list held unfinished and the next lacks: it ended, and how is not known", () => {
    const one = change();
    expect(endedIn(one, [listed(3, "running"), listed(4, "running")], late(one))).toBeNull();
    expect(ids(endedIn(one, [listed(4, "succeeded")], late(one)))).toEqual([4]);
  });

  // The process of a task that was cancelled while it ran goes on until vfox has stopped it, which the computer says with finishedAt.
  it("are waited for while a task that was cancelled has not stopped, which is when the computer says that it finished", () => {
    const one = change();
    expect(endedIn(one, [listed(3, "succeeded"), listed(4, "cancelled")], late(one))).toBeNull();
    expect(ids(endedIn(one, [listed(3, "succeeded"), listed(4, "cancelled", { finishedAt: finished })], late(one)))).toEqual([3, 4]);
  });

  it("are waited for where the task that was cancelled and has not stopped was in an earlier list, too", () => {
    const one = change();
    expect(endedIn(one, [listed(3, "cancelled")], late(one))).toBeNull();
    // It is gone from the next, which the computer does for the tasks that have ended only: it has stopped by then.
    expect(ids(endedIn(one, [listed(4, "succeeded")], late(one)))).toEqual([4]);
  });

  it("are none where the change queued none", () => {
    expect(endedIn(change([]), [], 1)).toEqual([]);
    expect(endedIn(change([]), [listed(9, "running")], 1)).toEqual([]);
  });
});

// A short list of the tasks, as the overview has it, ends in a row that says how many more are queued than it lists ("3 more queued") and leads to all
// of them. Its number falls as the queue is worked off and rises as more are asked for, and it rolls among the words in the language of the page
// (count-text.ts): the row is named by its whole text, as when it was a string, and nothing runs at rest. The page has no DOM here: the template is
// read, and the counter is the one of motion.ts on a fake element that the test keeps, as lit-html keeps the nodes of a template that it renders again.
describe("the number of the tasks that are queued beyond a short list", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  const list = (more: number) => taskList([task("running")], "shortTasks", more);
  /** What the page draws inside the row that leads to all of the tasks: its mark, its text and its arrow. */
  const row = (more: number) => /data-more-queued @click=>([\s\S]*?)<\/button>/.exec(drawn(list(more)))?.[1];

  beforeEach(() => {
    vi.useFakeTimers();
    frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    setLang("en");
    forgetRows();
    counters = new Counters();
  });

  afterEach(() => {
    forgetRows();
    vi.runOnlyPendingTimers();
    // Nothing runs at rest, whatever rolled.
    expect(frames, "frames asked for").not.toHaveBeenCalled();
    expect(vi.getTimerCount(), "timers left running").toBe(0);
    vi.useRealTimers();
    vi.unstubAllGlobals();
    setLang("en");
  });

  it("is named by its whole text, with the number rolled among the words that are seen, in either language", () => {
    expect(row(3)).toContain('<b><span class="countspoken">3 more queued</span><span aria-hidden="true"><span class="countnum" 3></span> more queued</span></b>');
    setLang("zh");
    expect(row(3)).toContain('<b><span class="countspoken">另有 3 个排队</span><span aria-hidden="true">另有 <span class="countnum" 3></span> 个排队</span></b>');
  });

  it("is no row, and has no counter, where no more are queued than the list has", () => {
    expect(drawn(list(0))).not.toContain("data-more-queued");
    expect(numbersIn(list(0))).toEqual([]);
  });

  it("rolls the number as the queue is worked off and as more are asked for, in the one element that the page keeps", () => {
    const [host] = counters.draw(list(12));
    expect(spokenOf(host)).toBe("12");
    expect(rolls(host)).toBe(false);
    // One starts to run: 12 to 11, which changes the last place and leaves the first where it is.
    expect(counters.draw(list(11))[0]).toBe(host);
    expect(placesOf(host)).toEqual([
      { digit: "1", rolling: false, going: "" },
      { digit: "1", rolling: true, going: "2" },
    ]);
  });

  // The roll is held to its frames, a screen of 60 Hz at a time (count-fake.ts): the places that change set off from the right, the old digit goes
  // out and fades as the new one comes in, and what is left once it has been is the new number, with nothing that plays and no place that is clipped.
  it.each<[from: number, to: number]>([
    [12, 11],
    [9, 10],
    [100, 99],
  ])("rolls the number from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
    const [host] = counters.draw(list(from));
    expect(counters.draw(list(to))[0]).toBe(host);
    expectRollFrameByFrame(host, String(from), String(to));
    // What the row says is its whole text, in the new number, once it has been.
    expect(row(to)).toContain(`<span class="countspoken">${to} more queued</span>`);
  });

  it("plays nothing where the list is drawn again with the same number", () => {
    const [host] = counters.draw(list(4));
    counters.draw(list(4));
    counters.draw(list(4));
    expect(rolls(host)).toBe(false);
    expect(host.animations).toHaveLength(0);
  });

  it("is the new number at once for a person who asks for less motion", () => {
    const [host] = counters.draw(list(4));
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    counters.draw(list(3));
    expect(spokenOf(host)).toBe("3");
    expect(placesOf(host)).toEqual([{ digit: "3", rolling: false, going: "" }]);
    expect(host.animations).toHaveLength(0);
  });
});
