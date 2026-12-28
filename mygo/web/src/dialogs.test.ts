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

import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError, confirmDlg, copyText, showError, snack, type Project, type Variable } from "./api";
import { allBound, bound, drawn } from "./fake-page";
import { openSheet, type Sheet } from "./overlay";
import { navigate } from "./router";
import { readVersions, type DetailState } from "./sdk-data";
import { copyDirectory, copyInstallPath, openAliasSet, openChooser, openCopy, openInstallByName, openLinkManual, openUseInProject, openVariable } from "./sdk-dialogs";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), confirmDlg: vi.fn(), copyText: vi.fn(async () => {}), showError: vi.fn(), snack: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadProjects: vi.fn(async () => {}), loadTasks: vi.fn(async () => {}) }));
vi.mock("./router", () => ({ navigate: vi.fn() }));
vi.mock("./sdk-data", async (original) => ({ ...(await original<typeof import("./sdk-data")>()), readVersions: vi.fn(async () => {}) }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

// The dialogs that send what a person typed closed first, so that a refusal took the typed path with it and said why in a
// message of four seconds: they stay now until the computer has accepted, and say why under the first field.
const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
const close = vi.fn();
const view = () => sheet().body(close);
const submit = () => (bound(view(), "<form", "@submit=") as (event: unknown) => unknown)({ preventDefault: () => {} });
const typeInto = (id: string, value: string) => (bound(view(), `id="${id}"`, "@input=") as (event: unknown) => void)({ target: { value } });
const typed = (id: string) => (bound(view(), `id="${id}"`, ".value=") as { values: string[] }).values[0];
const enabled = (id: string) => !(bound(view(), `id="${id}"`, "?disabled=") as boolean);

/** The request to /api/tasks that the dialog made last. */
const asked = () => {
  const call = vi.mocked(api).mock.calls.filter(([path]) => path === "/api/tasks").slice(-1)[0];
  return call && JSON.parse(String(call[1]!.body));
};

const refusing = (message: string, code?: string) => vi.mocked(api).mockRejectedValue(new ApiError(message, 400, code));

const nodejs = { name: "nodejs", profile: null } as unknown as DetailState;

beforeEach(() => {
  vi.mocked(api).mockReset().mockResolvedValue({ id: 1 });
  vi.mocked(openSheet).mockReset();
  vi.mocked(navigate).mockReset();
  vi.mocked(showError).mockReset();
  vi.mocked(confirmDlg).mockReset();
  vi.mocked(copyText).mockClear();
  vi.mocked(readVersions).mockClear();
  close.mockReset();
  state.detail = null;
});

describe("the install by name", () => {
  const open = () => {
    openInstallByName(nodejs);
    typeInto("nameIn", "lts");
  };

  it("stays where the computer refuses the name, with the reason under the field and the name still in it", async () => {
    refusing("nodejs already has a version lts installed.", "linkNameInstalled");
    open();
    await submit();
    expect(close).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    const shown = drawn(view());
    expect(shown).toContain("nodejs already has a version lts installed.");
    expect(shown).toContain('id="nameHelp" role=alert');
    expect(typed("nameIn")).toBe("lts");
    expect(enabled("nameOk")).toBe(true);
  });

  it("waits for the computer, and closes and shows the tasks once it has accepted", async () => {
    let accept!: (answer: unknown) => void;
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => (accept = resolve)));
    open();
    const sent = submit();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", expect.anything()));
    // The task is asked for, and the dialog is still there, its button waiting.
    expect(close).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    expect(enabled("nameOk")).toBe(false);
    accept({ id: 1 });
    await sent;
    expect(asked()).toEqual({ operation: "install", sdk: "nodejs", version: "lts", use: false });
    expect(close).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledWith({ page: "tasks" });
  });

  it("forgets the reason once the name is edited", async () => {
    refusing("refused");
    open();
    await submit();
    expect(drawn(view())).toContain("refused");
    typeInto("nameIn", "lts2");
    expect(drawn(view())).not.toContain("refused");
  });

  it("asks nothing of the computer for a name that is none", async () => {
    openInstallByName(nodejs);
    typeInto("nameIn", "a b");
    await submit();
    expect(api).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("A version name has no spaces");
  });
});

