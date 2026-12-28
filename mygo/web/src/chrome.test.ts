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

import { afterEach, describe, expect, it, vi } from "vitest";
import type { Projects } from "./api";
import { DESTINATIONS, destinationButton, documentTitle, initChrome, renderChrome } from "./chrome";
import { counted } from "./dock-count";
import { bound, drawn, FakePage } from "./fake-page";
import { setLang } from "./i18n";
import { answerOf, asRead, project, storeOf } from "./notice-fixtures";
import type { Route } from "./route";
import { emptyNotices, state } from "./state";
import { cssRules, declarations } from "./style-sheet";

vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

afterEach(() => {
  vi.unstubAllGlobals();
  setLang("en");
  state.projects = null;
  state.route = { page: "overview" };
  state.notices = emptyNotices();
});

// The mark that the navigation gives a destination, and the style of the mark, must be the same: the one moved to
// aria-current="page" and the other stayed at "true", and no destination was marked.
describe("the destination that is open", () => {
  const mark = (current: boolean) => bound(destinationButton(DESTINATIONS[0], current), "<button", "aria-current=") as string;

  it("is the current page, and takes its style", () => {
    expect(mark(true)).toBe("page");
    expect(mark(false)).not.toBe(mark(true));
    const rules = cssRules();
    const of = (selector: string) => declarations(rules, selector);
    const current = `.dest[aria-current="${mark(true)}"]`;
    expect(of(current + " .pill")).toMatchObject({ background: "var(--m3-secondary-container)" });
    // The filled icon shows, and the outlined one goes.
    expect(of(current + " .pill .fill")).toMatchObject({ opacity: "1" });
    expect(of(current + " .pill .line")).toMatchObject({ opacity: "0" });
    expect(rules.flatMap((rule) => rule.selectors).filter((s) => s.startsWith(".dest[aria-current") && !s.startsWith(current))).toEqual([]);
  });
});

