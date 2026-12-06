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
import { confirmDlg, type InstalledSdk } from "./api";
import { allBound } from "./fake-page";
import { setLang } from "./i18n";
import { openMenu, openSheet, type MenuItem, type Sheet } from "./overlay";
import { detailView, removePlugin, uninstallVersion } from "./sdk-detail";
import type { DetailState } from "./sdk-data";
import { state } from "./state";
import { runTask } from "./tasks";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), confirmDlg: vi.fn(async () => true), copyText: vi.fn(async () => {}) }));
vi.mock("./tasks", async (original) => ({ ...(await original<typeof import("./tasks")>()), runTask: vi.fn(async () => true) }));
vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadProjects: vi.fn(async () => {}) }));

const nodejs = (versions: string[]): InstalledSdk => ({ Name: "nodejs", Versions: versions, HasCurrent: true, Current: "24.11.1" });

beforeEach(() => {
  vi.mocked(confirmDlg).mockReset().mockResolvedValue(true);
  vi.mocked(runTask).mockReset().mockResolvedValue(true);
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

  it("offers the version in use to be used in a project, to be given up and to be copied, besides what the others have", () => {
    expect(labels(menuOf("24.11.1"))).toEqual(["Use in a project…", "Stop using", "Copy installation path", "Reinstall", "Name alias", "Uninstall"]);
  });

  it("offers another version the copy of its directory, and no more of the use that its split button has", () => {
    expect(labels(menuOf("26.13.0"))).toEqual(["Copy installation path", "Reinstall", "Name alias", "Uninstall"]);
  });

  it("offers a version that is linked no reinstall, which vfox does not own", () => {
    expect(labels(menuOf("17-system"))).toEqual(["Copy installation path", "Name alias", "Uninstall"]);
  });

  it("gives up the version in use for every project that does not say otherwise: the global scope", () => {
    item(menuOf("24.11.1"), "Stop using").onclick!();
    expect(runTask).toHaveBeenCalledWith({ operation: "unuse", sdk: "nodejs", scope: "global" });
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
});