describe("the link of a folder", () => {
  const open = (start = {}) => {
    openLinkManual("go", start);
    typeInto("linkVer", "1.22.0");
    typeInto("linkPath", "/usr/local/go");
  };

  // The line under the folder turned red without saying so, which a screen reader did not read out.
  it("says that the folder is missing as an alert", async () => {
    openLinkManual("go");
    typeInto("linkVer", "1.22.0");
    expect(drawn(view())).not.toContain('id="linkPathHelp" role=alert');
    await submit();
    expect(api).not.toHaveBeenCalled();
    expect(drawn(view())).toContain('id="linkPathHelp" role=alert');
  });

  // The audit: a path linked under the name of an installed version closed the dialog, lost the path, and said why for four seconds.
  it("stays where the computer refuses the name, with the reason and what was typed", async () => {
    refusing("go already has a version 1.22.0 installed.", "linkNameInstalled");
    open();
    await submit();
    expect(close).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("go already has a version 1.22.0 installed.");
    expect([typed("linkVer"), typed("linkPath")]).toEqual(["1.22.0", "/usr/local/go"]);
    expect(showError).not.toHaveBeenCalled();
  });

  it("closes and shows the tasks once the computer has taken the link", async () => {
    open();
    await submit();
    expect(asked()).toEqual({ operation: "link", sdk: "go", version: "1.22.0", path: "/usr/local/go", force: false });
    expect(close).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledWith({ page: "tasks" });
  });

  it("stays on the page where it was opened to stay", async () => {
    open({ stay: true });
    await submit();
    expect(close).toHaveBeenCalledTimes(1);
    expect(navigate).not.toHaveBeenCalled();
  });

  it("says the reason that it was opened with, and has it go once the name is edited", () => {
    openLinkManual("go", { version: "1.22.0", path: "/usr/local/go", problem: "go already has a version 1.22.0 installed." });
    expect(drawn(view())).toContain("go already has a version 1.22.0 installed.");
    typeInto("linkVer", "1.22.0-system");
    expect(drawn(view())).not.toContain("installed.");
  });
});

describe("the alias", () => {
  it("stays where the computer refuses it, with what was typed", async () => {
    refusing("lts is none that an alias can be called.", "invalidAlias");
    openAliasSet({ ...nodejs, aliases: [] } as unknown as DetailState, "24.11.1");
    typeInto("aliasIn", "lts");
    await submit();
    expect(close).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("lts is none that an alias can be called.");
    expect([typed("aliasIn"), typed("aliasVer")]).toEqual(["lts", "24.11.1"]);
  });

  it("closes once the computer has taken it", async () => {
    openAliasSet({ ...nodejs, aliases: [] } as unknown as DetailState, "24.11.1");
    typeInto("aliasIn", "lts");
    await submit();
    expect(asked()).toEqual({ operation: "aliasSet", sdk: "nodejs", alias: "lts", version: "24.11.1" });
    expect(close).toHaveBeenCalledTimes(1);
  });
});

