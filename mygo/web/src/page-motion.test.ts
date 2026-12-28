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

// The page that comes, element by element (page-motion.ts), and the icon that turns in as it changes (icon-motion.ts), read as the
// browser plays them: the keyframes of each, frame after frame. The page has no browser here; its elements are the little that the
// motions read and write (motion-fake.ts).

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { spinIcon, SPIN_FROM, SPIN_SCALE } from "./icon-motion";
import { settleTime, STAGGER_MAX, STAGGER_RISE, STAGGER_STEP } from "./motion";
import { type FakeNode, FakeDocument, node, numbersOf, played, walk } from "./motion-fake";
import { enterPage, SHIFT, UNITS, unitsOf } from "./page-motion";
import { SPRINGS } from "./spring";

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
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const asElement = (n: FakeNode): HTMLElement => n as unknown as HTMLElement;
const last = <T>(items: T[]): T => items[items.length - 1];

/** The pages of the interface, with the active one drawn as the overview is: its head, and groups of a head and a list of rows, a row 56 tall, from `top`. */
function pagesOf(page: FakeDocument, groups = 2, rows = 3) {
  const pages = node(page, "main", "", { left: 96, top: 0, width: 900, height: 900 }, page.body);
  pages.id = "pages";
  const active = node(page, "section", "page active", { left: 96, top: 0, width: 900, height: 900 }, pages);
  const head = node(page, "div", "pagehead", { left: 120, top: 20, width: 700, height: 60 }, active);
  let top = 90;
  const units: FakeNode[] = [head];
  const items: FakeNode[] = [];
  for (let g = 0; g < groups; g++) {
    const group = node(page, "section", "group", { left: 120, top, width: 700, height: 40 + rows * 56 }, active);
    units.push(node(page, "div", "grouphead", { left: 120, top, width: 700, height: 40 }, group));
    const list = node(page, "div", "list", { left: 120, top: top + 40, width: 700, height: rows * 56 }, group);
    for (let r = 0; r < rows; r++) {
      const item = node(page, "div", "item", { left: 120, top: top + 40 + r * 56, width: 700, height: 56 }, list);
      units.push(item);
      items.push(item);
    }
    top += 50 + rows * 56;
  }
  return { pages, active, head, units, items };
}

// ---------------------------------------------------------------------------------------------------------------------
// The elements that take part

