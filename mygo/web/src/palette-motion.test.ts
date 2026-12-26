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

// The command palette that grows from the search button and goes back into it, whose results come in one after the other, whose height
// follows what it lists, and in whose results the words typed are marked (palette-motion.ts). Read as the browser plays them: the
// keyframes frame after frame, at a time that a fake clock gives. The page has no browser here (motion-fake.ts).

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { settleTime, STAGGER_MAX, STAGGER_RISE, STAGGER_STEP } from "./motion";
import { at, FakeDocument, type FakeNode, node, numbersOf, played, walk } from "./motion-fake";
import { enterResults, followHeight, FROM_KEYS, heightOf, highlightRanges, leavePanel, openPanel, pieces, RESULTS_AFTER } from "./palette-motion";
import { SPRINGS } from "./spring";
import { CONTAIN_FROM_LEAST, CONTAIN_FROM_MOST, DIALOG_FADE_DAMPING, DIALOG_FADE_STIFFNESS, IN_PLACE } from "./surfaces";

// What the person asks of the motion, which the tests turn.
const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
}));

let frames: ReturnType<typeof vi.fn>;

beforeEach(() => {
  // Nothing runs to make a motion: no timer and no frame is ever asked for, and what leaves is not removed by a timer.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  motion.reduced = false;
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const asElement = (n: FakeNode): HTMLElement => n as unknown as HTMLElement;
const last = <T>(items: T[]): T => items[items.length - 1];

const ROOM = { left: 300, top: 100, width: 600, height: 400 };
const BUTTON = { left: 24, top: 130, width: 48, height: 48 };

/** The scrim of the palette, open: its panel in the middle of the window, with the field that the person types in, and the button that opened it. */
function paletteOf() {
  const page = new FakeDocument();
  const scrim = node(page, "div", "scrim palettescrim open", { left: 0, top: 0, width: 1200, height: 800 }, page.body);
  const panel = node(page, "div", "palette", ROOM, scrim);
  const field = node(page, "input", "", { left: 320, top: 110, width: 560, height: 48 }, panel);
  field.value = "node";
  const button = node(page, "button", "iconbtn", BUTTON, page.body);
  return { page, scrim, panel, field, button };
}

// ---------------------------------------------------------------------------------------------------------------------
// It grows from the button

describe("the palette that opens", () => {
  it("grows from the search button that opened it, a container transform: centred on the button, at its size, and transparent", () => {
    const p = paletteOf();
    const grow = played(openPanel(asElement(p.scrim), { element: asElement(p.button), box: BUTTON }));
    expect(grow).toBeDefined();
    expect(p.panel.animations).toEqual([grow]);
    expect(grow.options.fill).toBe("backwards");
    const [x, y, scale] = numbersOf(grow.keyframes[0], "transform");
    expect(x).toBe(24 + 24 - (300 + 300));
    expect(y).toBe(130 + 24 - (100 + 200));
    expect(scale).toBeCloseTo(Math.max(48 / 600, 48 / 400, CONTAIN_FROM_LEAST), 5);
    expect(grow.keyframes[0].opacity).toBe(0);
    // It ends in its place, whole.
    expect(numbersOf(last(grow.keyframes), "transform")).toEqual([0, 0, 1]);
    expect(last(grow.keyframes).opacity).toBe(1);
    expect(grow.options.duration).toBeCloseTo(Math.max(settleTime(SPRINGS.defaultSpatial), settleTime({ damping: DIALOG_FADE_DAMPING, stiffness: DIALOG_FADE_STIFFNESS })) * 1000, 6);
  });

  it("goes a little past its place and settles, on the default spring of space, and is whole while it is still growing", () => {
    const p = paletteOf();
    const grow = played(openPanel(asElement(p.scrim), { element: asElement(p.button), box: BUTTON }));
    const scale = walk(grow, "transform", 2);
    expect(Math.max(...scale)).toBeGreaterThan(1);
    expect(Math.max(...scale)).toBeLessThan(1 + 0.12 * (1 - scale[0]));
    expect(scale[0]).toBeCloseTo(0.12, 5);
    const x = walk(grow, "transform", 0);
    expect(Math.max(...x)).toBeGreaterThan(0);
    expect(Math.max(...x)).toBeLessThan(0.12 * 552);
    const opacity = walk(grow, "opacity");
    for (let i = 1; i < opacity.length; i++) {
      expect(opacity[i]).toBeGreaterThanOrEqual(opacity[i - 1] - 1e-9);
      expect(opacity[i]).toBeLessThanOrEqual(1);
    }
    // The fade does not overshoot and is the first to be at its end: the panel is whole before it has come to rest.
    const whole = opacity.findIndex((value) => value >= 0.999);
    let rest = scale.length;
    while (rest > 0 && Math.abs(scale[rest - 1] - 1) < 0.002) rest--;
    expect(whole).toBeGreaterThan(0);
    expect(whole).toBeLessThan(rest);
    // It is larger than it was by the third frame: it begins at once, with no wait.
    expect(scale[3]).toBeGreaterThan(scale[0] * 1.5);
  });

  it("comes down from a little above its place where no control opened it, as the keys do", () => {
    const p = paletteOf();
    const grow = played(openPanel(asElement(p.scrim), null));
    expect(numbersOf(grow.keyframes[0], "transform")).toEqual([FROM_KEYS.x, FROM_KEYS.y, FROM_KEYS.scale]);
    expect(FROM_KEYS.y).toBeLessThan(0);
    expect(FROM_KEYS.scale).toBeLessThan(1);
    expect(grow.keyframes[0].opacity).toBe(0);
    expect(numbersOf(last(grow.keyframes), "transform")).toEqual([0, 0, 1]);
    // A control with no box is no opener.
    const unsized = paletteOf();
    const none = played(openPanel(asElement(unsized.scrim), { element: asElement(unsized.button), box: { left: 0, top: 0, width: 0, height: 0 } }));
    expect(numbersOf(none.keyframes[0], "transform")).toEqual([FROM_KEYS.x, FROM_KEYS.y, FROM_KEYS.scale]);
  });

  it("never starts larger than it ends, from a control that is wider than it", () => {
    const p = paletteOf();
    const grow = played(openPanel(asElement(p.scrim), { element: asElement(p.button), box: { left: 0, top: 0, width: 4000, height: 300 } }));
    expect(numbersOf(grow.keyframes[0], "transform")[2]).toBe(CONTAIN_FROM_MOST);
  });

  it("plays nothing where the panel is not drawn, and is in place at once for a person who asks for less motion", () => {
    const hidden = paletteOf();
    hidden.panel.box = { left: 0, top: 0, width: 0, height: 0 };
    expect(openPanel(asElement(hidden.scrim), null)).toBeUndefined();
    expect(openPanel(asElement(node(new FakeDocument(), "div")), null)).toBeUndefined();
    motion.reduced = true;
    const p = paletteOf();
    expect(openPanel(asElement(p.scrim), { element: asElement(p.button), box: BUTTON })).toBeUndefined();
    expect(p.panel.animations).toHaveLength(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// It goes back into the button

describe("the palette that closes", () => {
  /** What plays on the copy that is left in the scrim's place. */
  const copyOf = (p: ReturnType<typeof paletteOf>): FakeNode => p.scrim.parentElement!.children[p.scrim.parentElement!.children.indexOf(p.scrim) + 1];

  it("goes back into the control that opened it, where it is now, as a copy that flies and is gone at the end of its motion", () => {
    const p = paletteOf();
    expect(leavePanel(asElement(p.scrim), asElement(p.button))).toBe(true);
    const copy = copyOf(p);
    expect(copy.classes.has("leaving")).toBe(true);
    expect(copy.classes.has("flying")).toBe(true);
    expect(copy.attributes.get("aria-hidden")).toBe("true");
    expect(copy.inert).toBe(true);
    // What the person typed is in the copy: it does not empty as it goes.
    expect(copy.querySelector("input")!.value).toBe("node");
    // The panel goes from its place to the look of the control: small, centred on it, and transparent.
    const flying = copy.querySelector(".palette")!.animations[0];
    expect(numbersOf(flying.keyframes[0], "transform")).toEqual([0, 0, 1]);
    expect(flying.keyframes[0].opacity).toBe(1);
    const [x, y, scale] = numbersOf(last(flying.keyframes), "transform");
    expect(x).toBe(-552);
    expect(y).toBe(-146);
    expect(scale).toBeCloseTo(0.12, 5);
    expect(last(flying.keyframes).opacity).toBe(0);
    expect(flying.options.fill).toBe("forwards");
    // The backdrop fades with it, on the pseudo-element that draws it.
    const fading = copy.animations[0];
    expect(fading.options.pseudoElement).toBe("::before");
    expect(fading.keyframes[0].opacity).toBe(1);
    expect(last(fading.keyframes).opacity).toBe(0);
    // It stays until both are over, and goes with the last, with no timer.
    expect(copy.isConnected).toBe(true);
    flying.finish();
    expect(copy.isConnected).toBe(true);
    fading.finish();
    expect(copy.isConnected).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("goes up and away where no control opened it, and from the control that is now where it is, not where it was", () => {
    const keys = paletteOf();
    expect(leavePanel(asElement(keys.scrim), null)).toBe(true);
    const away = copyOf(keys).querySelector(".palette")!.animations[0];
    expect(numbersOf(last(away.keyframes), "transform")).toEqual([FROM_KEYS.x, FROM_KEYS.y, FROM_KEYS.scale]);
    expect(last(away.keyframes).opacity).toBe(0);
    // A control that moved since: the palette goes where it is.
    const moved = paletteOf();
    moved.button.box = { left: 100, top: 400, width: 48, height: 48 };
    leavePanel(asElement(moved.scrim), asElement(moved.button));
    const [x, y] = numbersOf(last(copyOf(moved).querySelector(".palette")!.animations[0].keyframes), "transform");
    expect(x).toBe(124 - 600);
    expect(y).toBe(424 - 300);
    // A control that is gone is none.
    const gone = paletteOf();
    gone.button.remove();
    leavePanel(asElement(gone.scrim), asElement(gone.button));
    expect(numbersOf(last(copyOf(gone).querySelector(".palette")!.animations[0].keyframes), "transform")).toEqual([FROM_KEYS.x, FROM_KEYS.y, FROM_KEYS.scale]);
  });

  it("goes on from where the panel is drawn where it was still coming, and does not jump to its place before it leaves", () => {
    const p = paletteOf();
    const grow = played(openPanel(asElement(p.scrim), { element: asElement(p.button), box: BUTTON }));
    vi.advanceTimersByTime(60);
    expect(leavePanel(asElement(p.scrim), asElement(p.button))).toBe(true);
    const flying = copyOf(p).querySelector(".palette")!.animations[0];
    const first = numbersOf(flying.keyframes[0], "transform");
    expect(first[2]).toBeLessThan(0.9);
    expect(first[2]).toBeGreaterThan(0.12);
    // It is the look that the opening had at that time.
    expect(first[2]).toBeCloseTo(at(grow, "transform", 60, 2), 1);
    expect(first[0]).toBeCloseTo(at(grow, "transform", 60, 0), 0);
    expect(flying.keyframes[0].opacity as number).toBeGreaterThan(0.05);
    expect(flying.keyframes[0].opacity as number).toBeLessThan(1);
  });

  it("does not go on from the opening of another palette", () => {
    const old = paletteOf();
    openPanel(asElement(old.scrim), { element: asElement(old.button), box: { left: 0, top: 0, width: 4000, height: 300 } });
    const p = paletteOf();
    leavePanel(asElement(p.scrim), asElement(p.button));
    expect(numbersOf(copyOf(p).querySelector(".palette")!.animations[0].keyframes[0], "transform")).toEqual([0, 0, 1]);
  });

  it("is where it was, in place, if it had finished coming: the opening that is over is not remembered", () => {
    const p = paletteOf();
    openPanel(asElement(p.scrim), { element: asElement(p.button), box: BUTTON });
    vi.advanceTimersByTime(2000);
    leavePanel(asElement(p.scrim), asElement(p.button));
    const first = copyOf(p).querySelector(".palette")!.animations[0].keyframes[0];
    expect(numbersOf(first, "transform")).toEqual([IN_PLACE.x, IN_PLACE.y, IN_PLACE.scale]);
    expect(first.opacity).toBe(IN_PLACE.opacity);
  });

  it("is left to the caller where the panel cannot play: nothing is added, and it says so", () => {
    const p = paletteOf();
    p.panel.box = { left: 0, top: 0, width: 0, height: 0 };
    expect(leavePanel(asElement(p.scrim), asElement(p.button))).toBe(false);
    expect(p.scrim.parentElement!.children).toHaveLength(2);
    // Not in the page, and with less motion.
    const away = paletteOf();
    away.scrim.remove();
    expect(leavePanel(asElement(away.scrim), null)).toBe(false);
    motion.reduced = true;
    const reduced = paletteOf();
    expect(leavePanel(asElement(reduced.scrim), asElement(reduced.button))).toBe(false);
    expect(reduced.scrim.parentElement!.children).toHaveLength(2);
  });

  it("goes when the animation that it plays is cancelled as well as when it finishes", () => {
    const p = paletteOf();
    leavePanel(asElement(p.scrim), null);
    const copy = copyOf(p);
    for (const animation of [copy.querySelector(".palette")!.animations[0], copy.animations[0]]) animation.cancel();
    expect(copy.isConnected).toBe(false);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The results that come in

describe("the results that come in", () => {
  const results = (count: number): FakeNode[] => {
    const page = new FakeDocument();
    const list = node(page, "div", "paletteresults", { left: 0, top: 0, width: 600, height: 400 }, page.body);
    return Array.from({ length: count }, (_, at) => node(page, "div", "paletteitem", { left: 0, top: at * 48, width: 600, height: 48 }, list));
  };

  it("rise into place one after the other, STAGGER_STEP apart, from STAGGER_RISE below, fading in, and hold where they start while they wait", () => {
    const items = results(5);
    const playing = enterResults(items.map(asElement), RESULTS_AFTER);
    expect(playing).toHaveLength(5);
    items.forEach((item, index) => {
      const [rise] = item.animations;
      expect(rise.options.delay).toBe(RESULTS_AFTER + index * STAGGER_STEP);
      expect(rise.options.fill).toBe("backwards");
      expect(numbersOf(rise.keyframes[0], "transform")[0]).toBe(STAGGER_RISE);
      expect(rise.keyframes[0].opacity).toBe(0);
      expect(numbersOf(last(rise.keyframes), "transform")[0]).toBe(0);
      expect(last(rise.keyframes).opacity).toBe(1);
    });
  });

  it("go a little past their place, no more than the spring does, and the fade never passes 1", () => {
    const [item] = results(1);
    enterResults([asElement(item)]);
    const [rise] = item.animations;
    const y = walk(rise, "transform");
    expect(Math.min(...y)).toBeLessThan(0);
    expect(Math.min(...y)).toBeGreaterThan(-0.12 * STAGGER_RISE);
    for (const value of walk(rise, "opacity")) expect(value).toBeLessThanOrEqual(1);
  });

  it("are the first STAGGER_MAX: the rest are where they are", () => {
    const items = results(STAGGER_MAX + 4);
    expect(enterResults(items.map(asElement))).toHaveLength(STAGGER_MAX);
    expect(items[STAGGER_MAX].animations).toHaveLength(0);
    expect(enterResults([])).toEqual([]);
  });

  it("are in place at once for a person who asks for less motion", () => {
    motion.reduced = true;
    const items = results(3);
    expect(enterResults(items.map(asElement))).toEqual([]);
    for (const item of items) expect(item.animations).toHaveLength(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The height that follows

describe("the height of the palette", () => {
  const panel = (height: number): FakeNode => {
    const page = new FakeDocument();
    return node(page, "div", "palette", { left: 0, top: 0, width: 600, height }, page.body);
  };

  it("goes from the height that was drawn to the one that its content gives it, on the default spring of space", () => {
    const palette = panel(200);
    expect(heightOf(asElement(palette))).toBe(200);
    palette.box.height = 320;
    const follow = played(followHeight(asElement(palette), 200));
    expect(follow).toBeDefined();
    const heights = walk(follow, "height");
    expect(heights[0]).toBe(200);
    expect(last(heights)).toBe(320);
    expect(Math.max(...heights)).toBeGreaterThan(320);
    expect(Math.max(...heights)).toBeLessThan(320 + 0.12 * 120);
    expect(follow.options.duration).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000, 6);
    // It goes down as it goes up.
    palette.box.height = 120;
    const shrink = played(followHeight(asElement(palette), 320));
    expect(numbersOf(shrink.keyframes[0], "height")[0]).toBe(320);
    expect(numbersOf(last(shrink.keyframes), "height")[0]).toBe(120);
  });

  it("takes over from the change that is on its way: one plays at a time, and nothing is left when it is over", () => {
    const palette = panel(200);
    palette.box.height = 320;
    const first = played(followHeight(asElement(palette), 200));
    palette.box.height = 260;
    const second = played(followHeight(asElement(palette), 290));
    expect(first.playState).toBe("idle");
    expect(palette.playing).toEqual([second]);
    second.finish();
    expect(palette.playing).toHaveLength(0);
  });

  it("plays nothing where the height is the same, where there was none to come from, and for a person who asks for less motion", () => {
    const palette = panel(200);
    expect(followHeight(asElement(palette), 200)).toBeUndefined();
    expect(followHeight(asElement(palette), 200.4)).toBeUndefined();
    expect(followHeight(asElement(palette), 0)).toBeUndefined();
    palette.box.height = 300;
    motion.reduced = true;
    expect(followHeight(asElement(palette), 200)).toBeUndefined();
    expect(palette.animations).toHaveLength(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The words that match

describe("the words that the person typed, in a result", () => {
  const marked = (label: string, query: string): string[] => highlightRanges(label, query).map(([from, to]) => label.slice(from, to));

  it("are marked wherever they are, whatever their case", () => {
    expect(highlightRanges("nodejs 22.11.0", "node")).toEqual([[0, 4]]);
    expect(marked("NodeJS", "nODE")).toEqual(["Node"]);
    expect(highlightRanges("golang", "xyz")).toEqual([]);
    expect(highlightRanges("golang", "")).toEqual([]);
    expect(highlightRanges("golang", "   ")).toEqual([]);
  });

  it("prefer the start of a word to a place inside one, and the first place where there is none", () => {
    expect(marked("improve project", "pro")).toEqual(["pro"]);
    expect(highlightRanges("improve project", "pro")).toEqual([[8, 11]]);
    expect(highlightRanges("nodejs", "js")).toEqual([[4, 6]]);
    // After a dot, a dash and a space, a word begins.
    expect(highlightRanges("a-b.c d", "c")).toEqual([[4, 5]]);
    // A letter before it is no start of a word, of any script.
    expect(highlightRanges("café", "fé")).toEqual([[2, 4]]);
    expect(highlightRanges("日本語 日本", "日本")).toEqual([[0, 2]]);
  });

  it("are the words of the query, told apart by a space or an @, in the order of the label, and joined where they touch or overlap", () => {
    expect(marked("nodejs 22.11.0", "22 node")).toEqual(["node", "22"]);
    expect(marked("nodejs@22", "nodejs@22")).toEqual(["nodejs", "22"]);
    expect(highlightRanges("abc", "ab bc")).toEqual([[0, 3]]);
    expect(highlightRanges("abcd", "ab cd")).toEqual([[0, 4]]);
    expect(highlightRanges("ab", "ab ab")).toEqual([[0, 2]]);
    // Two ranges never overlap, and come in order.
    for (const [label, query] of [["go to the golang project", "go proj to"], ["a b a b", "a b"]]) {
      const ranges = highlightRanges(label, query);
      for (let i = 1; i < ranges.length; i++) expect(ranges[i][0]).toBeGreaterThan(ranges[i - 1][1] - 1);
    }
  });

  it("cut the label into the text that is not marked and the text that is, in turn, and say all of it", () => {
    expect(pieces("nodejs 22", [[0, 4]])).toEqual(["", "node", "js 22"]);
    expect(pieces("nodejs 22", [[7, 9]])).toEqual(["nodejs ", "22", ""]);
    expect(pieces("nodejs 22", [])).toEqual(["nodejs 22"]);
    expect(pieces("nodejs 22", [[0, 2], [4, 6]])).toEqual(["", "no", "de", "js", " 22"]);
    for (const [label, query] of [["nodejs 22.11.0", "node 22"], ["go to project", "pro go"], ["café au lait", "fé lait"], ["", "x"]]) {
      expect(pieces(label, highlightRanges(label, query)).join("")).toBe(label);
    }
    // The marked text is in the odd places.
    const parts = pieces("nodejs 22.11.0", highlightRanges("nodejs 22.11.0", "node 22"));
    expect(parts.filter((_, at) => at % 2 === 1)).toEqual(["node", "22"]);
  });
});
