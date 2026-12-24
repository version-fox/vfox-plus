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

// What the overview does as it is drawn (overview-motion.ts), held to its contract: the parts of the page come in one after the other
// (at most STAGGER_MAX, STAGGER_STEP apart, STAGGER_RISE px up, the picture and the lists without a fade), only those that are made with
// the page, and not again as it is drawn again; the view of what is in use gives way to the other on the springs; the tabs and the
// segments morph their corners, a button that is pressed pinches its own, and a row that is marked folds away and the rows after it
// follow. Each motion is a Web Animation that is read frame by frame, on a fake clock: it starts where it should, goes one way, goes
// past its end by no more than its spring does, ends exactly on its target, and nothing is left running after it.

import { readFileSync } from "node:fs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ENTRANCE_BURST } from "./awake";
import { drawn as printed } from "./fake-page";
import { settleTime, STAGGER_MAX, STAGGER_RISE, STAGGER_STEP } from "./motion";
import { FakeAnimation, FakeDoc, FakeEl, walk } from "./overview-fake";
import {
  afterNotices,
  afterOverview,
  ARRIVAL_WINDOW,
  Arrivals,
  arrive,
  beginVisit,
  framed,
  inUseViews,
  PARTS,
  partsOf,
  playViews,
  rise,
  ViewMemory,
  VIEW_RISE,
} from "./overview-motion";
import { forgetRows } from "./row-memory";
import { SPRINGS } from "./spring";

// A change of the page that draws again asks the page to be drawn soon: what the test sees is that it was asked.
vi.mock("./render", async (original) => ({ ...(await original<typeof import("./render")>()), update: vi.fn() }));
import { update } from "./render";

const page = new FakeDoc();
const asElement = (node: FakeEl): HTMLElement => node as unknown as HTMLElement;
const last = <T>(items: T[]): T => items[items.length - 1];

let frames: ReturnType<typeof vi.fn>;
/** The opacity that the page says an element is drawn with, which an animation that plays on it gives. */
let opacities: Map<unknown, number>;

/** Whether the person asks for less motion. */
function asks(less: boolean): void {
  vi.stubGlobal("matchMedia", () => ({ matches: less }));
}

