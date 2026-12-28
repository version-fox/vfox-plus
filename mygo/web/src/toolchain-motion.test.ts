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

// The motion of the plugins and of the sheet of the plan (toolchain-motion.ts, plan-motion.ts), read as the browser plays it: the
// keyframes of each, frame after frame, on a clock that the test turns. The page has no browser here; its elements are the little that
// the motions read and write (motion-fake.ts). The desktop's and the phone's tests of the same motions are
// mygo/ui/toolchain_motion_test.go and mygo/phone/screens/toolchain_motion_test.go.

import { PartType, type ElementPart } from "lit-html/directive.js";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { settleTime, STAGGER_MAX, STAGGER_RISE, STAGGER_STEP } from "./motion";
import { at, FakeDocument, node, numbersOf, played, walk, type FakeNode } from "./motion-fake";
import { crossfade, grow, STEP_FRAME, watchSheet, type Watching } from "./plan-motion";
import { SPRINGS } from "./spring";
import {
  arrive,
  arrives,
  arriveOnce,
  becameGlobal,
  CHECK_WINDOW,
  forgetToolchain,
  heldGlobal,
  holdUse,
  isFilling,
  noteWork,
  riseIn,
  SIDE_FROM,
  slideIn,
  stamp,
  STAMP_FROM,
  stamped,
  WIPE_EDGE,
  wipe,
  workedRecently,
} from "./toolchain-motion";

// What the person asks of the motion, which the tests turn.
const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
}));

let frames: ReturnType<typeof vi.fn>;

