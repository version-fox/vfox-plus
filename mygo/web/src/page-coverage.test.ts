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

// Which elements of the pages that the code draws come in as the page comes (page-motion.ts). The tests of page-motion.test.ts build
// the page by hand, with the classes that UNITS names; these read the pages that the interface makes, the SDKs of the system and the
// notices, as lit-html would draw them (`drawn`), with a box for each element (html-fake.ts): a page whose markup lost a class, or whose
// rows are in a fold that is closed, is found here and not on the screen.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { OutsideInstall, SystemSDKs } from "./api";
import { bound, drawn } from "./fake-page";
import { build, layOut, pageFrom, tokenize } from "./html-fake";
import { setLang } from "./i18n";
import { STAGGER_MAX, STAGGER_STEP } from "./motion";
import { FakeDocument, type FakeNode, played } from "./motion-fake";
import { foldResolved, noticesPage } from "./notices";
import { asRead, asResolved, found, project, storeOf, system as systemNotice } from "./notice-fixtures";
import { enterPage, unitsOf } from "./page-motion";
import { forgetRows } from "./row-memory";
import { emptyRead, forgetEnvironmentData, state } from "./state";
import { systemPage } from "./system";

// What the person asks of the motion, which the tests turn.
const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
}));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), confirmDlg: vi.fn(), showError: vi.fn(), snack: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadTasks: vi.fn(), loadDoctor: vi.fn(), loadSystem: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn(), goUp: vi.fn(), goBack: vi.fn() }));
vi.mock("./sdk-dialogs", () => ({ openLinkManual: vi.fn() }));
vi.mock("./notices-actions", () => ({ markNotices: vi.fn(), markAllRead: vi.fn(), onUndone: vi.fn() }));
vi.mock("./project-actions", () => ({ openProject: vi.fn(), installMissing: vi.fn(), installing: vi.fn(() => false) }));
vi.mock("./overview-motion", async (original) => ({ ...(await original<typeof import("./overview-motion")>()), afterNotices: vi.fn() }));

let frames: ReturnType<typeof vi.fn>;

beforeEach(() => {
  // Nothing runs to make a motion: no timer and no frame is ever asked for.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  motion.reduced = false;
  setLang("en");
  state.environment = "local";
  forgetEnvironmentData();
  state.system = emptyRead();
  state.route = { page: "system" };
  forgetRows();
  // The page keeps the resolved notices open as it is left: this one comes to them folded.
  foldResolved();
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  state.system = emptyRead();
});

const asElement = (n: FakeNode): HTMLElement => n as unknown as HTMLElement;

/** What a unit is, as a person tells the parts of the page: its head, a head of a group by its title or id, a note by its id or its first words, and a row by what it is about. */
function label(unit: FakeNode): string {
  if (unit.classes.has("pagehead")) return "pagehead";
  if (unit.classes.has("grouphead")) return "head:" + (unit.querySelector("h3")?.textContent || unit.querySelector("[id]")?.id);
  if (unit.classes.has("note")) return "note:" + (unit.id || unit.textContent.split(" ").slice(0, 3).join(" "));
  return "row:" + (unit.getAttribute("data-found") ?? unit.querySelector("[data-notice]")?.getAttribute("data-notice") ?? unit.className);
}

/** Every element under the page, in the order of the page. */
const everything = (active: FakeNode): FakeNode[] => active.querySelectorAll("*");

/** The units of the page, read as the page comes in. */
function unitsOfPage(markup: string) {
  const page = new FakeDocument();
  const { pages, active } = pageFrom(page, markup);
  return { page, pages, active, units: unitsOf(asElement(active)) as unknown as FakeNode[] };
}

/** What every page that comes asks of its units: the first STAGGER_MAX at the most, each once, in the order of the page. */
function expectInOrder(active: FakeNode, units: FakeNode[]): void {
  expect(units.length).toBeLessThanOrEqual(STAGGER_MAX);
  expect(new Set(units).size, "a unit twice").toBe(units.length);
  const all = everything(active);
  const places = units.map((unit) => all.indexOf(unit));
  expect(places.every((place) => place >= 0)).toBe(true);
  expect(places, "units out of the order of the page").toEqual([...places].sort((a, b) => a - b));
}

// ---------------------------------------------------------------------------------------------------------------------
// The markup that the pages are read from

