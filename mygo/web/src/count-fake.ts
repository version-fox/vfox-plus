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
import { counted } from "./dock-count";
import { FakeDocument, type FakeNode, node } from "./motion-fake";

/** What lit-html makes of `counted`: the directive and what it was given. */
type Made = { _$litDirective$: new (info: PartInfo) => Directive; values: unknown[] };
const countedOf = (counted("") as unknown as Made)._$litDirective$;

/** The numbers that a template hands to the counter, in the order that it draws them: what each `counted` in it was given. */
export function numbersIn(part: unknown): string[] {
  if (Array.isArray(part)) return part.flatMap(numbersIn);
  if (!part || typeof part !== "object") return [];
  const { values = [], _$litDirective$: directive } = part as { values?: unknown[]; _$litDirective$?: unknown };
  if (directive === countedOf) return [String(values[0])];
  // What repeat() draws, each of its items.
  if (directive && Array.isArray(values[0]) && typeof values[1] === "function" && typeof values[2] === "function") {
    const [items, , draw] = values as [unknown[], unknown, (item: unknown, at: number) => unknown];
    return items.flatMap((item, at) => numbersIn(draw(item, at)));
  }
  return values.flatMap(numbersIn);
}

/**
 * The elements that the page keeps for the counters of what a template draws, one for each place of the template, as lit-html keeps the
 * nodes of a template that it renders again: a place that is there still keeps its element, whose number rolls from the one that it
 * showed, and a place that is new has an element made, which shows its number at once.
 */
export class Counters {
  readonly hosts: FakeNode[] = [];

  constructor(readonly page = new FakeDocument()) {}

  /** Draws what the template made, and gives the elements of its counters, in the order of the page. */
  draw(part: unknown): FakeNode[] {
    const numbers = numbersIn(part);
    this.hosts.length = Math.min(this.hosts.length, numbers.length);
    numbers.forEach((text, place) => {
      this.hosts[place] ??= node(this.page, "span", "countnum");
      const made = counted(text) as unknown as Made;
      new made._$litDirective$({ type: PartType.ELEMENT } as PartInfo).update({ element: this.hosts[place] } as unknown as ElementPart, made.values as never);
    });
    return this.hosts;
  }
}

/** What a counter says of its number, whole, for assistive technology (the text that it holds and does not show). */
export const spokenOf = (host: FakeNode): string => host.children[0].textContent;

/** The places of a counter, each with the digit that it shows (the one that comes, not the one that goes) and whether anything plays in it. */
export function placesOf(host: FakeNode): { digit: string; rolling: boolean; going: string }[] {
  return host.children[1].children.map((cell) => ({
    digit: cell.children.filter((glyph) => glyph.style.position !== "absolute").map((glyph) => glyph.textContent).join(""),
    rolling: cell.children.some((glyph) => glyph.playing.length > 0),
    going: cell.children.filter((glyph) => glyph.style.position === "absolute").map((glyph) => glyph.textContent).join(""),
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