beforeEach(() => {
  // Nothing runs to make a motion: no timer and no frame is ever asked for.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  motion.reduced = false;
  forgetToolchain();
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const asElement = (n: FakeNode): HTMLElement => n as unknown as HTMLElement;
const asElements = (nodes: FakeNode[]): HTMLElement[] => nodes as unknown as HTMLElement[];
const last = <T>(items: T[]): T => items[items.length - 1];
const flush = () => vi.advanceTimersByTimeAsync(0);

/** The directive that a result of `arrives` or `stamped` asks for, made for an element, and the values that it is given. */
function directiveOf(result: unknown) {
  const made = result as { _$litDirective$: new (info: { type: number }) => { update(part: ElementPart, values: unknown[]): unknown }; values: unknown[] };
  return { directive: new made._$litDirective$({ type: PartType.ELEMENT }), values: made.values };
}

/** A list of `count` rows, 56 tall, in a pane of a page. */
function listOf(page: FakeDocument, count: number) {
  const pane = node(page, "div", "tabpane", { left: 0, top: 0, width: 600, height: 900 }, page.body);
  const list = node(page, "div", "list", { left: 0, top: 0, width: 600, height: count * 56 }, pane);
  const rows = Array.from({ length: count }, (_, i) => node(page, "div", "nrow", { left: 0, top: i * 56, width: 600, height: 56 }, list));
  return { pane, list, rows };
}

// ---------------------------------------------------------------------------------------------------------------------
// The numbers

describe("the numbers of the desktop and the phone", () => {
  it("are the ones that mygo/ui/pages/toolchain_motion.go has: the Go tests read this file", () => {
    expect(SIDE_FROM).toBe(24);
    expect(STAMP_FROM).toBe(0.5);
    expect(CHECK_WINDOW).toBe(5000);
    expect(WIPE_EDGE).toBe(20);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The rows

describe("the rows of a tab", () => {
  it("come in from the end for the tab that is after the one that went, and from the start for the one before", () => {
    const page = new FakeDocument();
    const { rows } = listOf(page, 3);
    for (const side of [1, -1]) {
      const playing = slideIn(asElements(rows), side).map(played);
      expect(playing).toHaveLength(3);
      for (const animation of playing) {
        const first = numbersOf(animation.keyframes[0], "transform")[0];
        expect(first).toBeCloseTo(side * SIDE_FROM, 3);
        expect(numbersOf(last(animation.keyframes), "transform")[0]).toBeCloseTo(0, 5);
        expect(animation.keyframes[0].opacity).toBe(0);
        expect(last(animation.keyframes).opacity).toBe(1);
      }
    }
  });

  it("set off one after the other, STAGGER_STEP apart, holding where they start until their turns, and the first eight take part", () => {
    const page = new FakeDocument();
    const { rows } = listOf(page, 12);
    const playing = slideIn(asElements(rows), 1).map(played);
    expect(playing).toHaveLength(STAGGER_MAX);
    playing.forEach((animation, index) => {
      expect(animation.options.delay).toBe(index * STAGGER_STEP);
      expect(animation.options.fill).toBe("backwards");
    });
    expect(rows.slice(STAGGER_MAX).every((row) => row.animations.length === 0)).toBe(true);
  });

  it("settle on the default spring of space, past their places by the little that its damping lets them, and on the one of effects for the fade", () => {
    const page = new FakeDocument();
    const { rows } = listOf(page, 1);
    const animation = played(slideIn(asElements(rows), 1)[0]);
    const path = walk(animation, "transform");
    // From the end, nearer to the place in each frame until it is there, and settled exactly on it.
    let arrived = false;
    let nearest = Infinity;
    for (const x of path) {
      if (Math.abs(x) < 1) arrived = true;
      if (!arrived) {
        expect(x).toBeLessThanOrEqual(nearest + 1e-9);
        nearest = Math.min(nearest, x);
      }
    }
    expect(Math.min(...path)).toBeGreaterThan(-SIDE_FROM * 0.15);
    expect(last(path)).toBeCloseTo(0, 5);
    // The fade does not overshoot.
    const fade = walk(animation, "opacity");
    expect(Math.max(...fade)).toBeLessThanOrEqual(1);
    expect(fade.every((value, i) => i === 0 || value >= fade[i - 1] - 1e-9)).toBe(true);
    const lasting = Math.max(settleTime(SPRINGS.defaultSpatial), settleTime(SPRINGS.defaultEffects)) * 1000;
    expect(animation.options.duration).toBeCloseTo(lasting, 3);
  });

  it("are in their places at once for a person who asks for less motion", () => {
    motion.reduced = true;
    const page = new FakeDocument();
    const { rows } = listOf(page, 3);
    expect(slideIn(asElements(rows), 1)).toEqual([]);
    expect(riseIn(asElements(rows))).toEqual([]);
    expect(arrive(asElement(rows[0]), "self", 1)).toEqual([]);
    expect(rows.every((row) => row.animations.length === 0)).toBe(true);
  });

  it("rise from below, as the rows of a list that is listed do", () => {
    const page = new FakeDocument();
    const { rows } = listOf(page, 3);
    const playing = riseIn(asElements(rows)).map(played);
    expect(playing).toHaveLength(3);
    playing.forEach((animation, index) => {
      expect(numbersOf(animation.keyframes[0], "transform")[0]).toBeCloseTo(STAGGER_RISE, 3);
      expect(animation.options.delay).toBe(index * STAGGER_STEP);
    });
  });
});

describe("what an element that was just made brings in", () => {
  it("is the rows of the tab that it is, from the side; the children of a list, rising; or itself, from the end", () => {
    const page = new FakeDocument();
    const { pane, list, rows } = listOf(page, 3);
    expect(arrive(asElement(pane), "side", 1)).toHaveLength(3);
    expect(rows.every((row) => row.animations.length === 1)).toBe(true);
    expect(numbersOf(rows[0].animations[0].keyframes[0], "transform")[0]).toBeCloseTo(SIDE_FROM, 3);
    const other = listOf(page, 2);
    expect(arrive(asElement(other.list), "rise")).toHaveLength(2);
    expect(numbersOf(other.rows[0].animations[0].keyframes[0], "transform")[0]).toBeCloseTo(STAGGER_RISE, 3);
    const alone = node(page, "span", "busy", { left: 0, top: 0, width: 80, height: 40 }, page.body);
    expect(arrive(asElement(alone), "self", 1)).toHaveLength(1);
    expect(numbersOf(alone.animations[0].keyframes[0], "transform")[0]).toBeCloseTo(SIDE_FROM, 3);
    expect(list.animations).toHaveLength(0);
  });

  it("is left to the page while a page comes: its elements enter by themselves, and are not to come twice", () => {
    const page = new FakeDocument();
    page.root.dataset.motion = "forward";
    const { pane, list } = listOf(page, 3);
    expect(arrive(asElement(pane), "side", 1)).toEqual([]);
    expect(arrive(asElement(list), "rise")).toEqual([]);
  });

  it("comes once for an element, whatever the number of times that the page is drawn", async () => {
    const page = new FakeDocument();
    const { list, rows } = listOf(page, 3);
    arriveOnce(asElement(list), "rise");
    arriveOnce(asElement(list), "rise");
    await flush();
    expect(rows.map((row) => row.animations.length)).toEqual([1, 1, 1]);
    arriveOnce(asElement(list), "rise");
    await flush();
    expect(rows.map((row) => row.animations.length)).toEqual([1, 1, 1]);
  });

  it("is asked for by a directive of the element, which plays it once, after the page has drawn", async () => {
    const page = new FakeDocument();
    const { list, rows } = listOf(page, 2);
    const { directive, values } = directiveOf(arrives("rise"));
    const part = { element: list } as unknown as ElementPart;
    directive.update(part, values);
    expect(rows.every((row) => row.animations.length === 0), "nothing before the page has drawn").toBe(true);
    await flush();
    expect(rows.map((row) => row.animations.length)).toEqual([1, 1]);
    directive.update(part, values);
    await flush();
    expect(rows.map((row) => row.animations.length)).toEqual([1, 1]);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The stamp

describe("the mark that is stamped on", () => {
  it("starts at half of its size and transparent, goes a little past its size on the quick spring of space, and settles on it", () => {
    const page = new FakeDocument();
    const mark = node(page, "span", "currentmark", { left: 0, top: 0, width: 24, height: 24 }, page.body);
    const animation = played(stamp(asElement(mark)));
    const scale = walk(animation, "transform");
    expect(scale[0]).toBeCloseTo(STAMP_FROM, 5);
    expect(Math.max(...scale)).toBeGreaterThan(1.02);
    expect(Math.max(...scale)).toBeLessThan(1.25);
    expect(last(scale)).toBeCloseTo(1, 5);
    // In between, it grows through the sizes.
    expect(scale.filter((size) => size > 0.6 && size < 0.99).length).toBeGreaterThanOrEqual(2);
    // The fade is the quick spring of effects, which does not overshoot.
    const fade = walk(animation, "opacity");
    expect(fade[0]).toBe(0);
    expect(Math.max(...fade)).toBeLessThanOrEqual(1);
    expect(last(fade)).toBe(1);
    expect(animation.options.duration).toBeCloseTo(Math.max(settleTime(SPRINGS.fastSpatial), settleTime(SPRINGS.fastEffects)) * 1000, 3);
  });

  it("is in its place at once for a person who asks for less motion", () => {
    motion.reduced = true;
    const page = new FakeDocument();
    const mark = node(page, "span", "currentmark", { left: 0, top: 0, width: 24, height: 24 }, page.body);
    expect(stamp(asElement(mark))).toBeUndefined();
    expect(mark.animations).toHaveLength(0);
  });

  it("is asked for by a directive of the mark, which stamps it once, and only where the mark has just come to be", async () => {
    const page = new FakeDocument();
    const mark = node(page, "span", "currentmark", { left: 0, top: 0, width: 24, height: 24 }, page.body);
    const make = (on: boolean) => directiveOf(stamped(on));
    const part = { element: mark } as unknown as ElementPart;
    const still = make(false);
    still.directive.update(part, still.values);
    await flush();
    expect(mark.animations, "a mark that the page is made with is in its place").toHaveLength(0);
    const now = make(true);
    now.directive.update(part, now.values);
    now.directive.update(part, now.values);
    await flush();
    expect(mark.animations).toHaveLength(1);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// What the pages remember

describe("what the pages remember of what is new", () => {
  it("says which version has become the global one: not the first drawing, and not one that stays", () => {
    expect(becameGlobal("nodejs", "24.11.1"), "the first drawing is no change").toBe("");
    expect(becameGlobal("nodejs", "24.11.1")).toBe("");
    expect(becameGlobal("nodejs", "22.21.0")).toBe("22.21.0");
    expect(becameGlobal("nodejs", "22.21.0"), "it is said once").toBe("");
    expect(becameGlobal("nodejs", undefined), "a version that is given up is no mark").toBe("");
    expect(becameGlobal("nodejs", "24.11.1")).toBe("24.11.1");
    expect(becameGlobal("maven", "3.9.16"), "another plugin has its own").toBe("");
  });

  it("knows that the work on a version ended lately, for the CHECK_WINDOW that follows", () => {
    expect(workedRecently("nodejs@26.15.0", 0)).toBe(false);
    noteWork("nodejs@26.15.0", 1000);
    expect(workedRecently("nodejs@26.15.0", 1000 + CHECK_WINDOW - 1)).toBe(true);
    expect(workedRecently("nodejs@26.15.0", 1000 + CHECK_WINDOW)).toBe(false);
    forgetToolchain();
    expect(workedRecently("nodejs@26.15.0", 1000)).toBe(false);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The wipe

describe("the button that is filled across", () => {
  const split = (page: FakeDocument) => node(page, "span", "split", { left: 0, top: 0, width: 120, height: 40 }, page.body);

  it("is covered by a fill that a clip opens from its start to its end, on the default spring of effects, which does not overshoot", () => {
    const page = new FakeDocument();
    const host = split(page);
    const done = vi.fn();
    const animation = played(wipe(asElement(host), () => {}, done));
    const fill = host.children[0];
    expect(fill.getAttribute("aria-hidden")).toBe("true");
    expect(host.style.position).toBe("relative");
    const shown = walk(animation, "clipPath", 1);
    // The right edge of the clip is how much is still cut: 100 % at the start, 0 % at the end, and never past either.
    expect(shown[0]).toBeCloseTo(100, 3);
    expect(last(shown)).toBeCloseTo(0, 3);
    expect(Math.min(...shown)).toBeGreaterThanOrEqual(0);
    expect(shown.every((value, i) => i === 0 || value <= shown[i - 1] + 1e-9)).toBe(true);
    expect(shown.filter((value) => value > 1 && value < 99).length).toBeGreaterThanOrEqual(2);
    expect(String(animation.keyframes[0].clipPath)).toContain(`round ${WIPE_EDGE}px`);
    expect(animation.options.duration).toBeCloseTo(settleTime(SPRINGS.defaultEffects) * 1000, 3);
    expect(done).not.toHaveBeenCalled();
    animation.finish();
    expect(done).toHaveBeenCalledTimes(1);
    expect(host.children).toHaveLength(0);
    expect(host.style.position, "the host is as it was").toBeFalsy();
  });

  it("is held by the row until it has crossed: the row shows the button, and then the work", () => {
    const page = new FakeDocument();
    const host = split(page);
    const redraw = vi.fn();
    holdUse("nodejs@22.21.0", asElement(host), () => {}, redraw);
    expect(isFilling("nodejs@22.21.0")).toBe(true);
    expect(redraw).not.toHaveBeenCalled();
    host.children[0].animations[0].finish();
    expect(isFilling("nodejs@22.21.0")).toBe(false);
    expect(redraw).toHaveBeenCalledTimes(1);
  });

  it("goes on showing the version that was the global one as the global one, until the fill has crossed", () => {
    const page = new FakeDocument();
    const host = split(page);
    const redraw = vi.fn();
    expect(heldGlobal("nodejs")).toBeUndefined();
    holdUse("nodejs@22.21.0", asElement(host), () => {}, redraw, "24.11.1");
    expect(heldGlobal("nodejs"), "the version that was global as the button was pressed").toBe("24.11.1");
    expect(heldGlobal("maven"), "another plugin shows what it has").toBeUndefined();
    host.children[0].animations[0].finish();
    expect(heldGlobal("nodejs"), "the page shows the new global version once the fill is gone").toBeUndefined();
    // A plugin with no global version holds none: the empty name is the version that there was.
    holdUse("maven@3.9.8", asElement(split(page)), () => {}, redraw, "");
    expect(heldGlobal("maven")).toBe("");
  });

  it("is not played for a person who asks for less motion: the row shows the work at once", () => {
    motion.reduced = true;
    const page = new FakeDocument();
    const host = split(page);
    const redraw = vi.fn();
    holdUse("nodejs@22.21.0", asElement(host), () => {}, redraw, "24.11.1");
    expect(isFilling("nodejs@22.21.0")).toBe(false);
    expect(heldGlobal("nodejs")).toBeUndefined();
    expect(host.children).toHaveLength(0);
    holdUse("nodejs@22.21.0", null, () => {}, redraw, "24.11.1");
    expect(isFilling("nodejs@22.21.0")).toBe(false);
    expect(heldGlobal("nodejs")).toBeUndefined();
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The sheet of the plan

describe("the height of the sheet", () => {
  it("goes from the height of the step that went to that of the one that came on the default spring of space, with the content cut at its edge", () => {
    const page = new FakeDocument();
    const dialog = node(page, "div", "dialog", { left: 0, top: 0, width: 440, height: 360 }, page.body);
    const animation = played(grow(asElement(dialog), 200, 360));
    expect(dialog.style.overflow).toBe("hidden");
    const heights = walk(animation, "height");
    expect(heights[0]).toBeCloseTo(200, 3);
    expect(last(heights)).toBeCloseTo(360, 3);
    expect(Math.max(...heights)).toBeLessThan(360 + 160 * 0.15);
    expect(heights.filter((height) => height > 205 && height < 355).length).toBeGreaterThanOrEqual(3);
    expect(animation.options.duration).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000, 3);
    // It shrinks the same way.
    const smaller = played(grow(asElement(dialog), 360, 200));
    expect(walk(smaller, "height")[0]).toBeCloseTo(360, 3);
    expect(last(walk(smaller, "height"))).toBeCloseTo(200, 3);
    animation.finish();
    expect(dialog.style.overflow, "the dialog is as it was").toBeFalsy();
  });

  it("does not move where the height is the same, nor for a person who asks for less motion", () => {
    const page = new FakeDocument();
    const dialog = node(page, "div", "dialog", { left: 0, top: 0, width: 440, height: 360 }, page.body);
    expect(grow(asElement(dialog), 360, 360.2)).toBeUndefined();
    motion.reduced = true;
    expect(grow(asElement(dialog), 200, 360)).toBeUndefined();
    expect(dialog.animations).toHaveLength(0);
  });
});

describe("the buttons of the sheet", () => {
  function actions(page: FakeDocument, parent: FakeNode, labels: string[]) {
    const row = node(page, "div", "actions", { left: 0, top: 300, width: 400, height: 40 }, parent);
    const buttons = labels.map((label, i) => {
      const button = node(page, "button", "btn", { left: 100 * i, top: 300, width: 96, height: 40 }, row);
      button.text = label;
      return button;
    });
    return { row, buttons };
  }

  it("cross-fade: those of the step that went lie where they were and fade out, those of the step that came fade in, on the spring of effects", () => {
    const page = new FakeDocument();
    const old = actions(page, node(page, "div", "sheetstep", undefined, page.body), ["Cancel", "Preview"]);
    const now = actions(page, node(page, "div", "sheetstep", undefined, page.body), ["Cancel", "Back", "Apply"]);
    const playing = crossfade(asElement(old.row), asElement(now.row)).map(played);
    // The copy of the old row, and each button of the new one.
    expect(playing).toHaveLength(1 + 3);
    const copy = now.row.children[3];
    expect(copy.getAttribute("aria-hidden")).toBe("true");
    expect(copy.inert).toBe(true);
    expect(copy.children.map((button) => button.text)).toEqual(["Cancel", "Preview"]);
    expect(now.row.style.position).toBe("relative");
    const fading = walk(playing[0], "opacity");
    expect(fading[0]).toBe(1);
    expect(last(fading)).toBe(0);
    expect(Math.max(...fading)).toBeLessThanOrEqual(1);
    expect(fading.every((value, i) => i === 0 || value <= fading[i - 1] + 1e-9)).toBe(true);
    for (const animation of playing.slice(1)) {
      const coming = walk(animation, "opacity");
      expect(coming[0]).toBe(0);
      expect(last(coming)).toBe(1);
      expect(Math.max(...coming)).toBeLessThanOrEqual(1);
    }
    // At the half of the way both are seen: one is going and the other coming, which is no change at once.
    const half = (settleTime(SPRINGS.defaultEffects) * 1000) / 2;
    expect(at(playing[0], "opacity", half)).toBeGreaterThan(0);
    expect(at(playing[1], "opacity", half)).toBeGreaterThan(0);
    expect(at(playing[0], "opacity", half) + at(playing[1], "opacity", half)).toBeLessThan(1.5);
    // Once they have crossed, the copy is gone and the row is as it was.
    playing[0].finish();
    expect(now.row.children).toHaveLength(3);
    expect(now.row.style.position, "the row is as it was").toBeFalsy();
  });

  it("change at once for a person who asks for less motion", () => {
    motion.reduced = true;
    const page = new FakeDocument();
    const old = actions(page, node(page, "div", "sheetstep", undefined, page.body), ["Cancel", "Preview"]);
    const now = actions(page, node(page, "div", "sheetstep", undefined, page.body), ["Cancel", "Apply"]);
    expect(crossfade(asElement(old.row), asElement(now.row))).toEqual([]);
    expect(now.row.children).toHaveLength(2);
  });
});

describe("the watch of the sheet", () => {
  function sheet() {
    const page = new FakeDocument();
    const scrim = node(page, "div", "scrim open", undefined, page.body);
    scrim.id = "sheet";
    const dialog = node(page, "div", "dialog", { left: 0, top: 0, width: 440, height: 200 }, scrim);
    const body = node(page, "div", "", undefined, dialog);
    body.id = "sheetBody";
    const step = (labels: string[]) => {
      const made = node(page, "div", "sheetstep", undefined);
      const row = node(page, "div", "actions", undefined, made);
      for (const label of labels) node(page, "button", "btn", undefined, row).text = label;
      return made;
    };
    let time = 0;
    let stepped: ((removed: Node[], added: Node[]) => void) | null = null;
    let resized: ((height: number) => void) | null = null;
    const stops = { steps: vi.fn(), heights: vi.fn() };
    const watching: Watching = {
      now: () => time,
      steps: (_body, changed) => {
        stepped = changed;
        return stops.steps;
      },
      heights: (_dialog, callback) => {
        resized = callback;
        return stops.heights;
      },
    };
    return {
      dialog,
      body,
      step,
      stops,
      watching,
      tick: (ms: number) => (time += ms),
      swap: (from: FakeNode, to: FakeNode) => stepped?.([from as unknown as Node], [to as unknown as Node]),
      resize: (height: number) => resized?.(height),
    };
  }

  it("has the dialog grow to the height of the step that came, in the frame in which the step changed, and the buttons cross-fade", () => {
    const s = sheet();
    const stop = watchSheet(asElement(s.dialog), asElement(s.body), s.watching);
    const first = s.step(["Cancel", "Preview"]);
    const second = s.step(["Cancel", "Back", "Apply"]);
    s.swap(first, second);
    // The buttons of the old step lie over those of the new one.
    expect(second.children[0].children).toHaveLength(3 + 1);
    s.tick(16);
    s.resize(360);
    expect(s.dialog.animations).toHaveLength(1);
    expect(walk(s.dialog.animations[0], "height")[0]).toBeCloseTo(200, 3);
    expect(last(walk(s.dialog.animations[0], "height"))).toBeCloseTo(360, 3);
    // The size that the dialog takes for another reason (a field that wraps its text) follows the content at once.
    s.tick(500);
    s.resize(380);
    expect(s.dialog.animations).toHaveLength(1);
    // A step that changes and leaves the height as it is moves nothing, and the next resize is no part of it.
    const third = s.step(["Cancel", "Preview"]);
    s.swap(second, third);
    s.tick(STEP_FRAME + 1);
    s.resize(400);
    expect(s.dialog.animations).toHaveLength(1);
    stop();
    expect(s.stops.steps).toHaveBeenCalledTimes(1);
    expect(s.stops.heights).toHaveBeenCalledTimes(1);
  });

  it("takes the step that the sheet opens with for no change: nothing was before it", () => {
    const s = sheet();
    watchSheet(asElement(s.dialog), asElement(s.body), s.watching);
    s.swap(s.step(["Cancel"]) as FakeNode, s.step(["Cancel"]));
    s.tick(16);
    s.resize(200);
    expect(s.dialog.animations).toHaveLength(0);
  });
});
