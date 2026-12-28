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

import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { api, apiIn, ApiError, messageOf, refused, showError, snack, type Group, type Task } from "./api";
import { Counters, expectInPlaceAtOnce, expectRollFrameByFrame, numbersIn, placesOf, rolls, spokenOf } from "./count-fake";
import { drawn } from "./fake-page";
import { changing, createGroup, deleteGroup, groupMenuItems, groupOfProject, groupSection, groupSummary, joinGroup, leaveGroup, problemText, useInGroup } from "./groups";
import { loadTasks, reloadProjectsOf, taskReadsSoFar } from "./data";
import { setLang, t } from "./i18n";
import { navigate } from "./router";
import { forgetRows } from "./row-memory";
import { state } from "./state";
import { queueTask } from "./tasks";

const heard = vi.hoisted(() => ({ listener: (_tasks: never[], _read: number) => {} }));
/** Hands the page a list of the tasks, which was asked for after the computer answered what the test queued, unless `read` says which read it was. */
const taskListener = (tasks: Task[], read = taskReadsSoFar() + 1) => heard.listener(tasks as never[], read);

vi.mock("./api", async (original) => {
  const api = vi.fn();
  // What is asked about an environment that is named is asked of `api` too, so that what the computer answers is told in one place.
  return { ...(await original<typeof import("./api")>()), api, apiIn: vi.fn(async (_environment: string, path: string, opts?: RequestInit) => api(path, opts)), snack: vi.fn(() => vi.fn()), showError: vi.fn() };
});
vi.mock("./data", async (original) => ({
  ...(await original<typeof import("./data")>()),
  loadGroups: vi.fn(async () => null),
  loadTasks: vi.fn(async () => null),
  reloadProjects: vi.fn(async () => state.projects),
  reloadProjectsOf: vi.fn(async () => state.projects),
  onTasks: (listener: (tasks: Task[], read: number) => void) => void (heard.listener = listener),
}));
vi.mock("./tasks", async (original) => ({ ...(await original<typeof import("./tasks")>()), queueTask: vi.fn(async () => null), cancelTask: vi.fn() }));
vi.mock("./router", async (original) => ({ ...(await original<typeof import("./router")>()), navigate: vi.fn() }));


const web: Group = { name: "web", projects: [{ path: "/work/a", name: "a" }, { path: "/work/b", name: "b", problem: "missing" }], versions: { node: "22" } };
const answer = (groups: Group[]) => vi.mocked(api).mockResolvedValue({ groups });
const undoOf = () => vi.mocked(snack).mock.lastCall![2] as () => void;

beforeEach(() => {
  setLang("en");
  vi.mocked(api).mockReset();
  vi.mocked(snack).mockClear();
  vi.mocked(showError).mockReset();
  vi.mocked(queueTask).mockClear();
  vi.mocked(apiIn).mockClear();
  vi.mocked(reloadProjectsOf).mockClear();
  vi.mocked(navigate).mockClear();
  state.groups = [web];
  state.projects = { projects: [], suggestions: [] };
});

describe("what the page says of a group", () => {
  it("names the group of a project, its projects and the versions that it keeps, and why a project cannot take them", () => {
    expect(groupOfProject("/work/a")).toBe("web");
    expect(groupOfProject("/work/c")).toBe("");
    expect(groupSummary(web)).toBe("2 projects · node 22");
    expect(problemText(web.projects[1])).toBe("The folder is missing.");
    expect(problemText(web.projects[0])).toBe("");
  });

  // The versions that a group keeps are a list of the line, which each language joins in its own way, as the desktop does.
  it.each([
    ["en", "2 projects · java 21, node 22"],
    ["zh", "2 个项目 · java 21、node 22"],
  ] as const)("joins the versions that it keeps as the language joins a list, in the order of their plugins (%s)", (language, summary) => {
    setLang(language);
    expect(groupSummary({ ...web, versions: { node: "22", java: "21" } })).toBe(summary);
  });

  it("is listed under the projects, and not at all where there are none", () => {
    expect(drawn(groupSection())).toContain("2 projects · node 22");
    // A page that is shown with none: the section that was there folds away where the last group goes (groups-fold.test.ts).
    forgetRows();
    state.groups = [];
    expect(drawn(groupSection())).toBe("");
  });

  it("offers each project to join the other groups, to leave its own, and to make one", () => {
    state.groups = [web, { name: "api", projects: [], versions: {} }];
    expect(groupMenuItems("/work/a").map((item) => item.label)).toEqual(["Add to group api", "Leave group web", "New group"]);
    expect(groupMenuItems("/work/c").map((item) => item.label)).toEqual(["Add to group web", "Add to group api", "New group"]);
  });
});

