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
import type { Task, VersionEntry } from "./api";
import { allBound, bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import type { DetailState } from "./sdk-data";
import { openChooser, openInstallByName } from "./sdk-dialogs";
import { downloadView } from "./sdk-download";
import { state } from "./state";
import { cancelTask } from "./tasks";

vi.mock("./sdk-dialogs", () => ({ openChooser: vi.fn(), openInstallByName: vi.fn() }));
vi.mock("./router", () => ({ goUp: vi.fn() }));
vi.mock("./tasks", async (original) => ({ ...(await original<typeof import("./tasks")>()), cancelTask: vi.fn(async () => {}), runTask: vi.fn(async () => true) }));

const entry = (Version: string, facets: Record<string, string[]>, Note = ""): VersionEntry => ({ Version, Note, HasNote: !!Note, Additions: [], facets });

function java(over: Partial<DetailState> = {}): DetailState {
  return {
    name: "java",
    tab: "versions",
    info: null,
    profileRead: true,
    aliases: [],
    profile: {
      search: {
        label: { en: "Distribution", zh: "发行版" },
        value: "",
        current: "",
        default: "tem",
        choices: [{ value: "tem", name: { en: "Temurin", zh: "Temurin" }, maker: { en: "Adoptium", zh: "Adoptium" } }],
      },
      facets: [
        { id: "support", label: { en: "Support", zh: "支持" }, values: ["LTS", "JavaFX"] },
        { id: "arch", label: { en: "Architecture", zh: "架构" }, values: ["x64", "arm64"] },
      ],
      variables: [],
    },
    versions: [
      entry("21.0.5", { support: ["LTS"], arch: ["x64"] }, "LTS"),
      entry("23.0.1", { arch: ["arm64"] }),
      entry("17.0.13", { support: ["LTS"], arch: ["x64"] }, "LTS"),
    ],
    versionsError: "",
    versionsLoading: false,
    search: "",
    kind: "all",
    facets: {},
    query: "",
    limit: 200,
    token: 0,
    ...over,
  } as unknown as DetailState;
}

const listed = (detail: DetailState) => ["21.0.5", "23.0.1", "17.0.13"].filter((version) => drawn(downloadView(detail)).includes(`<code>${version}</code>`));
const count = (detail: DetailState) => /id="vCount" role="status">([^<]*)</.exec(drawn(downloadView(detail)))?.[1];
const press = (detail: DetailState, mark: string, index = 0) => (allBound(downloadView(detail), mark, "@click=")[index] as () => void)();

beforeEach(() => {
  vi.mocked(openChooser).mockClear();
  vi.mocked(openInstallByName).mockClear();
  vi.mocked(cancelTask).mockClear();
  state.tasks = [];
  state.inventory = {
    vfox: { availability: "ready", version: "1.1.0" },
    installed: { value: [{ Name: "java", Versions: ["17.0.13"], HasCurrent: false, Current: "" }] },
    registry: { value: [] },
    config: { value: [] },
  };
});

afterEach(() => setLang("en"));

// The view lacked the controls that the specification describes: the kinds of version, the labels of the facets, a button that
// clears the chips, the install by name and the cancel of a row that installs.
describe("the kinds of version in the view of the versions to download", () => {
  it("are all, tagged and installed, of which all is on at first", () => {
    const shown = drawn(downloadView(java()));
    expect(shown).toContain('id="vKind" role="group"');
    expect(allBound(downloadView(java()), "data-kind=", "@click=")).toHaveLength(3);
    expect(shown).toMatch(/data-kind=all aria-pressed=true/);
    expect(shown).toMatch(/data-kind=tagged aria-pressed=false/);
    expect(shown).toMatch(/data-kind=installed aria-pressed=false/);
    expect(listed(java())).toEqual(["21.0.5", "23.0.1", "17.0.13"]);
  });

  it("narrow the list to the versions that have a note, or that are installed, and the count with it", () => {
    const detail = java();
    press(detail, "data-kind=", 1);
    expect(detail.kind).toBe("tagged");
    expect(listed(detail)).toEqual(["21.0.5", "17.0.13"]);
    expect(count(detail)).toBe("2 versions");
    press(detail, "data-kind=", 2);
    expect(detail.kind).toBe("installed");
    expect(listed(detail)).toEqual(["17.0.13"]);
    expect(count(detail)).toBe("1 version");
    press(detail, "data-kind=", 0);
    expect(count(detail)).toBe("3 versions");
  });

  it("narrow it with the chips, as each of them does", () => {
    const detail = java({ kind: "installed", facets: { arch: { arm64: true } } });
    expect(listed(detail)).toEqual([]);
    expect(drawn(downloadView(detail))).toContain("No version matches.");
    detail.facets = { arch: { x64: true } };
    expect(listed(detail)).toEqual(["17.0.13"]);
  });

  it("are said in the language of the page", () => {
    setLang("zh");
    const shown = drawn(downloadView(java()));
    for (const label of ["全部", "带标签", "已安装"]) expect(shown).toContain(label);
  });

  // A plugin that lists none at all was said to have none that matches, with a search that is empty.
  it("are none at all where the plugin lists none, which is no search that matches nothing", () => {
    const shown = drawn(downloadView(java({ versions: [] })));
    expect(shown).toContain("The plugin lists no versions.");
    expect(shown).not.toContain("No version matches.");
  });

  it("say which of the versions a project asks for and lacks", () => {
    state.projects = {
      projects: [{ path: "/work/api", name: "api", source: "added", loading: false, file: true, missing: 1, tools: [{ sdk: "java", required: "21.0.5", plugin: true }] }],
      suggestions: [],
    };
    expect(drawn(downloadView(java()))).toContain("api needs it");
    state.projects = null;
  });
});

describe("the filter chips of the view", () => {
  it("have a row for each facet that a listed version has, with its label in front", () => {
    const shown = drawn(downloadView(java()));
    expect(shown.indexOf("Support")).toBeLessThan(shown.indexOf(">LTS<"));
    expect(shown.indexOf("Architecture")).toBeLessThan(shown.indexOf(">x64<"));
    expect(shown).toContain("data-facet=support");
    expect(shown).toContain("data-facet=arch");
    // JavaFX is a value that no listed version has, and its chip is left out.
    expect(shown).not.toContain(">JavaFX<");
  });

  it("have their labels in the language of the page", () => {
    setLang("zh");
    const shown = drawn(downloadView(java()));
    expect(shown).toContain("支持");
    expect(shown).toContain("架构");
  });

  it("are no row, and no clear button, for a plugin whose profile has no facet", () => {
    const shown = drawn(downloadView(java({ profile: null })));
    expect(shown).not.toContain("data-facet");
    expect(shown).not.toContain('id="vClear"');
  });

  it("have a button that clears them, while one is on, and no other", () => {
    const detail = java();
    expect(drawn(downloadView(detail))).not.toContain('id="vClear"');
    press(detail, "data-v=", 0);
    expect(detail.facets).toEqual({ support: { LTS: true } });
    expect(drawn(downloadView(detail))).toContain('id="vClear"');
    expect(listed(detail)).toEqual(["21.0.5", "17.0.13"]);
    (bound(downloadView(detail), 'id="vClear"', "@click=") as () => void)();
    expect(detail.facets).toEqual({});
    expect(drawn(downloadView(detail))).not.toContain('id="vClear"');
    expect(listed(detail)).toHaveLength(3);
  });

  it("leave the kind and the search where they are when they are cleared", () => {
    const detail = java({ kind: "tagged", query: "21", facets: { support: { LTS: true } } });
    (bound(downloadView(detail), 'id="vClear"', "@click=") as () => void)();
    expect([detail.kind, detail.query]).toEqual(["tagged", "21"]);
  });

  it("say the clear button in the language of the page", () => {
    setLang("zh");
    expect(drawn(downloadView(java({ facets: { support: { LTS: true } } })))).toContain("清除筛选");
  });
});

describe("the first row of the view", () => {
  it("has the choice of what the search lists, with the label of the choice", () => {
    expect(drawn(downloadView(java()))).toContain("Distribution: Temurin");
    setLang("zh");
    expect(drawn(downloadView(java()))).toContain("发行版：Temurin");
    (bound(downloadView(java()), 'id="chooseBtn"', "@click=") as () => void)();
    expect(openChooser).toHaveBeenCalledTimes(1);
  });

  it("has the install by name, which opens its dialog for a version that the list does not show", () => {
    const detail = java();
    expect(drawn(downloadView(detail))).toContain("Install by name…");
    (bound(downloadView(detail), 'id="installByName"', "@click=") as () => void)();
    expect(openInstallByName).toHaveBeenCalledWith(detail);
  });

  // The row stays while the list loads or fails, so that another choice can be made, and a version that the list does not have
  // can be installed.
  it("stays while the list loads, and where it failed", () => {
    for (const over of [{ versions: null }, { versions: null, versionsError: "vfox did not answer" }] as Partial<DetailState>[]) {
      const shown = drawn(downloadView(java(over)));
      expect(shown).toContain('id="installByName"');
      expect(shown).toContain('id="chooseBtn"');
    }
  });

  it("has the install by name where the plugin has no choice to make", () => {
    expect(drawn(downloadView(java({ profile: null })))).toContain('id="installByName"');
    expect(drawn(downloadView(java({ profile: null })))).not.toContain('id="chooseBtn"');
  });
});

describe("the row of a version that installs", () => {
  const task = (over: Partial<Task>) => ({ id: 7, status: "running", operation: "install", sdk: "java", version: "21.0.5", progress: null, environment: "local", ...over }) as Task;

  it("shows how far the download is, with a button that cancels the task", () => {
    state.tasks = [task({ progress: 0.456 })];
    const shown = drawn(downloadView(java()));
    expect(shown).toContain("data-installing=21.0.5");
    expect(shown).toContain('role="progressbar"');
    expect(shown).toContain("aria-valuenow=46");
    expect(shown).toContain("Downloading 46%");
    expect(shown).toContain("data-cancel-install=21.0.5");
    (bound(downloadView(java()), "data-cancel-install=", "@click=") as () => void)();
    expect(cancelTask).toHaveBeenCalledWith(7);
  });

  it("says that it runs, where no progress is known, and that it waits, where it is queued", () => {
    state.tasks = [task({})];
    expect(drawn(downloadView(java()))).toContain("Running");
    state.tasks = [task({ status: "queued" })];
    expect(drawn(downloadView(java()))).toContain("Queued");
    expect(drawn(downloadView(java()))).toContain("data-cancel-install=21.0.5");
  });

  it("has a button to install and none to cancel for the other versions", () => {
    state.tasks = [task({})];
    const shown = drawn(downloadView(java()));
    expect(shown).toContain("data-install=23.0.1");
    expect(shown).not.toContain("data-install=21.0.5");
    expect(allBound(downloadView(java()), "data-cancel-install=", "@click=")).toHaveLength(1);
  });

  it("says the cancel button in the language of the page", () => {
    state.tasks = [task({})];
    setLang("zh");
    expect(drawn(downloadView(java()))).toContain("aria-label=取消");
  });

  // A use or an uninstall of the version drew the row as one that installs, with a button that cancelled that task.
  it("shows no progress for what does not install the version", () => {
    state.tasks = [task({ operation: "use", version: "17.0.13", status: "queued" })];
    const shown = drawn(downloadView(java()));
    expect(shown).not.toContain("data-installing");
    expect(shown).not.toContain("data-cancel-install");
    expect(shown).toContain("data-installed=17.0.13");
  });
});

describe("a version that is installed", () => {
  it("says so on a button that does nothing, and the buttons of the others are named for their versions", () => {
    const shown = drawn(downloadView(java()));
    expect(shown).toContain("data-installed=17.0.13 disabled");
    expect(shown).toContain("aria-label=Install: 21.0.5");
    expect(shown).toContain("aria-label=More ways to install this version: 23.0.1");
  });
});
