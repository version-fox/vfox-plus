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

import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, confirmDlg, snack, type InstalledSdk, type RunRequest } from "./api";
import { Counters, expectInPlaceAtOnce, expectRollFrameByFrame, numbersIn, placesOf, rolls, settle, spokenOf } from "./count-fake";
import { allBound, bound, drawn, givenTo } from "./fake-page";
import { setLang } from "./i18n";
import { itNeeding } from "./needing";
import { openMenu, openSheet, type MenuItem, type Sheet } from "./overlay";
import { detailView, quoteWord, removePlugin, uninstallVersion } from "./sdk-detail";
import { FakeDocument, node } from "./motion-fake";
import { forgetRows } from "./row-memory";
import type { DetailState } from "./sdk-data";
import { navigate } from "./router";
import { loadTasks, reloadInstalledOf } from "./data";
import { forgetEnvironmentData, state } from "./state";
import { queueTask, runTask } from "./tasks";
import { swapped } from "./tab-motion";
import { forgetToolchain } from "./toolchain-motion";

// An Undo reads the environment of its change (apiIn), which is the computer here, whose answers `api` gives.
const toApi = vi.hoisted(() => (api: (path: string, opts?: RequestInit) => unknown) => (_: string, path: string, opts?: RequestInit) => (opts === undefined ? api(path) : api(path, opts)));
vi.mock("./api", async (original) => {
  const api = vi.fn(async () => []);
  return { ...(await original<typeof import("./api")>()), api, apiIn: toApi(api), confirmDlg: vi.fn(async () => true), copyText: vi.fn(async () => {}), showError: vi.fn(), snack: vi.fn() };
});
vi.mock("./tasks", async (original) => ({ ...(await original<typeof import("./tasks")>()), runTask: vi.fn(async () => true) }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));
vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn(), goUp: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadProjects: vi.fn(async () => {}), loadTasks: vi.fn(async () => state.tasks), reloadInstalledOf: vi.fn(async () => state.inventory) }));

const detail0 = {
  name: "nodejs",
  tab: "versions",
  info: null,
  profile: null,
  profileRead: false,
  aliases: [],
  aliasesRead: true,
  aliasesError: "",
  detection: { status: "idle", found: [], error: "" },
  linking: false,
  tabChanged: false,
} as unknown as DetailState;

const nodejs = (versions: string[]): InstalledSdk => ({ Name: "nodejs", Versions: versions, HasCurrent: true, Current: "24.11.1" });

beforeEach(() => {
  vi.mocked(confirmDlg).mockReset().mockResolvedValue(true);
  vi.mocked(runTask).mockReset().mockResolvedValue(true);
  // What the lists drew before this test is no row that leaves.
  forgetRows();
});

afterEach(() => setLang("en"));

/** What the last confirmation said: its title, its text and the button that confirms. */
const asked = () => {
  const [title, body, ok, danger] = vi.mocked(confirmDlg).mock.lastCall!;
  return { title, body, ok, danger };
};

// Removing a plugin asked only "Remove" and the name of the plugin, though every version that it installed goes with it.
describe("removing a plugin", () => {
  const listed = (versions: string[]) => {
    state.inventory = {
      vfox: { availability: "ready", version: "1.1.0" },
      installed: { value: [nodejs(versions)] },
      registry: { value: [] },
      config: { value: [] },
    };
  };

  it("names the plugin and says how many installed versions go with it", async () => {
    listed(["26.13.0", "24.11.1", "22.21.0", "20.19.5"]);
    await removePlugin("nodejs");
    expect(asked()).toEqual({
      title: "Remove nodejs?",
      body: "The plugin and its 4 installed versions will be deleted.",
      ok: "Remove",
      danger: true,
    });
    expect(runTask).toHaveBeenCalledWith({ operation: "remove", sdk: "nodejs" });
  });

  it("says it in the singular for one version, and for none", async () => {
    listed(["24.11.1"]);
    await removePlugin("nodejs");
    expect(asked().body).toBe("The plugin and its installed version will be deleted.");
    listed([]);
    await removePlugin("nodejs");
    expect(asked().body).toBe("The plugin will be deleted.");
  });

  it("says it in the language of the page", async () => {
    listed(["26.13.0", "24.11.1"]);
    setLang("zh");
    await removePlugin("nodejs");
    expect(asked()).toMatchObject({ title: "移除 nodejs？", body: "将删除该插件及其已安装的 2 个版本。", ok: "移除" });
  });

  it("removes nothing where the question is declined", async () => {
    listed(["24.11.1"]);
    vi.mocked(confirmDlg).mockResolvedValue(false);
    await removePlugin("nodejs");
    expect(runTask).not.toHaveBeenCalled();
  });
});

