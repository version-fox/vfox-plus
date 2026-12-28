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

// The results of the command palette that come in as it is drawn (palette.ts: `renderPalette`, which tells the results that are new from
// those that were there, and palette-motion.ts: `enterResults`, which plays them). palette-motion.test.ts has the motion of a list of
// results that comes; here the palette is opened, typed into and closed, as the page does it, and what is drawn is read from the elements
// that it makes (html-fake.ts): which come in, after how long, and which stay as they are.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "./api";
import { bound, drawn } from "./fake-page";
import { build } from "./html-fake";
import { setLang } from "./i18n";
import { STAGGER_MAX, STAGGER_STEP } from "./motion";
import { FakeDocument, FakeNode, node } from "./motion-fake";
import { closePalette, openPalette, paletteGroups, renderPalette } from "./palette";
import { RESULTS_AFTER } from "./palette-motion";
import { state } from "./state";

// What the person asks of the motion, which the tests turn, and what the palette draws, which lit-html would make into elements.
const motion = vi.hoisted(() => ({ reduced: false }));
const drawing = vi.hoisted(() => ({ draw: (_part: unknown, _host: unknown): void => {}, last: undefined as unknown }));

vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
  leaveCopy: vi.fn(),
}));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: (part: unknown, host: unknown) => drawing.draw(part, host) }));
vi.mock("./modal", () => ({ closeOnScrim: vi.fn(), syncModality: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn(), goUp: vi.fn() }));
vi.mock("./tasks", async (original) => ({ ...(await original<typeof import("./tasks")>()), runTask: vi.fn(async () => true), clearFinished: vi.fn() }));
vi.mock("./system", async (original) => ({ ...(await original<typeof import("./system")>()), installWithVfox: vi.fn() }));
vi.mock("./project-actions", async (original) => ({ ...(await original<typeof import("./project-actions")>()), openProject: vi.fn() }));
vi.mock("./config", async (original) => ({ ...(await original<typeof import("./config")>()), openMigrate: vi.fn() }));
vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn(), closeOverlays: vi.fn() }));

const project = (name: string): Project => ({ path: "/work/" + name, name, source: "added", loading: false, file: true, missing: 0, tools: [] });

let frames: ReturnType<typeof vi.fn>;
let page: FakeDocument;
/** Where the palette draws its field and its results. */
let host: FakeNode;

beforeEach(() => {
  // Nothing runs to make a motion: no timer and no frame is ever asked for.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  motion.reduced = false;
  setLang("en");
  page = new FakeDocument();
  vi.stubGlobal("document", page);
  // The palette as index.html has it, without the panel that it grows from, which has its own tests.
  const scrim = node(page, "div", "scrim palettescrim", {}, page.body);
  scrim.id = "palette";
  const dialog = node(page, "div", "", {}, scrim);
  dialog.id = "paletteDialog";
  host = node(page, "div", "", {}, dialog);
  host.id = "paletteBody";
  (FakeNode.prototype as unknown as { scrollIntoView: () => void }).scrollIntoView = () => {};
  // What lit-html does: what the palette draws is in the element, as the new elements that it makes, without what was there.
  drawing.draw = (part, into) => {
    drawing.last = part;
    const element = into as FakeNode;
    for (const child of [...element.children]) child.remove();
    build(page, drawn(part), element);
  };
  state.environment = "local";
  state.environments = null;
  state.detail = null;
  state.tasks = [];
  state.projects = { projects: [project("api"), project("web")], suggestions: [] };
  state.inventory = {
    vfox: { availability: "ready", version: "1.1.1" },
    installed: {
      value: [
        { Name: "golang", Versions: ["1.22.0", "1.21.0"], HasCurrent: true, Current: "1.22.0" },
        { Name: "java", Versions: ["21.0.5", "17.0.13"], HasCurrent: true, Current: "17.0.13" },
        { Name: "nodejs", Versions: ["24.11.1", "22.12.0", "20.18.1"], HasCurrent: true, Current: "22.12.0" },
      ],
    },
    registry: { value: [{ Name: "python", Homepage: "", Official: true }, { Name: "nodejs", Homepage: "", Official: true }] },
    config: { value: [] },
    features: ["moveStorage", "ignoreFindings"],
  };
});

