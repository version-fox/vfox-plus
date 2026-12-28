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

// What the tests of the counts that roll need (count-text.ts): the numbers that a template hands to the counter, and the elements that
// the page keeps for them, which the counter of motion.ts rolls as lit-html would have it, on fake elements whose animations the tests
// read. Only tests import it.

import { PartType, type Directive, type ElementPart, type PartInfo } from "lit-html/directive.js";
import { keyed } from "lit-html/directives/keyed.js";
import { expect } from "vitest";
import { counted } from "./dock-count";
import { rollDuration, ROLL_STEP } from "./motion";
import { at, FakeDocument, FRAME, type FakeNode, node } from "./motion-fake";

/** What lit-html makes of `counted`: the directive and what it was given. */
type Made = { _$litDirective$: new (info: PartInfo) => Directive; values: unknown[] };
const countedOf = (counted("") as unknown as Made)._$litDirective$;
const keyedOf = (keyed("", "") as unknown as Made)._$litDirective$;

/** A number that a template hands to a counter, and the keys of the `keyed` that it is in: a counter in another `keyed` than it was is a new element. */
export interface Handed {
  text: string;
  scope: string;
}

/** The counters that a template hands, in the order that it draws them: what each `counted` in it was given, and in which `keyed`. */
export function countersIn(part: unknown, scope = ""): Handed[] {
  if (Array.isArray(part)) return part.flatMap((one) => countersIn(one, scope));
  if (!part || typeof part !== "object") return [];
  const { values = [], _$litDirective$: directive } = part as { values?: unknown[]; _$litDirective$?: unknown };
  if (directive === countedOf) return [{ text: String(values[0]), scope }];
  // What keyed() draws: its value, which is drawn anew where its key changes.
  if (directive === keyedOf) return countersIn(values[1], scope + "\u0000" + String(values[0]));
  // What repeat() draws, each of its items.
  if (directive && Array.isArray(values[0]) && typeof values[1] === "function" && typeof values[2] === "function") {
    const [items, , draw] = values as [unknown[], unknown, (item: unknown, at: number) => unknown];
    return items.flatMap((item, at) => countersIn(draw(item, at), scope));
  }
  return values.flatMap((one) => countersIn(one, scope));
}

/** The numbers that a template hands to the counter, in the order that it draws them: what each `counted` in it was given. */
export const numbersIn = (part: unknown): string[] => countersIn(part).map((one) => one.text);

/**
 * The elements that the page keeps for the counters of what a template draws, one for each place of the template, as lit-html keeps the
 * nodes of a template that it renders again: a place that is there still keeps its element, whose number rolls from the one that it
 * showed, and a place that is new has an element made, which shows its number at once.
 */
export class Counters {
  readonly hosts: FakeNode[] = [];
  private readonly scopes: string[] = [];

  constructor(readonly page = new FakeDocument()) {}

  /** Draws what the template made, and gives the elements of its counters, in the order of the page. */
  draw(part: unknown): FakeNode[] {
    const handed = countersIn(part);
    this.hosts.length = Math.min(this.hosts.length, handed.length);
    this.scopes.length = this.hosts.length;
    handed.forEach(({ text, scope }, place) => {
      // A place that is in another `keyed` than it was is drawn anew by the page: its element is new, and shows its number at once.
      if (!this.hosts[place] || this.scopes[place] !== scope) this.hosts[place] = node(this.page, "span", "countnum");
      this.scopes[place] = scope;
      const made = counted(text) as unknown as Made;
      new made._$litDirective$({ type: PartType.ELEMENT } as PartInfo).update({ element: this.hosts[place] } as unknown as ElementPart, made.values as never);
    });
    return this.hosts;
  }
}

/** What a counter says of its number, whole, for assistive technology (the text that it holds and does not show). */
export const spokenOf = (host: FakeNode): string => host.children[0].textContent;

/**
 * Whether a glyph of a place goes out of it while it rolls: it sets off whole and fades out, where the one that comes in sets off clear. That is
 * told by the last that was asked of it (a glyph that came in one roll is the one that goes in the next), and not by where it is, as it goes over
 * the place where another comes into it and stays in the flow where none does (the separator of a thousand that goes with its digit holds its
 * width until it has gone).
 */
const goes = (glyph: FakeNode): boolean => glyph.animations[glyph.animations.length - 1]?.keyframes[0]?.opacity === 1;

