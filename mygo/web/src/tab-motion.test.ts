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

// The rows of a tab that goes, which leave as the rows of the tab that comes come in (tab-motion.ts, toolchain-motion.ts: `slideOut`), read as
// the browser plays them: the keyframes of each row, frame after frame, on a clock that the test turns. The page has no browser here; its
// elements are the little that the motion reads and writes (motion-fake.ts), and the tab is drawn as lit-html draws it: the part of the
// element that holds the pane is set first, with the pane of the tab that goes still in it, and the template then replaces the pane.

import { PartType, type ElementPart } from "lit-html/directive.js";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { settleTime, STAGGER_MAX, STAGGER_STEP } from "./motion";
import { at, FakeDocument, FakeNode, FRAME, node, played } from "./motion-fake";
import { UNITS } from "./page-motion";
import { SPRINGS } from "./spring";
import { eased, round, timeOf } from "./spring-frames";
import { swapped } from "./tab-motion";
import { arrive, SIDE_FROM, slideOut } from "./toolchain-motion";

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
  vi.restoreAllMocks();
});

const flush = () => vi.advanceTimersByTimeAsync(0);

type Update = { update(part: ElementPart, values: unknown[]): unknown };

/** The element that holds the pane of a tab, drawn as lit-html draws it, with the directive that watches the tab on it. */
class Body {
  /** At 100, 300 in the page, 600 wide. */
  readonly body = node(page, "div", "", { left: 100, top: 300, width: 600, height: 760 }, page.body);
  private readonly directive: Update;
  private shown: FakeNode | null = null;

  constructor() {
    const made = swapped({ tab: "", side: 0 }) as unknown as { _$litDirective$: new (info: { type: number }) => Update };
    this.directive = new made._$litDirective$({ type: PartType.ELEMENT });
  }

  /** Draws the tab with the pane `next`: the part of the element is set first, and then the template swaps the pane, before what is after it. */
  draw(tab: string, side: number, next: FakeNode): void {
    this.directive.update({ element: this.body } as unknown as ElementPart, [{ tab, side }]);
    if (next === this.shown) return;
    this.shown?.remove();
    this.body.prepend(next);
    this.shown = next;
  }

  /** The copies of the tabs that went, which are still there. */
  copies(): FakeNode[] {
    return this.body.children.filter((child) => child.classes.has("leaving"));
  }
}

/**
 * The pane of a tab: its search, and a list of `rows` rows 54 high and 2 apart, as the page lays them out; the pane is `top` below its body.
 * A row that came after the list was shown has the class that grows it in, which its copy must not start over.
 */
function pane(label: string, rows: number, top = 0): FakeNode {
  const made = node(page, "div", "tabpane", { left: 100, top: 300 + top, width: 600, height: 60 + 56 * rows });
  made.setAttribute("role", "tabpanel");
  node(page, "div", "search", { left: 100, top: 300 + top, width: 600, height: 48 }, made);
  const list = node(page, "div", "list nlist", { left: 100, top: 360 + top, width: 600, height: 56 * rows }, made);
  for (let index = 0; index < rows; index++) {
    const row = node(page, "div", index === 2 ? "nrow arriving" : "nrow", { left: 100, top: 360 + top + 56 * index, width: 600, height: 54 }, list);
    row.text = label + index;
    node(page, "div", "item", { left: 100, top: 360 + top + 56 * index, width: 600, height: 54 }, row);
  }
  return made;
}

const unitsOf = (scope: FakeNode): FakeNode[] => scope.querySelectorAll(UNITS);

