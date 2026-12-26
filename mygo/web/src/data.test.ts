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
import { api, ApiError, apiIn, type Notices } from "./api";
import { askNotices, isOldComputer, loadInventory, loadNotices, loadProjects, loadScene, loadTasks, noticeLine, onTasks, refreshAll, reloadConfigOf, reloadInstalled, reloadInstalledOf, reloadProjects, reloadProjectsOf, taskReadsSoFar, wasSuperseded } from "./data";
import { answerOf, asRead, project, system } from "./notice-fixtures";
import { noticesOf } from "./notices-model";
import type { Scene } from "./scene";
import { inOrder } from "./serial";
import { emptyNotices, forgetEnvironmentData, state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), apiIn: vi.fn(), showError: vi.fn() }));

const sceneOf = (task: number, nodes: string[] = []): Scene => ({
  pipeline: { queue: [], ended: [{ task, environment: "local", sdk: "java", version: "21", status: "failed" }] },
  map: { nodes: nodes.map((id) => ({ id, layer: 0, kind: "global", state: "ready", x: 0, z: 0 })), links: [] },
});

/** The answers that the application is asked for, which the test gives when it likes. */
function answers() {
  const asked: ((value: Scene | Error) => void)[] = [];
  vi.mocked(api).mockImplementation(
    () => new Promise((resolve, reject) => asked.push((value) => (value instanceof Error ? reject(value) : resolve(value)))),
  );
  return asked;
}

// The first read of the inventory that failed was said in a message of four seconds, after which every page spun for ever.
describe("reading the inventory", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
    forgetEnvironmentData();
  });

  it("keeps why it could not be read where nothing was read before, and forgets it once it is read", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("The computer did not answer in time.", 504, "timeout"));
    await loadInventory();
    expect([state.inventory, state.inventoryError]).toEqual([null, "The computer did not answer in time."]);
    vi.mocked(api).mockResolvedValue({ vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] } });
    await loadInventory();
    expect([state.inventory?.vfox.version, state.inventoryError]).toEqual(["1.1.1", ""]);
    vi.mocked(api).mockRejectedValue(new ApiError("connection lost", 0));
    await loadInventory();
    // What was read stays, and the pages go on showing it.
    expect([state.inventory?.vfox.version, state.inventoryError]).toEqual(["1.1.1", ""]);
  });
});

// Undo of a change writes only where the computer said just now what is there, which the reads answer.
describe("what a read answers", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
    forgetEnvironmentData();
  });

  it("is what it read, and nothing where it could not", async () => {
    const inventory = { vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] } };
    vi.mocked(api).mockResolvedValue(inventory);
    expect(await loadInventory()).toEqual(inventory);
    vi.mocked(api).mockRejectedValue(new ApiError("connection lost", 0));
    expect(await loadInventory()).toBeNull();
    expect(await reloadInstalled()).toBeNull();
    expect(await reloadProjects()).toBeNull();
    expect(await loadTasks()).toBeNull();
    vi.mocked(api).mockResolvedValue([]);
    expect(await loadTasks()).toEqual([]);
  });

  // The computer tells of what a refresh reads as it reads it, and the page reads again on that word, without asking for a refresh: that answer can
  // be back before the one of the refresh. The call that asked for the refresh was answered null then, so that the Undo that goes by it said that
  // nothing could be checked.
  it("is what the computer answered this call, also where a read that was sent after it was answered first and is the one that the page shows", async () => {
    const held: ((value: unknown) => void)[] = [];
    vi.mocked(api).mockImplementation((path: string) => (path === "/api/groups" ? Promise.resolve({ groups: [] }) : new Promise((resolve) => held.push(resolve))));
    const inventory = (version: string) => ({ vfox: { availability: "ready", version }, installed: { value: [] }, registry: { value: [] }, config: { value: [] } });
    const projects = (path: string) => ({ projects: [{ path, name: path, tools: [] }], suggestions: [] });
    for (const [refresh, plain, older, newer, shown] of [
      [reloadProjects, loadProjects, projects("/work/a"), projects("/work/b"), () => state.projects],
      [reloadInstalled, loadInventory, inventory("1.0.0"), inventory("1.1.1"), () => state.inventory],
    ] as const) {
      held.length = 0;
      const first = refresh();
      const second = plain();
      held[1](newer);
      expect(await second).toEqual(newer);
      held[0](older);
      expect(await first).toEqual(older);
      // The page keeps the answer of the read that was sent later.
      expect(shown()).toEqual(newer);
    }
  });

  // What a call answers is what an Undo writes over: where the later read failed, the page shows nothing as new as this answer, so that the call
  // answers nothing, as before.
  it("is nothing where a read that was sent after it failed first: the page shows nothing as new as its answer", async () => {
    const held: ((value: unknown) => void)[] = [];
    vi.mocked(api).mockImplementation(() => new Promise((resolve, reject) => held.push((value) => (value instanceof Error ? reject(value) : resolve(value)))));
    for (const [refresh, plain] of [
      [reloadProjects, loadProjects],
      [reloadInstalled, loadInventory],
    ] as const) {
      held.length = 0;
      const first = refresh();
      const second = plain();
      held[1](new ApiError("connection lost", 0));
      expect(await second).toBeNull();
      held[0]({ vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] }, projects: [], suggestions: [] });
      expect(await first).toBeNull();
    }
  });
});

