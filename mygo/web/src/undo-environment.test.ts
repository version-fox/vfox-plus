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

// The Undo of giving up the global version, of taking a tool out of a project, of removing an alias and of resetting a setting of vfox goes on
// in the environment where it was pressed where the page shows another one by then, as the desktop does and as the Undo of a group
// (groups-undo-environment.test.ts): every request is about that environment, nothing that it reads there is shown on the page of the other,
// and what it leaves as it is is said, with what it was about. The requests are those of the page as they are sent, so that each is checked for
// the address that it went to.

import { beforeEach, describe, expect, it, vi } from "vitest";
import { inEnvironment, showError, snack, type Project } from "./api";
import { configSection } from "./config";
import { allBound, bound } from "./fake-page";
import { setLang } from "./i18n";
import { openMenu, type MenuItem } from "./overlay";
import { projectsPage } from "./projects";
import { forgetRows } from "./row-memory";
import type { DetailState } from "./sdk-data";
import { detailView } from "./sdk-detail";
import { optionsTab } from "./sdk-options";
import { state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), snack: vi.fn(() => vi.fn()), showError: vi.fn() }));
vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./router", async (original) => ({ ...(await original<typeof import("./router")>()), navigate: vi.fn(), goUp: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const ORIGINAL = "wsl:Ubuntu";
const UNDER = "/api/environments/wsl%3AUbuntu";
const TAKEN = "/api/tasks/3?wait=taken";
const MIRROR = "https://mirror.example";

interface Sent {
  method: string;
  url: string;
  body: unknown;
}

const sent: Sent[] = [];
// What the computer does as it is asked, such as the switch of the environment that the person makes meanwhile.
let asked: (request: Sent) => void = () => {};

// What the computer holds of the environment of the change, and how it answers: the status of an answer that refuses, and its words.
let computer: { taken: string; global: string; aliasOf: string; required: string; registry: string; refuse: { url: string; method: string; words: string } | null };

const inventory = (current: string, registry: string) => ({
  vfox: { availability: "ready", version: "1.1.0" },
  installed: { value: [{ Name: "nodejs", Versions: ["26.13.0", "24.11.1"], HasCurrent: current !== "", Current: current }] },
  registry: { value: [] },
  config: { value: [{ Key: "registry.address", Value: registry }] },
  features: [],
});
const shop = (tools: object[]) => ({ path: "/work/shop", name: "shop", source: "added", loading: false, file: true, tools, missing: 0 }) as unknown as Project;
const projects = (required: string) => ({ projects: [shop(required ? [{ sdk: "java", required, plugin: true, current: required }] : [])], suggestions: [] });
const detail = {
  name: "nodejs",
  tab: "versions",
  info: null,
  profile: { variables: [], legacyFiles: [], tips: [], docs: [] },
  profileRead: false,
  aliases: [{ sdk: "nodejs", alias: "lts", target: "nodejs@24.11.1" }],
  aliasesRead: true,
  aliasesError: "",
  detection: { status: "done", found: [], error: "" },
  linking: false,
  tabChanged: false,
} as unknown as DetailState;

function answer({ method, url }: Sent): unknown {
  if (method === "GET" && url === "/api/tasks?environment=all") return [];
  if (method === "GET" && url === TAKEN) return { id: 3, taken: computer.taken, takenReady: true, takenKnown: true };
  if (method === "POST" && url === UNDER + "/tasks") return { id: 3 };
  if (method === "GET" && url.split("?")[0] === UNDER + "/inventory") return inventory(computer.global, computer.registry);
  if (method === "DELETE" && url === UNDER + "/config?key=registry.address") return {};
  if (method === "PUT" && url === UNDER + "/config") return {};
  if (method === "GET" && url === UNDER + "/projects?refresh=true") return projects(computer.required);
  if (method === "GET" && url === UNDER + "/groups") return { groups: [] };
  if (method === "GET" && url === UNDER + "/sdks/nodejs/aliases") return computer.aliasOf ? [{ sdk: "nodejs", alias: "lts", target: "nodejs@" + computer.aliasOf }] : [];
  throw new Error("unexpected request " + method + " " + url);
}