// The number of the projects of a group, in its row, says its words whole for assistive technology and rolls among the words as projects join the
// group and leave it (count-text.ts), as the row of a group on the desktop does. The versions that the group keeps are no part of the count: they are
// drawn after it as they stand, and the label of the row, which the pages that drive this one read, is the whole line as it was. The page has no DOM
// here: the template is read, and the counters are those of motion.ts on fake elements that the test keeps, as lit-html keeps the nodes of a template
// that it renders again.
describe("the count of the projects in the row of a group", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  const members = (count: number) => Array.from({ length: count }, (_, at) => ({ path: "/work/p" + at, name: "p" + at }));
  const kept = (count: number, versions: Record<string, string> = { node: "22" }, name = "web"): Group => ({ name, projects: members(count), versions });
  const show = (...groups: Group[]) => {
    state.groups = groups;
  };
  const draw = () => counters.draw(groupSection());

  beforeEach(() => {
    vi.useFakeTimers();
    frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    counters = new Counters();
    forgetRows();
  });

  afterEach(() => {
    // The rows that go are kept for the fold that takes them away, which has a timer of its own (row-memory.ts): that is no count.
    forgetRows();
    vi.runOnlyPendingTimers();
    // Nothing runs at rest, whatever rolled.
    expect(frames, "frames asked for").not.toHaveBeenCalled();
    expect(vi.getTimerCount(), "timers left running").toBe(0);
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("says its words whole in the line of the row, in a text that is not seen, with the number rolled among the words that are seen and the versions after them as they stand", () => {
    show(kept(2));
    expect(drawn(groupSection())).toContain(
      '<span class="muted t-body"><span class="countspoken">2 projects</span><span aria-hidden="true"><span class="countnum" 2></span> projects</span> · node 22</span>',
    );
    expect(numbersIn(groupSection())).toEqual(["2"]);
    forgetRows();
    show(kept(1));
    expect(drawn(groupSection())).toContain('<span class="countspoken">1 project</span><span aria-hidden="true"><span class="countnum" 1></span> project</span> · node 22</span>');
  });

  it("says them in the language of the page, with the words of the language around its number", () => {
    setLang("zh");
    show(kept(3));
    expect(drawn(groupSection())).toContain(
      '<span class="countspoken">3 个项目</span><span aria-hidden="true"><span class="countnum" 3></span> 个项目</span> · node 22</span>',
    );
  });

  it("has no versions after the count where the group keeps none, and a count of none where it holds no project", () => {
    show(kept(2, {}));
    expect(drawn(groupSection())).toContain('<span class="muted t-body"><span class="countspoken">2 projects</span><span aria-hidden="true"><span class="countnum" 2></span> projects</span></span>');
    forgetRows();
    show(kept(0, { node: "22" }));
    expect(drawn(groupSection())).toContain('<span class="countspoken">0 projects</span><span aria-hidden="true"><span class="countnum" 0></span> projects</span> · node 22</span>');
  });

  it("keeps the whole line in the label of the row, which names the button that opens the group, as the pages that drive this one read it", () => {
    show(kept(2));
    expect(drawn(groupSection())).toContain("aria-label=web, 2 projects · node 22");
    expect(groupSummary(kept(2))).toBe("2 projects · node 22");
    expect(groupSummary(kept(1, {}))).toBe("1 project");
    expect(groupSummary(kept(3, { node: "22", java: "21" }))).toBe("3 projects · java 21, node 22");
    setLang("zh");
    expect(groupSummary(kept(2))).toBe("2 个项目 · node 22");
  });

  // The roll is held to its frames, a screen of 60 Hz at a time (count-fake.ts): the places that change set off from the right, the old digit goes out
  // and fades as the new one comes in, and once it has been the new number is what shows and is said, with nothing that plays and no place that is clipped.
  it.each<[from: number, to: number]>([
    [2, 3],
    [9, 10],
    [10, 9],
    [2, 1],
    [1, 2],
  ])("rolls the number from %i to %i frame after frame as projects join the group and leave it, and rests with the new number and nothing that plays", (from, to) => {
    show(kept(from));
    const [host] = draw();
    show(kept(to));
    expect(draw()[0]).toBe(host);
    expectRollFrameByFrame(host, String(from), String(to));
    expect(drawn(groupSection())).toContain(`<span class="countspoken">${to} ${to === 1 ? "project" : "projects"}</span>`);
  });

  it("rolls the number of the group that gains a project, and leaves the number of the other where it is", () => {
    show(kept(2), kept(4, { java: "21" }, "api"));
    const [web, api] = draw();
    expect([spokenOf(web), spokenOf(api)]).toEqual(["2", "4"]);
    show(kept(3), kept(4, { java: "21" }, "api"));
    expect(draw()).toEqual([web, api]);
    expect(placesOf(web)).toEqual([{ digit: "3", rolling: true, going: "2" }]);
    expect(rolls(api)).toBe(false);
    expect(api.animations).toHaveLength(0);
  });

  it("plays nothing where the versions that the group keeps change and its projects stay, and shows the new versions as they are", () => {
    show(kept(3, { node: "22" }));
    const [host] = draw();
    show(kept(3, { node: "24", java: "21" }));
    expect(draw()[0]).toBe(host);
    expect(rolls(host)).toBe(false);
    expect(host.animations).toHaveLength(0);
    expect(drawn(groupSection())).toContain("</span> · java 21, node 24</span>");
  });

  it("plays nothing where the page is drawn again with the same number", () => {
    show(kept(3));
    const [host] = draw();
    draw();
    draw();
    expect(rolls(host)).toBe(false);
    expect(host.animations).toHaveLength(0);
  });

  it("is the new number at once for a person who asks for less motion, with nothing that plays", () => {
    show(kept(9));
    const [host] = draw();
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    show(kept(10));
    draw();
    expectInPlaceAtOnce(host, "10");
    show(kept(9));
    draw();
    expectInPlaceAtOnce(host, "9");
  });
});

describe("changing the groups", () => {
  it("makes a group, and says in the words of the page why the computer refused", async () => {
    answer([web]);
    expect(await createGroup("web")).toBeNull();
    expect(api).toHaveBeenCalledWith("/api/groups", { method: "POST", body: JSON.stringify({ name: "web" }) });
    vi.mocked(api).mockRejectedValue(new ApiError("Another group has this name.", 409, "groupNameTaken"));
    expect(await createGroup("web")).toBe("Another group has this name.");
  });

  it("puts a project in a group, which Undo takes out of it again", async () => {
    answer([web]);
    await joinGroup("web", "/work/c");
    expect(api).toHaveBeenCalledWith("/api/groups/members", { method: "PUT", body: JSON.stringify({ name: "web", path: "/work/c" }) });
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("c joined web.");
    vi.mocked(api).mockClear();
    undoOf()();
    expect(api).toHaveBeenCalledWith("/api/groups/members?path=%2Fwork%2Fc", { method: "DELETE" });
  });

  it("moves a project from its group, which Undo puts back", async () => {
    answer([web]);
    await joinGroup("api", "/work/a");
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("a moved from web to api.");
    vi.mocked(api).mockClear();
    undoOf()();
    expect(api).toHaveBeenCalledWith("/api/groups/members", { method: "PUT", body: JSON.stringify({ name: "web", path: "/work/a" }) });
  });

  it("takes a project out of its group, which Undo puts back", async () => {
    answer([]);
    await leaveGroup("/work/a");
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("a left web.");
    vi.mocked(api).mockClear();
    undoOf()();
    expect(api).toHaveBeenCalledWith("/api/groups/members", { method: "PUT", body: JSON.stringify({ name: "web", path: "/work/a" }) });
  });

  it("forgets a group at once, which Undo puts back whole: projects, versions and place", async () => {
    answer([]);
    await deleteGroup("web");
    expect(api).toHaveBeenCalledWith("/api/groups?name=web", { method: "DELETE" });
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("Deleted group web.");
    vi.mocked(api).mockClear().mockResolvedValue({ groups: [web] });
    undoOf()();
    await vi.waitFor(() => expect(api).toHaveBeenCalledTimes(1));
    const [path, init] = vi.mocked(api).mock.calls[0];
    expect(path).toBe("/api/groups");
    expect(init?.method).toBe("POST");
    expect(JSON.parse(init!.body as string)).toEqual({ name: "web", projects: ["/work/a", "/work/b"], versions: web.versions, index: 0 });
  });

  const changes = [
    ["a project leaves its group", () => leaveGroup("/work/a")],
    ["a project joins a group", () => joinGroup("web", "/work/c")],
    ["a group is forgotten", () => deleteGroup("web")],
  ] as const;

  // An answer that comes after the person switched to another environment is offered to be taken back all the same, of the environment of the change.
  it.each(changes)("offers the Undo all the same where the environment is switched while %s", async (_, change) => {
    const shown = state.environment;
    vi.mocked(api).mockImplementationOnce(async () => ((state.environment = "elsewhere"), { groups: [] }));
    try {
      await change();
      expect(vi.mocked(snack).mock.lastCall!.slice(1)).toEqual([t("actionUndo"), expect.any(Function), false, shown]);
    } finally {
      state.environment = shown;
    }
  });

  it.each(changes)("has Undo ask the environment of the change, whatever the page shows, where %s", async (_, change) => {
    const shown = state.environment;
    answer([]);
    await change();
    const undo = undoOf();
    vi.mocked(apiIn).mockClear();
    try {
      state.environment = "elsewhere";
      undo();
      expect(vi.mocked(apiIn).mock.calls.map(([environment]) => environment)).toEqual([shown]);
    } finally {
      state.environment = shown;
    }
  });

  // Forgets the group, as the computer answers with the groups that are left, presses Undo, and gives the request that it makes.
  const putBack = async (name: string, left: Group[]): Promise<Record<string, unknown>> => {
    answer(left);
    await deleteGroup(name);
    vi.mocked(api).mockClear().mockResolvedValue({ groups: [] });
    undoOf()();
    await vi.waitFor(() => expect(api).toHaveBeenCalledTimes(1));
    const [path, init] = vi.mocked(api).mock.calls[0];
    expect(path).toBe("/api/groups");
    expect(init?.method).toBe("POST");
    return JSON.parse(init!.body as string) as Record<string, unknown>;
  };
  const other = (name: string): Group => ({ name, projects: [], versions: {} });

  it("puts back a group that was first and held nothing by its place, 0, which is all that says that it is put back", async () => {
    state.groups = [other("empty"), web];
    const request = await putBack("empty", [web]);
    // No project and no version: the computer tells a group that is put back from one that is made by the place alone, and it is
    // there, in the request, although it is 0.
    expect(request).toHaveProperty("index", 0);
    expect(request).toEqual({ name: "empty", projects: [], versions: {}, index: 0 });
  });

  it("puts back a group where it was among the others: first, in the middle and last", async () => {
    const [first, last] = [other("first"), other("last")];
    for (const [places, index] of [
      [[web, first, last], 0],
      [[first, web, last], 1],
      [[first, last, web], 2],
    ] as const) {
      state.groups = [...places];
      const request = await putBack("web", places.filter((one) => one !== web));
      expect(request).toEqual({ name: "web", projects: ["/work/a", "/work/b"], versions: web.versions, index });
    }
  });

  it("puts back a group that the page did not know last, and not first, which is what a place of 0 says", async () => {
    state.groups = [web];
    expect(await putBack("ghost", [web])).toEqual({ name: "ghost", projects: [], versions: {}, index: 1 });
  });

  // The computer makes a change of the groups and cannot write the settings that say so (500 settingsNotSaved, pair/groups.go): the page said the
  // error as of a change that was refused, offered nothing, and held the groups as they were, while the computer held the change. It is said, and
  // the page goes on as for a change that was saved, as the desktop does (mygo/ui/groups.go).
  const unsavedWords = "vfox+ made the change and could not save the settings.";
  /** Has the computer make every change that is asked of it and not save it, and answer `now` as the groups that it holds. */
  const notSaved = (now: Group[] | null) =>
    vi.mocked(api).mockImplementation(async (_path: string, init?: RequestInit) => {
      if (init?.method) throw new ApiError(unsavedWords, 500, "settingsNotSaved");
      if (!now) throw new ApiError("connection lost", 0);
      return { groups: now };
    });

  it("goes on where the computer made a change and could not save it: says so, reads the groups, and offers the Undo of the change", async () => {
    const joined: Group = { ...web, projects: [...web.projects, { path: "/work/c", name: "c" }] };
    notSaved([joined]);
    await joinGroup("web", "/work/c");
    expect(showError).toHaveBeenCalledTimes(1);
    expect(showError).toHaveBeenCalledWith(unsavedWords);
    expect(state.groups).toEqual([joined]);
    expect(vi.mocked(snack).mock.lastCall!.slice(0, 2)).toEqual(["c joined web.", t("actionUndo")]);
    vi.mocked(api).mockClear();
    undoOf()();
    expect(api).toHaveBeenCalledWith("/api/groups/members?path=%2Fwork%2Fc", { method: "DELETE" });
  });

  it("closes what asked for a change that the computer made and could not save, also where the groups cannot be read after it", async () => {
    notSaved(null);
    // Null is what a change that was taken answers, which closes the dialog that asked for it.
    expect(await createGroup("api")).toBeNull();
    expect(showError).toHaveBeenCalledTimes(1);
    expect(showError).toHaveBeenCalledWith(unsavedWords);
    expect(state.groups).toEqual([web]);
  });
});

// A message that says what became of a project is read beside the list of its group, which has both of two projects of one name: it tells them
// apart by where they are (`app · a`, `app · b`; project-model.ts: namesApart, among the projects of the group), as the desktop does
// (mygo/ui/groups.go: nameAmong), and a name that no other project of the group has stays bare.
describe("the project that a change of the groups names", () => {
  const apps = (...paths: string[]): Group => ({ name: "web", projects: paths.map((path) => ({ path, name: path.split("/").pop()! })), versions: { node: "22" } });
  const none: Group = { name: "api", projects: [], versions: {} };

  describe("where it leaves the group", () => {
    // The project is named among the projects of the group as they were, which it was one of: the answer of the computer does not have it.
    it.each([
      ["en", "/a/app", "app · a left web."],
      ["en", "/b/app", "app · b left web."],
      ["zh", "/a/app", "app · a 已移出 web。"],
      ["zh", "/b/app", "app · b 已移出 web。"],
    ] as const)("is told from the other of its name (%s, %s)", async (language, path, message) => {
      setLang(language);
      state.groups = [apps("/a/app", "/b/app", "/work/c")];
      answer([apps(...["/a/app", "/b/app", "/work/c"].filter((one) => one !== path))]);
      await leaveGroup(path);
      expect(vi.mocked(snack).mock.lastCall![0]).toBe(message);
      // Undo puts that project back: its folder is what it is told by.
      vi.mocked(api).mockClear();
      undoOf()();
      expect(api).toHaveBeenCalledWith("/api/groups/members", { method: "PUT", body: JSON.stringify({ name: "web", path }) });
    });

    it.each([
      ["en", "c left web."],
      ["zh", "c 已移出 web。"],
    ] as const)("is called by its name where no other project of the group has it (%s)", async (language, message) => {
      setLang(language);
      state.groups = [apps("/a/app", "/b/app", "/work/c")];
      answer([apps("/a/app", "/b/app")]);
      await leaveGroup("/work/c");
      expect(vi.mocked(snack).mock.lastCall![0]).toBe(message);
    });

    it("is called by its name where the page knows no other of it, as the projects of other groups are none of the group", async () => {
      // Another group holds an app too: it is none of this one.
      state.groups = [apps("/a/app", "/work/c"), { name: "api", projects: [{ path: "/b/app", name: "app" }], versions: {} }];
      answer([apps("/work/c"), { name: "api", projects: [{ path: "/b/app", name: "app" }], versions: {} }]);
      await leaveGroup("/a/app");
      expect(vi.mocked(snack).mock.lastCall![0]).toBe("app left web.");
    });
  });

  describe("where it joins a group", () => {
    // The project is named among the projects of the group as the computer answers them, which has it.
    it.each([
      ["en", "app · b joined web."],
      ["zh", "app · b 已加入 web。"],
    ] as const)("is told from the other of its name that the group holds (%s)", async (language, message) => {
      setLang(language);
      state.groups = [apps("/a/app")];
      answer([apps("/a/app", "/b/app")]);
      await joinGroup("web", "/b/app");
      expect(vi.mocked(snack).mock.lastCall![0]).toBe(message);
    });

    it.each([
      ["en", "app · b moved from api to web."],
      ["zh", "app · b 已从 api 移到 web。"],
    ] as const)("is told so where it moves from another group (%s)", async (language, message) => {
      setLang(language);
      state.groups = [apps("/a/app"), { ...none, projects: [{ path: "/b/app", name: "app" }] }];
      answer([apps("/a/app", "/b/app"), none]);
      await joinGroup("web", "/b/app");
      expect(vi.mocked(snack).mock.lastCall![0]).toBe(message);
    });

    it.each([
      ["en", "c joined web.", "c moved from api to web."],
      ["zh", "c 已加入 web。", "c 已从 api 移到 web。"],
    ] as const)("is called by its name where no other project of the group has it (%s)", async (language, joined, moved) => {
      setLang(language);
      state.groups = [apps("/a/app")];
      answer([apps("/a/app", "/work/c")]);
      await joinGroup("web", "/work/c");
      expect(vi.mocked(snack).mock.lastCall![0]).toBe(joined);
      state.groups = [apps("/a/app"), { ...none, projects: [{ path: "/work/c", name: "c" }] }];
      answer([apps("/a/app", "/work/c"), none]);
      await joinGroup("web", "/work/c");
      expect(vi.mocked(snack).mock.lastCall![0]).toBe(moved);
    });

    it("is called by the name that the page knows it by where the computer answered no groups, as before", async () => {
      state.groups = [apps("/a/app")];
      state.projects = { projects: [{ path: "/b/app", name: "app" }], suggestions: [] } as never;
      vi.mocked(api).mockResolvedValue({});
      await joinGroup("web", "/b/app");
      expect(vi.mocked(snack).mock.lastCall![0]).toBe("app joined web.");
    });
  });

  describe("where a change of a version leaves it out", () => {
    const used = (skipped: object[]) => vi.mocked(api).mockResolvedValue({ tasks: [], skipped, before: {} });

    it.each([
      ["en", "Left out: app · a: The folder is missing, app · b: The folder cannot be written"],
      ["zh", "已跳过：app · a：文件夹不存在、app · b：文件夹不可写"],
    ] as const)("is told from the other of its name (%s)", async (language, message) => {
      setLang(language);
      state.groups = [apps("/a/app", "/b/app", "/work/c")];
      used([
        { path: "/a/app", name: "app", problem: "missing" },
        { path: "/b/app", name: "app", problem: "readonly" },
      ]);
      await useInGroup("web", "node", "20");
      expect(showError).toHaveBeenCalledWith(message);
    });

    // The reasons are sentences, which the separator of the language follows, so that each loses its full stop in the list, as on the desktop
    // (mygo/ui/groups_dialog_test.go: TestTheListsOfAGroupFollowTheSeparatorOfTheLanguage says the same words).
    it.each([
      ["en", "Left out: alpha: The folder is missing, beta: The folder is missing", ", "],
      ["zh", "已跳过：alpha：文件夹不存在、beta：文件夹不存在", "、"],
    ] as const)("is a list of the separator of the language, with no full stop after any reason (%s)", async (language, message, separator) => {
      setLang(language);
      state.groups = [{ ...apps("/work/alpha", "/work/beta") }];
      used([
        { path: "/work/alpha", name: "alpha", problem: "missing" },
        { path: "/work/beta", name: "beta", problem: "missing" },
      ]);
      await useInGroup("web", "node", "20");
      expect(showError).toHaveBeenCalledWith(message);
      // The separator is the one of the catalog, and no sentence of the list ends in a full stop of either language, not even the last.
      expect(t("listSeparator")).toBe(separator);
      expect(vi.mocked(showError).mock.lastCall![0]).not.toMatch(/[.。;]/);
    });

    it("is told among the projects of the group, and not among those that are left out: one of two of a name that is left out is told from the other", async () => {
      state.groups = [apps("/a/app", "/b/app", "/work/c")];
      used([{ path: "/a/app", name: "app", problem: "missing" }]);
      await useInGroup("web", "node", "20");
      expect(showError).toHaveBeenCalledWith("Left out: app · a: The folder is missing");
    });

    it.each([
      ["en", "Left out: c: The folder is missing"],
      ["zh", "已跳过：c：文件夹不存在"],
    ] as const)("is called by its name where no other project of the group has it (%s)", async (language, message) => {
      setLang(language);
      state.groups = [apps("/a/app", "/work/c")];
      used([{ path: "/work/c", name: "c", problem: "missing" }]);
      await useInGroup("web", "node", "20");
      expect(showError).toHaveBeenCalledWith(message);
    });

    it("is called by the name that the computer gives it where the page does not know the group", async () => {
      state.groups = [];
      used([{ path: "/a/app", name: "app", problem: "missing" }]);
      await useInGroup("web", "node", "20");
      expect(showError).toHaveBeenCalledWith("Left out: app: The folder is missing");
    });
  });
});

describe("using a version in a group", () => {
  const task = (id: number, path: string, status: Task["status"]) => ({ id, operation: "use", sdk: "node", version: "20", path, status }) as Task;

  it("says what it queued, and once the tasks ended what it did, with Undo that has each project use what it used before", async () => {
    // What the computer read before the change: one project that used 18, with the option not to create a symlink, and one that used nothing.
    vi.mocked(api).mockResolvedValue({
      tasks: [{ id: 1 }, { id: 2 }],
      skipped: [{ path: "/work/b", name: "b", problem: "missing" }],
      before: { "/work/a": "18", "/work/c": "" },
      unlink: { "/work/a": true },
    });
    expect(await useInGroup("web", "node", "20")).toBeNull();
    expect(api).toHaveBeenCalledWith("/api/groups/use", { method: "POST", body: JSON.stringify({ name: "web", sdk: "node", version: "20" }) });
    expect(showError).toHaveBeenCalledWith("Left out: b: The folder is missing");
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("Using node@20 in 2 projects.");
    vi.mocked(snack).mockClear();
    taskListener([task(1, "/work/a", "running"), task(2, "/work/c", "succeeded")]);
    expect(snack).not.toHaveBeenCalled();
    taskListener([task(1, "/work/a", "succeeded"), task(2, "/work/c", "succeeded")]);
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("node@20 is used in 2 projects.");
    state.projects = {
      projects: ["/work/a", "/work/c"].map((path) => ({ path, name: path, tools: [{ sdk: "node", required: "20" }] })),
      suggestions: [],
    } as never;
    undoOf()();
    await vi.waitFor(() => expect(queueTask).toHaveBeenCalledTimes(2));
    // The option that the project had comes back with its version, as the desktop puts it back.
    expect(vi.mocked(queueTask).mock.calls.map(([request]) => request)).toEqual([
      { operation: "use", sdk: "node", version: "18", scope: "project", path: "/work/a", unlink: true },
      { operation: "unuse", sdk: "node", scope: "project", path: "/work/c" },
    ]);
  });

  it("answers the reason where the computer refused", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("No such group.", 404, "noSuchGroup"));
    expect(await useInGroup("gone", "node", "20")).toBe("No such group.");
  });

  // The tasks may all have ended, and been read on an event of theirs, before the answer that queued them: no event comes after that, so that the
  // group stayed busy and offered no Undo until the next event of a task. The list is asked for once they are queued.
  it("asks for the list of the tasks once they are queued, which tells of those that ended before the answer came", async () => {
    vi.mocked(api).mockResolvedValue({ tasks: [{ id: 31 }], skipped: [], before: { "/work/a": "18" } });
    vi.mocked(loadTasks).mockImplementationOnce(async () => {
      await Promise.resolve();
      taskListener([task(31, "/work/a", "succeeded")]);
      return [];
    });
    expect(await useInGroup("web", "node", "20")).toBeNull();
    await vi.waitFor(() => expect(vi.mocked(snack).mock.lastCall![1]).toBe(t("actionUndo")));
    expect(changing("web")).toBe(false);
  });

  // Queues the change as the computer answers it, has its tasks end and the projects use 20 as the change made them, and gives the Undo
  // that the snack bar offers then.
  const ended = async (answer: Record<string, unknown>, ends = ["/work/a", "/work/c"]) => {
    vi.mocked(api).mockResolvedValue({ tasks: ends.map((_, at) => ({ id: 11 + at })), skipped: [], ...answer });
    await useInGroup("web", "node", "20");
    taskListener(ends.map((path, at) => task(11 + at, path, "succeeded")));
    state.projects = { projects: ends.map((path) => ({ path, name: path, tools: [{ sdk: "node", required: "20" }] })), suggestions: [] } as never;
    return undoOf();
  };
  // Has the page read `now` as the groups where the Undo asks for them, and the computer answer as `answer` says.
  const arm = (now: Group[], answer: () => void = () => vi.mocked(api).mockResolvedValue({ groups: now })) => {
    vi.mocked(api).mockReset();
    answer();
    vi.mocked(queueTask).mockClear();
    vi.mocked(apiIn).mockClear();
    vi.mocked(reloadProjectsOf).mockClear();
  };
  // Presses Undo where the page reads `now` as the groups, and waits until it has done what it does: everything that it waits for is a
  // mock that answers at once, so a turn of the clock is long enough.
  const press = async (undo: () => void, now: Group[], answer?: () => void) => {
    arm(now, answer);
    undo();
    await new Promise((resolve) => setTimeout(resolve, 0));
  };
  const put = () => vi.mocked(api).mock.calls.find(([path]) => path === "/api/groups/versions");

  it("puts the version that the group held back with Undo, with the other versions that it holds as they are", async () => {
    await press(await ended({ before: { "/work/a": "18" }, remembered: "18" }), [{ ...web, versions: { node: "20", java: "21" } }]);
    expect(put()![1]?.method).toBe("PUT");
    // The computer replaces all that the group holds, so that what is not put back is sent as it is.
    expect(JSON.parse(put()![1]!.body as string)).toEqual({ name: "web", versions: { node: "18", java: "21" } });
  });

  it("takes the version out of the group with Undo where the group held none before, which the empty version says", async () => {
    await press(await ended({ before: { "/work/a": "" } }), [{ ...web, versions: { node: "20", java: "21" } }]);
    expect(JSON.parse(put()![1]!.body as string)).toEqual({ name: "web", versions: { node: "", java: "21" } });
  });

  it("leaves what the group holds where it holds another version by now, or none, or is gone: that is a later change", async () => {
    for (const now of [[{ ...web, versions: { node: "21" } }], [{ ...web, versions: {} }], [{ name: "api", projects: [], versions: {} }]]) {
      await press(await ended({ before: { "/work/a": "18" }, remembered: "18" }), now);
      expect(put()).toBeUndefined();
    }
  });

  it("asks nothing of the group where it held the version before, as with the version that is used again", async () => {
    await press(await ended({ before: { "/work/a": "20" }, remembered: "20" }), [{ ...web, versions: { node: "20" } }]);
    expect(put()).toBeUndefined();
  });

  it("says why the computer refused to put the version back, in its words", async () => {
    vi.mocked(showError).mockReset();
    const now = [{ ...web, versions: { node: "20" } }];
    await press(await ended({ before: { "/work/a": "18" }, remembered: "18" }), now, () =>
      vi.mocked(api).mockImplementation(async (path) => {
        if (path === "/api/groups/versions") throw new ApiError("No such group.", 404, "noSuchGroup");
        return { groups: now };
      }),
    );
    expect(showError).toHaveBeenCalledWith("No such group.");
  });

  it("says why the groups could not be read, and writes nothing that it did not read", async () => {
    vi.mocked(showError).mockReset();
    await press(await ended({ before: { "/work/a": "18" }, remembered: "18" }), [web], () => vi.mocked(api).mockRejectedValue(new ApiError("The connection was lost.", 0)));
    expect(showError).toHaveBeenCalledWith("The connection was lost.");
    expect(put()).toBeUndefined();
  });

  // The projects as the page reads them after the change: each asks for 20 of node, which is what the change gave it.
  const asking = (...projects: [path: string, name: string][]) =>
    (state.projects = { projects: projects.map(([path, name]) => ({ path, name, tools: [{ sdk: "node", required: "20" }] })), suggestions: [] } as never);
  const said = () => vi.mocked(snack).mock.calls.map(([message]) => message).filter((message) => message !== t("undoRunning"));

  it("leaves a project that the computer did not read before the change as it is, and says which, as well as it puts back the others", async () => {
    // Only /work/a was read: /work/c may have used anything, so that putting back none could take away a version that is there.
    const undo = await ended({ before: { "/work/a": "18" } });
    asking(["/work/a", "a"], ["/work/c", "c"]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(vi.mocked(queueTask).mock.calls.map(([request]) => request.path)).toEqual(["/work/a"]);
    expect(said()).toEqual(["Not undone for c: what was used before was not read"]);
    // The person has to see which, as on the desktop, which keeps it: it stays until it is dismissed.
    expect(vi.mocked(snack).mock.lastCall!.slice(1)).toEqual([undefined, undefined, true, state.environment]);
  });

  it.each([
    ["en", "Not undone for a, c: what was used before was not read"],
    ["zh", "未撤销 a、c：之前用的版本没有读到"],
  ] as const)("says it in the language of the page, with the names of the projects joined as the page joins a list (%s)", async (language, message) => {
    setLang(language);
    // None was read: nothing is put back, and the reason is the one that holds for each of them.
    const undo = await ended({ before: {} }, ["/work/a", "/work/c"]);
    asking(["/work/a", "a"], ["/work/c", "c"]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).not.toHaveBeenCalled();
    expect(said()).toEqual([message]);
  });

  it("tells two projects of one name apart where it says them, as the lists of the page do, and names one that the page no longer lists by its folder", async () => {
    const undo = await ended({ before: {} }, ["/a/app", "/b/app", "/work/c", "/work/gone"]);
    // The projects that the page lists are two folders of one name and one more: the fourth was taken away meanwhile.
    asking(["/a/app", "app"], ["/b/app", "app"], ["/work/c", "c"]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(said()).toEqual(["Not undone for app · a, app · b, c, gone: what was used before was not read"]);
  });

  // What the files of a project say of node, as the page reads them: a row for each file that names it, and `legacy` where the file is
  // another tool's, such as an .nvmrc, and not the one that `vfox use --project` writes.
  const rows = (...tools: { sdk?: string; required: string; legacy?: boolean }[]) => tools.map((tool) => ({ sdk: "node", ...tool }));
  // The projects as the page reads them when the Undo is pressed: each with the rows of its files, and what else the computer tells of it.
  const reading = (...projects: [path: string, name: string, tools: object[], over?: object][]) =>
    (state.projects = { projects: projects.map(([path, name, tools, over]) => ({ path, name, tools, ...over })), suggestions: [] } as never);
  // When the Undo said what it ends with: the last that the snack bar was asked for, as the first was that it is going on.
  const spokeAt = () => Math.max(...vi.mocked(snack).mock.invocationCallOrder);
  // The person has to see which projects were left as they are, as on the desktop, which keeps the message: it stays until it is dismissed.
  const stays = (environment = state.environment) => expect(vi.mocked(snack).mock.lastCall!.slice(1)).toEqual([undefined, undefined, true, environment]);

  it.each([
    ["en", "Not undone for a, c, e: changed since then\nNot undone for d: removed from the list since then"],
    ["zh", "未撤销 a、c、e：这期间又被改过\n未撤销 d：这期间已从列表移除"],
  ] as const)("names the projects that were changed since, whatever changed them, and apart those removed from the list (%s)", async (language, message) => {
    setLang(language);
    // All were read before the change. Since then /work/a was set to another version, /work/c has no node any more, /work/d was removed from the
    // list, whose file the page cannot read, and /work/e cannot be read: none is known to ask for what the change set, which is all that the undo
    // takes back.
    const ends = ["/work/a", "/work/c", "/work/d", "/work/e"];
    const undo = await ended({ before: { "/work/a": "18", "/work/c": "17", "/work/d": "16", "/work/e": "" } }, ends);
    reading(["/work/a", "a", rows({ required: "21" })], ["/work/c", "c", []], ["/work/e", "e", rows({ required: "20" }), { error: "unreadable" }]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).not.toHaveBeenCalled();
    expect(said()).toEqual([message]);
    stays();
  });

  // A group holds as many projects as the person put in it, and the message stays until it is closed: each kind lists the first four of its
  // projects and says how many more there are, as the desktop does.
  it.each([
    ["en", "Not undone for a, b, c, d, and 2 more: changed since then"],
    ["zh", "未撤销 a、b、c、d、另有 2 个：这期间又被改过"],
  ] as const)("lists the first four of the projects that were changed since, and says how many more (%s)", async (language, message) => {
    setLang(language);
    const names = ["a", "b", "c", "d", "e", "f"];
    const ends = names.map((name) => "/work/" + name);
    const undo = await ended({ before: Object.fromEntries(ends.map((path) => [path, "18"])) }, ends);
    reading(...names.map((name) => ["/work/" + name, name, rows({ required: "21" })] as [string, string, object[]]));
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(said()).toEqual([message]);
  });

  it("compares the file of each project with what vfox wrote there for the name of the change, and not with the name", async () => {
    // The computer has `lts` stand for 22.21.0: the tasks say what vfox wrote in each file, and /work/c was changed to `lts` by hand since.
    vi.mocked(api).mockResolvedValue({ tasks: [{ id: 41 }, { id: 42 }], skipped: [], before: { "/work/a": "18", "/work/c": "17" } });
    await useInGroup("web", "node", "lts");
    taskListener(["/work/a", "/work/c"].map((path, at) => ({ ...task(41 + at, path, "succeeded"), version: "lts", wrote: "22.21.0" })));
    const undo = undoOf();
    reading(["/work/a", "a", rows({ required: "22.21.0" })], ["/work/c", "c", rows({ required: "lts" })]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(vi.mocked(queueTask).mock.calls.map(([request]) => request)).toEqual([{ operation: "use", sdk: "node", version: "18", scope: "project", path: "/work/a" }]);
    expect(said()).toEqual(["Not undone for c: changed since then"]);
  });

  it.each([
    ["en", "Not undone for c: changed since then"],
    ["zh", "未撤销 c：这期间又被改过"],
  ] as const)("puts back the projects that ask for what the change set, and says after that which were changed since (%s)", async (language, message) => {
    setLang(language);
    const undo = await ended({ before: { "/work/a": "18", "/work/c": "17" } });
    // /work/a asks for 20, as the change set it; /work/c asks for 21 by now, which is a later change that the undo does not overwrite.
    reading(["/work/a", "a", rows({ required: "20" })], ["/work/c", "c", rows({ required: "21" })]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(vi.mocked(queueTask).mock.calls.map(([request]) => request.path)).toEqual(["/work/a"]);
    expect(said()).toEqual([message]);
    // What it put back is queued first and what it left as it is is said after that, in this order on the desktop too.
    expect(vi.mocked(queueTask).mock.invocationCallOrder[0]).toBeLessThan(spokeAt());
    stays();
  });

  it.each([
    ["en", "Not undone for app · a, docs: what was used before was not read\nNot undone for app · b: changed since then"],
    ["zh", "未撤销 app · a、docs：之前用的版本没有读到\n未撤销 app · b：这期间又被改过"],
  ] as const)("says both where some were not read and some were changed since, that first, with the names told apart over both (%s)", async (language, message) => {
    setLang(language);
    // /a/app and /work/docs were not read before the change; /b/app was, and asks for another version by now; /work/c is put back. Two projects
    // of one name, one of each kind: each is told apart from the other, as the two lines are read together, which is how the desktop says it.
    const ends = ["/a/app", "/b/app", "/work/c", "/work/docs"];
    const undo = await ended({ before: { "/b/app": "18", "/work/c": "17" } }, ends);
    reading(
      ["/a/app", "app", rows({ required: "20" })],
      ["/b/app", "app", rows({ required: "21" })],
      ["/work/c", "c", rows({ required: "20" })],
      ["/work/docs", "docs", rows({ required: "20" })],
    );
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(vi.mocked(queueTask).mock.calls.map(([request]) => request.path)).toEqual(["/work/c"]);
    // One message of two lines, and not two messages: the snack bar keeps the line break.
    expect(said()).toEqual([message]);
    stays();
  });

  // What the computer read of a project and cannot write back as it was, such as a partial version of a .tool-versions, is not what it did not
  // read: the two are said apart, with the projects told apart over both, and neither is put back.
  it.each([
    ["en", "Not undone for a: what was used before was not read\nNot undone for c: the version used before can't be written back\nNot undone for e: changed since then"],
    ["zh", "未撤销 a：之前用的版本没有读到\n未撤销 c：之前用的版本无法原样写回\n未撤销 e：这期间又被改过"],
  ] as const)("says that a version cannot be written back apart from what was not read, and puts neither back (%s)", async (language, message) => {
    setLang(language);
    const ends = ["/work/a", "/work/c", "/work/d", "/work/e"];
    const undo = await ended({ before: { "/work/d": "17", "/work/e": "16" }, unwritable: { "/work/c": true } }, ends);
    reading(
      ["/work/a", "a", rows({ required: "20" })],
      ["/work/c", "c", rows({ required: "20" })],
      ["/work/d", "d", rows({ required: "20" })],
      ["/work/e", "e", rows({ required: "21" })],
    );
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(vi.mocked(queueTask).mock.calls.map(([request]) => request.path)).toEqual(["/work/d"]);
    expect(said()).toEqual([message]);
    stays();
  });

  it.each([
    ["en", "Not undone for a: changed since then"],
    ["zh", "未撤销 a：这期间又被改过"],
  ] as const)("does not take the version that another version file asks for for the one that the change set, as the desktop does not (%s)", async (language, message) => {
    setLang(language);
    const undo = await ended({ before: { "/work/a": "18" } }, ["/work/a"]);
    // The .vfox.toml of /work/a no longer names node, and its .nvmrc asks for 20, the version that the change set: no use of node that
    // `vfox use --project` wrote, so that the project does not ask for it any more, and it is not put back over what came after.
    reading(["/work/a", "a", rows({ required: "20", legacy: true })]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).not.toHaveBeenCalled();
    expect(said()).toEqual([message]);
    stays();
  });

  it("reads the rows of a project as the desktop does: the plugin whatever the case of its name, the row of the toml before or after that of another file, the last row that names it", async () => {
    const paths = ["/work/a", "/work/c", "/work/d", "/work/e", "/work/f"];
    const undo = await ended({ before: Object.fromEntries(paths.map((path) => [path, "18"])) }, paths);
    reading(
      ["/work/a", "a", rows({ sdk: "Node", required: "20" })],
      ["/work/c", "c", rows({ required: "18", legacy: true }, { required: "20" })],
      ["/work/d", "d", rows({ required: "20" }, { required: "18", legacy: true })],
      ["/work/e", "e", rows({ required: "21" }, { required: "20" })],
      ["/work/f", "f", rows({ required: "20" }, { required: "21" })],
    );
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(vi.mocked(queueTask).mock.calls.map(([request]) => request.path)).toEqual(["/work/a", "/work/c", "/work/d", "/work/e"]);
    expect(said()).toEqual(["Not undone for f: changed since then"]);
  });

  it("does not take a project that the computer is still reading for one that asks for what the change set: the rows that it shows are not its files as they are", async () => {
    const undo = await ended({ before: { "/work/a": "18" } }, ["/work/a"]);
    // The rows are those of the reading before, which ask for 20, as the change set it: they say nothing of the file now. It is said as of a
    // project that cannot be read, which is all that the desktop knows of one.
    reading(["/work/a", "a", rows({ required: "20" }), { loading: true }]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).not.toHaveBeenCalled();
    expect(said()).toEqual(["Not undone for a: changed since then"]);
  });

  it("says nothing where every project was put back, and shows what it queued on the page of the tasks", async () => {
    const undo = await ended({ before: { "/work/a": "18" } }, ["/work/a"]);
    asking(["/work/a", "a"]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledWith({ page: "tasks" });
    expect(said()).toEqual([]);
  });

  // The desktop goes to the page of the tasks as soon as the Undo has queued a task (`a.navigate(destTasks)` of mygo/ui/groups.go), once, and says
  // what it left as it is after that, so that the message is on that page. The web interface shows the same thing the same way.
  it("goes to the page of the tasks once, after it queued what it puts back and before it says what it left as it is, which is there then", async () => {
    // /work/a and /work/c ask for 20, as the change set it, and are put back; /work/d asks for 21 by now and is left as it is.
    const undo = await ended({ before: { "/work/a": "18", "/work/c": "17", "/work/d": "16" } }, ["/work/a", "/work/c", "/work/d"]);
    reading(["/work/a", "a", rows({ required: "20" })], ["/work/c", "c", rows({ required: "20" })], ["/work/d", "d", rows({ required: "21" })]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).toHaveBeenCalledTimes(2);
    // Once, and not once for each task: the page lists them all.
    expect(navigate).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledWith({ page: "tasks" });
    expect(said()).toEqual(["Not undone for d: changed since then"]);
    const lastQueued = Math.max(...vi.mocked(queueTask).mock.invocationCallOrder);
    const [went] = vi.mocked(navigate).mock.invocationCallOrder;
    expect(lastQueued).toBeLessThan(went);
    expect(went).toBeLessThan(spokeAt());
  });

  it("stays where it is where it queued no task, as the desktop does, however much it left as it is and says", async () => {
    // /work/a was read and is changed since, /work/c was not read: nothing is put back, and both are said.
    const undo = await ended({ before: { "/work/a": "18" } });
    reading(["/work/a", "a", rows({ required: "21" })], ["/work/c", "c", rows({ required: "20" })]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    expect(said()).toEqual(["Not undone for c: what was used before was not read\nNot undone for a: changed since then"]);
  });

  it("goes to the page of the tasks where the computer took one of two tasks, and does not where it took none, which the message says", async () => {
    const both = { before: { "/work/a": "18", "/work/c": "17" } };
    // Both are refused: no task was queued, there is nothing to show on the page of the tasks, and the message names both projects.
    vi.mocked(queueTask).mockResolvedValueOnce("The computer refused it.").mockResolvedValueOnce("The computer refused it.");
    const first = await ended(both);
    vi.mocked(snack).mockClear();
    await press(first, [web]);
    expect(queueTask).toHaveBeenCalledTimes(2);
    expect(navigate).not.toHaveBeenCalled();
    expect(said()).toEqual(["Not undone: /work/a: The computer refused it, /work/c: The computer refused it"]);
    // The first is refused and the second is taken: that one is on the page.
    vi.mocked(queueTask).mockResolvedValueOnce("The computer refused it.");
    const second = await ended(both);
    vi.mocked(snack).mockClear();
    await press(second, [web]);
    expect(queueTask).toHaveBeenCalledTimes(2);
    expect(navigate).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledWith({ page: "tasks" });
    expect(said()).toEqual(["Not undone: /work/a: The computer refused it"]);
  });

  // What the Undo reads can be older than what the page shows by then, which a later read said, and the Undo went by what it read alone.
  it("leaves a project as it is where the page shows another version by then, which a later read said", async () => {
    const undo = await ended({ before: { "/work/a": "18" } }, ["/work/a"]);
    const read = structuredClone(state.projects);
    reading(["/work/a", "a", rows({ required: "21" })]);
    vi.mocked(reloadProjectsOf).mockResolvedValueOnce(read);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).not.toHaveBeenCalled();
    expect(said()).toEqual([expect.stringContaining("changed since then")]);
  });

  it("puts nothing back where the page has nothing of the projects of the environment to check against", async () => {
    const undo = await ended({ before: { "/work/a": "18" } }, ["/work/a"]);
    const read = structuredClone(state.projects);
    vi.mocked(reloadProjectsOf).mockImplementationOnce(async () => ((state.projects = null), read));
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).not.toHaveBeenCalled();
    expect(said()).toEqual(["Could not check it, so it was not undone."]);
  });

  // The Undo reads the projects anew, which takes a while for a group and for an environment over a network, and the snack bar that offered
  // it is gone as it is pressed: the person is told at once that it is going on, and what it ends with takes the place of that.

  // Has the computer not answer what the page asks of it for the projects until `answer` is called, as it does not at once on a network.
  const holdReading = () => {
    const held = { asked: false, answer: () => {} };
    vi.mocked(reloadProjectsOf).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          held.asked = true;
          held.answer = () => resolve(state.projects);
        }),
    );
    return held;
  };
  // The snack bars that were asked for since they were cleared, as the taking away of each is: the first of them says that it is going on.
  const taking = () => vi.mocked(snack).mock.results.map((one) => one.value as Mock);

  it.each([
    ["en", "Undoing…", "Not undone for c: changed since then"],
    ["zh", "正在撤销…", "未撤销 c：这期间又被改过"],
  ] as const)("says at once that it is undoing, before the projects are read, and says what it ends with in the place of that (%s)", async (language, going, message) => {
    setLang(language);
    const undo = await ended({ before: { "/work/a": "18", "/work/c": "17" } });
    reading(["/work/a", "a", rows({ required: "20" })], ["/work/c", "c", rows({ required: "21" })]);
    const held = holdReading();
    vi.mocked(snack).mockClear();
    arm([web]);
    undo();
    // At the press, with the projects asked for and not answered: all that is said is that it is going on, which stays until it is taken away,
    // also where the environment that is shown is switched, as the undo goes on there.
    expect(held.asked).toBe(true);
    expect(vi.mocked(snack).mock.calls).toEqual([[going, undefined, undefined, true, state.environment]]);
    const [dismissed] = taking();
    expect(dismissed).not.toHaveBeenCalled();
    held.answer();
    await new Promise((resolve) => setTimeout(resolve, 0));
    // What it ends with is said after that is taken away, and in its place: no "Undoing…" is left behind.
    expect(dismissed).toHaveBeenCalledTimes(1);
    expect(said()).toEqual([message]);
    expect(Math.max(...dismissed.mock.invocationCallOrder)).toBeLessThan(spokeAt());
  });

  it("takes that it is undoing away where it has nothing to say, as where every project was put back", async () => {
    const undo = await ended({ before: { "/work/a": "18" } }, ["/work/a"]);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(vi.mocked(snack).mock.calls).toHaveLength(1);
    expect(taking()[0]).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["en", "Could not check it, so it was not undone."],
    ["zh", "无法核对，没有撤销。"],
  ] as const)("takes that it is undoing away where the projects could not be read, and says that nothing was checked in its place (%s)", async (language, message) => {
    setLang(language);
    const undo = await ended({ before: { "/work/a": "18" } }, ["/work/a"]);
    vi.mocked(reloadProjectsOf).mockResolvedValueOnce(null);
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(queueTask).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    expect(said()).toEqual([message]);
    const [dismissed] = taking();
    expect(dismissed).toHaveBeenCalledTimes(1);
    expect(Math.max(...dismissed.mock.invocationCallOrder)).toBeLessThan(spokeAt());
  });

  // The desktop goes on with the Undo in the environment of the change, whatever its window shows by then (`groupUsed` of mygo/ui/groups.go keeps the
  // model of it), and so does the page: every request is about that environment, and the page of the tasks is not gone to where another one is shown.
  // (The addresses of the requests are checked as they are sent in groups-undo-environment.test.ts.)
  const ORIGINAL = "wsl:Ubuntu";
  /** Runs `body` in the environment of the change, which may switch the one that is shown, and shows the one that was shown before again. */
  const inOriginal = async (body: () => Promise<void>) => {
    const shown = state.environment;
    state.environment = ORIGINAL;
    try {
      await body();
    } finally {
      state.environment = shown;
    }
  };
  const tick = () => new Promise((resolve) => setTimeout(resolve, 0));
  // Which environment each request of the Undo was about: the reading of the projects, the tasks, and the requests about the groups.
  const where = () => ({
    projects: vi.mocked(reloadProjectsOf).mock.calls.map(([environment]) => environment),
    tasks: vi.mocked(queueTask).mock.calls.map(([request, environment]) => [request.path, environment]),
    groups: vi.mocked(apiIn).mock.calls.map(([environment, path, opts]) => [environment, (opts?.method ?? "GET") + " " + path]),
  });
  const both = (first = "/work/a", second = "/work/c") => ({
    projects: [ORIGINAL],
    tasks: [
      [first, ORIGINAL],
      [second, ORIGINAL],
    ],
    groups: [
      [ORIGINAL, "GET /api/groups"],
      [ORIGINAL, "PUT /api/groups/versions"],
    ],
  });

  it.each([
    ["while it reads the projects", () => vi.mocked(reloadProjectsOf).mockImplementationOnce(async () => ((state.environment = "elsewhere"), state.projects)), 0],
    [
      "between two tasks",
      () =>
        vi.mocked(queueTask).mockImplementationOnce(async () => {
          state.environment = "elsewhere";
          return null;
        }),
      0,
    ],
    [
      "while the groups are read",
      () =>
        vi.mocked(apiIn).mockImplementationOnce(async () => {
          state.environment = "elsewhere";
          return { groups: [{ ...web, versions: { node: "20" } }] };
        }),
      1,
    ],
  ] as const)("goes on in the environment of the change where the one that is shown is switched %s", async (_, switches, went) => {
    await inOriginal(async () => {
      const undo = await ended({ before: { "/work/a": "18", "/work/c": "17" }, remembered: "18" });
      arm([{ ...web, versions: { node: "20" } }]);
      vi.mocked(snack).mockClear();
      switches();
      undo();
      await tick();
      expect(where()).toEqual(both());
      // The page of the tasks is that of the environment that is shown, which the tasks of the Undo are not of where it was switched before them.
      expect(navigate).toHaveBeenCalledTimes(went);
      expect(said()).toEqual([]);
      expect(taking()[0]).toHaveBeenCalledTimes(1);
    });
  });

  it.each([
    ["en", "Not undone for c: what was used before was not read"],
    ["zh", "未撤销 c：之前用的版本没有读到"],
  ] as const)("says what it left as it is once it is done, where the environment was switched meanwhile (%s)", async (language, message) => {
    setLang(language);
    await inOriginal(async () => {
      const undo = await ended({ before: { "/work/a": "18" } });
      asking(["/work/a", "a"], ["/work/c", "c"]);
      arm([web]);
      vi.mocked(snack).mockClear();
      const held = holdReading();
      undo();
      state.environment = "elsewhere";
      held.answer();
      await tick();
      expect(where().tasks).toEqual([["/work/a", ORIGINAL]]);
      expect(said()).toEqual([message]);
      stays(ORIGINAL);
    });
  });

  // What the computer answers where it is asked to put back a version that vfox takes none of (a project may hold `22.*` in its file), read as
  // the page reads an answer that refuses, so that it is in the language of the page (mygo/pair/refusal.go says it with the code invalidVersion).
  const noSuchVersion = async (version: string) =>
    messageOf(await refused(new Response(JSON.stringify({ error: `Not a valid version: ${version}`, code: "invalidVersion", params: { version } }), { status: 400 })));

  it.each([
    ["en", "Not undone: a: vfox takes no version called 22.*"],
    ["zh", "未撤销：a：vfox 不接受名为 22.* 的版本"],
  ] as const)("says which project the computer refused to put back and why, in the words of the page, where it is the only one left as it is (%s)", async (language, message) => {
    setLang(language);
    const undo = await ended({ before: { "/work/a": "22.*" } }, ["/work/a"]);
    reading(["/work/a", "a", rows({ required: "20" })]);
    vi.mocked(queueTask).mockResolvedValueOnce(await noSuchVersion("22.*"));
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(said()).toEqual([message]);
    // It is in the message, which stays, and not in a red banner that goes by itself; and nothing was queued, so that there is nothing to show.
    expect(showError).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    stays();
  });

  it.each([
    ["en", "Not undone for c: changed since then\nNot undone: a: vfox takes no version called 22.*"],
    ["zh", "未撤销 c：这期间又被改过\n未撤销：a：vfox 不接受名为 22.* 的版本"],
  ] as const)("names both where a project that the computer refused to put back is left next to one that was changed since (%s)", async (language, message) => {
    setLang(language);
    const undo = await ended({ before: { "/work/a": "22.*", "/work/c": "17" } });
    reading(["/work/a", "a", rows({ required: "20" })], ["/work/c", "c", rows({ required: "21" })]);
    vi.mocked(queueTask).mockResolvedValueOnce(await noSuchVersion("22.*"));
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(said()).toEqual([message]);
    stays();
  });

  it.each([
    [
      "en",
      "Not undone for app · a: what was used before was not read\nNot undone for app · b: changed since then\nNot undone: app · c: vfox takes no version called 22.*",
    ],
    ["zh", "未撤销 app · a：之前用的版本没有读到\n未撤销 app · b：这期间又被改过\n未撤销：app · c：vfox 不接受名为 22.* 的版本"],
  ] as const)("says the three kinds that it leaves as they are, a line each, and tells projects of one name apart over all of them (%s)", async (language, message) => {
    setLang(language);
    // /a/app was not read before the change, /b/app was and asks for another version by now, the computer refuses to put /c/app back, and /work/d is put back.
    const undo = await ended({ before: { "/b/app": "18", "/c/app": "22.*", "/work/d": "17" } }, ["/a/app", "/b/app", "/c/app", "/work/d"]);
    reading(
      ["/a/app", "app", rows({ required: "20" })],
      ["/b/app", "app", rows({ required: "21" })],
      ["/c/app", "app", rows({ required: "20" })],
      ["/work/d", "d", rows({ required: "20" })],
    );
    vi.mocked(queueTask).mockResolvedValueOnce(await noSuchVersion("22.*"));
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(vi.mocked(queueTask).mock.calls.map(([request]) => request.path)).toEqual(["/c/app", "/work/d"]);
    expect(navigate).toHaveBeenCalledTimes(1);
    expect(said()).toEqual([message]);
    stays();
  });

  it("says what the computer refused with on one line and without its full stop, as the snack bar keeps the line breaks and a list has none", async () => {
    const undo = await ended({ before: { "/work/a": "18", "/work/c": "17" } });
    vi.mocked(queueTask).mockResolvedValueOnce("vfox said:\n  the plugin broke.\n").mockResolvedValueOnce("It was refused. Try again.");
    vi.mocked(snack).mockClear();
    await press(undo, [web]);
    expect(said()).toEqual(["Not undone: /work/a: vfox said: the plugin broke, /work/c: It was refused. Try again"]);
  });
});

