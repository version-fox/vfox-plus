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
import { render } from "lit-html";
import type { Project, Task } from "./api";
import { bound, drawn, FakePage } from "./fake-page";
import { setLang } from "./i18n";
import { openMigrate } from "./config";
import { openSheet, type Sheet } from "./overlay";
import { openProject } from "./project-actions";
import { navigate } from "./router";
import type { DetailState } from "./sdk-data";
import { installWithVfox } from "./system";
import { state } from "./state";
import { runTask } from "./tasks";
import { closePalette, openPalette, paletteGroups, paletteShown, renderPalette, type PaletteItem } from "./palette";

vi.mock("./router", () => ({ navigate: vi.fn(), goUp: vi.fn() }));
vi.mock("./tasks", async (original) => ({ ...(await original<typeof import("./tasks")>()), runTask: vi.fn(async () => true), clearFinished: vi.fn() }));
vi.mock("./system", async (original) => ({ ...(await original<typeof import("./system")>()), installWithVfox: vi.fn() }));
vi.mock("./project-actions", async (original) => ({ ...(await original<typeof import("./project-actions")>()), openProject: vi.fn() }));
vi.mock("./config", async (original) => ({ ...(await original<typeof import("./config")>()), openMigrate: vi.fn() }));
vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn(), closeOverlays: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const project = (name: string): Project => ({ path: "/work/" + name, name, source: "added", loading: false, file: true, missing: 0, tools: [] });

beforeEach(() => {
  setLang("en");
  vi.mocked(runTask).mockClear();
  vi.mocked(navigate).mockClear();
  state.environment = "local";
  state.environments = null;
  state.detail = null;
  state.tasks = [];
  state.projects = { projects: [project("api"), project("web")], suggestions: [] };
  state.inventory = {
    vfox: { availability: "ready", version: "1.1.1" },
    installed: {
      value: [
        { Name: "golang", Versions: ["1.22.0", "1.21.0"], HasCurrent: true, Current: "1.22.0" },
        { Name: "java", Versions: ["21.0.5", "17.0.13"], HasCurrent: true, Current: "17.0.13" },
        { Name: "nodejs", Versions: ["24.11.1", "22.12.0", "20.18.1"], HasCurrent: true, Current: "22.12.0" },
      ],
    },
    registry: { value: [{ Name: "python", Homepage: "", Official: true }, { Name: "nodejs", Homepage: "", Official: true }] },
    config: { value: [] },
    features: ["moveStorage", "ignoreFindings"],
  };
});

// After the dialog is closed, which the tests of it do on the page that they stubbed.
afterEach(() => vi.unstubAllGlobals());

const items = (query: string): PaletteItem[] => paletteGroups(query).flatMap((group) => group.items);
const labels = (query: string) => items(query).map((item) => item.label);
const run = (query: string, label: string) => items(query).find((item) => item.label === label)!.run();