beforeEach(() => {
  // None of this runs on a timer or on a frame of the page: what moves is a Web Animation, which the browser plays.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  vi.stubGlobal("window", { innerHeight: 800 });
  opacities = new Map();
  vi.stubGlobal("getComputedStyle", (element: unknown) => ({ opacity: String(opacities.get(element) ?? 1) }));
  asks(false);
  vi.mocked(update).mockClear();
  forgetRows();
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** An element of the page that is laid out where the screen is: 300 px wide, 40 px high, from `top`. */
function element(id = "", classes: string[] = [], top = 0): FakeEl {
  const node = new FakeEl(page);
  node.id = id;
  for (const name of classes) node.classes.add(name);
  node.box = { left: 0, top, width: 300, height: 40 };
  return node;
}

/** The overview as it draws in the order of the page, with what each part is, and the frame that holds it. */
function overview(notices = 2) {
  const root = element("page-overview");
  const frame = new FakeEl(page);
  frame.className = "pages";
  frame.append(root);
  const named = {
    head: element("", ["pagehead"]),
    activityHead: element("", ["grouphead"]),
    activity: element("activity"),
    steps: element("conveyorSteps"),
    attentionHead: element("", ["grouphead"]),
    rows: Array.from({ length: notices }, () => element("", ["nrow"])),
    showAll: element("findingsAll"),
    inUseHead: element("", ["grouphead"]),
    views: element("", ["views"]),
  };
  const all = [named.head, named.activityHead, named.activity, named.steps, named.attentionHead, ...named.rows, named.showAll, named.inUseHead, named.views];
  root.found.set(PARTS, all);
  return { root, frame, all, ...named };
}

const ms = (seconds: number): number => seconds * 1000;
const delayOf = (node: FakeEl): number => node.animations[0].options.delay as number;
const animated = (node: FakeEl): boolean => node.animations.length > 0;
const hasOpacity = (animation: FakeAnimation): boolean => animation.keyframes.some((keyframe) => "opacity" in keyframe);

describe("the part that rises", () => {
  it("sets off STAGGER_RISE px below its place on the default spatial spring, with no fade, held where it starts while it waits for its turn", () => {
    const spatial = SPRINGS.defaultSpatial;
    for (let index = 0; index < STAGGER_MAX; index++) {
      const node = element();
      const animation = rise(asElement(node), index) as unknown as FakeAnimation;
      expect(animation, `part ${index}`).toBe(node.animations[0]);
      expect(animation.options, `part ${index}`).toEqual({ duration: ms(settleTime(spatial)), delay: index * STAGGER_STEP, fill: "backwards" });
      // Not a fade: a picture or a list as large as the page would be a layer as large.
      expect(hasOpacity(animation), `part ${index}`).toBe(false);
      expect(animation.keyframes[0]).toMatchObject({ transform: `translateY(${STAGGER_RISE}px)`, offset: 0 });
      expect(last(animation.keyframes)).toMatchObject({ transform: "translateY(0px)", offset: 1 });
    }
  });

  it("goes one way, goes past its place by what its spring goes and back, and is exactly there at its end", () => {
    const node = element();
    const animation = rise(asElement(node), 0) as unknown as FakeAnimation;
    const way = walk(animation, "transform");
    expect(way[0]).toBe(STAGGER_RISE);
    let crossed = false;
    way.forEach((value, f) => {
      if (value <= 0) crossed = true;
      // Down until it first gets to its place: it never goes back before that.
      if (!crossed && f > 0) expect(value, `frame ${f}`).toBeLessThan(way[f - 1]);
    });
    // The default spatial spring goes a little past its end (about 1.5 %), which is far less than a tenth of its way.
    expect(Math.min(...way)).toBeLessThan(0);
    expect(Math.min(...way)).toBeGreaterThan(-STAGGER_RISE * 0.1);
    expect(last(way)).toBe(0);
    // It lasts as long as its spring does, which is about the half of a second.
    expect(animation.options.duration).toBeGreaterThan(300);
    expect(animation.options.duration).toBeLessThan(900);
  });

  it("takes no part as the ninth, nor for a person who asks for less motion, nor where there is no animation to play", () => {
    for (const index of [STAGGER_MAX, STAGGER_MAX + 3, -1, 1.5]) expect(rise(asElement(element()), index), `part ${index}`).toBeUndefined();
    asks(true);
    const still = element();
    expect(rise(asElement(still), 0)).toBeUndefined();
    expect(still.animations).toEqual([]);
    asks(false);
    const plain = element() as unknown as { animate?: unknown };
    plain.animate = undefined;
    expect(rise(plain as unknown as HTMLElement, 0)).toBeUndefined();
  });
});

describe("the parts of the page", () => {
  it("are its header, the header of each section, the picture with the stages under it, each notice that needs attention, the button that lists them all, and what is in use, in the order of the page", () => {
    const tree = overview();
    const parts = partsOf(asElement(tree.root));
    // The stages in words come in with the picture that they are under, as one part.
    expect(parts.map((part) => part.elements)).toEqual(
      [[tree.head], [tree.activityHead], [tree.activity, tree.steps], [tree.attentionHead], [tree.rows[0]], [tree.rows[1]], [tree.showAll], [tree.inUseHead], [tree.views]].map((elements) => elements),
    );
    // The picture rises and does not fade, and so does what is in use: both are as large as a list or a picture.
    expect(parts.map((part) => part.rises)).toEqual([false, false, true, false, false, false, false, false, true]);
  });

  it("are numbered by what is drawn: a row that folds in or out by itself, an element with no place, and one below the screen are none", () => {
    const tree = overview(4);
    tree.rows[0].classes.add("arriving");
    tree.rows[1].classes.add("leaving");
    tree.rows[2].shown = false;
    tree.rows[2].box = { left: 0, top: 0, width: 0, height: 0 };
    tree.rows[3].box = { left: 0, top: 800, width: 300, height: 40 };
    tree.showAll.box = { left: 0, top: 799, width: 300, height: 40 };
    const parts = partsOf(asElement(tree.root));
    // The fourth row begins at the end of the screen (800 px), which is below it; the button begins in it and is one.
    expect(parts.flatMap((part) => part.elements)).toEqual([tree.head, tree.activityHead, tree.activity, tree.steps, tree.attentionHead, tree.showAll, tree.inUseHead, tree.views]);
  });

  it("are the pending mark of an in-use view that is not drawn yet, which has no part", () => {
    const tree = overview(0);
    tree.views.shown = false;
    tree.views.box = { left: 0, top: 0, width: 0, height: 0 };
    const wait = element("", ["mapwait"]);
    tree.root.found.set(PARTS, [tree.head, tree.inUseHead, wait]);
    const parts = partsOf(asElement(tree.root));
    // The wait for the map is a part of the page that rises: its place is held until the map comes.
    expect(parts.map((part) => [part.elements[0], part.rises])).toEqual([[tree.head, false], [tree.inUseHead, false], [wait, true]]);
  });
});

describe("the entrance of the page", () => {
  /** A page that is shown, by its parts, with a clock that the test sets. */
  function shown(tree = overview(), now = { at: 0 }) {
    const arrivals = new Arrivals(() => now.at);
    return { tree, now, arrivals };
  }

  it("brings in the parts one after the other, 30 ms apart, the first of them rising and fading and the picture and the list rising only", () => {
    const { tree, arrivals } = shown();
    arrivals.begin();
    const played = arrivals.play(partsOf(asElement(tree.root)));
    const order = [tree.head, tree.activityHead, tree.activity, tree.attentionHead, tree.rows[0], tree.rows[1], tree.showAll, tree.inUseHead];
    order.forEach((node, index) => expect(delayOf(node), `part ${index}`).toBe(index * STAGGER_STEP));
    // The stages under the picture come with it, on its turn.
    expect(delayOf(tree.steps)).toBe(delayOf(tree.activity));
    // At most eight parts: what comes after is in its place from the start.
    expect(animated(tree.views)).toBe(false);
    expect(arrivals.numbered).toBe(9);
    expect(played).toHaveLength(order.length + 1);
    // What fades is a part with text; the picture and its stages do not, which would be a layer as large as they are.
    for (const node of [tree.head, tree.activityHead, tree.attentionHead, tree.rows[0], tree.showAll, tree.inUseHead]) {
      const [animation] = node.animations;
      expect(hasOpacity(animation)).toBe(true);
      expect(animation.options.fill).toBe("backwards");
      expect(animation.keyframes[0]).toMatchObject({ transform: `translateY(${STAGGER_RISE}px)`, opacity: 0 });
      expect(last(animation.keyframes)).toMatchObject({ transform: "translateY(0px)", opacity: 1 });
    }
    for (const node of [tree.activity, tree.steps]) expect(hasOpacity(node.animations[0]), node.id).toBe(false);
  });

  it("fades one way and ends at 1, and rises one way and ends in its place, and nothing plays once they are over", () => {
    const { tree, arrivals } = shown();
    arrivals.begin();
    const played = arrivals.play(partsOf(asElement(tree.root))) as unknown as FakeAnimation[];
    const [first] = tree.head.animations;
    const fade = walk(first, "opacity");
    expect(fade[0]).toBe(0);
    fade.forEach((value, f) => {
      if (f > 0) expect(value, `frame ${f}`).toBeGreaterThanOrEqual(fade[f - 1]);
    });
    expect(Math.max(...fade)).toBeLessThanOrEqual(1);
    expect(last(fade)).toBe(1);
    for (const animation of played) {
      const way = walk(animation, "transform");
      expect(way[0]).toBe(STAGGER_RISE);
      expect(Math.min(...way)).toBeGreaterThan(-STAGGER_RISE * 0.1);
      expect(last(way)).toBe(0);
    }
    // Over, they are gone: the page is as it is drawn, and nothing runs.
    for (const animation of played) animation.finish();
    for (const node of tree.all) expect(node.playing, node.id).toEqual([]);
  });

  it("brings in what the page is made with and what its data brings within 1.4 s of its first part, so that slow data staggers, and not what is made later", () => {
    // The window is the burst of the entrance of a region that is awake, as the arrival of the desktop is kit.EntranceBurst.
    expect(ARRIVAL_WINDOW).toBe(1400);
    expect(ARRIVAL_WINDOW).toBe(ENTRANCE_BURST);
    const { tree, now, arrivals } = shown(overview(0));
    arrivals.begin();
    now.at = 1000;
    arrivals.play(partsOf(asElement(tree.root)));
    // The header, the two sections with a header, the picture with its stages, the button, and what is in use: 7 parts.
    expect(arrivals.numbered).toBe(7);
    const before = tree.all.filter(animated).length;
    // A part that the page makes 1.3 s after its first (the answer of a slow network) still takes its turn, after the parts before it.
    now.at = 1000 + 1300;
    const slow = element("", ["grouphead"]);
    tree.root.found.set(PARTS, [...tree.all, slow]);
    arrivals.play(partsOf(asElement(tree.root)));
    expect(animated(slow)).toBe(true);
    expect(delayOf(slow)).toBe(7 * STAGGER_STEP);
    // One that is made 1.5 s after is no part of the arrival: it is in its place at once, and is not numbered again later either.
    now.at = 1000 + 1500;
    const later = element("", ["grouphead"]);
    tree.root.found.set(PARTS, [...tree.all, slow, later]);
    arrivals.play(partsOf(asElement(tree.root)));
    expect(animated(later)).toBe(false);
    now.at += 10;
    arrivals.play(partsOf(asElement(tree.root)));
    expect(animated(later)).toBe(false);
    expect(tree.all.filter(animated).length).toBe(before);
    expect(slow.animations).toHaveLength(1);
  });

  it("takes the part that is made exactly 1.4 s after the first, and not one made a millisecond after that", () => {
    for (const [after, comes] of [[ARRIVAL_WINDOW, true], [ARRIVAL_WINDOW + 1, false]] as const) {
      const { tree, now, arrivals } = shown(overview(0));
      arrivals.begin();
      now.at = 5000;
      arrivals.play(partsOf(asElement(tree.root)).slice(0, 1));
      now.at = 5000 + after;
      const part = element("", ["grouphead"]);
      tree.root.found.set(PARTS, [tree.head, part]);
      arrivals.play(partsOf(asElement(tree.root)));
      expect(animated(part), `after ${after} ms`).toBe(comes);
    }
  });

  it("numbers the parts in the order that the page makes them: the header 0, the title of the activity 1, the picture 2, the title of what needs attention 3, then the notices 4 to 7, and what comes after in its place", () => {
    const { tree, arrivals } = shown(overview(6));
    arrivals.begin();
    arrivals.play(partsOf(asElement(tree.root)));
    const turns = [tree.head, tree.activityHead, tree.activity, tree.attentionHead, tree.rows[0], tree.rows[1], tree.rows[2], tree.rows[3]];
    turns.forEach((node, index) => expect(delayOf(node), `part ${index}`).toBe(index * STAGGER_STEP));
    // The stages in words come with the picture, on its turn, and take none of their own.
    expect(delayOf(tree.steps)).toBe(2 * STAGGER_STEP);
    // The fifth notice and those after it, the button that lists them all and what is in use are in their place at once.
    for (const node of [tree.rows[4], tree.rows[5], tree.showAll, tree.inUseHead, tree.views]) expect(animated(node), node.id || node.className).toBe(false);
  });

  it("gives the button that lists all the notices a turn like a notice's, after the last of them, where there is room for it among the eight", () => {
    const { tree, arrivals } = shown(overview(2));
    arrivals.begin();
    arrivals.play(partsOf(asElement(tree.root)));
    // Two notices: they are 4 and 5, the button is 6, and the title of what is in use is 7. The content of what is in use is the ninth.
    expect(delayOf(tree.rows[1])).toBe(5 * STAGGER_STEP);
    expect(delayOf(tree.showAll)).toBe(6 * STAGGER_STEP);
    expect(hasOpacity(tree.showAll.animations[0])).toBe(true);
    expect(delayOf(tree.inUseHead)).toBe(7 * STAGGER_STEP);
    expect(animated(tree.views)).toBe(false);
  });

  it("is made of the parts that the desktop numbers: no turn for the terminals, whose title and list are in their place", () => {
    expect(PARTS).toContain(".group:not(#terminals) > .grouphead");
    expect(PARTS).not.toContain("#shellList");
    for (const part of [".pagehead", "#activity", "#conveyorSteps", "#activityList", "#attentionList > .nrow", "#findingsAll", ".views", ".mapwait", "#recentList"]) expect(PARTS, part).toContain(part);
  });

  it("measures the window from the first part that the page makes, and not from the time that the page was asked for", () => {
    const { tree, now, arrivals } = shown(overview(0));
    arrivals.begin();
    // The page is shown at 0 and is empty (nothing is laid out yet): no part is numbered, and no time has begun.
    now.at = 0;
    tree.root.found.set(PARTS, []);
    expect(arrivals.play(partsOf(asElement(tree.root)))).toEqual([]);
    expect(arrivals.numbered).toBe(0);
    // Its parts are laid out 3 s after, which is past the window of what was asked for: they are the first, so they come in.
    now.at = 3000;
    tree.root.found.set(PARTS, tree.all);
    expect(arrivals.play(partsOf(asElement(tree.root))).length).toBeGreaterThan(0);
    expect(delayOf(tree.head)).toBe(0);
  });

  it("numbers a part that is added within the window after the parts that came, up to the eighth part, and not after", () => {
    const { tree, now, arrivals } = shown(overview(0));
    arrivals.begin();
    arrivals.play(partsOf(asElement(tree.root)));
    // The header, the two sections with a header, the picture with its stages as one, the button, and what is in use: 7 parts.
    expect(arrivals.numbered).toBe(7);
    const one = element("", ["nrow"]);
    now.at = 100;
    tree.root.found.set(PARTS, [...tree.all, one]);
    arrivals.play(partsOf(asElement(tree.root)));
    // It is the 8th and last part that there is a turn for (index 7): its turn is after theirs.
    expect(delayOf(one)).toBe(7 * STAGGER_STEP);
    // The 9th has none: it is in its place.
    const ninth = element("", ["nrow"]);
    tree.root.found.set(PARTS, [...tree.all, one, ninth]);
    arrivals.play(partsOf(asElement(tree.root)));
    expect(animated(ninth)).toBe(false);
  });

  it("does not play a part twice as the page is drawn again, though its nodes are kept", () => {
    const { tree, arrivals } = shown();
    arrivals.begin();
    arrivals.play(partsOf(asElement(tree.root)));
    const count = tree.all.reduce((sum, node) => sum + node.animations.length, 0);
    for (let drawing = 0; drawing < 5; drawing++) expect(arrivals.play(partsOf(asElement(tree.root)))).toEqual([]);
    expect(tree.all.reduce((sum, node) => sum + node.animations.length, 0)).toBe(count);
  });

  it("brings the parts in again when the page is shown again, from the first, with the nodes that it kept", () => {
    const { tree, arrivals } = shown();
    arrivals.begin();
    arrivals.play(partsOf(asElement(tree.root)));
    arrivals.begin();
    arrivals.play(partsOf(asElement(tree.root)));
    for (const node of tree.all.slice(0, STAGGER_MAX)) expect(node.animations.length, node.id).toBe(2);
    expect(delayOf(tree.head)).toBe(0);
    expect(tree.head.animations[1].options.delay).toBe(0);
  });

  it("brings nothing in for a page that the frame moves along an axis, and nothing for a person who asks for less motion", () => {
    for (const moves of [false]) {
      const { tree, arrivals } = shown();
      arrivals.begin(moves);
      expect(arrivals.play(partsOf(asElement(tree.root)))).toEqual([]);
      expect(tree.all.filter(animated)).toEqual([]);
    }
    asks(true);
    const { tree, arrivals } = shown();
    arrivals.begin();
    expect(arrivals.play(partsOf(asElement(tree.root)))).toEqual([]);
    expect(tree.all.filter(animated)).toEqual([]);
  });
});

describe("the page that the frame brings in", () => {
  /** An animation that the frame of the page played on an element: `enter` as page-motion.ts calls it. */
  function framing(node: FakeEl, first = `translateY(${STAGGER_RISE}px)`, fill: string = "backwards"): FakeAnimation {
    const animation = node.animate([{ transform: first, opacity: 0 }, { transform: "translateY(0px)", opacity: 1 }], { duration: 400, delay: 30, fill: fill as FillMode });
    animation.effect = {
      getTiming: () => ({ fill }),
      getKeyframes: () => [{ transform: first, opacity: 0, offset: 0 }, { transform: "translateY(0px)", opacity: 1, offset: 1 }],
    };
    return animation;
  }

  it("is taken over by the page, which brings its own parts in, as a destination or the first page of the window comes", () => {
    for (const motion of ["destination", undefined]) {
      const tree = overview();
      const own = new Arrivals(() => 0);
      // The frame had its elements enter, the first eight, as units of its own.
      const theirs = tree.all.slice(0, 3).map((node) => framing(node));
      tree.root.running = [...theirs];
      const played = arrive(asElement(tree.root), true, motion, own);
      expect(theirs.map((animation) => animation.state), String(motion)).toEqual(["cancelled", "cancelled", "cancelled"]);
      // What plays in their place is the page's own, in its own order: the header of the page first.
      expect(played.length, String(motion)).toBeGreaterThan(0);
      expect(tree.head.playing, String(motion)).toHaveLength(1);
      expect(tree.head.playing[0].options.delay, String(motion)).toBe(0);
      expect(tree.activityHead.playing[0].options.delay, String(motion)).toBe(STAGGER_STEP);
    }
  });

  it("leaves what is not the frame's entrance alone: an animation of another kind, or on another axis, is not taken away", () => {
    const tree = overview();
    const own = new Arrivals(() => 0);
    const axis = framing(tree.head, "translateX(28px)");
    const held = framing(tree.activityHead, `translateY(${STAGGER_RISE}px)`, "both");
    const plain = tree.views.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 100 });
    tree.root.running = [axis, held, plain];
    arrive(asElement(tree.root), true, "destination", own);
    expect([axis.state, held.state, plain.state]).toEqual(["running", "running", "running"]);
  });

  it("leaves the page that shares an axis with the one before it to the frame, which moves its elements along the axis", () => {
    for (const motion of ["forward", "back", "detail", "none"]) {
      const tree = overview();
      const own = new Arrivals(() => 0);
      const theirs = framing(tree.head, "translateX(28px)");
      const rising = framing(tree.activityHead);
      tree.root.running = [theirs, rising];
      expect(arrive(asElement(tree.root), true, motion, own), motion).toEqual([]);
      expect([theirs.state, rising.state], motion).toEqual(["running", "running"]);
      expect(tree.all.filter((node) => node.animations.some((animation) => animation.state === "running" && animation !== theirs && animation !== rising)), motion).toEqual([]);
    }
  });

  it("leaves a page that the style sheet moves as a whole to the style sheet, as a browser with no view transitions does", () => {
    const tree = overview();
    const own = new Arrivals(() => 0);
    tree.frame.className = "pages enter-destination";
    expect(arrive(asElement(tree.root), true, undefined, own)).toEqual([]);
    tree.frame.className = "pages";
    expect(arrive(asElement(tree.root), true, undefined, own).length).toBeGreaterThan(0);
  });

  it("brings nothing in for a person who asks for less motion, and takes nothing away", () => {
    asks(true);
    const tree = overview();
    const own = new Arrivals(() => 0);
    const theirs = framing(tree.head);
    tree.root.running = [theirs];
    expect(arrive(asElement(tree.root), true, "destination", own)).toEqual([]);
    expect(theirs.state).toBe("running");
  });

  it("brings what a later drawing adds within the window, and not after, without taking anything away again", () => {
    let now = 0;
    const tree = overview();
    const own = new Arrivals(() => now);
    arrive(asElement(tree.root), true, "destination", own);
    const added = element("", ["grouphead"]);
    const mine = framing(added);
    tree.root.running = [mine];
    now = 100;
    tree.root.found.set(PARTS, [...tree.all, added]);
    // A drawing that is not the first of the page leaves the animations of others as they are.
    arrive(asElement(tree.root), false, "destination", own);
    expect(mine.state).toBe("running");
    expect(animated(added)).toBe(true);
  });

  it("knows the entrance of the frame by its shape, in the forms in which a browser gives it back", () => {
    const shape = (transform: unknown, fill: string): Animation =>
      ({ effect: { getTiming: () => ({ fill }), getKeyframes: () => [{ transform }] } }) as unknown as Animation;
    for (const transform of ["translateY(12px)", "translateY(12.0px)", "translateY( 12.000px )"]) expect(framed(shape(transform, "backwards")), transform).toBe(true);
    for (const [transform, fill] of [
      ["translateY(0px)", "backwards"],
      ["translateY(13px)", "backwards"],
      ["translateX(12px)", "backwards"],
      ["translateY(12px) scale(1)", "backwards"],
      ["translateY(12px)", "both"],
      ["translateY(12px)", "none"],
      [undefined, "backwards"],
    ] as const) expect(framed(shape(transform, fill)), `${transform} ${fill}`).toBe(false);
    expect(framed({ effect: null } as unknown as Animation)).toBe(false);
    expect(framed({} as unknown as Animation)).toBe(false);
  });
});