// Uninstalling a version asked only "Uninstall" and the version, with no plugin, and said nothing of the version in use.
describe("uninstalling a version", () => {
  it("names the plugin and the version, and says that the files go", async () => {
    await uninstallVersion(nodejs(["24.11.1", "22.21.0"]), "22.21.0");
    expect(asked()).toEqual({
      title: "Uninstall nodejs 22.21.0?",
      body: "The files of this version will be deleted.",
      ok: "Uninstall",
      danger: true,
    });
    expect(runTask).toHaveBeenCalledWith({ operation: "uninstall", sdk: "nodejs", version: "22.21.0" });
  });

  it("has a text of its own for the version in use", async () => {
    await uninstallVersion(nodejs(["24.11.1", "22.21.0"]), "24.11.1");
    expect(asked().title).toBe("Uninstall nodejs 24.11.1?");
    expect(asked().body).toBe("This version is in use. After it is deleted, vfox switches to another installed version, if there is one.");
  });

  it("says it in the language of the page", async () => {
    setLang("zh");
    await uninstallVersion(nodejs(["24.11.1"]), "24.11.1");
    expect(asked()).toMatchObject({ title: "卸载 nodejs 24.11.1？", body: "该版本正在使用中。删除后，vfox 会切换到其他已安装的版本（如有）。", ok: "卸载" });
  });

  it("uninstalls nothing where the question is declined", async () => {
    vi.mocked(confirmDlg).mockResolvedValue(false);
    await uninstallVersion(nodejs(["24.11.1"]), "24.11.1");
    expect(runTask).not.toHaveBeenCalled();
  });
});

