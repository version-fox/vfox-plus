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
import type { Notice, Project } from "./api";
import { api } from "./api";
import { Counters, expectInPlaceAtOnce, expectRollFrameByFrame, numbersIn, placesOf, rolls, shownOf, spokenOf } from "./count-fake";
import { allBound, bound, drawn } from "./fake-page";
import { loadDoctor, loadSystem } from "./data";
import { openFinding } from "./findings";
import { setLang } from "./i18n";
import { adjacent, foldResolved, giveFocusBack, landing, markAllButton, markButton, noticeRow, noticesPage, reconcileNotices } from "./notices";
import { markAllRead, markNotices } from "./notices-actions";
import { absent, answerOf, asRead, asResolved, found, NOW, project, system } from "./notice-fixtures";
import { afterNotices } from "./overview-motion";
import { openProject } from "./project-actions";
import { navigate } from "./router";
import { forgetRows } from "./row-memory";
import { emptyNotices, forgetEnvironmentData, state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn() }));
vi.mock("./notices-actions", () => ({ markNotices: vi.fn(), markAllRead: vi.fn(), onUndone: vi.fn() }));
vi.mock("./project-actions", () => ({ openProject: vi.fn(), installMissing: vi.fn(), installing: vi.fn(() => false) }));
vi.mock("./router", () => ({ navigate: vi.fn(), goBack: vi.fn() }));
// What has the badge of an empty page follow what touches it needs the page: the test sees that it was asked.
vi.mock("./overview-motion", async (original) => ({ ...(await original<typeof import("./overview-motion")>()), afterNotices: vi.fn() }));
vi.mock("./findings", async (original) => ({ ...(await original<typeof import("./findings")>()), openFinding: vi.fn(), fixFinding: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadDoctor: vi.fn(), loadSystem: vi.fn() }));

/** What a template says, on one line. */
const flat = (part: unknown) => drawn(part).replace(/\s+/g, " ");

// A project of the page, with a tool that installing puts right.
const listed = (name: string, installable = true): Project =>
  ({
    path: "/work/" + name,
    name,
    source: "added",
    loading: false,
    file: true,
    missing: 1,
    // A version that is a path is one that vfox may not be asked to install: nothing that the page offers puts it right.
    tools: [{ sdk: "nodejs", required: "22", plugin: true, ...(installable ? {} : { refused: "path" }) }],
  }) as Project;

const still = () => vi.stubGlobal("matchMedia", () => ({ matches: true }));

beforeEach(() => {
  still();
  state.environment = "local";
  forgetEnvironmentData();
  state.projects = { projects: [listed("shop")], suggestions: [] };
  state.route = { page: "overview" };
  forgetRows();
  vi.mocked(markNotices).mockClear();
  vi.mocked(markAllRead).mockClear();
  vi.mocked(navigate).mockClear();
  vi.mocked(openProject).mockClear();
  vi.mocked(openFinding).mockClear();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  setLang("en");
  state.projects = null;
});

describe("the row of a notice on the overview", () => {
  it("offers to install what a project misses, and marking it as read, which is named for the project", () => {
    const row = flat(noticeRow(project("shop"), "overview", NOW));
    expect(row).toContain("shop: 1 version is missing");
    expect(row).toContain("<span>nodejs 22</span>");
    expect(row).toContain('data-fill @click=>Install</button>');
    expect(row).toContain("data-project=/work/shop");
    expect(row).toContain('aria-label=Mark shop as read title=Mark as read');
    expect(row).toContain("#i-mark-email-read");
    // A press on the row opens the project, whose page it grows into.
    expect(row).toContain("?data-container=true");
    expect(row).not.toContain(" quiet");
    // The title of a new notice of a fault is emphasized.
    expect(row).toContain("?data-strong=true");
  });

  it("emphasizes no title that says no fault or that was read, as the desktop", () => {
    for (const quiet of [system(), found({ severity: "info" }), asRead(project("shop")), asResolved(found())])
      expect(flat(noticeRow(quiet, "page", NOW)), quiet.id + " " + quiet.state).toContain("?data-strong=false");
  });

  it("shows where a project is open to be pressed where installing puts nothing right, with no button for it", () => {
    state.projects = { projects: [listed("shop", false)], suggestions: [] };
    const row = flat(noticeRow(project("shop"), "overview", NOW));
    expect(row).not.toContain("data-fill");
    expect(row).toContain("#i-chevron-right");
    expect(row).toContain("data-mark=project:/work/shop");
  });

  it("is not pressable where the project was removed from the page, and offers nothing for it", () => {
    state.projects = { projects: [], suggestions: [] };
    const row = flat(noticeRow(project("shop"), "overview", NOW));
    expect(row).not.toContain("rowopen");
    expect(row).not.toContain("data-fill");
    expect(row).not.toContain("#i-chevron-right");
  });

  it("has the SDKs of the system open their page, with the button that the page has had", () => {
    const row = flat(noticeRow(system(3), "overview", NOW));
    expect(row).toContain("3 SDKs not managed by vfox");
    expect(row).toContain('?data-system=true');
    expect(row).toContain('id="systemView"');
    expect(row).toContain(">View</button>");
    expect(row).toContain("#i-travel-explore");
    (allBound(noticeRow(system(3), "overview", NOW), 'id="systemView"', "@click=")[0] as () => void)();
    expect(navigate).toHaveBeenCalledWith({ page: "system" });
  });

  it("shows how bad a finding is, and what the application can do about it, with the avatar of its plugin", () => {
    const row = flat(noticeRow(found(), "overview", NOW));
    expect(row).toContain("data-finding=sdk.drift");
    expect(row).toContain("flutter@3.47.7 changed");
    expect(row).toContain("<span>Warning</span>");
    expect(row).toContain("data-fix=flutter");
    expect(row).toContain(">Reinstall</button>");
    expect(row).toContain("<span>Fl</span>");
    expect(row).toContain("aria-label=flutter@3.47.7 changed, Warning");
  });

  // The first advice of vfox was drawn whole, in rows of several lines, where the desktop shows its start on one.
  it("shows the start of what vfox suggests on one line, and says how bad the finding is in the row's name", () => {
    const hint = "Something modified the SDK in place, for example a self-update command.";
    const row = flat(noticeRow(found({ hints: [hint] }), "overview", NOW));
    expect(row).toContain('class="muted t-body excerpt" data-vfox>' + hint + "</span>");
    expect(row).not.toContain("<span>Warning · ");
    expect(row).toContain("aria-label=flutter@3.47.7 changed, Warning · " + hint);
  });

  it("has no button for a finding that the application can do nothing about, and an icon where it is about no plugin", () => {
    const row = flat(noticeRow(found({ id: "path.shadowed", sdk: "", version: "", action: "none", message: "another node comes first" }), "overview", NOW));
    expect(row).not.toContain("data-fix");
    expect(row).toContain("#i-health-and-safety");
    expect(row).toContain("another node comes first");
  });

  it("says its words in the language of the page", () => {
    setLang("zh");
    const row = flat(noticeRow(project("shop", [["nodejs", "22"], ["golang", "1.27.0"]]), "overview", NOW));
    expect(row).toContain("shop 缺少 2 个版本");
    expect(row).toContain("nodejs 22、golang 1.27.0");
    expect(row).toContain(">补齐</button>");
    expect(row).toContain("aria-label=将 shop 标为已读 title=标为已读");
  });

  it("opens what it is about: the project, the page of the SDKs of the system, the details of the finding", () => {
    const click = (notice: Notice) => bound(noticeRow(notice, "overview", NOW), 'class="rowopen"', "@click=") as (event: unknown) => void;
    const from = { id: "row" };
    click(project("shop"))({ currentTarget: from });
    expect(openProject).toHaveBeenCalledWith("/work/shop", from);
    click(system())({ currentTarget: from });
    expect(navigate).toHaveBeenCalledWith({ page: "system" });
    const one = found();
    click(one)({ currentTarget: from });
    expect(openFinding).toHaveBeenCalledWith(one.finding);
  });
});

