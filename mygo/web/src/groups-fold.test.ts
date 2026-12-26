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
import { api, ApiError, showError, snack, type Group, type Project, type Task } from "./api";
import { taskReadsSoFar } from "./data";
import { bound, drawn } from "./fake-page";
import { groupSection, groupStep, joinGroup, openGroup, openNewGroup } from "./groups";
import { setLang } from "./i18n";
import { settleTime } from "./motion";
import { SPRINGS } from "./spring";
import { openMenu, openSheet, type MenuItem, type Sheet } from "./overlay";
import { takeDrop } from "./project-motion";
import { setRenderer } from "./render";
import { forgetRows } from "./row-memory";
import { state } from "./state";

const heard = vi.hoisted(() => ({ listener: (_tasks: never[], _read: number) => {} }));

vi.mock("./api", async (original) => {
  const api = vi.fn();
  // What is asked about an environment that is named is asked of `api` too, so that what the computer answers is told in one place.
  return { ...(await original<typeof import("./api")>()), api, apiIn: vi.fn(async (_environment: string, path: string, opts?: RequestInit) => api(path, opts)), snack: vi.fn(() => () => {}), showError: vi.fn() };
});
vi.mock("./data", async (original) => ({
  ...(await original<typeof import("./data")>()),
  loadGroups: vi.fn(async () => null),
  loadTasks: vi.fn(async () => null),
  reloadProjects: vi.fn(async () => state.projects),
  onTasks: (listener: (tasks: Task[], read: number) => void) => void (heard.listener = listener),
}));
vi.mock("./tasks", async (original) => ({ ...(await original<typeof import("./tasks")>()), runTask: vi.fn(async () => true), cancelTask: vi.fn() }));
vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));

// The groups of the projects come and go on the springs of the lists of the page (docs/en/dev/ui-spec.md#groups-of-projects): the
// section folds in as the first group is made and away as the last one goes, a group does the same in it, and what a sheet of a group
// lists does in the sheet. The style sheet moves the rows (.nrow, notices-style.test.ts); what these keep is which row is arriving and
// which is leaving, and for how long a row that leaves is kept.

const member = (name: string) => ({ path: "/work/" + name, name });
const web: Group = { name: "web", projects: [member("a"), member("b")], versions: { node: "22" } };
const api2: Group = { name: "api", projects: [], versions: {} };

const flat = (part: unknown) => drawn(part).replace(/\s+/g, " ");
const timers: (() => void)[] = [];
const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
const view = () => flat(sheet().body(() => {}));
const press = (id: string) => (bound(sheet().body(() => {}), `id="${id}"`, "@click=") as () => void)();
const count = (text: string, part: string) => text.split(part).length - 1;

beforeEach(() => {
  setLang("en");
  timers.length = 0;
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  vi.stubGlobal("window", { setTimeout: (run: () => void) => timers.push(run), clearTimeout: () => {} });
  vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: (name: string) => (name === "--sp-default-spatial-t" ? "487ms" : "") }));
  vi.stubGlobal("document", { documentElement: {} });
  vi.mocked(api).mockReset();
  vi.mocked(openSheet).mockReset();
  state.environment = "local";
  state.groups = [web];
  state.projects = { projects: [], suggestions: [] };
  forgetRows();
});

afterEach(() => vi.unstubAllGlobals());