// The menu of the version in use offered Reinstall, Name alias and Uninstall, and no version could be used in a project, given up,
// or have its directory copied, though the desktop and the specification have all three.
describe("the menus of the versions", () => {
  const detail = {
    name: "nodejs",
    tab: "versions",
    info: null,
    profile: null,
    profileRead: true,
    aliases: [],
    aliasesRead: true,
    aliasesError: "",
    detection: { status: "done", found: [], error: "" },
    linking: false,
    tabChanged: false,
  } as unknown as DetailState;

  beforeEach(() => {
    vi.mocked(openMenu).mockReset();
    vi.mocked(openSheet).mockReset();
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    state.projects = null;
    state.tasks = [];
    state.inventory = {
      vfox: { availability: "ready", version: "1.1.0" },
      installed: {
        value: [
          { Name: "nodejs", Versions: ["26.13.0", "24.11.1", "17-system"], HasCurrent: true, Current: "24.11.1", Marks: { "17-system": { LinkedTo: "/usr/lib/node" } } },
        ],
      },
      registry: { value: [] },
      config: { value: [] },
      features: ["installCopy", "restoreClearedTasks"],
    };
  });

  /** The entries of the menu that the button of a version opens. */
  function menuOf(version: string, button = "data-more-version="): MenuItem[] {
    const versions = ["26.13.0", "24.11.1", "17-system"];
    const handlers = allBound(detailView(detail), button, "@click=") as ((event: unknown) => void)[];
    handlers[button === "data-more-version=" ? versions.indexOf(version) : 0]({ currentTarget: {} });
    return vi.mocked(openMenu).mock.lastCall![1];
  }
  const labels = (items: MenuItem[]) => items.map((item) => item.label);
  const item = (items: MenuItem[], label: string) => items.find((entry) => entry.label === label)!;

  /** The tasks that write which the computer was asked for. */
  const written = () => vi.mocked(api).mock.calls.filter(([path, init]) => path === "/api/tasks" && init?.method === "POST");

  it("offers the version in use to be used in a project, to be given up and to be copied, besides what the others have", () => {
    expect(labels(menuOf("24.11.1"))).toEqual(["Use in a project…", "Stop using", "Copy installation path", "Copy vfox exec command", "Install a copy…", "Reinstall", "Name alias", "Uninstall"]);
  });

  it("offers another version the copy of its directory, and no more of the use that its split button has", () => {
    expect(labels(menuOf("26.13.0"))).toEqual(["Copy installation path", "Copy vfox exec command", "Install a copy…", "Reinstall", "Name alias", "Uninstall"]);
  });

  it("offers a version that is linked no reinstall, which vfox does not own", () => {
    expect(labels(menuOf("17-system"))).toEqual(["Copy installation path", "Copy vfox exec command", "Name alias", "Uninstall"]);
  });

  // An older vfox+ takes the request for a copy, installs the version under its own name, and says that it did.
  it("offers no second copy where the computer cannot make one", () => {
    delete state.inventory!.features;
    expect(labels(menuOf("26.13.0"))).toEqual(["Copy installation path", "Copy vfox exec command", "Reinstall", "Name alias", "Uninstall"]);
    expect(labels(menuOf("24.11.1"))).not.toContain("Install a copy…");
  });

  it("offers no second copy where vfox is only read", () => {
    state.inventory!.vfox.availability = "outdated";
    expect(labels(menuOf("26.13.0"))).not.toContain("Install a copy…");
  });

  it("offers the include and lib folders of a version where its plugin says where they are", () => {
    expect(labels(menuOf("26.13.0"))).not.toContain("Copy include folder");
    detail.profile = { capabilities: { detect: true, paths: true }, variables: [], legacyFiles: [], tips: [], docs: [] } as unknown as DetailState["profile"];
    expect(labels(menuOf("26.13.0"))).toEqual(expect.arrayContaining(["Copy include folder", "Copy lib folder"]));
    detail.profile = null;
  });

  it("gives up the version in use for every project that does not say otherwise: the global scope, with Undo", async () => {
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    item(menuOf("24.11.1"), "Stop using").onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "unuse", sdk: "nodejs", scope: "global" }) });
    const [message, action, undo] = vi.mocked(snack).mock.lastCall!;
    expect([message, action]).toEqual(["nodejs has no global version now", "Undo"]);
    // The task ran: there is no global version, as the computer says it when Undo reads it.
    vi.mocked(reloadInstalledOf).mockImplementationOnce(async () => (Object.assign(state.inventory!.installed.value![0], { HasCurrent: false, Current: "" }), state.inventory));
    undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "use", sdk: "nodejs", version: "24.11.1", scope: "global" }) }));
  });

  // A terminal changed the global version before the task ran, while the page still showed the old one: the task took
  // the new one, and Undo writes that back and not what the page showed.
  it("gives back what the computer had when the task took the version away", async () => {
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 3, takenReady: false }).mockResolvedValueOnce({
      id: 3, taken: "26.13.0", takenReady: true, takenKnown: true,
    });
    item(menuOf("24.11.1"), "Stop using").onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    Object.assign(state.inventory!.installed.value![0], { HasCurrent: false, Current: "" });
    vi.mocked(reloadInstalledOf).mockImplementationOnce(async () => state.inventory);
    vi.mocked(api).mockClear();
    undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "use", sdk: "nodejs", version: "26.13.0", scope: "global" }) }));
    expect(api).not.toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "use", sdk: "nodejs", version: "24.11.1", scope: "global" }) });
  });

  // Undo made the version global again over one that was chosen elsewhere meanwhile, or that waits to be.
  it("does not give the version back where another one was chosen elsewhere meanwhile", async () => {
    item(menuOf("24.11.1"), "Stop using").onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    const skipped = async (meanwhile: () => void) => {
      vi.mocked(reloadInstalledOf).mockImplementationOnce(async () => (meanwhile(), state.inventory));
      vi.mocked(api).mockClear();
      vi.mocked(snack).mockClear();
      undo!();
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of nodejs \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
      expect(written()).toEqual([]);
    };
    await skipped(() => (state.inventory!.installed.value![0].Current = "26.13.0"));
    await skipped(() => {
      state.inventory!.installed.value![0].Current = "24.11.1";
      state.tasks = [{ id: 7, status: "queued", operation: "use", sdk: "nodejs", version: "26.13.0", environment: "local" }] as typeof state.tasks;
    });
    state.tasks = [];
  });

  // The computer could not be asked, or had not read them again, and Undo made the version global all the same.
  it("does not give the version back where the computer cannot be asked", async () => {
    vi.mocked(snack).mockClear();
    item(menuOf("24.11.1"), "Stop using").onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    const now = state.inventory!;
    for (const fail of [
      () => vi.mocked(loadTasks).mockResolvedValueOnce(null),
      () => vi.mocked(reloadInstalledOf).mockResolvedValueOnce(null),
      () => vi.mocked(reloadInstalledOf).mockResolvedValueOnce({ ...now, installed: { ...now.installed, loading: true } }),
      () => vi.mocked(reloadInstalledOf).mockResolvedValueOnce({ ...now, installed: { ...now.installed, error: "vfox list failed" } }),
    ]) {
      fail();
      vi.mocked(api).mockClear();
      vi.mocked(snack).mockClear();
      undo!();
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of nodejs \u00b7 Could not check it, so it was not undone.", undefined, undefined, true, "local"));
      expect(written()).toEqual([]);
    }
  });

  // The version was given up on the page, and another one chosen in a terminal, which the page has not read: it still shows what the
  // task left. Undo asks the computer, through the reads that the page has, and does not go by what the page shows.
  it("does not give the version back where a terminal chose another one that the page has not read", async () => {
    const real = await vi.importActual<typeof import("./data")>("./data");
    vi.mocked(snack).mockClear();
    vi.mocked(api).mockResolvedValueOnce({ id: 3 });
    item(menuOf("24.11.1"), "Stop using").onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    const [shown] = state.inventory!.installed.value!;
    const computer = { ...state.inventory!, installed: { value: [{ ...shown, HasCurrent: true, Current: "26.13.0" }] } };
    // What the page shows: no global version, as the task that gave it up left it.
    Object.assign(shown, { HasCurrent: false, Current: "" });
    try {
      vi.mocked(api).mockImplementation(async (path) => (path.startsWith("/api/inventory") ? computer : []));
      vi.mocked(loadTasks).mockImplementationOnce(real.loadTasks);
      vi.mocked(reloadInstalledOf).mockImplementationOnce(real.reloadInstalledOf);
      vi.mocked(api).mockClear();
      vi.mocked(api).mockClear();
      vi.mocked(snack).mockClear();
      undo!();
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of nodejs \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
      expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual(["/api/tasks/3?wait=taken", "/api/tasks", "/api/inventory?refresh=installed"]);
      expect(written()).toEqual([]);
    } finally {
      vi.mocked(api).mockImplementation(async () => []);
    }
  });

  /** Gives the global version up, as the computer then says it, and gives the Undo that the snack bar offers. */
  async function givenUp(): Promise<() => void> {
    vi.mocked(snack).mockClear();
    vi.mocked(api).mockResolvedValueOnce({ id: 3 });
    item(menuOf("24.11.1"), "Stop using").onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    Object.assign(state.inventory!.installed.value![0], { HasCurrent: false, Current: "" });
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    return undo!;
  }

  // What Undo reads can be older than what the page shows by then, which a later read said, and Undo went by one of the two.
  it.each([
    ["it reads another global version, which the page does not show", { HasCurrent: true, Current: "26.13.0" }, {}],
    ["the page shows another one by then, which a later read said", {}, { HasCurrent: true, Current: "26.13.0" }],
    ["the plugin is listed no more where it reads it", null, {}],
  ])("does not give the version back where %s", async (_, read, shown) => {
    const undo = await givenUp();
    const now = state.inventory!;
    const saying = (plugin: object | null) => ({ ...now, installed: { value: plugin ? [{ ...now.installed.value![0], ...plugin }] : [] } });
    vi.mocked(reloadInstalledOf).mockImplementationOnce(async () => ((state.inventory = saying(shown)), saying(read)));
    undo();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of nodejs \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
    expect(written()).toEqual([]);
  });

  // A page that had nothing of the environment took the plugin for one without a global version, and Undo wrote over what there was.
  it("does not give the version back where the page has nothing of the environment to check against", async () => {
    const undo = await givenUp();
    vi.mocked(reloadInstalledOf).mockImplementationOnce(async () => {
      const read = state.inventory;
      state.inventory = null;
      return read;
    });
    undo();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of nodejs \u00b7 Could not check it, so it was not undone.", undefined, undefined, true, "local"));
    expect(written()).toEqual([]);
  });

  // The reads were numbered across the environments: that of another one made the read of this one count as an older one, which the page did not
  // take, and Undo, which found no plugin on the page, wrote over what a terminal had chosen.
  it("does not give the version back over a newer choice where the environment is left and come back to while it is read", async () => {
    const real = await vi.importActual<typeof import("./data")>("./data");
    const undo = await givenUp();
    const local = structuredClone(state.inventory!);
    const chosen = structuredClone(local);
    Object.assign(chosen.installed.value![0], { HasCurrent: true, Current: "26.13.0" });
    const held: ((value: unknown) => void)[] = [];
    vi.mocked(api).mockImplementation((path) => (path.startsWith("/api/inventory") ? new Promise((resolve) => held.push(resolve)) : Promise.resolve([])));
    vi.mocked(reloadInstalledOf).mockImplementationOnce(real.reloadInstalledOf);
    try {
      undo();
      await vi.waitFor(() => expect(held).toHaveLength(1));
      state.environment = "wsl:Ubuntu";
      forgetEnvironmentData();
      const other = real.loadInventory();
      held[1](local);
      await other;
      state.environment = "local";
      forgetEnvironmentData();
      held[0](chosen);
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of nodejs \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
      expect(written()).toEqual([]);
    } finally {
      vi.mocked(api).mockImplementation(async () => []);
      state.environment = "local";
    }
  });

  // An install that makes its version global, queued after the global one was given up, showed in nothing that Undo read, and
  // Undo, queued after it, gave back the old version over it.
  it("does not give the version back over what was asked for since, which may wait or have run", async () => {
    vi.mocked(snack).mockClear();
    vi.mocked(api).mockResolvedValueOnce({ id: 3 });
    item(menuOf("24.11.1"), "Stop using").onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    for (const since of [
      { id: 4, status: "queued", operation: "installUse", sdk: "nodejs", version: "26.13.0", environment: "local" },
      { id: 5, status: "succeeded", operation: "unuse", sdk: "nodejs", version: "", environment: "local" },
      { id: 6, status: "queued", operation: "uninstall", sdk: "nodejs", version: "24.11.1", environment: "local" },
      { id: 7, status: "queued", operation: "removePlugin", sdk: "nodejs", version: "", environment: "local" },
    ]) {
      state.tasks = [since] as typeof state.tasks;
      Object.assign(state.inventory!.installed.value![0], { HasCurrent: false, Current: "" });
      vi.mocked(api).mockClear();
      vi.mocked(snack).mockClear();
      undo!();
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of nodejs \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
      expect(written()).toEqual([]);
    }
    // A task that failed changed nothing.
    state.tasks = [{ id: 7, status: "failed", operation: "use", sdk: "nodejs", version: "26.13.0", environment: "local" }] as typeof state.tasks;
    undo!();
    await vi.waitFor(() => expect(written()).not.toEqual([]));
    state.tasks = [];
  });

  // What was asked for and not answered is in no list of tasks yet, and Undo, asked after it, gave back the old version over it.
  it("does not give the version back over what is asked for and not answered yet", async () => {
    vi.mocked(snack).mockClear();
    vi.mocked(api).mockResolvedValueOnce({ id: 3 });
    item(menuOf("24.11.1"), "Stop using").onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    Object.assign(state.inventory!.installed.value![0], { HasCurrent: false, Current: "" });
    const requests: RunRequest[] = [
      { operation: "use", sdk: "nodejs", version: "26.13.0", scope: "global" },
      { operation: "install", sdk: "nodejs", version: "26.13.0", use: true },
      { operation: "remove", sdk: "nodejs" },
    ];
    for (const request of requests) {
      let answer!: (value: unknown) => void;
      vi.mocked(api).mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)));
      const asked = queueTask(request);
      vi.mocked(api).mockClear();
      vi.mocked(snack).mockClear();
      undo!();
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Global version of nodejs \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
      expect(written()).toEqual([]);
      answer({ id: 4 });
      await asked;
    }
    // Once the computer has answered, the list of the tasks says what became of them, here that none is left.
    undo!();
    await vi.waitFor(() => expect(written()).not.toEqual([]));
  });

  // The request that Undo takes back is none that was asked for since, while the tasks that it is in are still read.
  it("gives the version back at once, while the tasks are still read after it was given up", async () => {
    vi.mocked(snack).mockClear();
    vi.mocked(api).mockResolvedValueOnce({ id: 3 });
    let read!: (tasks: typeof state.tasks) => void;
    vi.mocked(loadTasks).mockImplementationOnce(() => new Promise((resolve) => (read = resolve)));
    item(menuOf("24.11.1"), "Stop using").onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    Object.assign(state.inventory!.installed.value![0], { HasCurrent: false, Current: "" });
    vi.mocked(api).mockClear();
    undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "use", sdk: "nodejs", version: "24.11.1", scope: "global" }) }));
    read(state.tasks);
  });

  // The Global tag moved only once the task had run, which a queue of downloads may keep waiting for minutes.
  it("marks the version that is being made global at once", () => {
    state.tasks = [{ id: 1, status: "queued", operation: "use", sdk: "nodejs", version: "26.13.0", environment: "local" }] as typeof state.tasks;
    const shown = drawn(detailView(detail));
    expect(shown).toMatch(/class=item version inuse data-version=26\.13\.0/);
    expect(shown).toMatch(/class=item version data-version=24\.11\.1/);
    state.tasks = [{ id: 2, status: "running", operation: "unuse", sdk: "nodejs", version: "", environment: "local" }] as typeof state.tasks;
    expect(drawn(detailView(detail))).not.toContain("inuse");
    state.tasks = [];
  });

  // The button is filled across as it is pressed, and the page holds what it shows of the version in use until the fill has crossed: the
  // row of the version that is made global comes with its mark once the fill is gone, and not under it as the task is listed.
  it("goes on showing the version that was global as it, until the fill of the button that makes another global has crossed", () => {
    forgetToolchain();
    const page = new FakeDocument();
    const host = node(page, "span", "split", { left: 0, top: 0, width: 160, height: 40 }, page.body);
    try {
      const [useGlobally] = allBound(detailView(detail), "data-use=", "@click=") as ((event: unknown) => void)[];
      useGlobally({ currentTarget: { closest: () => host } });
      // The task is listed a moment after: the page would show its version as the global one at once, which the fill holds back.
      state.tasks = [{ id: 1, status: "queued", operation: "use", sdk: "nodejs", version: "26.13.0", environment: "local" }] as typeof state.tasks;
      const held = drawn(detailView(detail));
      expect(held).toMatch(/class=item version inuse data-version=24\.11\.1/);
      expect(held).toMatch(/class=item version data-version=26\.13\.0/);
      host.children[0].animations[0].finish();
      const crossed = drawn(detailView(detail));
      expect(crossed).toMatch(/class=item version inuse data-version=26\.13\.0/);
      expect(crossed).toMatch(/class=item version data-version=24\.11\.1/);
    } finally {
      // A fill that a failed expectation left crossing would keep its row as it is for the tests that follow.
      host.children[0]?.animations[0]?.finish();
      state.tasks = [];
      forgetToolchain();
    }
  });

  it("opens the dialog that has a project use the version", () => {
    item(menuOf("24.11.1"), "Use in a project…").onclick!();
    expect((vi.mocked(openSheet).mock.lastCall![0] as Sheet).title()).toBe("Use nodejs 24.11.1 in a project");
  });

  it("has a split button for another version, which uses it globally, or in a project from its menu", () => {
    const [useGlobally] = allBound(detailView(detail), "data-use=", "@click=") as (() => void)[];
    useGlobally();
    expect(runTask).toHaveBeenCalledWith({ operation: "use", sdk: "nodejs", version: "26.13.0", scope: "global" });
    const more = menuOf("26.13.0", "data-use-more=");
    expect(labels(more)).toEqual(["Use as global default", "Use in a project…"]);
    more[0].onclick!();
    expect(runTask).toHaveBeenLastCalledWith({ operation: "use", sdk: "nodejs", version: "26.13.0", scope: "global" });
    more[1].onclick!();
    expect((vi.mocked(openSheet).mock.lastCall![0] as Sheet).title()).toBe("Use nodejs 26.13.0 in a project");
  });

  it("has no button that uses the version that is in use", () => {
    // One split button for each of the two other versions.
    expect(allBound(detailView(detail), "data-use=", "@click=")).toHaveLength(2);
  });

  it("says the entries in the language of the page", () => {
    setLang("zh");
    expect(labels(menuOf("24.11.1")).slice(0, 3)).toEqual(["在项目中使用…", "停止使用", "复制安装路径"]);
  });

  // The menu stayed while a task ran for the version, from which it could be uninstalled or reinstalled meanwhile.
  it("offers nothing to do to a version while a task works on it", () => {
    state.tasks = [{ id: 1, status: "running", operation: "uninstall", sdk: "nodejs", version: "26.13.0", environment: "local" }] as typeof state.tasks;
    expect(allBound(detailView(detail), "data-more-version=", "@click=")).toHaveLength(2);
    expect(allBound(detailView(detail), "data-use=", "@click=")).toHaveLength(1);
  });

  it("names the buttons of each row for the version that they are of, which assistive technology reads", () => {
    const shown = drawn(detailView(detail));
    expect(shown).toContain("aria-label=More actions for 26.13.0");
    expect(shown).toContain("aria-label=Use globally 26.13.0");
    expect(shown).toContain("aria-label=More ways to use this version 17-system");
  });

  it("marks the version in use with the filled mark, which no other has", () => {
    expect(drawn(detailView(detail)).split("#i-check-circle-fill")).toHaveLength(2);
  });
});

