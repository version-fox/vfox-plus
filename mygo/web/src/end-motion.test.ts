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

// The end of the row of a tool of a project that turns into the next (end-motion.ts), read as the browser plays it: the keyframes of what
// goes and of what comes, frame after frame, on a clock that the test turns. The page has no browser here; its elements are the little that
// the motion reads and writes (motion-fake.ts), and the row is drawn as lit-html draws one: the part of the element is set first, with the
// end that is there still in the row, and the template then replaces it. The desktop's twin is endMotion of mygo/ui/pages/tools.go.

import { PartType, type ElementPart } from "lit-html/directive.js";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ended, endTime, goesAt, goFrames, popFrames } from "./end-motion";
import { settleTime } from "./motion";
import { at, FakeDocument, FakeNode, FRAME, node, walk } from "./motion-fake";
import { SPRINGS } from "./spring";
import { eased, round } from "./spring-frames";

// What the person asks of the motion, which the tests turn.
const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
}));

let page: FakeDocument;
let frames: ReturnType<typeof vi.fn>;

beforeEach(() => {
  // Nothing runs to make a motion: no timer and no frame is ever asked for.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  motion.reduced = false;
  page = new FakeDocument();
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const flush = () => vi.advanceTimersByTimeAsync(0);

type Update = { update(part: ElementPart, values: unknown[]): unknown };

/** A row of a tool whose end is drawn as lit-html draws it, with the directive that watches the end on the element that holds it. */
class Row {
  /** The element of the end: at 300, 20 in the page, 220 wide and 40 high, as the row lays it out. */
  readonly trail = node(page, "span", "trail toolend", { left: 300, top: 20, width: 220, height: 40 }, page.body);
  private readonly directive: Update;
  private shown: FakeNode | null = null;

  constructor(readonly menu: FakeNode | null = null) {
    const made = ended({ kind: "", pops: false }) as unknown as { _$litDirective$: new (info: { type: number }) => Update };
    this.directive = new made._$litDirective$({ type: PartType.ELEMENT });
    if (menu) this.trail.append(menu);
  }

  /** Draws the end `next` (none where the row shows nothing): the part of the element is set first, and then the template swaps what it drew. */
  draw(kind: string, pops: boolean, next: FakeNode | null): void {
    this.directive.update({ element: this.trail } as unknown as ElementPart, [{ kind, pops }]);
    if (next === this.shown) return;
    this.shown?.remove();
    if (next) this.trail.prepend(next);
    this.shown = next;
  }

  /** What is in the line of the row: all but the copies of what went, which are out of it. */
  inLine(): FakeNode[] {
    return this.trail.children.filter((child) => child.style.position !== "absolute");
  }

  /** The copies of what went, which are still there. */
  copies(): FakeNode[] {
    return this.trail.children.filter((child) => child.classes.has("leaving"));
  }
}

/** The bar of a task, 192 wide at 328, 24 in the page, with the button that cancels the task. */
function bar(): FakeNode {
  const busy = node(page, "span", "busy", { left: 328, top: 24, width: 192, height: 32 });
  node(page, "span", "progressline", { left: 328, top: 24, width: 150, height: 32 }, busy);
  const cancel = node(page, "button", "iconbtn sm", { left: 488, top: 24, width: 32, height: 32 }, busy);
  cancel.setAttribute("data-cancel-tool", "5");
  return busy;
}

/** The check of a tool that is in effect, 24 wide. */
const check = (): FakeNode => node(page, "span", "fine", { left: 436, top: 28, width: 24, height: 24 });

/** The button that installs a tool. */
const install = (): FakeNode => node(page, "button", "btn tonal", { left: 392, top: 20, width: 88, height: 40 });

/** The menu of a tool, which is at the end of its row. */
function menuOf(): FakeNode {
  const menu = node(page, "button", "iconbtn", { left: 480, top: 20, width: 40, height: 40 });
  menu.setAttribute("data-tool-menu", "nodejs");
  return menu;
}

describe("the numbers of the end of a row", () => {
  it("are as long as the fast spatial spring takes to settle, the spring of the desktop's endMotion", () => {
    expect(endTime()).toBe(settleTime(SPRINGS.fastSpatial) * 1000);
  });

  it("have what goes shrink from 1 to nothing along a cubic that eases out, and be nothing from then on", () => {
    expect(goesAt(0)).toBe(1);
    expect(goesAt(endTime() / 2000)).toBeCloseTo(0.125, 10);
    expect(goesAt(endTime() / 1000)).toBe(0);
    expect(goesAt((endTime() / 1000) * 3)).toBe(0);
    // A time before the start is the start.
    expect(goesAt(-1)).toBe(1);
  });

  it("make the keyframes of what goes and of what comes of `transform` alone, with the last keyframe where each is to end", () => {
    for (const frames of [goFrames(), popFrames()]) {
      for (const keyframe of frames) expect(Object.keys(keyframe).sort()).toEqual(["offset", "transform"]);
      expect(frames[0].offset).toBe(0);
      expect(frames[frames.length - 1].offset).toBe(1);
    }
    expect(goFrames()[0].transform).toBe("scale(1)");
    expect(goFrames()[goFrames().length - 1].transform).toBe("scale(0)");
    expect(popFrames()[0].transform).toBe("scale(0)");
    expect(popFrames()[popFrames().length - 1].transform).toBe("scale(1)");
  });
});

describe("the bar of a task that turns into the check", () => {
  it("shrinks away on a cubic as the check pops in on the spring, frame after frame, and the page is left as it was", async () => {
    const menu = menuOf();
    const row = new Row(menu);
    const busy = bar();
    row.draw("task", false, busy);
    // The first drawing is no change: the bar is in its place at once.
    expect(busy.animations).toHaveLength(0);
    expect(row.copies()).toHaveLength(0);

    const done = check();
    row.draw("fine", true, done);
    await flush();

    // What goes is a copy of the bar, over the box that the bar had in the row (28 from its start and 4 from its top), which takes no
    // input and which assistive technology does not see; the menu of the tool is not copied.
    const [copy] = row.copies();
    expect(row.copies()).toHaveLength(1);
    // The copy is the last of the row, after what is live: what the row holds is found first where it is live (the next test).
    expect(row.trail.children).toEqual([done, menu, copy]);
    expect(copy.classes.has("busy")).toBe(true);
    expect(copy.children.map((child) => child.className)).toEqual(["progressline", "iconbtn sm"]);
    expect(copy.getAttribute("aria-hidden")).toBe("true");
    expect(copy.inert).toBe(true);
    expect([copy.style.position, copy.style.left, copy.style.top, copy.style.width, copy.style.height]).toEqual(["absolute", "28px", "4px", "192px", "32px"]);
    // The row is laid out as it is to be from the first frame: the check and the menu are all that is in the line.
    expect(row.inLine()).toEqual([done, menu]);
    expect(menu.animations).toHaveLength(0);

    // Each plays one motion, as long as the spring takes to settle, which is transform alone: no fade of what is as wide as a bar.
    expect(copy.animations).toHaveLength(1);
    expect(done.animations).toHaveLength(1);
    const going = copy.animations[0];
    const coming = done.animations[0];
    expect(going.options).toMatchObject({ duration: endTime(), fill: "forwards" });
    expect(coming.options).toMatchObject({ duration: endTime(), fill: "backwards" });
    for (const animation of [going, coming]) {
      for (const keyframe of animation.keyframes) expect(Object.keys(keyframe).sort()).toEqual(["offset", "transform"]);
    }

    // Frame after frame, as the compositor draws them: the bar by the cubic, the check by the spring.
    const spring = SPRINGS.fastSpatial;
    for (let ms = 0; ms <= endTime(); ms += FRAME) {
      expect(at(going, "transform", ms), `the bar at ${ms.toFixed(1)} ms`).toBeCloseTo(round((1 - ms / endTime()) ** 3, 5), 4);
      expect(at(coming, "transform", ms), `the check at ${ms.toFixed(1)} ms`).toBeCloseTo(round(eased(spring, ms / 1000), 5), 4);
    }

    // The bar is whole at the first frame and nothing at the last; it never grows, and never goes past nothing (which would turn it inside out).
    const shrinking = walk(going, "transform");
    expect(shrinking[0]).toBe(1);
    expect(shrinking[shrinking.length - 1]).toBe(0);
    for (let frame = 1; frame < shrinking.length; frame++) expect(shrinking[frame]).toBeLessThanOrEqual(shrinking[frame - 1]);
    expect(Math.min(...shrinking)).toBeGreaterThanOrEqual(0);
    // The check is nothing at the first frame, goes past its size a little and settles at it exactly.
    const popping = walk(coming, "transform");
    expect(popping[0]).toBe(0);
    expect(Math.max(...popping)).toBeGreaterThan(1.05);
    expect(Math.max(...popping)).toBeLessThan(1.15);
    expect(popping[popping.length - 1]).toBe(1);

    // Where the bar has shrunk away its copy is taken away, and the row holds what it holds.
    going.finish();
    expect(copy.parentElement).toBeNull();
    expect(row.trail.children).toEqual([done, menu]);
    coming.finish();
    expect(row.trail.children).toEqual([done, menu]);
    expect(done.animations).toHaveLength(1);
  });

  it("takes its copy away where the motion is cancelled too, as the browser does when the element is taken from the page", async () => {
    const row = new Row();
    row.draw("task", false, bar());
    row.draw("fine", true, check());
    await flush();
    const [copy] = row.copies();
    copy.animations[0].cancel();
    expect(row.copies()).toHaveLength(0);
    expect(copy.parentElement).toBeNull();
  });

  it("copies a bar that has the shape of the template, with no part of the row but its end", async () => {
    const row = new Row(menuOf());
    row.draw("task", false, bar());
    const done = check();
    row.draw("fine", true, done);
    await flush();
    const [copy] = row.copies();
    // The copy is of the bar, whole; what takes its place is the check that the template drew, which is not a copy.
    expect(copy).not.toBe(done);
    expect(copy.classes.has("fine")).toBe(false);
    expect(done.classes.has("leaving")).toBe(false);
    expect(done.getAttribute("aria-hidden")).toBeNull();
    expect(done.inert).toBe(false);
  });

  // The identifiers of what a row holds (data-cancel-tool, data-install-tool, data-use-tool, data-use-more) are those of its copy too, which has no
  // listener since cloning copies none: a query for one that found the copy first would press a button that does nothing, for the length of the
  // motion. Every other copy of what goes is put after what is live, as is the copy of a tab (tab-motion.ts).
  it("has the first match for what the row holds be what is live, not the copy of what went, which holds the same identifiers and has no listener", async () => {
    const menu = menuOf();
    const row = new Row(menu);
    row.draw("task", false, bar());
    row.draw("fine", true, check());
    await flush();
    // The next task begins while the copy of the first bar shrinks: its button and the copy's carry the attribute of a task, and the two differ
    // only in what is live.
    const live = bar();
    const cancel = live.children[1];
    cancel.setAttribute("data-cancel-tool", "6");
    let pressed = 0;
    cancel.addEventListener("click", () => pressed++);
    row.draw("task", false, live);
    await flush();

    const [bar5, check5] = row.copies();
    expect(row.trail.children).toEqual([live, menu, bar5, check5]);
    const found = row.trail.querySelector("[data-cancel-tool]");
    expect(found).toBe(cancel);
    expect(found?.getAttribute("data-cancel-tool")).toBe("6");
    found?.dispatch("click");
    expect(pressed).toBe(1);
    // The copy of the first bar is in the row too, with the identifier of its task, after the live one, and with nothing to press.
    const all = row.trail.querySelectorAll("[data-cancel-tool]");
    expect(all.map((one) => one.getAttribute("data-cancel-tool"))).toEqual(["6", "5"]);
    expect(all[1].listenerCount()).toBe(0);
    expect(all[1].closest(".leaving")).toBe(bar5);
  });
});

describe("the other ends of a row", () => {
  it("turn the offer into the bar of its task: the bar is there at once, as it was, and the offer shrinks away", async () => {
    const row = new Row(menuOf());
    const button = install();
    row.draw("install", true, button);
    const busy = bar();
    row.draw("task", false, busy);
    await flush();
    expect(busy.animations).toHaveLength(0);
    const [copy] = row.copies();
    expect(copy.classes.has("btn")).toBe(true);
    expect(copy.animations).toHaveLength(1);
    expect(at(copy.animations[0], "transform", 0)).toBe(1);
    expect(at(copy.animations[0], "transform", endTime())).toBe(0);
  });

  it("turn the check into the offer when the tool is missing again: the check goes and the button pops in", async () => {
    const row = new Row(menuOf());
    row.draw("fine", true, check());
    const button = install();
    row.draw("install", true, button);
    await flush();
    const [copy] = row.copies();
    expect(copy.classes.has("fine")).toBe(true);
    expect(button.animations).toHaveLength(1);
    expect(at(button.animations[0], "transform", 0)).toBe(0);
    expect(at(button.animations[0], "transform", endTime())).toBe(1);
  });

  it("turn the bar into nothing where the task ends and there is nothing to offer: the bar goes, and nothing pops", async () => {
    const menu = menuOf();
    const row = new Row(menu);
    row.draw("task", false, bar());
    row.draw("none", false, null);
    await flush();
    expect(row.copies()).toHaveLength(1);
    expect(row.inLine()).toEqual([menu]);
    expect(menu.animations).toHaveLength(0);
    row.copies()[0].animations[0].finish();
    expect(row.trail.children).toEqual([menu]);
  });

  it("pop in what comes where nothing went: an offer after a row that showed nothing", async () => {
    const row = new Row();
    row.draw("none", false, null);
    const button = install();
    row.draw("install", true, button);
    await flush();
    expect(row.copies()).toHaveLength(0);
    expect(button.animations).toHaveLength(1);
    expect(at(button.animations[0], "transform", 0)).toBe(0);
  });

  it("move nothing for a row that is drawn again as what it was, however often, nor for the first drawing of a row", async () => {
    const row = new Row(menuOf());
    const done = check();
    row.draw("fine", true, done);
    row.draw("fine", true, done);
    row.draw("fine", true, done);
    await flush();
    expect(done.animations).toHaveLength(0);
    expect(row.copies()).toHaveLength(0);
    expect(row.trail.children).toHaveLength(2);
  });

  it("go on with the ends one after the other when the end changes again while the first change plays: each copy is of what was there", async () => {
    const row = new Row(menuOf());
    row.draw("task", false, bar());
    const done = check();
    row.draw("fine", true, done);
    await flush();
    const first = row.copies()[0];
    const button = install();
    row.draw("install", true, button);
    await flush();
    // The check, in the middle of its pop, goes as a copy of its own; the copy of the bar goes on shrinking, and is not copied again. Each
    // copy comes after what is live and after the copies that were there, in the order in which they went.
    const [still, second] = row.copies();
    expect(row.copies()).toHaveLength(2);
    expect(row.trail.children).toEqual([button, row.menu, first, second]);
    expect(still).toBe(first);
    expect(second.classes.has("fine")).toBe(true);
    expect(still.classes.has("busy")).toBe(true);
    expect(button.animations).toHaveLength(1);
    expect(first.animations).toHaveLength(1);
    expect(second.animations).toHaveLength(1);
    first.animations[0].finish();
    second.animations[0].finish();
    expect(row.copies()).toHaveLength(0);
    expect(row.inLine()).toEqual([button, row.menu].filter((one): one is FakeNode => one !== null));
  });
});

describe("the end of a row that cannot or need not move", () => {
  it("changes at once for a person who asks for less motion: no copy, nothing played, and the change is remembered for the next", async () => {
    const row = new Row(menuOf());
    row.draw("task", false, bar());
    motion.reduced = true;
    const done = check();
    row.draw("fine", true, done);
    await flush();
    expect(row.copies()).toHaveLength(0);
    expect(done.animations).toHaveLength(0);
    // With the motion back, what the row showed is what it showed last, though no one saw it move.
    motion.reduced = false;
    const button = install();
    row.draw("install", true, button);
    await flush();
    expect(row.copies()).toHaveLength(1);
    expect(row.copies()[0].classes.has("fine")).toBe(true);
    expect(button.animations).toHaveLength(1);
  });

  it("plays nothing for a row that is not in the page when the drawing is over", async () => {
    const row = new Row(menuOf());
    row.draw("task", false, bar());
    const done = check();
    row.draw("fine", true, done);
    // The page went on to another before the microtask.
    row.trail.detached = true;
    await flush();
    expect(row.copies()).toHaveLength(0);
    expect(done.animations).toHaveLength(0);
  });

  it("leaves the end as the template drew it where the element cannot animate", async () => {
    const row = new Row(menuOf());
    row.draw("task", false, bar());
    (row.trail as unknown as { animate?: unknown }).animate = undefined;
    const done = check();
    row.draw("fine", true, done);
    await flush();
    expect(row.copies()).toHaveLength(0);
    expect(done.animations).toHaveLength(0);
    expect(row.inLine()).toHaveLength(2);
  });

  it("does not copy a row that is not in the page when the end changes: there is no box to keep", async () => {
    const row = new Row(menuOf());
    row.draw("task", false, bar());
    row.trail.detached = true;
    row.draw("fine", true, check());
    await flush();
    expect(row.copies()).toHaveLength(0);
  });
});

describe("the animations of the style sheet that a bar has", () => {
  /** A bar that slides its fill (an indeterminate one) and has a wave that swells, whose copy starts both over. */
  function sliding() {
    const busy = bar();
    const slide = { animationName: "slide", currentTime: 440 as number | null };
    // An animation that a script plays has no name of the style sheet, and is not one of those that the copy starts over.
    const script = { currentTime: 90 as number | null };
    (busy as unknown as { getAnimations: () => unknown[] }).getAnimations = () => [slide, script];
    const started = { animationName: "slide", currentTime: 0 as number | null };
    const swell = { animationName: "swell", currentTime: 0 as number | null };
    const made = { animationName: undefined as string | undefined, currentTime: 0 as number | null };
    const clone = busy.cloneNode.bind(busy);
    busy.cloneNode = (deep?: boolean) => {
      const copy = clone(deep);
      (copy as unknown as { getAnimations: () => unknown[] }).getAnimations = () => [started, swell, made];
      return copy;
    };
    return { busy, started, swell, made };
  }

  it("go on in the copy from where they were, so that the fill of an indeterminate bar does not jump back as the bar shrinks", async () => {
    const row = new Row();
    const { busy, started, swell, made } = sliding();
    row.draw("task", false, busy);
    row.draw("fine", true, check());
    await flush();
    expect(started.currentTime).toBe(440);
    // An animation that the bar did not have, and one that a script plays, are left as they are.
    expect(swell.currentTime).toBe(0);
    expect(made.currentTime).toBe(0);
  });
});

describe("the style sheet of the end of a row", () => {
  // The copy is out of the line and over its box by what the script sets on it; what the style sheet adds is that the row is its frame, that
  // the copy has no margin of the end that it was, and that the wave of its bar is not drawn again as the bar was. The copy is the last of the
  // row, and so would be drawn over what comes (the later of two that are positioned is the upper): what is live is a layer above it, of the
  // layers of the row, which go no further than the row.
  it("positions the row that holds the end, and holds the copy where it was, without a wave that swells again", async () => {
    const { readFileSync } = await import("node:fs");
    const sheet = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
    expect(sheet).toMatch(/\.toolend\{position:relative;isolation:isolate\}/);
    expect(sheet).toMatch(/\.toolend>:not\(\.leaving\)\{position:relative;z-index:1\}/);
    expect(sheet).toMatch(/\.toolend>\.leaving\{margin:0\}/);
    expect(sheet).toMatch(/\.toolend>\.leaving \.fill path\{animation:none\}/);
    // What leaves takes no input, as every copy of what goes does.
    expect(sheet).toMatch(/\.leaving\{pointer-events:none!important\}/);
  });
});