describe("the choice of what a search lists", () => {
  const java = {
    name: "java",
    search: "",
    profile: {
      search: {
        label: { en: "Distribution", zh: "发行版" },
        value: "",
        current: "",
        default: "",
        choices: [
          { value: "tem", name: { en: "Temurin", zh: "Temurin" }, maker: { en: "Adoptium", zh: "Adoptium" } },
          { value: "zulu", name: { en: "Zulu", zh: "Zulu" }, maker: { en: "Azul", zh: "Azul" } },
        ],
      },
    },
  } as unknown as DetailState;
  const choose = () => (bound(view(), "data-v=", "@click=") as () => Promise<void>)();

  beforeEach(() => {
    state.detail = java;
  });

  it("stays where the computer refuses it, and says why", async () => {
    refusing("java does not list tem.", "unknownSearch");
    openChooser(java);
    await choose();
    expect(close).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("java does not list tem.");
    expect(readVersions).not.toHaveBeenCalled();
  });

  it("closes and lists the choice once the computer has taken it", async () => {
    vi.mocked(api).mockResolvedValue({ value: "tem" });
    openChooser(java);
    await choose();
    expect(close).toHaveBeenCalledTimes(1);
    expect(java.search).toBe("tem");
    expect(readVersions).toHaveBeenCalledWith(java);
  });

  // The computer makes the choice and then cannot write the settings that say so, which it answers with a failure: the dialog stayed, and the
  // versions were not those of the choice.
  it("closes and lists the choice where the computer made it and could not save the settings, which is said", async () => {
    refusing("The settings could not be saved.", "settingsNotSaved");
    java.search = "";
    openChooser(java);
    await choose();
    expect(close).toHaveBeenCalledTimes(1);
    expect(showError).toHaveBeenCalledWith("The settings could not be saved.");
    expect(java.search).toBe("tem");
    expect(readVersions).toHaveBeenCalledWith(java);
  });
});

describe("the variable of a plugin", () => {
  const mirror: Variable = {
    key: "VFOX_NODEJS_MIRROR",
    label: { en: "Mirror", zh: "镜像" },
    help: { en: "Where it downloads from.", zh: "下载地址。" },
    value: "",
    kind: "url",
    presets: [],
    unvetted: ["https://mirror.example/"],
  };
  const answer = (value: string) => vi.mocked(api).mockResolvedValue({ value });

  it("stays where the computer refuses the value, with the reason", async () => {
    refusing("VFOX_NODEJS_MIRROR must be an address that starts with http:// or https://", "variableNotAddress");
    openVariable(nodejs, mirror);
    typeInto("varIn", "https://ok.example/");
    await submit();
    expect(close).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("must be an address");
    expect(typed("varIn")).toBe("https://ok.example/");
  });

  // The computer sets it and then cannot write the settings that say so, which it answers with a failure.
  it("closes, with the value, where the computer set it and could not save the settings, which is said", async () => {
    refusing("The settings could not be saved.", "settingsNotSaved");
    vi.mocked(snack).mockClear();
    const variable = { ...mirror };
    openVariable(nodejs, variable);
    typeInto("varIn", "https://ok.example/");
    await submit();
    expect(close).toHaveBeenCalledTimes(1);
    expect(showError).toHaveBeenCalledWith("The settings could not be saved.");
    expect(variable.value).toBe("https://ok.example/");
    expect(snack).not.toHaveBeenCalled();
  });

  it("closes once the computer has accepted the value", async () => {
    answer("https://ok.example/");
    openVariable(nodejs, mirror);
    typeInto("varIn", "https://ok.example/");
    await submit();
    expect(close).toHaveBeenCalledTimes(1);
    expect(mirror.value).toBe("https://ok.example/");
  });

  // A value that the application did not ship is asked about, and the question took the place of the sheet, whose typed value and
  // whose reason for a refusal went with it.
  it("is asked about over the sheet, which stays whatever is answered", async () => {
    vi.mocked(confirmDlg).mockResolvedValueOnce(false);
    openVariable(nodejs, mirror);
    typeInto("varIn", "https://mirror.example/");
    await submit();
    expect(confirmDlg).toHaveBeenCalledTimes(1);
    expect(close).not.toHaveBeenCalled();
    expect(api).not.toHaveBeenCalled();
    expect(typed("varIn")).toBe("https://mirror.example/");
  });

  it("is set once that is confirmed and the computer accepts it, and the sheet closes then", async () => {
    vi.mocked(confirmDlg).mockResolvedValueOnce(true);
    answer("https://mirror.example/");
    openVariable(nodejs, mirror);
    typeInto("varIn", "https://mirror.example/");
    await submit();
    expect(close).toHaveBeenCalledTimes(1);
    expect(mirror.value).toBe("https://mirror.example/");
  });

  it("stays, with the reason, where the computer refuses a value that was confirmed", async () => {
    vi.mocked(confirmDlg).mockResolvedValueOnce(true);
    refusing("the computer refuses it");
    openVariable(nodejs, mirror);
    typeInto("varIn", "https://mirror.example/");
    await submit();
    expect(close).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("the computer refuses it");
    expect(typed("varIn")).toBe("https://mirror.example/");
  });
});