describe("a plugin whose global version is not installed", () => {
  const missing = () => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    state.tasks = [];
    state.inventory = {
      vfox: { availability: "ready", version: "1.1.1" },
      installed: { value: [{ Name: "nodejs", Versions: ["22.21.0"], HasCurrent: false, Current: "", Missing: "26.13.0" }] },
      registry: { value: [] },
      config: { value: [] },
    };
  };

  it("says so over its versions, with the button that installs it", () => {
    missing();
    const view = detailView({ ...detail0, profileRead: true });
    expect(drawn(view)).toContain("26.13.0 is set globally but not installed");
    (bound(view, 'id="installMissingGlobal"', "@click=") as () => void)();
    expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "install", sdk: "nodejs", version: "26.13.0" }) });
  });

  it("shows that it is installed in the place of the button, and offers nothing where vfox is only read", () => {
    missing();
    state.tasks = [{ id: 1, status: "queued", operation: "install", sdk: "nodejs", version: "26.13.0", environment: "local" }] as typeof state.tasks;
    expect(drawn(detailView({ ...detail0, profileRead: true }))).not.toContain('id="installMissingGlobal"');
    missing();
    state.inventory!.vfox.availability = "outdated";
    expect(drawn(detailView({ ...detail0, profileRead: true }))).not.toContain('id="installMissingGlobal"');
  });
});