describe("the rows of a tab that goes", () => {
  it("leave toward the other side as the rows of the tab that comes come in, each at the turn of the row that takes its place, frame after frame", async () => {
    const body = new Body();
    const before = pane("versions", 12, 40);
    body.draw("versions", 0, before);
    const after = pane("options", 12);
    body.draw("options", 1, after);
    await flush();

    // What goes is a copy of the pane, after the pane that the page drew, over the box that the pane had (40 below the top of the body), which
    // takes no input and which assistive technology does not see.
    const [copy] = body.copies();
    expect(body.copies()).toHaveLength(1);
    expect(body.body.children).toEqual([after, copy]);
    expect(copy.classes.has("tabpane")).toBe(true);
    expect(copy.getAttribute("aria-hidden")).toBe("true");
    expect(copy.inert).toBe(true);
    expect([copy.style.position, copy.style.left, copy.style.top, copy.style.width, copy.style.height]).toEqual(["absolute", "0px", "40px", "600px", "732px"]);
    // The pane that the page drew is no copy: the new tab is in the line from the first frame.
    expect(after.classes.has("leaving")).toBe(false);
    expect(after.getAttribute("aria-hidden")).toBeNull();
    expect(after.inert).toBe(false);

    // Only the rows that leave are seen, and only they are kept: the search and the first seven rows, STAGGER_MAX of the units of the pane.
    const kept = unitsOf(copy);
    expect(kept).toHaveLength(STAGGER_MAX);
    expect(kept.map((unit) => unit.text)).toEqual(["", "versions0", "versions1", "versions2", "versions3", "versions4", "versions5", "versions6"]);
    expect(copy.style.visibility).toBe("hidden");
    for (const unit of kept) expect(unit.style.visibility).toBe("visible");

    // Each plays one motion, on its turn, as long as the springs take to settle, holding as it is until then and staying gone after.
    const spatial = SPRINGS.defaultSpatial;
    const effects = SPRINGS.defaultEffects;
    const duration = timeOf(spatial, effects);
    expect(duration).toBe(Math.max(settleTime(spatial), settleTime(effects)) * 1000);
    const going = kept.map((unit) => {
      expect(unit.animations).toHaveLength(1);
      return unit.animations[0];
    });
    going.forEach((animation, index) => {
      expect(animation.options).toMatchObject({ duration, delay: index * STAGGER_STEP, fill: "forwards" });
      for (const keyframe of animation.keyframes) expect(Object.keys(keyframe).sort()).toEqual(["offset", "opacity", "transform"]);
    });

    // Frame after frame, as the compositor draws them: to the start (the tab that comes is on the end) by 24 px, fading out.
    for (const index of [0, 3, 7]) {
      for (let ms = 0; ms <= duration; ms += FRAME) {
        expect(at(going[index], "transform", ms), `row ${index} at ${ms.toFixed(1)} ms`).toBeCloseTo(round(-SIDE_FROM * eased(spatial, ms / 1000), 3), 2);
        expect(at(going[index], "opacity", ms), `row ${index} at ${ms.toFixed(1)} ms`).toBeCloseTo(round(1 - eased(effects, ms / 1000), 4), 3);
      }
      expect(at(going[index], "transform", 0)).toBe(0);
      expect(at(going[index], "opacity", 0)).toBe(1);
      expect(at(going[index], "transform", duration)).toBe(-SIDE_FROM);
      expect(at(going[index], "opacity", duration)).toBe(0);
    }

    // Together with the rows that come: the page plays `slideIn` for the new pane, and each of its rows has the delay and the length of the row
    // that leaves the same place, and comes from where that one goes to.
    const coming = arrive(after as unknown as HTMLElement, "side", 1).map(played);
    expect(coming).toHaveLength(STAGGER_MAX);
    coming.forEach((animation, index) => {
      expect(animation.options.delay).toBe(going[index].options.delay);
      expect(animation.options.duration).toBe(going[index].options.duration);
      expect(at(animation, "transform", 0)).toBe(SIDE_FROM);
      expect(at(going[index], "transform", duration)).toBe(-SIDE_FROM);
    });

    // Where the last row has left, the copy is taken away: nothing of the old tab is in the page.
    going.slice(0, 7).forEach((animation) => animation.finish());
    expect(body.copies()).toHaveLength(1);
    going[7].finish();
    expect(body.copies()).toHaveLength(0);
    expect(copy.parentElement).toBeNull();
    expect(body.body.children).toEqual([after]);
  });

  it("leave toward the end where the tab that comes is before the one that goes", async () => {
    const body = new Body();
    body.draw("options", 0, pane("options", 4));
    body.draw("versions", -1, pane("versions", 4));
    await flush();
    const [copy] = body.copies();
    const animation = unitsOf(copy)[1].animations[0];
    expect(at(animation, "transform", 0)).toBe(0);
    expect(at(animation, "transform", animation.options.duration as number)).toBe(SIDE_FROM);
  });

  it("are taken away where the motion of the last is cancelled too, as the browser does when the element is taken from the page", async () => {
    const body = new Body();
    body.draw("versions", 0, pane("versions", 3));
    body.draw("options", 1, pane("options", 3));
    await flush();
    const [copy] = body.copies();
    const rows = unitsOf(copy);
    rows.slice(0, rows.length - 1).forEach((row) => row.animations[0].finish());
    expect(body.copies()).toHaveLength(1);
    rows[rows.length - 1].animations[0].cancel();
    expect(body.copies()).toHaveLength(0);
  });

  it("keep no row that is after the eighth, and make a copy of a pane that has fewer than eight whole", async () => {
    const body = new Body();
    body.draw("versions", 0, pane("versions", 3));
    body.draw("options", 1, pane("options", 3));
    await flush();
    // The search and the three rows, and nothing after them to take away.
    expect(unitsOf(body.copies()[0])).toHaveLength(4);
  });

  it("do not start over what the style sheet moved in a row that came after its list: the copy has none of it", async () => {
    const body = new Body();
    body.draw("versions", 0, pane("versions", 4));
    body.draw("options", 1, pane("options", 4));
    await flush();
    // The third row came after the list was shown, and has the class that grows it in; the style sheet has the copy move nothing of its own.
    expect(unitsOf(body.copies()[0])[3].classes.has("arriving")).toBe(true);
    const { readFileSync } = await import("node:fs");
    const sheet = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
    expect(sheet).toMatch(/#detailBody\{position:relative\}/);
    expect(sheet).toMatch(/#detailBody>\.leaving,#detailBody>\.leaving \*\{animation:none!important\}/);
  });

  it("go one after the other where the tab changes again before the first change is over: each copy is of the tab that was there", async () => {
    const body = new Body();
    body.draw("versions", 0, pane("versions", 4));
    const options = pane("options", 4);
    body.draw("options", 1, options);
    await flush();
    const first = body.copies()[0];
    body.draw("versions", -1, pane("versions again", 4));
    await flush();
    const [still, second] = body.copies();
    expect(body.copies()).toHaveLength(2);
    expect(still).toBe(first);
    // The second is a copy of the pane that was shown, and not of the copy that was leaving.
    expect(unitsOf(second)[1].text).toBe("options0");
    expect(unitsOf(first)[1].text).toBe("versions0");
    for (const copy of [first, second]) for (const row of unitsOf(copy)) row.animations[0].finish();
    expect(body.copies()).toHaveLength(0);
  });
});

describe("a tab that changes with nothing to hand over", () => {
  it("moves nothing at the first drawing, for the same tab, and for a tab that the page shows and the person did not choose", async () => {
    const body = new Body();
    const first = pane("versions", 4);
    // Nothing is copied for what moves nothing: a copy of a pane that is made for no one is the work of the page for nothing.
    const cloned = vi.spyOn(FakeNode.prototype, "cloneNode");
    body.draw("versions", 0, first);
    body.draw("versions", 1, first);
    body.draw("versions", 1, first);
    // A plugin that is opened on its options (side 0) is no change of tab.
    body.draw("options", 0, pane("options", 4));
    await flush();
    expect(body.copies()).toHaveLength(0);
    expect(cloned).not.toHaveBeenCalled();
    cloned.mockRestore();
    // What the person chooses next is a change from the tab that was shown, though no one saw the page choose it.
    body.draw("versions", -1, pane("versions", 4));
    await flush();
    expect(body.copies()).toHaveLength(1);
    expect(unitsOf(body.copies()[0])[1].text).toBe("options0");
  });

  it("changes at once for a person who asks for less motion: no copy, nothing played, and the tab is remembered for the next change", async () => {
    const body = new Body();
    body.draw("versions", 0, pane("versions", 4));
    motion.reduced = true;
    const options = pane("options", 4);
    const cloned = vi.spyOn(FakeNode.prototype, "cloneNode");
    body.draw("options", 1, options);
    await flush();
    expect(body.copies()).toHaveLength(0);
    expect(body.body.children).toEqual([options]);
    expect(cloned).not.toHaveBeenCalled();
    cloned.mockRestore();
    expect(slideOut(unitsOf(options) as unknown as HTMLElement[], 1)).toEqual([]);
    motion.reduced = false;
    body.draw("versions", -1, pane("versions", 4));
    await flush();
    expect(body.copies()).toHaveLength(1);
    expect(unitsOf(body.copies()[0])[1].text).toBe("options0");
  });

  it("has no copy of a pane that has no row on the screen: there is nothing to leave", async () => {
    const body = new Body();
    const bare = node(page, "div", "tabpane", { left: 100, top: 300, width: 600, height: 40 });
    node(page, "p", "muted", { left: 100, top: 300, width: 600, height: 40 }, bare);
    body.draw("versions", 0, bare);
    body.draw("options", 1, pane("options", 4));
    await flush();
    expect(body.copies()).toHaveLength(0);
  });

  it("has no copy of a row that is below the window: the rows that are not seen do not leave", async () => {
    const body = new Body();
    const long = pane("versions", 30);
    // The window is 700 high, from the top of the page.
    vi.stubGlobal("window", { innerHeight: 700 });
    body.draw("versions", 0, long);
    body.draw("options", 1, pane("options", 30));
    await flush();
    const [copy] = body.copies();
    // The search and the rows whose top is above the bottom of the window: 300 + 60 + 56 n < 700, up to eight of them.
    expect(unitsOf(copy)).toHaveLength(STAGGER_MAX);
    expect(unitsOf(copy)[STAGGER_MAX - 1].text).toBe("versions6");
    vi.unstubAllGlobals();
  });

  it("plays nothing for a body that is not in the page when the drawing is over", async () => {
    const body = new Body();
    body.draw("versions", 0, pane("versions", 4));
    body.draw("options", 1, pane("options", 4));
    // The page went on to another before the microtask.
    body.body.detached = true;
    await flush();
    expect(body.copies()).toHaveLength(0);
  });

  it("leaves nothing of the copy where the rows cannot animate", async () => {
    const body = new Body();
    body.draw("versions", 0, pane("versions", 4));
    const animate = FakeNode.prototype.animate;
    Object.defineProperty(FakeNode.prototype, "animate", { value: undefined, configurable: true, writable: true });
    try {
      body.draw("options", 1, pane("options", 4));
      await flush();
    } finally {
      Object.defineProperty(FakeNode.prototype, "animate", { value: animate, configurable: true, writable: true });
    }
    expect(body.copies()).toHaveLength(0);
  });
});

describe("the rows of a tab that goes, as a motion by themselves", () => {
  it("play nothing for a row that takes no part: the ninth and the rows after it", () => {
    const rows = Array.from({ length: 10 }, (_, index) => node(page, "div", "item", { left: 0, top: 56 * index, width: 600, height: 54 }));
    const playing = slideOut(rows as unknown as HTMLElement[], 1);
    expect(playing).toHaveLength(STAGGER_MAX);
    expect(rows[STAGGER_MAX].animations).toHaveLength(0);
  });

  it("play nothing without a side, which is no change of tab", () => {
    const rows = [node(page, "div", "item", { left: 0, top: 0, width: 600, height: 54 })];
    expect(slideOut(rows as unknown as HTMLElement[], 0)).toEqual([]);
    expect(rows[0].animations).toHaveLength(0);
  });
});