// The reads were numbered across the environments, so that what was read of another one, or what became of it, counted against this one.
describe("which read of an environment is the later one", () => {
  const held: { path: string; answer: (value: unknown) => void }[] = [];
  const inventory = (version: string) => ({ vfox: { availability: "ready", version }, installed: { value: [] }, registry: { value: [] }, config: { value: [] } });
  const projects = (path: string) => ({ projects: [{ path, name: path, tools: [] }], suggestions: [] });
  /** Shows another environment, of which the page has nothing yet, as the switch of the environment does. */
  const show = (environment: string) => {
    state.environment = environment;
    forgetEnvironmentData();
  };

  beforeEach(() => {
    held.length = 0;
    const hold = (path: string) =>
      path === "/api/groups"
        ? Promise.resolve({ groups: [] })
        : new Promise((resolve, reject) => held.push({ path, answer: (value) => (value instanceof Error ? reject(value) : resolve(value)) }));
    vi.mocked(api).mockReset().mockImplementation(hold);
    vi.mocked(apiIn).mockReset().mockImplementation((_environment: string, path: string) => hold(path));
    show("local");
  });

  it.each([
    ["the inventory", reloadInstalled, loadInventory, inventory("1.0.0"), inventory("1.1.1"), () => state.inventory],
    ["the projects", reloadProjects, loadProjects, projects("/work/a"), projects("/work/b"), () => state.projects],
  ] as const)("is none of another environment: what was read of %s is taken where the page comes back before its answer", async (_, refresh, plain, mine, theirs, shown) => {
    const first = refresh();
    show("wsl:B");
    const other = plain();
    held[1].answer(theirs);
    await other;
    show("local");
    held[0].answer(mine);
    expect(await first).toEqual(mine);
    expect(shown()).toEqual(mine);
  });

  // A later read said what there is, and the page dropped it since: nothing that it shows is as new as the earlier answer, which is not what there is.
  it.each([
    ["the inventory", reloadInstalled, loadInventory, inventory("1.0.0"), inventory("1.1.1"), () => state.inventory],
    ["the projects", reloadProjects, loadProjects, projects("/work/a"), projects("/work/b"), () => state.projects],
  ] as const)("answers nothing of %s where a later read of the environment was answered and the page has dropped it since", async (_, refresh, plain, older, newer, shown) => {
    const first = refresh();
    const second = plain();
    held[1].answer(newer);
    await second;
    show("wsl:B");
    show("local");
    held[0].answer(older);
    expect(await first).toBeNull();
    expect(shown()).toBeNull();
  });

  // An Undo that goes on in the environment of its change reads it while the page shows another one, whose own is left alone.
  it.each([
    ["the inventory", reloadInstalledOf, inventory("1.1.1"), () => state.inventory, "/api/inventory?refresh=installed"],
    ["the configuration", reloadConfigOf, inventory("1.1.1"), () => state.inventory, "/api/inventory?refresh=config"],
    ["the projects", reloadProjectsOf, projects("/work/a"), () => state.projects, "/api/projects?refresh=true"],
  ] as const)("is given of %s where the page shows another environment than the one that is named, and none of it is shown", async (_, read, value, shown, path) => {
    const first = read("wsl:A");
    held[0].answer(value);
    expect(await first).toEqual(value);
    expect(shown()).toBeNull();
    expect(vi.mocked(apiIn).mock.calls).toEqual([["wsl:A", path]]);
  });

  it.each([
    ["the inventory", reloadInstalledOf, loadInventory, inventory("1.0.0"), inventory("1.1.1")],
    ["the projects", reloadProjectsOf, loadProjects, projects("/work/a"), projects("/work/b")],
  ] as const)("answers nothing of %s of a named environment where a later read of it was answered and the page shows another by then", async (_, read, plain, older, newer) => {
    show("wsl:A");
    const first = read("wsl:A");
    const second = plain();
    held[1].answer(newer);
    await second;
    show("local");
    held[0].answer(older);
    expect(await first).toBeNull();
  });

  // The Undo of a change of a group reads the projects of the environment of the change, which failed where those of another one did meanwhile.
  it("is none that failed of another environment: the projects of the one that is named are what was read", async () => {
    const first = reloadProjectsOf("local");
    show("wsl:B");
    const other = loadProjects();
    held[1].answer(new ApiError("connection lost", 0));
    await other;
    show("local");
    held[0].answer(projects("/work/a"));
    expect(await first).toEqual(projects("/work/a"));
    expect(state.projects).toEqual(projects("/work/a"));
  });
});