/** The places of a counter, each with the digit that it shows (the one that comes, not the one that goes) and whether anything plays in it. */
export function placesOf(host: FakeNode): { digit: string; rolling: boolean; going: string }[] {
  return host.children[1].children.map((cell) => ({
    digit: cell.children.filter((glyph) => !goes(glyph)).map((glyph) => glyph.textContent).join(""),
    rolling: cell.children.some((glyph) => glyph.playing.length > 0),
    going: cell.children.filter(goes).map((glyph) => glyph.textContent).join(""),
  }));
}

/** The digits that a counter shows, whole. */
export const shownOf = (host: FakeNode): string =>
  placesOf(host)
    .map((place) => place.digit)
    .join("");

/** Whether anything plays in a counter: its digits roll. */
export const rolls = (host: FakeNode): boolean => placesOf(host).some((place) => place.rolling);

/** Lets everything that plays in a counter come to its end, as the browser does when the time is over. */
export function settle(host: FakeNode): void {
  for (const cell of host.children[1].children) for (const glyph of cell.children) for (const animation of [...glyph.playing]) animation.finish();
}

/** A zero that is no negative zero, which a distance that is multiplied by the side of the roll comes to be where it has not set off. */
const zero = (value: number): number => (value === 0 ? 0 : value);

/** The styles that make a layer of their own for what has them: a roll that is drawn with the pose and the fade alone sets none of them. */
const LAYERS = ["willChange", "filter", "backdropFilter", "mixBlendMode", "isolation", "contain", "perspective"];

/** Every element of a counter: its box, the spoken words, the digits that are seen, their places and the glyphs in them. */
const partsOf = (host: FakeNode): FakeNode[] => [host, ...host.children.flatMap((child) => [child, ...child.children.flatMap((cell) => [cell, ...cell.children])])];

/** Holds a counter to making no layer: no style of any of its parts asks for one, in the roll and at rest, as the style is written in either way. */
function expectNoLayer(host: FakeNode, when: string): void {
  for (const part of partsOf(host)) {
    for (const name of LAYERS) {
      for (const key of [name, name.replace(/[A-Z]/g, (letter) => "-" + letter.toLowerCase())]) {
        const value = (part.style as Record<string, unknown>)[key];
        expect(value === undefined || value === "" || value === "auto" || value === "none", `${key} of a part of the counter ${when}`).toBe(true);
      }
    }
  }
}

/** The glyphs of a place of a counter that go out of it while it rolls, and those that come into it. */
const goingOf = (cell: FakeNode): FakeNode[] => cell.children.filter(goes);
const comingOf = (cell: FakeNode): FakeNode[] => cell.children.filter((glyph) => !goes(glyph));

/**
 * Holds the roll of a counter that has just begun to go from the number `from` to the number `to` to what a roll is, a frame at a time of a screen
 * of 60 Hz, as the dock's test does for its counts (dock.test.ts): each place that changes sets off ROLL_STEP after the place to its right, its old
 * digit goes out the way that the number goes (up for one that grows, down for one that falls) and fades as the new one comes in along it, the old one
 * first on its way and the new one with it frame after frame, until the fast spatial spring has taken them a little past their places and back
 * (rollDuration), and the fade, which does not overshoot, never turns round. Both only move `transform` and `opacity`, which the browser draws with no
 * script and no layer of its own once they are over. When the roll has been the new number is the one that shows and that is said, no place is clipped,
 * and nothing is left to play: a number at rest asks for nothing.
 */
