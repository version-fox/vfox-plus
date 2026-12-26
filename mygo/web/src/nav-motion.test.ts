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

// The badge of a destination that pops in and out, and the icon of the destination that opens that bounces (nav-motion.ts), read as the
// browser plays them: the keyframes of each, frame after frame. The navigation has no browser here; its elements are the little that the
// motion reads and writes (motion-fake.ts), and what lit-html does as the template is drawn again is done by hand (`render` below).

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Counters } from "./count-fake";
import { countedText } from "./count-text";
import { settleTime } from "./motion";
import { FakeDocument, type FakeNode, node, numbersOf, walk } from "./motion-fake";
import { badgeIn, badgeOut, bounceAt, NAV_BOUNCE_FROM, settleNav } from "./nav-motion";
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
const QUICK = SPRINGS.fastSpatial;
/** How long the quick spring of space takes to come to rest, in milliseconds. */
const DURATION = settleTime(QUICK) * 1000;

const TABS = ["overview", "projects", "toolchain", "settings"];

/**
 * A navigation as the frame draws it: a button for each destination, with its pill, the two glyphs of its icon (the line and the fill),
 * and its label. `render` does what lit-html does as the template is drawn again: the destination that is open says so, and the badge
 * of the overview is made where the count says so, kept while it stays and taken out where it goes.
 */
function navigation(page: FakeDocument, shown = true) {
  const nav = node(page, "nav", "", shown ? { left: 0, top: 0, width: 80, height: 300 } : undefined, page.body);
  const parts = new Map<string, { dest: FakeNode; pill: FakeNode; icons: FakeNode[] }>();
  TABS.forEach((tab, index) => {
    const box = { left: 12, top: index * 64, width: 56, height: 32 };
    const dest = node(page, "button", "dest", { ...box, height: 64 }, nav);
    dest.dataset.tab = tab;
    const pill = node(page, "span", "pill", box, dest);
    const icons = [node(page, "span", "ic line", { ...box, width: 24, height: 24 }, pill), node(page, "span", "ic fill", { ...box, width: 24, height: 24 }, pill)];
    node(page, "span", "lbl", { ...box, top: box.top + 36, height: 14 }, dest);
    parts.set(tab, { dest, pill, icons });
  });
  let badge: FakeNode | null = null;
  return {
    nav,
    parts,
    /** The badge that the template has drawn last. */
    get badge() {
      return badge;
    },
    /** Draws the navigation again, with the destination `open` and `count` notices; `keep` says that what lit-html leaves of a badge that went is not taken away as the new one comes. */
    render(open: string, count = 0, keep = false): void {
      for (const [tab, { dest }] of parts) dest.setAttribute("aria-current", tab === open ? "page" : "false");
      const { pill } = parts.get("overview")!;
      if (count > 0 && !badge) {
        // The template puts the new badge where the part is, and takes away what stands in its place, which is what the badge that went was put back as.
        if (!keep) for (const stray of pill.children.filter((child) => child.classes.has("badge"))) stray.remove();
        badge = node(page, "span", "badge", { left: 40, top: 0, width: 16, height: 16 }, pill);
        badge.setAttribute("aria-hidden", "true");
      }
      if (count === 0 && badge) {
        badge.remove();
        badge = null;
      }
      if (badge) badge.text = String(count);
    },
  };
}

/** The elements of the navigation that something plays on, by the animations that they were given. */
const playing = (nav: FakeNode): FakeNode[] => nav.querySelectorAll("*").filter((element) => element.animations.length > 0);

// ---------------------------------------------------------------------------------------------------------------------
// The badge

