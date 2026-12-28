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

// What the computer refuses of an environment is said with the name of that environment where the page shows another one by then, as it would
// else be read as of the one that is shown; where its own is still shown, it is said as it is. Each way to ask is pressed as the person presses it,
// the environment is chosen as the person chooses it (environments.ts), and the requests are those that are sent. What is asked in turn, one
// request after another, stops as another environment is chosen, and says what it left undone: no request of one environment goes to another.

import { render } from "lit-html";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { showError, snack, type ConfigEntry, type OutsideInstall, type ProjectTool, type SystemSDKs } from "./api";
import { configSection, openConfigEditor } from "./config";
import { loadEnvironments, selectEnvironment, startEnvironment } from "./environments";
import { allBound, bound, drawn } from "./fake-page";
import { setLang, t, tf, tn } from "./i18n";
import { openInstaller } from "./installer";
import { openMenu, openSheet, type MenuItem, type Sheet } from "./overlay";
import { installMissing, installTool } from "./project-actions";
import type { DetailState } from "./sdk-data";
import { copyDirectory, copyInstallPath, openChooser } from "./sdk-dialogs";
import { optionsTab } from "./sdk-options";
import { settingsPage } from "./settings";
import { emptyRead, state } from "./state";
import { FakeStack, stubStack } from "./snack-fake";
import { addAndLink, linkInstall, linkSeveral, renderSelectionBar, systemPage } from "./system";
import { installVersions } from "./tasks";

vi.mock("./overlay", () => {
  const openSheet = vi.fn();
  // The choice of another environment closes the sheet that is open, as the page does (overlay.ts: closeOverlays).
  return { openSheet, openMenu: vi.fn(), closeOverlays: vi.fn(() => openSheet.mock.lastCall?.[0].onClose?.()) };
});
// The snack bars are those of the page, and their calls are seen too.
vi.mock("./api", async (original) => {
  const api = await original<typeof import("./api")>();
  return { ...api, showError: vi.fn(), snack: vi.fn(api.snack), confirmDlg: vi.fn(async () => true) };
});
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));
vi.mock("./router", async (original) => ({ ...(await original<typeof import("./router")>()), navigate: vi.fn(), goUp: vi.fn() }));

const A = "wsl:Ubuntu";
const B = "local";
const UNDER_A = "/api/environments/wsl%3AUbuntu";
const WORDS = "That environment is busy.";
const REASON = "the disk is full";

interface Sent {
  method: string;
  url: string;
}

const sent: Sent[] = [];
// The requests that the computer refuses, those that it takes but cannot write the settings of, and whether the person chooses another
// environment as the computer is asked one of them.
let refused: (request: Sent) => boolean = () => false;
let unsaved: (request: Sent) => boolean = () => false;
let switches = true;
// The status of a refusal: 400 is that of what cannot be linked as it is, which the page asks to be corrected.
let status = 500;
// The requests as which the person chooses another environment, which the computer takes.
let leaves: (request: Sent) => boolean = () => false;
let stack: FakeStack;
let environments: object[] = [];

const LOCAL_ENVIRONMENT = { id: B, kind: "local", name: "", running: true };
const UBUNTU = { id: A, kind: "wsl", name: "Ubuntu", running: true };
const DEV = { id: "container:dev", kind: "container", name: "dev", running: false };
const HOST = { id: "ssh:build", kind: "ssh", name: "build", running: false };

const inventory = (config: ConfigEntry[] = []) => ({
  vfox: { availability: "ready", version: "1.1.0" },
  installed: { value: [] },
  registry: { value: [] },
  config: { value: config },
  features: [],
});

function answer({ method, url }: Sent): unknown {
  const route = url.replace(/^\/api\/environments\/[^/]+(?=\/)/, "/api").split("?")[0];
  if (method + " " + route === "GET /api/environments") return { environments, discovering: false };
  if (method + " " + route === "GET /api/tasks") return [];
  if (method + " " + route === "POST /api/tasks") return { id: 7 };
  if (route === "/api/inventory") return inventory();
  if (route === "/api/sdks/nodejs/path") return { path: "/sdks/nodejs" };
  if (route === "/api/sdks/nodejs/directories") return { include: "", lib: "" };
  return {};
}

const to = (method: string, path: string) => (request: Sent) => request.method === method && request.url.split("?")[0] === UNDER_A + path;

