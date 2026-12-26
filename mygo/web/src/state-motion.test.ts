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

// The empty and failed states of the pages (`stateBlock` of ui.ts, and the badge of the page of the notices, `calmState` of calm.ts): their
// parts come in one after the other, the icon, the title, the text, what follows it and then each of the buttons, each STAGGER_STEP after the part
// before it and rising STAGGER_RISE as it fades in, as the items of every other group of the web interface do (motion.ts: `enter`). Each button
// has a turn of its own, as the actions of the desktop's message do (mygo/ui/kit/statusmessage_test.go), and is held in a box of its own that is as
// large as it is, which is what comes in: the box adds nothing to the layout (theme.css, layout-style.test.ts) or to what the keyboard and assistive
// technology find. The page has no browser here: the elements keep the animations that they were asked to play, and a motion is read as the
// browser plays it, frame after frame on the clock of a screen. A person who asks for less motion has every part in its place at once, and nothing
// is asked of the screen at rest.

import { html, nothing } from "lit-html";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { calmState } from "./calm";
import { drawn } from "./fake-page";
import { setLang } from "./i18n";
import { settleTime, STAGGER_MAX, STAGGER_RISE, STAGGER_STEP } from "./motion";
import { at, FRAME, FakeDocument, type FakeNode, node, numbersOf } from "./motion-fake";
import { SPRINGS } from "./spring";
import { stateBlock } from "./ui";

type Ref = (element: Element | undefined) => void;

let page: FakeDocument;

/** Whether the person asks for less motion: a new stub for each answer, as the page asks the browser once for each. */
function reduce(on: boolean): void {
  vi.stubGlobal("matchMedia", () => ({ matches: on }));
}

beforeEach(() => {
  setLang("en");
  page = new FakeDocument();
  reduce(false);
});

afterEach(() => vi.unstubAllGlobals());

/** The callback of a `ref`, where a value that a template binds is the `ref` of a part. */
function refOf(value: unknown): Ref | null {
  if (typeof value !== "object" || value === null || !("_$litDirective$" in value)) return null;
  const { values } = value as { values?: unknown[] };
  return Array.isArray(values) && values.length === 1 && typeof values[0] === "function" ? (values[0] as Ref) : null;
}

/** The parts of a template that have a `ref` put on them, in the order of the page: the opening of the element that each is put on, and its callback. */
function turns(part: unknown): { open: string; ref: Ref }[] {
  if (Array.isArray(part)) return part.flatMap(turns);
  if (!part || typeof part !== "object") return [];
  const { strings, values = [], _$litDirective$: directive } = part as { strings?: string[]; values?: unknown[]; _$litDirective$?: unknown };
  if (directive || !strings) return [];
  const found: { open: string; ref: Ref }[] = [];
  // What the markup says up to each value, with a mark in the place of each value that came before it.
  let markup = "";
  strings.forEach((text, index) => {
    markup += text;
    if (index >= values.length) return;
    const value = values[index];
    const open = markup.lastIndexOf("<");
    const ref = refOf(value);
    // A value that comes inside the tag of an element (its `<` is after the last `>`) is bound to that element; any other is drawn inside one.
    if (open > markup.lastIndexOf(">") && ref) found.push({ open: markup.slice(open), ref });
    else found.push(...turns(value));
    markup += "\u0000";
  });
  return found;
}

/** The parts of a block as the page puts them in: each a new element, which the `ref` of its turn is given. */
function placed(block: unknown): { open: string; element: FakeNode }[] {
  return turns(block).map(({ open, ref }) => {
    const element = node(page, "div");
    ref(element as unknown as Element);
    return { open, element };
  });
}

/** The markup that a block draws, on one line. */
const flat = (part: unknown) => drawn(part).replace(/\s+/g, " ").trim();

/** The delays of the entrances that the parts were asked to play, `undefined` for a part that plays none. */
const delays = (parts: { element: FakeNode }[]): (number | undefined)[] => parts.map(({ element }) => element.animations[0]?.options.delay as number | undefined);