describe("the elements of a page that come in", () => {
  it("are its heads, its search and the rows of its lists, in the order of the page, and the first that the stagger allows", () => {
    const { active, units } = pagesOf(new FakeDocument(), 2, 3);
    expect(units).toHaveLength(9);
    const taking = unitsOf(asElement(active));
    expect(taking).toHaveLength(STAGGER_MAX);
    expect(taking).toEqual(units.slice(0, STAGGER_MAX));
    for (const selector of [".pagehead", ".grouphead", ".search", ".note", ".list > *", ".detail > *"]) expect(UNITS).toContain(selector);
  });

  it("have the note that stands under a head come after its head and before its rows, and not where a unit holds it", () => {
    const page = new FakeDocument();
    const active = node(page, "section", "page active", { left: 0, top: 0, width: 900, height: 900 }, page.body);
    const head = node(page, "div", "grouphead", { left: 0, top: 0, width: 900, height: 40 }, active);
    const note = node(page, "p", "muted t-body note", { left: 0, top: 40, width: 900, height: 24 }, active);
    const list = node(page, "div", "list", { left: 0, top: 64, width: 900, height: 112 }, active);
    const first = node(page, "div", "item", { left: 0, top: 64, width: 900, height: 56 }, list);
    // A note inside a row is its own part and is carried by the row, as everything that a unit holds is.
    node(page, "p", "note", { left: 0, top: 70, width: 900, height: 20 }, first);
    const second = node(page, "div", "item", { left: 0, top: 120, width: 900, height: 56 }, list);
    expect(unitsOf(asElement(active))).toEqual([head, note, first, second]);
  });

  it("are the outermost: what is inside another that comes is carried by it, and does not come by itself", () => {
    const page = new FakeDocument();
    const active = node(page, "section", "page active", { left: 0, top: 0, width: 900, height: 900 }, page.body);
    const detail = node(page, "div", "detail", { left: 0, top: 0, width: 600, height: 600 }, active);
    const block = node(page, "section", "", { left: 0, top: 0, width: 600, height: 200 }, detail);
    const list = node(page, "div", "list", { left: 0, top: 10, width: 600, height: 100 }, block);
    node(page, "div", "item", { left: 0, top: 10, width: 600, height: 50 }, list);
    const other = node(page, "section", "", { left: 0, top: 210, width: 600, height: 100 }, detail);
    expect(unitsOf(asElement(active))).toEqual([block, other]);
  });

  it("are those that are drawn, on the screen: not one of no size, and not one that lies below the window", () => {
    vi.stubGlobal("window", { innerHeight: 400 });
    const page = new FakeDocument();
    const active = node(page, "section", "page active", { left: 0, top: 0, width: 900, height: 2000 }, page.body);
    const shown = node(page, "div", "pagehead", { left: 0, top: 0, width: 800, height: 60 }, active);
    node(page, "div", "grouphead", { left: 0, top: 80, width: 0, height: 0 }, active);
    const near = node(page, "div", "grouphead", { left: 0, top: 399, width: 800, height: 40 }, active);
    node(page, "div", "grouphead", { left: 0, top: 400, width: 800, height: 40 }, active);
    node(page, "div", "grouphead", { left: 0, top: 1500, width: 800, height: 40 }, active);
    expect(unitsOf(asElement(active))).toEqual([shown, near]);
  });

  // A fold that is closed has no height and its rows are not seen, but the browser lays them out under it, and they have boxes (the rects
  // that Chrome gives them are 700 by 56, one under the other): they would have taken the turns of the rows that are seen.
  it("are not the rows that a fold keeps closed, which have boxes, and are those of a fold that is open", () => {
    const page = new FakeDocument();
    const active = node(page, "section", "page active", { left: 0, top: 0, width: 900, height: 900 }, page.body);
    const head = node(page, "div", "grouphead", { left: 0, top: 0, width: 800, height: 40 }, active);
    const fold = node(page, "div", "fold", { left: 0, top: 40, width: 800, height: 0 }, active);
    const clip = node(page, "div", "", { left: 0, top: 40, width: 800, height: 0 }, fold);
    const list = node(page, "div", "list", { left: 0, top: 40, width: 800, height: 112 }, clip);
    const hidden = [0, 1].map((index) => node(page, "div", "item", { left: 0, top: 40 + index * 56, width: 800, height: 56 }, list));
    const next = node(page, "div", "grouphead", { left: 0, top: 40, width: 800, height: 40 }, active);
    expect(unitsOf(asElement(active))).toEqual([head, next]);
    // Open, it is as tall as its rows, and they come with the page.
    fold.classes.add("open");
    expect(unitsOf(asElement(active))).toEqual([head, ...hidden, next]);
    // A fold that is open inside another that is open comes with it, and one that is open inside a fold that is closed is not seen.
    const inner = node(page, "div", "fold open", { left: 0, top: 40, width: 800, height: 56 }, clip);
    const row = node(page, "div", "item", { left: 0, top: 40, width: 800, height: 56 }, node(page, "div", "list", { left: 0, top: 40, width: 800, height: 56 }, node(page, "div", "", { left: 0, top: 40, width: 800, height: 56 }, inner)));
    expect(unitsOf(asElement(active))).toContain(row);
    fold.classes.delete("open");
    expect(unitsOf(asElement(active))).toEqual([head, next]);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The page that comes

describe("a step forward or back", () => {
  it("has the elements come along the axis of the step, 28 px, each STAGGER_STEP after the one before, with its fade", () => {
    const { pages, units } = pagesOf(new FakeDocument());
    const playing = enterPage(asElement(pages), "forward");
    expect(playing).toHaveLength(STAGGER_MAX);
    expect(SHIFT).toBe(28);
    units.slice(0, STAGGER_MAX).forEach((unit, index) => {
      expect(unit.animations).toHaveLength(1);
      const [slide] = unit.animations;
      // Where it waits for its turn it holds where it starts.
      expect(slide.options.fill).toBe("backwards");
      expect(slide.options.delay).toBe(index * STAGGER_STEP);
      expect(slide.options.duration).toBeCloseTo(Math.max(settleTime(SPRINGS.defaultSpatial), settleTime(SPRINGS.defaultEffects)) * 1000, 6);
      expect(numbersOf(slide.keyframes[0], "transform")[0]).toBe(SHIFT);
      expect(slide.keyframes[0].opacity).toBe(0);
      expect(numbersOf(last(slide.keyframes), "transform")[0]).toBe(0);
      expect(last(slide.keyframes).opacity).toBe(1);
    });
    // The ninth is on the page and does not come: it is where it is.
    expect(units[STAGGER_MAX].animations).toHaveLength(0);
  });

  it("comes from the other side for a step back, and the elements of a page that is not the active one are left alone", () => {
    const page = new FakeDocument();
    const { pages, units } = pagesOf(page);
    const hidden = node(page, "section", "page", { left: 0, top: 0, width: 900, height: 900 }, pages);
    const stranger = node(page, "div", "pagehead", { left: 0, top: 0, width: 800, height: 60 }, hidden);
    enterPage(asElement(pages), "back");
    expect(numbersOf(units[0].animations[0].keyframes[0], "transform")[0]).toBe(-SHIFT);
    expect(stranger.animations).toHaveLength(0);
  });

  it("goes a little past its place on a spring, no more than the spring does, and fades in without passing 1", () => {
    const { pages, units } = pagesOf(new FakeDocument());
    enterPage(asElement(pages), "forward");
    const [slide] = units[0].animations;
    const x = walk(slide, "transform");
    expect(x[0]).toBe(SHIFT);
    expect(last(x)).toBe(0);
    // It passes its place, to the other side, and settles.
    expect(Math.min(...x)).toBeLessThan(0);
    expect(Math.min(...x)).toBeGreaterThan(-0.12 * SHIFT);
    const opacity = walk(slide, "opacity");
    for (let i = 1; i < opacity.length; i++) {
      expect(opacity[i]).toBeGreaterThanOrEqual(opacity[i - 1] - 1e-9);
      expect(opacity[i]).toBeLessThanOrEqual(1);
    }
    // The fade is the quicker: it is whole while the element is still settling.
    const whole = opacity.findIndex((value) => value >= 0.999);
    expect(whole).toBeGreaterThan(0);
    expect(whole).toBeLessThan(x.length - 1);
  });
});

describe("a change of destination, and of the details beside a list", () => {
  it("has the elements rise into place, as the lists of a page do", () => {
    const { pages, units } = pagesOf(new FakeDocument());
    enterPage(asElement(pages), "destination");
    units.slice(0, STAGGER_MAX).forEach((unit, index) => {
      const [rise] = unit.animations;
      expect(numbersOf(rise.keyframes[0], "transform")[0]).toBe(STAGGER_RISE);
      expect(rise.options.delay).toBe(index * STAGGER_STEP);
      expect(rise.options.fill).toBe("backwards");
    });
  });

  it("has only the details come, for a change that is theirs: the list beside them is left alone", () => {
    const page = new FakeDocument();
    const pages = node(page, "main", "", { left: 0, top: 0, width: 900, height: 900 }, page.body);
    pages.id = "pages";
    const active = node(page, "section", "page active listdetail", { left: 0, top: 0, width: 900, height: 900 }, pages);
    const listPane = node(page, "div", "pane-list", { left: 0, top: 0, width: 300, height: 900 }, active);
    const search = node(page, "div", "search", { left: 0, top: 0, width: 300, height: 56 }, listPane);
    const detailPane = node(page, "div", "pane-detail", { left: 300, top: 0, width: 600, height: 900 }, active);
    const detail = node(page, "div", "detail", { left: 300, top: 0, width: 600, height: 600 }, detailPane);
    const parts = [0, 1, 2].map((index) => node(page, "section", "", { left: 300, top: index * 100, width: 600, height: 90 }, detail));
    enterPage(asElement(pages), "detail");
    expect(search.animations).toHaveLength(0);
    for (const part of parts) expect(part.animations).toHaveLength(1);
  });
});

describe("a page that does not come in element by element", () => {
  it("plays nothing for a change that is none, or one that the pages do not know, and none for pages that are not there", () => {
    const { pages, units } = pagesOf(new FakeDocument());
    expect(enterPage(asElement(pages), undefined)).toEqual([]);
    expect(enterPage(asElement(pages), "none")).toEqual([]);
    expect(enterPage(asElement(pages), "sideways")).toEqual([]);
    expect(enterPage(null, "forward")).toEqual([]);
    for (const unit of units) expect(unit.animations).toHaveLength(0);
    const empty = node(new FakeDocument(), "main");
    expect(enterPage(asElement(empty), "forward")).toEqual([]);
  });

  it("leaves it to the style sheet where the browser has no view transitions, which moves the whole page", () => {
    const { pages, units } = pagesOf(new FakeDocument());
    pages.classes.add("enter-forward");
    expect(enterPage(asElement(pages), "forward")).toEqual([]);
    for (const unit of units) expect(unit.animations).toHaveLength(0);
  });

  it("is in place at once for a person who asks for less motion", () => {
    motion.reduced = true;
    const { pages, units } = pagesOf(new FakeDocument());
    for (const kind of ["forward", "back", "destination", "detail"]) expect(enterPage(asElement(pages), kind)).toEqual([]);
    for (const unit of units) expect(unit.animations).toHaveLength(0);
  });

  it("is finished when its animations are: nothing is left to run", () => {
    const { pages, units } = pagesOf(new FakeDocument());
    const playing = enterPage(asElement(pages), "forward");
    for (const animation of playing) animation.finish();
    for (const unit of units) expect(unit.playing).toHaveLength(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The icon that turns in

describe("an icon that changes into another", () => {
  const icon = () => node(new FakeDocument(), "span", "ic", { left: 0, top: 0, width: 24, height: 24 });

  it("turns in from the side that its direction says, small, and upright and whole at the end", () => {
    const there = icon();
    const spin = played(spinIcon(asElement(there), 1));
    expect(numbersOf(spin.keyframes[0], "transform")).toEqual([-SPIN_FROM, SPIN_SCALE]);
    expect(spin.keyframes[0].opacity).toBe(0);
    expect(numbersOf(last(spin.keyframes), "transform")).toEqual([0, 1]);
    expect(last(spin.keyframes).opacity).toBe(1);
    // The other way round, it turns the other way.
    const back = played(spinIcon(asElement(icon()), -1));
    expect(numbersOf(back.keyframes[0], "transform")).toEqual([SPIN_FROM, SPIN_SCALE]);
    // The turn and the size that a caller asks for are those that play.
    const tile = played(spinIcon(asElement(icon()), 1, 40, 0.5));
    expect(numbersOf(tile.keyframes[0], "transform")).toEqual([-40, 0.5]);
  });

  it("goes past upright by a little, on the quick spring of space, and fades in on the quick one of effects, which is whole sooner", () => {
    const spin = played(spinIcon(asElement(icon()), 1));
    const turn = walk(spin, "transform", 0);
    const size = walk(spin, "transform", 1);
    expect(turn[0]).toBe(-SPIN_FROM);
    expect(Math.max(...turn)).toBeGreaterThan(0);
    expect(Math.max(...turn)).toBeLessThan(0.12 * SPIN_FROM);
    expect(Math.max(...size)).toBeGreaterThan(1);
    expect(Math.max(...size)).toBeLessThan(1 + 0.12 * (1 - SPIN_SCALE));
    const opacity = walk(spin, "opacity");
    for (let i = 1; i < opacity.length; i++) expect(opacity[i]).toBeLessThanOrEqual(1);
    expect(opacity.findIndex((value) => value >= 0.999)).toBeLessThan(turn.findIndex((value, frame) => frame > 3 && Math.abs(value) < 0.5));
    expect(spin.options.duration).toBeCloseTo(Math.max(settleTime(SPRINGS.fastSpatial), settleTime(SPRINGS.fastEffects)) * 1000, 6);
  });

  it("plays nothing for an icon that is not there, and for a person who asks for less motion", () => {
    expect(spinIcon(null, 1)).toBeUndefined();
    motion.reduced = true;
    const there = icon();
    expect(spinIcon(asElement(there), 1)).toBeUndefined();
    expect(there.animations).toHaveLength(0);
  });
});