// The rows of what needs attention looked alike, and nothing told an error from a word at a glance.
// The line under the title shortens the versions that are missing (`nodejs 22, maven 3.9.16, go 1.27 +3`), but the name that assistive
// technology reads of the row names every one of them, as the desktop does.
describe("the name of the row of the versions that are missing", () => {
  const six: [string, string][] = [["nodejs", "22"], ["maven", "3.9.16"], ["go", "1.27"], ["java", "21"], ["zig", "0.16"], ["rust", "1.90"]];

  it("names every version that a project misses, where the line under the title counts the rest", () => {
    const row = flat(noticeRow(project("shop", six), "overview", NOW));
    expect(row).toContain("<span>nodejs 22, maven 3.9.16, go 1.27 +3</span>");
    expect(row).toContain("aria-label=shop: 6 versions are missing, nodejs 22, maven 3.9.16, go 1.27, java 21, zig 0.16, rust 1.90");
    expect(row).not.toContain("+3,");
  });

  it("names every global version that is not installed, in Chinese with the separator of the language", () => {
    const row = flat(noticeRow(absent(six), "overview", NOW));
    expect(row).toContain("aria-label=6 global versions are not installed, nodejs 22, maven 3.9.16, go 1.27, java 21, zig 0.16, rust 1.90");
    setLang("zh");
    const zh = flat(noticeRow(project("shop", six), "overview", NOW));
    expect(zh).toContain("aria-label=shop 缺少 6 个版本, nodejs 22、maven 3.9.16、go 1.27、java 21、zig 0.16、rust 1.90");
  });
});

describe("how bad a notice is", () => {
  const rowOf = (notice: Notice, place: "overview" | "page" = "overview") => flat(noticeRow(notice, place, NOW));

  it("puts what is wrong in the colours of errors, and badges what leads each row with its severity", () => {
    expect(rowOf(project("shop"))).toContain("?data-wrong=true");
    expect(rowOf(project("shop"))).toContain("sevbadge error");
    expect(rowOf(found({ severity: "warn" }))).toContain("sevbadge warn");
    expect(rowOf(found({ severity: "warn" }))).toContain("?data-wrong=false");
    expect(rowOf(found({ severity: "info" }))).toContain("sevbadge info");
    // The SDKs of the system are no fault: their icon says what they are.
    expect(rowOf(system())).not.toContain("sevbadge");
  });

  it("is quieter once it was read, and shows what was put right once it is resolved", () => {
    expect(rowOf(asRead(project("shop")), "page")).toContain("?data-wrong=false");
    expect(rowOf(asRead(project("shop")), "page")).toContain("sevbadge error");
    expect(rowOf(asResolved(project("shop")), "page")).toContain("sevbadge resolved");
    expect(rowOf(asResolved(system()), "page")).toContain("sevbadge resolved");
  });
});

// vfox 1.1.1 says which versions the global settings ask for and that are not installed, which the pages did not show.
describe("the row of the global versions that are not installed", () => {
  beforeEach(() => {
    state.inventory = { vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [{ Name: "nodejs", Versions: [], HasCurrent: false, Current: "" }] }, registry: { value: [] }, config: { value: [] } };
    state.tasks = [];
    // A press of a row grows it into the page that it opens, which asks what an element is.
    vi.stubGlobal("Element", class {});
  });

  it("says how many are, which, and what that means, with the badge of a warning and the button that installs them", async () => {
    const row = flat(noticeRow(absent([["nodejs", "22"], ["maven", "3.9.16"]]), "overview", NOW, true));
    expect(row).toContain("2 global versions are not installed");
    expect(row).toContain("<span>nodejs 22, maven 3.9.16</span>");
    expect(row).toContain("New terminals have no version of these SDKs.");
    expect(row).toContain("#i-deployed-code-alert");
    expect(row).toContain("sevbadge warn");
    expect(row).toContain('class="btn primary" data-install-missing');
    vi.mocked(api).mockResolvedValue([]);
    (bound(noticeRow(absent([["nodejs", "22"], ["maven", "3.9.16"]]), "overview", NOW), "data-install-missing", "@click=") as () => void)();
    const asked = () => vi.mocked(api).mock.calls.filter(([, opts]) => opts?.method === "POST").map(([, opts]) => opts?.body);
    await vi.waitFor(() =>
      expect(asked()).toEqual([JSON.stringify({ operation: "install", sdk: "nodejs", version: "22" }), JSON.stringify({ operation: "install", sdk: "maven", version: "3.9.16" })]),
    );
  });

  it("opens the plugin of the only one, and the toolchain of several", () => {
    const press = (notice: Notice) => (bound(noticeRow(notice, "overview", NOW), 'class="rowopen"', "@click=") as (event: unknown) => void)({ currentTarget: {} });
    press(absent());
    expect(navigate).toHaveBeenCalledWith({ page: "toolchain", sdk: "nodejs", download: false });
    press(absent([["nodejs", "22"], ["maven", "3.9.16"]]));
    expect(navigate).toHaveBeenLastCalledWith({ page: "toolchain", sdk: null, download: false });
  });

  it("shows that they are installed in the place of the button", () => {
    state.tasks = [{ id: 1, status: "running", operation: "install", sdk: "nodejs", version: "22", environment: "local" }] as typeof state.tasks;
    expect(flat(noticeRow(absent(), "overview", NOW))).not.toContain("data-install-missing");
    state.tasks = [];
  });
});