describe("a plugin with no version", () => {
  it("offers the versions that can be downloaded, where it finds no installs", () => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    state.inventory = { vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [{ Name: "nodejs", Versions: [], HasCurrent: false, Current: "" }] }, registry: { value: [] }, config: { value: [] } };
    const none = { ...detail0, profileRead: true, detection: { status: "unsupported", found: [], error: "" } } as DetailState;
    (bound(detailView(none), 'id="browseVersions"', "@click=") as () => void)();
    expect(navigate).toHaveBeenCalledWith({ page: "toolchain", sdk: "nodejs", download: true });
  });
});

describe("the focus once a version is uninstalled", () => {
  it("goes to the buttons of the version beside it", async () => {
    const row = { focus: vi.fn() };
    const asked: string[] = [];
    vi.stubGlobal("document", { querySelector: (selector: string) => (asked.push(selector), row) });
    await uninstallVersion(nodejs(["24.11.1", "22.21.0"]), "24.11.1");
    expect(row.focus).toHaveBeenCalled();
    expect(asked).toEqual(['#versionList [data-more-version="22.21.0"]']);
    asked.length = 0;
    await uninstallVersion(nodejs(["22.21.0"]), "22.21.0");
    expect(asked).toEqual(["#addVersionButton"]);
    vi.unstubAllGlobals();
  });
});

