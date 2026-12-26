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

// The snack bars that offer to take back or cancel what was done stay as the person goes to another environment, named after their own there,
// and their button asks the environment of the change, whatever the page shows. The snack bars are those of the page (api.ts: snack), the
// environment is switched as the person switches it (environments.ts), and the requests are those that are sent, so that each is checked for the
// address that it went to.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { showError, snack, type Group, type Project, type Task } from "./api";
import { configSection } from "./config";
import { loadEnvironments, selectEnvironment } from "./environments";
import { allBound, bound } from "./fake-page";
import { findingTitle, ignoreFinding, stopIgnoring } from "./findings";
import { deleteGroup, joinGroup, leaveGroup, openGroup, useInGroup } from "./groups";
import { setLang, t, tf, tn } from "./i18n";
import { finding, project as noticeOfProject, storeOf } from "./notice-fixtures";
import { markAllRead, markNotices } from "./notices-actions";
import { openMenu, openSheet, type MenuItem, type Sheet } from "./overlay";
import { applyPlan } from "./plan";
import { removeProject, removeTool } from "./project-actions";
import { navigate } from "./router";
import { FakeStack, stubStack } from "./snack-fake";
import { state } from "./state";
import { taskTitle } from "./task-text";
import { cancelTask, retryTask, watchTasks } from "./tasks";

vi.mock("./overlay", () => ({ closeOverlays: vi.fn(), openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./router", async (original) => ({ ...(await original<typeof import("./router")>()), navigate: vi.fn(), goUp: vi.fn() }));
// What the banner of the foot of the page says: the snack bars are those of the page.
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), showError: vi.fn() }));

const A = "wsl:Ubuntu";
const B = "local";
const UNDER_A = "/api/environments/wsl%3AUbuntu";

interface Sent {
  method: string;
  url: string;
  body: unknown;
}

/** A request of the route `path`, such as `/plan/undo`, of the environment A. */
const under = (method: string, path: string, body?: unknown): Sent => ({ method, url: UNDER_A + path, body });

const sent: Sent[] = [];
// What the computer does as it is asked, such as the switch of the environment that the person makes meanwhile.
let asked: (request: Sent) => void = () => {};
// The requests that the computer refuses, in these words, and those that it takes but cannot write the settings of.
let refusal: (request: Sent) => boolean = () => false;
let unsaved: (request: Sent) => boolean = () => false;
const WORDS = "That environment is busy.";
// What the computer holds of an environment: the list of the tasks, which is one for them all, the answer to the undo of a plan, and the
// value of a setting of vfox; and the environments that it has.
let computer: { tasks: object[]; undone: object; required: string; registry: string; environments: object[] };
let stack: FakeStack;

const MIRROR = "https://mirror.example";
const GROUP: Group = { name: "web", projects: [{ path: "/p/a", name: "a" }, { path: "/p/c", name: "c" }], versions: { node: "20" } };
// The groups of this computer, which are none of those of A.
const GROUP_OF_B: Group = { name: "docs", projects: [], versions: {} };
const LOCAL_ENVIRONMENT = { id: B, kind: "local", name: "", running: true };
const UBUNTU = { id: A, kind: "wsl", name: "Ubuntu", running: true };
const tool = { sdk: "java", required: "21", plugin: true, current: "21" };
const shop = (required = tool.required) => ({ path: "/work/shop", name: "shop", source: "added", loading: false, file: true, tools: [{ ...tool, required }], missing: 0 }) as unknown as Project;
const inventory = (value: string) => ({
  vfox: { availability: "ready", version: "1.1.0" },
  installed: { value: [] },
  registry: { value: [] },
  config: { value: [{ Key: "registry.address", Value: value }] },
  features: [],
});