describe("the section of the groups on the page of the projects", () => {
  const section = () => flat(groupSection());

  it("is in place where the page is shown with groups, whose rows are in place too", () => {
    const markup = section();
    expect(markup).toContain('id="groupsCard"');
    expect(markup).not.toMatch(/arriving|leaving/);
    expect(timers).toHaveLength(0);
  });

  it("grows in as the first group is made after the page was shown without one, and the group in it is no row of its own", () => {
    state.groups = [];
    expect(section()).toBe("");
    state.groups = [api2];
    const markup = section();
    expect(markup).toMatch(/^<div class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><section class="group" id="groupsCard">/);
    expect(count(markup, "arriving")).toBe(1);
    expect(markup).toContain("data-group=api");
  });

  it("folds away as the last group goes, with what it showed, and cannot be reached while it does", () => {
    section();
    state.groups = [];
    const markup = section();
    expect(markup).toMatch(/^<div class=nrow leaving \?inert=true aria-hidden=true><div class="nclip"><section class="group" id="groupsCard">/);
    // It shows the group that it had, which does not fold away besides: the section goes as a whole.
    expect(markup).toContain("data-group=web");
    expect(count(markup, "leaving")).toBe(1);
  });

  it("is gone once the time of its fold is over, and the page is drawn again for it", () => {
    section();
    state.groups = [];
    section();
    expect(timers).toHaveLength(1);
    timers[0]();
    expect(section()).toBe("");
  });

  it("is a new list where groups come back after it was gone: none of the groups of before leaves in it", () => {
    section();
    state.groups = [];
    section();
    timers[0]();
    section();
    state.groups = [api2];
    const markup = section();
    expect(markup).toContain("data-group=api");
    expect(markup).not.toContain("data-group=web");
    expect(count(markup, "leaving")).toBe(0);
    // ... and the group is no row that arrives besides the section, which does.
    expect(count(markup, "arriving")).toBe(1);
  });

  it("comes back where a group is made while the last one still folds away: it stops folding away, and has the group", () => {
    section();
    state.groups = [];
    section();
    state.groups = [api2];
    const markup = section();
    expect(markup).toMatch(/^<div class=nrow \?inert=false aria-hidden=><div class="nclip"><section class="group" id="groupsCard">/);
    expect(markup).toContain("data-group=api");
  });

  it("folds a group in as one is made while there are others, and away as one goes, while the section stays", () => {
    section();
    state.groups = [web, api2];
    let markup = section();
    const stays = /^<div class=nrow \?inert=false aria-hidden=><div class="nclip"><section class="group" id="groupsCard">/;
    expect(markup).toMatch(/class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><div class="item linkrow" data-group=api>/);
    expect(markup).toMatch(stays);
    state.groups = [web];
    markup = section();
    expect(markup).toMatch(/class=nrow leaving \?inert=true aria-hidden=true><div class="nclip"><div class="item linkrow" data-group=api>/);
    expect(markup).toMatch(stays);
  });

  it("has no row that arrives for the groups that are read after the page was shown: it had none to fold in", () => {
    state.groups = null;
    expect(section()).toBe("");
    state.groups = [web];
    expect(section()).not.toMatch(/arriving|leaving/);
  });

  it("is in place at once for a person who asks for less motion, and keeps no row", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    section();
    state.groups = [];
    expect(section()).toBe("");
    state.groups = [web, api2];
    expect(section()).not.toMatch(/arriving|leaving/);
    expect(timers).toHaveLength(0);
  });
});