beforeEach(() => {
  setLang("en");
  sent.length = 0;
  asked = () => {};
  computer = { taken: "24.11.1", global: "", aliasOf: "", required: "", registry: "", refuse: null };
  forgetRows();
  vi.mocked(snack).mockClear();
  vi.mocked(openMenu).mockReset();
  state.environment = ORIGINAL;
  state.environments = {
    environments: [
      { id: "local", kind: "local", name: "", running: true },
      { id: ORIGINAL, kind: "wsl", name: "Ubuntu", running: true },
    ],
    discovering: false,
  };
  state.tasks = [];
  state.tasksLoaded = true;
  state.inventory = inventory("24.11.1", MIRROR) as never;
  state.projects = projects("21");
  state.groups = [];
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init: RequestInit = {}) => {
      const request = { method: init.method ?? "GET", url: String(url), body: typeof init.body === "string" ? JSON.parse(init.body) : undefined };
      sent.push(request);
      asked(request);
      const refusal = computer.refuse;
      if (refusal && request.url === refusal.url && request.method === refusal.method) {
        return new Response(refusal.words, { status: 500, headers: { "Content-Type": "text/plain" } });
      }
      return new Response(JSON.stringify(answer(request)), { status: 200 });
    }),
  );
});

// Every answer is at hand: a few turns of the clock are long enough for what follows each.
const settle = async () => {
  for (let turn = 0; turn < 20; turn++) await new Promise((resolve) => setTimeout(resolve, 0));
};

/** The entry of the menu that the button of a version opens. */
function stopUsing(): void {
  state.route = { page: "toolchain", sdk: "nodejs", download: false };
  (allBound(detailView(detail), "data-more-version=", "@click=")[1] as (event: unknown) => void)({ currentTarget: {} });
  (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[]).find((item) => item.label === "Stop using")!.onclick!();
}