describe("the use of a version in a project", () => {
  const project = (name: string): Project => ({ path: "/work/" + name, name, source: "added", loading: false, file: true, tools: [], missing: 0 });
  const pick = (index: number) => (allBound(view(), "data-project=", "@click=")[index] as () => void)();
  const submit = () => (bound(view(), "<form", "@submit=") as (event: unknown) => unknown)({ preventDefault: () => {} });

  beforeEach(() => {
    state.projects = { projects: [project("shop"), project("web")], suggestions: [] };
  });

  it("lists the projects, with none chosen where there are several, and asks nothing before one is", async () => {
    openUseInProject("nodejs", "24.11.1");
    expect(sheet().title()).toBe("Use nodejs 24.11.1 in a project");
    const shown = drawn(view());
    expect(shown).toContain("shop");
    expect(shown).toContain("/work/web");
    expect(enabled("useProjectOk")).toBe(false);
    await submit();
    expect(api).not.toHaveBeenCalled();
  });

  it("uses the version in the project that is picked, and closes once the computer has accepted it", async () => {
    openUseInProject("nodejs", "24.11.1");
    pick(1);
    expect(enabled("useProjectOk")).toBe(true);
    await submit();
    expect(asked()).toEqual({ operation: "use", sdk: "nodejs", version: "24.11.1", scope: "project", path: "/work/web" });
    expect(close).toHaveBeenCalledTimes(1);
  });

  // The list was of paths only: what each project uses of the plugin now, and which one the person came from, were not said.
  it("says what each project uses of the plugin, and picks the one whose tools the person came from", () => {
    state.projects = {
      projects: [
        { ...project("shop"), tools: [{ sdk: "nodejs", required: "22", current: "22.21.0", plugin: true }] },
        { ...project("web"), tools: [{ sdk: "java", required: "21", current: "21", plugin: true }] },
      ],
      suggestions: [],
    };
    state.shownProject = "/work/shop";
    openUseInProject("nodejs", "24.11.1");
    expect(drawn(view())).toContain("Uses 22.21.0");
    expect(enabled("useProjectOk")).toBe(true);
    state.shownProject = "/work/web";
    openUseInProject("nodejs", "24.11.1");
    expect(enabled("useProjectOk")).toBe(false);
    state.shownProject = null;
  });

  it("has the only project that there is picked", () => {
    state.projects = { projects: [project("shop")], suggestions: [] };
    openUseInProject("nodejs", "24.11.1");
    expect(enabled("useProjectOk")).toBe(true);
  });

  it("stays where the computer refuses, with the reason and the pick", async () => {
    refusing("From another device, only the global scope and the listed projects can be changed.", "scopeNotOffered");
    openUseInProject("nodejs", "24.11.1");
    pick(0);
    await submit();
    expect(close).not.toHaveBeenCalled();
    expect(drawn(view())).toContain('id=useProjectProblem role="alert">From another device');
    expect(enabled("useProjectOk")).toBe(true);
  });

  it("says that there is no project to use it in where none is listed, and uses nothing", async () => {
    state.projects = { projects: [], suggestions: [] };
    openUseInProject("nodejs", "24.11.1");
    expect(drawn(view())).toContain("There are no projects yet.");
    expect(enabled("useProjectOk")).toBe(false);
    await submit();
    expect(api).not.toHaveBeenCalled();
  });

  it("waits while the projects are read", () => {
    state.projects = null;
    openUseInProject("nodejs", "24.11.1");
    expect(drawn(view())).toContain('role="progressbar"');
  });
});