function answer({ method, url, body }: Sent): unknown {
  const route = url.replace(/^\/api\/environments\/[^/]+/, "/api").split("?")[0];
  const what = method + " " + route;
  if (what === "GET /api/environments") return { environments: computer.environments, discovering: false };
  if (what === "GET /api/tasks") return computer.tasks;
  if (what === "GET /api/tasks/3") return { id: 3, taken: "21", takenReady: true, takenKnown: true };
  if (what === "POST /api/tasks") return { id: 3 };
  if (what === "POST /api/doctor/ignore") return { rule: "sdk.drift:flutter@3.47.7" };
  if (what === "DELETE /api/doctor/ignore") return {};
  if (what === "GET /api/doctor") return { ok: false, findings: [] };
  if (what === "GET /api/notices") return { notices: [], unread: 0, changed: [] };
  if (what === "POST /api/notices") return { notices: [], unread: 0, changed: (body as { ids?: string[] }).ids ?? ["project:/work/api"] };
  if (what === "DELETE /api/projects") return { projects: [], suggestions: [] };
  if (route === "/api/projects") return { projects: [shop(computer.required)], suggestions: [] };
  if (what === "POST /api/plan/apply") return { id: "r1", plan: {}, tasks: [{ id: 41 }] };
  if (what === "POST /api/plan/cancel") return {};
  if (what === "POST /api/plan/undo") return computer.undone;
  if (what === "POST /api/groups/use") return { tasks: [{ id: 1 }, { id: 2 }], skipped: [], before: { "/p/a": "18", "/p/c": "" }, remembered: "18" };
  if (route === "/api/groups" || route.startsWith("/api/groups/")) return { groups: [url.startsWith(UNDER_A) ? GROUP : GROUP_OF_B] };
  if (what === "POST /api/tasks/1/cancel" || what === "POST /api/tasks/2/cancel") return {};
  if (what === "GET /api/inventory") return inventory(computer.registry);
  if (route === "/api/config") return {};
  throw new Error("unexpected request " + method + " " + url);
}

beforeEach(() => {
  setLang("en");
  sent.length = 0;
  asked = () => {};
  refusal = () => false;
  unsaved = () => false;
  computer = { tasks: [], undone: { tasks: [{ id: 62 }] }, required: tool.required, registry: "", environments: [LOCAL_ENVIRONMENT, UBUNTU] };
  state.environment = A;
  state.environments = { environments: [LOCAL_ENVIRONMENT, UBUNTU] as never, discovering: false };
  state.tasks = [];
  state.tasksLoaded = true;
  state.route = { page: "overview" };
  stack = stubStack();
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {} });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init: RequestInit = {}) => {
      const request = { method: init.method ?? "GET", url: String(url), body: typeof init.body === "string" ? JSON.parse(init.body) : undefined };
      sent.push(request);
      asked(request);
      if (refusal(request)) return new Response(WORDS, { status: 500, headers: { "Content-Type": "text/plain" } });
      if (unsaved(request)) return new Response(JSON.stringify({ error: "Could not save the settings.", code: "settingsNotSaved" }), { status: 500 });
      return new Response(JSON.stringify(answer(request)), { status: 200 });
    }),
  );
  vi.mocked(navigate).mockClear();
  vi.mocked(openMenu).mockReset();
  vi.mocked(openSheet).mockReset();
  vi.mocked(showError).mockClear();
});
afterEach(async () => {
  await settle();
  vi.unstubAllGlobals();
});

// Every answer is at hand: a few turns of the clock are long enough for what follows each.
const settle = async () => {
  for (let turn = 0; turn < 20; turn++) await new Promise((resolve) => setTimeout(resolve, 0));
};

/** What was sent that changes something: not the reads. */
const writes = () => sent.filter((one) => one.method !== "GET");