// What a terminal did is in none of what the page holds: the reads that Undo goes by ask the computer to ask vfox again, and not
// for what it kept.
// The reads of the list of the tasks are numbered as they are sent, which is how a change that queued tasks tells the lists that were asked for
// after the computer answered it, which hold every task that is not gone, from those that were asked for before it and are handled after it
// (tasks.ts: endedIn).
describe("the numbers of the reads of the tasks", () => {
  const heard: [read: number, tasks: number][] = [];
  onTasks((tasks, read) => void heard.push([read, tasks.length]));

  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
  });

  it("go up by one with each read that is sent, and come to the listeners with the list that the read gave", async () => {
    vi.mocked(api).mockResolvedValue([{ id: 1 }, { id: 2 }]);
    const start = taskReadsSoFar();
    const before = heard.length;
    await loadTasks();
    expect(taskReadsSoFar()).toBe(start + 1);
    await loadTasks();
    expect(taskReadsSoFar()).toBe(start + 2);
    expect(heard.slice(before)).toEqual([
      [start + 1, 2],
      [start + 2, 2],
    ]);
  });

  it("number a read that waited for the one under way when it is sent and not when it is asked for, so that the answer of a change that comes meanwhile is before it", async () => {
    const answered: ((tasks: unknown[]) => void)[] = [];
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => answered.push(resolve as (tasks: unknown[]) => void)));
    const start = taskReadsSoFar();
    const before = heard.length;
    const reading = loadTasks();
    expect(taskReadsSoFar()).toBe(start + 1);
    // Asked for while the first is under way: it is sent when that one is answered, and has no number before.
    void loadTasks();
    expect(taskReadsSoFar()).toBe(start + 1);
    answered[0]([]);
    await vi.waitFor(() => expect(answered).toHaveLength(2));
    expect(taskReadsSoFar()).toBe(start + 2);
    answered[1]([{ id: 1 }]);
    await reading;
    expect(heard.slice(before)).toEqual([
      [start + 1, 0],
      [start + 2, 1],
    ]);
  });

  it("number a read that failed too, which no list comes of", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("connection lost", 0));
    const start = taskReadsSoFar();
    const before = heard.length;
    expect(await loadTasks()).toBeNull();
    // The read was sent, and so numbered, and no list came of it.
    expect(taskReadsSoFar()).toBe(start + 1);
    expect(heard.length).toBe(before);
  });
});