// A finding that the person does not care about stayed until vfox no longer found it.
describe("ignoring a finding from its row", () => {
  const computer = (features?: string[]) => ({ vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] }, features });
  beforeEach(() => (state.inventory = computer(["ignoreFindings"])));
  afterEach(() => (state.inventory = null));

  // An older vfox+ has no route to ignore a finding: the button of the row failed.
  it("is not offered by a computer that cannot", () => {
    state.inventory = computer();
    for (const place of ["overview", "page"] as const) expect(flat(noticeRow(found(), place, NOW)), place).not.toContain("data-ignore");
  });

  it("is offered on the overview and on the page, while it needs attention", () => {
    for (const place of ["overview", "page"] as const) {
      const row = flat(noticeRow(found(), place, NOW));
      expect(row, place).toContain("data-ignore=finding:sdk.drift:flutter@3.47.7");
      expect(row, place).toContain("aria-label=Ignore flutter@3.47.7 changed");
      expect(row, place).toContain("#i-visibility-off");
    }
    expect(flat(noticeRow(asResolved(found()), "page", NOW))).not.toContain("data-ignore");
    expect(flat(noticeRow(project("shop"), "overview", NOW))).not.toContain("data-ignore");
  });
});

describe("the row of a notice on the page", () => {
  it("says what it is and since when, in two texts of one line, and has the button that marks it as read where it is new", () => {
    const row = flat(noticeRow(project("shop"), "page", NOW));
    expect(row).toContain('<span class="muted t-body"><span>nodejs 22</span> · <span>First seen an hour ago</span></span>');
    expect(row).toContain("aria-label=Mark shop as read");
    // What the overview offers besides is not on the page.
    expect(row).not.toContain("data-fill");
    expect(row).not.toContain("systemView");
    expect(row).not.toContain("data-fix");
  });

  it("has the SDKs of the system say only since when", () => {
    expect(flat(noticeRow(system(), "page", NOW))).toContain('<span class="muted t-body"><span>First seen an hour ago</span></span>');
  });

  it("is quieter where it was read, and has the button that makes it new again", () => {
    const row = flat(noticeRow(asRead(found()), "page", NOW));
    expect(row).toContain("item linkrow notice finding quiet");
    expect(row).toContain("<span>Read a minute ago</span>");
    expect(row).toContain("aria-label=Mark flutter@3.47.7 changed as unread title=Mark as unread");
    expect(row).toContain("#i-mark-email-unread");
  });

  it("is marked as done where it is resolved, with no button, and is pressable only for a project that is still there", () => {
    const resolved = flat(noticeRow(asResolved(project("shop")), "page", NOW));
    expect(resolved).toContain("<span>Resolved 2 days ago</span>");
    expect(resolved).toContain("#i-task-alt");
    expect(resolved).not.toContain("data-mark");
    expect(resolved).toContain("rowopen");
    for (const gone of [asResolved(found()), asResolved(system())]) expect(flat(noticeRow(gone, "page", NOW)), gone.id).not.toContain("rowopen");
    expect(flat(noticeRow(asResolved(project("removed")), "page", NOW))).not.toContain("rowopen");
  });
});

describe("the buttons that mark", () => {
  it("mark the notice that they are in the row of, as read where it is new and as new again where it was read", () => {
    vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null });
    const button = { focus: vi.fn(), closest: () => null } as unknown as HTMLElement;
    const press = (notice: Notice, read: boolean) => (bound(markButton(notice, read), "<button", "@click=") as (event: unknown) => void)({ currentTarget: button });
    press(project("shop"), true);
    expect(markNotices).toHaveBeenLastCalledWith(["project:/work/shop"], true);
    press(asRead(project("shop")), false);
    expect(markNotices).toHaveBeenLastCalledWith(["project:/work/shop"], false);
  });

  it("have every notice that is new marked by the button of the header, and say so for assistive technology", () => {
    vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null });
    const button = markAllButton("noticesMarkAll");
    const markup = flat(button);
    expect(markup).toContain('id=noticesMarkAll aria-label=Mark all as read title=Mark all as read');
    expect(markup).toContain("#i-done-all");
    (bound(button, "<button", "@click=") as (event: unknown) => void)({ currentTarget: { closest: () => null } });
    expect(markAllRead).toHaveBeenCalledTimes(1);
  });
});

// The nodes of the page that the focus moves among, as the pages draw them: each row of a list, with its button.
function listOf(...names: string[]) {
  const make = (name: string, leaving = false) => ({ name, leaving, focus: vi.fn(), matches: () => true, tabIndex: 0 }) as unknown as HTMLElement & { name: string };
  const marks = names.map((name) => make(name));
  const scope = { querySelectorAll: () => marks };
  const inside = (mark: HTMLElement) => Object.assign(mark, { closest: (selector: string) => (/attention|noticesPage/.test(selector) ? scope : null) });
  marks.forEach(inside);
  return marks;
}