describe("the badge of a destination that comes", () => {
  it("pops in from nothing to its size on the quick spring of space, which goes a little past it and settles, with no fade", () => {
    const page = new FakeDocument();
    const { nav, render } = navigation(page);
    render("overview");
    settleNav(asElement(nav));
    render("overview", 2);
    settleNav(asElement(nav));
    const badge = nav.querySelector(".badge")!;
    expect(badge.animations).toHaveLength(1);
    const [pop] = badge.animations;
    expect(pop.options.duration).toBeCloseTo(DURATION, 6);
    expect(pop.options.fill).toBeUndefined();
    const size = walk(pop, "transform");
    expect(size[0]).toBe(0);
    expect(last(size)).toBe(1);
    // About 9.5 % past its size, as the spring goes: more than a little, and not more than the spring does.
    expect(Math.max(...size)).toBeGreaterThan(1.08);
    expect(Math.max(...size)).toBeLessThan(1.11);
    // It grows to its size in the first frames, and does not shrink before it has been there.
    const peak = size.indexOf(Math.max(...size));
    for (let i = 1; i <= peak; i++) expect(size[i]).toBeGreaterThanOrEqual(size[i - 1] - 1e-9);
    // Only its size moves: no fade, and nothing besides transform.
    for (const keyframe of pop.keyframes) expect(Object.keys(keyframe).filter((key) => key !== "offset")).toEqual(["transform"]);
    // It is never smaller than nothing.
    for (const value of size) expect(value).toBeGreaterThanOrEqual(0);
  });

  it("pops in once: where the badge stays, the navigation drawn again plays nothing, and nothing is left to run", () => {
    const page = new FakeDocument();
    const { nav, render } = navigation(page);
    render("overview");
    settleNav(asElement(nav));
    render("overview", 2);
    settleNav(asElement(nav));
    const badge = nav.querySelector(".badge")!;
    for (let again = 0; again < 3; again++) {
      render("overview", 2);
      settleNav(asElement(nav));
    }
    expect(badge.animations).toHaveLength(1);
    badge.animations[0].finish();
    expect(badge.playing).toHaveLength(0);
    render("overview", 2);
    settleNav(asElement(nav));
    expect(badge.animations).toHaveLength(1);
  });

  it("does not pop where the number changes and the badge stays, which rolls its digits as the template has it (counted)", () => {
    const page = new FakeDocument();
    const { nav, render } = navigation(page);
    render("overview");
    settleNav(asElement(nav));
    render("overview", 2);
    settleNav(asElement(nav));
    const badge = nav.querySelector(".badge")!;
    badge.animations[0].finish();
    for (const count of [3, 9, 12, 1]) {
      render("overview", count);
      settleNav(asElement(nav));
      expect(nav.querySelector(".badge"), "the badge stays").toBe(badge);
      expect(badge.animations, "no pop for " + count).toHaveLength(1);
    }
  });

  it("has the badge that is there as the navigation is first drawn in its place, with no pop", () => {
    const page = new FakeDocument();
    const { nav, render } = navigation(page);
    render("overview", 4);
    settleNav(asElement(nav));
    expect(playing(nav)).toEqual([]);
    // It pops out as it goes, as any other.
    render("overview", 0);
    settleNav(asElement(nav));
    expect(nav.querySelector(".badge")!.animations).toHaveLength(1);
  });

  it("is in its place at once, and gone at once, for a person who asks for less motion", () => {
    motion.reduced = true;
    const page = new FakeDocument();
    const { nav, render } = navigation(page);
    render("overview");
    settleNav(asElement(nav));
    render("overview", 2);
    settleNav(asElement(nav));
    expect(nav.querySelector(".badge")).not.toBeNull();
    render("overview", 0);
    settleNav(asElement(nav));
    expect(nav.querySelector(".badge")).toBeNull();
    expect(playing(nav)).toEqual([]);
  });

  it("is in its place at once, and gone at once, in a navigation that is not shown", () => {
    const page = new FakeDocument();
    const { nav, render } = navigation(page, false);
    render("overview");
    settleNav(asElement(nav));
    render("overview", 2);
    settleNav(asElement(nav));
    render("overview", 0);
    settleNav(asElement(nav));
    expect(nav.querySelector(".badge")).toBeNull();
    expect(playing(nav)).toEqual([]);
  });
});