/** Takes a key of the configuration back to its default, from the menu of its row. */
function resetRegistry(): void {
  state.inventory = inventory(MIRROR) as never;
  (allBound(configSection(), "data-more=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
  (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[])[1].onclick!();
}

interface Offer {
  name: string;
  /** Does what is offered to be taken back, in the environment that is shown. */
  act: () => unknown;
  /** What the snack bar says in its own environment. */
  says: () => string;
  /** What the button of the snack bar sends, in the environment of the change, one request or more in turn. */
  sends: Sent[];
  /** The request of `act` that the computer answers with what is offered to be taken back. */
  done: (request: Sent) => boolean;
  /** What the computer holds as `act` is done. */
  tasks?: object[];
}

const finished = (id: number, path: string) => ({ id, operation: "use", sdk: "node", version: "20", path, status: "succeeded", environment: A });
const to = (method: string, path: string) => (request: Sent) => request.method === method && request.url.split("?")[0] === UNDER_A + path;

const offers: Offer[] = [
  {
    name: "ignoring a finding",
    act: () => ignoreFinding(finding()),
    says: () => tf("findingIgnored", { title: findingTitle(finding()) }),
    sends: [under("DELETE", "/doctor/ignore?rule=sdk.drift%3Aflutter%403.47.7")],
    done: to("POST", "/doctor/ignore"),
  },
  {
    name: "removing a project",
    act: () => {
      state.projects = { projects: [shop()], suggestions: [] };
      return removeProject("/work/shop");
    },
    says: () => tf("projectRemoved", { name: "shop" }),
    sends: [under("POST", "/projects", { path: "/work/shop" })],
    done: to("DELETE", "/projects"),
  },
  {
    name: "marking a notice as read",
    act: () => {
      state.notices = storeOf([noticeOfProject("shop")]);
      return markNotices(["project:/work/shop"], true);
    },
    says: () => tn("noticesMarkedReadOne", "noticesMarkedRead", 1),
    sends: [under("POST", "/notices", { action: "unread", ids: ["project:/work/shop"] })],
    done: to("POST", "/notices"),
  },
  {
    name: "queueing a plan",
    act: () => applyPlan([{ sdk: "nodejs", version: "22" }]),
    says: () => tn("planQueuedOne", "planQueuedMany", 1),
    sends: [under("POST", "/plan/cancel", { id: "r1" })],
    done: to("POST", "/plan/apply"),
  },
  {
    name: "a plan that ran",
    act: () => applyPlan([{ sdk: "nodejs", version: "22" }]),
    says: () => tn("planDoneOne", "planDoneMany", 1),
    sends: [under("POST", "/plan/undo", { id: "r1" })],
    done: to("POST", "/plan/apply"),
    tasks: [{ id: 41, operation: "install", sdk: "nodejs", version: "22", status: "succeeded", environment: A }],
  },
  {
    name: "taking a project out of its group",
    act: () => {
      state.groups = [GROUP];
      return leaveGroup("/p/a");
    },
    says: () => tf("projectGroupLeft", { project: "a", group: "web" }),
    sends: [under("PUT", "/groups/members", { name: "web", path: "/p/a" })],
    done: to("DELETE", "/groups/members"),
  },
  {
    name: "putting a project in a group",
    act: () => {
      state.groups = [GROUP];
      state.projects = { projects: [{ ...shop(), path: "/p/b", name: "b" }], suggestions: [] };
      return joinGroup("web", "/p/b");
    },
    says: () => tf("projectGroupJoined", { project: "b", group: "web" }),
    sends: [under("DELETE", "/groups/members?path=%2Fp%2Fb")],
    done: to("PUT", "/groups/members"),
  },
  {
    name: "forgetting a group",
    act: () => {
      state.groups = [GROUP];
      return deleteGroup("web");
    },
    says: () => tf("projectGroupDeleted", { name: "web" }),
    sends: [under("POST", "/groups", { name: "web", projects: ["/p/a", "/p/c"], versions: { node: "20" }, index: 0 })],
    done: to("DELETE", "/groups"),
  },
  {
    name: "using a version in a group, to cancel it",
    act: () => {
      state.groups = [GROUP];
      return useInGroup("web", "node", "20");
    },
    says: () => tn("projectGroupUsingOne", "projectGroupUsingMany", 2, { sdk: "node", version: "20" }),
    // The number of a task is the computer's, whatever the environment of the task.
    sends: [
      { method: "POST", url: "/api/tasks/1/cancel", body: undefined },
      { method: "POST", url: "/api/tasks/2/cancel", body: undefined },
    ],
    done: to("POST", "/groups/use"),
  },
  {
    name: "a version that a group used",
    act: () => {
      state.groups = [GROUP];
      return useInGroup("web", "node", "20");
    },
    says: () => tn("projectGroupUsedOne", "projectGroupUsedMany", 2, { sdk: "node", version: "20" }),
    // The files of the projects no longer say what the change set, as they are read now: only the version of the group is put back.
    sends: [under("PUT", "/groups/versions", { name: "web", versions: { node: "18" } })],
    done: to("POST", "/groups/use"),
    tasks: [finished(1, "/p/a"), finished(2, "/p/c")],
  },
  {
    name: "resetting a setting of vfox",
    act: resetRegistry,
    says: () => tf("configWasReset", { key: "registry.address" }),
    sends: [under("PUT", "/config", { key: "registry.address", value: MIRROR })],
    done: to("DELETE", "/config"),
  },
  {
    name: "taking a tool out of a project",
    act: () => {
      const project = shop();
      state.projects = { projects: [project], suggestions: [] };
      return removeTool(project, project.tools[0]);
    },
    says: () => tf("projectsToolRemoved", { name: "java", project: "shop" }),
    sends: [under("POST", "/tasks", { operation: "use", sdk: "java", version: "21", scope: "project", path: "/work/shop" })],
    done: to("POST", "/tasks"),
  },
];

/** Does what the offer is of, in A, and waits for what it says. */
async function made(offer: Offer): Promise<string> {
  computer.tasks = offer.tasks ?? [];
  await offer.act();
  await settle();
  const said = offer.says();
  expect(stack.said()).toContain(said);
  return said;
}

/** What the page shows of the environment that it shows. */
const shown = () => [state.projects, state.inventory, state.groups, state.doctor.report, state.notices.confirmed];

/** What the button of the offer sends, which asks no environment but A, of which the reads that go before it are too. */
async function pressed(offer: Offer, said: string): Promise<void> {
  const before = shown();
  vi.mocked(navigate).mockClear();
  sent.length = 0;
  stack.press(said);
  await settle();
  for (const request of offer.sends) expect(sent).toContainEqual(request);
  // Nothing is asked of the environment that is shown: what is not the route of A is of no environment (the tasks).
  expect(sent.filter((one) => !one.url.startsWith(UNDER_A) && !one.url.startsWith("/api/tasks"))).toEqual([]);
  // And the page that shows B stays where it is, with nothing of A in what it shows.
  expect(navigate).not.toHaveBeenCalled();
  expect(shown()).toEqual(before);
}

describe.each(offers)("the snack bar of $name", (offer) => {
  it("stays as another environment is shown, named after its own, and loses the name as its own is shown again", async () => {
    const said = await made(offer);
    selectEnvironment(B);
    expect(stack.said()).toContain("Ubuntu: " + said);
    expect(stack.said()).not.toContain(said);
    selectEnvironment(A);
    expect(stack.said()).toContain(said);
    expect(stack.said()).not.toContain("Ubuntu: " + said);
  });

  it("asks the environment of the change where its button is pressed in another one", async () => {
    const said = await made(offer);
    selectEnvironment(B);
    await pressed(offer, "Ubuntu: " + said);
  });

  it("is offered, named after its environment, where the computer answers once another one is shown", async () => {
    asked = (request) => {
      if (state.environment === A && offer.done(request)) selectEnvironment(B);
    };
    computer.tasks = offer.tasks ?? [];
    await offer.act();
    await settle();
    expect(state.environment).toBe(B);
    const said = "Ubuntu: " + offer.says();
    expect(stack.said()).toContain(said);
    // What the page shows is that of B, which the answer about A is none of.
    expect(navigate).not.toHaveBeenCalled();
    await pressed(offer, said);
  });
});

describe("the snack bars of two environments", () => {
  // Each of the changes that a newer one of the same kind takes the place of, or that would read the same as that of the other.
  it.each(offers.filter((offer) => ["ignoring a finding", "removing a project", "marking a notice as read"].includes(offer.name)))(
    "are kept both, where each is of $name",
    async (offer) => {
      const said = await made(offer);
      selectEnvironment(B);
      await offer.act();
      await settle();
      expect(stack.said()).toEqual(["Ubuntu: " + said, said]);
      selectEnvironment(A);
      expect(stack.said()).toEqual([said, "This computer: " + said]);
    },
  );

  it("leave that of the other where the person takes back what is ignored in one of them", async () => {
    const offer = offers[0];
    const said = await made(offer);
    selectEnvironment(B);
    await offer.act();
    await settle();
    await stopIgnoring({ ...finding(), rule: "sdk.drift:flutter@3.47.7" });
    expect(stack.said()).toEqual(["Ubuntu: " + said]);
  });

  it("have the newer mark of an environment take the place of the older one of the same", async () => {
    for (const name of ["shop", "api"]) {
      state.notices = storeOf([noticeOfProject(name)]);
      await markNotices(["project:/work/" + name], true);
    }
    await settle();
    expect(stack.said()).toEqual([tn("noticesMarkedReadOne", "noticesMarkedRead", 1)]);
  });
});

describe("what an Undo ends with", () => {
  it("is named after the environment of the change while another one is shown, and not once that one is", async () => {
    computer.tasks = [{ id: 41, operation: "install", sdk: "nodejs", version: "22", status: "succeeded", environment: A }];
    computer.undone = { tasks: [] };
    await applyPlan([{ sdk: "nodejs", version: "22" }]);
    await settle();
    selectEnvironment(B);
    stack.press("Ubuntu: " + tn("planDoneOne", "planDoneMany", 1));
    await settle();
    expect(stack.said()).toContain("Ubuntu: " + t("planUndoneNothing"));
    selectEnvironment(A);
    expect(stack.said()).toContain(t("planUndoneNothing"));
  });

  it("is named after it too where it says why a change was left as it is", async () => {
    const project = shop();
    state.projects = { projects: [project], suggestions: [] };
    await removeTool(project, project.tools[0]);
    await settle();
    selectEnvironment(B);
    // The project asks for another version by now, as a terminal of A changed it.
    computer.required = "17";
    stack.press("Ubuntu: " + tf("projectsToolRemoved", { name: "java", project: "shop" }));
    await settle();
    const left = tf("undoAbout", { name: tf("undoItemProject", { name: "java", project: "shop" }), reason: t("undoChangedSince") });
    expect(stack.said()).toContain("Ubuntu: " + left);
    selectEnvironment(A);
    expect(stack.said()).toContain(left);
  });
});

describe("a mark that waits its turn as another environment is shown", () => {
  it("is made in its own, and its Undo offered under its name, which asks that one", async () => {
    state.notices = storeOf([noticeOfProject("shop"), noticeOfProject("api")]);
    // The mark of one notice holds the line until the person has switched; that of all the others waits behind it.
    let release!: () => void;
    const gate = new Promise<void>((resolve) => (release = resolve));
    const answered = vi.mocked(fetch).getMockImplementation()!;
    vi.mocked(fetch).mockImplementationOnce(async (url, init) => (await gate, answered(url, init)));
    const marked = [markNotices(["project:/work/shop"], true), markAllRead()];
    await settle();
    selectEnvironment(B);
    release();
    await Promise.all(marked);
    expect(writes()).toEqual([under("POST", "/notices", { action: "read", ids: ["project:/work/shop"] }), under("POST", "/notices", { action: "read", all: true })]);
    const said = "Ubuntu: " + tn("noticesMarkedReadOne", "noticesMarkedRead", 1);
    expect(stack.said()).toEqual([said]);
    expect(state.notices.confirmed).toBeNull();
    sent.length = 0;
    stack.press(said);
    await settle();
    expect(writes()).toEqual([under("POST", "/notices", { action: "unread", ids: ["project:/work/api"] })]);
  });
});

describe("a snack bar of no environment", () => {
  it("is as it was said whatever environment is shown", () => {
    snack("Cleared 2 finished tasks", t("actionUndo"), () => {});
    selectEnvironment(B);
    expect(stack.said()).toEqual(["Cleared 2 finished tasks"]);
  });
});

/** The person chooses `environment` as the computer is asked the request that `of` takes, which it answers after that. */
const switchAt = (of: (request: Sent) => boolean, environment = B) => {
  asked = (request) => {
    if (of(request)) selectEnvironment(environment);
  };
};
const banners = () => vi.mocked(showError).mock.calls.map(([message]) => message);

describe("a refusal that comes once another environment is shown", () => {
  it("is said with the name of its environment: of ignoring a finding", async () => {
    refusal = to("POST", "/doctor/ignore");
    switchAt(refusal);
    await ignoreFinding(finding());
    await settle();
    expect(banners()).toEqual(["Ubuntu: " + WORDS]);
    expect(stack.said()).toEqual([]);
  });

  const running = { id: 41, operation: "install", sdk: "nodejs", version: "22", status: "running", environment: A } as Task;

  it.each([
    ["cancel", cancelTask],
    ["retry", retryTask],
  ] as const)("is said with the name of the environment of the task: of a %s", async (action, press) => {
    state.tasks = [running];
    refusal = (request) => request.url === "/api/tasks/41/" + action;
    switchAt(refusal);
    await press(41);
    expect(banners()).toEqual(["Ubuntu: " + WORDS]);
  });

  // The dock shows the tasks of every environment: the refusal is of that of the task, whichever is shown.
  it("is said with the name of the environment of a task that is cancelled from the page of another one", async () => {
    state.tasks = [running];
    selectEnvironment(B);
    refusal = (request) => request.url === "/api/tasks/41/cancel";
    await cancelTask(41);
    expect(banners()).toEqual(["Ubuntu: " + WORDS]);
  });

  it("is said as it is where the page shows the environment of the task", async () => {
    state.tasks = [running];
    refusal = (request) => request.url === "/api/tasks/41/cancel";
    await cancelTask(41);
    expect(banners()).toEqual([WORDS]);
  });

  // The tasks that a group queued may not be listed yet as the person presses Cancel.
  it("is said with the name of its environment: of cancelling what a group uses", async () => {
    state.groups = [GROUP];
    await useInGroup("web", "node", "20");
    await settle();
    state.tasks = [];
    selectEnvironment(B);
    refusal = (request) => request.url.endsWith("/cancel");
    stack.press("Ubuntu: " + tn("projectGroupUsingOne", "projectGroupUsingMany", 2, { sdk: "node", version: "20" }));
    await settle();
    expect(banners()).toEqual(["Ubuntu: " + WORDS, "Ubuntu: " + WORDS]);
  });

  it("is said with the name of its environment: of a version that the sheet of a group asked for", async () => {
    state.groups = [GROUP];
    state.inventory = { ...inventory(""), installed: { value: [{ Name: "node", Versions: ["20"], HasCurrent: true, Current: "20" }] } } as never;
    openGroup("web");
    const sheet = vi.mocked(openSheet).mock.lastCall![0] as Sheet;
    const view = () => sheet.body(() => {});
    (bound(view(), 'id="groupSetVersion"', "@click=") as () => void)();
    refusal = to("POST", "/groups/use");
    // The choice of another environment closes what lies over the pages (overlay.ts: closeOverlays), which has no more place for the refusal.
    asked = (request) => {
      if (!refusal(request)) return;
      selectEnvironment(B);
      sheet.onClose!();
    };
    await (bound(view(), "<form", "@submit=") as (event: unknown) => Promise<void>)({ preventDefault: () => {} });
    expect(banners()).toEqual(["Ubuntu: " + WORDS]);
  });
});

describe("a change of the groups that the computer could not save, as the person leaves its environment and comes back", () => {
  // The groups are read again, as the answer holds none.
  it("reads them from the environment of the change, and shows none of another one", async () => {
    state.groups = [GROUP];
    unsaved = to("DELETE", "/groups/members");
    const reading = (request: Sent) => request.method === "GET" && request.url.endsWith("/groups");
    asked = (request) => {
      if (unsaved(request)) selectEnvironment(B);
      else if (reading(request)) selectEnvironment(A);
    };
    await leaveGroup("/p/a");
    await settle();
    expect(sent.filter(reading).map((one) => one.url)).toEqual([UNDER_A + "/groups"]);
    expect(state.groups).toEqual([GROUP]);
  });
});

describe("the reset of a setting, as the person chooses another environment", () => {
  // The inventory of the environment that is shown by then may take long, as over SSH. What the reset left is read without it: what another
  // device changes meanwhile is none of what the reset left, which Undo would else write over.
  it("reads what it left without waiting for the other environment, so that Undo keeps what was changed since", async () => {
    let release!: () => void;
    const held = new Promise<void>((resolve) => (release = resolve));
    const answered = vi.mocked(fetch).getMockImplementation()!;
    vi.mocked(fetch).mockImplementation(async (url, init) => {
      if (String(url) === "/api/inventory") await held;
      return answered(url, init);
    });
    switchAt(to("DELETE", "/config"));
    const said = "Ubuntu: " + tf("configWasReset", { key: "registry.address" });
    try {
      resetRegistry();
      await settle();
      computer.registry = "https://other.example";
    } finally {
      release();
      await settle();
    }
    sent.length = 0;
    stack.press(said);
    await settle();
    expect(writes()).toEqual([]);
    expect(stack.said()).toContain("Ubuntu: " + tf("undoAbout", { name: "registry.address", reason: t("undoChangedSince") }));
  });
});

describe("a snack bar of an environment that is gone", () => {
  it("is still named after it, not after its ID, and so is one that comes later", async () => {
    await loadEnvironments();
    snack("Removed api", t("actionUndo"), () => {}, false, A);
    computer.environments = [LOCAL_ENVIRONMENT];
    await loadEnvironments();
    expect(state.environment).toBe(B);
    expect(stack.said()).toContain("Ubuntu: Removed api");
    // An answer that comes only now, about what was asked of it before it went.
    snack("Removed web", t("actionUndo"), () => {}, false, A);
    expect(stack.said()).toContain("Ubuntu: Removed web");
  });
});

// The computer lists only its own while it still looks for the others, and as one that the page shows is removed elsewhere. What is said of the
// computer's own names it all the same where the page shows another one, by the name that it has among the others.
describe("what is said of the computer while it lists only its own", () => {
  const listed = (...environments: object[]) => {
    state.environments = { environments: environments as never, discovering: true };
  };
  const named = (said: string) => t("envThisComputer") + ": " + said;
  const ignoring = (request: Sent) => request.method === "POST" && request.url === "/api/doctor/ignore";
  const ignored = () => tf("findingIgnored", { title: findingTitle(finding()) });
  const ran = (status: Task["status"]) => ({ id: 5, operation: "install", sdk: "java", version: "21", status, errorMessage: "", environment: B }) as Task;
  /** A task of the computer that ran ends as `status`. */
  const end = (status: Task["status"]) => {
    state.prevTasks = { 5: "running" };
    watchTasks([ran(status)]);
  };
  const done = () => tf("taskSucceeded", { title: taskTitle(ran("succeeded")) });
  const failed = () => tf("taskFailedTitle", { title: taskTitle(ran("failed")) });

  beforeEach(() => {
    state.environment = B;
    listed(LOCAL_ENVIRONMENT);
  });

  /** The person goes to another environment as the computer is asked to ignore, and the list holds only the computer's own by the answer. */
  const leaveAsIgnoring = () => {
    asked = (request) => {
      if (!ignoring(request)) return;
      selectEnvironment(A);
      listed(LOCAL_ENVIRONMENT);
    };
  };

  it("names it on a refusal that comes once the page shows another environment", async () => {
    refusal = ignoring;
    leaveAsIgnoring();
    await ignoreFinding(finding());
    await settle();
    expect(banners()).toEqual([named(WORDS)]);
  });

  it("names it on what is offered to be taken back once the page shows another environment", async () => {
    leaveAsIgnoring();
    await ignoreFinding(finding());
    await settle();
    expect(stack.said()).toEqual([named(ignored())]);
  });

  it.each([
    ["succeeded", done],
    ["failed", failed],
  ] as const)("names it on how a task of it %s, where the page shows another environment", (status, said) => {
    state.environment = A;
    end(status);
    expect(stack.said()).toEqual([named(said())]);
  });

  it("says how a task of it ended as it is while the page shows it", () => {
    end("succeeded");
    end("failed");
    expect(stack.said()).toEqual([done(), failed()]);
  });

  // A failure stays: the computer may find another environment meanwhile, and the person may choose it.
  it("names it on the failure that stays from before another environment was chosen, until its own is shown again", () => {
    end("failed");
    listed(LOCAL_ENVIRONMENT, UBUNTU);
    selectEnvironment(A);
    expect(stack.said()).toEqual([named(failed())]);
    selectEnvironment(B);
    expect(stack.said()).toEqual([failed()]);
  });

  it("names it on a failure of it that stays where the others are listed, whichever is shown", () => {
    listed(LOCAL_ENVIRONMENT, UBUNTU);
    end("failed");
    // Once, also while another environment is shown: the name that the failure was given is not said a second time.
    selectEnvironment(A);
    expect(stack.said()).toEqual([named(failed())]);
    selectEnvironment(B);
    expect(stack.said()).toEqual([named(failed())]);
  });

  it("names it on what was offered while it listed only its own, once another environment is chosen", async () => {
    await ignoreFinding(finding());
    await settle();
    expect(stack.said()).toEqual([ignored()]);
    listed(LOCAL_ENVIRONMENT, UBUNTU);
    selectEnvironment(A);
    expect(stack.said()).toEqual([named(ignored())]);
  });
});
