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

// The number of the dock that rolls (dock-count.ts): the counter of motion.ts bound to an element. The page has no browser here: the elements are the little
// that the counter reads and writes, whose `animate` keeps what it was asked to play, and the frames of a roll are read from those keyframes, one 60th of a
// second after the other, as the browser would draw them.

import { noChange } from "lit-html";
import { PartType, type Directive, type ElementPart, type PartInfo } from "lit-html/directive.js";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { counted } from "./dock-count";
import { rollDuration, ROLL_STEP } from "./motion";
import { at, FakeDocument, FRAME, node, type FakeNode } from "./motion-fake";

type Made = { _$litDirective$: new (info: PartInfo) => Directive; values: unknown[] };

let page: FakeDocument;
let frames: ReturnType<typeof vi.fn>;
let reduced = false;

function reduce(on: boolean): void {
  reduced = on;
  vi.stubGlobal("matchMedia", () => ({ matches: reduced }));
}

beforeEach(() => {
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  reduce(false);
  page = new FakeDocument();
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** What lit-html does with `${counted(text)}` on an element: makes the directive once, and updates it with each text that the template is given. */
const directives = new WeakMap<FakeNode, Directive>();
function update(host: FakeNode, text: string): unknown {
  const made = counted(text) as unknown as Made;
  let one = directives.get(host);
  if (!one) directives.set(host, (one = new made._$litDirective$({ type: PartType.ELEMENT } as PartInfo)));
  return one.update({ element: host } as unknown as ElementPart, made.values as never);
}

const span = (): FakeNode => node(page, "span", "dockcount");
const cellsOf = (host: FakeNode): FakeNode[] => host.children[1].children;
const going = (cell: FakeNode): FakeNode[] => cell.children.filter((glyph) => glyph.style.position === "absolute");
const coming = (cell: FakeNode): FakeNode[] => cell.children.filter((glyph) => glyph.style.position !== "absolute");
/** What the digits show, and what is said of the number to assistive technology. */
const shown = (host: FakeNode): string => cellsOf(host).map((cell) => coming(cell).map((glyph) => glyph.textContent).join("")).join("");
const spoken = (host: FakeNode): string => host.children[0].textContent;
/** How many animations were asked for in an element and all that is in it. */
const played = (one: FakeNode): number => one.animations.length + one.children.reduce((sum, child) => sum + played(child), 0);

describe("the number of the dock that rolls", () => {
  it("is shown at once in an element that is new, with no roll: whole for assistive technology, and in digits that it does not see", () => {
    const host = span();
    update(host, "12");
    expect(spoken(host)).toBe("12");
    expect(shown(host)).toBe("12");
    expect(host.children[1].attributes.get("aria-hidden")).toBe("true");
    expect(played(host)).toBe(0);
    expect(frames).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("rolls a number that stays and changes, in the frames between: the old digit goes out and the new one comes in, and the new one is there once the roll has been", () => {
    const host = span();
    update(host, "2");
    update(host, "1");
    // The number is the new one for assistive technology at once, and the digits roll to it.
    expect(spoken(host)).toBe("1");
    const [cell] = cellsOf(host);
    const [out] = going(cell);
    const [incoming] = coming(cell);
    expect([out.textContent, incoming.textContent]).toEqual(["2", "1"]);
    const [leaving, entering] = [out.animations[0], incoming.animations[0]];
    const duration = rollDuration(1);
    expect([leaving.options.duration, entering.options.duration]).toEqual([duration, duration]);
    // A number that goes down rolls the other way: the old digit goes down and out, the new one comes in from above.
    expect([at(leaving, "transform", 0), at(entering, "transform", 0)]).toEqual([0, -100]);
    expect([at(leaving, "opacity", 0), at(entering, "opacity", 0)]).toEqual([1, 0]);
    let before = { out: 0, in: -100, fadeOut: 1, fadeIn: 0 };
    for (let frame = 1; frame * FRAME <= duration; frame++) {
      const ms = frame * FRAME;
      const now = { out: at(leaving, "transform", ms), in: at(entering, "transform", ms), fadeOut: at(leaving, "opacity", ms), fadeIn: at(entering, "opacity", ms) };
      // The springs take the digits on their way, a little past their places before they settle, and the fade does not overshoot.
      if (frame <= 5) {
        expect(now.out, `the old digit at ${ms} ms`).toBeGreaterThan(before.out);
        expect(now.in, `the new digit at ${ms} ms`).toBeGreaterThan(before.in);
        expect(now.out, `the old digit at ${ms} ms is on its way`).toBeLessThan(100);
        expect(now.in, `the new digit at ${ms} ms is on its way`).toBeLessThan(0);
      }
      expect(now.fadeOut).toBeLessThanOrEqual(before.fadeOut);
      expect(now.fadeIn).toBeGreaterThanOrEqual(before.fadeIn);
      before = now;
    }
    expect([Math.round(at(leaving, "transform", duration)), at(entering, "transform", duration)]).toEqual([100, 0]);
    expect([at(leaving, "opacity", duration), at(entering, "opacity", duration)]).toEqual([0, 1]);
    leaving.finish();
    entering.finish();
    expect(shown(host)).toBe("1");
    expect(going(cell)).toHaveLength(0);
    expect([cell.playing, out.playing, incoming.playing]).toEqual([[], [], []]);
    // Nothing is left to run: no frame was asked for, and no timer set.
    expect(frames).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("rolls the places that change and no other, from the right, a step apart", () => {
    const host = span();
    update(host, "21");
    update(host, "22");
    // Only the 1 changes: the 2 before it stays where it is.
    const [tens, units] = cellsOf(host);
    expect(played(tens)).toBe(0);
    expect(played(units)).toBe(2);
    update(host, "19");
    const [left, right] = cellsOf(host);
    const delay = (cell: FakeNode) => Math.max(...cell.children.map((glyph) => (glyph.animations[0]?.options.delay as number | undefined) ?? 0));
    expect([delay(right), delay(left)]).toEqual([0, ROLL_STEP]);
    expect(spoken(host)).toBe("19");
  });

  it("does nothing where the number is drawn again as it was", () => {
    const host = span();
    update(host, "3");
    update(host, "3");
    update(host, "3");
    expect(played(host)).toBe(0);
    expect(spoken(host)).toBe("3");
  });

  it("is in place at once for a person who asks for less motion: the number is the new one in the first frame, and nothing plays", () => {
    const host = span();
    update(host, "2");
    reduce(true);
    update(host, "1");
    expect(spoken(host)).toBe("1");
    expect(shown(host)).toBe("1");
    expect(cellsOf(host).every((cell) => going(cell).length === 0)).toBe(true);
    expect(played(host)).toBe(0);
    expect(frames).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("keeps a counter for each element, so that an element that is new does not roll from the number of another", () => {
    const first = span();
    const second = span();
    update(first, "2");
    update(first, "1");
    update(second, "1");
    expect(played(first)).toBeGreaterThan(0);
    expect(played(second)).toBe(0);
    expect(shown(second)).toBe("1");
  });

  it("leaves what the element holds to the counter: lit-html is told that nothing changed", () => {
    const host = span();
    expect(update(host, "4")).toBe(noChange);
    expect(update(host, "5")).toBe(noChange);
  });

  it("belongs on an element, which is where the page binds it", () => {
    const made = counted("22") as unknown as Made;
    for (const type of [PartType.CHILD, PartType.ATTRIBUTE, PartType.PROPERTY, PartType.BOOLEAN_ATTRIBUTE, PartType.EVENT]) {
      expect(() => new made._$litDirective$({ type } as PartInfo), `type ${type}`).toThrow(/element/);
    }
  });
});