describe("the sheet of a group", () => {
  const joined = (...names: string[]): Group => ({ ...web, projects: names.map(member) });

  it("lists its projects and versions in place as it opens", () => {
    openGroup("web");
    const markup = view();
    expect(markup).toContain('id="groupMembers"');
    expect(markup).toContain('id="groupVersions"');
    expect(markup).not.toMatch(/arriving|leaving/);
  });

  it("grows a project in as it joins, and folds it away as it leaves", () => {
    openGroup("web");
    view();
    state.groups = [joined("a", "b", "c")];
    expect(view()).toMatch(/class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><div class="item" data-living data-member=\/work\/c>/);
    state.groups = [joined("a", "c")];
    expect(view()).toMatch(/class=nrow leaving \?inert=true aria-hidden=true><div class="nclip"><div class="item" data-living data-member=\/work\/b>/);
  });

  it("folds the last project away in its list, which stays for that long, as the line that says there is none grows in", () => {
    openGroup("web");
    view();
    state.groups = [joined()];
    const markup = view();
    expect(markup).toContain('id="groupMembers"');
    expect(count(markup, "leaving")).toBe(2);
    expect(markup).toMatch(/class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><p class="t-body muted">/);
    // The list is gone once its last row has folded away.
    timers.forEach((run) => run());
    const after = view();
    expect(after).not.toContain('id="groupMembers"');
    expect(after).toContain('<p class="t-body muted">');
    expect(after).not.toMatch(/leaving/);
  });

  it("folds the line that says there is no project away where one joins", () => {
    state.groups = [joined()];
    openGroup("web");
    expect(view()).not.toContain('id="groupMembers"');
    state.groups = [joined("a")];
    const markup = view();
    expect(markup).toMatch(/class=nrow leaving \?inert=true aria-hidden=true><div class="nclip"><p class="t-body muted">/);
    expect(markup).toMatch(/class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><div class="item" data-living data-member=\/work\/a>/);
  });

  it("grows a version in as it is set, where the group kept one or none before, and has the list come with the first", () => {
    state.groups = [{ ...web, versions: {} }];
    openGroup("web");
    expect(view()).not.toContain('id="groupVersions"');
    state.groups = [web];
    expect(view()).toMatch(/id="groupVersions"><div class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><div class="item" data-version-of=node>/);
    state.groups = [{ ...web, versions: { node: "22", java: "21" } }];
    const markup = view();
    expect(markup).toMatch(/class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><div class="item" data-version-of=java>/);
    expect(markup).toMatch(/class=nrow arriving[^>]*><div class="nclip"><div class="item" data-version-of=node>/);
  });

  it("has no row of the sheet before in it: what a group opens with is in place, and no project of another leaves", () => {
    state.groups = [web, { ...api2, projects: [member("z")] }];
    openGroup("web");
    view();
    openGroup("api");
    const markup = view();
    expect(markup).toContain("data-member=/work/z");
    expect(markup).not.toContain("data-member=/work/a");
    expect(markup).not.toMatch(/arriving|leaving/);
  });

  it("draws what it has in place again where the person comes back to it from a view that asks something", () => {
    openGroup("web");
    view();
    state.groups = [joined("a", "b", "c")];
    expect(view()).toContain("arriving");
    // ... where the whole view comes in from the side already, so that the rows that arrived do not play their arrival once more.
    press("groupSetVersion");
    expect(sheet().step!()).toBe(1);
    const asking = sheet().body(() => {});
    (bound(asking, "data-autofocus", "@click=") as () => void)?.();
    expect(sheet().step!()).toBe(0);
    expect(view()).not.toMatch(/arriving|leaving/);
  });
});

describe("the steps of the sheet of a group", () => {
  it("lie in the order that the flow goes: a group that is shown is the first, and what asks about it comes after", () => {
    expect([
      groupStep({ view: "group", home: "group", from: "" }),
      groupStep({ view: "name", home: "group", from: "web" }),
      groupStep({ view: "version", home: "group", from: "" }),
    ]).toEqual([0, 1, 1]);
  });

  it("lie in the order that the flow goes where a group is made: its name is the first, then the group, then what asks about it", () => {
    expect([
      groupStep({ view: "name", home: "name", from: "" }),
      groupStep({ view: "group", home: "name", from: "" }),
      groupStep({ view: "name", home: "name", from: "api" }),
      groupStep({ view: "version", home: "name", from: "" }),
    ]).toEqual([0, 1, 2, 2]);
  });

  it("are those of the sheet as a person goes through it", async () => {
    vi.mocked(api).mockResolvedValue({ groups: [web, api2] });
    openNewGroup();
    const step = () => sheet().step!();
    const body = () => sheet().body(() => {});
    expect(step()).toBe(0);
    (bound(body(), 'id="groupName"', "@input=") as (event: unknown) => void)({ target: { value: "api" } });
    await (bound(body(), "<form", "@submit=") as (event: unknown) => Promise<void>)({ preventDefault: () => {} });
    expect(step()).toBe(1);
    press("groupSetVersion");
    expect(step()).toBe(2);
    (bound(body(), "data-autofocus", "@click=") as () => void)();
    expect(step()).toBe(1);
    press("groupRename");
    expect(step()).toBe(2);
  });

  it("make the sheet of a group that is opened move: its views are steps", () => {
    openGroup("web");
    expect(sheet().step).toBeTypeOf("function");
    openNewGroup();
    expect(sheet().step).toBeTypeOf("function");
  });
});