// The rows of the versions came and went at once, and the list jumped.
describe("a version that goes", () => {
  it("folds away, and cannot be pressed while it does", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    state.tasks = [];
    const installed = (versions: string[]) => {
      state.inventory = { vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [nodejs(versions)] }, registry: { value: [] }, config: { value: [] } };
    };
    installed(["24.11.1", "22.21.0"]);
    detailView({ ...detail0, profileRead: true });
    installed(["24.11.1"]);
    expect(drawn(detailView({ ...detail0, profileRead: true }))).toMatch(/class=nrow leaving \?inert=true[^>]*>.*data-version=22\.21\.0/s);
    vi.unstubAllGlobals();
  });
});

// Whether this machine has a shell of Unix to read the quoted words with.
function hasShell(): boolean {
  try {
    return execFileSync("sh", ["-c", "printf ok"], { encoding: "utf8" }) === "ok";
  } catch {
    return false;
  }
}

describe("the commands of a version", () => {
  it("copies the command that runs a program in a version, and says to type it after", async () => {
    const written: string[] = [];
    vi.stubGlobal("navigator", { clipboard: { writeText: async (text: string) => void written.push(text) } });
    const { copyExec } = await import("./sdk-detail");
    await copyExec("nodejs", "24.11.1");
    expect(written).toEqual(["vfox exec nodejs@24.11.1 -- "]);
    expect(snack).toHaveBeenLastCalledWith("Copied. Type the command after it.");
    vi.unstubAllGlobals();
  });

  // The words that the desktop quotes (mygo/ui/launch_test.go): what a shell reads as more than text is held back.
  it("copies a version that a shell would read as more than text between quotes, as the desktop does", async () => {
    const written: string[] = [];
    vi.stubGlobal("navigator", { clipboard: { writeText: async (text: string) => void written.push(text) } });
    const { copyExec } = await import("./sdk-detail");
    for (const version of ["1.0;touch x", "$(calc)", "&calc", "21 x", "it's", "`id`", "1\n2", ""]) await copyExec("nodejs", version);
    expect(written).toEqual([
      "vfox exec 'nodejs@1.0;touch x' -- ",
      "vfox exec 'nodejs@$(calc)' -- ",
      "vfox exec 'nodejs@&calc' -- ",
      "vfox exec 'nodejs@21 x' -- ",
      `vfox exec 'nodejs@it'\\''s' -- `,
      "vfox exec 'nodejs@`id`' -- ",
      "vfox exec 'nodejs@1\n2' -- ",
      "vfox exec nodejs@ -- ",
    ]);
    vi.unstubAllGlobals();
  });

  it("leaves the versions that vfox takes as they are, and quotes a word only where it has more than plain characters", async () => {
    const { execCommandLine } = await import("./sdk-detail");
    for (const [sdk, version] of [["nodejs", "22.21.0"], ["java", "21.0.1+12-tem"], ["golang", "1.23.4"], ["python", "3.13.1_x:y,z=a%b"]]) {
      expect(execCommandLine(sdk, version)).toBe(`vfox exec ${sdk}@${version} -- `);
    }
    expect([quoteWord("22.21.0"), quoteWord("--"), quoteWord("nodejs@22"), quoteWord(""), quoteWord("a b"), quoteWord("it's")]).toEqual(["22.21.0", "--", "nodejs@22", "''", "'a b'", `'it'\\''s'`]);
  });

  // The shell reads the quoted word back as the word, whatever it holds, and runs nothing that it holds (as mygo/ui/launch_test.go has it).
  itNeeding(hasShell(), "a shell of Unix (sh)")("is read back by a shell as the word it quotes, and runs nothing that the word holds", () => {
    const folder = mkdtempSync(join(tmpdir(), "vfox-quote-"));
    const canary = join(folder, "ran");
    try {
      for (const word of [`$(touch ${canary})`, "`touch " + canary + "`", `x;touch ${canary}`, `x&touch ${canary}`, "a b", "it's", "'", "''", '"q"', "a\\b", "*", "~", "$HOME", "1\n2", "é"]) {
        expect(execFileSync("sh", ["-c", "printf %s " + quoteWord(word)], { encoding: "utf8" })).toBe(word);
      }
      expect(existsSync(canary)).toBe(false);
    } finally {
      rmSync(folder, { recursive: true, force: true });
    }
  });

  it("says which program a shell runs where one hides the commands of the plugin, and nothing else", async () => {
    const { shadowing } = await import("./findings");
    const finding = (change: object) => ({ id: "path.shadowed", sdk: "NodeJS", version: "24.11.1", detail: { commands: "node, npm", winner: "/usr/bin/node" }, ...change });
    state.doctor.report = { ok: false, findings: [finding({ ignored: true }) as never] };
    expect(shadowing("nodejs")).toBeNull();
    state.doctor.report = { ok: false, findings: [finding({}) as never] };
    expect(shadowing("nodejs")).toEqual({ version: "24.11.1", commands: "node, npm", winner: "/usr/bin/node" });
    expect(shadowing("java")).toBeNull();
    state.doctor.report = null;
  });
});