describe("the visit of the page", () => {
  it("is the first drawing after the page was shown, and not those that follow", () => {
    forgetRows();
    expect([beginVisit(), beginVisit(), beginVisit()]).toEqual([true, false, false]);
    // The frame has every list forget what it drew as a page is shown, or another environment: the next drawing is a first one.
    forgetRows();
    expect([beginVisit(), beginVisit()]).toEqual([true, false]);
  });
});

describe("the view of what is in use", () => {
  beforeEach(() => {
    forgetRows();
    beginVisit();
  });

  /** The views as the page prints them, in the order that it draws them. */
  const printedViews = (view: "map" | "list") => printed(inUseViews(view, (which) => `<${which}>`));

  /** The root of a page with the two slots of the views, which hold the elements that the page keeps. */
  function slots() {
    const root = new FakeEl(page);
    const map = element("", ["viewslot"]);
    const list = element("", ["viewslot"]);
    root.found.set('.views > [data-slot="map"]', [map]);
    root.found.set('.views > [data-slot="list"]', [list]);
    return { root, map, list };
  }

  it("is drawn in place from the first drawing of the page: the view that it is made with has a place, and no other has", () => {
    expect(printedViews("map")).toMatch(/^<div class="views"><div class=viewslot data-slot=map[^>]*><map><\/div><\/div>$/);
    expect(printedViews("map")).not.toContain("leaving");
    expect(printedViews("map")).not.toContain("data-slot=list");
    // A drawing again with the same view changes nothing, and is not a switch.
    const again = new ViewMemory();
    again.show("map", false);
    again.show("map", false);
    expect(again.take()).toBeNull();
  });

  it("keeps the view that goes, out of the reach of the pointer and of assistive technology, for as long as it fades, and the view that comes beside it", () => {
    printedViews("map");
    const both = printedViews("list");
    expect(both).toMatch(/data-slot=map/);
    expect(both).toMatch(/data-slot=list/);
    expect(both).toMatch(/class=viewslot leaving data-slot=map \?inert=true aria-hidden=true/);
    expect(both).toMatch(/class=viewslot data-slot=list \?inert=false/);
    // The slot of the view that goes is the first in the page, which the new view does not move: the elements are kept where they are.
    expect(both.indexOf("data-slot=map")).toBeLessThan(both.indexOf("data-slot=list"));
  });

  it("brings the view that is chosen in over the one that goes, which fades out: the first fades in on the slow effects spring and rises 24 px, the second fades out", () => {
    const { root, map, list } = slots();
    printedViews("map");
    printedViews("list");
    const played = playViews(asElement(root)) as unknown as FakeAnimation[];
    expect(played).toHaveLength(2);
    expect(VIEW_RISE).toBe(24);
    const [coming] = list.animations;
    const [going] = map.animations;
    const effects = SPRINGS.slowEffects;
    const spatial = SPRINGS.defaultSpatial;
    // The view that comes: nothing at first, 24 px below its place, no delay and no hold, and its place at the end.
    expect(coming.options).toEqual({ duration: ms(Math.max(settleTime(effects), settleTime(spatial))) });
    expect(coming.keyframes[0]).toMatchObject({ opacity: 0, transform: `translateY(${VIEW_RISE}px)` });
    expect(last(coming.keyframes)).toMatchObject({ opacity: 1, transform: "translateY(0px)" });
    const opacity = walk(coming, "opacity");
    opacity.forEach((value, f) => {
      if (f > 0) expect(value, `frame ${f}`).toBeGreaterThanOrEqual(opacity[f - 1] - 1e-9);
    });
    expect(Math.max(...opacity)).toBeLessThanOrEqual(1);
    expect(last(opacity)).toBe(1);
    const rising = walk(coming, "transform");
    expect(rising[0]).toBe(VIEW_RISE);
    expect(Math.min(...rising)).toBeGreaterThan(-VIEW_RISE * 0.1);
    expect(last(rising)).toBe(0);
    // The view that goes: on the slow effects spring alone, from where it was drawn to nothing, which it is held at until the page takes it away.
    expect(going.options).toEqual({ duration: ms(settleTime(effects)), fill: "forwards" });
    expect(hasOpacity(going)).toBe(true);
    expect(going.keyframes.some((keyframe) => "transform" in keyframe)).toBe(false);
    const fading = walk(going, "opacity");
    expect(fading[0]).toBe(1);
    fading.forEach((value, f) => {
      if (f > 0) expect(value, `frame ${f}`).toBeLessThanOrEqual(fading[f - 1] + 1e-9);
    });
    expect(Math.min(...fading)).toBeGreaterThanOrEqual(-1e-9);
    expect(last(fading)).toBe(0);
    // The page is not drawn again for them to end: it is as the views said, once.
    expect(update).not.toHaveBeenCalled();
  });

  it("takes the view that went out of the page once it has gone, asking the page to be drawn once, and then nothing runs", () => {
    const { root, map, list } = slots();
    printedViews("map");
    printedViews("list");
    const [coming, going] = playViews(asElement(root)) as unknown as FakeAnimation[];
    expect(update).not.toHaveBeenCalled();
    going.finish();
    expect(update).toHaveBeenCalledTimes(1);
    // The next drawing has the one view, in place.
    expect(printedViews("list")).not.toContain("data-slot=map");
    expect(printedViews("list")).not.toContain("leaving");
    coming.finish();
    // Taken once: another look at the views plays nothing.
    expect(playViews(asElement(root))).toEqual([]);
    expect([map.playing, list.playing]).toEqual([[], []]);
  });

  it("plays what a drawing chose once, however many times the page is drawn after it", () => {
    const { root } = slots();
    printedViews("map");
    printedViews("list");
    expect(playViews(asElement(root))).toHaveLength(2);
    printedViews("list");
    expect(playViews(asElement(root))).toEqual([]);
    printedViews("list");
    expect(playViews(asElement(root))).toEqual([]);
  });

  it("has a view that comes back while it goes come in from where its fade had got to, and takes that fade away, which would hold it at nothing", () => {
    const { root, map, list } = slots();
    printedViews("map");
    printedViews("list");
    playViews(asElement(root));
    const [fade] = map.animations;
    const [firstIn] = list.animations;
    // The map is half gone, the list is a third of the way in, and the map is asked for again.
    opacities.set(map, 0.5);
    opacities.set(list, 0.3);
    printedViews("map");
    const [back, again] = playViews(asElement(root)) as unknown as FakeAnimation[];
    // The fade that held the map at nothing is taken away, and the map comes in from where it was.
    expect(fade.state).toBe("cancelled");
    expect(map.animations[1]).toBe(back);
    expect(back.keyframes[0]).toMatchObject({ opacity: 0.5, transform: `translateY(${VIEW_RISE}px)` });
    expect(last(back.keyframes)).toMatchObject({ opacity: 1, transform: "translateY(0px)" });
    // And the list goes from where it is, on the one fade that holds it at nothing at the end.
    expect(list.animations).toHaveLength(2);
    expect(again).toBe(list.animations[1]);
    expect(again.options).toMatchObject({ fill: "forwards" });
    expect(walk(again, "opacity")[0]).toBeCloseTo(0.3, 6);
    expect(last(walk(again, "opacity"))).toBe(0);
    expect(firstIn.state).toBe("running");
    // The view that went in the first change has not gone: the page is not asked to take it out when its fade, which was taken away, ends.
    fade.finish();
    expect(update).not.toHaveBeenCalled();
    // The list, which is the one that goes now, is taken out once it has gone.
    again.finish();
    expect(update).toHaveBeenCalledTimes(1);
  });

  it("has no switch for a person who asks for less motion: the view is the other at once, and nothing plays", () => {
    asks(true);
    const { root, map, list } = slots();
    printedViews("map");
    const [after] = [printedViews("list")];
    expect(after).not.toContain("data-slot=map");
    expect(after).not.toContain("leaving");
    expect(playViews(asElement(root))).toEqual([]);
    expect([map.animations, list.animations]).toEqual([[], []]);
  });

  it("is made again with the view that the page shows when the page is shown again: the other view does not go from a visit that was left", () => {
    printedViews("map");
    printedViews("list");
    // The page is left, and shown again with the view that was chosen last: it has its place at once, with no view that goes.
    forgetRows();
    expect(beginVisit()).toBe(true);
    const shownAgain = printedViews("list");
    expect(shownAgain).not.toContain("leaving");
    expect(shownAgain).not.toContain("data-slot=map");
  });

  describe("as a state", () => {
    it("says what plays once, and ends where the page takes the view that went out, unless another change came in the meantime", () => {
      const memory = new ViewMemory();
      memory.show("map", false);
      expect([memory.shown, memory.leaving, memory.take()]).toEqual(["map", null, null]);
      memory.show("list", false);
      const first = memory.take();
      expect(first).toMatchObject({ now: "list", out: "map" });
      expect(memory.take()).toBeNull();
      // Another change comes before the first one is over: the first one's end must not take what the second one holds.
      memory.show("map", false);
      const second = memory.take();
      expect(second).toMatchObject({ now: "map", out: "list" });
      expect(memory.done(first!.episode)).toBe(false);
      expect(memory.leaving).toBe("list");
      expect(memory.done(second!.episode)).toBe(true);
      expect(memory.leaving).toBeNull();
      expect(memory.done(second!.episode)).toBe(false);
    });

    it("is forgotten when the page is shown, and still with motion off", () => {
      const memory = new ViewMemory();
      memory.show("map", false);
      memory.show("list", false);
      memory.forget();
      expect([memory.shown, memory.leaving, memory.take()]).toEqual([null, null, null]);
      memory.show("list", true);
      memory.show("map", true);
      expect([memory.shown, memory.leaving, memory.take()]).toEqual(["map", null, null]);
    });
  });
});

