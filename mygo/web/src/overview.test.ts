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
import type { Notice } from "./api";
import { Counters, expectInPlaceAtOnce, expectRollFrameByFrame, numbersIn, placesOf, rolls, spokenOf } from "./count-fake";
import { loadDoctor, loadNotices } from "./data";
import { bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { answerOf, asRead, asResolved, found, NOW, project, system } from "./notice-fixtures";
import { foldNew, overviewPage, reconcileOverview } from "./overview";
import { afterOverview } from "./overview-motion";
import { forgetRows } from "./row-memory";
import { emptyDoctor, emptyNotices, forgetEnvironmentData, state } from "./state";

// The pictures of the overview are elements of the page, which a test has none of.
vi.mock("./pictures", () => ({ chosenView: () => "list" }));
// What brings the page alive once it is drawn needs the page: the test sees that it was asked, and for what.
vi.mock("./overview-motion", async (original) => ({ ...(await original<typeof import("./overview-motion")>()), afterOverview: vi.fn() }));
vi.mock("./data", async (original) => ({
  ...(await original<typeof import("./data")>()),
  loadDoctor: vi.fn(),
  loadNotices: vi.fn(),
  loadScene: vi.fn(),
  loadShells: vi.fn(),
  loadSystem: vi.fn(),
  refreshAll: vi.fn(),
}));

const inventoryOf = (availability: string) => {
  state.inventory = { vfox: { availability, version: "" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] } };
};

// What a press of the refresh button of the overview calls, as its template binds it.
function refreshButton(part: unknown): (() => void) | undefined {
  if (!part || typeof part !== "object") return undefined;
  const { strings = [], values = [] } = part as { strings?: string[]; values?: unknown[] };
  const at = strings.findIndex((text) => text.includes('id="overviewRefresh"'));
  if (at >= 0) return values.find((_, i) => i >= at && strings[i].endsWith("@click=")) as () => void;
  for (const value of values) {
    const found = refreshButton(value);
    if (found) return found;
  }
  return undefined;
}

describe("the doctor of the overview", () => {
  beforeEach(() => vi.mocked(loadDoctor).mockClear());
  afterEach(() => vi.unstubAllGlobals());

  // A question about a vfox that cannot run has the computer look for it again, and tell of that, which would have the
  // page read everything again, and ask again, without end.
  it("is asked about a vfox that runs, and no other", () => {
    for (const availability of ["notFound", "broken", "checking", "unknown", "outdated", "stopped", "ready"]) {
      inventoryOf(availability);
      state.doctor = emptyDoctor();
      reconcileOverview();
      expect(vi.mocked(loadDoctor).mock.calls.length, availability).toBe(availability === "ready" ? 1 : 0);
    }
    state.inventory = null;
    reconcileOverview();
    expect(loadDoctor).toHaveBeenCalledTimes(1);
  });

  // An older vfox+ looks again for a vfox that it lacks only when its doctor is asked, which a press does.
  it("is asked once by a press of refresh about a vfox that cannot run", () => {
    vi.stubGlobal("window", { setTimeout: vi.fn() });
    for (const availability of ["notFound", "broken", "checking", "outdated", "ready"]) {
      inventoryOf(availability);
      vi.mocked(loadDoctor).mockClear();
      refreshButton(overviewPage())!();
      expect(vi.mocked(loadDoctor).mock.calls.length, availability).toBe(availability === "notFound" || availability === "broken" ? 1 : 0);
    }
  });
});

