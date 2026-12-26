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

// The calm mark (calm.ts), held to the contract of awake on touch (docs/en/dev/design-system.md#awake-on-touch): it breathes while it is
// touched and across WEB_TAIL, and then it rests, exactly as it is drawn, with no frame asked for and no timer; a page that is hidden stops it
// at once, a person who asks for less motion never sees it move, and a mark that the page no longer has takes its listeners away. The
// clock is a fake one (a screen that gives frames of 60 Hz), and the marks are elements that keep what was set on them.

import { readFileSync } from "node:fs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ENTRANCE_DEFAULT, ENTRANCE_RELEASE, WEB_TAIL } from "./awake";
import { BADGE_ICON, BADGE_SIZE, CALM_ICON, CALM_SIZE, CalmMark, calmMark, calmState, markCount, wireCalm } from "./calm";
import { stableHash } from "./dom";
import { drawn, textBetweenTags } from "./fake-page";
import { BREATH_SCALE, BREATH_TURN, breathPhase } from "./motion";
import { FakeDoc, FakeEl, FRAME, Screen } from "./overview-fake";

let page: FakeDoc;
let screen: Screen;
let made: FakeEl[] = [];
let drivers: CalmMark[] = [];
let frames: ReturnType<typeof vi.fn>;

/** A mark as the page draws it: the element, and the icon that it holds, which stays upright. */
function mark(name = "attention-calm", state = "Nothing needs attention"): FakeEl {
  const element = new FakeEl(page, "span");
  element.classes.add("calm");
  element.dataset.calm = name;
  element.dataset.state = state;
  element.append(new FakeEl(page, "svg"));
  made.push(element);
  return element;
}

const asElement = (node: FakeEl): HTMLElement => node as unknown as HTMLElement;
const asParent = (node: FakeEl): ParentNode => node as unknown as ParentNode;
function driver(node: FakeEl): CalmMark {
  const calm = new CalmMark(asElement(node), screen.host);
  drivers.push(calm);
  return calm;
}

/** The scale and the turn (in radians) that a mark is drawn with, and the turn of its icon. */
const look = (node: FakeEl) => ({
  scale: node.style.scale === undefined ? undefined : Number(node.style.scale),
  turn: node.style.rotate === undefined ? undefined : Number.parseFloat(node.style.rotate),
  icon: node.children[0].style.rotate === undefined ? undefined : Number.parseFloat(node.children[0].style.rotate),
});

/** Whether the mark is drawn as the page draws it, with nothing set on it. */
const resting = (node: FakeEl): boolean => node.style.scale === undefined && node.style.rotate === undefined && node.children[0].style.rotate === undefined;

/** Runs the screen for `ms`, a frame at a time, and says when the last frame was painted, which is `null` where none was. */
function runTo(mark: CalmMark, ms: number): number | null {
  let last: number | null = null;
  for (const end = screen.time + ms; screen.time < end; ) {
    const painted = mark.loop.frames;
    screen.run(FRAME);
    if (mark.loop.frames !== painted) last = screen.time;
  }
  return last;
}