describe("what Undo goes by", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
    forgetEnvironmentData();
  });

  it("asks the computer to read the installed versions, the configuration and the projects anew, and the tasks", async () => {
    vi.mocked(api).mockResolvedValue({ vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] }, projects: [], suggestions: [] });
    vi.mocked(apiIn).mockReset().mockImplementation((_environment: string, path: string) => api(path));
    await loadTasks();
    await reloadInstalledOf("local");
    await reloadConfigOf("local");
    await reloadProjectsOf("local");
    expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual(["/api/tasks", "/api/inventory?refresh=installed", "/api/inventory?refresh=config", "/api/projects?refresh=true", "/api/groups"]);
  });
});

describe("reading the scene", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
    forgetEnvironmentData();
    state.pipeline = null;
    state.doing = null;
    state.picture = null;
  });

  it("keeps the conveyor, which is that of every environment, and the map of the one that is shown", async () => {
    const asked = answers();
    const loading = loadScene();
    asked[0](sceneOf(1, ["global"]));
    await loading;
    expect([state.scene?.map.nodes.length, state.pipeline?.ended[0].task, state.sceneFailed]).toEqual([1, 1, false]);
    forgetEnvironmentData();
    expect([state.scene, state.pipeline?.ended[0].task]).toEqual([null, 1]);
  });

  // The picture of the overview is chosen by the family of the task that it shows (family.ts), made once as the scene is read, so that
  // what draws it is not given a new pipeline each time that the page is drawn.
  it("makes the picture of the overview of what the computer says, the conveyor where it says only the installations", async () => {
    const asked = answers();
    let loading = loadScene();
    asked[0](sceneOf(1));
    await loading;
    expect([state.doing, state.picture?.family, state.picture?.pipeline.ended[0].task]).toEqual([null, "install", 1]);
    // Another kind of task that ended after the installation: the picture of its family, which holds its own parcels only.
    const moved = { task: 3, environment: "local", sdk: "", version: "", operation: "migrate", target: "/data/sdks", status: "succeeded" } as const;
    loading = loadScene();
    asked[1]({ ...sceneOf(1), doing: { queue: [], ended: [moved] } });
    await loading;
    expect([state.doing?.ended[0].task, state.picture?.family, state.picture?.pipeline.ended.map((parcel) => parcel.task)]).toEqual([3, "migrate", [3]]);
    // The map and the conveyor of the installations are what they were: the installations only.
    expect([state.pipeline?.ended.map((parcel) => parcel.task), state.scene?.pipeline.ended.length]).toEqual([[1], 1]);
    // The tasks of the other functions that were there and are gone: the conveyor again.
    loading = loadScene();
    asked[2](sceneOf(1));
    await loading;
    expect([state.doing, state.picture?.family]).toEqual([null, "install"]);
  });

  it("reads another environment at once, and drops the answer about the one that is shown no longer", async () => {
    const asked = answers();
    const slow = loadScene();
    state.environment = "container:abc";
    const loading = loadScene();
    // The answer about the last environment, which may take minutes, is not waited for.
    expect(asked).toHaveLength(2);
    asked[1](sceneOf(2));
    await loading;
    expect(state.scene?.pipeline.ended[0].task).toBe(2);
    asked[0](sceneOf(1));
    await slow;
    expect(state.scene?.pipeline.ended[0].task).toBe(2);
    expect(asked).toHaveLength(2);
  });

  it("reads again what changed while it read", async () => {
    const asked = answers();
    const first = loadScene();
    const second = loadScene();
    expect(asked).toHaveLength(1);
    asked[0](sceneOf(1));
    await vi.waitFor(() => expect(asked).toHaveLength(2));
    asked[1](sceneOf(2));
    await Promise.all([first, second]);
    expect(state.scene?.pipeline.ended[0].task).toBe(2);
  });

  it("keeps what it read before where it cannot be read, and says so", async () => {
    const asked = answers();
    let loading = loadScene();
    asked[0](sceneOf(1));
    await loading;
    loading = loadScene();
    asked[1](new Error("no such route"));
    await loading;
    expect([state.scene?.pipeline.ended[0].task, state.sceneFailed]).toEqual([1, true]);
  });
});

