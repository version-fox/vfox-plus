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

// The Undo of a version that a group used goes on in the environment of the change where the page shows another one by then, as the desktop
// does: every request that it makes is about that environment, and nothing that it reads there is shown on the page of the other. The requests
// are those of the page as they are sent, so that each is checked for the address that it went to.

import { beforeEach, describe, expect, it, vi } from "vitest";
import { snack, type Group, type Projects } from "./api";
import { loadTasks, reloadProjectsOf } from "./data";
import { deleteGroup, joinGroup, leaveGroup, useInGroup } from "./groups";
import { setLang } from "./i18n";
import { navigate } from "./router";
import { state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), snack: vi.fn(() => vi.fn()), showError: vi.fn() }));
vi.mock("./router", async (original) => ({ ...(await original<typeof import("./router")>()), navigate: vi.fn() }));

const ORIGINAL = "wsl:Ubuntu";
const UNDER = "/api/environments/wsl%3AUbuntu";

interface Sent {
  method: string;
  url: string;
  body: unknown;
}

const sent: Sent[] = [];
// What the computer answers, and what it does as it is asked, such as the switch of the environment that the person makes meanwhile.
let asked: (request: Sent) => void = () => {};

const group: Group = { name: "web", projects: [{ path: "/p/a", name: "a" }, { path: "/p/c", name: "c" }], versions: { node: "20" } };
const project = (path: string, name: string) => ({ path, name, tools: [{ sdk: "node", required: "20" }] });
const projects = { projects: [project("/p/a", "a"), project("/p/c", "c")], suggestions: [] } as unknown as Projects;
const task = (id: number, path: string) => ({ id, operation: "use", sdk: "node", version: "20", path, status: "succeeded", environment: ORIGINAL });

function answer({ method, url }: Sent): unknown {
  const route = url.split("?")[0];
  if (method === "GET" && url === "/api/tasks?environment=all") return [task(1, "/p/a"), task(2, "/p/c")];
  if (method === "POST" && route === UNDER + "/groups/use") return { tasks: [{ id: 1 }, { id: 2 }], skipped: [], before: { "/p/a": "18", "/p/c": "" }, remembered: "18" };
  if (method === "GET" && route === UNDER + "/projects") return projects;
  if (method === "GET" && route === UNDER + "/groups") return { groups: [group] };
  if (method === "PUT" && route === UNDER + "/groups/versions") return { groups: [{ ...group, versions: { node: "18" } }] };
  if (method === "POST" && route === UNDER + "/tasks") return { id: 3 };
  return null;
}

beforeEach(() => {
  setLang("en");
  sent.length = 0;
  asked = () => {};
  vi.mocked(snack).mockClear();
  vi.mocked(navigate).mockClear();
  state.environment = ORIGINAL;
  state.projects = null;
  state.groups = null;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init: RequestInit = {}) => {
      const request = { method: init.method ?? "GET", url: String(url), body: typeof init.body === "string" ? JSON.parse(init.body) : undefined };
      sent.push(request);
      asked(request);
      return new Response(JSON.stringify(answer(request)), { status: 200 });
    }),
  );
});

// Uses 20 of node in the group, has the tasks end, and presses the Undo that says so, with what the computer does as it is asked (`as`).
async function undone(as: (request: Sent) => void = () => {}): Promise<Sent[]> {
  await useInGroup("web", "node", "20");
  await loadTasks();
  const offer = vi.mocked(snack).mock.calls.find(([message]) => message === "node@20 is used in 2 projects.");
  expect(offer, "the Undo is offered").toBeDefined();
  sent.length = 0;
  vi.mocked(snack).mockClear();
  asked = as;
  (offer![2] as () => void)();
  // Every answer is at hand: a few turns of the clock are long enough for what follows each.
  for (let turn = 0; turn < 20; turn++) await new Promise((resolve) => setTimeout(resolve, 0));
  return sent.filter((one) => one.url !== "/api/tasks?environment=all");
}

const projectsRead = { method: "GET", url: UNDER + "/projects?refresh=true", body: undefined };
const groupsRead = { method: "GET", url: UNDER + "/groups", body: undefined };
const putBack = [
  { method: "POST", url: UNDER + "/tasks", body: { operation: "use", sdk: "node", version: "18", scope: "project", path: "/p/a" } },
  { method: "POST", url: UNDER + "/tasks", body: { operation: "unuse", sdk: "node", scope: "project", path: "/p/c" } },
];
const versionPutBack = { method: "PUT", url: UNDER + "/groups/versions", body: { name: "web", versions: { node: "18" } } };
// What the Undo asks for, where the page shows another environment as the projects are read: what it reads is none of the page's.
const ofTheUndo = [projectsRead, ...putBack, groupsRead, versionPutBack];
// Where the page shows the environment of the change as the projects are read, it takes them, and reads the groups for itself with them.
const shownToo = [projectsRead, groupsRead, ...putBack, groupsRead, versionPutBack];