beforeEach(() => {
  // A mark asks for its frames of the screen, which is the fake one: no timer and no `requestAnimationFrame` of the page is ever used.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  page = new FakeDoc();
  screen = new Screen();
  made = [];
  drivers = [];
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for of the page").not.toHaveBeenCalled();
  // The marks that a test made are gone from the page: the page that draws again takes them away.
  for (const calm of drivers) calm.stop();
  for (const node of made) node.attached = false;
  wireCalm(asParent(new FakeEl(page)), screen.host);
  expect(markCount(), "marks left").toBe(0);
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("what the page draws", () => {
  it("is the sunny shape with an icon on it, named by what it stands for, and hidden from assistive technology, with no word of its own", () => {
    const markup = drawn(calmMark("attention-calm", "check-circle", "Nothing needs attention"));
    expect(markup).toContain('class="calm"');
    // (`drawn` prints a value that the template binds without the quotes that the browser is given.)
    expect(markup).toContain("data-calm=attention-calm");
    expect(markup).toContain("data-state=Nothing needs attention");
    // What it stands for is its tooltip, as that of the check of the desktop is.
    expect(markup).toContain("title=Nothing needs attention");
    expect(markup).toContain('aria-hidden="true"');
    expect(markup).toContain("#i-check-circle");
    // It says nothing: what it stands for is said by the words beside it.
    expect(textBetweenTags(markup).trim()).toBe("");
  });

  it("is the badge of an empty page above its title, which is the only words that it has", () => {
    const markup = drawn(calmState("notices-empty", "notifications", "No notices"));
    expect(markup).toContain('class="state"');
    expect(markup).toContain('class="calm badge"');
    expect(markup).toContain("data-calm=notices-empty");
    expect(markup).toContain('aria-hidden="true"');
    expect(markup).toContain("#i-notifications");
    // (The title has the turn that it comes in on bound to it, which `drawn` leaves out and a space stands for.)
    expect(markup).toContain("<h2 >No notices</h2>");
    expect(textBetweenTags(markup).trim()).toBe("No notices");
  });

  it("is 32 px with a 16 px icon beside a title, and 112 px with a 48 px icon on the page, in the container colours, clipped to the sunny shape", () => {
    expect([CALM_SIZE, CALM_ICON, BADGE_SIZE, BADGE_ICON]).toEqual([32, 16, 112, 48]);
    const sheet = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
    const rule = (selector: string): string => {
      const at = sheet.indexOf(selector + "{");
      expect(at, selector).toBeGreaterThanOrEqual(0);
      return sheet.slice(at + selector.length + 1, sheet.indexOf("}", at));
    };
    expect(rule(".calm")).toContain("width:32px;height:32px");
    expect(rule(".calm")).toContain("background:var(--m3-primary-container)");
    expect(rule(".calm")).toContain("color:var(--m3-on-primary-container)");
    expect(rule(".calm")).toContain("clip-path:url(#av-shape-2)");
    expect(rule(".calm .ic")).toBe("width:16px;height:16px");
    expect(rule(".calm.badge")).toContain("width:112px;height:112px");
    expect(rule(".calm.badge")).toContain("background:var(--m3-secondary-container)");
    expect(rule(".calm.badge")).toContain("color:var(--m3-on-secondary-container)");
    expect(rule(".calm.badge .ic")).toBe("width:48px;height:48px");
    // The clip path is the one of the sunny shape of the page, which the avatars use.
    expect(readFileSync(new URL("../index.html", import.meta.url), "utf8")).toContain('<clipPath id="av-shape-2"');
    // The mark rests as it is drawn here: the sheet has no animation for it, which would run on its own.
    expect(sheet).not.toMatch(/\.calm[^{]*\{[^}]*animation/);
  });

  it("keeps the title of a section with the mark beside it, and puts the buttons of the section under them where there is no room for both", () => {
    const sheet = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
    const rule = (selector: string): string => {
      const at = sheet.indexOf("\n" + selector + "{");
      expect(at, selector).toBeGreaterThanOrEqual(0);
      return sheet.slice(at + selector.length + 2, sheet.indexOf("}", at));
    };
    // The title and the mark are one row, centred on each other, 12 px apart, and they can shrink with their header.
    expect(rule(".titlemark")).toBe("display:flex;align-items:center;gap:12px;min-width:0");
    // The title keeps its words whole; the header wraps, so that the buttons go under it (at the end) and not the words of the title.
    expect(rule(".titlemark .sectiontitle")).toBe("white-space:nowrap");
    expect(rule(".grouphead:has(>.titlemark)")).toBe("flex-wrap:wrap");
    // No duration and no curve of its own: the header does not move.
    expect(rule(".titlemark")).not.toMatch(/transition|animation/);
  });
});

describe("the phase of the breath", () => {
  it("is taken from a stable hash of the name of the mark, so that marks side by side are not in step, and a mark is the same each time", () => {
    const a = driver(mark("attention-calm"));
    const b = driver(mark("notices-empty"));
    const again = driver(mark("attention-calm"));
    expect(a.offset).toBe(breathPhase(stableHash("attention-calm")));
    expect(b.offset).toBe(breathPhase(stableHash("notices-empty")));
    expect(again.offset).toBe(a.offset);
    expect(a.offset).not.toBe(b.offset);
    for (const offset of [a.offset, b.offset]) {
      expect(offset).toBeGreaterThanOrEqual(0);
      expect(offset).toBeLessThan(6);
    }
  });
});

describe("the mark that is awake", () => {
  it("breathes from the first frame of its page, within the bounds of a breath, and its icon stays upright", () => {
    const node = mark();
    const calm = driver(node);
    expect(resting(node)).toBe(true);
    calm.start();
    expect([calm.started, screen.waiting]).toEqual([true, true]);
    // Nothing has been drawn before a frame: the mark is as the page drew it.
    expect(resting(node)).toBe(true);
    let moved = false;
    const scales = new Set<number>();
    for (let t = 0; t < ENTRANCE_DEFAULT; t += FRAME) {
      screen.run(FRAME);
      const now = look(node);
      if (now.scale === undefined) continue;
      moved = true;
      scales.add(now.scale);
      // It swells from 1 to 1 + BREATH_SCALE at most and turns by BREATH_TURN at most, either way (to the rounding of 5 places).
      expect(now.scale).toBeGreaterThanOrEqual(1 - 1e-5);
      expect(now.scale).toBeLessThanOrEqual(1 + BREATH_SCALE + 1e-5);
      expect(Math.abs(now.turn as number)).toBeLessThanOrEqual(BREATH_TURN + 1e-5);
      // The icon is turned back by what the shape under it turns, to the rounding, so that it stands upright.
      expect(Math.abs((now.turn as number) + (now.icon as number))).toBeLessThanOrEqual(2e-5);
    }
    expect(moved).toBe(true);
    // It is not one position held but a breath: many values of the scale are seen.
    expect(scales.size).toBeGreaterThan(8);
    calm.stop();
  });

  it("is touched for the burst of its entrance at full energy and then eases to nothing across the quick release that ends it, one way, and is at rest for good", () => {
    const node = mark();
    const calm = driver(node);
    calm.start();
    const energies: number[] = [];
    let last = screen.time;
    for (let t = 0; t < ENTRANCE_DEFAULT + 3000; t += 100) {
      const painted = runTo(calm, 100);
      if (painted !== null) last = painted;
      energies.push(calm.clock.energy(screen.time));
    }
    expect(Math.max(...energies)).toBeGreaterThan(0.99);
    expect(Math.max(...energies)).toBeLessThanOrEqual(1);
    expect(Math.min(...energies)).toBeGreaterThanOrEqual(0);
    // Once the burst is over the energy only goes down: it does not swell again, and it is exactly nothing at the end.
    const burst = Math.ceil((ENTRANCE_DEFAULT - ENTRANCE_RELEASE) / 100) + 1;
    for (let i = burst + 1; i < energies.length; i++) expect(energies[i], `at ${i * 100} ms`).toBeLessThanOrEqual(energies[i - 1] + 1e-9);
    expect(energies[energies.length - 1]).toBe(0);
    // It stopped asking for frames as its entrance ended, with no tail after it (a little more for the frame that draws the rest).
    expect(last - 1000).toBeLessThanOrEqual(ENTRANCE_DEFAULT + 100);
    expect(last - 1000).toBeGreaterThan(ENTRANCE_DEFAULT - ENTRANCE_RELEASE);
    // And is as the page drew it: no scale, no turn, no frame waiting, nothing running.
    expect([resting(node), screen.waiting]).toEqual([true, false]);
    const asked = screen.requested;
    screen.run(5000);
    expect(screen.requested).toBe(asked);
    expect(resting(node)).toBe(true);
    calm.stop();
  });

  // The desktop's mark is touched as the pointer comes onto it and as it moves over it, and rests after the tail of the last touch, though the
  // pointer stays where it is: a pointer that rests is no touch, and the frames that a mark that is held asks for are a cost for nothing.
  it("wakes when the pointer comes onto it or moves over it, and rests after the tail though the pointer stays over it, with no frame asked for", () => {
    const node = mark();
    const calm = driver(node);
    calm.start();
    runTo(calm, ENTRANCE_DEFAULT + WEB_TAIL + 2000);
    expect([resting(node), screen.waiting]).toEqual([true, false]);
    node.dispatch("pointerenter");
    expect(screen.waiting).toBe(true);
    // It breathes in the tail, with the pointer over it, and then rests as it was drawn: no pointerleave is told.
    runTo(calm, 1000);
    expect([resting(node), screen.waiting]).toEqual([false, true]);
    runTo(calm, WEB_TAIL + 600);
    expect([resting(node), screen.waiting]).toEqual([true, false]);
    // Then nothing is asked for, whatever time passes with the pointer where it is.
    const painted = calm.loop.frames;
    runTo(calm, 120_000);
    expect(calm.loop.frames).toBe(painted);
    expect(screen.waiting).toBe(false);
    calm.stop();
  });

  it("is kept awake by a pointer that moves over it, for as long as it moves, and rests after the tail of the last move, whether the pointer leaves or not", () => {
    const node = mark();
    const calm = driver(node);
    calm.start();
    runTo(calm, ENTRANCE_DEFAULT + WEB_TAIL + 2000);
    node.dispatch("pointerenter");
    // A move every 100 ms, past the tail of one touch: it stays at full energy, and never rests.
    for (let moved = 0; moved < WEB_TAIL + 3000; moved += 100) {
      node.dispatch("pointermove");
      runTo(calm, 100);
    }
    expect(screen.waiting).toBe(true);
    expect(resting(node)).toBe(false);
    // The pointer leaves, which neither cuts the tail short nor makes it longer: it is the tail of the last move.
    node.dispatch("pointerleave");
    runTo(calm, WEB_TAIL - 1000);
    expect(screen.waiting).toBe(true);
    runTo(calm, 1600);
    expect([resting(node), screen.waiting]).toEqual([true, false]);
    // A move over it, with no enter (a touch screen), wakes it for a tail of its own.
    node.dispatch("pointermove");
    expect(screen.waiting).toBe(true);
    runTo(calm, WEB_TAIL + 600);
    expect([resting(node), screen.waiting]).toEqual([true, false]);
    // A press on it touches it too, and a press that goes on is no more than a touch.
    node.dispatch("pointerdown");
    expect(screen.waiting).toBe(true);
    runTo(calm, WEB_TAIL + 600);
    expect([resting(node), screen.waiting]).toEqual([true, false]);
    calm.stop();
  });

  it("wakes when a key or the wheel or the scroll touches the page that shows it, and not when the page is not seen", () => {
    const node = mark();
    const calm = driver(node);
    calm.start();
    runTo(calm, ENTRANCE_DEFAULT + WEB_TAIL + 2000);
    expect(screen.waiting).toBe(false);
    /** What touches the page as a whole: a key, which the document hears, and the wheel and the scroll, which the window does. */
    const touch = (type: "keydown" | "scroll" | "wheel"): void => {
      if (type === "keydown") page.fire(type);
      else page.defaultView.dispatch(type);
    };
    for (const type of ["keydown", "scroll", "wheel"] as const) {
      // The page is left: it stays in the document, hidden, and what touches the window does not wake what is not seen.
      node.shown = false;
      touch(type);
      expect(screen.waiting, `${type} while not seen`).toBe(false);
      node.shown = true;
      touch(type);
      expect(screen.waiting, type).toBe(true);
      runTo(calm, WEB_TAIL + 2000);
      expect([resting(node), screen.waiting], type).toEqual([true, false]);
    }
    // A key that is pressed on the mark itself is heard as well (the focus of a control beside it).
    node.dispatch("keydown");
    expect(screen.waiting).toBe(true);
    calm.stop();
  });

  it("wakes when what it stands for changes, and not when it is drawn again with the same words", () => {
    const node = mark("attention-calm", "Nothing needs attention");
    const calm = driver(node);
    calm.start();
    runTo(calm, ENTRANCE_DEFAULT + WEB_TAIL + 2000);
    calm.stir("Nothing needs attention");
    expect(screen.waiting).toBe(false);
    calm.stir("All is checked");
    expect(screen.waiting).toBe(true);
    runTo(calm, WEB_TAIL + 2000);
    expect([resting(node), screen.waiting]).toEqual([true, false]);
    calm.stir("All is checked");
    expect(screen.waiting).toBe(false);
    calm.stop();
  });

  it("stops at once when the page is hidden, does not move while it is, and goes on from where it was when the page is back", () => {
    const node = mark();
    const calm = driver(node);
    calm.start();
    runTo(calm, 300);
    const before = look(node);
    expect(before.scale).toBeDefined();
    screen.hidden = true;
    screen.change();
    // At once: not a frame is waiting, and not one is painted in the whole time that the page is away.
    expect(screen.waiting).toBe(false);
    const painted = calm.loop.frames;
    const asked = screen.requested;
    screen.run(30_000);
    expect([calm.loop.frames, screen.requested]).toEqual([painted, asked]);
    expect(look(node)).toEqual(before);
    screen.hidden = false;
    screen.change();
    expect(screen.waiting).toBe(true);
    // The time that it was away is not counted: it is awake for what was left of its entrance as it was.
    const back = screen.time;
    const last = runTo(calm, ENTRANCE_DEFAULT + 2000) as number;
    expect(last).toBeGreaterThan(back + 200);
    expect(last).toBeLessThan(back + ENTRANCE_DEFAULT - 300 + 150);
    expect([resting(node), screen.waiting]).toEqual([true, false]);
    // A window that has lost the focus is away as well.
    node.dispatch("pointerenter");
    runTo(calm, 300);
    screen.blurred = true;
    screen.change();
    expect(screen.waiting).toBe(false);
    calm.stop();
  });

  it("never moves for a person who asks for less motion: it is drawn still, once, and asks for no frame, whatever touches it", () => {
    screen.reduce = true;
    const node = mark();
    const calm = driver(node);
    calm.start();
    expect([resting(node), screen.waiting, screen.requested]).toEqual([true, false, 0]);
    node.dispatch("pointerenter");
    node.dispatch("pointermove");
    page.fire("keydown");
    page.defaultView.dispatch("wheel");
    calm.stir("All is checked");
    screen.run(10_000);
    expect([resting(node), screen.waiting, screen.requested, calm.loop.frames]).toEqual([true, false, 0, 0]);
    calm.stop();
  });

  it("is put away at once when the person asks for less motion while it breathes", () => {
    const node = mark();
    const calm = driver(node);
    calm.start();
    runTo(calm, 600);
    expect(resting(node)).toBe(false);
    screen.reduce = true;
    screen.change();
    expect([resting(node), screen.waiting]).toEqual([true, false]);
    const asked = screen.requested;
    screen.run(10_000);
    expect(screen.requested).toBe(asked);
    calm.stop();
  });

  it("takes every listener away and asks for no frame when it stops, and leaves the mark as the page drew it", () => {
    const node = mark();
    const calm = driver(node);
    expect([node.listenerCount(), page.listenerCount(), screen.watching]).toEqual([0, 0, 0]);
    calm.start();
    // Starting twice does not listen twice.
    calm.start();
    expect(node.listenerCount()).toBeGreaterThan(0);
    expect(page.listenerCount()).toBeGreaterThan(0);
    expect(screen.watching).toBe(1);
    runTo(calm, 400);
    expect(resting(node)).toBe(false);
    calm.stop();
    expect([node.listenerCount(), page.listenerCount(), screen.watching, screen.waiting, calm.started]).toEqual([0, 0, 0, false, false]);
    expect(resting(node)).toBe(true);
    // Whatever touches it now is not heard.
    node.dispatch("pointerenter");
    page.fire("keydown");
    expect(screen.waiting).toBe(false);
  });

  it("makes two marks that are not in step, which is the phase of each", () => {
    const a = mark("attention-calm");
    const b = mark("notices-empty");
    const first = driver(a);
    const second = driver(b);
    first.start();
    second.start();
    screen.run(300);
    expect(look(a).scale).not.toBe(look(b).scale);
    first.stop();
    second.stop();
  });
});

describe("the marks of a page", () => {
  it("starts each mark once, however many times the page is drawn, and follows the words that they stand for", () => {
    const root = new FakeEl(page);
    const a = mark("attention-calm", "Nothing needs attention");
    const b = mark("notices-empty", "No notices");
    root.found.set(".calm", [a, b]);
    const first = wireCalm(asParent(root), screen.host);
    expect(first.map((one) => one.started)).toEqual([true, true]);
    expect([markCount(), screen.watching]).toEqual([2, 2]);
    // Drawn again: the same marks, none made twice and no listener put on twice.
    const listeners = a.listenerCount();
    const again = wireCalm(asParent(root), screen.host);
    expect(again).toEqual(first);
    expect(again[0]).toBe(first[0]);
    expect([markCount(), screen.watching, a.listenerCount()]).toEqual([2, 2, listeners]);
    // The page has let both rest, and then says other words for the first.
    runTo(first[0], ENTRANCE_DEFAULT + WEB_TAIL + 2000);
    expect(screen.waiting).toBe(false);
    a.dataset.state = "All is checked";
    wireCalm(asParent(root), screen.host);
    expect(screen.waiting).toBe(true);
    runTo(first[0], WEB_TAIL + 2000);
    expect([resting(a), resting(b), screen.waiting]).toEqual([true, true, false]);
  });

  it("stops the mark that the page no longer has: its listeners go, and it asks for no frame", () => {
    const root = new FakeEl(page);
    const a = mark("attention-calm");
    const b = mark("notices-empty");
    root.found.set(".calm", [a, b]);
    const [first, second] = wireCalm(asParent(root), screen.host);
    runTo(first, 300);
    expect(resting(b)).toBe(false);
    // The page draws something else where the second was: the node is gone from the document.
    b.attached = false;
    root.found.set(".calm", [a]);
    wireCalm(asParent(root), screen.host);
    expect([markCount(), second.started, first.started]).toEqual([1, false, true]);
    expect([b.listenerCount(), resting(b)]).toEqual([0, true]);
    // Nothing touches what is gone.
    b.dispatch("pointerenter");
    screen.run(1000);
    expect(look(b).scale).toBeUndefined();
  });

  it("brings the mark that the page kept awake for its entrance again where the page is shown again, and not where it is only drawn again", () => {
    const root = new FakeEl(page);
    const a = mark();
    root.found.set(".calm", [a]);
    const [calm] = wireCalm(asParent(root), screen.host);
    runTo(calm, ENTRANCE_DEFAULT + WEB_TAIL + 2000);
    expect([screen.waiting, resting(a)]).toEqual([false, true]);
    // Drawn again with the page: it stays as it is, at rest, and asks for no frame.
    wireCalm(asParent(root), screen.host);
    wireCalm(asParent(root), screen.host, false);
    expect(screen.waiting).toBe(false);
    // The page is shown again: the burst of its entrance, at full energy, and the release that ends it, and then it rests for good.
    wireCalm(asParent(root), screen.host, true);
    expect(screen.waiting).toBe(true);
    const energies: number[] = [];
    let latest: number | null = null;
    const began = screen.time;
    for (let t = 0; t < ENTRANCE_DEFAULT + 3000; t += 100) {
      const painted = runTo(calm, 100);
      if (painted !== null) latest = painted;
      energies.push(calm.clock.energy(screen.time));
    }
    expect(Math.max(...energies)).toBeGreaterThan(0.99);
    expect(Math.max(...energies)).toBeLessThanOrEqual(1);
    // It stops as its entrance ends, as it did the first time, and is as the page drew it, with nothing waiting.
    expect((latest as number) - began).toBeGreaterThan(ENTRANCE_DEFAULT - ENTRANCE_RELEASE);
    expect((latest as number) - began).toBeLessThanOrEqual(ENTRANCE_DEFAULT + 100);
    expect([resting(a), screen.waiting]).toEqual([true, false]);
    const asked = screen.requested;
    screen.run(5000);
    expect(screen.requested).toBe(asked);
    // A page that is not seen is not shown, and a mark that was stopped has no clock to wake: neither is brought awake.
    a.shown = false;
    wireCalm(asParent(root), screen.host, true);
    expect(screen.waiting).toBe(false);
    a.shown = true;
    calm.stop();
    calm.enter();
    expect(screen.waiting).toBe(false);
  });

  it("does not wake a page that is left and stays in the document, hidden, until it is shown again", () => {
    const root = new FakeEl(page);
    const a = mark();
    root.found.set(".calm", [a]);
    const [calm] = wireCalm(asParent(root), screen.host);
    runTo(calm, ENTRANCE_DEFAULT + WEB_TAIL + 2000);
    a.shown = false;
    page.fire("keydown");
    page.defaultView.dispatch("wheel");
    page.defaultView.dispatch("scroll");
    expect(screen.waiting).toBe(false);
    a.shown = true;
    page.fire("keydown");
    expect(screen.waiting).toBe(true);
  });
});
