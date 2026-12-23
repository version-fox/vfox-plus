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
import { api, ApiError, showError, snack, type Group, type Task } from "./api";
import { drawn } from "./fake-page";
import { createGroup, deleteGroup, groupMenuItems, groupOfProject, groupSection, groupSummary, joinGroup, leaveGroup, problemText, useInGroup } from "./groups";
import { setLang } from "./i18n";
import { forgetRows } from "./row-memory";
import { state } from "./state";
import { runTask } from "./tasks";

const heard = vi.hoisted(() => ({ listener: (_tasks: never[]) => {} }));
const taskListener = (tasks: Task[]) => heard.listener(tasks as never[]);

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), snack: vi.fn(() => () => {}), showError: vi.fn() }));
vi.mock("./data", async (original) => ({
  ...(await original<typeof import("./data")>()),
  loadGroups: vi.fn(async () => null),
  reloadProjects: vi.fn(async () => state.projects),
  onTasks: (listener: (tasks: Task[]) => void) => void (heard.listener = listener),
}));
vi.mock("./tasks", async (original) => ({ ...(await original<typeof import("./tasks")>()), runTask: vi.fn(async () => true), cancelTask: vi.fn() }));


const web: Group = { name: "web", projects: [{ path: "/work/a", name: "a" }, { path: "/work/b", name: "b", problem: "missing" }], versions: { node: "22" } };
const answer = (groups: Group[]) => vi.mocked(api).mockResolvedValue({ groups });
const undoOf = () => vi.mocked(snack).mock.lastCall![2] as () => void;

beforeEach(() => {
  setLang("en");
  vi.mocked(api).mockReset();
  vi.mocked(snack).mockClear();
  vi.mocked(showError).mockReset();
  vi.mocked(runTask).mockClear();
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
});

describe("using a version in a group", () => {
  const task = (id: number, path: string, status: Task["status"]) => ({ id, operation: "use", sdk: "node", version: "20", path, status }) as Task;

  it("says what it queued, and once the tasks ended what it did, with Undo that has each project use what it used before", async () => {
    vi.mocked(api).mockResolvedValue({ tasks: [{ id: 1 }, { id: 2 }], skipped: [{ path: "/work/b", name: "b", problem: "missing" }], before: { "/work/a": "18" } });
    expect(await useInGroup("web", "node", "20")).toBeNull();
    expect(api).toHaveBeenCalledWith("/api/groups/use", { method: "POST", body: JSON.stringify({ name: "web", sdk: "node", version: "20" }) });
    expect(showError).toHaveBeenCalledWith("Left out: b: The folder is missing.");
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
    await vi.waitFor(() => expect(runTask).toHaveBeenCalledTimes(2));
    expect(vi.mocked(runTask).mock.calls.map(([request]) => request)).toEqual([
      { operation: "use", sdk: "node", version: "18", scope: "project", path: "/work/a" },
      { operation: "unuse", sdk: "node", scope: "project", path: "/work/c" },
    ]);
  });

  it("answers the reason where the computer refused", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("No such group.", 404, "noSuchGroup"));
    expect(await useInGroup("gone", "node", "20")).toBe("No such group.");
  });
});