// The section that lists what needs attention, which is made of the notices that the computer decides, and of nothing that the page
// works out itself.
describe("the section of what needs attention", () => {
  const flat = (part: unknown) => drawn(part).replace(/\s+/g, " ");
  const section = () => {
    const page = flat(overviewPage());
    const start = page.indexOf('<section class="group" id="attention">');
    if (start < 0) return "";
    return page.slice(start, page.indexOf("</section>", start));
  };
  const rows = (markup: string) => (markup.match(/data-notice=/g) ?? []).length;
  const withNotices = (...notices: Notice[]) => {
    state.notices.confirmed = answerOf(notices);
  };
  const manyNew = (n: number) => Array.from({ length: n }, (_, i) => project("p" + i, [["nodejs", String(i + 1)]]));

  beforeEach(() => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    forgetEnvironmentData();
    forgetRows();
    inventoryOf("ready");
    state.doctor = { ...emptyDoctor(), report: { ok: true, findings: [] }, stale: false };
    state.projects = { projects: [], suggestions: [] };
    state.tasks = [];
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    setLang("en");
    state.inventory = null;
    state.doctor = emptyDoctor();
    state.projects = null;
    state.notices = emptyNotices();
  });

  it("lists the notices that are new, each with what it offers and the button that marks it as read, and none that were read", () => {
    withNotices(project("shop"), system(2), found(), asRead(project("old")));
    const markup = section();
    expect(rows(markup)).toBe(3);
    expect(markup).toContain("shop: 1 version is missing");
    expect(markup).toContain("2 SDKs not managed by vfox");
    expect(markup).toContain("flutter@3.47.7 changed");
    expect(markup).not.toContain("old: 1 version is missing");
    expect((markup.match(/data-mark=/g) ?? []).length).toBe(3);
    // The hooks that the flows of the end-to-end build and the census press.
    expect(markup).toContain('id="h-attention"');
    expect(markup).toContain('id="attentionList"');
    expect(markup).toContain("data-finding=sdk.drift");
    expect(markup).toContain('class="rowopen"');
  });

  it("lists the first five of those that are new, and has a button that lists all of them, and another that lists the first five again", () => {
    withNotices(...manyNew(7), asRead(project("old")));
    let markup = section();
    expect(rows(markup)).toBe(5);
    expect(markup).toContain('id="findingsAll" aria-expanded=false aria-controls="attentionList"');
    expect(markup).toContain("Show all 7 new");
    (bound(overviewPage(), 'id="findingsAll"', "@click=") as () => void)();
    markup = section();
    expect(rows(markup)).toBe(7);
    expect(markup).toContain("aria-expanded=true");
    expect(markup).toContain("Show fewer");
    (bound(overviewPage(), 'id="findingsAll"', "@click=") as () => void)();
    expect(rows(section())).toBe(5);
  });

  // As on the desktop, whose notices of each environment are listed from the top: what the person listed of one is not listed of
  // another.
  it("lists the first five again as another environment comes to be shown, whatever the person listed before", () => {
    withNotices(...manyNew(7));
    (bound(overviewPage(), 'id="findingsAll"', "@click=") as () => void)();
    expect(rows(section())).toBe(7);
    foldNew();
    expect(rows(section())).toBe(5);
    expect(section()).toContain('id="findingsAll" aria-expanded=false');
  });

  it("has no button for the rest where five or fewer are new, and lists the first five again once few are", () => {
    withNotices(...manyNew(6));
    (bound(overviewPage(), 'id="findingsAll"', "@click=") as () => void)();
    expect(rows(section())).toBe(6);
    // Marks that wait take it to four: the button is gone, and the rest that comes later is not listed because the person asked once.
    state.notices.marks.push({ ids: ["project:/work/p0", "project:/work/p1"], read: true, at: new Date(NOW).toISOString() });
    expect(section()).not.toContain("findingsAll");
    state.notices.marks.length = 0;
    expect(rows(section())).toBe(5);
  });

  it("has the button that marks all of them as read while two or more are new, and the button of the page of all of them once the computer said them", () => {
    withNotices(project("shop"));
    expect(section()).not.toContain('id=noticesMarkAll');
    expect(section()).toContain('id="noticesAll"');
    expect(section()).toContain(">All notices</button>");
    withNotices(project("shop"), system());
    expect(section()).toContain("id=noticesMarkAll aria-label=Mark all as read");
    withNotices();
    expect(section()).not.toContain("noticesMarkAll");
    expect(section()).toContain('id="noticesAll"');
  });

  it("has the first action filled and the others not, and the button that checks the health in its header", () => {
    withNotices(system(2), found());
    const markup = section();
    expect(markup).toContain('class="btn primary" id="systemView"');
    expect(markup).toContain('class="btn tonal" data-fix=flutter');
    expect(markup).toContain('id="healthCheck"');
    (bound(overviewPage(), 'id="healthCheck"', "@click=") as () => void)();
    expect(loadDoctor).toHaveBeenCalled();
  });

  it("lists what the person ignores under what needs attention, folded, each with the way back", () => {
    state.doctor.report = { ok: true, findings: [{ ...found().finding!, ignored: true, rule: "sdk.drift:flutter@3.47.7" }] };
    withNotices(found());
    let markup = section();
    expect(rows(markup)).toBe(0);
    expect(markup).toContain("1 ignored finding");
    expect(markup).toContain('id="ignoredToggle" aria-expanded=false');
    expect(markup).toContain("Stop ignoring");
    expect(markup).toContain("flutter@3.47.7 changed");
    (bound(overviewPage(), 'id="ignoredToggle"', "@click=") as () => void)();
    markup = section();
    expect(markup).toContain('id="ignoredToggle" aria-expanded=true');
  });

  it("says that nothing needs attention where there is nothing, with the button that asks for the health again", () => {
    withNotices();
    const markup = section();
    expect(markup).toContain("Nothing needs attention.");
    expect(markup).toContain('id="doctorCheck"');
    expect(rows(markup)).toBe(0);
    // The title has the calm mark beside it, as the check of the desktop has: a small sun that breathes while it is touched, hidden from
    // assistive technology and with no word of its own (its tooltip says what the row says). The row under it is as it was.
    expect(markup).toContain('<span class="titlemark"><h2 class="sectiontitle" id="h-attention">Needs attention</h2><span class="calm" data-calm=attention-calm data-state=Nothing needs attention. title=Nothing needs attention. aria-hidden="true">');
    expect(markup).toContain("#i-check-circle");
    expect(markup).toContain('data-notices="empty"');
    expect(markup).toContain("#i-verified");
    setLang("zh");
    expect(section()).toContain("没有需要处理的事项。");
    expect(section()).toContain("data-state=没有需要处理的事项。 title=没有需要处理的事项。");
  });

  it("has the calm mark beside the title only where nothing is new, nothing that was read still needs attention, and the health is not being asked for", () => {
    const mark = "class=\"calm\"";
    withNotices();
    expect(section()).toContain(mark);
    // A notice that is new, one that was read and still needs attention, and the health that is being asked for again: none is calm.
    withNotices(project("a"));
    expect(section()).not.toContain(mark);
    withNotices(asRead(project("a")));
    expect(section()).not.toContain(mark);
    expect(section()).toContain("Nothing new. 1 notice that you marked as read still needs attention.");
    withNotices();
    state.doctor = { ...state.doctor, loading: true };
    expect(section()).not.toContain(mark);
    state.doctor = { ...state.doctor, loading: false };
    expect(section()).toContain(mark);
    // Before the computer has said the notices, and where it could not, the section does not say that nothing needs attention.
    state.notices = { ...emptyNotices(), loading: true };
    expect(section()).not.toContain(mark);
    state.notices = { ...emptyNotices(), error: "The notices are broken." };
    expect(section()).not.toContain(mark);
    // The title is the same node with and without the mark: only what is beside it changes, so that nothing that has the focus is made again.
    withNotices();
    const calm = section();
    withNotices(project("a"));
    const busy = section();
    const head = (markup: string) => markup.slice(markup.indexOf('<div class="grouphead">'), markup.indexOf("</h2>") + 5);
    expect(head(calm)).toBe(head(busy));
  });

  it("tells nothing new from what was read and still needs attention", () => {
    withNotices(asRead(project("a")), asRead(project("b")));
    expect(section()).toContain("Nothing new. 2 notices that you marked as read still need attention.");
    withNotices(asRead(project("a")));
    expect(section()).toContain("Nothing new. 1 notice that you marked as read still needs attention.");
  });

  it("shows a notice that was marked as read as gone before the computer answers, and says so where it was the last", () => {
    withNotices(project("a"));
    state.notices.marks.push({ ids: ["project:/work/a"], read: true, at: new Date(NOW).toISOString() });
    const markup = section();
    expect(rows(markup)).toBe(0);
    expect(markup).toContain("Nothing new. 1 notice that you marked as read still needs attention.");
  });

  it("is not there where vfox cannot be asked and nothing is listed, and is where something is", () => {
    inventoryOf("notFound");
    withNotices();
    expect(section()).toBe("");
    withNotices(project("shop"));
    expect(rows(section())).toBe(1);
  });

  it("is there where vfox is only read and a notice that was read still needs attention, with no health check to ask", () => {
    inventoryOf("outdated");
    withNotices(asRead(project("shop")));
    const markup = section();
    expect(markup).toContain("Nothing new. 1 notice that you marked as read still needs attention.");
    expect(markup).toContain('id="noticesAll"');
    expect(markup).not.toContain('id="doctorCheck"');
    withNotices(asResolved(project("shop")));
    expect(section()).toBe("");
  });

  it("says that vfox is asked for its health, until the report comes, and that asking failed, as it did, and never that nothing needs attention then", () => {
    withNotices(project("shop"));
    state.doctor = { ...emptyDoctor(), loading: true };
    let markup = section();
    expect(markup).toContain('data-doctor="checking"');
    expect(markup).toContain("Check health");
    expect(rows(markup)).toBe(1);
    withNotices();
    expect(section()).not.toContain("Nothing needs attention.");
    state.doctor = { ...emptyDoctor(), error: "vfox crashed" };
    markup = section();
    expect(markup).toContain('data-doctor="failed"');
    expect(markup).toContain("vfox crashed");
    expect(markup).toContain('id="doctorCheck"');
    expect(markup).not.toContain("Nothing needs attention.");
  });

  it("says that the notices are being read until the computer says them, and that it could not, with a button that asks again", () => {
    state.notices = { ...emptyNotices(), loading: true };
    let markup = section();
    expect(markup).toContain('data-notices="loading"');
    expect(markup).not.toContain('id="noticesAll"');
    expect(markup).not.toContain("Nothing needs attention.");
    state.notices = { ...emptyNotices(), error: "The notices are broken." };
    markup = section();
    expect(markup).toContain('data-notices="failed"');
    expect(markup).toContain("Could not load the notices.");
    expect(markup).toContain("The notices are broken.");
    expect(markup).not.toContain('id="noticesAll"');
    expect(markup).toContain('id="noticesRetry" ?disabled=false');
    (bound(overviewPage(), 'id="noticesRetry"', "@click=") as () => void)();
    expect(loadNotices).toHaveBeenCalledTimes(1);
    state.notices.loading = true;
    expect(section()).toContain('id="noticesRetry" ?disabled=true');
  });

  it("draws the notices that come after what said that they are being read as its first rows, and one that comes later as an arrival", () => {
    const timers: (() => void)[] = [];
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    vi.stubGlobal("window", { setTimeout: (run: () => void) => timers.push(run) });
    vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: () => "487ms" }));
    vi.stubGlobal("document", { documentElement: {} });
    state.notices = { ...emptyNotices(), loading: true };
    expect(section()).toContain('data-notices="loading"');
    withNotices(project("a"), project("b"));
    const first = section();
    expect(rows(first)).toBe(2);
    expect(first).not.toContain("arriving");
    expect(first).not.toContain("leaving");
    // A notice that comes while the list is shown grows in, and one that goes folds away and is gone once that is over.
    withNotices(project("a"), project("b"), project("c"));
    expect(section()).toMatch(/class=nrow arriving [^>]*><div class="nclip"><div class=item linkrow notice data-notice=project:\/work\/c /);
    withNotices(project("b"), project("c"));
    expect(section()).toMatch(/class=nrow leaving \?inert=true aria-hidden=true><div class="nclip"><div class=item linkrow notice data-notice=project:\/work\/a /);
    expect(timers).toHaveLength(1);
    timers[0]();
    expect(section()).not.toContain("data-notice=project:/work/a ");
  });

  it("says that the computer is old, which has no notices, and works none out of the projects and the report that it has", () => {
    state.notices = { ...emptyNotices(), old: true };
    state.projects = { projects: [{ path: "/work/shop", name: "shop", tools: [{ sdk: "nodejs", required: "22", plugin: true }], missing: 1 }], suggestions: [] } as never;
    state.doctor = { ...emptyDoctor(), report: { ok: false, findings: [{ id: "sdk.drift", severity: "warn", sdk: "flutter", version: "3", message: "m", action: "none" }] } };
    const markup = section();
    expect(markup).toContain('data-notices="old"');
    expect(markup).toContain("Update vfox+ on the computer to see its notices here.");
    expect(rows(markup)).toBe(0);
    expect(markup).not.toContain("noticesAll");
    expect(markup).not.toContain("flutter");
    expect(markup).not.toContain("shop: 1 version is missing");
  });
});