describe("the command palette", () => {
  it("lists the commands, the installed SDKs and the projects before anything is typed", () => {
    expect(paletteGroups("").map((group) => group.title)).toEqual(["Commands", "Installed SDKs", "Projects"]);
    expect(labels("")).toEqual(expect.arrayContaining(["Go to Overview", "Check health", "Refresh", "Update all plugins", "Open golang", "Open api"]));
  });

  it("offers the installed versions that a version names first, under no title, and the download of one that is missing", () => {
    expect(paletteGroups("node 24")[0]).toMatchObject({ title: "", items: [{ label: "Use nodejs 24.11.1" }] });
    expect(labels("node 24")).not.toContain("Use nodejs 22.12.0");
    expect(labels("node 24")).not.toContain("Install nodejs 24");
    run("node 24", "Use nodejs 24.11.1");
    expect(runTask).toHaveBeenCalledWith({ operation: "use", sdk: "nodejs", version: "24.11.1", scope: "global" });
    expect(labels("node 18").slice(0, 2)).toEqual(["Install nodejs 18", "Install nodejs@18 by name"]);
    run("install java 21", "Install java 21");
    expect(installWithVfox).toHaveBeenCalledWith("java", "21");
    expect(labels("install go")).toContain("Install a version of golang");
  });

  // The version in use is installed: the palette offered to install it, and to install it by its name.
  it("offers no install of a version that is installed and in use, but opens its plugin", () => {
    for (const query of ["use nodejs 22.12.0", "node 22", "nodejs@22.12.0"]) {
      expect(labels(query).filter((label) => label.startsWith("Install")), query).toEqual([]);
      expect(labels(query), query).toContain("Open nodejs");
    }
  });

  it("knows a plugin by the short name of its SDK", () => {
    expect(labels("use go")).toEqual(expect.arrayContaining(["Use golang 1.21.0"]));
    expect(labels("use go")).not.toContain("Use golang 1.22.0");
  });

  it("opens projects and plugins, and adds a plugin of the registry that is not installed", () => {
    run("打开 api", "Open api");
    expect(openProject).toHaveBeenCalledWith("/work/api");
    run("nodejs", "Open nodejs");
    expect(navigate).toHaveBeenCalledWith({ page: "toolchain", sdk: "nodejs", download: false });
    expect(labels("pyth")).toContain("Add plugin python");
    expect(labels("nodejs")).not.toContain("Add plugin nodejs");
  });

  // "open settings" found nothing: "open" looked for projects and plugins alone.
  it("opens a page by its name, in the language of the page and in English", () => {
    run("open settings", "Go to Settings");
    expect(navigate).toHaveBeenCalledWith({ page: "settings" });
    expect(items("go tas")[0].label).toBe("Go to Tasks");
    setLang("zh");
    expect(items("打开任务")[0].label).toBe("前往任务");
    expect(items("open settings")[0].label).toBe("前往设置");
  });

  // A verb alone, and a version on its own after a plugin, found nothing.
  it("finds entries by the words of their titles and names, in the language of the page and in English", () => {
    expect(labels("use")).toEqual(expect.arrayContaining(["Use golang 1.21.0", "Use java 21.0.5"]));
    expect(labels("health")).toContain("Check health");
    setLang("zh");
    expect(labels("health")).toContain("检查健康");
    expect(labels("overview")).toContain("前往总览");
    expect(items("安装 java 21")[0].label).toBe("安装 java 21");
  });

  it("offers nothing that changes vfox where vfox is only read, but opens what is named", () => {
    state.inventory!.vfox.availability = "outdated";
    expect(labels("node 24")).not.toContain("Use nodejs 24.11.1");
    expect(labels("node 24")).not.toContain("Install nodejs 24");
    expect(labels("node 24")).toContain("Open nodejs");
    expect(labels("")).not.toContain("Update all plugins");
    expect(labels("pyth")).not.toContain("Add plugin python");
    expect(labels("")).not.toContain("Move the installed versions");
  });

  it("has the commands of the desktop, with the keys of the pages", () => {
    expect(labels("")).toEqual(expect.arrayContaining(["Add plugin", "Add from source", "SDKs on this computer", "Add project"]));
    expect(items("").find((item) => item.label === "Go to Toolchain")!.detail).toBe("Ctrl+3");
  });

  // An older vfox+ cannot move the installed versions: the command opened the dialog of a task that it refused.
  it("has no move of the installed versions where the computer cannot move them", () => {
    delete state.inventory!.features;
    expect(labels("")).not.toContain("Move the installed versions");
    expect(labels("move")).not.toContain("Move the installed versions");
  });

  it("has the commands of the pages, such as the move of the installed versions", () => {
    run("move", "Move the installed versions");
    expect(openMigrate).toHaveBeenCalled();
    run("settings", "Go to Settings");
    expect(navigate).toHaveBeenCalledWith({ page: "settings" });
  });

  // "Install by name" put the details of its plugin in the place of those of the page behind, which lost what was typed
  // there, and the page took its own back at once, so that the dialog never got what the profile of the plugin says.
  it("installs by name without taking the details of the page behind it", async () => {
    const shown = { name: "java", query: "21" } as unknown as DetailState;
    state.detail = shown;
    const profile = { shorthands: [{ name: "pypy", meaning: { en: "PyPy", zh: "PyPy" } }], guide: { en: "", zh: "" } };
    const answer = (body: unknown) => new Response(JSON.stringify(body), { headers: { "Content-Type": "application/json" } });
    vi.stubGlobal("fetch", async (url: string) => answer(url.endsWith("/api/sdks/python/profile") ? profile : []));
    run("python 3.13", "Install python@3.13 by name");
    expect(state.detail).toBe(shown);
    const sheet = vi.mocked(openSheet).mock.lastCall![0] as Sheet;
    await vi.waitFor(() => expect(drawn(sheet.body(() => {}))).toContain("pypy"));
    expect(state.detail).toBe(shown);
  });

  it("says nothing of what nothing matches", () => {
    expect(paletteGroups("zzz")).toEqual([]);
  });
});