export function expectRollFrameByFrame(host: FakeNode, from: string, to: string): void {
  const places = host.children[1].children;
  // Which way it goes is told by the digits of the numbers: `Number()` of a number with separators in it is none.
  const side = Number(to.replace(/\D/g, "")) > Number(from.replace(/\D/g, "")) ? 1 : -1;
  const duration = rollDuration(1);
  // What rolls is what plays now: a glyph that came in an earlier roll has the animation of it, over, and is not one that rolls in this.
  const rolling = places.map((cell, place) => ({ cell, right: places.length - 1 - place })).filter(({ cell }) => cell.children.some((glyph) => glyph.playing.length > 0));
  expect(rolling.length, `places that roll from ${from} to ${to}`).toBeGreaterThan(0);
  expectNoLayer(host, `while it rolls from ${from} to ${to}`);
  // The number is the new one for assistive technology at once, whatever its digits do.
  expect(spokenOf(host), "what is said at once").toBe(to);
  for (const { cell, right } of rolling) {
    const [out] = goingOf(cell);
    const [incoming] = comingOf(cell);
    const leaving = out?.playing[0];
    const entering = incoming?.playing[0];
    expect(leaving ?? entering, `the roll of the place with ${right} to its right`).toBeDefined();
    for (const animation of [leaving, entering]) {
      if (!animation) continue;
      expect([animation.options.duration, animation.options.delay], `the time of the place with ${right} to its right`).toEqual([duration, right * ROLL_STEP]);
      // All that moves is the transform and the opacity: the roll draws no layer of its own at rest.
      for (const keyframe of animation.keyframes) expect(Object.keys(keyframe).filter((name) => name !== "offset").sort()).toEqual(["opacity", "transform"]);
    }
    // How far each digit is along its way (1 is its place for the one that comes and the line below for the one that goes) and how much of it shows.
    const out_ = (ms: number) => ({ way: leaving ? zero((-side * at(leaving, "transform", ms)) / 100) : 0, fade: leaving ? at(leaving, "opacity", ms) : 0 });
    const in_ = (ms: number) => ({ way: entering ? zero(1 - (side * at(entering, "transform", ms)) / 100) : 1, fade: entering ? at(entering, "opacity", ms) : 1 });
    let [before, comes] = [out_(0), in_(0)];
    if (leaving) expect([before.way, before.fade], `the old digit as it sets off, ${right} to the right`).toEqual([0, 1]);
    if (entering) expect([comes.way, comes.fade], `the new digit as it sets off, ${right} to the right`).toEqual([0, 0]);
    for (let frame = 1; frame * FRAME <= duration; frame++) {
      const ms = frame * FRAME;
      const [goes, now] = [out_(ms), in_(ms)];
      // The first frames, in which the spring is on its way and has not yet arrived: the digits move, one frame further each time.
      if (frame <= 5) {
        if (leaving) expect(goes.way, `the old digit at ${Math.round(ms)} ms`).toBeGreaterThan(before.way);
        if (entering) expect(now.way, `the new digit at ${Math.round(ms)} ms`).toBeGreaterThan(comes.way);
        if (leaving) expect(goes.way, `the old digit at ${Math.round(ms)} ms is on its way`).toBeLessThan(1);
        if (entering) expect(now.way, `the new digit at ${Math.round(ms)} ms is on its way`).toBeLessThan(1);
      }
      // The old digit fades out as the new one fades in, and neither turns round.
      if (leaving) expect(goes.fade, `the old digit at ${Math.round(ms)} ms fades`).toBeLessThanOrEqual(before.fade + 1e-9);
      if (entering) expect(now.fade, `the new digit at ${Math.round(ms)} ms shows`).toBeGreaterThanOrEqual(comes.fade - 1e-9);
      [before, comes] = [goes, now];
    }
    // They are in their places when the roll has been: the old digit a line away and clear, the new one where it belongs.
    if (leaving) expect([Math.round(out_(duration).way * 100) / 100, out_(duration).fade], `the old digit at the end, ${right} to the right`).toEqual([1, 0]);
    if (entering) expect([Math.round(in_(duration).way * 100) / 100, in_(duration).fade], `the new digit at the end, ${right} to the right`).toEqual([1, 1]);
  }
  settle(host);
  expectNoLayer(host, `once it has rolled to ${to}`);
  expect(shownOf(host), "what shows once the roll has been").toBe(to);
  expect(spokenOf(host)).toBe(to);
  // At rest nothing plays, nothing is over a place, and no place is clipped.
  for (const cell of host.children[1].children) {
    expect(goingOf(cell), "a digit that is gone").toHaveLength(0);
    expect(cell.playing, "what plays in a place").toEqual([]);
    expect(cell.children.every((glyph) => glyph.playing.length === 0), "what plays in a digit").toBe(true);
    expect(cell.style.overflow ?? "", "a place that is clipped").toBe("");
  }
}

/** Holds a counter to showing the number `to` at once, as it does for a person who asks for less motion: nothing rolls, plays or goes over a place. */
export function expectInPlaceAtOnce(host: FakeNode, to: string): void {
  expectNoLayer(host, `that shows ${to} at once`);
  expect(spokenOf(host), "what is said").toBe(to);
  expect(shownOf(host), "what shows").toBe(to);
  expect(rolls(host)).toBe(false);
  expect(host.animations).toHaveLength(0);
  for (const cell of host.children[1].children) {
    expect(goingOf(cell)).toHaveLength(0);
    expect(cell.children.every((glyph) => glyph.animations.length === 0 && glyph.playing.length === 0)).toBe(true);
    expect(cell.style.overflow ?? "").toBe("");
  }
}