describe("where the focus goes as a notice leaves", () => {
  it("is the button of the next, else of the one before, and else the title of the section", () => {
    const heading = { focus: vi.fn(), matches: () => false, tabIndex: 0 };
    vi.stubGlobal("document", { getElementById: (id: string) => (id === "h-attention" ? heading : null), querySelector: () => null });
    const marks = listOf("a", "b", "c");
    expect(landing(marks[0])).toBe(marks[1]);
    expect(landing(marks[1])).toBe(marks[2]);
    expect(landing(marks[2])).toBe(marks[1]);
    const only = listOf("a");
    expect(landing(only[0])).toBe(heading);
  });

  it("is the title of the page where the notice is on the page of the notices, and nothing without a title", () => {
    const title = { focus: vi.fn() };
    vi.stubGlobal("document", { getElementById: () => null, querySelector: (selector: string) => (selector.includes(".pagetitle") ? title : null) });
    const [only] = listOf("a");
    Object.assign(only, { closest: (selector: string) => (/noticesPage/.test(selector) ? { querySelectorAll: () => [only] } : null) });
    expect(landing(only)).toBe(title);
    vi.stubGlobal("document", { getElementById: () => null, querySelector: () => null });
    expect(landing(only)).toBeNull();
  });

  it("is told by the neighbours of an item, and none for one that is not among them", () => {
    expect(adjacent(["a", "b", "c"], "b")).toBe("c");
    expect(adjacent(["a", "b", "c"], "c")).toBe("b");
    expect(adjacent(["a"], "a")).toBeNull();
    expect(adjacent(["a", "b"], "x")).toBeNull();
  });

  it("is given to the next button as a mark is pressed, before the page is drawn again, and a title takes it for what is no stop of the Tab key", () => {
    const heading = { focus: vi.fn(), matches: () => false, tabIndex: 0 };
    vi.stubGlobal("document", { getElementById: () => heading, querySelector: () => null });
    const [a, b] = listOf("a", "b");
    (bound(markButton(project("shop"), true), "<button", "@click=") as (event: unknown) => void)({ currentTarget: a });
    expect(b.focus).toHaveBeenCalledWith({ preventScroll: true });
    expect(a.focus).not.toHaveBeenCalled();
    // The last of them: the title, which is made a target of the focus first.
    (bound(markAllButton("noticesMarkAll"), "<button", "@click=") as (event: unknown) => void)({ currentTarget: a });
    expect(heading.tabIndex).toBe(-1);
    expect(heading.focus).toHaveBeenCalledWith({ preventScroll: true });
  });

  it("goes back, after an undo, to the first notice that came back, and to the title where they leave again", () => {
    const heading = { focus: vi.fn(), matches: () => false, tabIndex: 0 };
    const buttons: Record<string, { focus: ReturnType<typeof vi.fn>; matches: () => boolean }> = {};
    const query = vi.fn((selector: string) => {
      if (selector.includes("h-attention")) return heading;
      const named = /data-mark="(.*)"\]$/.exec(selector)?.[1];
      return named ? (buttons[named.replace(/\\(["\\])/g, "$1")] ?? null) : null;
    });
    vi.stubGlobal("document", { querySelector: query });
    buttons["project:/work/a"] = { focus: vi.fn(), matches: () => true };
    buttons['project:/work/"b"'] = { focus: vi.fn(), matches: () => true };
    giveFocusBack(["project:/work/none", 'project:/work/"b"', "project:/work/a"], false);
    expect(buttons['project:/work/"b"'].focus).toHaveBeenCalledWith({ preventScroll: true });
    expect(buttons["project:/work/a"].focus).not.toHaveBeenCalled();
    giveFocusBack(["project:/work/a"], true);
    expect(heading.focus).toHaveBeenCalledTimes(1);
    // None of them there: the title.
    giveFocusBack(["project:/work/none"], false);
    expect(heading.focus).toHaveBeenCalledTimes(2);
    // Only the page that is shown is looked at: the rows of the others are still in the document, with buttons of the same names.
    expect(query.mock.calls.map(([selector]) => selector).filter((selector) => !selector.startsWith("#pages > .page.active"))).toEqual([]);
  });
});

describe("the page of the notices", () => {
  const withNotices = (...notices: Notice[]) => {
    state.notices.confirmed = answerOf(notices);
  };
  const page = () => flat(noticesPage());

  it("has a title and a line under it, a back button, and no button that marks while nothing is new", () => {
    withNotices(asRead(project("shop")));
    const markup = page();
    expect(markup).toContain('<h1 class="pagetitle">Notices</h1>');
    expect(markup).toContain("What needed your attention, and what became of it.");
    expect(markup).toContain("id=noticesBack");
    expect(markup).not.toContain("noticesPageMarkAll");
  });

  it("has the button that marks every notice as read while one is new", () => {
    withNotices(project("shop"));
    expect(page()).toContain("id=noticesPageMarkAll aria-label=Mark all as read");
  });

  it("groups the notices by where they stand, in this order, with the number of each and how a notice gets into it", () => {
    withNotices(project("a"), project("b"), asRead(system()), asResolved(found()));
    const markup = page();
    const at = ["New · 2", "Read · 1", "Resolved · 1"].map((title) => markup.indexOf(title));
    expect(at.every((index) => index > 0)).toBe(true);
    expect([...at].sort((x, y) => x - y)).toEqual(at);
    expect(markup).toContain("You marked these as read. They turn new again when there is news about them.");
    expect(markup).toContain("These no longer need attention. They are kept for 30 days.");
    expect((markup.match(/data-group=/g) ?? []).length).toBe(3);
    expect((markup.match(/data-notice=/g) ?? []).length).toBe(4);
  });

  it("leaves out a group that has none, and has no note for the notices that are new", () => {
    withNotices(project("a"));
    const markup = page();
    expect(markup).toContain("New · 1");
    expect(markup).not.toContain("Read ·");
    expect(markup).not.toContain("Resolved ·");
    expect(markup).not.toContain('class="muted t-body note"');
  });

  it("folds the resolved ones under their title while another group has notices, and opens them where they are alone", () => {
    withNotices(project("a"), asResolved(found()));
    const folded = page();
    expect(folded).toContain('id="noticesResolvedToggle" aria-expanded=false aria-controls="noticesResolvedList"');
    expect(folded).toContain('class=fold id="noticesResolvedList"');
    expect(folded).toContain("#i-keyboard-arrow-down");
    // The note is folded with them.
    expect(folded.indexOf("They are kept for 30 days")).toBeGreaterThan(folded.indexOf('id="noticesResolvedList"'));
    withNotices(asResolved(found()), asResolved(project("a")));
    const alone = page();
    expect(alone).not.toContain("noticesResolvedToggle");
    expect(alone).not.toContain("fold");
    expect(alone).toContain("Resolved · 2");
    expect(alone).toContain("These no longer need attention");
  });

  // As on the desktop: who opened a resolved finding comes back to its row, which a group that folded again would hide, and
  // another environment, whose notices are others, lists them folded.
  it("opens the resolved ones by a press on their title, and keeps them open as the page is left, until another environment", () => {
    withNotices(project("a"), asResolved(found()));
    const toggle = () => bound(noticesPage(), 'id="noticesResolvedToggle"', "@click=") as () => void;
    toggle()();
    const opened = page();
    expect(opened).toContain('aria-expanded=true');
    expect(opened).toContain('class=fold open id="noticesResolvedList"');
    expect(opened).toContain("#i-keyboard-arrow-up");
    state.route = { page: "overview" };
    reconcileNotices();
    state.route = { page: "notices" };
    expect(page()).toContain('class=fold open id="noticesResolvedList"');
    // The pages come to show another environment.
    foldResolved();
    expect(page()).toContain('class=fold id="noticesResolvedList"');
    toggle()();
    expect(page()).toContain('class=fold open id="noticesResolvedList"');
    toggle()();
    expect(page()).toContain('class=fold id="noticesResolvedList"');
  });

  it("says that the notices are being read, with a loading indicator and not an empty page, until the computer says them", () => {
    state.notices = { ...emptyNotices(), loading: true };
    const markup = page();
    expect(markup).toContain('role="progressbar"');
    expect(markup).not.toContain("Nothing has needed your attention yet");
    expect(markup).not.toContain("data-group");
  });

  it("says that there is none, under an icon, where the computer has none", () => {
    withNotices();
    const markup = page();
    expect(markup).toContain("Nothing has needed your attention yet");
    expect(markup).toContain("#i-notifications");
    expect(markup).not.toContain("data-group");
    // The icon is on the sunny mark that breathes while it is touched (calm.ts): the badge of the page, hidden from assistive technology,
    // over the title, which is all that the page says.
    expect(markup).toContain('<div class="state">');
    // (Each has the turn that it comes in on bound to it, state-motion.test.ts, which `drawn` leaves out and a space stands for.)
    expect(markup).toContain('<span class="calm badge" data-calm=notices-empty data-state=Nothing has needed your attention yet aria-hidden="true" >');
    expect(markup).toContain("<h2 >Nothing has needed your attention yet</h2>");
    setLang("zh");
    expect(page()).toContain("还没有需要你处理的事项");
  });

  it("asks the badge to follow what touches it once the page is drawn, for every drawing of the page, and to wake for the first drawing of a visit", async () => {
    vi.mocked(afterNotices).mockClear();
    // The frame has every list forget what it drew as the page changes: the drawing after that is the page that is shown.
    forgetRows();
    withNotices();
    page();
    page();
    expect(afterNotices).not.toHaveBeenCalled();
    await Promise.resolve();
    expect(afterNotices).toHaveBeenCalledTimes(2);
    expect(vi.mocked(afterNotices).mock.calls).toEqual([
      [undefined, true],
      [undefined, false],
    ]);
    // Shown again: the first drawing of that visit wakes the badge again.
    vi.mocked(afterNotices).mockClear();
    forgetRows();
    page();
    await Promise.resolve();
    expect(vi.mocked(afterNotices).mock.calls).toEqual([[undefined, true]]);
  });

  it("says that the computer could not give them, with what it said and a button that asks again", () => {
    state.notices = { ...emptyNotices(), error: "The notices are broken." };
    const markup = page();
    expect(markup).toContain("Could not load the notices.");
    expect(markup).toContain("The notices are broken.");
    expect(markup).toContain('id="noticesRetry" ?disabled=false');
    expect(markup).toContain(">Retry</button>");
    expect(markup).toContain("state err");
    // It asks once at a time: the button waits for the answer to the last time.
    state.notices.loading = true;
    expect(page()).toContain('id="noticesRetry" ?disabled=true');
  });

  it("says that the computer is old, which has no notices, and lists none", () => {
    state.notices = { ...emptyNotices(), old: true };
    const markup = page();
    expect(markup).toContain("Update vfox+ on the computer to see its notices here.");
    expect(markup).not.toContain("data-group");
    setLang("zh");
    expect(page()).toContain("在电脑上更新 vfox+ 后，才能在这里查看它的通知。");
  });

  it("shows a mark that waits for the computer as done, so that the notice has moved to the group that it is going to", () => {
    withNotices(project("a"), project("b"));
    state.notices.marks.push({ ids: ["project:/work/a"], read: true, at: new Date(NOW).toISOString() });
    const markup = page();
    expect(markup).toContain("New · 1");
    expect(markup).toContain("Read · 1");
  });
});

describe("the rows of the page that go and come", () => {
  const timers: (() => void)[] = [];
  beforeEach(() => {
    timers.length = 0;
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    vi.stubGlobal("window", { setTimeout: (run: () => void) => timers.push(run), clearTimeout: () => {} });
    vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: (name: string) => (name === "--sp-default-spatial-t" ? "487ms" : "") }));
    vi.stubGlobal("document", { documentElement: {} });
    state.notices.confirmed = answerOf([project("a"), project("b"), asRead(project("old"))]);
    forgetRows();
    flat(noticesPage());
  });

  it("fold away where a notice is marked, and grow where it goes to, while the others stay", () => {
    state.notices.marks.push({ ids: ["project:/work/a"], read: true, at: new Date(NOW).toISOString() });
    const markup = page();
    // It is still in the group that it left, folding, and cannot be reached; it has come into the group that it went to, growing.
    expect(markup).toMatch(/class=nrow leaving \?inert=true aria-hidden=true><div class="nclip"><div class=item linkrow notice data-notice=project:\/work\/a /);
    expect(markup).toMatch(/class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><div class=item linkrow notice quiet data-notice=project:\/work\/a /);
    expect(markup).toMatch(/class=nrow \?inert=false aria-hidden=><div class="nclip"><div class=item linkrow notice data-notice=project:\/work\/b /);
    expect(markup).toContain("New · 1");
  });

  it("are gone once the time of the fold is over, and the page is drawn again for it", () => {
    state.notices.marks.push({ ids: ["project:/work/a"], read: true, at: new Date(NOW).toISOString() });
    page();
    expect(timers).toHaveLength(1);
    timers[0]();
    const after = page();
    expect(after).not.toContain("leaving");
    expect((after.match(/data-notice=project:\/work\/a /g) ?? []).length).toBe(1);
  });

  it("fold the group away as a whole where its last notice goes, and have the group that it goes to grow where there was none", () => {
    state.notices.confirmed = answerOf([project("a")]);
    forgetRows();
    page();
    state.notices.marks.push({ ids: ["project:/work/a"], read: true, at: new Date(NOW).toISOString() });
    const markup = page();
    expect(markup).toMatch(/class=nrow ngroup leaving \?inert=true aria-hidden=true>.*data-group=new/);
    expect(markup).toMatch(/class=nrow ngroup arriving \?inert=false aria-hidden=>.*data-group=read/);
    // The title of the group that goes still says what it said.
    expect(markup).toContain("New · 1");
  });

  it("is drawn plainly, in place, for a person who asks for less motion", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    state.notices.marks.push({ ids: ["project:/work/a"], read: true, at: new Date(NOW).toISOString() });
    const markup = page();
    expect(markup).not.toContain("leaving");
    expect(markup).not.toContain("arriving");
    expect(timers).toHaveLength(0);
  });

  const page = () => flat(noticesPage());
});

