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

// The rail that is awake while it is touched (rail-life.ts, docs/en/dev/design-system.md#awake-on-touch): the mark of the product
// breathes and turns to the pointer, and the icons of the destinations lean toward it. Read frame after frame, on a screen that a test
// runs, with a fake clock: awake for an entrance burst, on the pointer, the keys and the wheel, then across the tail of 8 s to a
// composition that is still, and from then on no frame and no timer.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ENTRANCE_BURST, ENTRANCE_RELEASE, WEB_TAIL } from "./awake";
import { BREATH_SCALE } from "./motion";
import { FakeDocument, type FakeNode, node, Screen } from "./motion-fake";
import { MAGNET, MAGNET_REACH, MARK_REACH, pull, RailLife, startRailLife, stirRail } from "./rail-life";

// What the person asks of the motion, which the tests turn.
const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
}));

beforeEach(() => {
  // The awake rail is moved by the frames of the screen, which the test runs, and by no timer.
  vi.useFakeTimers();
  motion.reduced = false;
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const asElement = (n: FakeNode): HTMLElement => n as unknown as HTMLElement;
const px = (value: string | undefined): number[] => (value ?? "").match(/-?\d+(?:\.\d+)?/g)?.map(Number) ?? [];

/** The rail with its mark and three destinations, each with the icon of its pill, in a column under the mark. */
function railOf() {
  const page = new FakeDocument();
  const rail = node(page, "aside", "rail", { left: 0, top: 0, width: 96, height: 800 }, page.body);
  const brand = node(page, "div", "brand", { left: 12, top: 16, width: 72, height: 60 }, rail);
  const mark = node(page, "span", "mark", { left: 26, top: 20, width: 44, height: 44 }, brand);
  const icons = [0, 1, 2].map((index) => {
    const dest = node(page, "a", "dest", { left: 12, top: 290 + index * 64, width: 72, height: 64 }, rail);
    const pill = node(page, "span", "pill", { left: 20, top: 296 + index * 64, width: 56, height: 32 }, dest);
    return node(page, "span", "ic", { left: 36, top: 300 + index * 64, width: 24, height: 24 }, pill);
  });
  return { page, rail, mark, icons };
}

/** The pointer over the rail at (x, y) of the window. */
const point = (rail: FakeNode, x: number, y: number, pointerType = "mouse"): void => rail.dispatch("pointermove", { clientX: x, clientY: y, pointerType });

/** Whether the mark and the icons are where they rest: nothing of their own is set. */
function atRest(r: ReturnType<typeof railOf>): boolean {
  const marked = ["scale", "rotate", "translate"].every((property) => r.mark.style[property] === undefined);
  return marked && r.icons.every((icon) => icon.style.translate === undefined);
}

// ---------------------------------------------------------------------------------------------------------------------
// The pull of the pointer

describe("the pull of the pointer on a point of the rail", () => {
  it("is none without a pointer, none on the pointer itself, and none beyond its reach", () => {
    expect(pull(null, 10, 10)).toEqual({ x: 0, y: 0 });
    expect(pull({ x: 10, y: 10 }, 10, 10)).toEqual({ x: 0, y: 0 });
    expect(pull({ x: 10 + MAGNET_REACH, y: 10 }, 10, 10)).toEqual({ x: 0, y: 0 });
    expect(pull({ x: 500, y: 10 }, 10, 10)).toEqual({ x: 0, y: 0 });
  });

  it("is toward the pointer, strongest near it, and at most 1", () => {
    const near = pull({ x: 20, y: 0 }, 0, 0);
    const far = pull({ x: 80, y: 0 }, 0, 0);
    expect(near.x).toBeGreaterThan(far.x);
    expect(far.x).toBeGreaterThan(0);
    expect(near.y).toBe(0);
    expect(Math.hypot(near.x, near.y)).toBeLessThanOrEqual(1);
    expect(pull({ x: 0, y: -40 }, 0, 0).y).toBeLessThan(0);
    const diagonal = pull({ x: 30, y: 40 }, 0, 0);
    expect(diagonal.x / diagonal.y).toBeCloseTo(0.75, 6);
    // It is nothing at the edge of the reach, and goes to it smoothly.
    expect(pull({ x: MAGNET_REACH - 0.5, y: 0 }, 0, 0).x).toBeLessThan(0.001);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The rail that is awake

describe("the rail that is awake", () => {
  it("is awake for its entrance, with the mark that breathes, and rests as it ends to a composition that is still", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    expect(screen.waiting).toBe(true);
    // The first second of the entrance: the mark breathes, a little larger than it rests and by no more than its breath.
    const scales: number[] = [];
    for (let i = 0; i < 30; i++) {
      screen.run(1000 / 30);
      if (r.mark.style.scale !== undefined) scales.push(Number(r.mark.style.scale));
    }
    expect(scales.length).toBeGreaterThan(25);
    expect(Math.max(...scales)).toBeGreaterThan(1);
    expect(Math.max(...scales)).toBeLessThanOrEqual(1 + BREATH_SCALE + 1e-6);
    expect(Math.min(...scales)).toBeGreaterThanOrEqual(1 - 1e-6);
    expect(r.mark.style.rotate).toMatch(/rad$/);
    expect(life.loop.frames).toBeGreaterThan(25);

    // The entrance has no tail of its own: it ends with the quick release of its last quarter of a second, and not much beyond it.
    screen.run(ENTRANCE_BURST);
    screen.run(500);
    expect(life.clock.awake(screen.time)).toBe(false);
    expect(screen.waiting).toBe(false);
    expect(life.loop.scheduled).toBe(false);
    expect(atRest(r)).toBe(true);

    // And from then on it asks for no frame and sets no timer, whatever time passes.
    const asked = screen.requested;
    const painted = life.loop.frames;
    screen.run(60_000);
    expect(screen.requested).toBe(asked);
    expect(life.loop.frames).toBe(painted);
    expect(vi.getTimerCount()).toBe(0);
    life.stop();
  });

  it("is awake for its entrance and no longer, and the breath of the mark eases down across the release that ends it, never up", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    // The mark's turn is its breath: how far it is from still is how awake the rail is.
    const amplitude: { at: number; size: number }[] = [];
    const start = screen.time;
    let rested = 0;
    for (let i = 0; i < 700; i++) {
      screen.run(1000 / 60);
      if (r.mark.style.scale !== undefined) amplitude.push({ at: screen.time - start, size: Number(r.mark.style.scale) - 1 });
      else if (rested === 0) rested = screen.time - start;
    }
    // It rests as the entrance ends, a frame or two on either side of it, and not for the tail of a touch after it.
    expect(rested).toBeGreaterThan(ENTRANCE_BURST - ENTRANCE_RELEASE);
    expect(rested).toBeLessThanOrEqual(ENTRANCE_BURST + 100);
    // The size of the breath is bounded by the energy: full for the burst, and falling in the release toward 0.
    const peak = (from: number, to: number) => Math.max(...amplitude.filter((frame) => frame.at >= from && frame.at < to).map((frame) => frame.size));
    expect(peak(0, ENTRANCE_BURST - ENTRANCE_RELEASE)).toBeGreaterThan(0.02);
    expect(peak(ENTRANCE_BURST - 100, ENTRANCE_BURST + 100)).toBeLessThan(0.02);
    expect(peak(ENTRANCE_BURST - ENTRANCE_RELEASE, ENTRANCE_BURST - 150)).toBeGreaterThan(peak(ENTRANCE_BURST - 100, ENTRANCE_BURST + 100));
    life.stop();
  });

  it("has the mark turn and move toward the pointer, by at most its reach", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    screen.run(400);
    // A pointer to the right of the mark, near it.
    point(r.rail, 70, 42);
    screen.run(300);
    const [x, y] = px(r.mark.style.translate);
    expect(x).toBeGreaterThan(0.5);
    expect(x).toBeLessThanOrEqual(MARK_REACH + 1e-6);
    expect(Math.abs(y)).toBeLessThan(0.01);
    const turnedTo = px(r.mark.style.rotate)[0];
    // To the left of it, it goes the other way.
    point(r.rail, 20, 42);
    screen.run(300);
    expect(px(r.mark.style.translate)[0]).toBeLessThan(-0.5);
    expect(px(r.mark.style.rotate)[0]).toBeLessThan(turnedTo);
    life.stop();
  });

  it("has the icons lean toward the pointer by at most 3 px, on a spring of their own, and go back where they rest", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    // The rail has been shown (a pointer that comes as it does is the window arriving), and a pointer that comes after is a touch.
    screen.run(ENTRANCE_BURST + 100);
    // A pointer to the right of the first icon, which is at (36..60, 300..324), with its centre at (48, 312).
    point(r.rail, 66, 312);
    const leans: number[] = [];
    for (let i = 0; i < 40; i++) {
      screen.run(1000 / 30);
      leans.push(px(r.icons[0].style.translate)[0] ?? 0);
    }
    expect(Math.max(...leans)).toBeGreaterThan(1);
    // A spring goes a little past what it leans to, and the lean to is at most the magnet: the quick spring goes 10 % past.
    expect(Math.max(...leans)).toBeLessThanOrEqual(MAGNET * 1.12);
    expect(px(r.icons[0].style.translate)[1] ?? 0).toBeCloseTo(0, 2);
    // The icon nearer to the pointer leans more than the one that is farther from it.
    expect(Math.abs(px(r.icons[0].style.translate)[0])).toBeGreaterThan(Math.abs(px(r.icons[2].style.translate)[0] ?? 0));
    // The pointer leaves: they come back.
    r.rail.dispatch("pointerleave");
    screen.run(WEB_TAIL + ENTRANCE_BURST + 500);
    expect(atRest(r)).toBe(true);
    expect(screen.waiting).toBe(false);
    life.stop();
  });

  it("leaves nothing leaning at the end of the tail, even for a pointer that never left: the last frame puts everything where it rests", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    // A pointer that moved over the rail and was never heard to leave (no enter, no leave): it holds nothing, and what it leans to is its last place.
    point(r.rail, 66, 312);
    screen.run(1000);
    expect(r.icons[0].style.translate).toBeDefined();
    screen.run(ENTRANCE_BURST + WEB_TAIL + 1000);
    expect(screen.waiting).toBe(false);
    expect(atRest(r)).toBe(true);
    life.stop();
  });

  // The desktop's rail is touched as the pointer comes onto it and as it moves over it, and rests after the tail of the last touch with the
  // pointer where it is: its frames read the layout of every icon, and a pointer that rests on it must not ask for them for ever.
  it("rests after the tail where the pointer comes onto it and stays, and asks for no frame, and a pointer that moves keeps it awake", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    screen.run(ENTRANCE_BURST + WEB_TAIL + 500);
    expect(screen.waiting).toBe(false);
    // The pointer comes onto the rail and rests where it came: no move, and no leave is told.
    r.rail.dispatch("pointerenter");
    expect(screen.waiting).toBe(true);
    screen.run(1000);
    expect(atRest(r)).toBe(false);
    screen.run(WEB_TAIL + 600);
    expect([screen.waiting, life.loop.scheduled, atRest(r)]).toEqual([false, false, true]);
    const asked = screen.requested;
    const painted = life.loop.frames;
    screen.run(120_000);
    expect(screen.requested).toBe(asked);
    expect(life.loop.frames).toBe(painted);
    expect(vi.getTimerCount()).toBe(0);

    // A pointer that moves over it keeps it at full energy for as long as it moves, past the tail of one touch, with the icons leaning.
    for (let moved = 0; moved < WEB_TAIL + 3000; moved += 100) {
      point(r.rail, 66, 312);
      screen.run(100);
    }
    expect(screen.waiting).toBe(true);
    expect(life.clock.energy(screen.time)).toBeGreaterThan(0.99);
    expect(px(r.icons[0].style.translate)[0]).toBeGreaterThan(1);
    // It stops moving, and the rail rests after the tail of the last move though the pointer is where it was: everything is put back.
    screen.run(WEB_TAIL + 600);
    expect([screen.waiting, life.loop.scheduled, atRest(r)]).toEqual([false, false, true]);
    life.stop();
  });

  it("does not lean toward a finger", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    point(r.rail, 66, 312, "touch");
    screen.run(600);
    for (const icon of r.icons) expect(icon.style.translate).toBeUndefined();
    life.stop();
  });

  it("is woken by the keys and the wheel, and by the change of the destination, and rests again after each", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    screen.run(ENTRANCE_BURST + WEB_TAIL + 500);
    expect(screen.waiting).toBe(false);
    for (const wake of [() => r.rail.dispatch("keydown"), () => r.rail.dispatch("wheel"), () => life.stir()]) {
      wake();
      expect(screen.waiting).toBe(true);
      screen.run(300);
      expect(r.mark.style.scale).toBeDefined();
      screen.run(WEB_TAIL + 600);
      expect(screen.waiting).toBe(false);
      expect(atRest(r)).toBe(true);
    }
    life.stop();
  });

  it("is stopped at once by a page that is hidden or a window that lost the focus, and goes on when it is back", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    // A key touches it after its entrance, and it is awake for the tail of the web interface.
    screen.run(ENTRANCE_BURST + 100);
    r.rail.dispatch("keydown");
    screen.run(500);
    const painted = life.loop.frames;
    screen.hidden = true;
    screen.change();
    expect(screen.waiting).toBe(false);
    expect(life.loop.scheduled).toBe(false);
    screen.run(30_000);
    expect(life.loop.frames).toBe(painted);
    // The same for a window that lost the focus.
    screen.hidden = false;
    screen.blurred = true;
    screen.change();
    screen.run(5000);
    expect(life.loop.frames).toBe(painted);
    // Back, it goes on from where it was: the time that it was away does not count against its tail.
    screen.blurred = false;
    screen.change();
    expect(screen.waiting).toBe(true);
    screen.run(1000);
    expect(life.loop.frames).toBeGreaterThan(painted);
    expect(life.clock.awake(screen.time)).toBe(true);
    life.stop();
  });

  it("is drawn once, still, for a person who asks for less motion, and asks for no frame", () => {
    motion.reduced = true;
    const screen = new Screen();
    screen.reduce = true;
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    point(r.rail, 66, 312);
    r.rail.dispatch("keydown");
    screen.run(5000);
    expect(screen.requested).toBe(0);
    expect(life.loop.frames).toBe(0);
    expect(atRest(r)).toBe(true);
    life.stop();
  });

  it("takes everything away when it is stopped: the listeners, the watch of the window, the frame, and what it drew", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    point(r.rail, 66, 312);
    screen.run(400);
    expect(r.rail.listenerCount()).toBeGreaterThan(5);
    expect(screen.watching).toBeGreaterThan(0);
    expect(r.icons[0].style.translate).toBeDefined();
    life.stop();
    expect(r.rail.listenerCount()).toBe(0);
    expect(screen.watching).toBe(0);
    expect(screen.waiting).toBe(false);
    expect(atRest(r)).toBe(true);
    const asked = screen.requested;
    screen.run(2000);
    expect(screen.requested).toBe(asked);
  });

  it("is started once for a rail, and its destination changing wakes it", () => {
    const screen = new Screen();
    const r = railOf();
    const first = startRailLife(asElement(r.rail), screen.host);
    expect(startRailLife(asElement(r.rail), screen.host)).toBe(first);
    screen.run(ENTRANCE_BURST + WEB_TAIL + 500);
    expect(screen.waiting).toBe(false);
    stirRail();
    expect(screen.waiting).toBe(true);
    screen.run(WEB_TAIL + 600);
    expect(screen.waiting).toBe(false);
    // Another rail has the rail that was started stopped.
    const other = railOf();
    const second = startRailLife(asElement(other.rail), screen.host);
    expect(second).not.toBe(first);
    expect(r.rail.listenerCount()).toBe(0);
    second.stop();
  });

  it("does not throw an icon when a frame comes late: the step that it takes is bounded", () => {
    const screen = new Screen();
    const r = railOf();
    const life = new RailLife(asElement(r.rail), screen.host);
    life.start();
    point(r.rail, 66, 312);
    const leans: number[] = [];
    for (let i = 0; i < 30; i++) {
      // Frames that come a second apart.
      screen.run(1000, 1);
      leans.push(px(r.icons[0].style.translate)[0] ?? 0);
    }
    for (const lean of leans) expect(Math.abs(lean)).toBeLessThanOrEqual(MAGNET * 1.15);
    life.stop();
  });
});
