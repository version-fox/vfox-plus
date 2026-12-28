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
import { Counters, expectInPlaceAtOnce, expectRollFrameByFrame, numbersIn, placesOf, rolls, spokenOf } from "./count-fake";
import { loadDoctor } from "./data";
import { setLang } from "./i18n";
import { reconcileToolchain, toolchainPage } from "./toolchain";
import { drawn } from "./fake-page";
import { forgetRows } from "./row-memory";
import { emptyDoctor, state } from "./state";
import type { Route } from "./route";

vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadDoctor: vi.fn(), loadSystem: vi.fn() }));
// What the details of a plugin read is no concern of these tests.
vi.mock("./sdk-data", async (original) => ({
  ...(await original<typeof import("./sdk-data")>()),
  ensureDetail: (name: string) => ({ name, tab: "versions", detection: { status: "done", found: [], error: "" }, profileRead: true, profile: null }),
  detect: vi.fn(),
  readVersions: vi.fn(),
}));

const inventoryOf = (availability: string) => {
  state.inventory = {
    vfox: { availability, version: "1.1.0" },
    installed: { value: [{ Name: "java", Versions: ["21"], HasCurrent: true, Current: "21" }] },
    registry: { value: [] },
    config: { value: [] },
  };
};

const show = (route: Route) => {
  state.route = route;
  reconcileToolchain();
};

beforeEach(() => {
  vi.mocked(loadDoctor).mockClear();
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  inventoryOf("ready");
  state.doctor = emptyDoctor();
});

afterEach(() => vi.unstubAllGlobals());

// The list showed nothing of a plugin whose global version is not installed, whose terminals have none.
describe("a plugin whose global version is not installed", () => {
  it("is tagged with the version that is missing", () => {
    state.route = { page: "toolchain", sdk: null, download: false };
    state.inventory!.installed.value = [{ Name: "nodejs", Versions: [], HasCurrent: false, Current: "", Missing: "22.12.0" }];
    expect(drawn(toolchainPage())).toContain("Missing 22.12.0");
  });
});

// "Update all" stayed as it was while the update ran, and a second press queued another.
describe("the button that updates every plugin", () => {
  it("shows that the update runs in its place, while it waits or runs", () => {
    state.route = { page: "toolchain", sdk: null, download: false };
    state.tasks = [];
    expect(drawn(toolchainPage())).toContain('id="updateAllBtn"');
    state.tasks = [{ id: 1, status: "running", operation: "updateAllPlugins", sdk: "", version: "", environment: "local" }] as typeof state.tasks;
    expect(drawn(toolchainPage())).not.toContain('id="updateAllBtn"');
    expect(drawn(toolchainPage())).toContain('aria-label=Update all');
    state.tasks = [];
  });
});

// Only the overview asked the doctor for its report, so the tags of the versions that it finds wrong showed in the toolchain
// once the overview had been visited, and not in a page that was opened by its address.
describe("the doctor of the toolchain", () => {
  it("is asked while the details of a plugin show the versions that it finds wrong", () => {
    show({ page: "toolchain", sdk: "java", download: false });
    expect(loadDoctor).toHaveBeenCalledTimes(1);
  });

  it("is not asked again once it was read, nor while it is asked", () => {
    state.doctor.stale = false;
    show({ page: "toolchain", sdk: "java", download: false });
    state.doctor = { ...emptyDoctor(), loading: true };
    show({ page: "toolchain", sdk: "java", download: false });
    expect(loadDoctor).not.toHaveBeenCalled();
  });

  it("is asked again where something changed since the report", () => {
    state.doctor = { ...emptyDoctor(), report: { ok: true, findings: [] }, stale: true };
    show({ page: "toolchain", sdk: "java", download: false });
    expect(loadDoctor).toHaveBeenCalledTimes(1);
  });

  // A vfox that cannot run has the computer look for it again for each question, and tell of that, which would have the page
  // ask again without end.
  it("is asked about a vfox that runs, and no other", () => {
    for (const availability of ["notFound", "broken", "checking", "unknown", "outdated", "stopped"]) {
      inventoryOf(availability);
      show({ page: "toolchain", sdk: "java", download: false });
    }
    expect(loadDoctor).not.toHaveBeenCalled();
  });

  it("is not asked by the list, which shows no version", () => {
    show({ page: "toolchain", sdk: null, download: false });
    expect(loadDoctor).not.toHaveBeenCalled();
  });
});

