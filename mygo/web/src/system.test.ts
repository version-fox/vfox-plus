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
import { api, ApiError, confirmDlg, showError, snack, type OutsideInstall, type RunRequest, type SystemSDKs } from "./api";
import { bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { navigate } from "./router";
import { openLinkManual } from "./sdk-dialogs";
import { emptyRead, state } from "./state";
import { addAndLink, installWithVfox, linkInstall, linkSeveral, systemPage } from "./system";

vi.mock("./api", async (original) => ({
  ...(await original<typeof import("./api")>()),
  api: vi.fn(),
  confirmDlg: vi.fn(),
  showError: vi.fn(),
  snack: vi.fn(),
}));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadTasks: vi.fn(async () => {}) }));
vi.mock("./router", () => ({ navigate: vi.fn(), goUp: vi.fn() }));
vi.mock("./sdk-dialogs", () => ({ openLinkManual: vi.fn() }));

const nvm: OutsideInstall = { version: "18.20.4", name: "18.20.4", path: "/home/u/.nvm/versions/node/v18.20.4", sources: [{ id: "nvm", name: "nvm" }] };
const found: OutsideInstall = { version: "21.0.4", name: "21.0.4-ms", path: "/opt/jdk-21", sources: [{ id: "vfox" }] };
const go: OutsideInstall = { version: "1.23.4", name: "1.23.4", path: "/usr/local/go", sources: [{ id: "golang-org", name: "go.dev" }] };
const gone: OutsideInstall = { version: "1.22.10", name: "1.22.10", path: "/home/u/sdk/go1.22.10", sources: [{ id: "go-dl", name: "golang.org/dl" }] };

/** The bodies of the tasks that the page asked for. */
const asked = () => vi.mocked(api).mock.calls.filter(([path]) => path === "/api/tasks").map(([, init]) => JSON.parse(String(init!.body)) as RunRequest);

/** Has the application refuse the tasks that `of` picks, with a 400 and its reason. */
function refuse(of: (task: RunRequest) => boolean, reason: string, status = 400): void {
  vi.mocked(api).mockImplementation(async (_path, init) => {
    const task = JSON.parse(String(init?.body ?? "{}")) as RunRequest;
    if (of(task)) throw new ApiError(reason, status);
    return {};
  });
}

/** What the snack bars said, and whether each stays. */
const said = () => vi.mocked(snack).mock.calls.map(([message, , , stays]) => [message, !!stays]);

beforeEach(() => {
  vi.mocked(api).mockReset().mockResolvedValue({});
  vi.mocked(confirmDlg).mockReset().mockResolvedValue(true);
  vi.mocked(snack).mockReset();
  vi.mocked(showError).mockReset();
  vi.mocked(openLinkManual).mockReset();
  vi.mocked(navigate).mockReset();
  state.environment = "local";
  state.tasks = [];
  state.detail = null;
  setLang("en");
});

describe("linking an install of an added plugin", () => {
  it("asks for the version that the computer proposes", async () => {
    const linked = vi.fn();
    await linkInstall("nodejs", nvm, linked);
    expect(asked()).toEqual([{ operation: "link", sdk: "nodejs", version: "18.20.4", path: nvm.path }]);
    expect(linked).toHaveBeenCalledOnce();
    expect(said()).toEqual([["1 link queued", false]]);
  });
  it("asks for another name, with the reason, where the computer refuses that one", async () => {
    refuse(() => true, "java@21.0.4-ms is installed already: uninstall it first, or choose another name.");
    await linkInstall("java", found);
    expect(openLinkManual).toHaveBeenCalledWith("java", {
      version: "21.0.4-ms-system",
      path: "/opt/jdk-21",
      problem: "java@21.0.4-ms is installed already: uninstall it first, or choose another name.",
      stay: true,
    });
    expect(snack).not.toHaveBeenCalled();
  });
  it("says what else went wrong", async () => {
    refuse(() => true, "vfox timed out", 502);
    await linkInstall("nodejs", nvm);
    expect(showError).toHaveBeenCalledWith("vfox timed out");
    expect(openLinkManual).not.toHaveBeenCalled();
  });
  it("is asked for once while it is on its way", async () => {
    await Promise.all([linkInstall("nodejs", nvm), linkInstall("nodejs", nvm)]);
    expect(asked()).toHaveLength(1);
  });
});