describe("what the notices are made of", () => {
  beforeEach(() => {
    vi.stubGlobal("window", { setTimeout: vi.fn(), clearTimeout: vi.fn() });
    state.inventory = { vfox: { availability: "ready", version: "1.1.0" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] } };
    vi.mocked(loadDoctor).mockClear();
    vi.mocked(loadSystem).mockClear();
  });
  afterEach(() => {
    state.inventory = null;
  });

  // The computer makes the notices of what the pages load, so a page of the notices that is opened first asks for it.
  it("is asked for by the page of the notices, and by no other", () => {
    state.route = { page: "tasks" };
    reconcileNotices();
    expect(loadDoctor).not.toHaveBeenCalled();
    expect(loadSystem).not.toHaveBeenCalled();
    state.route = { page: "notices" };
    reconcileNotices();
    expect(loadDoctor).toHaveBeenCalledTimes(1);
    expect(loadSystem).toHaveBeenCalledTimes(1);
  });
});

describe("the times of the page", () => {
  const timers: { run: () => void; wait: number }[] = [];
  const cleared = vi.fn();
  beforeEach(() => {
    timers.length = 0;
    cleared.mockClear();
    vi.stubGlobal("window", { setTimeout: (run: () => void, wait: number) => timers.push({ run, wait }), clearTimeout: cleared });
    vi.useFakeTimers({ now: NOW, toFake: ["Date"] });
    state.route = { page: "notices" };
    reconcileNotices();
    timers.length = 0;
    state.route = { page: "overview" };
    reconcileNotices();
    timers.length = 0;
    cleared.mockClear();
  });

  const at = (seconds: number) => project("a", [["nodejs", "22"]], { first: new Date(NOW - seconds * 1000).toISOString() });

  it("are drawn again when the next of them would say something else, by one timer for the page", () => {
    state.notices.confirmed = answerOf([at(20), at(3000), at(600)]);
    state.route = { page: "notices" };
    reconcileNotices();
    reconcileNotices();
    reconcileNotices();
    expect(timers.map((timer) => timer.wait)).toEqual([40_000]);
  });

  it("are drawn again at least every minute, and not more often than a second", () => {
    state.route = { page: "notices" };
    state.notices.confirmed = answerOf([{ ...at(0), first: new Date(NOW - 7 * 60 * 60 * 1000).toISOString() }]);
    reconcileNotices();
    expect(timers.map((timer) => timer.wait)).toEqual([60_000]);
    timers.length = 0;
    // The timer is spent, and the page asks again as it is drawn: it is drawn once the time is up.
    state.notices.confirmed = answerOf([at(59.5)]);
    reconcileNotices();
    state.route = { page: "overview" };
    reconcileNotices();
    timers.length = 0;
    state.route = { page: "notices" };
    reconcileNotices();
    expect(timers.map((timer) => timer.wait)).toEqual([1_000]);
  });

  it("arm again after the page is drawn for them, and are none while the page has nothing to say how long ago of", () => {
    state.route = { page: "notices" };
    state.notices.confirmed = answerOf([]);
    reconcileNotices();
    expect(timers).toEqual([]);
    state.notices.confirmed = answerOf([at(10)]);
    reconcileNotices();
    expect(timers).toHaveLength(1);
    timers[0].run();
    reconcileNotices();
    expect(timers).toHaveLength(2);
  });

  it("stop with the page, which leaves no timer running", () => {
    state.route = { page: "notices" };
    state.notices.confirmed = answerOf([at(10)]);
    reconcileNotices();
    state.route = { page: "overview" };
    reconcileNotices();
    expect(cleared).toHaveBeenCalledTimes(1);
    reconcileNotices();
    expect(cleared).toHaveBeenCalledTimes(1);
  });
});