beforeEach(() => {
  setLang("en");
  sent.length = 0;
  refused = () => false;
  unsaved = () => false;
  switches = true;
  status = 500;
  leaves = () => false;
  environments = [LOCAL_ENVIRONMENT, UBUNTU, DEV, HOST];
  state.environment = A;
  state.environments = { environments: environments as never, discovering: false };
  state.tasks = [];
  state.tasksLoaded = true;
  state.route = { page: "overview" };
  state.inventory = inventory() as never;
  state.system = emptyRead();
  // The choice of another environment names the bars that are shown after theirs, which needs a page to look for them in.
  stack = stubStack();
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {} });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init: RequestInit = {}) => {
      const request = { method: init.method ?? "GET", url: String(url) };
      sent.push(request);
      if (leaves(request) || (switches && (refused(request) || unsaved(request)))) selectEnvironment(B);
      if (refused(request)) return new Response(WORDS, { status, headers: { "Content-Type": "text/plain" } });
      if (unsaved(request)) return new Response(JSON.stringify({ error: "x", code: "settingsNotSaved", params: { reason: REASON } }), { status: 500 });
      return new Response(JSON.stringify(answer(request)), { status: 200 });
    }),
  );
  vi.mocked(showError).mockClear();
  vi.mocked(snack).mockClear();
  vi.mocked(openMenu).mockReset();
  vi.mocked(openSheet).mockReset();
  vi.mocked(render).mockReset();
});
afterEach(async () => {
  await settle();
  vi.unstubAllGlobals();
});

// Every answer is at hand: a few turns of the clock are long enough for what follows each.
const settle = async () => {
  for (let turn = 0; turn < 20; turn++) await new Promise((resolve) => setTimeout(resolve, 0));
};

const banners = () => vi.mocked(showError).mock.calls.map(([message]) => message);
const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
const press = (part: unknown, mark: string) => (bound(part, mark, "@click=") as (event?: unknown) => unknown)();

/** Presses the control of the row of a key of the configuration in the settings. */
function pressConfig(entry: ConfigEntry, mark: string, before: ConfigEntry[] = []): void {
  state.inventory = inventory([...before, entry]) as never;
  (bound(configSection(), mark, "@click=") as (event: unknown) => void)({ currentTarget: {} });
}

/** The template of the segmented button with this id. */
function segmentOf(part: unknown, id: string): unknown {
  if (Array.isArray(part)) return part.map((one) => segmentOf(one, id)).find(Boolean);
  if (!part || typeof part !== "object") return undefined;
  const { values = [] } = part as { values?: unknown[] };
  return values[0] === id ? part : segmentOf(values, id);
}

const toggle = { key: "FLUTTER_STORAGE", label: { en: "Storage", zh: "存储" }, help: { en: "", zh: "" }, value: "", kind: "toggle", on: "true", off: "", presets: [] };
const detail = (over: object) =>
  ({
    name: "flutter",
    profile: { variables: [], legacyFiles: [], tips: [], docs: [] },
    profileRead: true,
    aliases: [],
    aliasesRead: true,
    aliasesError: "",
    ...over,
  }) as unknown as DetailState;
const switchVariable = () => press(optionsTab(detail({ profile: { variables: [{ ...toggle }], legacyFiles: [], tips: [], docs: [] } })), "data-toggle=");

const go: OutsideInstall = { version: "1.23.4", name: "1.23.4", path: "/usr/local/go", sources: [] };
const older: OutsideInstall = { version: "1.22.10", name: "1.22.10", path: "/home/u/go1.22.10", sources: [] };

/** Shows the SDKs that the plugins of an older vfox+ find, which are linked from the page of the system. */
function showFound(...installs: OutsideInstall[]): void {
  state.route = { page: "system" };
  const found = installs.map(({ version = "", path }) => ({ version, path }));
  state.system = {
    ...emptyRead<SystemSDKs>(),
    value: { vfox: { version: "1.1.0", availability: "ready" }, scanning: false, plugins: [{ plugin: "golang", state: "ok", found, skipped: [] }], suggestions: [] },
  };
}

/** The toolbar of what is selected at the foot of the page of the system, as it is drawn now. */
function toolbar(): unknown {
  const stubbed = document;
  const parts: Record<string, object> = { selectionBar: { classList: { toggle: () => {} } }, selectionContent: {} };
  vi.stubGlobal("document", { ...stubbed, getElementById: (id: string) => parts[id] ?? stubbed.getElementById(id) });
  renderSelectionBar();
  vi.stubGlobal("document", stubbed);
  return vi.mocked(render).mock.lastCall![0];
}

