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

// The end of a scroll that stretches (stretch.ts): where the wheel pushes a list that is at its end, what it holds is drawn out from the
// edge against a resistance, and when the wheel stops it goes back on a spring. Read as the browser plays it: the keyframes frame after
// frame, the wheel and its pause on a clock that a test runs. The page has no browser here (motion-fake.ts).

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { settleTime } from "./motion";
import { type FakeNode, FakeDocument, node, numbersOf, Timers, walk } from "./motion-fake";
import { SPRINGS } from "./spring";
import { band, drawn, installStretch, overscrolls, push, pushed, SCROLLERS, shares, STRETCH_FLOOR, STRETCH_GRIP, STRETCH_MOST, STRETCH_QUIET } from "./stretch";

// What the person asks of the motion, which the tests turn.
const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
}));

let frames: ReturnType<typeof vi.fn>;

beforeEach(() => {
  // The wheel that stops is seen by one timer, which a test runs by hand or on the fake clock: nothing else runs, and no frame is asked for.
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

/** A list of rows, 1000 tall in a window of 400: at its start, unless it is scrolled to `scrollTop`. */
function scrollerOf(scrollTop = 0, rows = 5) {
  const page = new FakeDocument();
  const scroller = node(page, "div", "paletteresults", { left: 0, top: 0, width: 600, height: 400 }, page.body);
  scroller.scrollHeight = 1000;
  scroller.clientHeight = 400;
  scroller.scrollTop = scrollTop;
  const items = Array.from({ length: rows }, (_, at) => node(page, "div", "paletteitem", { left: 0, top: at * 200, width: 600, height: 200 }, scroller));
  return { page, scroller, items };
}

const AT_END = 600;
const offset = (item: FakeNode): number => numbersOf({ transform: item.style.transform }, "transform")[0] ?? 0;

// ---------------------------------------------------------------------------------------------------------------------
// The band

describe("the rubber band", () => {
  it("draws nothing for no push, and as far as the wheel goes at first, by the grip of it, and the farther the less", () => {
    expect(band(0)).toBe(0);
    expect(band(1)).toBeCloseTo(STRETCH_GRIP, 1);
    let before = 0;
    let slope = Infinity;
    for (let asked = 10; asked <= 1000; asked += 10) {
      const drawnOut = band(asked);
      // It goes on drawing out, and at a rate that falls.
      expect(drawnOut).toBeGreaterThan(before);
      expect(drawnOut - before).toBeLessThanOrEqual(slope + 1e-9);
      slope = drawnOut - before;
      before = drawnOut;
    }
  });

  it("approaches STRETCH_MOST and never reaches it, and is the same on the other side with the sign of it", () => {
    expect(band(100_000)).toBeLessThanOrEqual(STRETCH_MOST);
    expect(band(100)).toBeLessThan(STRETCH_MOST);
    expect(band(1000)).toBeGreaterThan(STRETCH_MOST * 0.9);
    for (const asked of [1, 20, 300, 5000]) expect(band(-asked)).toBeCloseTo(-band(asked), 12);
  });
});

describe("the rows of a list that is stretched", () => {
  it("move by a share of the pull each: the row farthest from the edge that is pushed all of it, the one at the edge STRETCH_FLOOR of it", () => {
    const end = shares(5, "end");
    expect(end[0]).toBe(1);
    expect(end[4]).toBeCloseTo(STRETCH_FLOOR, 12);
    for (let i = 1; i < end.length; i++) expect(end[i]).toBeLessThan(end[i - 1]);
    // At the start it is the other way round, and the same.
    expect(shares(5, "start")).toEqual([...end].reverse());
    for (const share of end) {
      expect(share).toBeGreaterThanOrEqual(STRETCH_FLOOR);
      expect(share).toBeLessThanOrEqual(1);
    }
    // They are drawn apart evenly: the shares of rows that are next to each other differ by the same.
    for (let i = 2; i < end.length; i++) expect(end[i - 1] - end[i]).toBeCloseTo(end[i - 2] - end[i - 1], 12);
    expect(shares(1, "end")).toEqual([1]);
    expect(shares(0, "end")).toEqual([]);
    expect(shares(2, "end")).toEqual([1, STRETCH_FLOOR]);
  });
});

describe("the platforms that overscroll by themselves", () => {
  it("are those of the touch and of the trackpad that bounces: the style sheet leaves them theirs", () => {
    for (const agent of [
      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15",
      "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15",
      "Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15",
      "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 Chrome/120 Mobile Safari/537.36",
    ]) {
      expect(overscrolls(agent), agent).toBe(true);
    }
    for (const agent of [
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36",
      "Mozilla/5.0 (X11; Linux x86_64; rv:121.0) Gecko/20100101 Firefox/121.0",
      "",
    ]) {
      expect(overscrolls(agent), agent).toBe(false);
    }
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The push

describe("a push of the wheel at the end of a list", () => {
  it("is toward the end that the list is at, and toward none where it is not at one or has nothing to scroll", () => {
    const start = scrollerOf(0);
    expect(pushed(asElement(start.scroller), -30)).toBe("start");
    expect(pushed(asElement(start.scroller), 30)).toBeNull();
    const end = scrollerOf(AT_END);
    expect(pushed(asElement(end.scroller), 30)).toBe("end");
    expect(pushed(asElement(end.scroller), -30)).toBeNull();
    const middle = scrollerOf(200);
    expect(pushed(asElement(middle.scroller), 30)).toBeNull();
    expect(pushed(asElement(middle.scroller), -30)).toBeNull();
    // A list that is not larger than its window has no end to be pushed past, and no push of nothing is one.
    const short = scrollerOf(0);
    short.scroller.scrollHeight = 400;
    expect(pushed(asElement(short.scroller), -30)).toBeNull();
    expect(pushed(asElement(end.scroller), 0)).toBeNull();
  });

  it("moves what the list holds on with the wheel, the rows drawn apart: more with each push and by less each time", () => {
    const timers = new Timers();
    const { scroller, items } = scrollerOf(AT_END);
    expect(push(asElement(scroller), 40, timers)).toBe(true);
    const first = band(40);
    // The wheel goes down, and what the list holds goes up with it, the row at the top the most and the one at the bottom, where it is pushed, the least.
    const share = shares(5, "end");
    items.forEach((item, at) => expect(offset(item)).toBeCloseTo(-first * share[at], 3));
    expect(offset(items[0])).toBeLessThan(offset(items[4]));
    expect(offset(items[4])).toBeLessThan(0);
    // The rows are drawn apart: the gaps between them are larger than they are at rest.
    for (let at = 1; at < items.length; at++) expect(offset(items[at]) - offset(items[at - 1])).toBeGreaterThan(0);
    expect(drawn(asElement(scroller))).toBeCloseTo(first, 6);
    push(asElement(scroller), 40, timers);
    expect(drawn(asElement(scroller))).toBeCloseTo(band(80), 6);
    expect(band(80) - band(40)).toBeLessThan(first);
    // Many pushes draw it out toward the most it goes, and not past it.
    for (let i = 0; i < 100; i++) push(asElement(scroller), 40, timers);
    expect(drawn(asElement(scroller))).toBeLessThanOrEqual(STRETCH_MOST);
    expect(drawn(asElement(scroller))).toBeGreaterThan(STRETCH_MOST * 0.9);
    // Only one thing waits for the wheel to stop, however many pushes came.
    expect(timers.count).toBe(1);
    timers.advance(STRETCH_QUIET);
    for (const animation of items.flatMap((item) => item.playing)) animation.finish();
  });

  it("is toward the start at the start, the other way: what the list holds goes down with the wheel, the row at the bottom the most", () => {
    const timers = new Timers();
    const { scroller, items } = scrollerOf(0);
    expect(push(asElement(scroller), -60, timers)).toBe(true);
    const share = shares(5, "start");
    items.forEach((item, at) => expect(offset(item)).toBeCloseTo(-band(-60) * share[at], 3));
    expect(offset(items[4])).toBeGreaterThan(offset(items[0]));
    expect(offset(items[0])).toBeGreaterThan(0);
    timers.advance(STRETCH_QUIET);
    for (const animation of items.flatMap((item) => item.playing)) animation.finish();
  });

  it("is none where the list is not at an end: it scrolls, as the browser has it", () => {
    const timers = new Timers();
    const { scroller, items } = scrollerOf(200);
    expect(push(asElement(scroller), 40, timers)).toBe(false);
    expect(push(asElement(scroller), -40, timers)).toBe(false);
    for (const item of items) expect(item.style.transform).toBeUndefined();
    expect(timers.count).toBe(0);
  });

  it("is none for a person who asks for less motion", () => {
    motion.reduced = true;
    const timers = new Timers();
    const { scroller, items } = scrollerOf(AT_END);
    expect(push(asElement(scroller), 40, timers)).toBe(false);
    for (const item of items) expect(item.style.transform).toBeUndefined();
    expect(timers.count).toBe(0);
  });
});

describe("the list that was drawn out, when the wheel stops", () => {
  it("goes back on the default spring of space: from where it was, past its place a little, and exactly in it at the end", () => {
    const timers = new Timers();
    const { scroller, items } = scrollerOf(AT_END);
    for (let i = 0; i < 6; i++) push(asElement(scroller), 40, timers);
    const from = drawn(asElement(scroller));
    expect(from).toBeGreaterThan(10);
    // The wheel goes on: nothing goes back.
    timers.advance(STRETCH_QUIET - 1);
    for (const item of items) expect(item.animations).toHaveLength(0);
    timers.advance(1);
    // It is let go: what was drawn is cleared, and each row plays its way back, from where it was.
    expect(timers.count).toBe(0);
    const share = shares(5, "end");
    items.forEach((item, at) => {
      expect(item.style.transform).toBe("");
      expect(item.animations).toHaveLength(1);
      const [back] = item.animations;
      expect(numbersOf(back.keyframes[0], "transform")[0]).toBeCloseTo(-from * share[at], 2);
      expect(numbersOf(last(back.keyframes), "transform")[0]).toBe(0);
      expect(back.options.duration).toBeCloseTo(settleTime(SPRINGS.defaultSpatial) * 1000, 6);
    });
    // The row that moved the most goes back by a way that passes its place by a little, to the other side, and settles.
    const way = walk(items[0].animations[0], "transform");
    expect(way[0]).toBeCloseTo(-from, 2);
    expect(Math.max(...way)).toBeGreaterThan(0);
    expect(Math.max(...way)).toBeLessThan(0.12 * from);
    expect(last(way)).toBe(0);
    // They all go back together, on one spring: each is its share of the same way.
    const near = walk(items[4].animations[0], "transform");
    way.forEach((value, frame) => expect(near[frame]).toBeCloseTo(value * (share[4] / share[0]), 2));
    // When they are over, nothing is left.
    for (const animation of items.flatMap((item) => item.playing)) animation.finish();
    expect(drawn(asElement(scroller))).toBe(0);
    for (const item of items) expect(item.playing).toHaveLength(0);
    expect(timers.count).toBe(0);
  });

  it("is drawn out again from where it is where the wheel comes while it goes back, and goes back when that stops", () => {
    const timers = new Timers();
    const { scroller, items } = scrollerOf(AT_END);
    for (let i = 0; i < 4; i++) push(asElement(scroller), 40, timers);
    timers.advance(STRETCH_QUIET);
    const [first] = items.map((item) => item.animations[0]);
    // A wheel while it goes back takes over: the spring back is cancelled and what is drawn is the push.
    expect(push(asElement(scroller), 40, timers)).toBe(true);
    expect(first.playState).toBe("idle");
    expect(drawn(asElement(scroller))).toBeCloseTo(band(40), 6);
    for (const item of items) expect(item.playing).toHaveLength(0);
    // Its stopping is seen again: it goes back, and it is not left drawn out.
    expect(timers.count).toBe(1);
    timers.advance(STRETCH_QUIET);
    for (const item of items) {
      expect(item.style.transform).toBe("");
      expect(item.playing).toHaveLength(1);
    }
    for (const animation of items.flatMap((item) => item.playing)) animation.finish();
    expect(drawn(asElement(scroller))).toBe(0);
  });

  it("is taken up by a push the other way, which follows the wheel back, and is let go from what is left", () => {
    const timers = new Timers();
    const { scroller, items } = scrollerOf(AT_END);
    for (let i = 0; i < 5; i++) push(asElement(scroller), 40, timers);
    const full = drawn(asElement(scroller));
    // The wheel turns: the list scrolls up by itself, and what was drawn out is taken up by as much.
    expect(push(asElement(scroller), -80, timers)).toBe(true);
    expect(drawn(asElement(scroller))).toBeLessThan(full);
    expect(drawn(asElement(scroller))).toBeCloseTo(band(120), 6);
    expect(offset(items[0])).toBeCloseTo(-band(120), 3);
    // All the way: nothing is drawn.
    scroller.scrollTop = AT_END - 50;
    push(asElement(scroller), -500, timers);
    expect(drawn(asElement(scroller))).toBe(0);
    timers.advance(STRETCH_QUIET);
    for (const item of items) expect(item.animations).toHaveLength(0);
    expect(timers.count).toBe(0);
  });

  it("goes back at once, with no spring, for a person who asks for less motion, and for a list that cannot animate", () => {
    const timers = new Timers();
    const { scroller, items } = scrollerOf(AT_END);
    push(asElement(scroller), 80, timers);
    motion.reduced = true;
    timers.advance(STRETCH_QUIET);
    for (const item of items) {
      expect(item.style.transform).toBe("");
      expect(item.animations).toHaveLength(0);
    }
    expect(drawn(asElement(scroller))).toBe(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The document

describe("the wheel of the document", () => {
  const wheel = (page: FakeDocument, target: FakeNode, deltaY: number, deltaMode = 0) => page.fire("wheel", { target, deltaY, deltaMode });

  it("is heard where the browser has no overscroll of its own, at the lists that stretch, and nowhere else", () => {
    vi.stubGlobal("window", globalThis);
    const { page, scroller, items } = scrollerOf(AT_END);
    const stop = installStretch(page as unknown as Document, "Mozilla/5.0 (X11; Linux x86_64; rv:121.0) Gecko/20100101 Firefox/121.0");
    wheel(page, items[2], 40);
    expect(drawn(asElement(scroller))).toBeCloseTo(band(40), 6);
    // A target that is in none of them.
    const outside = node(page, "div", "page", { left: 0, top: 0, width: 10, height: 10 }, page.body);
    outside.scrollHeight = 1000;
    outside.clientHeight = 400;
    outside.scrollTop = AT_END;
    wheel(page, outside, 40);
    expect(outside.style.transform).toBeUndefined();
    // Lines are not pixels: a wheel of lines is as many pixels as a line is.
    const lines = scrollerOf(AT_END);
    installStretch(lines.page as unknown as Document, "Linux");
    wheel(lines.page, lines.items[0], 2, 1);
    expect(drawn(asElement(lines.scroller))).toBeCloseTo(band(32), 6);
    // Stopped, it hears nothing more.
    stop();
    wheel(page, items[0], 40);
    expect(drawn(asElement(scroller))).toBeCloseTo(band(40), 6);
    // The wheel stops: the timers of the three go, and the rows go back.
    vi.advanceTimersByTime(STRETCH_QUIET);
    for (const animation of [...items, ...lines.items].flatMap((item) => item.playing)) animation.finish();
    expect(SCROLLERS).toContain(".paletteresults");
    expect(SCROLLERS).toContain(".rail");
    expect(SCROLLERS).toContain(".menu");
  });

  it("is left to the browser on the platforms that overscroll by themselves: nothing is heard", () => {
    const { page, scroller, items } = scrollerOf(AT_END);
    const stop = installStretch(page as unknown as Document, "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)");
    wheel(page, items[0], 40);
    expect(drawn(asElement(scroller))).toBe(0);
    for (const item of items) expect(item.style.transform).toBeUndefined();
    stop();
  });

  it("does not stretch a target that is not an element", () => {
    const { page } = scrollerOf(AT_END);
    const stop = installStretch(page as unknown as Document, "Linux");
    expect(() => page.fire("wheel", { target: null, deltaY: 40, deltaMode: 0 })).not.toThrow();
    expect(() => page.fire("wheel", { target: {}, deltaY: 40, deltaMode: 0 })).not.toThrow();
    stop();
  });
});