// A project that a group takes flies into the list of its sheet from the button that opened the menu that added it (project-motion.ts), and the
// rows that a change of the groups puts in other places glide to them (FLIP, motion.ts) and do not jump.
describe("the project that a group takes", () => {
  const project = (name: string): Project => ({ path: "/work/" + name, name, source: "added", loading: false, file: true, tools: [], missing: 0 }) as Project;

  it("flies into the list of the sheet from the button that opened the menu that added it", () => {
    state.projects = { projects: [project("a"), project("c")], suggestions: [] };
    openGroup("web");
    const button = { getBoundingClientRect: () => ({ left: 20, top: 10, width: 120, height: 40 }) };
    (bound(sheet().body(() => {}), 'id="groupAddProject"', "@click=") as (event: unknown) => void)({ currentTarget: button });
    const items = vi.mocked(openMenu).mock.lastCall![1] as MenuItem[];
    expect(vi.mocked(openMenu).mock.lastCall![0]).toBe(button);
    // Only the project that is not in the group is offered, and it is the one that has the place.
    expect(items).toHaveLength(1);
    items[0].onclick!();
    expect(takeDrop("member:/work/c")).toEqual({ left: 20, top: 10, width: 120, height: 40 });
    expect(takeDrop("member:/work/c")).toBeNull();
  });

  it("leaves no place of the button behind where the computer refused it, as no row follows", async () => {
    state.projects = { projects: [project("a"), project("c")], suggestions: [] };
    openGroup("web");
    const button = { getBoundingClientRect: () => ({ left: 20, top: 10, width: 120, height: 40 }) };
    (bound(sheet().body(() => {}), 'id="groupAddProject"', "@click=") as (event: unknown) => void)({ currentTarget: button });
    vi.mocked(api).mockRejectedValue(new ApiError("No such group.", 404, "noSuchGroup"));
    vi.mocked(showError).mockClear();
    (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[])[0].onclick!();
    await vi.waitFor(() => expect(showError).toHaveBeenCalledWith("No such group."));
    expect(takeDrop("member:/work/c")).toBeNull();
  });

  // The menu of "Add project" lists the projects that the group does not hold by their names: two folders of one name read the same, and
  // the entries were keyed by what they read.
  describe("is offered in a menu whose entries tell two folders of one name apart", () => {
    const at = (path: string): Project => ({ ...project(path.split("/").pop()!), path }) as Project;
    const offered = () => {
      openGroup("web");
      (bound(sheet().body(() => {}), 'id="groupAddProject"', "@click=") as (event: unknown) => void)({ currentTarget: {} });
      return vi.mocked(openMenu).mock.lastCall![1] as MenuItem[];
    };

    it("by the folder that holds each, and by their paths", () => {
      state.projects = { projects: [at("/home/a/app"), at("/home/b/app"), at("/home/a/web")], suggestions: [] };
      const items = offered();
      expect(items.map((item) => item.label)).toEqual(["app · a", "app · b", "web"]);
      expect(items.map((item) => item.key)).toEqual(["/home/a/app", "/home/b/app", "/home/a/web"]);
      // The item that is pressed puts its own project in, and not the one of the same name.
      expect(new Set(items.map((item) => item.key)).size).toBe(3);
    });

    it("by as many folders as they need, and keeps the name of the group that holds the project beside it", () => {
      state.groups = [web, { ...api2, projects: [{ path: "/x/a/app", name: "app" }] }];
      state.projects = { projects: [at("/x/a/app"), at("/y/a/app"), at("/work/c")], suggestions: [] };
      expect(offered().map((item) => item.label)).toEqual(["app · x/a (now in api)", "app · y/a", "c"]);
    });

    it("by no more than the name where there is no other of it, which is what a list of names has always shown", () => {
      state.projects = { projects: [at("/work/c"), at("/home/a/app")], suggestions: [] };
      expect(offered().map((item) => item.label)).toEqual(["c", "app"]);
    });
  });
});