describe("the copy of the directory of a version", () => {
  it("puts what the computer says on the clipboard", async () => {
    vi.mocked(api).mockResolvedValue({ path: "/home/u/.version-fox/cache/nodejs/v-24.11.1/nodejs-24.11.1" });
    await copyInstallPath("nodejs", "24.11.1");
    expect(api).toHaveBeenCalledWith("/api/sdks/nodejs/path?version=24.11.1");
    expect(copyText).toHaveBeenCalledWith("/home/u/.version-fox/cache/nodejs/v-24.11.1/nodejs-24.11.1");
  });

  // Safari lets a page write the clipboard only during a press: after the answer of the computer, it refused.
  it("gives the clipboard the promise of the text during the press, where it takes one", async () => {
    const written: string[] = [];
    vi.stubGlobal(
      "ClipboardItem",
      class {
        constructor(readonly items: Record<string, Promise<Blob>>) {}
      },
    );
    const write = vi.fn(async ([item]: { items: Record<string, Promise<Blob>> }[]) => {
      written.push(await (await item.items["text/plain"]).text());
    });
    vi.stubGlobal("navigator", { clipboard: { write } });
    let answer!: (value: unknown) => void;
    vi.mocked(api).mockReturnValue(new Promise((resolve) => (answer = resolve)));
    const done = copyInstallPath("nodejs", "24.11.1");
    expect(write).toHaveBeenCalled();
    answer({ path: "/sdks/nodejs" });
    await done;
    expect(written).toEqual(["/sdks/nodejs"]);
    expect(copyText).not.toHaveBeenCalled();
    expect(snack).toHaveBeenCalledWith("Copied.");
    vi.unstubAllGlobals();
  });

  it("asks for names that are not plain as they are, and says why where the computer has no directory", async () => {
    refusing("No version 26.0.0 of nodejs is installed.", "noSuchVersion");
    await copyInstallPath("nodejs", "a b/26.0.0+x");
    expect(api).toHaveBeenCalledWith("/api/sdks/nodejs/path?version=a%20b%2F26.0.0%2Bx");
    expect(copyText).not.toHaveBeenCalled();
    expect(showError).toHaveBeenCalledWith("No version 26.0.0 of nodejs is installed.");
  });
});