// How many notices are new, on the icon of the overview, which says from every other page that something needs attention.
describe("the badge of the overview", () => {
  const flat = (part: unknown) => drawn(part).replace(/\s+/g, " ");
  const overview = () => flat(destinationButton(DESTINATIONS[0], false));
  const newOnes = (n: number) => Array.from({ length: n }, (_, i) => project("p" + i));

  it("counts the notices that are new, which assistive technology is told in words", () => {
    state.notices = storeOf([...newOnes(3), asRead(project("old"))]);
    expect(overview()).toContain('<span class="badge" aria-hidden="true" 3></span>');
    expect(overview()).toContain("hidden>3 new notices</span>");
    state.notices = storeOf(newOnes(1));
    expect(overview()).toContain("hidden>1 new notice</span>");
    setLang("zh");
    expect(overview()).toContain("hidden>1 项新通知</span>");
  });

  // The count was read before the name of the destination, as "1 new notice Overview". It is read after it, as the description of
  // the button, as on the desktop: the name is the label alone.
  it("is on the icon, in the pill that the destination has, and is the description of the button, not its name", () => {
    state.notices = storeOf(newOnes(2));
    expect(overview()).toMatch(/<span class="pill">.*<span class="badge" aria-hidden="true" 2><\/span><\/span><span class="lbl">Overview<\/span>/);
    expect(overview()).toContain("aria-describedby=rail-badge-name");
    expect(overview()).toContain("<span id=rail-badge-name hidden>2 new notices</span>");
    // The rail and the bar draw a button each, with a description of its own.
    expect(flat(destinationButton(DESTINATIONS[0], false, "bar"))).toContain("aria-describedby=bar-badge-name");
  });

  // The number rolls where it changes while the badge stays (the counter of motion.ts, bound to the element), which has the digits of the
  // element and nothing else: the badge draws no text of its own, which the counter would take away from under the template.
  it("has its number rolled by the counter of the element, and holds nothing else", () => {
    const rolled = (part: unknown): string[] => {
      if (Array.isArray(part)) return part.flatMap(rolled);
      if (!part || typeof part !== "object") return [];
      const { values = [], _$litDirective$: directive } = part as { values?: unknown[]; _$litDirective$?: unknown };
      return directive === (counted("") as unknown as { _$litDirective$: unknown })._$litDirective$ ? [String(values[0])] : values.flatMap(rolled);
    };
    state.notices = storeOf(newOnes(3));
    expect(rolled(destinationButton(DESTINATIONS[0], false))).toEqual(["3"]);
    expect(overview()).toMatch(/<span class="badge" aria-hidden="true" 3><\/span>/);
    state.notices = storeOf(newOnes(120));
    expect(rolled(destinationButton(DESTINATIONS[0], false))).toEqual(["99"]);
    state.notices = storeOf([asRead(project("a"))]);
    expect(rolled(destinationButton(DESTINATIONS[0], false))).toEqual([]);
    // The name of the count, which assistive technology reads whole, is still its own text, not the digits that roll.
    state.notices = storeOf(newOnes(2));
    expect(overview()).toContain("<span id=rail-badge-name hidden>2 new notices</span>");
  });

  it("counts up to 99, and is none where nothing is new or the computer has not said", () => {
    state.notices = storeOf(newOnes(120));
    expect(overview()).toContain('aria-hidden="true" 99></span>');
    state.notices = storeOf([asRead(project("a"))]);
    expect(overview()).not.toContain("badge");
    state.notices = emptyNotices();
    expect(overview()).not.toContain("badge");
    state.notices = { ...emptyNotices(), old: true };
    expect(overview()).not.toContain("badge");
  });

  it("is shown for a mark that waits, as the notices are", () => {
    state.notices = storeOf(newOnes(2));
    state.notices.marks.push({ ids: ["project:/work/p0"], read: true, at: "2026-12-09T10:00:00.000Z" });
    expect(overview()).toContain('aria-hidden="true" 1></span>');
    state.notices.confirmed = answerOf([]);
    state.notices.marks.length = 0;
    expect(overview()).not.toContain("badge");
  });

  it("is on the overview and on no other destination", () => {
    state.notices = storeOf(newOnes(2));
    for (const destination of DESTINATIONS.slice(1)) expect(flat(destinationButton(destination, false)), destination.page).not.toContain("badge");
  });
});

// The page of the frame, and the storage of the browser, which stays when the page is loaded again.
function loadPage(stored: Map<string, string>) {
  const page = new FakePage();
  const rail = page.element("rail");
  // As index.html writes them.
  const toggle = page.element("railToggle", rail);
  toggle.setAttribute("aria-expanded", "false");
  const use = page.element("", toggle);
  use.setAttribute("href", "#i-menu");
  toggle.found.set("use", use);
  const foot = page.element("");
  page.one.set(".foot", foot);
  const snacks = page.element("snacks");
  let resized = () => {};
  vi.stubGlobal("document", page);
  vi.stubGlobal("localStorage", { getItem: (key: string) => stored.get(key) ?? null, setItem: (key: string, value: string) => void stored.set(key, value) });
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(callback: () => void) {
        resized = callback;
      }
      observe() {}
    },
  );
  initChrome();
  return { rail, toggle, use, foot, snacks, resize: () => resized() };
}

const shown = (page: ReturnType<typeof loadPage>) => [page.rail.classes.has("expanded"), page.toggle.getAttribute("aria-expanded"), page.use.getAttribute("href")];
const press = (page: ReturnType<typeof loadPage>) => page.toggle.onclick!({ currentTarget: page.toggle });