// The tasks of a change that was asked for are read from lists that arrive in the order that the answers come in: a list that was asked for
// before the computer answered the change can be handled after the answer that queued it, and holds none of its tasks yet. A list that was
// asked for after the answer holds every task that is not gone: the computer keeps 50 that have ended and "Clear finished" takes them all, so
// that a run that ends and drops its first tasks between two lists, or is cleared first, has tasks that no list ever held.
describe("the lists of the tasks that arrive in another order than they were asked for", () => {
  const listed = (id: number, path: string, status: Task["status"], over: Partial<Task> = {}) => ({ id, operation: "use", sdk: "node", version: "20", path, status, ...over }) as Task;
  const queue = () => {
    vi.mocked(api).mockResolvedValue({ tasks: [{ id: 21 }, { id: 22 }], skipped: [], before: { "/work/a": "18", "/work/c": "" } });
    return useInGroup("web", "node", "20");
  };
  // The number of a read that was sent before the computer answered the change, and of one that was sent after it, as the page numbers them.
  const earlier = () => taskReadsSoFar();
  const later = () => taskReadsSoFar() + 1;
  const said = () => vi.mocked(snack).mock.calls.map(([message, action]) => [message, action]);

  it("keep the change until each of its tasks was in a list: a list from before they were queued is not their end", async () => {
    await queue();
    vi.mocked(snack).mockClear();
    // The lists that were asked for before the change, which the page handles after the answer of the change.
    taskListener([], earlier());
    taskListener([listed(5, "/work/z", "succeeded")], earlier());
    expect(snack).not.toHaveBeenCalled();
    expect(changing("web")).toBe(true);
    // The tasks are in the next list, which was asked for after the answer, and the change has ended in it.
    taskListener([listed(21, "/work/a", "succeeded"), listed(22, "/work/c", "succeeded")], later());
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("node@20 is used in 2 projects.");
    expect(vi.mocked(snack).mock.lastCall![1]).toBe("Undo");
    expect(changing("web")).toBe(false);
  });

  it("keep it too where only some of the tasks were in the list that came first, and wait for the others to end", async () => {
    await queue();
    vi.mocked(snack).mockClear();
    // A list that was asked for before the answer and was read while the computer was queueing: it holds one of the two.
    taskListener([listed(21, "/work/a", "succeeded")], earlier());
    expect(snack).not.toHaveBeenCalled();
    taskListener([listed(21, "/work/a", "succeeded"), listed(22, "/work/c", "running")], later());
    expect(snack).not.toHaveBeenCalled();
    taskListener([listed(21, "/work/a", "succeeded"), listed(22, "/work/c", "succeeded")], later());
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("node@20 is used in 2 projects.");
  });

  it("drop it once, and leave nothing to say a second time", async () => {
    await queue();
    taskListener([listed(21, "/work/a", "succeeded"), listed(22, "/work/c", "succeeded")]);
    vi.mocked(snack).mockClear();
    taskListener([listed(21, "/work/a", "succeeded"), listed(22, "/work/c", "succeeded")]);
    expect(snack).not.toHaveBeenCalled();
  });

  // A run that ends and drops its first tasks between two lists: the first task is in no list, since the computer forgot it before the list that
  // was asked for after the answer, and the change did not wait for ever for it (its group could not be used again until the page was loaded).
  it("end where a list that was asked for after the answer lacks a task that no list held, which the computer has forgotten", async () => {
    await queue();
    vi.mocked(snack).mockClear();
    taskListener([listed(22, "/work/c", "running")]);
    expect(snack).not.toHaveBeenCalled();
    expect(changing("web")).toBe(true);
    taskListener([listed(22, "/work/c", "succeeded")]);
    // What is told of is what is said: the task that was forgotten is not among those that were done, and what it did is not known.
    expect(said()).toEqual([["node@20 is used in 1 project.", "Undo"]]);
    expect(changing("web")).toBe(false);
  });

  it("end where \"Clear finished\" emptied the list before any list held the tasks, and say nothing, since none is known to have been done", async () => {
    await queue();
    vi.mocked(snack).mockClear();
    taskListener([]);
    expect(changing("web")).toBe(false);
    expect(snack).not.toHaveBeenCalled();
    // What the computer gives back where the clearing is undone is not a change that the page waits for any more.
    taskListener([listed(21, "/work/a", "succeeded"), listed(22, "/work/c", "succeeded")]);
    expect(snack).not.toHaveBeenCalled();
  });

  it("count a task that ended in a list and was cleared since, among those that were done, as the last list that held it says", async () => {
    await queue();
    vi.mocked(snack).mockClear();
    taskListener([listed(21, "/work/a", "succeeded"), listed(22, "/work/c", "running")]);
    // "Clear finished": the first task, which ended, is gone from the list, and the second ends later.
    taskListener([listed(22, "/work/c", "running")]);
    expect(snack).not.toHaveBeenCalled();
    taskListener([listed(22, "/work/c", "succeeded")]);
    expect(said()).toEqual([["node@20 is used in 2 projects.", "Undo"]]);
    // Its Undo takes both projects back.
    state.projects = { projects: ["/work/a", "/work/c"].map((path) => ({ path, name: path, tools: [{ sdk: "node", required: "20" }] })), suggestions: [] } as never;
    undoOf()();
    return vi.waitFor(() => expect(queueTask).toHaveBeenCalledTimes(2));
  });

  it("do not count a task that was seen unfinished and is gone from a later list: it ended, and how is not known", async () => {
    await queue();
    vi.mocked(snack).mockClear();
    taskListener([listed(21, "/work/a", "running"), listed(22, "/work/c", "running")]);
    taskListener([listed(22, "/work/c", "succeeded")]);
    expect(said()).toEqual([["node@20 is used in 1 project.", "Undo"]]);
  });

  // The process of a task that is cancelled while it runs goes on until vfox has stopped it, which the computer says with finishedAt: what it
  // had done is not done before, and the change that waited for it is not over, nor can its Undo be pressed while vfox still works on a project.
  it("wait for a task that was cancelled while it ran until it has stopped, which is when the computer says when it finished", async () => {
    await queue();
    vi.mocked(snack).mockClear();
    taskListener([listed(21, "/work/a", "succeeded"), listed(22, "/work/c", "cancelled")]);
    expect(snack).not.toHaveBeenCalled();
    expect(changing("web")).toBe(true);
    taskListener([listed(21, "/work/a", "succeeded"), listed(22, "/work/c", "cancelled", { finishedAt: "2026-12-11T17:00:00Z" })]);
    expect(said()).toEqual([["node@20 is used in 1 project.", "Undo"]]);
    expect(changing("web")).toBe(false);
  });
});