describe("the markup that a template draws", () => {
  it("is taken apart as lit-html leaves it: values that are not quoted and hold spaces, handlers with nothing after them, booleans", () => {
    const tokens = tokenize('<div class=item linkrow found selected data-found=nodejs@18 ?data-system=false><button type="button" class="rowopen" @click=></button><input type="text" disabled></div>');
    expect(tokens[0]).toEqual({
      kind: "open",
      tag: "div",
      attributes: [
        ["class", "item linkrow found selected"],
        ["data-found", "nodejs@18"],
        ["?data-system", "false"],
      ],
      closed: false,
    });
    expect(tokens[1]).toMatchObject({ kind: "open", tag: "button", attributes: [["type", "button"], ["class", "rowopen"], ["@click", ""]] });
    // An input has no end tag.
    expect(tokens.find((token) => token.kind === "open" && token.tag === "input")).toMatchObject({ closed: true, attributes: [["type", "text"], ["disabled", ""]] });
  });

  it("makes the elements, with their classes, ids and text, and leaves the handlers of the template out", () => {
    const page = new FakeDocument();
    const [list] = build(page, '<div class="list grouped" id=foundList><div class=item data-x=1 @click=><b>Title</b> <span>line</span></div><!-- a comment --><div class=item></div></div>', page.body);
    expect([...list.classes]).toEqual(["list", "grouped"]);
    expect(list.id).toBe("foundList");
    expect(list.children).toHaveLength(2);
    expect(list.children[0].getAttribute("data-x")).toBe("1");
    expect(list.children[0].attributes.has("@click")).toBe(false);
    // The data of an element is what the code reads as its `dataset`.
    const [row] = build(page, "<div data-key=use:nodejs@24 data-found-by=nvm></div>", page.body);
    expect(row.dataset).toEqual({ key: "use:nodejs@24", foundBy: "nvm" });
    expect(list.children[0].querySelector("b")?.textContent).toBe("Title");
    expect(page.body.querySelectorAll(".list > *")).toEqual(list.children);
  });

  it("lays out blocks one under the other, and gives what a fold holds a box where the fold is closed, as the browser does", () => {
    const page = new FakeDocument();
    const [head, closed, after] = build(
      page,
      '<div class="grouphead"></div><div class="fold" id=a><div><div class="list"><div class="item"></div><div class="item"></div></div></div></div><div class="grouphead"></div>',
      page.body,
    );
    layOut(page.body);
    expect(head.box).toMatchObject({ top: 0, height: 40 });
    // The fold has no height: the rows that it holds are as tall as they are, laid out where the fold is.
    expect(closed.box).toMatchObject({ top: 40, height: 0 });
    const rows = closed.querySelectorAll(".item");
    expect(rows.map((row) => [row.box.top, row.box.height])).toEqual([[40, 56], [96, 56]]);
    // What follows it follows it at once.
    expect(after.box.top).toBe(40);
    // An open one is as tall as what it holds.
    closed.classes.add("open");
    layOut(page.body);
    expect(closed.box.height).toBe(112);
    expect(after.box.top).toBe(152);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The SDKs of the system

describe("the page of the SDKs of the system", () => {
  const install = (version: string, source: string): OutsideInstall => ({ version, name: version, path: "/opt/" + version, sources: [{ id: source, name: source }] });
  const system = (nodes: number, golangs: number): SystemSDKs => ({
    vfox: { version: "1.1.1", availability: "ready" },
    scanning: false,
    plugins: [],
    suggestions: [],
    outside: [
      { plugin: "nodejs", added: true, installs: Array.from({ length: nodes }, (_, i) => install(`18.${i}.0`, "nvm")), commands: [] },
      { plugin: "golang", added: false, installs: Array.from({ length: golangs }, (_, i) => install(`1.2${i}.0`, "golang-org")), commands: [] },
    ],
  });
  const read = (value: SystemSDKs) => void (state.system = { ...emptyRead<SystemSDKs>(), value });

  it("brings in its head, the head of what it found, the head of each SDK and their installs, in the order of the page", () => {
    read(system(2, 2));
    const { active, units } = unitsOfPage(drawn(systemPage()));
    expect(units.map(label)).toEqual([
      "pagehead",
      "head:h-found",
      "head:nodejs",
      "row:nodejs@18.0.0",
      "row:nodejs@18.1.0",
      "head:golang",
      "row:golang@1.20.0",
      "row:golang@1.21.0",
    ]);
    expectInOrder(active, units);
  });

  it("brings in the first STAGGER_MAX of a longer page, and none of the rest", () => {
    read(system(3, 3));
    const { active, units } = unitsOfPage(drawn(systemPage()));
    expect(units).toHaveLength(STAGGER_MAX);
    // The head of the page, of what it found, of the first SDK with its three installs, and of the second with its first.
    expect(units.map(label)).toEqual(["pagehead", "head:h-found", "head:nodejs", "row:nodejs@18.0.0", "row:nodejs@18.1.0", "row:nodejs@18.2.0", "head:golang", "row:golang@1.20.0"]);
    expectInOrder(active, units);
    // The rows that the page has besides are there, and do not come in.
    expect(active.querySelectorAll(".found")).toHaveLength(6);
  });

  it("brings in only its head where there is nothing to show, which has the state that says so under it", () => {
    read({ vfox: { version: "1.1.1", availability: "ready" }, scanning: false, plugins: [], suggestions: [], outside: [] });
    const { active, units } = unitsOfPage(drawn(systemPage()));
    expect(units.map(label)).toEqual(["pagehead"]);
    expect(active.querySelector(".state")).not.toBeNull();
    expectInOrder(active, units);
  });

  it("brings in the note on shared folders with the turn after the head of what it found, and not at once, a line alone on a page that waits", () => {
    const shared: OutsideInstall = { ...install("20.0.0", "system"), shared: true };
    read({ ...system(0, 0), outside: [{ plugin: "nodejs", added: true, installs: [install("18.0.0", "nvm"), shared], commands: [] }] });
    const { pages, active, units } = unitsOfPage(drawn(systemPage()));
    expect(active.querySelector("#systemSharedNote")).not.toBeNull();
    expect(units.map(label)).toEqual(["pagehead", "head:h-found", "note:systemSharedNote", "head:nodejs", "row:nodejs@18.0.0", "row:nodejs@20.0.0"]);
    expectInOrder(active, units);
    // It enters as the other units do, on the turn that its place gives it.
    const playing = enterPage(asElement(pages), "forward");
    const note = active.querySelector("#systemSharedNote");
    expect(note?.animations).toHaveLength(1);
    expect(note?.animations[0].options.delay).toBe(2 * STAGGER_STEP);
    expect(playing).toHaveLength(units.length);
  });

  it("has no note come where there is nothing shared: the page says nothing under the head of what it found", () => {
    read(system(2, 2));
    const { active, units } = unitsOfPage(drawn(systemPage()));
    expect(active.querySelector("#systemSharedNote")).toBeNull();
    expect(units.map(label)).not.toContain("note:systemSharedNote");
  });

  it("has them come, and the others stay, for a step forward; and none comes for a person who asks for less motion", () => {
    read(system(2, 2));
    const { pages, active, units } = unitsOfPage(drawn(systemPage()));
    const playing = enterPage(asElement(pages), "forward");
    expect(playing).toHaveLength(units.length);
    units.forEach((unit, index) => {
      expect(unit.animations).toHaveLength(1);
      expect(played(playing[index]).node).toBe(unit);
      expect(unit.animations[0].options.delay).toBe(index * STAGGER_STEP);
    });
    // Nothing else plays: not the row of the chips, not a button, not what is inside a row.
    expect(everything(active).filter((element) => !units.includes(element) && element.animations.length > 0)).toEqual([]);
    for (const unit of everything(active)) unit.animations.length = 0;
    motion.reduced = true;
    for (const kind of ["forward", "back", "destination", "detail"]) expect(enterPage(asElement(pages), kind)).toEqual([]);
    expect(everything(active).filter((element) => element.animations.length > 0)).toEqual([]);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The notices

describe("the page of the notices", () => {
  const withNotices = (...notices: Parameters<typeof storeOf>[0]) => void (state.notices = storeOf(notices));
  const markup = () => drawn(noticesPage());

  it("brings in its head, the head of each group, what the group says under its head, and the rows of those that are shown, in the order of the page", () => {
    withNotices(project("a"), project("b"), asRead(systemNotice()), asResolved(found()));
    const { active, units } = unitsOfPage(markup());
    expect(units.map(label)).toEqual([
      "pagehead",
      "head:h-notices-new",
      "row:project:/work/a",
      "row:project:/work/b",
      "head:h-notices-read",
      // The note is a line of the group, between its head and its rows: it has the turn after its head, and does not come at once.
      "note:You marked these",
      "row:system",
      "head:h-notices-resolved",
    ]);
    expectInOrder(active, units);
  });

  it("does not bring in the rows of the group that is folded, nor its note, which take no room and are not seen, though the browser gives them boxes", () => {
    withNotices(project("a"), asResolved(found()), asResolved(project("c")));
    const { active, units } = unitsOfPage(markup());
    const folded = active.querySelectorAll(".fold .list > *");
    expect(folded).toHaveLength(2);
    // They have boxes: the browser lays out what a fold holds, and says nothing of it that is empty.
    for (const row of folded) expect(row.getBoundingClientRect().height).toBeGreaterThan(0);
    for (const row of folded) expect(units).not.toContain(row);
    const notes = active.querySelectorAll(".fold .note");
    expect(notes).toHaveLength(1);
    expect(notes[0].getBoundingClientRect().height).toBeGreaterThan(0);
    expect(units).not.toContain(notes[0]);
    expect(units.map(label)).toEqual(["pagehead", "head:h-notices-new", "row:project:/work/a", "head:h-notices-resolved"]);
  });

  it("brings in the rows of the group that is open, and its note", () => {
    withNotices(project("a"), asResolved(found()));
    (bound(noticesPage(), 'id="noticesResolvedToggle"', "@click=") as () => void)();
    const { active, units } = unitsOfPage(markup());
    expect(active.querySelector(".fold.open")).not.toBeNull();
    expect(units.map(label)).toEqual([
      "pagehead",
      "head:h-notices-new",
      "row:project:/work/a",
      "head:h-notices-resolved",
      "note:These no longer",
      "row:finding:sdk.drift:flutter@3.47.7",
    ]);
    expectInOrder(active, units);
  });

  it("brings in the note and the rows of a group that is alone, which has no fold", () => {
    withNotices(asResolved(found()), asResolved(project("c")));
    const { active, units } = unitsOfPage(markup());
    expect(active.querySelector(".fold")).toBeNull();
    expect(units.map(label)).toEqual(["pagehead", "head:h-notices-resolved", "note:These no longer", "row:finding:sdk.drift:flutter@3.47.7", "row:project:/work/c"]);
    expectInOrder(active, units);
  });

  it("has no note come where the group has none: the group of the new notices says nothing under its head", () => {
    withNotices(project("a"), project("b"));
    const { active, units } = unitsOfPage(markup());
    expect(active.querySelectorAll(".note")).toHaveLength(0);
    expect(units.map(label)).toEqual(["pagehead", "head:h-notices-new", "row:project:/work/a", "row:project:/work/b"]);
    expectInOrder(active, units);
  });

  it("brings in the first STAGGER_MAX of a long page, rows that are shown before heads that are further down", () => {
    withNotices(...Array.from({ length: 9 }, (_, i) => project("p" + i)), asRead(systemNotice()));
    const { active, units } = unitsOfPage(markup());
    expect(units).toHaveLength(STAGGER_MAX);
    expect(units.map(label).slice(0, 3)).toEqual(["pagehead", "head:h-notices-new", "row:project:/work/p0"]);
    expect(units.map(label)[STAGGER_MAX - 1]).toBe("row:project:/work/p5");
    expectInOrder(active, units);
  });

  it("brings in only its head where there are no notices, which have the state that says so under it", () => {
    withNotices();
    const { active, units } = unitsOfPage(markup());
    expect(units.map(label)).toEqual(["pagehead"]);
    expect(active.querySelector(".state")).not.toBeNull();
    expectInOrder(active, units);
  });

  it("has them come for a step, each with its turn, and none comes for a person who asks for less motion", () => {
    withNotices(project("a"), project("b"), asRead(systemNotice()), asResolved(found()));
    const { pages, active, units } = unitsOfPage(markup());
    const playing = enterPage(asElement(pages), "destination");
    expect(playing).toHaveLength(units.length);
    units.forEach((unit, index) => expect(unit.animations[0].options.delay).toBe(index * STAGGER_STEP));
    expect(everything(active).filter((element) => !units.includes(element) && element.animations.length > 0)).toEqual([]);
    for (const element of everything(active)) element.animations.length = 0;
    motion.reduced = true;
    expect(enterPage(asElement(pages), "destination")).toEqual([]);
    expect(everything(active).filter((element) => element.animations.length > 0)).toEqual([]);
  });
});