/** What a number of a property of a part has `ms` after the block was drawn: held at its first keyframe while it waits for its turn (`fill: backwards`). */
function valueAt(element: FakeNode, property: string, ms: number): number {
  const animation = element.animations[0];
  return at(animation, property, Math.max(ms - Number(animation.options.delay ?? 0), 0));
}

/** How long it takes the last part to be in its place, from the moment that the block is drawn. */
const ENTRANCE = (parts: number): number => (parts - 1) * STAGGER_STEP + Math.max(settleTime(SPRINGS.defaultSpatial), settleTime(SPRINGS.defaultEffects)) * 1000;

const full = () => stateBlock({ icon: "folder-code", title: "No projects", body: "Add one to begin.", extra: "vfox add node", actions: "Add a project" });

describe("the parts of an empty or failed state", () => {
  it("are the icon, the title, the text, what follows it and the buttons, in the order of the page, each with the turn that comes after the one before it", () => {
    const parts = placed(full());
    expect(parts.map(({ open }) => open)).toEqual([
      expect.stringContaining('class="shape"'),
      expect.stringContaining("<h2"),
      expect.stringContaining('class="t-body"'),
      expect.stringContaining('class="stateextra"'),
      expect.stringContaining('class="stateaction"'),
    ]);
    expect(delays(parts)).toEqual([0, 1, 2, 3, 4].map((turn) => turn * STAGGER_STEP));
    // Each plays one entrance, from STAGGER_RISE px below its place and transparent, held there while it waits for its turn.
    for (const { element } of parts) {
      expect(element.animations).toHaveLength(1);
      const entrance = element.animations[0];
      expect(entrance.options.fill).toBe("backwards");
      expect(numbersOf(entrance.keyframes[0], "transform")).toEqual([STAGGER_RISE]);
      expect(numbersOf(entrance.keyframes[0], "opacity")).toEqual([0]);
      expect(numbersOf(entrance.keyframes[entrance.keyframes.length - 1], "transform")).toEqual([0]);
      expect(numbersOf(entrance.keyframes[entrance.keyframes.length - 1], "opacity")).toEqual([1]);
    }
  });

  it("set off one after the other, frame after frame: the icon is a step in while the title waits, and every part is in its place at the end", () => {
    const parts = placed(full());
    const opacity = (index: number, ms: number) => valueAt(parts[index].element, "opacity", ms);
    const rise = (index: number, ms: number) => valueAt(parts[index].element, "transform", ms);
    // The frame that the block is drawn in: nothing has set off, and every part is held where it starts.
    for (let index = 0; index < parts.length; index++) {
      expect([opacity(index, 0), rise(index, 0)], `part ${index} as the block is drawn`).toEqual([0, STAGGER_RISE]);
    }
    // A frame later the icon is on its way and the others are held; two more, and the title is on its way as well.
    expect(opacity(0, FRAME)).toBeGreaterThan(0);
    expect(rise(0, FRAME)).toBeLessThan(STAGGER_RISE);
    expect(opacity(1, FRAME)).toBe(0);
    expect(opacity(1, STAGGER_STEP + FRAME)).toBeGreaterThan(0);
    expect(opacity(2, STAGGER_STEP + FRAME)).toBe(0);
    // In every frame an earlier part is at least as far on as a later one, and none fades back: they come in turn, and do not tie.
    const total = ENTRANCE(parts.length);
    let before = parts.map(() => 0);
    for (let ms = 0; ms <= total + FRAME; ms += FRAME) {
      const now = parts.map((_, index) => opacity(index, ms));
      now.forEach((value, index) => {
        expect(value, `part ${index} at ${Math.round(ms)} ms`).toBeGreaterThanOrEqual(before[index] - 1e-9);
        if (index > 0) expect(now[index - 1], `part ${index - 1} against ${index} at ${Math.round(ms)} ms`).toBeGreaterThanOrEqual(value - 1e-9);
      });
      before = now;
    }
    for (let index = 0; index < parts.length; index++) expect([opacity(index, total + FRAME), rise(index, total + FRAME)], `part ${index} at the end`).toEqual([1, 0]);
  });

  it("take no turn where they are not there: the title that has no text comes after the icon, and the buttons after the title", () => {
    const bare = placed(stateBlock({ icon: "dns", title: "Not connected" }));
    expect(bare.map(({ open }) => open)).toEqual([expect.stringContaining('class="shape"'), expect.stringContaining("<h2")]);
    expect(delays(bare)).toEqual([0, STAGGER_STEP]);
    const buttons = placed(stateBlock({ error: true, icon: "error", title: "Failed", actions: "Retry" }));
    expect(buttons.map(({ open }) => open)).toEqual([expect.stringContaining('class="shape"'), expect.stringContaining("<h2"), expect.stringContaining('class="stateaction"')]);
    expect(delays(buttons)).toEqual([0, STAGGER_STEP, 2 * STAGGER_STEP]);
    // Turns are taken by what is drawn, and each block counts its own: the next one begins at the first.
    expect(delays(placed(stateBlock({ icon: "dns", title: "Again" })))).toEqual([0, STAGGER_STEP]);
  });

  it("are at most STAGGER_MAX, so that all of them take part", () => {
    expect(placed(full())).toHaveLength(5);
    expect(placed(full()).length).toBeLessThanOrEqual(STAGGER_MAX);
  });

  it("are in their places at once for a person who asks for less motion, and play nothing", () => {
    reduce(true);
    for (const parts of [placed(full()), placed(stateBlock({ icon: "error", title: "Failed" })), placed(calmState("notices-empty", "notifications", "No notices"))]) {
      expect(parts.length).toBeGreaterThan(1);
      for (const { element } of parts) expect(element.animations).toEqual([]);
    }
  });

  it("come in once, however many times the page draws the block again, and again for the nodes that a page makes anew", () => {
    const block = full();
    const first = turns(block).map(({ ref }) => {
      const element = node(page, "div");
      ref(element as unknown as Element);
      return { element, ref };
    });
    // lit-html calls the `ref` of the node that it keeps each time that the page is drawn, and a new one for a template drawn again.
    for (const { element, ref } of first) {
      ref(element as unknown as Element);
      ref(undefined);
    }
    turns(full()).forEach(({ ref }, index) => ref(first[index].element as unknown as Element));
    for (const [index, { element }] of first.entries()) expect(element.animations, `part ${index}`).toHaveLength(1);
    // A block that the page makes anew, with new nodes, comes in again.
    expect(delays(placed(full()))).toEqual([0, 1, 2, 3, 4].map((turn) => turn * STAGGER_STEP));
  });

  it("are a Web Animation of the browser: no frame is asked of the screen and no timer is set, at the start and at rest", () => {
    vi.useFakeTimers();
    const frame = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frame);
    try {
      placed(full());
      placed(calmState("notices-empty", "notifications", "No notices"));
      expect(frame).not.toHaveBeenCalled();
      expect(vi.getTimerCount()).toBe(0);
      vi.advanceTimersByTime(60_000);
      expect(frame).not.toHaveBeenCalled();
      expect(vi.getTimerCount()).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });
});

