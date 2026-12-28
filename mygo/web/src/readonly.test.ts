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
import type { Project, Task } from "./api";
import { allBound, drawn } from "./fake-page";
import { openMenu, type MenuItem } from "./overlay";
import { projectsPage } from "./projects";
import { registryPage } from "./registry";
import type { DetailState } from "./sdk-data";
import { detailView } from "./sdk-detail";
import { downloadView } from "./sdk-download";
import { optionsTab } from "./sdk-options";
import { state } from "./state";
import { taskRow } from "./tasks";
import { toolchainPage } from "./toolchain";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const profile = { variables: [], legacyFiles: [], tips: [], docs: [], facets: [], search: null, shorthands: [], guide: { en: "", zh: "" } } as unknown as DetailState["profile"];

const nodejs = (): DetailState =>
  ({
    name: "nodejs",
    tab: "versions",
    info: null,
    profile,
    profileRead: true,
    aliases: [{ sdk: "nodejs", alias: "lts", target: "nodejs@24.11.1" }],
    aliasesRead: true,
    aliasesError: "",
    detection: { status: "done", found: [{ version: "20", path: "/usr/lib/node" }], error: "" },
    linking: false,
    tabChanged: false,
    versions: [{ Version: "26.13.0", Note: "", HasNote: false, Additions: [], facets: {} }],
    versionsError: "",
    versionsLoading: false,
    query: "",
    kind: "all",
    facets: {},
    limit: 200,
    search: "",
  }) as unknown as DetailState;

const shop: Project = {
  path: "/work/shop",
  name: "shop",
  source: "added",
  loading: false,
  file: true,
  missing: 1,
  tools: [
    { sdk: "nodejs", required: "22", plugin: true },
    { sdk: "java", required: "21", plugin: true, candidates: ["21.0.5"] },
  ],
};

beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  state.environment = "local";
  state.tasks = [];
  state.projects = { projects: [shop], suggestions: [] };
  state.inventory = {
    vfox: { availability: "outdated", version: "1.0.13" },
    installed: { value: [{ Name: "nodejs", Versions: ["24.11.1", "22.21.0"], HasCurrent: true, Current: "24.11.1" }] },
    registry: { value: [{ Name: "golang", Homepage: "", Official: true }] },
    config: { value: [] },
  };
});

afterEach(() => vi.unstubAllGlobals());

// A vfox older than 1.1.1 is only read: every change was refused only once it was pressed.
describe("a vfox that is only read", () => {
  const changes = /data-use=|data-use-more=|data-install=|data-install-tool=|data-use-tool=|data-tool-menu=|id="addTool"|id="installMissing"|id="updateAllBtn"|id="detailUpdate"|data-addname=|id="addPluginBtn"|data-link=|id="aliasAdd"|data-unalias=/;

  it("has no button that would change a version, a plugin or a project", () => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    expect(drawn(detailView(nodejs()))).not.toMatch(changes);
    expect(drawn(downloadView(nodejs()))).not.toMatch(changes);
    expect(drawn(optionsTab(nodejs()))).not.toMatch(changes);
    expect(drawn(toolchainPage())).not.toMatch(changes);
    state.route = { page: "registry" };
    expect(drawn(registryPage())).not.toMatch(changes);
    state.route = { page: "projects", project: "/work/shop" };
    expect(drawn(projectsPage())).not.toMatch(changes);
  });

  // The computer refuses to list the aliases of a vfox that is only read, and the page showed that refusal, with a retry.
  it("leaves out the aliases that the computer would not list, and shows those that it listed", () => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    const refused = { ...nodejs(), aliases: [], aliasesError: "vfox 1.0.13 is too old to make changes" } as DetailState;
    expect(drawn(optionsTab(refused))).not.toContain('id="aliasList"');
    expect(drawn(optionsTab(nodejs()))).toContain('id="aliasList"');
  });

  // The button of "Add version" stayed, as the half of a split button, and led to a list where nothing could be installed.
  it("offers to browse the versions in the place of adding one", () => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    const shown = drawn(detailView(nodejs()));
    expect(shown).toMatch(/id="addVersionButton"[^>]*>[^<]*<svg|id=addVersionButton/);
    expect(shown).toContain("Browse versions");
    expect(shown).not.toContain("Add version");
  });

  it("keeps what only reads, as the path of a version, in its menus", () => {
    vi.mocked(openMenu).mockReset();
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    (allBound(detailView(nodejs()), "data-more-version=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    expect((vi.mocked(openMenu).mock.lastCall![1] as MenuItem[]).map((item) => item.label)).toEqual(["Copy installation path", "Copy vfox exec command"]);
    // The menu of the plugin has its homepage and nothing that removes it; without one it is not there at all.
    const home = { ...nodejs(), info: { Homepage: "https://nodejs.org", Description: "", InstallPath: "" } };
    (allBound(detailView(home), 'id="detailMenu"', "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    expect((vi.mocked(openMenu).mock.lastCall![1] as MenuItem[]).map((item) => item.label)).toEqual(["Homepage"]);
    expect(drawn(detailView(nodejs()))).not.toContain('id="detailMenu"');
  });

  // The task of another environment whose vfox is only read offered a retry, which the computer refuses.
  it("does not retry a task of another environment that is only read, from one that is not", () => {
    state.inventory!.vfox.availability = "ready";
    state.environments = { discovering: false, environments: [{ id: "wsl:Ubuntu", kind: "wsl", name: "Ubuntu", running: true, vfox: { availability: "outdated", version: "1.0.9" } }] };
    const failed = { id: 1, operation: "install", sdk: "java", version: "21", status: "failed", errorMessage: "x", environment: "wsl:Ubuntu" } as Task;
    expect(drawn(taskRow(failed))).not.toContain("data-retry");
    state.environments = null;
  });

  it("does not retry a task of the environment", () => {
    const failed = { id: 1, operation: "install", sdk: "java", version: "21", status: "failed", errorMessage: "x", environment: "local" } as Task;
    expect(drawn(taskRow(failed))).not.toContain("data-retry");
  });
});