describe("what the page does once it is drawn", () => {
  it("brings in the parts of the page that is shown, turns the refresh icon while it works, and has the views play, in one pass", () => {
    const tree = overview();
    const icon = element();
    tree.root.found.set("#overviewRefresh .ic", [icon]);
    afterOverview({ first: true, spinning: true, motion: undefined }, asElement(tree.root));
    expect(tree.head.animations).toHaveLength(1);
    // The icon turns by an animation of its own, a turn a second, and no class.
    expect(icon.animations).toHaveLength(1);
    expect(icon.animations[0].options).toMatchObject({ duration: 1000, easing: "linear" });
    expect(icon.classes.size).toBe(0);
    // Drawn again with the work over, the page does not bring its parts in again, and the icon comes to rest.
    afterOverview({ first: false, spinning: false, motion: undefined }, asElement(tree.root));
    expect(tree.head.animations).toHaveLength(1);
    expect(icon.animations).toHaveLength(2);
    expect(icon.animations[0].state).toBe("cancelled");
    icon.animations[1].finish();
    expect(icon.playing).toEqual([]);
  });

  it("does nothing for a page that is not there, and for a page of the notices without a mark", () => {
    expect(() => afterOverview({ first: true, spinning: false }, null)).not.toThrow();
    expect(() => afterNotices(null)).not.toThrow();
    expect(() => afterNotices(asElement(new FakeEl(page)))).not.toThrow();
  });
});