describe("adding a plugin and linking installs", () => {
  it("is one task, whose plugin then links them, which the page says", async () => {
    await addAndLink("golang", [go, gone]);
    expect(asked()).toEqual([
      {
        operation: "addAndLink",
        source: "golang",
        links: [
          { version: "1.23.4", path: "/usr/local/go" },
          { version: "1.22.10", path: "/home/u/sdk/go1.22.10" },
        ],
      },
    ]);
    expect(said()).toEqual([["Adding golang, then linking it", false]]);
  });
  it("says why the computer refuses it", async () => {
    refuse(() => true, "Only plugins of the registry can be added from the browser with their SDKs.");
    await addAndLink("golang", [go]);
    expect(showError).toHaveBeenCalledWith("Only plugins of the registry can be added from the browser with their SDKs.");
    expect(snack).not.toHaveBeenCalled();
  });
  it("is asked for once while it is on its way, or while a task adds the plugin", async () => {
    await Promise.all([addAndLink("golang", [go]), addAndLink("golang", [gone])]);
    expect(asked()).toHaveLength(1);
    state.tasks = [{ id: 1, operation: "addPlugin", sdk: "golang", status: "running", environment: "local" } as (typeof state.tasks)[number]];
    await addAndLink("golang", [gone]);
    expect(asked()).toHaveLength(1);
  });
});

describe("linking the installs that are selected", () => {
  const offers = [
    { sdk: { plugin: "golang", added: false }, install: go },
    { sdk: { plugin: "golang", added: false }, install: gone },
    { sdk: { plugin: "java", added: true }, install: found },
    { sdk: { plugin: "nodejs", added: true }, install: nvm },
  ];

  it("asks first, with each install and the plugins that are added for them", async () => {
    vi.mocked(confirmDlg).mockResolvedValue(false);
    await linkSeveral(offers);
    expect(confirmDlg).toHaveBeenCalledWith(
      "Link 4 SDKs?",
      "vfox links each as a version of its plugin; their files stay where they are.\n\n" +
        "vfox+ adds these plugins first: golang.\n\n" +
        "golang@1.23.4 ← /usr/local/go\ngolang@1.22.10 ← /home/u/sdk/go1.22.10\njava@21.0.4-ms ← /opt/jdk-21\nnodejs@18.20.4 ← " +
        nvm.path,
      "Link",
      false,
    );
    expect(api).not.toHaveBeenCalled();
  });
  it("names the plugins that it adds as the language lists them", async () => {
    setLang("zh");
    vi.mocked(confirmDlg).mockResolvedValue(false);
    await linkSeveral([offers[0], { sdk: { plugin: "maven", added: false }, install: nvm }]);
    expect(vi.mocked(confirmDlg).mock.calls[0][1]).toContain("vfox+ 会先添加这些插件：golang、maven。");
  });
  it("links those of the added plugins one at a time, then adds each other plugin with its installs", async () => {
    await linkSeveral(offers);
    expect(asked()).toEqual([
      { operation: "link", sdk: "java", version: "21.0.4-ms", path: "/opt/jdk-21" },
      { operation: "link", sdk: "nodejs", version: "18.20.4", path: nvm.path },
      {
        operation: "addAndLink",
        source: "golang",
        links: [
          { version: "1.23.4", path: "/usr/local/go" },
          { version: "1.22.10", path: "/home/u/sdk/go1.22.10" },
        ],
      },
    ]);
    expect(said()).toEqual([["2 links queued · Adding golang, then linking it", false]]);
  });
  it("says what the computer refuses, and goes on with the rest", async () => {
    refuse((task) => task.sdk === "java" || task.source === "golang", "taken");
    await linkSeveral(offers);
    expect(asked()).toHaveLength(3);
    expect(said()).toEqual([["1 link queued · java@21.0.4-ms: taken · golang: taken", true]]);
  });
  it("counts no links where every plugin is added first", async () => {
    await linkSeveral(offers.slice(0, 2));
    expect(said()).toEqual([["Adding golang, then linking it", false]]);
  });
  it("asks nothing of another environment than the one that the question was about", async () => {
    vi.mocked(confirmDlg).mockImplementation(async () => {
      state.environment = "wsl:Ubuntu";
      return true;
    });
    await linkSeveral(offers);
    expect(api).not.toHaveBeenCalled();
  });
});