/** Selects each SDK that is found, and presses Link for them all. */
async function linkAllFound(): Promise<void> {
  for (const select of allBound(systemPage(), 'class="rowopen"', "@click=") as (() => void)[]) select();
  press(toolbar(), 'id="linkSelected"');
  await settle();
}

/** Takes the selection back, which the page keeps from one test to the next. */
function selectNone(): void {
  state.environment = A;
  showFound(go, older);
  for (const select of allBound(systemPage(), 'class="rowopen"', "@click=") as (() => void)[]) select();
  press(toolbar(), 'id="systemClear"');
}
const failedLook: SystemSDKs = {
  vfox: { version: "1.1.0", availability: "ready" },
  scanning: false,
  plugins: [{ plugin: "golang", state: "failed", error: "no answer", found: [], skipped: [] }],
  suggestions: [],
};

interface Case {
  name: string;
  /** The request of `press` that the computer refuses, which is of the environment A. */
  asks: (request: Sent) => boolean;
  /** Does it as the person does, in A. */
  press: () => unknown;
  /** The computer does what is asked and cannot write the settings that say so, which is what it answers instead of refusing. */
  notSaved?: boolean;
  /** The refusal is said in the dialog that asked while that is open, and in a banner only where it is not. */
  inDialog?: boolean;
}

const cases: Case[] = [
  {
    name: "a switch of the settings of vfox",
    asks: to("PUT", "/config"),
    press: () => pressConfig({ Key: "gitignore.enable", Value: "false" }, "data-config-switch="),
  },
  {
    name: "a choice of the settings of vfox",
    asks: to("PUT", "/config"),
    press: () => {
      pressConfig({ Key: "path.mode", Value: "legacy" }, "data-config-choice=");
      (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[])[1].onclick!();
    },
  },
  {
    name: "the reset of a list of the settings of vfox",
    asks: to("DELETE", "/config"),
    // path.preserve is shown only with a path mode that rebuilds the PATH, so the mode is set first.
    press: () => pressConfig({ Key: "path.preserve", Value: "[/usr/bin]", List: true }, "data-config-reset=", [{ Key: "path.mode", Value: "baseline" }]),
  },
  {
    name: "the dialog that edits a setting of vfox",
    asks: to("PUT", "/config"),
    inDialog: true,
    press: () => {
      openConfigEditor({ Key: "proxy.url", Value: "http://proxy:8080" });
      (bound(sheet().body(() => {}), "<form", "@submit=") as (event: unknown) => void)({ preventDefault: () => {} });
    },
  },
  {
    name: "installing a version of a tool with one press",
    asks: to("POST", "/tasks"),
    press: () => installTool({ sdk: "java", required: "21", plugin: true } as ProjectTool),
  },
  {
    name: "installing what a project misses",
    asks: to("POST", "/projects/install"),
    press: () => installMissing("/work/shop"),
  },
  { name: "a switch of a variable of a plugin", asks: to("PUT", "/sdks/flutter/variables"), press: switchVariable },
  { name: "a variable that was set and could not be saved", asks: to("PUT", "/sdks/flutter/variables"), press: switchVariable, notSaved: true },
  {
    name: "a choice of what a search lists that could not be saved",
    asks: to("PUT", "/sdks/java/search"),
    notSaved: true,
    press: () => {
      const search = { label: { en: "Distribution", zh: "发行版" }, current: "", default: "", choices: [{ value: "tem", name: { en: "Temurin", zh: "Temurin" }, maker: { en: "", zh: "" } }] };
      openChooser(detail({ name: "java", profile: { search } }));
      return press(sheet().body(() => {}), "data-v=");
    },
  },
  { name: "copying the path of a version", asks: to("GET", "/sdks/nodejs/path"), press: () => copyInstallPath("nodejs", "22.0.0") },
  { name: "linking an install", asks: to("POST", "/tasks"), press: () => linkInstall("golang", go) },
  {
    name: "linking an SDK that a plugin found",
    asks: to("POST", "/tasks"),
    press: () => {
      showFound(go);
      press(systemPage(), "data-link=");
    },
  },
  {
    name: "installing vfox",
    asks: to("POST", "/vfox/installer"),
    press: () => {
      openInstaller(false);
      const plan = { version: "1.1.0", page: "https://github.com/version-fox/vfox/releases/tag/v1.1.0", path: "/usr/local/bin/vfox", commands: [] };
      state.installer.value = { vfox: { availability: "missing" }, phase: "planned", plan } as never;
      press(sheet().body(() => {}), 'id="installConfirm"');
    },
  },
  { name: "adding a plugin and linking installs", asks: to("POST", "/tasks"), press: () => addAndLink("golang", [go]) },
  {
    name: "looking for the installs of a plugin again",
    asks: to("GET", "/sdks/golang/detect"),
    press: () => {
      state.system = { ...emptyRead<SystemSDKs>(), value: failedLook };
      press(systemPage(), "data-retry=");
    },
  },
  {
    name: "the language of the application",
    asks: to("PUT", "/settings"),
    press: () => (bound(segmentOf(settingsPage(), "langSeg"), "data-l=", "@click=") as (event?: unknown) => void)(),
  },
];

