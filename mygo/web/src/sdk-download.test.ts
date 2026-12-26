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
import { Counters, expectInPlaceAtOnce, expectRollFrameByFrame, numbersIn, placesOf, rolls, settle, spokenOf } from "./count-fake";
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
// The count says its words whole in a text that is not seen (which the live region announces), and rolls its number among the words that are seen.
const count = (detail: DetailState) => /id="vCount" role="status"><span class="countspoken">([^<]*)</.exec(drawn(downloadView(detail)))?.[1];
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
    expect(shown).toContain("aria-label=Install 21.0.5");
    expect(shown).toContain("aria-label=More ways to install this version 23.0.1");
  });
});

// The count of the versions that are listed says its words whole for assistive technology, in the live region that holds it, and rolls its number
// among the words as the list is narrowed and widened (count-text.ts). The page has no DOM here: the template is read, and its counter is the one of
// motion.ts on a fake element that the test keeps, as lit-html keeps the nodes of a template that it renders again.
describe("the count of the versions that are listed", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  /** Draws the view as the page does and gives the elements of its counters. */
  const draw = (detail: DetailState) => counters.draw(downloadView(detail));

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
  });

  it("is the live region still, which holds the words whole in a text that is not seen and the number rolled among the words that are", () => {
    expect(drawn(downloadView(java()))).toContain(
      '<span class="muted t-label-l" id="vCount" role="status"><span class="countspoken">3 versions</span><span aria-hidden="true"><span class="countnum" 3></span> versions</span></span>',
    );
  });

  it("says its words whole in the language of the page, with the number where the language has it", () => {
    setLang("zh");
    expect(count(java())).toBe("3 个版本");
    expect(drawn(downloadView(java()))).toContain('<span aria-hidden="true"><span class="countnum" 3></span> 个版本</span>');
    const detail = java({ kind: "installed" });
    expect(count(detail)).toBe("1 个版本");
    expect(numbersIn(downloadView(detail))).toEqual(["1"]);
  });

  it("has the number of one version in a counter too, which the words of one have no {n} for", () => {
    const detail = java({ kind: "installed" });
    expect(count(detail)).toBe("1 version");
    expect(numbersIn(downloadView(detail))).toEqual(["1"]);
    expect(drawn(downloadView(detail))).toContain('<span aria-hidden="true"><span class="countnum" 1></span> version</span>');
  });

  // The list shows its first rows and offers the rest ("Show more"); the count is of all that it is narrowed to, which is what rolls. The
  // button that offers the rest has a number of its own, the rows that are not shown, which rolls as well (the second counter of the page).
  it("counts all of the versions that the list is narrowed to, and not the rows of it that are shown", () => {
    const versions = Array.from({ length: 250 }, (_, at) => entry("1." + at, {}));
    const detail = java({ versions, limit: 200 });
    expect(count(detail)).toBe("250 versions");
    expect(numbersIn(downloadView(detail))).toEqual(["250", "50"]);
    expect(drawn(downloadView(detail))).toContain('<span aria-hidden="true"><span class="countnum" 250></span> versions</span>');
    // A number of three places rolls in its places that change: 250 to 251 has the last of them roll.
    const [host] = draw(detail);
    detail.versions = [...versions, entry("2.0", {})];
    draw(detail);
    expect(spokenOf(host)).toBe("251");
    expect(placesOf(host).map((place) => place.rolling)).toEqual([false, false, true]);
  });

  it("has no counter of its own where the list is not shown: no versions are no count", () => {
    expect(numbersIn(downloadView(java({ versions: null })))).toEqual([]);
  });

  it("rolls the number as the list is narrowed and widened, in the one element that the page keeps, and its words are whole for assistive technology at once", () => {
    const detail = java();
    const [host] = draw(detail);
    expect(counters.hosts).toHaveLength(1);
    expect(spokenOf(host)).toBe("3");
    expect(rolls(host)).toBe(false);
    // Narrowed to the versions that have a note: 3 to 2.
    press(detail, "data-kind=", 1);
    expect(draw(detail)[0]).toBe(host);
    expect(count(detail)).toBe("2 versions");
    expect(spokenOf(host)).toBe("2");
    expect(placesOf(host)).toEqual([{ digit: "2", rolling: true, going: "3" }]);
    settle(host);
    // To those that are installed: 2 to 1, which is said in the words of one.
    press(detail, "data-kind=", 2);
    draw(detail);
    expect(count(detail)).toBe("1 version");
    expect(placesOf(host)).toEqual([{ digit: "1", rolling: true, going: "2" }]);
    settle(host);
    // And to all of them: 1 to 3, the number rolls up, and the words are those of many again.
    press(detail, "data-kind=", 0);
    draw(detail);
    expect(count(detail)).toBe("3 versions");
    expect(placesOf(host)).toEqual([{ digit: "3", rolling: true, going: "1" }]);
  });

  // The roll is held to its frames, a screen of 60 Hz at a time (count-fake.ts): the places that change set off from the right, the old digit goes out
  // and fades as the new one comes in, and once it has been the new number is what shows and is said, with nothing that plays and no place that is clipped.
  it.each<[from: number, to: number]>([
    [3, 2],
    [9, 10],
    [12, 9],
    [99, 100],
  ])("rolls the number of the versions from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
    const versionsOf = (length: number) => Array.from({ length }, (_, at) => entry("1." + at, {}));
    // The list shows all of them, so that no button that offers the rest has a counter of its own to be told from this one.
    const detail = java({ versions: versionsOf(from), limit: 1000 });
    const [host] = draw(detail);
    detail.versions = versionsOf(to);
    expect(draw(detail)).toEqual([host]);
    expectRollFrameByFrame(host, String(from), String(to));
    expect(count(detail)).toBe(`${to} versions`);
  });

  it("plays nothing where the list is drawn again with the same number of versions", () => {
    const detail = java();
    const [host] = draw(detail);
    detail.limit = 400;
    draw(detail);
    draw(detail);
    expect(rolls(host)).toBe(false);
    expect(host.animations).toHaveLength(0);
  });

  it("is the new number at once for a person who asks for less motion", () => {
    const detail = java();
    const [host] = draw(detail);
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    press(detail, "data-kind=", 1);
    draw(detail);
    expect(spokenOf(host)).toBe("2");
    expect(placesOf(host)).toEqual([{ digit: "2", rolling: false, going: "" }]);
    expect(host.animations).toHaveLength(0);
    expectInPlaceAtOnce(host, "2");
  });

  // The button under the rows offers the rest of them: "Show 50 more". Its number is how many rows the list does not show, which falls as the
  // person shows more and changes as the list is narrowed, and it rolls in its words, which are the language's. The button is named by the whole
  // label, as it was when the label was a string.
  describe("the button that shows the rest of the versions", () => {
    const listing = (length: number, limit: number) => java({ versions: Array.from({ length }, (_, at) => entry("1." + at, {})), limit });
    /** The label of the button as the page says it for assistive technology, and what the page draws of it. */
    const button = (detail: DetailState) => /id="showMore" @click=>(.*?)<\/button>/.exec(drawn(downloadView(detail)))?.[1];

    it("says its label whole in a text that is not seen, and has its number rolled among the words that are", () => {
      expect(button(listing(250, 200))).toBe('<span class="countspoken">Show 50 more</span><span aria-hidden="true">Show <span class="countnum" 50></span> more</span>');
      setLang("zh");
      // The language puts the number inside its sentence: the words after it are its own.
      expect(button(listing(250, 200))).toBe('<span class="countspoken">再显示 50 个</span><span aria-hidden="true">再显示 <span class="countnum" 50></span> 个</span>');
    });

    it("is no button, and has no counter, where the list shows every row", () => {
      // The one that has a button is found by the same pattern, so that an empty answer is no pattern that finds nothing.
      expect(drawn(downloadView(listing(250, 200)))).toContain('id="showMore"');
      expect(button(listing(250, 200))).toBeDefined();
      expect(drawn(downloadView(listing(200, 200)))).not.toContain('id="showMore"');
      expect(numbersIn(downloadView(listing(200, 200)))).toEqual(["200"]);
    });

    it("rolls the places that change as the person shows more, and the button is gone with its counter once there is no more", () => {
      const detail = listing(1000, 200);
      const [, more] = draw(detail);
      expect(spokenOf(more)).toBe("800");
      // 400 more are shown: 800 to 400, which changes the hundreds and leaves the others where they are.
      detail.limit += 400;
      expect(draw(detail)[1]).toBe(more);
      expect(spokenOf(more)).toBe("400");
      expect(placesOf(more)).toEqual([
        { digit: "4", rolling: true, going: "8" },
        { digit: "0", rolling: false, going: "" },
        { digit: "0", rolling: false, going: "" },
      ]);
      settle(more);
      detail.limit += 400;
      draw(detail);
      expect(counters.hosts).toHaveLength(1);
      expect(drawn(downloadView(detail))).not.toContain('id="showMore"');
    });

    it.each<[from: number, to: number]>([
      [50, 51],
      [800, 400],
      [110, 99],
      [9, 10],
    ])("rolls the number of the rows that are left from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
      const detail = listing(200 + from, 200);
      const [, more] = draw(detail);
      detail.versions = listing(200 + to, 200).versions;
      expect(draw(detail)[1]).toBe(more);
      expectRollFrameByFrame(more, String(from), String(to));
      expect(button(detail)).toContain(`<span class="countspoken">Show ${to} more</span>`);
    });

    it("rolls as the list is narrowed, in the one element that the page keeps, and plays nothing where it is drawn again with the same number", () => {
      const detail = listing(250, 200);
      const [, more] = draw(detail);
      draw(detail);
      draw(detail);
      expect(rolls(more)).toBe(false);
      expect(more.animations).toHaveLength(0);
      // One version is added to what the list is narrowed to: 50 to 51, the last place rolls.
      detail.versions = [...detail.versions!, entry("2.0", {})];
      expect(draw(detail)[1]).toBe(more);
      expect(spokenOf(more)).toBe("51");
      expect(placesOf(more).map((place) => place.rolling)).toEqual([false, true]);
    });

    it("is the new number at once for a person who asks for less motion", () => {
      const detail = listing(250, 200);
      const [, more] = draw(detail);
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      detail.versions = detail.versions!.slice(0, 240);
      draw(detail);
      expect(spokenOf(more)).toBe("40");
      expect(placesOf(more)).toEqual([
        { digit: "4", rolling: false, going: "" },
        { digit: "0", rolling: false, going: "" },
      ]);
      expect(more.animations).toHaveLength(0);
      expectInPlaceAtOnce(more, "40");
    });
  });
});