afterEach(() => {
  closePalette();
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** The results that the palette shows now, in the order of the list. */
const results = (): FakeNode[] => host.querySelectorAll(".paletteitem");
const keysOf = (items: FakeNode[]): string[] => items.map((item) => item.dataset.key);
/** The ids of the entries that the palette lists for what is typed. */
const listed = (query: string): string[] => paletteGroups(query).flatMap((group) => group.items.map((item) => item.id));
/** Types in the field, as the person does: the handler of its input event reads what the field holds. */
function type(text: string): void {
  (bound(drawing.last, 'id="paletteInput"', "@input=") as (event: unknown) => void)({ target: { value: text } });
}
const delays = (items: FakeNode[]): (number | undefined)[] => items.map((item) => (item.animations.length > 0 ? (item.animations[0].options.delay as number) : undefined));

// ---------------------------------------------------------------------------------------------------------------------
// As it opens

describe("the palette that opens", () => {
  it("has its first STAGGER_MAX results come in, STAGGER_STEP apart, from RESULTS_AFTER after the panel sets off, and the others are in place", () => {
    openPalette();
    const shown = results();
    expect(shown.length).toBeGreaterThan(STAGGER_MAX);
    expect(keysOf(shown)).toEqual(listed(""));
    shown.forEach((item, index) => {
      if (index < STAGGER_MAX) {
        expect(item.animations, "result " + index).toHaveLength(1);
        expect(item.animations[0].options.delay).toBe(RESULTS_AFTER + index * STAGGER_STEP);
        expect(item.animations[0].options.fill).toBe("backwards");
      } else {
        expect(item.animations, "result " + index).toHaveLength(0);
      }
    });
  });

  it("has nothing besides the results come in: not the field, not the titles of the groups", () => {
    openPalette();
    const moving = host.querySelectorAll("*").filter((element) => element.animations.length > 0);
    expect(moving).toEqual(results().slice(0, STAGGER_MAX));
  });

  it("plays nothing for a person who asks for less motion, which sees the results where they are", () => {
    motion.reduced = true;
    openPalette();
    expect(results().length).toBeGreaterThan(0);
    expect(delays(results()).filter((delay) => delay !== undefined)).toEqual([]);
    type("node");
    expect(delays(results()).filter((delay) => delay !== undefined)).toEqual([]);
  });

  it("has its results come in again each time that it opens, and not as it is drawn again while it is open", () => {
    openPalette();
    for (const item of results()) item.animations.length = 0;
    // Drawn again with the same list (what a task that goes on, or a pointer that moves, does): nothing is new.
    renderPalette();
    renderPalette();
    expect(delays(results()).filter((delay) => delay !== undefined)).toEqual([]);
    closePalette();
    expect(results()).toEqual([]);
    openPalette();
    expect(delays(results()).slice(0, STAGGER_MAX)).toEqual(Array.from({ length: STAGGER_MAX }, (_, index) => RESULTS_AFTER + index * STAGGER_STEP));
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// As it is typed into

describe("the palette that is typed into", () => {
  it("has only the results that are new come in, each STAGGER_STEP after the one before it, counting the new ones, with no wait for the panel", () => {
    openPalette();
    const before = listed("");
    const after = listed("node");
    const added = after.filter((id) => !before.includes(id));
    // Some stay, as "Open nodejs" does, and some are new, as the versions that can be switched to are.
    expect(added.length).toBeGreaterThan(1);
    expect(after.some((id) => before.includes(id))).toBe(true);
    type("node");
    const shown = results();
    expect(keysOf(shown)).toEqual(after);
    const fresh = shown.filter((item) => added.includes(item.dataset.key));
    expect(delays(fresh)).toEqual(fresh.map((_, index) => index * STAGGER_STEP));
    // What was there, and stays, does not move.
    const stayers = shown.filter((item) => !added.includes(item.dataset.key));
    expect(stayers.length).toBeGreaterThan(0);
    for (const item of stayers) expect(item.animations, item.dataset.key).toHaveLength(0);
  });

  it("has the first STAGGER_MAX of the new results come in, counting from the first of them, and the others are in place", () => {
    // Many entries that are new at once: the words ask to use a version, and three SDKs have five of them to switch to.
    state.inventory!.installed.value = ["a", "b", "c"].map((name) => ({ Name: "sdk" + name, Versions: ["6.0", "5.0", "4.0", "3.0", "2.0", "1.0"], HasCurrent: true, Current: "6.0" }));
    openPalette();
    const before = listed("");
    const after = listed("use sdk");
    const added = after.filter((id) => !before.includes(id));
    expect(added.length).toBeGreaterThan(STAGGER_MAX);
    type("use sdk");
    const fresh = results().filter((item) => added.includes(item.dataset.key));
    expect(fresh).toHaveLength(added.length);
    expect(delays(fresh)).toEqual(fresh.map((_, index) => (index < STAGGER_MAX ? index * STAGGER_STEP : undefined)));
    // The ninth of them is as far from the first as the eighth is: it is there.
    expect(fresh[STAGGER_MAX].animations).toHaveLength(0);
  });

  it("plays nothing where what is typed leaves some of what was there and brings nothing new", () => {
    openPalette();
    const before = listed("");
    const after = listed("overview");
    expect(after.length).toBeGreaterThan(0);
    expect(after.every((id) => before.includes(id))).toBe(true);
    type("overview");
    expect(keysOf(results())).toEqual(after);
    expect(delays(results()).filter((delay) => delay !== undefined)).toEqual([]);
  });

  it("has the results come in again where the words that were typed found nothing and the list comes back, which were none", () => {
    openPalette();
    type("zzz");
    expect(results()).toEqual([]);
    expect(host.querySelector(".palettenothing")).not.toBeNull();
    type("");
    const shown = results();
    expect(keysOf(shown)).toEqual(listed(""));
    // No wait for the panel, which is long grown: they come one after the other from now.
    expect(delays(shown).slice(0, STAGGER_MAX)).toEqual(Array.from({ length: STAGGER_MAX }, (_, index) => index * STAGGER_STEP));
    expect(delays(shown).slice(STAGGER_MAX).filter((delay) => delay !== undefined)).toEqual([]);
  });

  it("has only the results come in that were not there where the palette is opened again while it is open, which empties the field, with no wait for the panel", () => {
    openPalette();
    type("node");
    const there = listed("node");
    const whole = listed("");
    openPalette();
    const shown = results();
    expect(keysOf(shown)).toEqual(whole);
    const fresh = shown.filter((item) => !there.includes(item.dataset.key));
    expect(fresh.length).toBeGreaterThan(0);
    expect(delays(fresh)).toEqual(fresh.map((_, index) => (index < STAGGER_MAX ? index * STAGGER_STEP : undefined)));
    for (const item of shown.filter((one) => there.includes(one.dataset.key))) expect(item.animations, item.dataset.key).toHaveLength(0);
  });
});