function removeJava(): void {
  state.route = { page: "projects", project: "/work/shop" };
  (allBound(projectsPage(), "data-tool-menu=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
  (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[])[0].onclick!();
}

const removeLts = () => (bound(optionsTab(detail), "data-unalias=", "@click=") as () => void)();

function resetRegistry(): void {
  (allBound(configSection(), "data-more=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
  (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[])[1].onclick!();
}

interface Case {
  name: string;
  /** Does what is taken back, and offers the Undo. */
  act: () => void;
  offer: string;
  /** What the Undo is about, as what it says names it. */
  item: string;
  /** What the Undo waits for before it writes: what the task took, where a task took it, and the read of the environment of the change. */
  reads: string[];
  write: { method: string; url: string; body: object };
  /** What the computer says where something else was done since. */
  changed: () => void;
}

// The write of an Undo that takes back what a task did is a task.
const task = (body: object) => ({ method: "POST", url: UNDER + "/tasks", body });

const cases: Case[] = [
  {
    name: "the global version",
    act: stopUsing,
    offer: "nodejs has no global version now",
    item: "Global version of nodejs",
    reads: [TAKEN, UNDER + "/inventory?refresh=installed"],
    write: task({ operation: "use", sdk: "nodejs", version: "24.11.1", scope: "global" }),
    changed: () => (computer.global = "26.13.0"),
  },
  {
    name: "a tool of a project",
    act: removeJava,
    offer: "Removed java from shop",
    item: "java in shop",
    reads: [TAKEN, UNDER + "/projects?refresh=true"],
    write: task({ operation: "use", sdk: "java", version: "21", scope: "project", path: "/work/shop" }),
    changed: () => (computer.required = "17"),
  },
  {
    name: "an alias",
    act: removeLts,
    offer: "Removed alias lts",
    item: "Alias lts of nodejs",
    reads: [TAKEN, UNDER + "/sdks/nodejs/aliases"],
    write: task({ operation: "aliasSet", sdk: "nodejs", alias: "lts", version: "24.11.1" }),
    changed: () => (computer.aliasOf = "26.13.0"),
  },
  {
    // It takes back a write of the configuration, which no task makes.
    name: "a setting of vfox",
    act: resetRegistry,
    offer: "registry.address is back to its default",
    item: "registry.address",
    reads: [UNDER + "/inventory?refresh=config"],
    write: { method: "PUT", url: UNDER + "/config", body: { key: "registry.address", value: MIRROR } },
    changed: () => (computer.registry = "https://other.example"),
  },
];

/** Does the action, waits for the offer to undo it, and presses it, with what the computer does as it is asked (`as`). */
async function undone(one: Case, as: (request: Sent) => void = () => {}): Promise<Sent[]> {
  computer.taken = one.name === "a tool of a project" ? "21" : "24.11.1";
  one.act();
  await settle();
  const offer = vi.mocked(snack).mock.calls.find(([message]) => message === one.offer);
  expect(offer, "the Undo is offered").toBeDefined();
  sent.length = 0;
  vi.mocked(snack).mockClear();
  asked = as;
  (offer![2] as () => void)();
  await settle();
  return sent.filter((request) => request.url !== "/api/tasks?environment=all");
}

// The person switches to this computer, whose pages show what it holds, not what the Undo reads.
const elsewhere = {};
function switchAway(): void {
  state.environment = "local";
  state.inventory = elsewhere as never;
  state.projects = elsewhere as never;
  state.groups = elsewhere as never;
}

// What the person reads of the messages, as the snack bar says them (api.ts: snack): named after the environment of the change where another one
// is shown, with whether it stays, and the environment that it is of.
const said = () => vi.mocked(snack).mock.calls.map(([message, , , stays, environment]) => [inEnvironment(environment!, message), stays, environment]);
const writes = (requests: Sent[]) => requests.filter((request) => request.method !== "GET");

describe.each(cases)("the Undo of $name, where the environment is switched while it goes on", (one) => {
  const [first] = one.reads;
  const read = one.reads[one.reads.length - 1];

  it.each(one.reads.map((url) => [url === TAKEN ? "while the computer says what the task took" : "while the environment is read", url]))(
    "is done in the environment of the change, and shows nothing on the page, where it is switched %s",
    async (_, url) => {
      const requests = await undone(one, (request) => request.url === url && switchAway());
      expect(requests.map((request) => [request.method, request.url])).toEqual([...one.reads.map((each) => ["GET", each]), [one.write.method, one.write.url]]);
      expect(requests[requests.length - 1].body).toEqual(one.write.body);
      expect([state.environment, state.inventory, state.projects, state.groups]).toEqual(["local", elsewhere, elsewhere, elsewhere]);
      expect(said()).toEqual([]);
    },
  );

  it("writes nothing where something else was done there, and says so with the environment", async () => {
    const requests = await undone(one, (request) => {
      if (request.url !== first) return;
      one.changed();
      switchAway();
    });
    expect(writes(requests)).toEqual([]);
    expect(said()).toEqual([[`Ubuntu: ${one.item} \u00b7 Not undone: it was changed since`, true, ORIGINAL]]);
  });

  it("writes nothing where that environment cannot be read, and says so", async () => {
    const requests = await undone(one, (request) => {
      if (request.url !== first) return;
      computer.refuse = { url: read, method: "GET", words: "vfox did not answer." };
      switchAway();
    });
    expect(writes(requests)).toEqual([]);
    expect(said()).toEqual([[`Ubuntu: ${one.item} \u00b7 Could not check it, so it was not undone.`, true, ORIGINAL]]);
  });

  it("says what the computer refused it with, with what it was about", async () => {
    const requests = await undone(one, (request) => {
      if (request.url !== first) return;
      computer.refuse = { url: one.write.url, method: one.write.method, words: "That environment is busy." };
      switchAway();
    });
    expect(writes(requests)).toHaveLength(1);
    expect(said()).toEqual([[`Ubuntu: ${one.item} \u00b7 That environment is busy.`, true, ORIGINAL]]);
  });

  it("names no environment where the page still shows that of the change", async () => {
    const requests = await undone(one, (request) => request.url === first && one.changed());
    expect(writes(requests)).toEqual([]);
    expect(said()).toEqual([[`${one.item} \u00b7 Not undone: it was changed since`, true, ORIGINAL]]);
  });

  it("says what the computer refused it with once, where the page still shows the environment of the change", async () => {
    vi.mocked(showError).mockClear();
    const requests = await undone(one, (request) => {
      if (request.url === first) computer.refuse = { url: one.write.url, method: one.write.method, words: "That environment is busy." };
    });
    expect(writes(requests)).toHaveLength(1);
    expect(said()).toEqual([[`${one.item} \u00b7 That environment is busy.`, true, ORIGINAL]]);
    expect(showError).not.toHaveBeenCalled();
  });

  it("is done where the page still shows the environment of the change, and says nothing", async () => {
    const requests = await undone(one);
    expect(writes(requests).map((request) => [request.method, request.url, request.body])).toEqual([[one.write.method, one.write.url, one.write.body]]);
    expect(said()).toEqual([]);
  });
});

// The aliases of the plugin are read before one is named again: a read that fails is said with the environment that it was asked of.
describe("the Undo of an alias, where the aliases cannot be read once another environment is shown", () => {
  it("says why with the name of the environment of the change", async () => {
    const read = UNDER + "/sdks/nodejs/aliases";
    vi.mocked(showError).mockClear();
    await undone(cases.find((one) => one.name === "an alias")!, (request) => {
      if (request.url !== read) return;
      computer.refuse = { url: read, method: "GET", words: "vfox did not answer." };
      switchAway();
    });
    expect(vi.mocked(showError).mock.calls).toEqual([["Ubuntu: vfox did not answer."]]);
  });
});