describe("the badge of a destination that goes", () => {
  /** A navigation with the badge of two notices that has popped in and is at rest, and then has none. */
  function gone(keep = false) {
    const page = new FakeDocument();
    const view = navigation(page);
    view.render("overview");
    settleNav(asElement(view.nav));
    view.render("overview", 2);
    settleNav(asElement(view.nav));
    const badge = view.badge!;
    badge.animations[0].finish();
    view.render("overview", 0, keep);
    return { ...view, page, badge };
  }

  it("is put back where it was as the template takes it out, and shrinks from its size to nothing, and not past it where the spring would", () => {
    const { nav, badge, parts } = gone();
    // The template took it away.
    expect(badge.parentElement).toBeNull();
    settleNav(asElement(nav));
    expect(badge.parentElement).toBe(parts.get("overview")!.pill);
    expect(badge.animations).toHaveLength(2);
    const [, shrink] = badge.animations;
    expect(shrink.options.duration).toBeCloseTo(DURATION, 6);
    // It stays at nothing until it is taken away, and does not come back to its size as the spring settles.
    expect(shrink.options.fill).toBe("forwards");
    const size = walk(shrink, "transform");
    expect(size[0]).toBe(1);
    expect(last(size)).toBe(0);
    expect(Math.min(...size)).toBe(0);
    for (const value of size) expect(value).toBeGreaterThanOrEqual(0);
    // The spring that it is on does go past its end: the curve that is cut at nothing is not the curve of a size that passes through it.
    expect(Math.max(...walk(badge.animations[0], "transform"))).toBeGreaterThan(1.08);
    // It goes down by the frame until it is gone, which is before the spring is at rest; what comes back as the spring turns is no more than 1 % of its size (the second swing of the spring is 0.9 % of its way).
    const out = size.findIndex((value) => value === 0);
    expect(out).toBeGreaterThan(0);
    expect(out).toBeLessThan(size.length - 1);
    for (let i = 1; i <= out; i++) expect(size[i]).toBeLessThanOrEqual(size[i - 1] + 1e-9);
    expect(Math.max(...size.slice(out))).toBeLessThan(0.01);
    // It takes no fade.
    for (const keyframe of shrink.keyframes) expect(Object.keys(keyframe).filter((key) => key !== "offset")).toEqual(["transform"]);
  });

  it("shows the number that it had while it goes, and is taken away when it is over, and not before", () => {
    const { nav, badge, parts } = gone();
    settleNav(asElement(nav));
    expect(badge.textContent).toBe("2");
    const [, shrink] = badge.animations;
    expect(parts.get("overview")!.pill.children).toContain(badge);
    shrink.finish();
    expect(parts.get("overview")!.pill.children).not.toContain(badge);
    expect(badge.playing).toHaveLength(0);
    // The navigation drawn again, with none, has nothing to put back.
    settleNav(asElement(nav));
    expect(parts.get("overview")!.pill.children.filter((child) => child.classes.has("badge"))).toEqual([]);
  });

  it("is taken away too where its animation is cancelled, as the browser does for what is no longer drawn", () => {
    const { nav, badge, parts } = gone();
    settleNav(asElement(nav));
    badge.animations[1].cancel();
    expect(parts.get("overview")!.pill.children).not.toContain(badge);
  });

  it("goes once: the navigation drawn again while it shrinks leaves it to shrink, and does not put another back", () => {
    const { nav, badge } = gone();
    settleNav(asElement(nav));
    settleNav(asElement(nav));
    settleNav(asElement(nav));
    expect(badge.animations).toHaveLength(2);
    expect(nav.querySelectorAll(".badge")).toEqual([badge]);
  });

  for (const keep of [false, true]) {
    it(`is taken away at once where a badge comes while it goes, ${keep ? "which the template left" : "which the template took away"}, and the new one pops in`, () => {
      const { nav, render, badge } = gone(keep);
      settleNav(asElement(nav));
      expect(badge.playing).toHaveLength(1);
      render("overview", 3, keep);
      settleNav(asElement(nav));
      // The one that went has no animation to play and is not in the navigation.
      expect(badge.playing).toHaveLength(0);
      expect(nav.querySelectorAll(".badge")).toHaveLength(1);
      const fresh = nav.querySelector(".badge")!;
      expect(fresh).not.toBe(badge);
      expect(fresh.animations).toHaveLength(1);
      expect(numbersOf(fresh.animations[0].keyframes[0], "transform")).toEqual([0]);
    });
  }

  it("puts nothing back for a person who asks for less motion, or for a navigation that is not shown", () => {
    const { nav, badge, parts } = gone();
    motion.reduced = true;
    settleNav(asElement(nav));
    expect(badge.parentElement).toBeNull();
    expect(parts.get("overview")!.pill.children.filter((child) => child.classes.has("badge"))).toEqual([]);
    motion.reduced = false;
    const hidden = gone();
    hidden.nav.box = { left: 0, top: 0, width: 0, height: 0 };
    settleNav(asElement(hidden.nav));
    expect(hidden.badge.parentElement).toBeNull();
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The icon

describe("the icon of the destination that opens", () => {
  const BOUNCED = ["ic line", "ic fill"];

  it("grows from 70 % to its size on the quick spring of space, a little past it (about 3 %), both its glyphs together", () => {
    const page = new FakeDocument();
    const { nav, render, parts } = navigation(page);
    render("overview");
    settleNav(asElement(nav));
    render("settings");
    settleNav(asElement(nav));
    const { icons } = parts.get("settings")!;
    expect(icons.map((icon) => icon.className)).toEqual(BOUNCED);
    for (const icon of icons) {
      expect(icon.animations).toHaveLength(1);
      const [bounce] = icon.animations;
      expect(bounce.options.duration).toBeCloseTo(DURATION, 6);
      const size = walk(bounce, "scale");
      expect(NAV_BOUNCE_FROM).toBe(0.7);
      expect(size[0]).toBe(NAV_BOUNCE_FROM);
      expect(last(size)).toBe(1);
      // 3 % past its size where it grows by 30 %: the spring goes 9.5 % past what it travels.
      expect(Math.max(...size)).toBeGreaterThan(1.02);
      expect(Math.max(...size)).toBeLessThan(1.035);
      expect(Math.min(...size)).toBe(NAV_BOUNCE_FROM);
      // The frames are those of the spring that the badge is on.
      expect(size.every((value, i) => Math.abs(value - bounceAt((i * (1000 / 60)) / 1000)) < 0.002 || i === size.length - 1)).toBe(true);
    }
    // Both glyphs set off together.
    expect(icons[0].animations[0].keyframes).toEqual(icons[1].animations[0].keyframes);
  });

  it("plays on the scale of the icon alone, which the lift under the pointer (transform) and the lean toward it (translate) do not mind", () => {
    const page = new FakeDocument();
    const { nav, render, parts } = navigation(page);
    render("overview");
    settleNav(asElement(nav));
    render("projects");
    settleNav(asElement(nav));
    for (const keyframe of parts.get("projects")!.icons[1].animations[0].keyframes) {
      expect(Object.keys(keyframe).filter((key) => key !== "offset")).toEqual(["scale"]);
    }
    const rules = cssRules();
    const of = (selector: string, media = "") => declarations(rules, selector, media);
    // The lift is a `transform` that the style sheet transitions; the lean is the `translate` of the script. Neither is the scale.
    expect(of(".dest .pill .ic").transition).not.toContain("scale");
    expect(of(".dest:hover .pill .ic", "@media (hover:hover)").transform).toBe("translateY(-2px)");
    expect(of(".dest .pill .ic")["transform-origin"]).toBe("50% 50%");
    // And the badge is not the icon: it has its own.
    expect(parts.get("projects")!.pill.querySelectorAll(".badge")).toEqual([]);
  });

  it("bounces only the icon of the destination that became the open one, and only for the change: not on the first drawing, not while it stays open, not when it closes", () => {
    const page = new FakeDocument();
    const { nav, render, parts } = navigation(page);
    render("overview", 2);
    settleNav(asElement(nav));
    expect(playing(nav), "the first drawing").toEqual([]);
    render("overview", 2);
    settleNav(asElement(nav));
    expect(playing(nav), "the same destination, drawn again").toEqual([]);
    render("toolchain", 2);
    settleNav(asElement(nav));
    // The icon of the toolchain, and no other: not that of the overview, which closed, and not the badge, which stays.
    expect(playing(nav)).toEqual(parts.get("toolchain")!.icons);
    render("toolchain", 2);
    settleNav(asElement(nav));
    expect(parts.get("toolchain")!.icons.map((icon) => icon.animations.length)).toEqual([1, 1]);
    // Back to the first: it bounces again, once for the change.
    render("overview", 2);
    settleNav(asElement(nav));
    expect(parts.get("overview")!.icons.map((icon) => icon.animations.length)).toEqual([1, 1]);
    expect(nav.querySelector(".badge")!.animations).toHaveLength(0);
  });

  it("bounces in the rail and in the bar, each as its own destination changes", () => {
    const page = new FakeDocument();
    const rail = navigation(page);
    const bar = navigation(page);
    for (const view of [rail, bar]) {
      view.render("overview");
      settleNav(asElement(view.nav));
    }
    for (const view of [rail, bar]) view.render("settings");
    settleNav(asElement(rail.nav));
    expect(playing(bar.nav)).toEqual([]);
    expect(playing(rail.nav)).toEqual(rail.parts.get("settings")!.icons);
    settleNav(asElement(bar.nav));
    expect(playing(bar.nav)).toEqual(bar.parts.get("settings")!.icons);
  });

  it("is still for a person who asks for less motion, and for a navigation that is not shown, which keeps count of the destination all the same", () => {
    const page = new FakeDocument();
    const rail = navigation(page);
    rail.render("overview");
    settleNav(asElement(rail.nav));
    motion.reduced = true;
    rail.render("projects");
    settleNav(asElement(rail.nav));
    expect(playing(rail.nav)).toEqual([]);
    motion.reduced = false;
    // The destination that opened while it did not move is not bounced when it is seen: it did not become the open one now.
    rail.render("projects");
    settleNav(asElement(rail.nav));
    expect(playing(rail.nav)).toEqual([]);
    const hidden = navigation(page, false);
    hidden.render("overview");
    settleNav(asElement(hidden.nav));
    hidden.render("settings");
    settleNav(asElement(hidden.nav));
    expect(playing(hidden.nav)).toEqual([]);
    hidden.nav.box = { left: 0, top: 0, width: 80, height: 300 };
    hidden.render("settings");
    settleNav(asElement(hidden.nav));
    expect(playing(hidden.nav)).toEqual([]);
  });

  it("plays nothing where there is no navigation, or none that has destinations", () => {
    settleNav(null);
    const page = new FakeDocument();
    const empty = node(page, "nav", "", { left: 0, top: 0, width: 80, height: 300 }, page.body);
    settleNav(asElement(empty));
    expect(playing(empty)).toEqual([]);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The springs, and the style sheet

describe("the sizes that the springs give", () => {
  it("are those of the quick spring of space: in from nothing, out to nothing and not past it, and the icon from 70 % of its size", () => {
    expect(badgeIn(0)).toBe(0);
    expect(badgeIn(DURATION / 1000)).toBeCloseTo(1, 3);
    expect(badgeOut(0)).toBe(1);
    expect(badgeOut(DURATION / 1000)).toBeCloseTo(0, 3);
    expect(bounceAt(0)).toBe(NAV_BOUNCE_FROM);
    expect(bounceAt(DURATION / 1000)).toBeCloseTo(1, 3);
    let past = 0;
    for (let seconds = 0; seconds < 0.6; seconds += 1 / 240) {
      expect(badgeIn(seconds)).toBeGreaterThanOrEqual(0);
      expect(badgeOut(seconds)).toBeGreaterThanOrEqual(0);
      expect(badgeOut(seconds)).toBeLessThanOrEqual(1);
      past = Math.max(past, badgeIn(seconds));
    }
    // 1 - exp(-pi * 0.6 / sqrt(1 - 0.6 ^ 2)) = 9.5 % past its end.
    expect(past).toBeCloseTo(1 + Math.exp((-Math.PI * QUICK.damping) / Math.sqrt(1 - QUICK.damping ** 2)), 2);
  });
});

describe("the style sheet of the badge", () => {
  const of = (selector: string) => declarations(cssRules(), selector);

  it("has no animation of its own: it pops by the script, from its centre, and not as the check mark of a selected SDK does", () => {
    const badge = of(".dest .pill .badge");
    expect(badge.animation).toBeUndefined();
    expect(badge["transform-origin"]).toBe("50% 50%");
    expect(badge.transition).toBeUndefined();
    // The check mark of a selected SDK springs in by the style sheet, as it did.
    expect(of(".selectmark .ic").animation).toContain("selectIn");
  });

  // The badge holds its number in the counter of motion.ts, whose own text of the number (a pixel wide and clipped) the census of the web interface read as a
  // word, and as a text that is cut where it is in a button, on every page that the badge is on: it is transparent, and the digits that are seen are not.
  it("has the text that its counter holds the number in transparent, which is the span of the counter that has no aria-hidden", () => {
    expect(of(".dest .pill .badge>span:not([aria-hidden])")).toMatchObject({ opacity: "0" });
    const [host] = new Counters().draw(countedText("3", 3));
    expect(host.children[0].attributes.has("aria-hidden")).toBe(false);
    expect(host.children[1].attributes.get("aria-hidden")).toBe("true");
  });
});
