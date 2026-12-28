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

import { render } from "lit-html";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError, confirmDlg, showError, snack, type OutsideInstall, type OutsideSDK, type RunRequest, type SystemSDKs } from "./api";
import { Counters, expectInPlaceAtOnce, expectRollFrameByFrame, numbersIn, placesOf, rolls, settle, spokenOf } from "./count-fake";
import { allBound, bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { FakeDocument, node } from "./motion-fake";
import { navigate } from "./router";
import { openLinkManual } from "./sdk-dialogs";
import { emptyRead, state } from "./state";
import { addAndLink, installWithVfox, linkInstall, linkSeveral, renderSelectionBar, systemPage } from "./system";

vi.mock("./api", async (original) => ({
  ...(await original<typeof import("./api")>()),
  api: vi.fn(),
  confirmDlg: vi.fn(),
  showError: vi.fn(),
  snack: vi.fn(),
}));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadTasks: vi.fn(async () => {}) }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));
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
      expect(drawn(systemPage())).toMatch(/aria-label=Link nodejs /);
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

// The numbers of the page that change as the person works: the button that links what is selected ("Link 3 selected"), the chips of the sources with
// how many installs each has, and the button that shows the sources that are folded away ("5 more"). Each says its words whole for assistive
// technology and rolls its number among them as it changes (count-text.ts), in the language of the page, and nothing runs at rest. The page has no
// DOM here: the template is read, and the counters are those of motion.ts on fake elements that the test keeps, as lit-html keeps the nodes.
describe("the numbers of the page of the SDKs of the system", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  const install = (version: string, ...sources: string[]): OutsideInstall => ({ version, name: version, path: "/opt/" + version, sources: sources.map((id) => ({ id, name: id })) });
  const sdk = (plugin: string, ...installs: OutsideInstall[]): OutsideSDK => ({ plugin, added: true, installs, commands: [] });
  /** The last of the counters of the page, which the button that is drawn last has. */
  const last = <T>(items: T[]): T => items[items.length - 1];
  const outside = (...sdks: OutsideSDK[]) => {
    state.system = { ...emptyRead<SystemSDKs>(), value: { vfox: { version: "1.1.1", availability: "ready" }, scanning: false, plugins: [], suggestions: [], outside: sdks } };
  };

  beforeEach(() => {
    vi.useFakeTimers();
    frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    counters = new Counters();
  });

  afterEach(() => {
    // Nothing runs at rest, whatever rolled.
    expect(frames, "frames asked for").not.toHaveBeenCalled();
    expect(vi.getTimerCount(), "timers left running").toBe(0);
    vi.useRealTimers();
    vi.unstubAllGlobals();
    state.system = emptyRead();
    state.route = { page: "overview" } as typeof state.route;
  });

  describe("the button that links what is selected", () => {
    const rows = [install("18.20.4", "nvm"), install("20.1.0", "nvm"), install("22.0.0", "nvm"), install("1.23.4", "go.dev")];
    let toolbar: unknown;
    /** The bar of the page, as the page draws it into its two elements. */
    const bar = () => {
      const page = new FakeDocument();
      for (const id of ["selectionBar", "selectionContent"]) node(page, "div", "", {}, page.body).setAttribute("id", id);
      vi.stubGlobal("document", page);
    };
    /** Presses the row of the install that is `at` in the list, which selects it or lets it go. */
    const press = (at: number) => (allBound(systemPage(), 'class="rowopen"', "@click=")[at] as () => void)();
    /** Draws the bar of what is selected and gives its template. */
    const drawBar = () => {
      renderSelectionBar();
      toolbar = vi.mocked(render).mock.lastCall![0];
      return toolbar;
    };
    /** What the button of the bar says: its icon and its label. */
    const button = () => /id="linkSelected" @click=>([\s\S]*?)<\/button>/.exec(drawn(drawBar()))?.[1];

    beforeEach(() => {
      bar();
      vi.mocked(render).mockClear();
      outside(sdk("nodejs", rows[0], rows[1], rows[2]), sdk("golang", rows[3]));
      state.route = { page: "system" } as typeof state.route;
    });

    afterEach(() => {
      // What is selected is the page's, and goes with the press of the button that selects nothing.
      (bound(drawBar(), 'id="systemClear"', "@click=") as () => void)();
    });

    it("is named by the whole label, as when it was a string, with the number rolled among the words that are seen", () => {
      press(0);
      press(1);
      expect(button()).toContain('<span class="countspoken">Link 2 selected</span><span aria-hidden="true">Link <span class="countnum" 2></span> selected</span>');
      expect(drawn(toolbar)).toContain('id="linkSelected"');
      expect(numbersIn(toolbar)).toEqual(["2"]);
    });

    it("says its words in the language of the page, with the number where the language has it", () => {
      setLang("zh");
      press(0);
      expect(button()).toContain('<span class="countspoken">链接所选（1）</span><span aria-hidden="true">链接所选（<span class="countnum" 1></span>）</span>');
    });

    it("rolls the number as installs are selected and let go, in the one element that the page keeps", () => {
      press(0);
      press(1);
      const [host] = counters.draw(drawBar());
      expect(spokenOf(host)).toBe("2");
      expect(rolls(host)).toBe(false);
      press(2);
      expect(counters.draw(drawBar())[0]).toBe(host);
      expect(spokenOf(host)).toBe("3");
      expect(placesOf(host)).toEqual([{ digit: "3", rolling: true, going: "2" }]);
      settle(host);
      press(2);
      counters.draw(drawBar());
      expect(spokenOf(host)).toBe("2");
      expect(placesOf(host)).toEqual([{ digit: "2", rolling: true, going: "3" }]);
    });

    // The roll is held to its frames, a screen of 60 Hz at a time (count-fake.ts): the places that change set off from the right, the old digit goes
    // out and fades as the new one comes in, and once it has been the new number is what shows and is said, with nothing that plays and no clip.
    it.each<[from: number, to: number]>([
      [2, 3],
      [9, 10],
      [10, 9],
    ])("rolls the number from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
      outside(sdk("nodejs", ...Array.from({ length: 12 }, (_, at) => install("1." + at + ".0", "nvm"))));
      for (let at = 0; at < from; at++) press(at);
      const [host] = counters.draw(drawBar());
      // Installs are selected or let go until the number is the one that is asked for.
      for (let at = Math.min(from, to); at < Math.max(from, to); at++) press(at);
      expect(counters.draw(drawBar())[0]).toBe(host);
      expectRollFrameByFrame(host, String(from), String(to));
      expect(button()).toContain(`<span class="countspoken">Link ${to} selected</span>`);
    });

    it("plays nothing where the bar is drawn again with the same installs", () => {
      press(0);
      press(3);
      const [host] = counters.draw(drawBar());
      counters.draw(drawBar());
      counters.draw(drawBar());
      expect(rolls(host)).toBe(false);
      expect(host.animations).toHaveLength(0);
    });

    it("is the new number at once for a person who asks for less motion", () => {
      press(0);
      const [host] = counters.draw(drawBar());
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      press(1);
      counters.draw(drawBar());
      expect(spokenOf(host)).toBe("2");
      expect(placesOf(host)).toEqual([{ digit: "2", rolling: false, going: "" }]);
      expect(host.animations).toHaveLength(0);
      expectInPlaceAtOnce(host, "2");
    });
  });

  describe("the chips of the sources", () => {
    // Two sources, nvm with two installs and go.dev with one.
    const sources = () =>
      outside(sdk("nodejs", install("18.20.4", "nvm"), install("20.1.0", "nvm")), sdk("golang", install("1.23.4", "go.dev")));
    /** What the chip of a source says: the label and its count. */
    const chipOf = (id: string) => new RegExp(`data-v=${id} [^>]*>([\\s\\S]*?)</button>`).exec(drawn(systemPage()))?.[1];

    it("say the count of installs of each source in a text that is not seen, and have the number rolled among the words that are", () => {
      sources();
      expect(chipOf("nvm")).toContain('<span class="chipcount"><span class="countspoken">2</span><span aria-hidden="true"><span class="countnum" 2></span></span></span>');
      expect(chipOf("go.dev")).toContain('<span class="countspoken">1</span>');
      expect(numbersIn(systemPage())).toEqual(expect.arrayContaining(["2", "1"]));
    });

    it("roll the count of the source that comes to have more installs, and leave the other where it is", () => {
      sources();
      const [nvm, go] = counters.draw(systemPage());
      expect([spokenOf(nvm), spokenOf(go)]).toEqual(["2", "1"]);
      outside(sdk("nodejs", install("18.20.4", "nvm"), install("20.1.0", "nvm"), install("22.0.0", "nvm")), sdk("golang", install("1.23.4", "go.dev")));
      const next = counters.draw(systemPage());
      expect([next[0], next[1]]).toEqual([nvm, go]);
      expect(placesOf(nvm)).toEqual([{ digit: "3", rolling: true, going: "2" }]);
      expect(rolls(go)).toBe(false);
      expect(go.animations).toHaveLength(0);
    });

    it.each<[from: number, to: number]>([
      [2, 3],
      [9, 10],
      [10, 9],
    ])("roll the count of a source from %i to %i frame after frame, and rest with the new count and nothing that plays", (from, to) => {
      const installs = (count: number) => Array.from({ length: count }, (_, at) => install("1." + at + ".0", "nvm"));
      const found = (count: number) => outside(sdk("nodejs", ...installs(count)), sdk("golang", install("1.23.4", "go.dev")));
      found(from);
      const [nvm, go] = counters.draw(systemPage());
      found(to);
      const next = counters.draw(systemPage());
      expect([next[0], next[1]]).toEqual([nvm, go]);
      expectRollFrameByFrame(nvm, String(from), String(to));
      // The source that did not change has nothing to play, and says what it said.
      expect(spokenOf(go)).toBe("1");
      expect(go.animations).toHaveLength(0);
      expect(chipOf("nvm")).toContain(`<span class="countspoken">${to}</span>`);
    });

    it("show the count at once for a person who asks for less motion", () => {
      sources();
      const [nvm] = counters.draw(systemPage());
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      outside(sdk("nodejs", install("18.20.4", "nvm")), sdk("golang", install("1.23.4", "go.dev")));
      counters.draw(systemPage());
      expect(spokenOf(nvm)).toBe("1");
      expect(placesOf(nvm)).toEqual([{ digit: "1", rolling: false, going: "" }]);
      expect(nvm.animations).toHaveLength(0);
      expectInPlaceAtOnce(nvm, "1");
    });
  });

  describe("the button that shows the sources that are folded away", () => {
    // Eight sources of one install each: five chips are shown and three are folded away.
    const many = (count: number) => outside(sdk("nodejs", ...Array.from({ length: count }, (_, at) => install("1." + at, "source" + at))));
    /** What the button says: its label. */
    const more = () => /id="sourceMore" [^>]*>([\s\S]*?)<\/button>/.exec(drawn(systemPage()))?.[1];

    it("is named by the whole label, with the number rolled among the words that are seen, in either language", () => {
      many(8);
      expect(more()).toContain('<span class="countspoken">3 more</span><span aria-hidden="true"><span class="countnum" 3></span> more</span>');
      setLang("zh");
      expect(more()).toContain('<span class="countspoken">更多 3 个</span><span aria-hidden="true">更多 <span class="countnum" 3></span> 个</span>');
    });

    it("rolls the number as the page finds more sources, and has no counter where the sources are all shown", () => {
      many(8);
      const host = last(counters.draw(systemPage()));
      expect(spokenOf(host)).toBe("3");
      many(9);
      expect(last(counters.draw(systemPage()))).toBe(host);
      expect(placesOf(host)).toEqual([{ digit: "4", rolling: true, going: "3" }]);
      many(5);
      expect(drawn(systemPage())).not.toContain('id="sourceMore"');
    });

    it.each<[from: number, to: number]>([
      [3, 4],
      [9, 10],
      [10, 9],
    ])("rolls the number of the sources that are folded away from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
      // Five chips are shown, and the others are folded away behind the button.
      many(from + 5);
      const host = last(counters.draw(systemPage()));
      many(to + 5);
      expect(last(counters.draw(systemPage()))).toBe(host);
      expectRollFrameByFrame(host, String(from), String(to));
      expect(more()).toContain(`<span class="countspoken">${to} more</span>`);
    });

    it("is the new number at once for a person who asks for less motion", () => {
      many(8);
      const host = last(counters.draw(systemPage()));
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      many(9);
      counters.draw(systemPage());
      expect(placesOf(host)).toEqual([{ digit: "4", rolling: false, going: "" }]);
      expect(host.animations).toHaveLength(0);
      expectInPlaceAtOnce(host, "4");
    });
  });
});