// The dialog of the palette on a page without a browser: the field, the dialog that holds it, and a key as the browser hands
// it on, from what has the focus up to the dialog.
function dialog() {
  const page = new FakePage();
  const app = page.element("app");
  page.all.set(".app, #barNav", [app]);
  const palette = page.element("palette");
  const box = page.element("paletteDialog", palette);
  const field = page.element("paletteInput", box);
  page.element("paletteBody", box);
  palette.found.set("#paletteInput", field);
  vi.stubGlobal("document", page);
  vi.stubGlobal("window", globalThis);
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  openPalette();
  const handlers = palette as unknown as { onkeydown?: ((event: unknown) => void) | null };
  const view = () => vi.mocked(render).mock.lastCall![0];
  /** Presses a key where the focus is, with what else the browser says of it. */
  const press = (key: string, over: Record<string, unknown> = {}) => {
    const event = { key, preventDefault: vi.fn(), ...over };
    if (page.activeElement === field) (bound(view(), 'id="paletteInput"', "@keydown=") as ((event: unknown) => void) | undefined)?.(event);
    handlers.onkeydown?.(event);
    return event;
  };
  /** Gives the focus to an element, as a press on what it is, or holds, does: focusin comes up to the dialog. */
  const focus = (element: typeof field) => {
    element.focus();
    palette.dispatch("focusin", { target: element });
  };
  /** The title of the entry that is highlighted. */
  const selected = () => /aria-selected=true[\s\S]*?<span class="grow"><span>([^<]*)<\/span>/.exec(drawn(view()))?.[1];
  return { page, box, field, press, focus, selected, view };
}

describe("the dialog of the palette", () => {
  afterEach(() => closePalette());

  // Enter that confirms what an input method composes ran the entry that was highlighted, and Escape closed the palette.
  it("leaves the keys of an input method that composes to it", () => {
    const on = dialog();
    on.press("Enter", { isComposing: true });
    // Safari ends the composition first, and sends the Enter after it, with the key code 229.
    on.press("Enter", { keyCode: 229 });
    on.press("Escape", { isComposing: true });
    expect(navigate).not.toHaveBeenCalled();
    expect(paletteShown()).toBe(true);
    on.press("Enter");
    expect(navigate).toHaveBeenCalledWith({ page: "overview" });
  });

  // A press on the title of a group, or on the key hints, took the focus from the field, and Escape, the arrows and Enter did
  // nothing any more.
  it("gives the field the focus again that a press on what is no entry took", () => {
    const on = dialog();
    expect(on.page.activeElement).toBe(on.field);
    on.focus(on.box);
    expect(on.page.activeElement).toBe(on.field);
  });

  // A task that ended while the palette was open put "Clear" among the commands, and the highlight came to the command before
  // the one that the person had moved to, which Enter then ran.
  const finished = { id: 1, status: "failed", operation: "install", sdk: "java", version: "21" } as Task;
  const moveTo = (on: ReturnType<typeof dialog>, title: string) => {
    for (let i = 0; i < 30 && on.selected() !== title; i++) on.press("ArrowDown");
    expect(on.selected()).toBe(title);
  };

  it("keeps the entry that the person moved to as the list changes", () => {
    const on = dialog();
    moveTo(on, "Add project");
    state.tasks = [finished];
    renderPalette();
    expect(on.selected()).toBe("Add project");
    on.press("Enter");
    expect(navigate).toHaveBeenCalledWith({ page: "projects", project: null });
  });

  it("highlights the first entry again where the one that was moved to went", () => {
    state.tasks = [finished];
    const on = dialog();
    moveTo(on, "Clear finished");
    state.tasks = [];
    renderPalette();
    expect(on.selected()).toBe("Go to Overview");
    // Nor does the highlight go back to it as it comes again: the person did not ask for that.
    state.tasks = [finished];
    renderPalette();
    expect(on.selected()).toBe("Go to Overview");
  });

  // The dialog had no name that assistive technology could say.
  it("is named for assistive technology, in the language of the page", () => {
    const on = dialog();
    expect(on.box.getAttribute("aria-label")).toBe("Command palette");
    setLang("zh");
    renderPalette();
    expect(on.box.getAttribute("aria-label")).toBe("命令面板");
  });

  it("takes its keys wherever in the dialog the focus is", () => {
    const on = dialog();
    on.box.focus();
    on.press("ArrowDown");
    expect(on.selected()).toBe("Go to Projects");
    on.press("Escape");
    expect(paletteShown()).toBe(false);
  });
});