// The two buttons of the section of what needs attention that say a number: "Show all 7 new", whose number falls as the notices are marked as read,
// and "2 ignored findings", which changes as the person ignores a finding and takes it back. Each is named by its whole label, as when it was a string,
// and its number rolls among the words in the language of the page (count-text.ts); nothing runs at rest. The page has no DOM here: the template is
// read, and the counters are those of motion.ts on fake elements that the test keeps, as lit-html keeps the nodes of a template that it renders again.
describe("the numbers of the section of what needs attention", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  const flat = (part: unknown) => drawn(part).replace(/\s+/g, " ");
  const withNotices = (...notices: Notice[]) => {
    state.notices.confirmed = answerOf(notices);
  };
  const newOnes = (n: number) => Array.from({ length: n }, (_, i) => project("p" + i, [["nodejs", String(i + 1)]]));
  /** The findings that the person ignores, each under a rule of its own. */
  const ignoring = (n: number) => {
    state.doctor.report = { ok: true, findings: Array.from({ length: n }, (_, i) => ({ ...found().finding!, ignored: true, rule: "sdk.drift:flutter@3." + i, version: "3." + i })) };
  };
  /** What the page draws inside the button of an id: its icon and its label. */
  const button = (id: string) => new RegExp(`id="${id}"[^>]*>(.*?)</button>`).exec(flat(overviewPage()))?.[1];
  const draw = () => counters.draw(overviewPage());

  beforeEach(() => {
    vi.useFakeTimers();
    frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    counters = new Counters();
    forgetEnvironmentData();
    forgetRows();
    // The page remembers that the person listed all of the notices that are new: each test starts with the first five.
    foldNew();
    inventoryOf("ready");
    state.doctor = { ...emptyDoctor(), report: { ok: true, findings: [] }, stale: false };
    state.projects = { projects: [], suggestions: [] };
    state.tasks = [];
  });

  afterEach(() => {
    // The rows that go are kept for the fold that takes them away, which has a timer of its own (row-memory.ts): that is no count.
    forgetRows();
    vi.runOnlyPendingTimers();
    // Nothing runs at rest, whatever rolled.
    expect(frames, "frames asked for").not.toHaveBeenCalled();
    expect(vi.getTimerCount(), "timers left running").toBe(0);
    vi.useRealTimers();
    vi.unstubAllGlobals();
    setLang("en");
    state.inventory = null;
    state.doctor = emptyDoctor();
    state.projects = null;
    state.notices = emptyNotices();
  });

  describe("the button that lists all of the notices that are new", () => {
    it("is named by the whole label, with the number rolled among the words that are seen, in either language", () => {
      withNotices(...newOnes(7));
      expect(button("findingsAll")).toContain('<span class="countspoken">Show all 7 new</span><span aria-hidden="true">Show all <span class="countnum" 7></span> new</span>');
      setLang("zh");
      expect(button("findingsAll")).toContain('<span class="countspoken">显示全部 7 项未读</span><span aria-hidden="true">显示全部 <span class="countnum" 7></span> 项未读</span>');
    });

    it("rolls the number as the notices are marked as read, in the one element that the page keeps", () => {
      withNotices(...newOnes(7));
      const [host] = draw();
      expect(numbersIn(overviewPage())).toEqual(["7"]);
      expect(spokenOf(host)).toBe("7");
      expect(rolls(host)).toBe(false);
      withNotices(...newOnes(6));
      expect(draw()[0]).toBe(host);
      expect(spokenOf(host)).toBe("6");
      expect(placesOf(host)).toEqual([{ digit: "6", rolling: true, going: "7" }]);
    });

    // The roll is held to its frames, a screen of 60 Hz at a time (count-fake.ts): the places that change set off from the right, the old digit goes
    // out and fades as the new one comes in, and once it has been the new number is what shows and is said, with nothing that plays and no clip.
    it.each<[from: number, to: number]>([
      [7, 6],
      [9, 10],
      [10, 9],
      [99, 100],
    ])("rolls the number from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
      withNotices(...newOnes(from));
      const [host] = draw();
      withNotices(...newOnes(to));
      expect(draw()[0]).toBe(host);
      expectRollFrameByFrame(host, String(from), String(to));
      expect(button("findingsAll")).toContain(`<span class="countspoken">Show all ${to} new</span>`);
    });

    it("has no number where the five that are shown are all that is new, nor where all of them are listed, which says it in words", () => {
      withNotices(...newOnes(5));
      expect(drawn(overviewPage())).not.toContain('id="findingsAll"');
      expect(numbersIn(overviewPage())).toEqual([]);
      withNotices(...newOnes(7));
      (bound(overviewPage(), 'id="findingsAll"', "@click=") as () => void)();
      expect(button("findingsAll")).toContain("Show fewer");
      expect(numbersIn(overviewPage())).toEqual([]);
    });

    it("plays nothing where the page is drawn again with the same notices", () => {
      withNotices(...newOnes(7));
      const [host] = draw();
      draw();
      draw();
      expect(rolls(host)).toBe(false);
      expect(host.animations).toHaveLength(0);
    });

    it("is the new number at once for a person who asks for less motion", () => {
      withNotices(...newOnes(8));
      const [host] = draw();
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      withNotices(...newOnes(7));
      draw();
      expect(spokenOf(host)).toBe("7");
      expect(placesOf(host)).toEqual([{ digit: "7", rolling: false, going: "" }]);
      expect(host.animations).toHaveLength(0);
      expectInPlaceAtOnce(host, "7");
    });
  });

  describe("the line that says what was read and still needs attention", () => {
    const readOnes = (n: number) => newOnes(n).map((notice) => asRead(notice));
    /** The line, as the page draws it: the words whole, then those with the number in a counter. */
    const drawnLine = (before: string, n: number, after: string) =>
      `<span class="countspoken">${before}${n}${after}</span><span aria-hidden="true">${before}<span class="countnum" ${n}></span>${after}</span>`;

    it("is named by the whole line, with the number rolled among the words, in either language, for one and for many", () => {
      withNotices(...readOnes(1));
      expect(flat(overviewPage())).toContain(drawnLine("Nothing new. ", 1, " notice that you marked as read still needs attention."));
      withNotices(...readOnes(2));
      expect(flat(overviewPage())).toContain(drawnLine("Nothing new. ", 2, " notices that you marked as read still need attention."));
      setLang("zh");
      expect(flat(overviewPage())).toContain(drawnLine("没有新事项。你标为已读的 ", 2, " 项仍需处理。"));
    });

    it.each<[from: number, to: number]>([
      [1, 2],
      [2, 1],
      [9, 10],
      [10, 9],
    ])("rolls the number from %i to %i frame after frame, in the one element that the page keeps", (from, to) => {
      withNotices(...readOnes(from));
      const [host] = draw();
      expect(spokenOf(host)).toBe(String(from));
      expect(rolls(host)).toBe(false);
      withNotices(...readOnes(to));
      expect(draw()[0]).toBe(host);
      expectRollFrameByFrame(host, String(from), String(to));
    });

    it("says that nothing needs attention, with no number, where nothing was read", () => {
      withNotices();
      expect(flat(overviewPage())).toContain("Nothing needs attention.");
      expect(numbersIn(overviewPage())).toEqual([]);
    });
  });

  describe("the button that folds the ignored findings", () => {
    it("is named by the whole label, with the number rolled among the words that are seen, in either language, for one and for many", () => {
      ignoring(1);
      expect(button("ignoredToggle")).toContain('<span class="countspoken">1 ignored finding</span><span aria-hidden="true"><span class="countnum" 1></span> ignored finding</span>');
      ignoring(2);
      expect(button("ignoredToggle")).toContain('<span class="countspoken">2 ignored findings</span><span aria-hidden="true"><span class="countnum" 2></span> ignored findings</span>');
      setLang("zh");
      expect(button("ignoredToggle")).toContain('<span class="countspoken">已忽略 2 项</span><span aria-hidden="true">已忽略 <span class="countnum" 2></span> 项</span>');
    });

    it("rolls the number as a finding is ignored and taken back, in the one element that the page keeps", () => {
      ignoring(1);
      const [host] = draw();
      expect(spokenOf(host)).toBe("1");
      ignoring(2);
      expect(draw()[0]).toBe(host);
      expect(spokenOf(host)).toBe("2");
      expect(placesOf(host)).toEqual([{ digit: "2", rolling: true, going: "1" }]);
    });

    it.each<[from: number, to: number]>([
      [1, 2],
      [9, 10],
      [10, 9],
      [2, 1],
    ])("rolls the number from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
      ignoring(from);
      const [host] = draw();
      ignoring(to);
      expect(draw()[0]).toBe(host);
      expectRollFrameByFrame(host, String(from), String(to));
      expect(button("ignoredToggle")).toContain(`<span class="countspoken">${to} ignored ${to === 1 ? "finding" : "findings"}</span>`);
    });

    it("is no button, and has no number, where nothing is ignored", () => {
      expect(drawn(overviewPage())).not.toContain('id="ignoredToggle"');
      expect(numbersIn(overviewPage())).toEqual([]);
    });

    it("is the new number at once for a person who asks for less motion", () => {
      ignoring(1);
      const [host] = draw();
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      ignoring(2);
      draw();
      expect(placesOf(host)).toEqual([{ digit: "2", rolling: false, going: "" }]);
      expect(host.animations).toHaveLength(0);
      expectInPlaceAtOnce(host, "2");
    });
  });

  it("rolls each of the two numbers by itself where both are on the page", () => {
    withNotices(...newOnes(7));
    ignoring(2);
    const [all, ignored] = draw();
    expect([spokenOf(all), spokenOf(ignored)]).toEqual(["7", "2"]);
    ignoring(3);
    draw();
    expect(rolls(ignored)).toBe(true);
    expect(rolls(all)).toBe(false);
    expect(all.animations).toHaveLength(0);
  });
});