// The corners that morph and the rows that fold are those of the style sheet, which the springs of the page drive: what is held here
// is that the sheet says so, for the controls of the overview, with the tokens of the springs and with no duration of its own.
describe("the corners and the rows of the style sheet", () => {
  const sheet = readFileSync(new URL("./theme.css", import.meta.url), "utf8");

  /** The declarations of the rule with this selector, as the style sheet writes it. */
  function rule(selector: string): string {
    const at = sheet.indexOf("\n" + selector + "{");
    expect(at, selector).toBeGreaterThanOrEqual(0);
    return sheet.slice(at + selector.length + 2, sheet.indexOf("}", at));
  }

  const fastSpatial = "border-radius var(--sp-fast-spatial-t) var(--sp-fast-spatial)";

  it("morphs the corners of the selected segment of the tabs of the activity and of the choice of the view, on the fast spatial spring", () => {
    // The tabs of the activity are the connected buttons of its header; the choice between the map and the list is a segmented group.
    for (const group of [".seg button", ".connected button"]) {
      expect(rule(group), group).toContain("transition:" + fastSpatial);
      // Not a duration of its own, nor a curve of its own: the springs of the page.
      expect(rule(group), group).not.toMatch(/\d+m?s\b|cubic-bezier|ease/);
    }
    // The segment that is chosen is round (20 px), the others are 8 px, the ends have their outer corners round.
    expect(rule(".seg button")).toContain("border-radius:8px");
    expect(rule(".seg button:first-child")).toBe("border-radius:20px 8px 8px 20px");
    expect(rule(".seg button:last-child")).toBe("border-radius:8px 20px 20px 8px");
    expect(rule('.seg button[aria-pressed="true"],.seg button[aria-selected="true"]')).toContain("border-radius:20px");
    expect(rule(".connected button")).toContain("border-radius:8px");
    expect(rule(".connected button:first-child")).toBe("border-radius:20px 8px 8px 20px");
    expect(rule(".connected button:last-child")).toBe("border-radius:8px 20px 20px 8px");
    expect(rule(".connected button[aria-pressed=true]")).toContain("border-radius:20px");
  });

  it("pinches the corners of a segment to 4 px while it is pressed, the outer corners of the ends staying round", () => {
    for (const group of [".seg button", ".connected button"]) {
      expect(rule(group + ":active"), group).toBe("border-radius:4px");
      expect(rule(group + ":first-child:active"), group).toBe("border-radius:20px 4px 4px 20px");
      expect(rule(group + ":last-child:active"), group).toBe("border-radius:4px 20px 20px 4px");
    }
    // The pressed rule comes after the chosen one in the sheet, and is the more specific for the ends, so that a chosen segment is pinched too.
    expect(sheet.indexOf("\n.seg button:active{")).toBeGreaterThan(sheet.indexOf('\n.seg button[aria-pressed="true"],'));
    expect(sheet.indexOf("\n.connected button:active{")).toBeGreaterThan(sheet.indexOf("\n.connected button[aria-pressed=true]{"));
  });

  it("morphs the corners of a button on the fast spatial spring when it is pressed", () => {
    expect(rule(".btn")).toContain("transition:" + fastSpatial);
    expect(rule(".btn")).toContain("border-radius:20px");
    expect(rule(".btn:active")).toBe("border-radius:8px");
    expect(rule(".btn.tonal:active")).toBe("border-radius:8px");
  });

  it("folds the row that is marked out, and the rows after it follow, on the default spatial spring, with its opacity on the default effects one", () => {
    const fold = rule(".nrow");
    expect(fold).toContain("grid-template-rows:1fr");
    expect(fold).toContain("grid-template-rows var(--sp-default-spatial-t) var(--sp-default-spatial)");
    expect(fold).toContain("margin var(--sp-default-spatial-t) var(--sp-default-spatial)");
    expect(fold).toContain("opacity var(--sp-default-effects-t) var(--sp-default-effects)");
    expect(rule(".nrow>.nclip")).toBe("min-height:0;overflow:hidden");
    // A row that goes shrinks to nothing and takes the gap between the rows with it, so that those after it do not jump when it is gone.
    expect(rule(".nrow.leaving")).toBe("grid-template-rows:0fr;opacity:0");
    expect(rule(".nlist>.nrow.leaving")).toBe("margin-bottom:-2px");
    // A row that comes grows from nothing.
    expect(rule(".nrow.arriving")).toContain("animation:rowIn var(--sp-default-spatial-t) var(--sp-default-spatial)");
    expect(sheet).toContain("@keyframes rowIn{from{grid-template-rows:0fr}}");
  });

  it("lets the view that goes lie over the one that comes, out of the reach of the pointer", () => {
    expect(rule(".views")).toBe("position:relative");
    expect(rule(".viewslot.leaving")).toBe("position:absolute;top:0;right:0;left:0;pointer-events:none");
  });

  it("does not turn the refresh icon by the style sheet: the rule of the class is for what runs for ever elsewhere, and the icon takes none", () => {
    const source = readFileSync(new URL("./overview.ts", import.meta.url), "utf8");
    expect(source).not.toMatch(/spinning \? "spin"/);
    expect(source).toContain('icon("refresh")');
  });
});