// Each of the buttons is a part of its own, which the desktop's message has (mygo/ui/kit/parts.go: StatusMessage) and the web interface had as one:
// the ways out of a message come in one after another as the items of a group do.
describe("the buttons of an empty or failed state", () => {
  const ways = (count: number) => Array.from({ length: count }, (_, at) => `Way ${at + 1}`);
  const turnsOf = (parts: { element: FakeNode }[]) => delays(parts).map((delay) => (delay === undefined ? undefined : delay / STAGGER_STEP));
  /** What each part is, by the opening of its element: the icon, the title, the text, what follows it, a button. */
  const kinds = (parts: { open: string }[]) =>
    parts.map(({ open }) => (/class="shape"/.test(open) ? "icon" : /<h2/.test(open) ? "title" : /class="t-body"/.test(open) ? "text" : /class="stateextra"/.test(open) ? "extra" : /class="stateaction"/.test(open) ? "button" : open));

  it("take a turn each, one after the other, after the parts before them: a text and three buttons are on the turns 0 to 5", () => {
    const parts = placed(stateBlock({ icon: "dns", title: "Not connected", body: "Connect to it.", actions: ways(3) }));
    expect(kinds(parts)).toEqual(["icon", "title", "text", "button", "button", "button"]);
    // The icon is on 0, the title on 1, the text on 2, and the buttons on 3, 4 and 5.
    expect(turnsOf(parts)).toEqual([0, 1, 2, 3, 4, 5]);
    expect(delays(parts)).toEqual([0, 1, 2, 3, 4, 5].map((turn) => turn * STAGGER_STEP));
  });

  it("take the turns that come after the title where there is no text: four buttons are on 2, 3, 4 and 5, and leave no gap before them", () => {
    const parts = placed(stateBlock({ icon: "error", title: "Failed", actions: ways(4) }));
    expect(kinds(parts)).toEqual(["icon", "title", "button", "button", "button", "button"]);
    expect(turnsOf(parts)).toEqual([0, 1, 2, 3, 4, 5]);
  });

  it("come after what follows the text, which has a turn of its own: the buttons are on the turns after it", () => {
    const parts = placed(stateBlock({ icon: "folder-code", title: "No projects", body: "Add one.", extra: "vfox add node", actions: ways(2) }));
    expect(kinds(parts)).toEqual(["icon", "title", "text", "extra", "button", "button"]);
    expect(turnsOf(parts)).toEqual([0, 1, 2, 3, 4, 5]);
  });

  it("are one turn for one button, as before, and the same whether it is given alone or in a list of one", () => {
    const alone = placed(stateBlock({ icon: "dns", title: "Empty", body: "Nothing.", actions: "Add one" }));
    const listed = placed(stateBlock({ icon: "dns", title: "Empty", body: "Nothing.", actions: ["Add one"] }));
    expect(kinds(alone)).toEqual(["icon", "title", "text", "button"]);
    expect(turnsOf(alone)).toEqual([0, 1, 2, 3]);
    expect(turnsOf(listed)).toEqual(turnsOf(alone));
    expect(flat(stateBlock({ icon: "dns", title: "Empty", body: "Nothing.", actions: ["Add one"] }))).toBe(flat(stateBlock({ icon: "dns", title: "Empty", body: "Nothing.", actions: "Add one" })));
  });

  it("take part up to the eighth turn, and the others are in their places from the start", () => {
    // The icon, the title, the text and what follows it are four parts, and seven buttons come after them: the turns 4 to 10.
    const parts = placed(stateBlock({ icon: "dns", title: "Many", body: "Ways.", extra: "vfox add node", actions: ways(7) }));
    expect(parts).toHaveLength(4 + 7);
    expect(turnsOf(parts)).toEqual([0, 1, 2, 3, 4, 5, 6, 7, undefined, undefined, undefined]);
    // A part past the eighth plays nothing at all, and is in its place when the block is drawn: it is not held while the others come in.
    for (const { element } of parts.slice(STAGGER_MAX)) expect(element.animations).toEqual([]);
    for (const { element } of parts.slice(0, STAGGER_MAX)) expect(element.animations).toHaveLength(1);
    // The eighth is the last that sets off, STAGGER_STEP after the seventh, and what is in place from the start does not wait for it.
    expect(delays(parts).slice(0, STAGGER_MAX)).toEqual(Array.from({ length: STAGGER_MAX }, (_, turn) => turn * STAGGER_STEP));
  });

  it("take no turn and no box where they are not there: a button that is nothing, or undefined, is none, and the others come after the title as they are", () => {
    const parts = placed(stateBlock({ icon: "error", title: "Failed", actions: [undefined, nothing, "Retry", "", null, false, "Again"] }));
    expect(kinds(parts)).toEqual(["icon", "title", "button", "button"]);
    expect(turnsOf(parts)).toEqual([0, 1, 2, 3]);
    // The buttons that there are, in the order that they were given.
    expect(flat(stateBlock({ error: true, icon: "error", title: "Failed", actions: [undefined, nothing, "Retry", false, "Again"] }))).toMatch(/<div class="stateactions"><div class="stateaction" >Retry<\/div><div class="stateaction" >Again<\/div><\/div>/);
  });

  it("have a box of the row only where something is given: none for an empty list, and for none; one that is given but is not there, as before, has the box empty and no turn", () => {
    for (const actions of [undefined, [], false, ""]) {
      const block = stateBlock({ icon: "dns", title: "Empty", actions });
      expect(flat(block), String(actions)).not.toContain("stateactions");
      expect(kinds(placed(block))).toEqual(["icon", "title"]);
    }
    // The box that was always drawn for a button that is not there, which the page of a project in a read-only environment has, is drawn as it was: empty.
    const given = stateBlock({ icon: "folder-code", title: "No file", actions: nothing });
    expect(flat(given)).toContain('<div class="stateactions"></div>');
    expect(kinds(placed(given))).toEqual(["icon", "title"]);
    expect(flat(stateBlock({ icon: "folder-code", title: "No file", actions: [nothing] }))).toContain('<div class="stateactions"></div>');
  });

  it("are held in the box of the row, each in a box of its own in the order given, which has no attribute of its own: the order of the keyboard and the names are those of the buttons", () => {
    const block = stateBlock({
      icon: "download",
      title: "vfox is not installed",
      body: "Install it.",
      actions: [
        html`<button type="button" class="btn primary" id="first" data-install>Install</button>`,
        html`<button type="button" class="btn outline" id="second" data-act>Retry</button>`,
        html`<a class="btn text" id="third" data-guide href="https://vfox.dev/">Guide</a>`,
      ],
    });
    const markup = flat(block);
    // One row, which holds each button in a box with nothing on it but its class: no role, no name, no tab stop, and no attribute of the row on the row either.
    const row = markup.match(/<div class="stateactions">(.*)<\/div> <\/div>$/)![1];
    expect([...row.matchAll(/<div class="stateaction" ?>/g)]).toHaveLength(3);
    expect(markup).not.toMatch(/class="stateaction[s]?"[^>]*(role|aria-|tabindex|title|data-)/);
    expect(row).toMatch(/^<div class="stateaction" ><button[^>]*id="first"[^>]*>Install<\/button><\/div><div class="stateaction" ><button[^>]*id="second"[^>]*>Retry<\/button><\/div><div class="stateaction" ><a [^>]*id="third"[^>]*>Guide<\/a><\/div>$/);
    // The order of the page is the order that they were given in, and so the order of the keyboard.
    expect([...markup.matchAll(/ id="(first|second|third)"/g)].map(([, id]) => id)).toEqual(["first", "second", "third"]);
  });

  it("have a turn each in the order of the page, which is the order that they were given in: the first button is not the last to come", () => {
    const parts = placed(stateBlock({ icon: "download", title: "No vfox", actions: ways(3) }));
    const buttons = parts.filter(({ open }) => /stateaction"/.test(open));
    expect(delays(buttons)).toEqual([2, 3, 4].map((turn) => turn * STAGGER_STEP));
  });

  it("set off one after the other, frame after frame: the first is on its way while the second waits, and every button is in its place at the end", () => {
    const parts = placed(stateBlock({ icon: "dns", title: "Not connected", body: "Connect to it.", actions: ways(3) }));
    const buttons = parts.slice(3).map(({ element }) => element);
    const opacity = (index: number, ms: number) => valueAt(buttons[index], "opacity", ms);
    const rise = (index: number, ms: number) => valueAt(buttons[index], "transform", ms);
    const first = 3 * STAGGER_STEP;
    // Each is held where it starts, transparent and STAGGER_RISE below its place, until its own turn comes.
    for (let index = 0; index < buttons.length; index++) {
      expect([opacity(index, 0), rise(index, 0)], `button ${index} as the block is drawn`).toEqual([0, STAGGER_RISE]);
      expect([opacity(index, first + index * STAGGER_STEP), rise(index, first + index * STAGGER_STEP)], `button ${index} at its turn`).toEqual([0, STAGGER_RISE]);
    }
    expect(opacity(0, first + FRAME)).toBeGreaterThan(0);
    expect(opacity(1, first + FRAME)).toBe(0);
    expect(opacity(1, first + STAGGER_STEP + FRAME)).toBeGreaterThan(0);
    expect(opacity(2, first + STAGGER_STEP + FRAME)).toBe(0);
    expect(opacity(2, first + 2 * STAGGER_STEP + FRAME)).toBeGreaterThan(0);
    // An earlier one is at least as far on as a later one in every frame, and none goes back: they come in turn, and do not tie.
    const total = ENTRANCE(parts.length);
    let before = buttons.map(() => 0);
    for (let ms = 0; ms <= total + FRAME; ms += FRAME) {
      const now = buttons.map((_, index) => opacity(index, ms));
      now.forEach((value, index) => {
        expect(value, `button ${index} at ${Math.round(ms)} ms`).toBeGreaterThanOrEqual(before[index] - 1e-9);
        if (index > 0) expect(now[index - 1], `button ${index - 1} against ${index} at ${Math.round(ms)} ms`).toBeGreaterThanOrEqual(value - 1e-9);
      });
      before = now;
    }
    for (let index = 0; index < buttons.length; index++) expect([opacity(index, total + FRAME), rise(index, total + FRAME)], `button ${index} at the end`).toEqual([1, 0]);
  });

  it("are in their places at once for a person who asks for less motion, and play nothing", () => {
    reduce(true);
    for (const parts of [placed(stateBlock({ icon: "dns", title: "Not connected", body: "Connect.", actions: ways(3) })), placed(stateBlock({ icon: "dns", title: "x", actions: ways(5) }))]) {
      expect(parts.length).toBeGreaterThan(4);
      for (const { element } of parts) expect(element.animations).toEqual([]);
    }
  });

  it("come in once, however many times the page draws the block again, and again for the boxes that a page makes anew", () => {
    const made = () => stateBlock({ icon: "dns", title: "Not connected", body: "Connect.", actions: ways(3) });
    const first = turns(made()).map(({ ref }) => {
      const element = node(page, "div");
      ref(element as unknown as Element);
      return { element, ref };
    });
    // lit-html calls the `ref` of the node that it keeps each time that the page is drawn: the boxes that it keeps play nothing more.
    for (const { element, ref } of first) {
      ref(element as unknown as Element);
      ref(undefined);
    }
    turns(made()).forEach(({ ref }, index) => ref(first[index].element as unknown as Element));
    for (const [index, { element }] of first.entries()) expect(element.animations, `part ${index}`).toHaveLength(1);
    // The boxes of a block that the page makes anew come in again, each on its turn.
    expect(delays(placed(made()))).toEqual([0, 1, 2, 3, 4, 5].map((turn) => turn * STAGGER_STEP));
  });

  it("are Web Animations of the browser: no frame is asked of the screen and no timer is set, at the start and at rest", () => {
    vi.useFakeTimers();
    const frame = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frame);
    try {
      placed(stateBlock({ icon: "dns", title: "Not connected", body: "Connect.", actions: ways(4) }));
      expect(frame).not.toHaveBeenCalled();
      expect(vi.getTimerCount()).toBe(0);
      vi.advanceTimersByTime(60_000);
      expect(frame).not.toHaveBeenCalled();
      expect(vi.getTimerCount()).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("the badge of the page that has nothing to list", () => {
  it("comes in as the icon of an empty state does, and the title after it, STAGGER_STEP later", () => {
    const parts = placed(calmState("notices-empty", "notifications", "No notices"));
    expect(parts.map(({ open }) => open)).toEqual([expect.stringContaining('class="calm badge"'), expect.stringContaining("<h2")]);
    expect(delays(parts)).toEqual([0, STAGGER_STEP]);
    const [badge, title] = parts.map(({ element }) => element);
    expect(valueAt(badge, "opacity", FRAME)).toBeGreaterThan(0);
    expect(valueAt(title, "opacity", FRAME)).toBe(0);
    expect(valueAt(title, "opacity", STAGGER_STEP + FRAME)).toBeGreaterThan(0);
    for (const element of [badge, title]) {
      expect(numbersOf(element.animations[0].keyframes[0], "transform")).toEqual([STAGGER_RISE]);
      expect([valueAt(element, "opacity", ENTRANCE(2) + FRAME), valueAt(element, "transform", ENTRANCE(2) + FRAME)]).toEqual([1, 0]);
    }
  });
});