const words = (one: Case) => (one.notSaved ? tf("refusalSettingsNotSaved", { reason: REASON }) : WORDS);

async function pressed(one: Case): Promise<void> {
  if (one.notSaved) unsaved = one.asks;
  else refused = one.asks;
  await one.press();
  await settle();
  // The request was sent, to the environment where the person asked for it.
  expect(sent.filter(one.asks)).toHaveLength(1);
}

describe("what is refused once another environment is shown", () => {
  it.each(cases)("is said with the name of its environment: $name", async (one) => {
    await pressed(one);
    expect(state.environment).toBe(B);
    expect(banners()).toEqual(["Ubuntu: " + words(one)]);
  });

  it.each(cases.filter((one) => !one.inDialog))("is said as it is where its environment is still shown: $name", async (one) => {
    switches = false;
    await pressed(one);
    expect(banners()).toEqual([words(one)]);
  });

  it("stays in the dialog that edits a setting while that is open, with no banner", async () => {
    switches = false;
    await pressed(cases.find((one) => one.name === "the dialog that edits a setting of vfox")!);
    expect(banners()).toEqual([]);
    expect(drawn(sheet().body(() => {}))).toContain(WORDS);
  });
});

describe("what is said of a version once another environment is shown", () => {
  it("names the environment that has no directory for it", async () => {
    refused = () => false;
    const answered = vi.mocked(fetch).getMockImplementation()!;
    vi.mocked(fetch).mockImplementation(async (url, init) => {
      const response = await answered(url, init);
      if (String(url).includes("/directories")) selectEnvironment(B);
      return response;
    });
    await copyDirectory("nodejs", "22.0.0", "include");
    expect(snack).toHaveBeenCalledWith("Ubuntu: " + t("versionNoDirectory"));
  });
});

describe("installing the versions that are missing, as another environment is chosen", () => {
  it("says which environment the rest was left undone in, and asks no other one for it", async () => {
    const answered = vi.mocked(fetch).getMockImplementation()!;
    vi.mocked(fetch).mockImplementation(async (url, init) => {
      const response = await answered(url, init);
      if (init?.method === "POST") selectEnvironment(B);
      return response;
    });
    await installVersions([{ sdk: "java", required: "21" }, { sdk: "nodejs", required: "22" }]);
    expect(sent.filter((one) => one.method === "POST")).toEqual([{ method: "POST", url: UNDER_A + "/tasks" }]);
    expect(banners()).toEqual(["Ubuntu: " + t("errPlaceChanged")]);
  });
});

describe("starting an environment that does not start", () => {
  it("is said with the name of that environment, not of the one that is shown", async () => {
    refused = (request) => request.url === "/api/environments/container%3Adev/start";
    switches = false;
    await startEnvironment("container:dev");
    await settle();
    expect(state.environment).toBe(A);
    expect(banners()).toEqual(["dev: " + WORDS]);
  });

  it("is said so too of an SSH host that says no reason", async () => {
    vi.stubGlobal("document", { body: { dataset: { page: "overview" } }, getElementById: () => null, querySelectorAll: () => [], querySelector: () => null });
    refused = (request) => request.url === "/api/environments/ssh%3Abuild/start";
    switches = false;
    await loadEnvironments();
    await startEnvironment("ssh:build");
    await settle();
    expect(banners()).toEqual(["build: " + WORDS]);
  });
});

