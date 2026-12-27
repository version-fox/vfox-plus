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
import { api, ApiError, confirmDlg, showError, snack, type StorageFolder } from "./api";
import { configSection, configValue, GITHUB_MIRROR, openGithubMirror, openMigrate, setConfig } from "./config";
import { loadInventory, reloadConfigOf } from "./data";
import { allBound, bound, drawn } from "./fake-page";
import { openMenu, openSheet, type MenuItem, type Sheet } from "./overlay";
import { emptyRead, forgetEnvironmentData, state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
// An Undo reads the environment of its change (apiIn), which is the computer here, whose answers `api` gives.
const toApi = vi.hoisted(() => (api: (path: string, opts?: RequestInit) => unknown) => (_: string, path: string, opts?: RequestInit) => (opts === undefined ? api(path) : api(path, opts)));
vi.mock("./api", async (original) => {
  const api = vi.fn();
  return { ...(await original<typeof import("./api")>()), api, apiIn: toApi(api), confirmDlg: vi.fn(), showError: vi.fn(), snack: vi.fn() };
});
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadInventory: vi.fn(async () => {}), reloadConfigOf: vi.fn(async () => state.inventory), loadProjects: vi.fn(async () => {}), loadStorage: vi.fn(async () => {}), loadTasks: vi.fn(async () => {}) }));
vi.mock("./router", () => ({ navigate: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const entries = [
  { Key: "proxy.enable", Value: "false" },
  { Key: "registry.address", Value: "" },
  { Key: "github.baseUrl", Value: "" },
  { Key: "storage.sdkPath", Value: "" },
  { Key: "legacyVersionFile.strategy", Value: "specified" },
  { Key: "path.preserve", Value: "[]", List: true },
  { Key: "diagnostics.ignore", Value: "[sdk.drift:flutter@3.47.0]", List: true },
  { Key: "aliases", Value: "map[]", List: true },
  { Key: "made.up", Value: "x" },
];

const inventoryOf = (availability: string) => {
  state.inventory = { vfox: { availability, version: "1.1.1" }, installed: { value: [] }, registry: { value: [] }, config: { value: structuredClone(entries) } };
};

const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
const close = vi.fn();
const view = () => sheet().body(close);
const submit = () => (bound(view(), "<form", "@submit=") as (event: unknown) => Promise<void>)({ preventDefault: () => {} });
const type = (id: string, value: string) => (bound(view(), `id="${id}"`, "@input=") as (event: unknown) => void)({ target: { value } });
const flat = (part: unknown) => drawn(part).replace(/\s+/g, " ");
const section = () => flat(configSection());

beforeEach(() => {
  vi.mocked(api).mockReset().mockResolvedValue({});
  vi.mocked(confirmDlg).mockReset().mockResolvedValue(true);
  vi.mocked(openSheet).mockReset();
  vi.mocked(openMenu).mockReset();
  vi.mocked(snack).mockReset();
  vi.mocked(showError).mockReset();
  vi.mocked(loadInventory).mockClear();
  close.mockReset();
  state.environment = "local";
  state.tasks = [];
  state.projects = { projects: [], suggestions: [] };
  state.storage = { ...emptyRead<StorageFolder>(), value: { path: "/home/u/.vfox/sdks" }, stale: false };
  inventoryOf("ready");
});

afterEach(() => vi.unstubAllGlobals());

// The configuration was a list of bare keys, with 0s and — for values, and booleans that were typed as true or false.
describe("the settings of the configuration of vfox", () => {
  it("name each key that they know, with its key, and have the control that fits it", () => {
    const shown = section();
    expect(shown).toContain("Download through a proxy");
    expect(shown).toContain('data-config-switch=proxy.enable aria-checked=false');
    expect(shown).toContain('data-config-choice=legacyVersionFile.strategy');
    expect(shown).toContain(">As written<");
    expect(shown).toContain("made.up");
    expect(shown).toContain("Other settings");
    // The aliases are edited in the options of their plugins.
    expect(shown).not.toContain("aliases");
  });

  it("show a switch where it is put at once, and put it back where vfox refuses it", async () => {
    let refuse!: (error: Error) => void;
    vi.mocked(api).mockImplementation(() => new Promise((_, reject) => (refuse = reject)));
    const set = setConfig("proxy.enable", "true");
    expect(configValue("proxy.enable")).toBe("true");
    refuse(new ApiError("vfox said no", 400));
    await expect(set).resolves.toBe(false);
    expect(configValue("proxy.enable")).toBe("false");
    expect(showError).toHaveBeenCalledWith("vfox said no");
  });

  it("take a key back to its default with a snack bar that undoes it", async () => {
    state.inventory!.config.value!.find((entry) => entry.Key === "registry.address")!.Value = "https://mirror.example";
    // registry.address is the first of the keys that have a menu.
    (allBound(configSection(), "data-more=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    const [, reset] = vi.mocked(openMenu).mock.lastCall![1] as MenuItem[];
    await reset.onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [message, action, undo] = vi.mocked(snack).mock.lastCall!;
    expect([message, action]).toEqual(["registry.address is back to its default", "Undo"]);
    vi.mocked(api).mockClear();
    undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/config", { method: "PUT", body: JSON.stringify({ key: "registry.address", value: "https://mirror.example" }) }));
  });

  // Undo wrote the value of before over one that another device had set meanwhile.
  it("do not undo the reset of a key that was changed elsewhere meanwhile", async () => {
    const entry = state.inventory!.config.value!.find((entry) => entry.Key === "registry.address")!;
    entry.Value = "https://mirror.example";
    // The reset leaves the default, which the inventory then says.
    vi.mocked(loadInventory).mockImplementationOnce(async () => ((entry.Value = ""), state.inventory));
    (allBound(configSection(), "data-more=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    const [, reset] = vi.mocked(openMenu).mock.lastCall![1] as MenuItem[];
    await reset.onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    // Another device or a terminal sets it, which the page has the computer read anew as Undo is pressed.
    vi.mocked(reloadConfigOf).mockImplementationOnce(async () => ((entry.Value = "https://other.example"), state.inventory));
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("registry.address \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
    expect(api).not.toHaveBeenCalled();
  });

  // The computer could not be asked, or had not read the configuration again, and Undo wrote the value of before all the same.
  it("do not undo a reset that cannot be checked", async () => {
    const entry = state.inventory!.config.value!.find((entry) => entry.Key === "registry.address")!;
    entry.Value = "https://mirror.example";
    vi.mocked(loadInventory).mockImplementationOnce(async () => ((entry.Value = ""), state.inventory));
    (allBound(configSection(), "data-more=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    const [, reset] = vi.mocked(openMenu).mock.lastCall![1] as MenuItem[];
    await reset.onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    const now = state.inventory!;
    for (const read of [null, { ...now, config: { ...now.config, loading: true } }, { ...now, config: { ...now.config, error: "vfox config failed" } }]) {
      vi.mocked(reloadConfigOf).mockResolvedValueOnce(read);
      vi.mocked(api).mockClear();
      vi.mocked(snack).mockClear();
      undo!();
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("registry.address \u00b7 Could not check it, so it was not undone.", undefined, undefined, true, "local"));
      expect(api).not.toHaveBeenCalled();
    }
  });

  /** Takes registry.address back to its default, which the inventory then says unless `read` says otherwise, and gives the Undo that is offered. */
  async function resetting(read?: () => void): Promise<() => void> {
    const entry = state.inventory!.config.value!.find((entry) => entry.Key === "registry.address")!;
    entry.Value = "https://mirror.example";
    vi.mocked(loadInventory).mockImplementationOnce(async () => (read ? read() : (entry.Value = ""), state.inventory));
    (allBound(configSection(), "data-more=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    const [, reset] = vi.mocked(openMenu).mock.lastCall![1] as MenuItem[];
    await reset.onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    return undo!;
  }

  // What Undo reads can be older than what the page shows by then, which a later read said, and Undo went by one of the two.
  it("do not undo a reset where the read says another value, which the page does not show", async () => {
    const undo = await resetting();
    const read = structuredClone(state.inventory!);
    read.config.value!.find((entry) => entry.Key === "registry.address")!.Value = "https://other.example";
    vi.mocked(reloadConfigOf).mockResolvedValueOnce(read);
    undo();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("registry.address \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
    expect(api).not.toHaveBeenCalled();
  });

  // A page that had nothing of the environment took the key for one at its default, and Undo wrote over what there was.
  it("do not undo a reset where the page has nothing of the environment to check against", async () => {
    const undo = await resetting();
    vi.mocked(reloadConfigOf).mockImplementationOnce(async () => {
      const read = state.inventory;
      state.inventory = null;
      return read;
    });
    undo();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("registry.address \u00b7 Could not check it, so it was not undone.", undefined, undefined, true, "local"));
    expect(api).not.toHaveBeenCalled();
  });

  it("do not undo a reset whose value the page could not say", async () => {
    const now = state.inventory!;
    // The page has dropped what it showed by the time that the reset is answered, so that what the reset left is not known.
    const undo = await resetting(() => (state.inventory = null));
    state.inventory = now;
    now.config.value!.find((entry) => entry.Key === "registry.address")!.Value = "";
    undo();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("registry.address \u00b7 Could not check it, so it was not undone.", undefined, undefined, true, "local"));
    expect(api).not.toHaveBeenCalled();
  });

  // The reads were numbered across the environments: that of another one made the read of this one count as an older one, which the page did not
  // take, and Undo, which found no value on the page, wrote over what a terminal had set.
  it("do not undo a reset over a newer value where the environment is left and come back to while it is read", async () => {
    const real = await vi.importActual<typeof import("./data")>("./data");
    const undo = await resetting();
    const local = structuredClone(state.inventory!);
    const chosen = structuredClone(local);
    chosen.config.value!.find((entry) => entry.Key === "registry.address")!.Value = "https://other.example";
    const held: ((value: unknown) => void)[] = [];
    vi.mocked(api).mockImplementation((path) => (path.startsWith("/api/inventory") ? new Promise((resolve) => held.push(resolve)) : Promise.resolve({})));
    vi.mocked(reloadConfigOf).mockImplementationOnce(real.reloadConfigOf);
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
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("registry.address \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
      expect(api).not.toHaveBeenCalledWith("/api/config", expect.anything());
    } finally {
      state.environment = "local";
    }
  });

  // A value saved after the reset, which the computer had not taken yet, was written over by Undo.
  it("do not undo the reset of a key that was written since", async () => {
    const entry = state.inventory!.config.value!.find((entry) => entry.Key === "registry.address")!;
    entry.Value = "https://mirror.example";
    vi.mocked(loadInventory).mockImplementationOnce(async () => ((entry.Value = ""), state.inventory));
    (allBound(configSection(), "data-more=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    await (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[])[1].onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    // The editor of the key, whose save the computer has not answered yet.
    (allBound(configSection(), "data-more=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[])[0].onclick!();
    type("configValue", "https://other.example");
    vi.mocked(api).mockImplementation(() => new Promise(() => {}));
    void submit();
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("registry.address \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
    expect(api).not.toHaveBeenCalled();
  });

  it("ask before they take a list away, which vfox config cannot write again", async () => {
    vi.mocked(confirmDlg).mockResolvedValue(false);
    // The only list that is not empty is diagnostics.ignore.
    await (allBound(configSection(), "data-config-reset=", "@click=")[0] as () => Promise<void>)();
    await vi.waitFor(() => expect(confirmDlg).toHaveBeenCalled());
    expect(api).not.toHaveBeenCalled();
    vi.mocked(confirmDlg).mockResolvedValue(true);
    (allBound(configSection(), "data-config-reset=", "@click=")[0] as () => void)();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/config?key=diagnostics.ignore", { method: "DELETE" }));
  });

  it("offer nothing to change where vfox is only read", () => {
    inventoryOf("outdated");
    const shown = section();
    expect(shown).toContain("data-config-switch=proxy.enable aria-checked=false aria-label=Download through a proxy ?disabled=true");
    expect(shown).not.toContain("data-more=");
    expect(shown).not.toContain("storageMove");
    expect(shown).not.toContain("data-config-reset");
  });

  it("say why they could not be read, with the button that reads them again", () => {
    state.inventory!.config = { value: null, error: "vfox did not answer in time, and was stopped." };
    expect(section()).toContain("vfox did not answer in time, and was stopped.");
    (bound(configSection(), 'id="configRetry"', "@click=") as () => void)();
    expect(loadInventory).toHaveBeenCalled();
  });
});

// vfox 1.1.1 reads github.baseUrl for what it downloads of GitHub, which it does not check: the mirror is asked about.
describe("the GitHub mirror of vfox", () => {
  beforeEach(() => openGithubMirror(""));

  it("takes an https or http address alone, and asks before it saves one", async () => {
    type("githubIn", "mirror.example.org/github");
    await submit();
    expect(api).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("Enter an address that starts with https:// or http://.");
    (bound(view(), `data-value=`, "@click=") as () => void)();
    type("githubIn", GITHUB_MIRROR);
    vi.mocked(confirmDlg).mockResolvedValue(false);
    await submit();
    expect(api).not.toHaveBeenCalled();
    vi.mocked(confirmDlg).mockResolvedValue(true);
    await submit();
    expect(api).toHaveBeenCalledWith("/api/config", { method: "PUT", body: JSON.stringify({ key: "github.baseUrl", value: GITHUB_MIRROR }) });
    expect(close).toHaveBeenCalled();
  });

  it("takes it back to github.com without a question", async () => {
    type("githubIn", "");
    await submit();
    expect(confirmDlg).not.toHaveBeenCalled();
    expect(api).toHaveBeenCalledWith("/api/config?key=github.baseUrl", { method: "DELETE" });
  });
});

// What is kept in the PATH has a meaning only with the modes that rebuild it, as the desktop shows it (mygo/ui/settings.go).
describe("path.preserve, which is shown only with the modes that rebuild the PATH", () => {
  const withMode = (value: string | null) => {
    const others = state.inventory!.config.value!.filter((entry) => entry.Key !== "path.mode");
    state.inventory!.config.value = value === null ? others : [...others, { Key: "path.mode", Value: value }];
  };

  it.each([
    ["unset", null],
    ["legacy", "legacy"],
  ])("is not shown with path.mode %s", (_, value) => {
    withMode(value);
    expect(section()).not.toContain("data-config=path.preserve");
  });

  it.each(["baseline", "aggressive"])("is shown with path.mode %s", (value) => {
    withMode(value);
    expect(section()).toContain("data-config=path.preserve");
  });

  // The mode that is chosen shows at once, and the row comes or goes with it, as the desktop draws it at each change.
  it("comes and goes as the mode is chosen", async () => {
    withMode("legacy");
    const baseline = setConfig("path.mode", "baseline");
    expect(section()).toContain("data-config=path.preserve");
    await baseline;
    const legacy = setConfig("path.mode", "legacy");
    expect(section()).not.toContain("data-config=path.preserve");
    await legacy;
  });
});

// vfox moves what it installed with `vfox migrate`; setting storage.sdkPath alone made the versions seem to vanish.
describe("moving the installed versions", () => {
  beforeEach(() => (state.inventory!.features = ["moveStorage"]));

  // An older vfox+ cannot move them: the row offered to, and the task was refused.
  it("is not offered by a computer that cannot, not even to finish a move", () => {
    delete state.inventory!.features;
    expect(section()).toContain("/home/u/.vfox/sdks");
    expect(section()).not.toContain('id="storageMove"');
    state.storage.value = { path: "/home/u/.vfox/sdks", pending: "/data/vfox" };
    expect(section()).not.toContain('id="storageResume"');
  });

  // A move that is cancelled rolls back after its task says so, and the row said meanwhile that it was interrupted, with the
  // button that moves on, which stayed after the move had put everything back.
  it("shows no interrupted move while one runs or rolls back", () => {
    state.storage.value = { path: "/home/u/.vfox/sdks", pending: "/data/vfox" };
    for (const status of ["running", "cancelled"] as const) {
      state.tasks = [{ id: 3, status, operation: "migrate", environment: "local" }] as typeof state.tasks;
      const shown = section();
      expect(shown, status).toContain('role="progressbar"');
      expect(shown, status).not.toContain("was interrupted");
    }
    state.tasks = [{ id: 3, status: "cancelled", operation: "migrate", environment: "local", finishedAt: "2026-12-11T17:00:00Z" }] as typeof state.tasks;
    expect(section()).toContain('id="storageResume"');
    state.tasks = [];
  });

  it("shows the folder with the button that moves them, and no field that sets the path", () => {
    const shown = section();
    expect(shown).toContain("/home/u/.vfox/sdks");
    expect(shown).toContain('id="storageMove"');
    expect(shown).not.toContain("data-more=storage.sdkPath");
  });

  it("refuses a folder that is not a full path, and the one that holds the versions already", async () => {
    openMigrate();
    type("migrateIn", "sdks");
    await submit();
    expect(drawn(view())).toContain("sdks is not a full path");
    type("migrateIn", "/home/u/.vfox/sdks/");
    expect(drawn(view())).toContain("The versions are in this folder already.");
    expect(bound(view(), 'id="migrateOk"', "?disabled=")).toBe(true);
    await submit();
    expect(api).not.toHaveBeenCalled();
  });

  it("queues the move, whose task the list then shows", async () => {
    openMigrate();
    type("migrateIn", "/data/vfox");
    await submit();
    expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "migrate", path: "/data/vfox" }) });
    expect(close).toHaveBeenCalled();
  });

  it("finishes a move that was interrupted", async () => {
    state.storage.value = { path: "/home/u/.vfox/sdks", pending: "/data/vfox" };
    const shown = section();
    expect(shown).toContain("A move to /data/vfox was interrupted");
    await (bound(configSection(), 'id="storageResume"', "@click=") as () => Promise<void>)();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "migrate", path: "/data/vfox" }) }));
  });
});