describe("the rail", () => {
  it("comes as the person left it, expanded or collapsed", () => {
    const stored = new Map<string, string>();
    const first = loadPage(stored);
    expect(shown(first)).toEqual([false, "false", "#i-menu"]);
    press(first);
    expect(shown(first)).toEqual([true, "true", "#i-menu-open"]);
    const again = loadPage(stored);
    expect(shown(again)).toEqual([true, "true", "#i-menu-open"]);
    expect(again.rail.classes.has("still")).toBe(false);
    press(again);
    expect(shown(loadPage(stored))).toEqual([false, "false", "#i-menu"]);
  });

  it("still widens and narrows where the browser keeps nothing", () => {
    const page = loadPage(new Map());
    vi.stubGlobal("localStorage", {
      getItem: () => {
        throw new Error("private mode");
      },
      setItem: () => {
        throw new Error("private mode");
      },
    });
    press(page);
    expect(page.rail.classes.has("expanded")).toBe(true);
  });
});

// Every tab and every entry of the history said "vfox-plus", whatever page it showed, and nothing announced a change of page.
describe("the title of the document", () => {
  const project = { path: "/work/shop", name: "Shop (web)" } as Projects["projects"][number];

  it("names the page that is shown, and then the product", () => {
    const titles: [Route, string][] = [
      [{ page: "overview" }, "Overview · vfox+"],
      [{ page: "projects", project: null }, "Projects · vfox+"],
      [{ page: "toolchain", sdk: null, download: false }, "Toolchain · vfox+"],
      [{ page: "settings" }, "Settings · vfox+"],
      [{ page: "tasks" }, "Tasks · vfox+"],
      [{ page: "notices" }, "Notices · vfox+"],
      [{ page: "registry" }, "Plugins · vfox+"],
      [{ page: "system" }, "SDKs on this computer · vfox+"],
      [{ page: "toolchain", sdk: "golang", download: false }, "golang · vfox+"],
      [{ page: "toolchain", sdk: "golang", download: true }, "Download a version · golang · vfox+"],
    ];
    for (const [route, title] of titles) expect(documentTitle(route), JSON.stringify(route)).toBe(title);
  });

  it("names a project by its name where the list has it, and else by its folder", () => {
    state.projects = { projects: [project], suggestions: [] };
    expect(documentTitle({ page: "projects", project: "/work/shop" })).toBe("Shop (web) · vfox+");
    expect(documentTitle({ page: "projects", project: "/work/gone/" })).toBe("gone · vfox+");
    expect(documentTitle({ page: "projects", project: "C:\\work\\mobile" })).toBe("mobile · vfox+");
    state.projects = null;
    expect(documentTitle({ page: "projects", project: "/work/shop" })).toBe("shop · vfox+");
  });

  it("is in the language of the page", () => {
    setLang("zh");
    expect(documentTitle({ page: "toolchain", sdk: null, download: false })).toBe("工具链 · vfox+");
    expect(documentTitle({ page: "tasks" })).toBe("任务 · vfox+");
    expect(documentTitle({ page: "notices" })).toBe("通知 · vfox+");
  });

  // The frame is drawn again with every change of the state, so that the title follows the page, the language and the projects.
  it("is set by the frame where it is drawn", () => {
    const page = new FakePage();
    for (const id of ["railNav", "barNav", "pageTitle", "offlineText", "railToggle", "rail"]) page.element(id);
    vi.stubGlobal("document", page);
    state.route = { page: "settings" };
    state.destination = "settings";
    renderChrome();
    expect(page.title).toBe("Settings · vfox+");
    state.route = { page: "toolchain", sdk: "java", download: false };
    state.destination = "toolchain";
    renderChrome();
    expect(page.title).toBe("java · vfox+");
  });
});

// The dock was taller than the 112 px that the style sheet kept for it, and covered the snack bars.
describe("the messages at the foot of the page", () => {
  it("stay above the foot, as high as it is", () => {
    const page = loadPage(new Map());
    page.foot.offsetHeight = 133;
    page.resize();
    expect(page.snacks.style["--foot-room"]).toBe("133px");
    expect(declarations(cssRules(), "#snacks").bottom).toContain("var(--foot-room");
  });
});