// The number in the title of a group of the page ("New · 2") and the number in the title of the notice of the SDKs of the system ("3 SDKs not
// managed by vfox") are counts that change while the page is looked at: as notices come into a group and leave it, and as the SDKs are linked. Each says
// its words whole for assistive technology, in a text that is not seen, and rolls its number among the words that are seen (count-text.ts), as the
// desktop's headings and rows do. The page has no DOM here: the template is read, and the counters are those of motion.ts on fake elements that the
// test keeps, one for each place, as lit-html keeps the nodes of a template that it renders again.
describe("the numbers of the page of the notices", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  const withNotices = (...notices: Notice[]) => {
    state.notices.confirmed = answerOf(notices);
  };
  /** `count` notices of projects that miss a version, each of a name of its own. */
  const projects = (count: number, make: (name: string) => Notice = project) => Array.from({ length: count }, (_, at) => make("p" + at));
  const draw = () => counters.draw(noticesPage());
  const page = () => flat(noticesPage());
  /** What a counter says, as the words that name it whole and the words that are seen around its number. */
  const words = (whole: string, before: string, number: number | string, after = "") =>
    `<span class="countspoken">${whole}</span><span aria-hidden="true">${before}<span class="countnum" ${number}></span>${after}</span>`;

  beforeEach(() => {
    vi.useFakeTimers();
    frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    counters = new Counters();
  });

  afterEach(() => {
    // The rows and the groups that go are kept for the fold that takes them away, which has a timer of its own (row-memory.ts): that is no count.
    forgetRows();
    vi.runOnlyPendingTimers();
    // Nothing runs at rest, whatever rolled.
    expect(frames, "frames asked for").not.toHaveBeenCalled();
    expect(vi.getTimerCount(), "timers left running").toBe(0);
  });

  describe("in the titles of the groups", () => {
    it("say their words whole in the heading in a text that is not seen, and have the number rolled among the words that are seen, in either language", () => {
      withNotices(...projects(2), asRead(found()), asResolved(found({ sdk: "java" })));
      const shown = page();
      expect(shown).toContain(`<h2 class="sectionlabel" id=h-notices-new>${words("New · 2", "New · ", 2)}</h2>`);
      expect(shown).toContain(`<h2 class="sectionlabel" id=h-notices-read>${words("Read · 1", "Read · ", 1)}</h2>`);
      // The resolved ones are folded under their title, which is the button that opens them: it is named by the same words, whole.
      expect(shown).toContain(`<span>${words("Resolved · 1", "Resolved · ", 1)}</span>`);
      expect(numbersIn(noticesPage())).toEqual(["2", "1", "1"]);
      setLang("zh");
      const zh = page();
      expect(zh).toContain(`id=h-notices-new>${words("未读 · 2", "未读 · ", 2)}</h2>`);
      expect(zh).toContain(`id=h-notices-read>${words("已读 · 1", "已读 · ", 1)}</h2>`);
      expect(zh).toContain(`<span>${words("已解决 · 1", "已解决 · ", 1)}</span>`);
    });

    it("name the list of their notices by the heading, which is the same heading as before", () => {
      withNotices(...projects(2), asRead(found()));
      const shown = page();
      expect(shown).toContain('aria-labelledby=h-notices-new');
      expect(shown).toContain('aria-labelledby=h-notices-read');
      expect(shown).toContain("id=h-notices-new");
    });

    it("are the heading of the resolved ones, with no button, where they are alone and none is folded", () => {
      withNotices(asResolved(found()), asResolved(found({ sdk: "java" })));
      const shown = page();
      expect(shown).not.toContain("noticesResolvedToggle");
      expect(shown).toContain(`id=h-notices-resolved>${words("Resolved · 2", "Resolved · ", 2)}</h2>`);
    });

    it("have no counter in the group that has none, which has no title", () => {
      withNotices(...projects(2));
      const shown = page();
      expect(shown).not.toContain("h-notices-read");
      expect(numbersIn(noticesPage())).toEqual(["2"]);
    });

    // The roll is held to its frames, a screen of 60 Hz at a time (count-fake.ts): the places that change set off from the right, the old digit goes
    // out and fades as the new one comes in, and once it has been the new number is what shows and is said, with nothing that plays and no clip.
    it.each<[from: number, to: number]>([
      [2, 3],
      [9, 10],
      [10, 9],
      [3, 2],
    ])("roll the number of the notices that are new from %i to %i frame after frame, and rest with the new number and nothing that plays", (from, to) => {
      withNotices(...projects(from));
      const [host] = draw();
      withNotices(...projects(to));
      expect(draw()[0]).toBe(host);
      expectRollFrameByFrame(host, String(from), String(to));
      expect(page()).toContain(`id=h-notices-new>${words(`New · ${to}`, "New · ", to)}</h2>`);
    });

    it("roll the number of the notices that were read, and leave the number of the others where it is", () => {
      withNotices(...projects(4), ...projects(2, (name) => asRead(project(name + "r"))));
      const [fresh, read] = draw();
      expect([spokenOf(fresh), spokenOf(read)]).toEqual(["4", "2"]);
      // One that was read is marked as new again: it leaves the one group and comes into the other.
      withNotices(...projects(5), ...projects(1, (name) => asRead(project(name + "r"))));
      expect(draw()).toEqual([fresh, read]);
      expect(placesOf(fresh)).toEqual([{ digit: "5", rolling: true, going: "4" }]);
      expect(placesOf(read)).toEqual([{ digit: "1", rolling: true, going: "2" }]);
      expectRollFrameByFrame(read, "2", "1");
    });

    it("roll the number of the notices that are resolved, in the title of the button that opens them as in the heading", () => {
      withNotices(project("a"), ...projects(2, (name) => asResolved(project(name + "x"))));
      const [, folded] = draw();
      expect(spokenOf(folded)).toBe("2");
      withNotices(project("a"), ...projects(3, (name) => asResolved(project(name + "x"))));
      expect(draw()[1]).toBe(folded);
      expectRollFrameByFrame(folded, "2", "3");
    });

    it("play nothing where the page is drawn again with the same notices", () => {
      withNotices(...projects(3), asRead(found()));
      const [fresh, read] = draw();
      draw();
      draw();
      expect([rolls(fresh), rolls(read)]).toEqual([false, false]);
      expect([fresh.animations, read.animations]).toEqual([[], []]);
    });

    it("are the new number at once for a person who asks for less motion, with nothing that plays", () => {
      withNotices(...projects(9));
      const [host] = draw();
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      withNotices(...projects(10));
      draw();
      expectInPlaceAtOnce(host, "10");
      withNotices(...projects(9));
      draw();
      expectInPlaceAtOnce(host, "9");
    });
  });

  describe("in the title of the notice of the SDKs of the system", () => {
    /** The row as the overview and as the page draw it. */
    const row = (found: number, place: "overview" | "page" = "overview") => noticeRow(system(found), place, NOW);

    it("says its words whole in a text that is not seen, and has the number rolled among the words that are seen, in either language, for one and for many", () => {
      expect(flat(row(3))).toContain(`<b>${words("3 SDKs not managed by vfox", "", 3, " SDKs not managed by vfox")}</b>`);
      expect(flat(row(1))).toContain(`<b>${words("1 SDK not managed by vfox", "", 1, " SDK not managed by vfox")}</b>`);
      setLang("zh");
      expect(flat(row(3))).toContain(`<b>${words("3 个 SDK 未由 vfox 管理", "", 3, " 个 SDK 未由 vfox 管理")}</b>`);
    });

    it("keeps the whole title where the page names the row, as the label of the button that opens it", () => {
      const shown = flat(row(3));
      expect(shown).toContain("aria-label=3 SDKs not managed by vfox");
      expect(flat(row(3, "page"))).toContain("aria-label=3 SDKs not managed by vfox");
      setLang("zh");
      expect(flat(row(3))).toContain("aria-label=3 个 SDK 未由 vfox 管理");
    });

    it("is one of the two titles of a notice that have a counter, with that of the global versions that are not installed: the others are sentences of what is wrong, or have a name among their words, which are shown as they stand", () => {
      expect(numbersIn(row(3))).toEqual(["3"]);
      for (const other of [project("shop"), project("shop", [["nodejs", "22"], ["maven", "3.9"]]), found(), asRead(project("shop")), found({}, { state: "resolved" })]) {
        expect(numbersIn(noticeRow(other, "page", NOW)), other.id).toEqual([]);
        expect(flat(noticeRow(other, "page", NOW)), other.id).not.toContain("countspoken");
      }
    });

    it.each<[from: number, to: number]>([
      [3, 2],
      [9, 10],
      [10, 9],
      [2, 1],
      [1, 2],
    ])("rolls the number from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
      const [host] = counters.draw(row(from));
      expect(counters.draw(row(to))[0]).toBe(host);
      expectRollFrameByFrame(host, String(from), String(to));
      expect(flat(row(to))).toContain(`<span class="countspoken">${to} ${to === 1 ? "SDK" : "SDKs"} not managed by vfox</span>`);
    });

    it("rolls in the row of the page as it does in the row of the overview, in the group that holds it, with the heading of the group left where it is", () => {
      withNotices(system(5));
      const [heading, host] = draw();
      expect([spokenOf(heading), spokenOf(host)]).toEqual(["1", "5"]);
      withNotices(system(4));
      expect(draw()).toEqual([heading, host]);
      expect(placesOf(host)).toEqual([{ digit: "4", rolling: true, going: "5" }]);
      expect(rolls(heading)).toBe(false);
      expect(heading.animations).toHaveLength(0);
    });

    it("plays nothing where the row is drawn again with the same number", () => {
      const [host] = counters.draw(row(4));
      counters.draw(row(4));
      counters.draw(row(4));
      expect(rolls(host)).toBe(false);
      expect(host.animations).toHaveLength(0);
    });

    it("is the new number at once for a person who asks for less motion, with nothing that plays", () => {
      const [host] = counters.draw(row(9));
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      counters.draw(row(10));
      expectInPlaceAtOnce(host, "10");
      counters.draw(row(9));
      expectInPlaceAtOnce(host, "9");
    });
  });

  describe("in the title of the notice of the global versions that are not installed", () => {
    /** A notice of `count` versions that the global settings ask for, each of an SDK of its own, and that are not installed. */
    const lacking = (count: number, over: Partial<Notice> = {}): Notice => absent(Array.from({ length: count }, (_, at) => ["sdk" + at, "1"] as [string, string]), over);
    /** The row as the overview and as the page draw it. */
    const row = (count: number, place: "overview" | "page" = "overview") => noticeRow(lacking(count), place, NOW);

    it("says its words whole in a text that is not seen, and has the number rolled among the words that are seen, in either language", () => {
      expect(flat(row(3))).toContain(`<b>${words("3 global versions are not installed", "", 3, " global versions are not installed")}</b>`);
      expect(flat(row(12, "page"))).toContain(`<b>${words("12 global versions are not installed", "", 12, " global versions are not installed")}</b>`);
      setLang("zh");
      expect(flat(row(3))).toContain(`<b>${words("3 个全局版本未安装", "", 3, " 个全局版本未安装")}</b>`);
      expect(numbersIn(row(3))).toEqual(["3"]);
    });

    it("says no number for one, which the words have none for: they are all words, and still whole", () => {
      expect(numbersIn(row(1))).toEqual([]);
      expect(flat(row(1))).toContain('<b><span class="countspoken">A global version is not installed</span><span aria-hidden="true">A global version is not installed</span></b>');
      setLang("zh");
      expect(numbersIn(row(1))).toEqual([]);
      expect(flat(row(1))).toContain('<b><span class="countspoken">有一个全局版本未安装</span><span aria-hidden="true">有一个全局版本未安装</span></b>');
    });

    it("keeps the whole title where the page names the row, as the label of the button that opens it", () => {
      expect(flat(row(3))).toContain("aria-label=3 global versions are not installed, ");
      expect(flat(row(3, "page"))).toContain("aria-label=3 global versions are not installed, ");
      expect(flat(row(1))).toContain("aria-label=A global version is not installed, ");
      setLang("zh");
      expect(flat(row(3))).toContain("aria-label=3 个全局版本未安装, ");
    });

    it("says a thousand and more with the separators of its groups, whole and among the words that are seen, in either language", () => {
      expect(flat(row(1234))).toContain(`<b>${words("1,234 global versions are not installed", "", "1,234", " global versions are not installed")}</b>`);
      expect(flat(row(1234))).toContain("aria-label=1,234 global versions are not installed, ");
      setLang("zh");
      expect(flat(row(1234))).toContain(`<b>${words("1,234 个全局版本未安装", "", "1,234", " 个全局版本未安装")}</b>`);
      expect(numbersIn(row(1234))).toEqual(["1,234"]);
    });

    it.each<[from: number, to: number]>([
      [3, 2],
      [2, 3],
      [9, 10],
      [10, 9],
      [99, 100],
      [999, 1000],
      [1000, 999],
      [1000, 12],
    ])("rolls the number from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
      const written = (n: number) => n.toLocaleString("en-US");
      const [host] = counters.draw(row(from));
      expect(counters.draw(row(to))[0]).toBe(host);
      expectRollFrameByFrame(host, written(from), written(to));
      expect(flat(row(to))).toContain(`<span class="countspoken">${written(to)} global versions are not installed</span>`);
    });

    it("has no counter where the count is one, whose words have no number, and a new one, which shows its number at once, where it grows from one", () => {
      const [host] = counters.draw(row(2));
      // The title of one is all words: the counter goes with its number.
      expect(counters.draw(row(1))).toEqual([]);
      const [again] = counters.draw(row(2));
      expect(again).not.toBe(host);
      expect([shownOf(again), spokenOf(again), again.animations]).toEqual(["2", "2", []]);
      expect(rolls(again)).toBe(false);
    });

    it("rolls in the row of the page as it does in the row of the overview, in the group that holds it, with the heading of the group left where it is", () => {
      withNotices(lacking(5));
      const [heading, host] = draw();
      expect([spokenOf(heading), spokenOf(host)]).toEqual(["1", "5"]);
      withNotices(lacking(4));
      expect(draw()).toEqual([heading, host]);
      expect(placesOf(host)).toEqual([{ digit: "4", rolling: true, going: "5" }]);
      expect(rolls(heading)).toBe(false);
      expect(heading.animations).toHaveLength(0);
    });

    it("plays nothing where the row is drawn again with the same number", () => {
      const [host] = counters.draw(row(4));
      counters.draw(row(4));
      counters.draw(row(4));
      expect(rolls(host)).toBe(false);
      expect(host.animations).toHaveLength(0);
    });

    it("is the new number at once for a person who asks for less motion, with nothing that plays", () => {
      const [host] = counters.draw(row(9));
      vi.stubGlobal("matchMedia", () => ({ matches: true }));
      counters.draw(row(10));
      expectInPlaceAtOnce(host, "10");
      counters.draw(row(9));
      expectInPlaceAtOnce(host, "9");
      counters.draw(row(1234));
      expectInPlaceAtOnce(host, "1,234");
    });

    it("is no counter of the notice of a project, whose title has its name among its words, nor of a finding or of a notice that is resolved", () => {
      expect(numbersIn(noticeRow(project("shop 3", [["nodejs", "22"], ["maven", "3.9"], ["java", "21"]]), "page", NOW))).toEqual([]);
      expect(numbersIn(noticeRow(lacking(3, { state: "read" }), "page", NOW))).toEqual(["3"]);
      expect(numbersIn(noticeRow(found(), "page", NOW))).toEqual([]);
    });
  });
});