// What the computer answers when it is asked for the notices, which a test gives when it likes.
function noticeAnswers() {
  const asked: { path: string; answer: (value: Notices | Error) => void }[] = [];
  vi.mocked(api).mockImplementation(
    (path: string) =>
      new Promise((resolve, reject) => asked.push({ path, answer: (value) => (value instanceof Error ? reject(value) : resolve(value)) })),
  );
  return asked;
}

// A request is made once the turn of its line comes, which is a moment after it was asked for.
const asking = (asked: unknown[], count: number) => vi.waitFor(() => expect(asked).toHaveLength(count));

describe("reading the notices", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
    forgetEnvironmentData();
  });

  it("keeps what the computer says, as it orders them, and says that it was read", async () => {
    const asked = noticeAnswers();
    const loading = loadNotices();
    expect(state.notices.loading).toBe(true);
    await asking(asked, 1);
    expect(asked.map((one) => one.path)).toEqual(["/api/notices"]);
    asked[0].answer(answerOf([project("shop"), asRead(project("old"))]));
    await loading;
    expect(state.notices).toMatchObject({ loading: false, error: "", old: false });
    expect(noticesOf(state.notices)?.map((n) => n.name)).toEqual(["shop", "old"]);
  });

  it("keeps a list where the computer sent none", async () => {
    const asked = noticeAnswers();
    const loading = loadNotices();
    await asking(asked, 1);
    asked[0].answer({ notices: null, unread: 0, changed: null } as never);
    await loading;
    expect(noticesOf(state.notices)).toEqual([]);
  });

  it("says why it could not, and keeps what it read before", async () => {
    const asked = noticeAnswers();
    let loading = loadNotices();
    await asking(asked, 1);
    asked[0].answer(answerOf([project("shop")]));
    await loading;
    loading = loadNotices();
    await asking(asked, 2);
    asked[1].answer(new ApiError("The notices are broken.", 500, "serverFailed"));
    await loading;
    expect(state.notices.error).toBe("The notices are broken.");
    expect(noticesOf(state.notices)).toHaveLength(1);
    // And is rid of the error once the computer answers again.
    loading = loadNotices();
    await asking(asked, 3);
    asked[2].answer(answerOf([]));
    await loading;
    expect([state.notices.error, noticesOf(state.notices)]).toEqual(["", []]);
  });

  it("says that the computer is old where it has no such route, and no more once it has", async () => {
    const asked = noticeAnswers();
    let loading = loadNotices();
    await asking(asked, 1);
    asked[0].answer(new ApiError("No such endpoint.", 404, "noSuchEndpoint"));
    await loading;
    expect(state.notices).toMatchObject({ old: true, error: "", confirmed: null });
    loading = loadNotices();
    await asking(asked, 2);
    asked[1].answer(answerOf([system()]));
    await loading;
    expect(state.notices.old).toBe(false);
    expect(noticesOf(state.notices)).toHaveLength(1);
  });

  it("knows an old computer by a route that is not there, and not by an environment that is not", () => {
    expect(isOldComputer(new ApiError("No such endpoint.", 404, "noSuchEndpoint"))).toBe(true);
    // A proxy that answers 404 in plain words, as an application that is older than the codes of its refusals does.
    expect(isOldComputer(new ApiError("404 page not found", 404))).toBe(true);
    expect(isOldComputer(new ApiError("No such environment.", 404, "noSuchEnvironment"))).toBe(false);
    expect(isOldComputer(new ApiError("Request failed (500).", 500))).toBe(false);
    expect(isOldComputer(new ApiError("The connection was lost.", 0))).toBe(false);
    expect(isOldComputer(new Error("404"))).toBe(false);
  });

  it("drops the request about an environment that is not shown by the time of its turn, and reads the one that is", async () => {
    // Something is asked of the computer, and the read waits behind it: the person chooses another environment meanwhile.
    let release!: () => void;
    const blocker = inOrder(noticeLine("local"), () => new Promise<void>((resolve) => (release = resolve)));
    const asked = noticeAnswers();
    const waiting = loadNotices();
    state.environment = "container:abc";
    forgetEnvironmentData();
    // The other environment has its own line, and is asked at once.
    const loading = loadNotices();
    await asking(asked, 1);
    asked[0].answer(answerOf([project("box")]));
    await loading;
    expect(noticesOf(state.notices)?.map((n) => n.name)).toEqual(["box"]);
    release();
    await blocker;
    await waiting;
    // The read of the first was never made: the computer was not asked for the notices of an environment that is gone from the page.
    expect(asked).toHaveLength(1);
    expect(noticesOf(state.notices)?.map((n) => n.name)).toEqual(["box"]);
  });

  it("drops an answer that comes after the environment was forgotten, or its errors", async () => {
    const asked = noticeAnswers();
    const loading = loadNotices();
    await asking(asked, 1);
    const before = state.notices;
    forgetEnvironmentData();
    asked[0].answer(answerOf([project("shop")]));
    await loading;
    expect(before.confirmed).toBeNull();
    expect(state.notices).toEqual(emptyNotices());
    const failing = loadNotices();
    await asking(asked, 2);
    forgetEnvironmentData();
    asked[1].answer(new ApiError("no", 500));
    await failing;
    expect(state.notices.error).toBe("");
  });

  it("reads again what changed while it read", async () => {
    const asked = noticeAnswers();
    const first = loadNotices();
    const second = loadNotices();
    await asking(asked, 1);
    asked[0].answer(answerOf([project("one")]));
    await asking(asked, 2);
    asked[1].answer(answerOf([project("one"), project("two")]));
    await Promise.all([first, second]);
    expect(noticesOf(state.notices)).toHaveLength(2);
  });

  it("waits its turn behind a request that was asked before it, as an answer is not older than a mark", async () => {
    let finish!: () => void;
    const mark = inOrder(noticeLine("local"), () => new Promise<void>((resolve) => (finish = resolve)));
    const asked = noticeAnswers();
    const loading = loadNotices();
    await new Promise((resolve) => setTimeout(resolve, 10));
    expect(asked).toHaveLength(0);
    finish();
    await mark;
    await asking(asked, 1);
    asked[0].answer(answerOf([]));
    await loading;
  });
});