// The SDKs that the plugins of a computer with an older vfox+ find were selected by their plugin, version and folder alone:
// another environment that has the same SDK in the same folder showed it selected, and its toolbar linked it there.
describe("the SDKs that the plugins find, selected", () => {
  const system: SystemSDKs = {
    vfox: { version: "1.1.0", availability: "ready" },
    scanning: false,
    plugins: [{ plugin: "java", state: "done", found: [{ version: "21", path: "/opt/jdk" }], skipped: [] }],
    suggestions: [],
  };
  it("are selected in the environment where the person selected them", () => {
    state.system = { ...emptyRead<SystemSDKs>(), value: system };
    try {
      (bound(systemPage(), "data-found=", "@click=") as () => void)();
      expect(drawn(systemPage())).toContain("class=item linkrow found selected");
      state.environment = "wsl:Ubuntu";
      expect(drawn(systemPage())).not.toContain("class=item linkrow found selected");
      state.environment = "local";
      expect(drawn(systemPage())).toContain("class=item linkrow found selected");
    } finally {
      state.system = emptyRead();
    }
  });
});

// A column of buttons that all read "Link" told assistive technology nothing of which SDK each was for.
describe("the buttons of the rows of the SDKs of the system", () => {
  it("are named for what they act on", () => {
    state.system = {
      ...emptyRead<SystemSDKs>(),
      value: { vfox: { version: "1.1.1", availability: "ready" }, scanning: false, plugins: [], suggestions: [], outside: [{ plugin: "nodejs", added: true, installs: [nvm], commands: [] }] },
    };
    try {
      expect(drawn(systemPage())).toMatch(/aria-label=Link: nodejs /);
    } finally {
      state.system = emptyRead();
    }
  });
});

// What a row says under its title, the path, what installed it and the note of the plugin, is body medium, 14 in a line of 20, as
// the desktop draws the supporting text of an item (docs/en/dev/design-system.md#typography). It was 12, the size of a label: the
// census of the page in a browser counted 15 small lines of four words or more there, where 3 may be.
describe("the rows of the page", () => {
  /** The class of what each row of the page says under its title. */
  const linesUnderTitles = () => [...drawn(systemPage()).matchAll(/<span class="grow"><b>[^<]*<\/b><span class="([^"]*)"/g)].map((found) => found[1]);
  const system: SystemSDKs = {
    vfox: { version: "1.1.0", availability: "ready" },
    scanning: false,
    plugins: [
      {
        plugin: "java",
        state: "done",
        found: [{ version: "21", path: "/opt/jdk-21", note: "Microsoft JDK (LTS)" }],
        skipped: [{ version: "17", reason: "installed", existing: "17", path: "/opt/jdk-17", message: "" }],
      },
      { plugin: "golang", state: "failed", found: [], skipped: [], error: "exit status 1" },
      { plugin: "dotnet", state: "unsupported", found: [], skipped: [] },
    ],
    suggestions: [{ plugin: "deno", commands: [{ name: "deno", path: "/home/u/.deno/bin/deno" }] }],
  };
  it("say what is under their titles in body medium, on a computer with an older vfox+", () => {
    state.system = { ...emptyRead<SystemSDKs>(), value: system };
    try {
      const lines = linesUnderTitles();
      expect(lines).toHaveLength(5);
      expect(lines.filter((line) => !line.split(" ").includes("t-body"))).toEqual([]);
    } finally {
      state.system = emptyRead();
    }
  });
  it("say what is under their titles in body medium, by SDK", () => {
    state.system = { ...emptyRead<SystemSDKs>(), value: { ...system, outside: [{ plugin: "nodejs", added: true, installs: [nvm], commands: [] }] } };
    try {
      const lines = linesUnderTitles();
      expect(lines.length).toBeGreaterThan(0);
      expect(lines.filter((line) => !line.split(" ").includes("t-body"))).toEqual([]);
    } finally {
      state.system = emptyRead();
    }
  });
});

describe("installing a version with vfox", () => {
  it("opens the versions of the plugin to download, searching for it", () => {
    installWithVfox("nodejs", "18.19.1");
    expect(navigate).toHaveBeenCalledWith({ page: "toolchain", sdk: "nodejs", download: true });
    expect([state.detail?.name, state.detail?.query]).toEqual(["nodejs", "18.19.1"]);
  });
  it("lists them all for an install of no known version", () => {
    installWithVfox("nodejs");
    expect(state.detail?.query).toBe("");
  });
});
