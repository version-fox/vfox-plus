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

// The pill that goes from a destination to the next, and the rail that opens with its labels sliding out (rail-motion.ts), read as
// the browser plays them: the keyframes frame after frame, at a time that a fake clock gives. The page has no browser here; its
// elements are the little that the motions read and write (motion-fake.ts).

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { type FakeAnimation, FakeDocument, type FakeNode, FRAME, node, numbersOf, at, walk } from "./motion-fake";
import { settleTime } from "./motion";
import { ARRIVE_AFTER, ARRIVE_FROM, boxOf, capture, drawnBox, GLIDING, glideRail, gliding, PILL_LIFT, PILL_SHADE, place, snap, travelling } from "./rail-motion";
import { SPRINGS } from "./spring";
import { cssRules, declarations } from "./style-sheet";

// What the person asks of the motion, which the tests turn.
const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
}));

let frames: ReturnType<typeof vi.fn>;

beforeEach(() => {
  // Nothing runs at rest, and nothing runs to make a motion: no timer and no frame is ever asked for.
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

/** The first frame at which a series that goes from its start to 0 has gone `share` of the way: how soon it reads as there. */
function reached(values: number[], share: number): number {
  const start = Math.abs(values[0]);
  return values.findIndex((value) => 1 - Math.abs(value) / start >= share);
}

/** The index of the frame from which a series stays within `within` of its end. */
function settledFrom(values: number[], within = 0.5): number {
  const end = last(values);
  let index = values.length;
  while (index > 0 && Math.abs(values[index - 1] - end) < within) index--;
  return index;
}

// ---------------------------------------------------------------------------------------------------------------------
// The pill

/** A navigation of the destinations in a column, 64 apart, each with the pill of its icon at 8 from the left: the destination at `open` is the open one. */
function navigation(page: FakeDocument, open: number, parent?: FakeNode) {
  const nav = node(page, "nav", "", { left: 12, top: 200, width: 72, height: 200 }, parent);
  const dests = ["overview", "projects", "settings"].map((tab, index) => {
    const dest = node(page, "a", "dest", { left: 12, top: 200 + index * 64, width: 72, height: 64 }, nav);
    dest.dataset.tab = tab;
    node(page, "span", "pill", { left: 20, top: 206 + index * 64, width: 56, height: 32 }, dest);
    return dest;
  });
  const choose = (index: number) => {
    dests.forEach((dest, at) => (at === index ? dest.attributes.set("aria-current", "page") : dest.attributes.delete("aria-current")));
  };
  choose(open);
  return { nav, dests, choose, indicator: () => nav.querySelectorAll(".indicator") };
}

describe("the pill of the navigation", () => {
  it("is one element behind the destinations, laid out where the pill of the open one is, and is there without a motion at first", () => {
    const page = new FakeDocument();
    const { nav, indicator } = navigation(page, 0, page.body);
    place(asElement(nav));
    expect(indicator()).toHaveLength(1);
    const pill = indicator()[0];
    expect(nav.children[0]).toBe(pill);
    expect(nav.classes.has("indicated")).toBe(true);
    expect(pill.attributes.get("aria-hidden")).toBe("true");
    // The box of the pill of the open destination, as the navigation has it.
    expect(pill.style).toMatchObject({ left: "8px", top: "6px", width: "56px", height: "32px" });
    expect(boxOf(asElement(nav))).toEqual({ left: 8, top: 6, width: 56, height: 32 });
    expect(pill.animations).toHaveLength(0);
    expect(travelling(asElement(nav))).toBe(false);
    // Put in place again where nothing changed, it does not play and does not come twice.
    place(asElement(nav));
    place(asElement(nav));
    expect(indicator()).toHaveLength(1);
    expect(pill.animations).toHaveLength(0);
  });

  it("goes to the next destination on springs that stretch it: the edge that leads is on the quick spring, and it draws together as it arrives", () => {
    const page = new FakeDocument();
    const { nav, choose, indicator } = navigation(page, 0, page.body);
    place(asElement(nav));
    choose(2);
    place(asElement(nav));
    const pill = indicator()[0];
    expect(pill.animations).toHaveLength(1);
    const [move] = pill.animations;
    expect(travelling(asElement(nav))).toBe(true);
    // The box that it is laid out in is its end, the animation draws the way.
    expect(pill.style).toMatchObject({ left: "8px", top: `${6 + 128}px`, width: "56px", height: "32px" });
    // It sets off where it was, and ends exactly where it goes.
    expect(numbersOf(move.keyframes[0], "top")[0]).toBe(6);
    expect(numbersOf(last(move.keyframes), "top")[0]).toBe(134);
    expect(numbersOf(last(move.keyframes), "height")[0]).toBe(32);
    expect(numbersOf(last(move.keyframes), "width")[0]).toBe(56);
    // It stretches along the way that it goes, past its own height, and no sideways.
    const heights = walk(move, "height");
    expect(Math.max(...heights)).toBeGreaterThan(32 + 24);
    expect(Math.min(...heights)).toBeGreaterThanOrEqual(0);
    for (const width of walk(move, "width")) expect(width).toBe(56);
    // The bottom edge leads: it is the first to arrive and passes its end a little, on the quick spring, while the top is still on its way.
    const tops = walk(move, "top");
    const bottoms = walk(move, "top").map((top, frame) => top + heights[frame]);
    expect(settledFrom(bottoms)).toBeLessThan(settledFrom(tops));
    // It goes past its end by what a spring does, and never by more.
    expect(Math.max(...bottoms)).toBeGreaterThan(134 + 32);
    expect(Math.max(...bottoms)).toBeLessThan(134 + 32 + 0.12 * 128);
    expect(Math.max(...tops)).toBeLessThan(134 + 0.12 * 128);
    // It takes as long as the slower spring does to come to rest.
    expect(move.options.duration).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000, 6);
  });

  it("rises off the rail as it is drawn out, with a shadow that is none at its ends", () => {
    const page = new FakeDocument();
    const { nav, choose, indicator } = navigation(page, 0, page.body);
    place(asElement(nav));
    choose(1);
    place(asElement(nav));
    const [move] = indicator()[0].animations;
    const alpha = walk(move, "boxShadow", 6);
    expect(alpha[0]).toBe(0);
    expect(last(alpha)).toBe(0);
    expect(Math.max(...alpha)).toBeGreaterThan(PILL_SHADE * 0.3);
    expect(Math.max(...alpha)).toBeLessThanOrEqual(PILL_SHADE + 1e-9);
    const lift = walk(move, "boxShadow", 1);
    expect(lift[0]).toBe(1);
    expect(Math.max(...lift)).toBeGreaterThan(1 + PILL_LIFT * 0.3);
    expect(Math.max(...lift)).toBeLessThanOrEqual(1 + PILL_LIFT + 1e-9);
  });

  it("goes to a destination that is before it by the other edge: the top leads", () => {
    const page = new FakeDocument();
    const { nav, choose, indicator } = navigation(page, 2, page.body);
    place(asElement(nav));
    choose(0);
    place(asElement(nav));
    const [move] = indicator()[0].animations;
    const tops = walk(move, "top");
    const bottoms = tops.map((top, frame) => top + walk(move, "height")[frame]);
    expect(settledFrom(tops)).toBeLessThan(settledFrom(bottoms));
    expect(last(tops)).toBe(6);
    expect(Math.min(...tops)).toBeLessThan(6);
    expect(Math.min(...tops)).toBeGreaterThan(6 - 0.12 * 128);
  });

  it("is sent elsewhere from where it is drawn, and at the speed that it has: one animation plays at any time", () => {
    const page = new FakeDocument();
    const { nav, choose, indicator } = navigation(page, 0, page.body);
    place(asElement(nav));
    choose(1);
    place(asElement(nav));
    const pill = indicator()[0];
    const [first] = pill.animations;
    vi.advanceTimersByTime(90);
    const here = drawnBox(asElement(nav))!;
    expect(here.top).toBeGreaterThan(6);
    expect(here.top).toBeLessThan(70);
    // The speed of its top edge, as the first animation has it then.
    const speed = ((at(first, "top", 91) - at(first, "top", 89)) / 2) * 1000;
    expect(speed).toBeGreaterThan(0);
    choose(2);
    place(asElement(nav));
    expect(pill.animations).toHaveLength(2);
    expect(first.playState).toBe("idle");
    expect(pill.playing).toHaveLength(1);
    const [, second] = pill.animations;
    // It sets off where the first was drawn.
    expect(numbersOf(second.keyframes[0], "top")[0]).toBeCloseTo(here.top, 2);
    expect(numbersOf(second.keyframes[0], "height")[0]).toBeCloseTo(here.height, 2);
    // And it goes on at the speed that the first had: its first frame is farther than a box that was let go at rest would be.
    const stepped = ((numbersOf(second.keyframes[1], "top")[0] - numbersOf(second.keyframes[0], "top")[0]) / FRAME) * 1000;
    expect(stepped).toBeGreaterThan(speed * 0.9);
    expect(numbersOf(last(second.keyframes), "top")[0]).toBe(134);
    second.finish();
    expect(pill.playing).toHaveLength(0);
    expect(travelling(asElement(nav))).toBe(false);
  });

  it("is in its place at once for a person who asks for less motion", () => {
    motion.reduced = true;
    const page = new FakeDocument();
    const { nav, choose, indicator } = navigation(page, 0, page.body);
    place(asElement(nav));
    choose(2);
    place(asElement(nav));
    const pill = indicator()[0];
    expect(pill.animations).toHaveLength(0);
    expect(pill.style).toMatchObject({ top: "134px", height: "32px" });
    expect(travelling(asElement(nav))).toBe(false);
  });

  it("is put in its place with no motion where the window was resized, and left to arrive where it is on its way", () => {
    const page = new FakeDocument();
    const { nav, dests, choose, indicator } = navigation(page, 0, page.body);
    place(asElement(nav));
    choose(1);
    place(asElement(nav));
    const pill = indicator()[0];
    // A layout that changes while it is on its way is not what it is sent to.
    dests[1].querySelector(".pill")!.box = { left: 20, top: 300, width: 56, height: 32 };
    snap(asElement(nav));
    expect(pill.animations).toHaveLength(1);
    expect(pill.style.top).toBe("70px");
    pill.animations[0].finish();
    snap(asElement(nav));
    expect(pill.animations).toHaveLength(1);
    expect(pill.style.top).toBe("100px");
    expect(boxOf(asElement(nav))).toMatchObject({ top: 100 });
  });

  it("goes away where the navigation is not shown, and comes back with the destination", () => {
    const page = new FakeDocument();
    const { nav, dests, indicator } = navigation(page, 0, page.body);
    place(asElement(nav));
    const pill = dests[0].querySelector(".pill")!;
    const shown = { ...pill.box };
    pill.box = { left: 0, top: 0, width: 0, height: 0 };
    place(asElement(nav));
    expect(indicator()[0].hidden).toBe(true);
    expect(nav.classes.has("indicated")).toBe(false);
    pill.box = shown;
    place(asElement(nav));
    expect(indicator()[0].hidden).toBe(false);
    expect(nav.classes.has("indicated")).toBe(true);
    expect(indicator()[0].animations).toHaveLength(0);
    expect(indicator()[0].style.top).toBe("6px");
  });

  it("says where it was drawn, in the window, for the rail that opens to go on from", () => {
    const page = new FakeDocument();
    const { nav, choose } = navigation(page, 0, page.body);
    expect(capture(asElement(nav))).toBeNull();
    place(asElement(nav));
    expect(capture(asElement(nav))).toMatchObject({ at: { left: 20, top: 206, right: 76, bottom: 238 } });
    choose(2);
    place(asElement(nav));
    vi.advanceTimersByTime(80);
    const held = capture(asElement(nav))!;
    expect(held.at.top).toBeGreaterThan(206);
    expect(held.at.top).toBeLessThan(334);
    expect(held.speed.top).toBeGreaterThan(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The rail that opens

/** The parts of a rail in its two states: the layout of a rail of 96 that is closed and of one of 240 that is open. */
function railOf(page: FakeDocument) {
  const rail = node(page, "aside", "rail", { left: 0, top: 0, width: 96, height: 800 }, page.body);
  const brand = node(page, "div", "brand", { left: 12, top: 16, width: 72, height: 60 }, rail);
  const mark = node(page, "span", "mark", { left: 26, top: 20, width: 44, height: 44 }, brand);
  const wordmark = node(page, "span", "wordmark", { left: 0, top: 0, width: 0, height: 0 }, brand);
  const toggle = node(page, "button", "iconbtn", { left: 24, top: 80, width: 48, height: 48 }, rail);
  toggle.id = "railToggle";
  const search = node(page, "button", "iconbtn", { left: 24, top: 130, width: 48, height: 48 }, rail);
  search.id = "paletteRail";
  const envswitch = node(page, "button", "envswitch", { left: 12, top: 190, width: 72, height: 80 }, rail);
  const envtile = node(page, "span", "envtile", { left: 20, top: 194, width: 56, height: 56 }, envswitch);
  const envtext = node(page, "span", "envtext", { left: 20, top: 252, width: 56, height: 16 }, envswitch);
  const envmore = node(page, "span", "envmore", { left: 0, top: 0, width: 0, height: 0 }, envswitch);
  const { nav, dests, choose, indicator } = navigation(page, 1);
  nav.box = { left: 12, top: 290, width: 72, height: 200 };
  dests.forEach((dest, index) => {
    dest.box = { left: 12, top: 290 + index * 64, width: 72, height: 64 };
    dest.querySelector(".pill")!.box = { left: 20, top: 296 + index * 64, width: 56, height: 32 };
    node(page, "span", "lbl", { left: 30, top: 334 + index * 64, width: 36, height: 14 }, dest);
  });
  rail.append(nav);
  const labels = dests.map((dest) => dest.querySelector(".lbl")!);

  /** The layout of the rail once it is open: the labels at the side of the pills, the mark where the wordmark leaves room, the name of the environment beside its tile. */
  const open = () => {
    rail.classes.add("expanded");
    rail.box = { left: 0, top: 0, width: 240, height: 800 };
    mark.box = { left: 18, top: 20, width: 44, height: 44 };
    wordmark.box = { left: 80, top: 30, width: 90, height: 24 };
    toggle.box = { left: 16, top: 80, width: 48, height: 48 };
    envtile.box = { left: 12, top: 194, width: 56, height: 56 };
    envtext.box = { left: 80, top: 210, width: 120, height: 24 };
    envmore.box = { left: 200, top: 212, width: 20, height: 20 };
    nav.box = { left: 12, top: 290, width: 216, height: 168 };
    dests.forEach((dest, index) => {
      dest.box = { left: 12, top: 290 + index * 56, width: 216, height: 56 };
      dest.querySelector(".pill")!.box = { left: 12, top: 290 + index * 56 + 12, width: 56, height: 32 };
      labels[index].box = { left: 80, top: 304 + index * 56, width: 52, height: 20 };
    });
  };
  /** The layout of the rail once it is closed again. */
  const close = () => {
    rail.classes.delete("expanded");
    rail.box = { left: 0, top: 0, width: 96, height: 800 };
    mark.box = { left: 26, top: 20, width: 44, height: 44 };
    wordmark.box = { left: 0, top: 0, width: 0, height: 0 };
    toggle.box = { left: 24, top: 80, width: 48, height: 48 };
    envtile.box = { left: 20, top: 194, width: 56, height: 56 };
    envtext.box = { left: 20, top: 252, width: 56, height: 16 };
    envmore.box = { left: 0, top: 0, width: 0, height: 0 };
    nav.box = { left: 12, top: 290, width: 72, height: 200 };
    dests.forEach((dest, index) => {
      dest.box = { left: 12, top: 290 + index * 64, width: 72, height: 64 };
      dest.querySelector(".pill")!.box = { left: 20, top: 296 + index * 64, width: 56, height: 32 };
      labels[index].box = { left: 30, top: 334 + index * 64, width: 36, height: 14 };
    });
  };
  return { rail, brand, mark, wordmark, toggle, search, envswitch, envtile, envtext, envmore, nav, dests, labels, choose, indicator, open, close };
}

describe("the rail that opens", () => {
  /** The animation on a part that moves it by `transform`, as the rail plays it. */
  const sliding = (part: FakeNode): FakeAnimation | undefined => part.animations.find((animation) => animation.keyframes[0].transform !== undefined && animation.options.composite === "add");

  it("lays the rail out as it will be while it glides, and puts the layout back when it is over, with nothing left of the glide", () => {
    const page = new FakeDocument();
    const r = railOf(page);
    place(asElement(r.nav));
    let during = "";
    let variable = "";
    glideRail(asElement(r.rail), () => {
      during = r.rail.className;
      variable = r.rail.style["--rail-final"] ?? "";
      r.open();
    });
    // The class of the glide is on while the layout changes, and the width that the rail is going to is said for what lies in it.
    expect(during).toContain("gliding");
    expect(variable).toBe("");
    expect(r.rail.classes.has("gliding")).toBe(true);
    expect(r.rail.style["--rail-final"]).toBe("240px");
    expect(gliding(asElement(r.rail)).length).toBeGreaterThan(5);
    for (const animation of [...gliding(asElement(r.rail))]) animation.finish();
    expect(r.rail.classes.has("gliding")).toBe(false);
    expect(r.rail.style["--rail-final"]).toBeUndefined();
    expect(gliding(asElement(r.rail))).toHaveLength(0);
    for (const part of [r.mark, r.labels[0], r.rail]) expect(part.playing).toHaveLength(0);
  });

  it("has the rail itself grow from the width that it had to its new one, and past it by a little, as a spring does", () => {
    const page = new FakeDocument();
    const r = railOf(page);
    glideRail(asElement(r.rail), r.open);
    const [grow] = r.rail.animations;
    const widths = walk(grow, "width");
    expect(widths[0]).toBe(96);
    expect(last(widths)).toBe(240);
    expect(Math.max(...widths)).toBeGreaterThan(240);
    expect(Math.max(...widths)).toBeLessThan(240 + 0.12 * 144);
    expect(grow.options.duration).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000, 6);
    // Closed again, it shrinks.
    for (const animation of [...gliding(asElement(r.rail))]) animation.finish();
    glideRail(asElement(r.rail), r.close);
    const shrink = last(r.rail.animations.filter((animation) => animation.keyframes[0].width !== undefined));
    expect(numbersOf(shrink.keyframes[0], "width")[0]).toBe(240);
    expect(numbersOf(last(shrink.keyframes), "width")[0]).toBe(96);
  });

  it("has each label slide from where it was to where it is, the size that it was to the size that it is, and be in place exactly at the end", () => {
    const page = new FakeDocument();
    const r = railOf(page);
    glideRail(asElement(r.rail), r.open);
    const slide = sliding(r.labels[0])!;
    expect(slide).toBeDefined();
    // Laid out at the side of its pill, it is drawn where it was: under it, and at the size that it had.
    const [dx, dy, scale] = numbersOf(slide.keyframes[0], "transform");
    expect(dx).toBe(30 - 80);
    expect(dy).toBe(334 - 304);
    expect(scale).toBeCloseTo(36 / 52, 4);
    expect(slide.keyframes[0].transformOrigin).toBe("0 0");
    expect(numbersOf(last(slide.keyframes), "transform")).toEqual([0, 0, 1]);
    // It is added to the lift of the button of the rail that the pointer gives it, and it goes on a spring: past its end by a little, and no more.
    expect(slide.options.composite).toBe("add");
    const across = walk(slide, "transform", 0);
    expect(across[0]).toBe(-50);
    expect(Math.max(...across)).toBeGreaterThan(0);
    expect(Math.max(...across)).toBeLessThan(50 * 0.12);
    // What stays where it was, the button that opens the rail and the one that searches, does not move.
    expect(r.toggle.animations.filter((a) => a.keyframes[0].transform !== undefined)).toHaveLength(1);
    expect(r.search.animations).toHaveLength(0);
    // Each of the three labels goes, and the pill and the mark.
    for (const label of r.labels) expect(sliding(label)).toBeDefined();
    expect(sliding(r.mark)).toBeDefined();
    expect(sliding(r.envtile)).toBeDefined();
  });

  it("goes across first and then up as it opens, and down first and then across as it closes: a label does not cross its icon", () => {
    const page = new FakeDocument();
    const r = railOf(page);
    glideRail(asElement(r.rail), r.open);
    const opening = sliding(r.labels[0])!;
    const x = walk(opening, "transform", 0);
    const y = walk(opening, "transform", 1);
    expect(x[0]).toBe(-50);
    expect(y[0]).toBe(30);
    // The way across is on the quick spring and the way up on the slow one: it has gone nearly all of its way before the other has gone most of its.
    expect(reached(x, 0.9)).toBeLessThan(reached(y, 0.9));
    expect(reached(x, 0.9)).toBeLessThan(reached(y, 0.5) + 3);
    // And at each moment of the first 100 ms it is farther along its way than the other is.
    for (let frame = 1; frame <= 6; frame++) expect(1 - Math.abs(x[frame]) / 50).toBeGreaterThan(1 - Math.abs(y[frame]) / 30);
    for (const animation of [...gliding(asElement(r.rail))]) animation.finish();

    glideRail(asElement(r.rail), r.close);
    const closing = last(r.labels[0].animations.filter((animation) => animation.options.composite === "add"));
    const cx = walk(closing, "transform", 0);
    const cy = walk(closing, "transform", 1);
    expect(cx[0]).toBe(50);
    expect(cy[0]).toBe(-30);
    expect(reached(cy, 0.9)).toBeLessThan(reached(cx, 0.9));
    for (let frame = 1; frame <= 6; frame++) expect(1 - Math.abs(cy[frame]) / 30).toBeGreaterThan(1 - Math.abs(cx[frame]) / 50);
  });

  it("has what only the open rail holds come in from the left, after the rail has set off, and fade in", () => {
    const page = new FakeDocument();
    const r = railOf(page);
    glideRail(asElement(r.rail), r.open);
    for (const part of [r.wordmark, r.envmore]) {
      expect(part.animations).toHaveLength(1);
      const [arrival] = part.animations;
      expect(arrival.options.delay).toBe(ARRIVE_AFTER);
      expect(arrival.options.fill).toBe("backwards");
      expect(numbersOf(arrival.keyframes[0], "transform")[0]).toBe(-ARRIVE_FROM);
      expect(arrival.keyframes[0].opacity).toBe(0);
      expect(numbersOf(last(arrival.keyframes), "transform")[0]).toBe(0);
      expect(last(arrival.keyframes).opacity).toBe(1);
      const opacity = walk(arrival, "opacity");
      for (const value of opacity) expect(value).toBeLessThanOrEqual(1);
      for (let i = 1; i < opacity.length; i++) expect(opacity[i]).toBeGreaterThanOrEqual(opacity[i - 1] - 1e-9);
    }
    // They are not what glides, and they are not played when the rail closes: they are gone as the layout has it.
    for (const animation of [...gliding(asElement(r.rail))]) animation.finish();
    glideRail(asElement(r.rail), r.close);
    expect(r.wordmark.animations).toHaveLength(1);
    expect(r.envmore.animations).toHaveLength(1);
  });

  it("takes the pill of the open destination with it, from where it was drawn, on one spring so that it is not drawn out", () => {
    const page = new FakeDocument();
    const r = railOf(page);
    place(asElement(r.nav));
    // The open destination is the second: 64 down in the closed rail.
    expect(r.indicator()[0].style).toMatchObject({ left: "8px", top: "70px" });
    glideRail(asElement(r.rail), r.open);
    const [move] = r.indicator()[0].animations;
    expect(move).toBeDefined();
    // It sets off where it was drawn, and goes to where the layout of the open rail has it: at the start of the line, a little higher.
    expect(numbersOf(move.keyframes[0], "left")[0]).toBe(8);
    expect(numbersOf(move.keyframes[0], "top")[0]).toBe(70);
    expect(numbersOf(last(move.keyframes), "left")[0]).toBe(0);
    expect(numbersOf(last(move.keyframes), "top")[0]).toBe(68);
    // Carried by the layout, it keeps its shape: it is never drawn out beyond the longest of its sizes by more than the spring goes past.
    const heights = walk(move, "height");
    expect(Math.max(...heights)).toBeLessThan(32 + 1.5);
    expect(Math.min(...heights)).toBeGreaterThan(32 - 1.5);
  });

  it("plays no more than the last change, where the rail is toggled again before the first is over", () => {
    const page = new FakeDocument();
    const r = railOf(page);
    glideRail(asElement(r.rail), r.open);
    const first = [...gliding(asElement(r.rail))];
    vi.advanceTimersByTime(60);
    glideRail(asElement(r.rail), r.close);
    for (const animation of first) expect(animation.playState).toBe("idle");
    // The class of the glide stays on, and the width that it goes to is that of the closed rail.
    expect(r.rail.classes.has("gliding")).toBe(true);
    expect(r.rail.style["--rail-final"]).toBe("96px");
    // The cancelled ones did not end the glide as an animation that finishes does.
    for (const animation of [...gliding(asElement(r.rail))]) animation.finish();
    expect(r.rail.classes.has("gliding")).toBe(false);
    expect(r.rail.style["--rail-final"]).toBeUndefined();
  });

  it("changes at once, with no glide, for a person who asks for less motion and for a rail that is not shown", () => {
    motion.reduced = true;
    const page = new FakeDocument();
    const reduced = railOf(page);
    place(asElement(reduced.nav));
    glideRail(asElement(reduced.rail), reduced.open);
    expect(reduced.rail.classes.has("expanded")).toBe(true);
    expect(reduced.rail.classes.has("gliding")).toBe(false);
    for (const part of [reduced.rail, reduced.mark, reduced.labels[0], reduced.wordmark, reduced.indicator()[0]]) expect(part.animations).toHaveLength(0);
    // The pill is in its place with the layout.
    expect(reduced.indicator()[0].style.left).toBe("0px");
    motion.reduced = false;

    const hidden = railOf(new FakeDocument());
    hidden.rail.box = { left: 0, top: 0, width: 0, height: 0 };
    place(asElement(hidden.nav));
    let changed = 0;
    glideRail(asElement(hidden.rail), () => {
      changed++;
      hidden.open();
      hidden.rail.box = { left: 0, top: 0, width: 0, height: 0 };
    });
    expect(changed).toBe(1);
    expect(hidden.rail.classes.has("gliding")).toBe(false);
    expect(hidden.rail.animations).toHaveLength(0);
    expect(hidden.labels[0].animations).toHaveLength(0);
  });

  it("glides every part that the rail has in both of its states, and none that it has in one: the selector names the parts", () => {
    for (const selector of GLIDING.split(",").map((one) => one.trim())) expect(selector).toMatch(/^(\.|#)/);
    expect(GLIDING).toContain(".dest .lbl");
    expect(GLIDING).toContain(".dest .pill");
    expect(GLIDING).toContain(".brand .mark");
    expect(GLIDING).not.toContain("wordmark");
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The style sheet

describe("the style sheet of the rail", () => {
  const rules = cssRules();

  it("draws the pill that the script moves, in the colour of what is selected, and leaves the pills of the destinations clear under it", () => {
    expect(declarations(rules, ".indicator")).toMatchObject({ position: "absolute", background: "var(--m3-secondary-container)", "pointer-events": "none" });
    expect(declarations(rules, ".indicator[hidden]")).toMatchObject({ display: "none" });
    expect(declarations(rules, '.indicated .dest[aria-current="page"] .pill')).toMatchObject({ background: "transparent" });
    // The pill of the destination draws itself without the script: that is what the rule above is the exception to.
    expect(declarations(rules, '.dest[aria-current="page"] .pill').background).toBe("var(--m3-secondary-container)");
    // Its corners go to 8 while it is pressed, as those of the pills do.
    expect(declarations(rules, '.indicated:has(.dest[aria-current="page"]:active) .indicator')).toMatchObject({ "border-radius": "8px" });
    expect(declarations(rules, ".dest:active .pill")).toMatchObject({ "border-radius": "8px" });
  });

  it("holds what lies in the rail to the width that it is going to while the script moves its parts, and takes the transitions of the rail away", () => {
    expect(declarations(rules, ".rail.gliding,.rail.gliding .brand".split(",")[0])).toBeDefined();
    const gliding = rules.filter((rule) => rule.selectors.some((selector) => selector.startsWith(".rail.gliding")));
    expect(gliding.length).toBeGreaterThanOrEqual(3);
    const widths = gliding.flatMap((rule) => rule.declarations).filter(([property]) => property === "width");
    expect(widths.length).toBeGreaterThan(0);
    for (const [, value] of widths) expect(value).toContain("var(--rail-final)");
  });

  it("gives the pill up in forced colours, where the pill of the destination draws itself in the colours of what is selected", () => {
    const forced = "@media (forced-colors:active)";
    expect(declarations(rules, ".indicator", forced)).toMatchObject({ display: "none" });
    expect(declarations(rules, 'nav .dest[aria-current="page"] .pill', forced)).toMatchObject({ background: "Highlight", color: "HighlightText" });
    expect(declarations(rules, '.indicated .dest[aria-current="page"] .pill', forced)).toMatchObject({ background: "Highlight", color: "HighlightText" });
  });

  it("moves its parts on the springs of the style sheet and on no time of its own", () => {
    for (const rule of rules.filter((one) => one.selectors.some((selector) => /\.indicator|\.indicated|\.gliding|\.dest|\.envtile/.test(selector)))) {
      for (const [property, value] of rule.declarations) {
        if (property !== "transition" && property !== "animation") continue;
        expect(value, rule.selectors.join(",")).not.toMatch(/\d+(\.\d+)?m?s\b(?!\))/);
        expect(value).not.toContain("cubic-bezier");
        if (value !== "none") expect(value).toContain("var(--sp-");
      }
    }
  });
});