describe("a request about the notices", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
    forgetEnvironmentData();
  });

  it("is made once its turn comes, if the environment is still shown, and says what the computer answered", async () => {
    vi.mocked(api).mockResolvedValue(answerOf([project("a")]));
    const answer = await askNotices("local", () => api("/api/notices") as Promise<Notices>);
    expect(answer.notices).toHaveLength(1);
    expect(answer.unread).toBe(1);
  });

  it("is not made for an environment that is not shown any more, and says so", async () => {
    const request = vi.fn();
    state.environment = "container:abc";
    const refused = await askNotices("local", request).catch((error) => error);
    expect(request).not.toHaveBeenCalled();
    expect(wasSuperseded(refused)).toBe(true);
    expect(wasSuperseded(new Error("no"))).toBe(false);
  });

  // A mark is what the person asked for: its request names its environment, so that it is made there.
  it("is made for a mark also where its environment is not shown any more", async () => {
    const request = vi.fn(async () => answerOf([project("a")]));
    state.environment = "container:abc";
    expect((await askNotices("local", request, true)).unread).toBe(1);
    expect(request).toHaveBeenCalledTimes(1);
  });

  it("is said to be of the environment that it is for", () => {
    expect(noticeLine("local")).not.toBe(noticeLine("container:abc"));
  });
});

describe("reading everything again", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
    forgetEnvironmentData();
  });

  it("reads the notices with the rest, so that the badge of the navigation is true from any page", async () => {
    const paths: string[] = [];
    vi.mocked(api).mockImplementation(async (path: string) => {
      paths.push(path);
      if (path === "/api/notices") return answerOf([project("shop")]);
      throw new ApiError("not in this test", 500);
    });
    await refreshAll();
    expect(paths).toContain("/api/notices");
    expect(noticesOf(state.notices)).toHaveLength(1);
  });
});