describe("the Undo of a version that a group used, where the environment is switched while it goes on", () => {
  it("asks for everything in the environment of the change, and shows none of it on the page", async () => {
    const elsewhere = {};
    const requests = await undone((request) => {
      if (request.url === projectsRead.url) {
        // The person switches while the computer reads the projects, and the page shows what the other environment holds.
        state.environment = "local";
        state.projects = elsewhere as never;
        state.groups = elsewhere as never;
      }
    });
    expect(requests).toEqual(ofTheUndo);
    expect(state.projects).toBe(elsewhere);
    expect(state.groups).toBe(elsewhere);
    // Nothing was taken to the page of the tasks of the environment that is shown, and there is nothing to say, as all was put back.
    expect(navigate).not.toHaveBeenCalled();
    expect(vi.mocked(snack).mock.calls.map(([message]) => message)).toEqual(["Undoing\u2026"]);
  });

  it.each([
    ["as the last task is queued", (request: Sent) => (request.body as { path?: string } | undefined)?.path === "/p/c", 0],
    // The groups that the Undo reads are read after its tasks, and not with the projects.
    ["while the groups are read", (request: Sent) => request.url === groupsRead.url && sent.some((one) => one.method === "POST" && one.url === UNDER + "/tasks"), 1],
  ] as const)("puts the version of the group back in the environment of the change where it is switched %s", async (_, when, went) => {
    const elsewhere = {};
    const requests = await undone((request) => {
      if (state.environment !== ORIGINAL || !when(request)) return;
      state.environment = "local";
      state.groups = elsewhere as never;
    });
    expect(requests).toEqual(shownToo);
    expect(state.groups).toBe(elsewhere);
    expect(navigate).toHaveBeenCalledTimes(went);
  });

  it("reads the projects of the environment that is named where the page shows another, and shows them only where it shows that one", async () => {
    const elsewhere = {};
    state.environment = "local";
    state.projects = elsewhere as never;
    expect(await reloadProjectsOf(ORIGINAL)).toEqual(projects);
    expect(sent.map((one) => one.url)).toEqual([projectsRead.url]);
    expect(state.projects).toBe(elsewhere);
  });

  it("goes to the page of the tasks, and shows what it read and wrote, where the environment stays", async () => {
    expect(await undone()).toEqual(shownToo);
    expect(navigate).toHaveBeenCalledWith({ page: "tasks" });
    expect(state.projects).toEqual(projects);
    expect(state.groups).toEqual([{ ...group, versions: { node: "18" } }]);
  });
});

// Taking a project out of a group, putting one in and forgetting a group are offered to be taken back in the environment where they were made,
// wherever the person is: the answer of the computer can come after the person has switched to another environment, whose groups are others.
describe("the Undo of a change of the groups, where the environment is switched", () => {
  const OTHER = "wsl:Debian";
  const changes = [
    ["a project leaves its group", () => leaveGroup("/p/a"), { method: "PUT", url: UNDER + "/groups/members", body: { name: "web", path: "/p/a" } }],
    ["a project joins a group", () => joinGroup("web", "/p/b"), { method: "DELETE", url: UNDER + "/groups/members?path=%2Fp%2Fb", body: undefined }],
    ["a group is forgotten", () => deleteGroup("web"), { method: "POST", url: UNDER + "/groups", body: { name: "web", projects: ["/p/a", "/p/c"], versions: { node: "20" }, index: 0 } }],
  ] as const;

  it.each(changes)("is offered all the same where it is switched while %s, and asks the environment of the change", async (_, change, back) => {
    state.groups = [group];
    asked = () => (state.environment = OTHER);
    await change();
    expect(snack).toHaveBeenCalledTimes(1);
    const [, , undo, , environment] = vi.mocked(snack).mock.lastCall!;
    expect(environment).toBe(ORIGINAL);
    expect(sent.map((one) => one.url.startsWith(UNDER + "/groups"))).toEqual([true]);
    sent.length = 0;
    (undo as () => void)();
    for (let turn = 0; turn < 5; turn++) await new Promise((resolve) => setTimeout(resolve, 0));
    expect(sent).toEqual([back]);
  });

  it.each(changes)("is asked of the environment of the change, whatever the page shows as it is pressed, where %s", async (_, change, back) => {
    state.groups = [group];
    await change();
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    sent.length = 0;
    state.environment = OTHER;
    (undo as () => void)();
    for (let turn = 0; turn < 5; turn++) await new Promise((resolve) => setTimeout(resolve, 0));
    expect(sent).toEqual([back]);
  });
});