// The count in the label of the tab of the versions says its words whole for assistive technology, in the tab that holds it, and rolls its number
// among the words where a version comes or goes (count-text.ts). The page has no DOM here: the template is read, and its counter is the one of
// motion.ts on a fake element that the test keeps, as lit-html keeps the nodes of a template that it renders again.
describe("the count in the tab of the versions", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  const installed = (versions: string[]) => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    state.tasks = [];
    state.inventory = { vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [nodejs(versions)] }, registry: { value: [] }, config: { value: [] } };
  };
  const view = (over: Partial<DetailState> = {}) => detailView({ ...detail0, profileRead: true, ...over } as DetailState);
  const three = ["26.13.0", "24.11.1", "22.21.0"];

  beforeEach(() => {
    vi.useFakeTimers();
    frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    counters = new Counters();
  });

  afterEach(() => {
    // The row of a version that went is kept for the fold that takes it away, which has a timer of its own (row-memory.ts, which does nothing
    // once the memory is forgotten): that is no count.
    forgetRows();
    vi.runOnlyPendingTimers();
    // Nothing runs at rest, whatever rolled.
    expect(frames, "frames asked for").not.toHaveBeenCalled();
    expect(vi.getTimerCount(), "timers left running").toBe(0);
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("says its words whole in the tab in a text that is not seen, and has the number rolled among the words that are seen", () => {
    installed(three);
    expect(drawn(view())).toContain(
      '<span><span class="countspoken">Versions (3)</span><span aria-hidden="true">Versions (<span class="countnum" 3></span>)</span></span></button>',
    );
    expect(numbersIn(view())).toEqual(["3"]);
  });

  it("says them in the language of the page, with the number where it puts it", () => {
    installed(three);
    setLang("zh");
    expect(drawn(view())).toContain('<span class="countspoken">版本（3）</span><span aria-hidden="true">版本（<span class="countnum" 3></span>）</span>');
  });

  it("has the count in the tab of the versions and in no other: the tab of the options says its words only", () => {
    installed(three);
    const profile = { search: undefined, facets: [], variables: [] } as unknown as DetailState["profile"];
    const shown = drawn(view({ profile }));
    expect(shown).toContain("data-tab=options");
    expect(numbersIn(view({ profile }))).toEqual(["3"]);
    expect(shown).toContain("<span>Options</span>");
  });

  it("rolls the number as a version is installed, and as one is removed, in the one element that the page keeps", () => {
    installed(three);
    const [host] = counters.draw(view());
    expect(counters.hosts).toHaveLength(1);
    expect(spokenOf(host)).toBe("3");
    expect(rolls(host)).toBe(false);
    installed([...three, "20.19.5"]);
    expect(counters.draw(view())[0]).toBe(host);
    expect(drawn(view())).toContain('<span class="countspoken">Versions (4)</span>');
    expect(spokenOf(host)).toBe("4");
    expect(placesOf(host)).toEqual([{ digit: "4", rolling: true, going: "3" }]);
    settle(host);
    installed(three);
    counters.draw(view());
    expect(spokenOf(host)).toBe("3");
    expect(placesOf(host)).toEqual([{ digit: "3", rolling: true, going: "4" }]);
  });

  // The roll is held to its frames, a screen of 60 Hz at a time (count-fake.ts): the places that change set off from the right, the old digit goes out
  // and fades as the new one comes in, and once it has been the new number is what shows and is said, with nothing that plays and no place that is clipped.
  it.each<[from: number, to: number]>([
    [3, 4],
    [9, 10],
    [10, 9],
    [99, 100],
  ])("rolls the number from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
    const versions = (count: number) => Array.from({ length: count }, (_, at) => "20." + at + ".0");
    installed(versions(from));
    const [host] = counters.draw(view());
    installed(versions(to));
    expect(counters.draw(view())[0]).toBe(host);
    expectRollFrameByFrame(host, String(from), String(to));
    expect(drawn(view())).toContain(`<span class="countspoken">Versions (${to})</span>`);
  });

  it("is the number of the tab at once, in either language, for a person who asks for less motion, with nothing that plays", () => {
    installed(three);
    const [host] = counters.draw(view());
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    installed([...three, "20.19.5"]);
    counters.draw(view());
    expectInPlaceAtOnce(host, "4");
    setLang("zh");
    installed(three);
    counters.draw(view());
    expectInPlaceAtOnce(host, "3");
    expect(drawn(view())).toContain('<span class="countspoken">版本（3）</span>');
  });

  it("rolls from none to the first version, which has the page offer its versions to download in the tab", () => {
    installed([]);
    const [host] = counters.draw(view());
    expect(spokenOf(host)).toBe("0");
    installed(["24.11.1"]);
    counters.draw(view());
    expect(placesOf(host)).toEqual([{ digit: "1", rolling: true, going: "0" }]);
  });

  it("plays nothing where the number stays, and the number is the new one at once for a person who asks for less motion", () => {
    installed(three);
    const [host] = counters.draw(view());
    counters.draw(view());
    counters.draw(view());
    expect(host.animations).toHaveLength(0);
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    installed([...three, "20.19.5"]);
    counters.draw(view());
    expect(spokenOf(host)).toBe("4");
    expect(placesOf(host)).toEqual([{ digit: "4", rolling: false, going: "" }]);
    expect(host.animations).toHaveLength(0);
  });
});