// The row of a member of the sheet says its folder under its name, which tells two members of one name apart to the eye. What reads the button that
// takes it out hears the name of the button and not the row, so that the name of the button tells them apart too, by where they are
// (`app · a`, `app · b`; project-model.ts: namesApart, among the members of the group), as the desktop names it (mygo/ui/groups.go). The tooltip says what the
// button does, as every row has it, and the row keeps the name that it was given.
describe("the buttons that take a project out of a group, in its sheet", () => {
  const holding = (...paths: string[]): Group => ({ ...web, projects: paths.map((path) => ({ path, name: path.split("/").pop()! })) });
  /** The buttons of the sheet as it is drawn: the folder of the project that each takes out, what it is called to assistive technology, and its tooltip. */
  const buttons = () => [...view().matchAll(/data-leave=(\S+) aria-label=(.*?) title=(.*?) @click=/g)].map(([, path, label, tip]) => [path, label, tip]);

  it.each([
    ["en", "Remove from group", ["app · a", "app · b", "c"], "Remove from group "],
    ["zh", "移出分组", ["app · a", "app · b", "c"], "移出分组 "],
  ] as const)("tell two members of one name apart by where they are, and leave a name that is the only one of the group bare (%s)", (language, action, names, prefix) => {
    setLang(language);
    state.groups = [holding("/a/app", "/b/app", "/work/c")];
    openGroup("web");
    expect(buttons()).toEqual([
      ["/a/app", prefix + names[0], action],
      ["/b/app", prefix + names[1], action],
      ["/work/c", prefix + names[2], action],
    ]);
    // The rows say the name that the project has and its folder: the folder is what tells them apart there.
    const markup = view();
    expect(count(markup, "<b>app</b>")).toBe(2);
    expect(markup).toContain("title=/a/app>/a/app</span>");
    expect(markup).toContain("title=/b/app>/b/app</span>");
  });

  it.each([
    ["en", "Remove from group "],
    ["zh", "移出分组 "],
  ] as const)("name each by its own name where the members are called differently, as they were (%s)", (language, prefix) => {
    setLang(language);
    state.groups = [holding("/a/app", "/work/c")];
    openGroup("web");
    expect(buttons().map(([, label]) => label)).toEqual([prefix + "app", prefix + "c"]);
  });

  it("tell them apart by as many folders as they need, among the members of the group and not among all the projects of the page", () => {
    // Another project of the page is called app too, which the group does not hold: the members need one folder each.
    state.projects = { projects: [{ path: "/z/a/app", name: "app" }], suggestions: [] } as never;
    state.groups = [holding("/x/a/app", "/y/a/app", "/y/b/app")];
    openGroup("web");
    expect(buttons().map(([, label]) => label.replace(/^Remove from group /, ""))).toEqual(["app · x/a", "app · y/a", "app · y/b"]);
    // Another group, opened anew: it does not keep the rows of this one.
    forgetRows();
    state.groups = [holding("/a/app", "/b/app")];
    openGroup("web");
    expect(buttons().map(([, label]) => label.replace(/^Remove from group /, ""))).toEqual(["app · a", "app · b"]);
  });

  it("name the member that is left by its own name once the other leaves, as the group has one of the name now, and the one that folds away as it is known", () => {
    state.groups = [holding("/a/app", "/b/app")];
    openGroup("web");
    expect(buttons().map(([, label]) => label)).toEqual(["Remove from group app · a", "Remove from group app · b"]);
    state.groups = [holding("/b/app")];
    // The row of the member that left stays while it folds away, with the name that it has.
    expect(buttons()).toEqual([
      ["/a/app", "Remove from group app", "Remove from group"],
      ["/b/app", "Remove from group app", "Remove from group"],
    ]);
  });
});