describe("the group that has its version changed", () => {
  const listed = (id: number, status: Task["status"]) => ({ id, operation: "use", sdk: "node", version: "20", path: "/work/a", status }) as Task;

  it("is busy from the moment that the computer is asked until the tasks that it queued have ended", async () => {
    expect(changing("web")).toBe(false);
    let answer!: (use: object) => void;
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => (answer = resolve)));
    const asked = useInGroup("web", "node", "20");
    expect(changing("web")).toBe(true);
    // Another group is not: the guard is the group's own.
    expect(changing("api")).toBe(false);
    answer({ tasks: [{ id: 31 }], skipped: [], before: { "/work/a": "18" } });
    await asked;
    expect(changing("web")).toBe(true);
    taskListener([listed(31, "running")]);
    expect(changing("web")).toBe(true);
    taskListener([listed(31, "succeeded")]);
    expect(changing("web")).toBe(false);
  });

  it("is not busy where the computer refused, or queued no task", async () => {
    vi.mocked(api).mockRejectedValueOnce(new ApiError("No such group.", 404, "noSuchGroup"));
    await useInGroup("web", "node", "20");
    expect(changing("web")).toBe(false);
    vi.mocked(api).mockResolvedValueOnce({ tasks: [], skipped: [], before: {} });
    await useInGroup("web", "node", "20");
    expect(changing("web")).toBe(false);
  });
});