describe("what cannot be linked as it is, once another environment is shown", () => {
  const ways: [string, () => unknown][] = [
    ["an install", () => linkInstall("golang", go)],
    [
      "an SDK that a plugin found",
      () => {
        showFound(go);
        press(systemPage(), "data-link=");
      },
    ],
  ];

  it.each(ways)("opens no dialog that would link in the one that is shown: %s", async (_, ask) => {
    status = 400;
    refused = to("POST", "/tasks");
    await ask();
    await settle();
    expect(openSheet).not.toHaveBeenCalled();
    expect(banners()).toEqual(["Ubuntu: " + WORDS]);
  });

  it.each(ways)("opens the dialog that links by hand where its environment is still shown: %s", async (_, ask) => {
    switches = false;
    status = 400;
    refused = to("POST", "/tasks");
    await ask();
    await settle();
    expect(openSheet).toHaveBeenCalledOnce();
    expect(banners()).toEqual([]);
  });
});

/** The bodies of the requests that change something, with the address that each went to. */
const posted = () =>
  vi
    .mocked(fetch)
    .mock.calls.filter(([, init]) => init?.method === "POST")
    .map(([url, init]) => [String(url), JSON.parse(String(init!.body))]);

interface Batch {
  name: string;
  /** Asks for two links, one after the other, as the person does. */
  ask: () => Promise<unknown>;
  /** What is said of the first: taken, or refused. */
  taken: () => string;
  refused: () => string;
  /** What is said where both were taken. */
  both: () => string;
}

const batches: Batch[] = [
  {
    name: "the SDKs that the plugins found",
    ask: async () => {
      showFound(go, older);
      await linkAllFound();
    },
    taken: () => tn("systemLinkedOne", "systemLinked", 1),
    refused: () => tn("systemLinkedOne", "systemLinked", 0) + " · golang@1.23.4: " + WORDS,
    both: () => tn("systemLinkedOne", "systemLinked", 2),
  },
  {
    name: "installs of other tools",
    ask: () =>
      linkSeveral([
        { sdk: { plugin: "golang", added: true }, install: go },
        { sdk: { plugin: "golang", added: true }, install: older },
      ]),
    taken: () => tn("systemLinkedOne", "systemLinked", 1),
    refused: () => tn("systemLinkedOne", "systemLinked", 0) + " · golang@1.23.4: " + WORDS,
    both: () => tn("systemLinkedOne", "systemLinked", 2),
  },
  {
    name: "installs whose plugins are added first",
    ask: () =>
      linkSeveral([
        { sdk: { plugin: "golang", added: false }, install: go },
        { sdk: { plugin: "java", added: false }, install: older },
      ]),
    taken: () => tf("systemAdding", { name: "golang" }),
    refused: () => "golang: " + WORDS,
    both: () => tf("systemAdding", { name: "golang" }) + " · " + tf("systemAdding", { name: "java" }),
  },
];

describe("linking several, one after the other, as another environment is chosen", () => {
  beforeEach(selectNone);
  const first = (request: Sent) => request.method === "POST" && sent.filter((one) => one.method === "POST").length === 1;
  const second = (request: Sent) => request.method === "POST" && sent.filter((one) => one.method === "POST").length === 2;

  it.each(batches)("asks no other one for the rest, and says which it was left undone in: $name", async (batch) => {
    leaves = first;
    await batch.ask();
    await settle();
    expect(posted().map(([url]) => url)).toEqual([UNDER_A + "/tasks"]);
    expect(stack.said()).toEqual(["Ubuntu: " + batch.taken() + " · " + t("errPlaceChanged")]);
  });

  it.each(batches)("names the environment of what was refused: $name", async (batch) => {
    refused = first;
    await batch.ask();
    await settle();
    expect(posted().map(([url]) => url)).toEqual([UNDER_A + "/tasks"]);
    expect(stack.said()).toEqual(["Ubuntu: " + batch.refused() + " · " + t("errPlaceChanged")]);
  });

  it.each(batches)("says nothing left undone where the last was asked for already: $name", async (batch) => {
    leaves = second;
    await batch.ask();
    await settle();
    expect(posted().map(([url]) => url)).toEqual([UNDER_A + "/tasks", UNDER_A + "/tasks"]);
    expect(stack.said()).toEqual([batch.both()]);
  });

  it.each(batches)("says what was refused as it is where its environment is still shown: $name", async (batch) => {
    switches = false;
    refused = second;
    await batch.ask();
    await settle();
    expect(stack.said()).toEqual([expect.stringMatching(new RegExp("^(?!Ubuntu).*" + WORDS))]);
  });
});