// vfox 1.1.1 installs a second copy of a version under a name of its own (`vfox install --as`).
describe("a second copy of a version", () => {
  const detail = { name: "nodejs", profile: null, aliases: [{ sdk: "nodejs", alias: "lts", target: "nodejs@22.12.0" }] } as unknown as DetailState;

  beforeEach(() => {
    state.inventory = {
      vfox: { availability: "ready", version: "1.1.1" },
      installed: {
        value: [{ Name: "nodejs", Versions: ["22.12.0", "22.12.0-copy", "22-db"], HasCurrent: false, Current: "", Marks: { "22-db": { CopyOf: "22.12.0" } } }],
      },
      registry: { value: [] },
      config: { value: [] },
      features: ["installCopy", "restoreClearedTasks"],
    };
  });

  it("suggests a name that no installed version has, and installs under it", async () => {
    openCopy(detail, "22.12.0");
    expect(sheet().title()).toBe("Install a copy of nodejs 22.12.0");
    expect(typed("copyName")).toBe("22.12.0-copy-2");
    await submit();
    expect(asked()).toEqual({ operation: "install", sdk: "nodejs", version: "22.12.0", as: "22.12.0-copy-2", use: false });
    expect(close).toHaveBeenCalled();
  });

  it("copies what a copy holds, and sets the copy as the global version where that is chosen", async () => {
    openCopy(detail, "22-db");
    expect(sheet().title()).toBe("Install a copy of nodejs 22.12.0");
    (bound(view(), 'role="switch"', "@click=") as () => void)();
    typeInto("copyName", "22-test");
    await submit();
    expect(asked()).toEqual({ operation: "install", sdk: "nodejs", version: "22.12.0", as: "22-test", use: true });
  });

  it("says as it is typed why vfox would not take a name, and asks nothing for it", async () => {
    openCopy(detail, "22.12.0");
    const said = (name: string) => {
      typeInto("copyName", name);
      return drawn(view());
    };
    expect(said("22")).toContain("22 is only a version number: add letters, such as 22-copy.");
    expect(said("22.12.0-copy")).toContain("A version of nodejs called 22.12.0-copy is installed already.");
    expect(said("lts")).toContain("An alias of nodejs is called lts already");
    expect(said("my copy")).toContain("my copy cannot be the name of a version.");
    await submit();
    expect(api).not.toHaveBeenCalled();
    typeInto("copyName", "");
    await submit();
    expect(drawn(view())).toContain("Type a name for the copy.");
    expect(api).not.toHaveBeenCalled();
  });

  // An older vfox+ ignores the name of a copy, and installs the version under its own.
  it("is not offered by the install by name where the computer cannot make one", async () => {
    delete state.inventory!.features;
    openInstallByName(detail);
    typeInto("nameIn", "22.12.0");
    expect(drawn(view())).not.toContain('id="nameAsToggle"');
    await submit();
    expect(asked()).toEqual({ operation: "install", sdk: "nodejs", version: "22.12.0", use: false });
  });

  // The page learns anew what the computer can do when the events come back, as after the gateway was paired with another one.
  it("sends no name of a copy where the computer stops making them while the dialog is open", async () => {
    openInstallByName(detail);
    typeInto("nameIn", "22.12.0");
    (bound(view(), 'id="nameAsToggle"', "@click=") as () => void)();
    typeInto("copyName", "22-api");
    delete state.inventory!.features;
    expect(drawn(view())).not.toContain('id="copyName"');
    await submit();
    expect(asked()).toEqual({ operation: "install", sdk: "nodejs", version: "22.12.0", use: false });
  });

  it("can be asked for in the install by name, whose field of the copy is folded away", async () => {
    openInstallByName(detail);
    typeInto("nameIn", "22.12.0");
    expect(drawn(view())).not.toContain('id="copyName"');
    (bound(view(), 'id="nameAsToggle"', "@click=") as () => void)();
    typeInto("copyName", "22");
    expect(drawn(view())).toContain("22 is only a version number");
    await submit();
    expect(api).not.toHaveBeenCalled();
    typeInto("copyName", "22-api");
    await submit();
    expect(asked()).toEqual({ operation: "install", sdk: "nodejs", version: "22.12.0", as: "22-api", use: false });
  });
});

// The field of the copy was open and empty, and the version was installed under its own name, as if it were not.
describe("the install by name with the field of a copy open", () => {
  it("asks for the name of the copy, and installs nothing without it", async () => {
    state.inventory = { vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] }, features: ["installCopy"] };
    openInstallByName({ name: "nodejs", profile: null, aliases: [] } as unknown as DetailState);
    typeInto("nameIn", "22.12.0");
    (bound(view(), 'id="nameAsToggle"', "@click=") as () => void)();
    await submit();
    expect(api).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("Type a name for the copy.");
  });
});

// vfox 1.1.1 says where a plugin keeps the headers and the libraries of a version, for build tools.
describe("the include and lib folders of a version", () => {
  beforeEach(() => vi.mocked(snack).mockReset());

  it("are put on the clipboard, and said where the plugin reports none", async () => {
    vi.mocked(api).mockResolvedValue({ include: "/sdks/java/21/include", lib: "" });
    await copyDirectory("java", "21", "include");
    expect(api).toHaveBeenCalledWith("/api/sdks/java/directories?version=21");
    expect(copyText).toHaveBeenCalledWith("/sdks/java/21/include");
    vi.mocked(copyText).mockClear();
    await copyDirectory("java", "21", "lib");
    expect(copyText).not.toHaveBeenCalled();
    expect(snack).toHaveBeenCalledWith("The plugin reports no such folder for this version.");
  });
});

// An empty directory was answered with "Type a version name.".
describe("linking a directory", () => {
  it("asks for the directory where there is none, and links nothing", async () => {
    openLinkManual("nodejs", { version: "system" });
    await submit();
    expect(api).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("Type the directory of the SDK.");
    expect(drawn(view())).not.toContain("Type a version name.");
  });
});