// "Use again" asks the computer to queue the tasks of a version that the group keeps once more: a second press while the first goes on
// would queue them twice, with two Undo of which the second restores nothing.
describe("the button that uses a version of a group again", () => {
  const heldAgain = () => bound(sheet().body(() => {}), "data-again=", "?disabled=");
  const pressAgain = () => (bound(sheet().body(() => {}), "data-again=", "@click=") as () => void)();
  const queued = (ids: number[]) => ({ tasks: ids.map((id) => ({ id })), skipped: [], before: { "/work/a": "20" } });
  const listed = (id: number, status: Task["status"]) => ({ id, operation: "use", sdk: "node", version: "22", path: "/work/a", status }) as Task;
  const asked = () => vi.mocked(api).mock.calls.filter(([path]) => path === "/api/groups/use").length;

  it("is disabled from its press until the tasks that it queued have ended, and a second press before that asks nothing", async () => {
    openGroup("web");
    expect(heldAgain()).toBe(false);
    let answer!: (use: object) => void;
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => (answer = resolve)));
    pressAgain();
    expect(heldAgain()).toBe(true);
    // A double tap: the second press comes before the page is drawn again with the button disabled.
    pressAgain();
    expect(asked()).toBe(1);
    vi.mocked(snack).mockClear();
    answer(queued([7]));
    await vi.waitFor(() => expect(vi.mocked(snack)).toHaveBeenCalledTimes(1));
    expect(heldAgain()).toBe(true);
    pressAgain();
    expect(asked()).toBe(1);
    heard.listener([listed(7, "running")] as never[], taskReadsSoFar() + 1);
    expect(heldAgain()).toBe(true);
    heard.listener([listed(7, "succeeded")] as never[], taskReadsSoFar() + 1);
    expect(heldAgain()).toBe(false);
    // The tasks have ended: the version may be used again, which asks the computer once more.
    vi.mocked(api).mockResolvedValue(queued([8]));
    pressAgain();
    expect(asked()).toBe(2);
    await vi.waitFor(() => expect(heldAgain()).toBe(true));
    heard.listener([listed(8, "succeeded")] as never[], taskReadsSoFar() + 1);
  });

  it("is enabled again where the computer refused, and where it queued nothing", async () => {
    openGroup("web");
    vi.mocked(api).mockRejectedValueOnce(new Error("No such group."));
    pressAgain();
    await vi.waitFor(() => expect(heldAgain()).toBe(false));
    vi.mocked(api).mockResolvedValueOnce({ tasks: [], skipped: [], before: {} });
    pressAgain();
    await vi.waitFor(() => expect(asked()).toBe(2));
    await vi.waitFor(() => expect(heldAgain()).toBe(false));
  });

  it("is disabled for a group without a project, as before", () => {
    state.groups = [{ ...web, projects: [] }];
    openGroup("web");
    expect(heldAgain()).toBe(true);
  });
});

describe("the rows that a change of the groups moves", () => {
  const row = (top: number) => {
    const found = { top, animate: vi.fn(() => ({}) as Animation), getBoundingClientRect: () => ({ left: 0, top: found.top, width: 300, height: 60 }) };
    return found;
  };
  afterEach(() => setRenderer(() => {}));

  it("glide to their new places, from where they were drawn, and the rows that stay do not move", async () => {
    // The summary of a group says more, which makes its row taller and pushes the row below it down.
    const rows = [row(100), row(164)];
    vi.stubGlobal("document", { documentElement: {}, querySelectorAll: () => rows });
    setRenderer(() => void (rows[1].top = 200));
    vi.mocked(api).mockResolvedValue({ groups: [web, api2] });
    await joinGroup("web", "/work/c");
    // What the computer said is shown, drawn at once.
    expect(state.groups).toEqual([web, api2]);
    expect(rows[0].animate).not.toHaveBeenCalled();
    expect(rows[1].animate).toHaveBeenCalledTimes(1);
    const [keyframes, options] = rows[1].animate.mock.calls[0] as unknown as [Keyframe[], KeyframeAnimationOptions];
    // It sets off where it was drawn, 36 px above where it is, and ends where it is, on the default spatial spring.
    expect(keyframes[0].transform).toBe("translate(0px,-36px)");
    expect(keyframes[keyframes.length - 1].transform).toBe("translate(0px,0px)");
    expect(options.duration).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000, 6);
  });

  it("do not glide for a person who asks for less motion, which has the page drawn at once all the same", async () => {
    const rows = [row(100), row(164)];
    vi.stubGlobal("document", { documentElement: {}, querySelectorAll: () => rows });
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    setRenderer(() => void (rows[1].top = 200));
    vi.mocked(api).mockResolvedValue({ groups: [web, api2] });
    await joinGroup("web", "/work/c");
    expect(state.groups).toEqual([web, api2]);
    expect(rows[1].animate).not.toHaveBeenCalled();
  });

  it("are none where the page has no rows to ask for, as in a test that draws without a page", async () => {
    vi.mocked(api).mockResolvedValue({ groups: [web, api2] });
    await joinGroup("web", "/work/c");
    expect(state.groups).toEqual([web, api2]);
  });
});