// The body of the details holds the pane of the tab that is shown, and tells the motion of the page (tab-motion.ts) which tab it is and which side of
// the one that was shown it is on where the person chose it: the rows of the tab that goes leave to the other side as the rows of the tab that comes come in.
describe("the body of the details", () => {
  const profile = { variables: [], legacyFiles: [], tips: [], docs: [], facets: [], search: null, shorthands: [], guide: { en: "", zh: "" } } as unknown as DetailState["profile"];
  const given = (over: Partial<DetailState> = {}) => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    state.tasks = [];
    state.inventory = { vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [nodejs(["24.11.1"])] }, registry: { value: [] }, config: { value: [] } };
    return detailView({ ...detail0, profileRead: true, ...over } as DetailState);
  };
  const swaps = (view: unknown) => givenTo(view, swapped({ tab: "", side: 0 })).map((values) => values[0]);

  beforeEach(() => vi.stubGlobal("matchMedia", () => ({ matches: false })));
  afterEach(() => vi.unstubAllGlobals());

  it("says the tab that the page shows, and no side where the page chose it", () => {
    expect(swaps(given())).toEqual([{ tab: "versions", side: 0 }]);
    // A plugin that is opened on its options, whatever side an earlier choice had.
    expect(swaps(given({ tab: "options", profile, tabChanged: false, tabSide: 1 } as Partial<DetailState>))).toEqual([{ tab: "options", side: 0 }]);
  });

  it("says the side that the person chose: the end for the options, which are after the versions, and the start for the versions", () => {
    expect(swaps(given({ tab: "options", profile, tabChanged: true, tabSide: 1 } as Partial<DetailState>))).toEqual([{ tab: "options", side: 1 }]);
    expect(swaps(given({ tab: "versions", profile, tabChanged: true, tabSide: -1 } as Partial<DetailState>))).toEqual([{ tab: "versions", side: -1 }]);
  });

  it("says the versions where the options are asked for and the plugin has none", () => {
    expect(swaps(given({ tab: "options", profile: null, tabChanged: true, tabSide: 1 } as Partial<DetailState>))).toEqual([{ tab: "versions", side: 1 }]);
  });

  it("has the tabs set the side from their order as one is chosen: the end for the options, the start for the versions, and none for the tab that is shown", () => {
    const chosen = { ...detail0, profileRead: true, profile } as DetailState & { tabSide?: number };
    // The buttons of the tabs, in the order of the bar: the versions, then the options.
    const buttons = () => allBound(detailView(chosen), "data-tab=", "@click=") as (() => void)[];
    given();
    buttons()[1]();
    expect([chosen.tab, chosen.tabChanged, chosen.tabSide]).toEqual(["options", true, 1]);
    // The side of a choice that changes nothing is not changed.
    chosen.tabSide = 7;
    buttons()[1]();
    expect(chosen.tabSide).toBe(7);
    buttons()[0]();
    expect([chosen.tab, chosen.tabChanged, chosen.tabSide]).toEqual(["versions", true, -1]);
  });
});
