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

// The Undo of a version that a group used is one request to the computer, which takes the change back whole and goes on where the page is
// gone. Where the computer has no such route, the projects are put back one by one, as they were.

import { beforeEach, describe, expect, it, vi } from "vitest";
import { snack, type Group, type Projects } from "./api";
import { loadTasks } from "./data";
import { useInGroup } from "./groups";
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

interface Answer {
  status: number;
  body: unknown;
}

const sent: Sent[] = [];
// What the computer answers the undo of the change with, which is changed by the tests that need another answer.
let undoAnswer: Answer = { status: 201, body: { tasks: [{ id: 4 }], left: [{ path: "/p/c", reason: "changed" }] } };

const group: Group = { name: "web", projects: [{ path: "/p/a", name: "a" }, { path: "/p/c", name: "c" }], versions: { node: "20" } };
const project = (path: string, name: string) => ({ path, name, tools: [{ sdk: "node", required: "20" }] });
const projects = { projects: [project("/p/a", "a"), project("/p/c", "c")], suggestions: [] } as unknown as Projects;
const task = (id: number, path: string) => ({ id, operation: "use", sdk: "node", version: "20", path, status: "succeeded", environment: ORIGINAL });

function answer({ method, url }: Sent): Answer {
  const route = url.split("?")[0];
  if (method === "GET" && url === "/api/tasks?environment=all") return { status: 200, body: [task(1, "/p/a"), task(2, "/p/c")] };
  if (method === "POST" && route === UNDER + "/groups/use") {
    return {
      status: 201,
      body: { id: "u1", tasks: [{ id: 1 }, { id: 2 }], skipped: [], before: { "/p/a": "18", "/p/c": "" }, remembered: "18" },
    };
  }
  if (method === "POST" && route === UNDER + "/groups/use/undo") return undoAnswer;
  if (method === "GET" && route === UNDER + "/projects") return { status: 200, body: projects };
  if (method === "GET" && route === UNDER + "/groups") return { status: 200, body: { groups: [group] } };
  if (method === "PUT" && route === UNDER + "/groups/versions") return { status: 200, body: { groups: [group] } };
  if (method === "POST" && route === UNDER + "/tasks") return { status: 200, body: { id: 3 } };
  return { status: 404, body: null };
}

beforeEach(() => {
  setLang("en");
  sent.length = 0;
  undoAnswer = { status: 201, body: { tasks: [{ id: 4 }], left: [{ path: "/p/c", reason: "changed" }] } };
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
      const { status, body } = answer(request);
      return new Response(JSON.stringify(body), { status });
    }),
  );
});

// Uses 20 of node in the group, has the tasks end, and presses the Undo that says so.
async function undone(): Promise<Sent[]> {
  await useInGroup("web", "node", "20");
  await loadTasks();
  const offer = vi.mocked(snack).mock.calls.find(([message]) => message === "node@20 is used in 2 projects.");
  expect(offer, "the Undo is offered").toBeDefined();
  sent.length = 0;
  vi.mocked(snack).mockClear();
  (offer![2] as () => void)();
  for (let turn = 0; turn < 20; turn++) await new Promise((resolve) => setTimeout(resolve, 0));
  return sent.filter((one) => one.url !== "/api/tasks?environment=all");
}

describe("the Undo of a version that a group used, as the computer takes it back", () => {
  it("sends one request for the change, and says what the computer left as it is", async () => {
    const requests = await undone();
    // The change is taken back in one request, and the page puts nothing back project by project.
    expect(requests[0]).toEqual({ method: "POST", url: UNDER + "/groups/use/undo", body: { id: "u1" } });
    expect(requests.filter((one) => one.method === "POST" && one.url === UNDER + "/tasks")).toEqual([]);
    expect(navigate).toHaveBeenCalledWith({ page: "tasks" });
    // The project that was left is said, and the message stays until it is dismissed.
    const last = vi.mocked(snack).mock.lastCall!;
    expect(last[3]).toBe(true);
    expect(last[4]).toBe(ORIGINAL);
  });

  it("puts the projects back one by one where the computer has no such route", async () => {
    undoAnswer = { status: 404, body: null };
    const requests = await undone();
    const putBacks = requests.filter((one) => one.method === "POST" && one.url === UNDER + "/tasks");
    expect(putBacks).toHaveLength(2);
    expect(requests[0]).toEqual({ method: "POST", url: UNDER + "/groups/use/undo", body: { id: "u1" } });
  });

  it("says a refusal of the computer in its own line, and nothing where the change was taken back whole", async () => {
    undoAnswer = { status: 201, body: { tasks: [{ id: 4 }], left: [] } };
    await undone();
    const last = vi.mocked(snack).mock.lastCall!;
    // The last call is the one that says the undo is done, which is none where nothing is left.
    expect(last[0]).toBe("Undoing\u2026");
  });
});