// What the overview does once it is drawn is the page's own (overview-motion.ts); here is only what the template gives it to work on.
describe("the overview that comes alive once it is drawn", () => {
  const flat = (part: unknown) => drawn(part).replace(/\s+/g, " ");

  beforeEach(() => {
    vi.mocked(afterOverview).mockClear();
    vi.stubGlobal("window", { setTimeout: vi.fn() });
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    inventoryOf("ready");
    forgetRows();
  });
  afterEach(() => vi.unstubAllGlobals());

  it("draws the refresh icon with no class that turns it, as the work runs and as it does not: the icon turns by an animation that the page plays", () => {
    const icon = /id="overviewRefresh"[^>]*> <svg class=ic aria-hidden="true">/;
    expect(flat(overviewPage())).toMatch(icon);
    refreshButton(overviewPage())!();
    const working = flat(overviewPage());
    expect(working).toMatch(icon);
    expect(working).not.toContain("spin");
  });

  it("asks the page to come alive once for each drawing, the first after the page is shown being the one that brings its parts in, and with whether the work runs", async () => {
    overviewPage();
    overviewPage();
    await Promise.resolve();
    expect(vi.mocked(afterOverview).mock.calls.map(([drawn]) => drawn)).toEqual([
      { first: true, spinning: false },
      { first: false, spinning: false },
    ]);
    // The page is left and shown again: the first drawing is a first one again. A press of refresh starts the work, which the next drawing says.
    forgetRows();
    vi.mocked(afterOverview).mockClear();
    refreshButton(overviewPage())!();
    overviewPage();
    await Promise.resolve();
    expect(vi.mocked(afterOverview).mock.calls.map(([drawn]) => drawn)).toEqual([
      { first: true, spinning: false },
      { first: false, spinning: true },
    ]);
  });

  it("holds what is in use in the place of its view, as a list where there is no map, with the list that it was", () => {
    const markup = flat(overviewPage());
    expect(markup).toMatch(/<div class="views"><div class=viewslot data-slot=list \?inert=false aria-hidden=>[\s\S]*id="inUseList"/);
    expect(markup).not.toContain("data-slot=map");
    expect(markup).not.toContain("leaving");
  });
});