// The count of the versions in the row of a plugin says its words whole for assistive technology, in the row that holds it, and rolls its number among
// the words where a version comes or goes (count-text.ts). The page has no DOM here: the template is read, and the counters are those of motion.ts on fake
// elements that the test keeps, one for each row, as lit-html keeps the nodes of a template that it renders again.
describe("the count of versions in the row of a plugin", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  const plugins = (...list: [name: string, versions: string[]][]) => {
    state.route = { page: "toolchain", sdk: null, download: false };
    state.inventory!.installed.value = list.map(([Name, Versions]) => ({ Name, Versions, HasCurrent: false, Current: "" }));
  };
  const rowsOf = () => drawn(toolchainPage());

  beforeEach(() => {
    vi.useFakeTimers();
    frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    counters = new Counters();
    forgetRows();
  });

  afterEach(() => {
    forgetRows();
    vi.runOnlyPendingTimers();
    // Nothing runs at rest, whatever rolled.
    expect(frames, "frames asked for").not.toHaveBeenCalled();
    expect(vi.getTimerCount(), "timers left running").toBe(0);
    vi.useRealTimers();
    setLang("en");
  });

  it("says its words whole in each row in a text that is not seen, which is one version for one and the number of them for the others", () => {
    plugins(["java", ["21"]], ["nodejs", ["24.11.1", "22.21.0", "20.19.5"]], ["go", []]);
    const shown = rowsOf();
    expect(shown).toContain('<span class="countspoken">1 version</span><span aria-hidden="true"><span class="countnum" 1></span> version</span>');
    expect(shown).toContain('<span class="countspoken">3 versions</span><span aria-hidden="true"><span class="countnum" 3></span> versions</span>');
    expect(shown).toContain('<span class="countspoken">0 versions</span>');
    expect(numbersIn(toolchainPage())).toEqual(["1", "3", "0"]);
  });

  it("says them in the language of the page, with the number where it puts it", () => {
    plugins(["java", ["21"]], ["nodejs", ["24.11.1", "22.21.0"]]);
    setLang("zh");
    const shown = rowsOf();
    expect(shown).toContain('<span class="countspoken">1 个版本</span><span aria-hidden="true"><span class="countnum" 1></span> 个版本</span>');
    expect(shown).toContain('<span class="countspoken">2 个版本</span><span aria-hidden="true"><span class="countnum" 2></span> 个版本</span>');
  });

  it("has the number of the row that gains a version roll, and the number of the others stay where it is", () => {
    plugins(["java", ["21"]], ["nodejs", ["24.11.1", "22.21.0"]]);
    const [java, nodejs] = counters.draw(toolchainPage());
    expect([spokenOf(java), spokenOf(nodejs)]).toEqual(["1", "2"]);
    plugins(["java", ["21"]], ["nodejs", ["24.11.1", "22.21.0", "20.19.5"]]);
    const [same, rolled] = counters.draw(toolchainPage());
    expect([same, rolled]).toEqual([java, nodejs]);
    expect(rolls(java)).toBe(false);
    expect(java.animations).toHaveLength(0);
    expect(spokenOf(nodejs)).toBe("3");
    expect(placesOf(nodejs)).toEqual([{ digit: "3", rolling: true, going: "2" }]);
  });

  // The roll is held to its frames, a screen of 60 Hz at a time (count-fake.ts): the places that change set off from the right, the old digit goes out
  // and fades as the new one comes in, and once it has been the new number is what shows and is said, with nothing that plays and no place that is clipped.
  it.each<[from: number, to: number]>([
    [2, 3],
    [9, 10],
    [10, 9],
    [2, 1],
    [1, 2],
  ])("rolls the number of the versions of a plugin from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
    const versions = (count: number) => Array.from({ length: count }, (_, at) => "20." + at + ".0");
    plugins(["nodejs", versions(from)]);
    const [host] = counters.draw(toolchainPage());
    plugins(["nodejs", versions(to)]);
    expect(counters.draw(toolchainPage())[0]).toBe(host);
    expectRollFrameByFrame(host, String(from), String(to));
    expect(rowsOf()).toContain(`<span class="countspoken">${to} ${to === 1 ? "version" : "versions"}</span>`);
  });

  it("rolls it from many to one, where the words go from the many to the one, which the 1 is the number of", () => {
    plugins(["nodejs", ["24.11.1", "22.21.0"]]);
    const [host] = counters.draw(toolchainPage());
    plugins(["nodejs", ["24.11.1"]]);
    counters.draw(toolchainPage());
    expect(drawn(toolchainPage())).toContain('<span class="countspoken">1 version</span>');
    expect(placesOf(host)).toEqual([{ digit: "1", rolling: true, going: "2" }]);
  });

  it("is the new number at once for a person who asks for less motion", () => {
    // What the person asks for is the less motion, and not the wide window that has the details beside the list.
    vi.stubGlobal("matchMedia", (query: string) => ({ matches: query.includes("prefers-reduced-motion") }));
    plugins(["nodejs", ["24.11.1", "22.21.0"]]);
    const [host] = counters.draw(toolchainPage());
    plugins(["nodejs", ["24.11.1", "22.21.0", "20.19.5"]]);
    counters.draw(toolchainPage());
    expect(spokenOf(host)).toBe("3");
    expect(placesOf(host)).toEqual([{ digit: "3", rolling: false, going: "" }]);
    expect(host.animations).toHaveLength(0);
    expectInPlaceAtOnce(host, "3");
  });
});
