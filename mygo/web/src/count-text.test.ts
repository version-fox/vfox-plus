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

// A count among words that rolls (count-text.ts): the text is split round its number, whichever language says it and wherever the language
// puts the number, and the number is the counter of motion.ts, on elements that the page keeps, so that the places that change roll and
// the others stay. The page has no DOM here: lit-html draws nowhere, and the template is read; the counters are on fake elements.

import { readFileSync } from "node:fs";
import type { TemplateResult } from "lit-html";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Counters, numbersIn, placesOf, rolls, settle, shownOf, spokenOf } from "./count-fake";
import { counting, countedText } from "./count-text";
import { drawn } from "./fake-page";
import { type Lang, setLang, tf, tn } from "./i18n";
import { cssRules, declarations } from "./style-sheet";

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
  setLang("en");
});

afterEach(() => {
  // Nothing runs at rest: no frame was asked for and no timer is set, whatever rolled.
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  vi.useRealTimers();
  vi.unstubAllGlobals();
  setLang("en");
});

// ---------------------------------------------------------------------------------------------------------------------
// The words round the number

describe("the text that says a count", () => {
  it.each<[text: string, n: number, before: string, after: string]>([
    ["12 versions", 12, "", " versions"],
    ["1 version", 1, "", " version"],
    ["0 versions", 0, "", " versions"],
    ["Versions (12)", 12, "Versions (", ")"],
    ["3 missing", 3, "", " missing"],
    ["12 个版本", 12, "", " 个版本"],
    ["1 个版本", 1, "", " 个版本"],
    ["缺 3 个版本", 3, "缺 ", " 个版本"],
    ["版本（12）", 12, "版本（", "）"],
  ])("is split round its number: %s", (text, n, before, after) => {
    expect(counting(text, n)).toEqual({ before, number: n, after });
  });

  it("takes the number whole, and not a part of a longer one", () => {
    expect(counting("Versions (112)", 12)).toEqual({ before: "Versions (112)", after: "" });
    expect(counting("Versions (21)", 1)).toEqual({ before: "Versions (21)", after: "" });
    // Nor the start of one: the 12 of 120 and the 1 of 10 are no count of 12 and of 1.
    expect(counting("120 versions", 12)).toEqual({ before: "120 versions", after: "" });
    expect(counting("Versions (10)", 1)).toEqual({ before: "Versions (10)", after: "" });
    // The one that is the number is found where the longer ones are not.
    expect(counting("Versions (112) of 12", 12)).toEqual({ before: "Versions (112) of ", number: 12, after: "" });
  });

  // A point or a comma between digits goes on a number (the desktop cuts its lines the same way: pages.SplitAtNumber).
  it("is not cut at a digit of a number with a point or a comma in it, and is where a sentence ends in the number", () => {
    expect(counting("1.5 GB in 5 versions", 5)).toEqual({ before: "1.5 GB in ", number: 5, after: " versions" });
    expect(counting("1,500 files, 500 new", 500)).toEqual({ before: "1,500 files, ", number: 500, after: " new" });
    expect(counting("v1.2.3 · 2 uses", 2)).toEqual({ before: "v1.2.3 · ", number: 2, after: " uses" });
    expect(counting("Installed 5.", 5)).toEqual({ before: "Installed ", number: 5, after: "." });
    expect(counting("5, 6 and 7", 6)).toEqual({ before: "5, ", number: 6, after: " and 7" });
    expect(counting("1.5 GB", 5)).toEqual({ before: "1.5 GB", after: "" });
  });

  it("is all words where it does not say the number, or the number is none that can be counted", () => {
    expect(counting("the folder is not there", 3)).toEqual({ before: "the folder is not there", after: "" });
    expect(counting("3 missing", 2)).toEqual({ before: "3 missing", after: "" });
    for (const n of [-1, 2.5, NaN, Infinity]) expect(counting("2 missing", n).number, String(n)).toBeUndefined();
    // A number that is none of a count is not looked for in the text, even where the text has it: it is no pattern either.
    expect(counting("2.5 missing", 2.5)).toEqual({ before: "2.5 missing", after: "" });
    expect(counting("-1 missing", -1)).toEqual({ before: "-1 missing", after: "" });
    expect(counting("2x5 missing", 2.5)).toEqual({ before: "2x5 missing", after: "" });
  });

  // The pages count with the messages of the catalog, which put the number where each language does, and say one with no {n} in it.
  const says: [string, (n: number) => string][] = [
    ["the plugins and the versions to download", (n) => tn("oneVersion", "nVersions", n)],
    ["the versions of a plugin that is listed", (n) => tf("nVersions", { n })],
    ["the tab of the versions", (n) => tf("versionsTab", { n })],
    ["the tools that a project misses", (n) => tf("nMissing", { n })],
  ];

  for (const lang of ["en", "zh"] as Lang[]) {
    for (const [what, text] of says) {
      it(`has its number in the words of ${what}, in ${lang === "en" ? "English" : "Chinese"}, for any count: its pieces are the text whole`, () => {
        setLang(lang);
        for (const n of [0, 1, 2, 9, 10, 11, 21, 99, 100, 101, 1234]) {
          const said = text(n);
          const pieces = counting(said, n);
          expect(pieces.number, said).toBe(n);
          expect(pieces.before + pieces.number + pieces.after, said).toBe(said);
        }
      });
    }
  }
});

// ---------------------------------------------------------------------------------------------------------------------
// The markup

describe("the markup of a count", () => {
  it("says the words whole in a text that is not seen, and has the number rolled among the words that are seen, which assistive technology does not see", () => {
    expect(drawn(countedText("12 versions", 12))).toBe(
      '<span class="countspoken">12 versions</span><span aria-hidden="true"><span class="countnum" 12></span> versions</span>',
    );
    expect(drawn(countedText("Versions (3)", 3))).toBe('<span class="countspoken">Versions (3)</span><span aria-hidden="true">Versions (<span class="countnum" 3></span>)</span>');
  });

  it("has the number of the counter be the one that the words say, as a text", () => {
    expect(numbersIn(countedText("12 versions", 12))).toEqual(["12"]);
    expect(numbersIn(countedText("缺 3 个版本", 3))).toEqual(["3"]);
    expect(numbersIn(countedText("1 version", 1))).toEqual(["1"]);
  });

  it("has no counter where the words do not say the number: they are all words, and still whole", () => {
    expect(numbersIn(countedText("the folder is not there", 3))).toEqual([]);
    expect(drawn(countedText("the folder is not there", 3))).toBe('<span class="countspoken">the folder is not there</span><span aria-hidden="true">the folder is not there</span>');
  });

  it("is the same template for any count, so that the page keeps its elements and a number that changes rolls instead of coming new", () => {
    const [one, many, tab] = [countedText("1 version", 1), countedText("2 versions", 2), countedText("Versions (12)", 12)];
    expect(many.strings).toBe(one.strings);
    expect(many.strings).toBe(tab.strings);
    // The element of the counter is the same one in each, as the words round it come and go.
    const counter = (result: TemplateResult) => (result.values[2] as TemplateResult).strings;
    expect(counter(many)).toBe(counter(one));
    expect(counter(tab)).toBe(counter(one));
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The number that rolls

describe("a count that changes", () => {
  let counters: Counters;
  const show = (text: string, n: number) => counters.draw(countedText(text, n));

  beforeEach(() => {
    counters = new Counters();
  });

  it("shows its number at once where it is new, and holds it whole for assistive technology", () => {
    const [host] = show("12 versions", 12);
    expect(shownOf(host)).toBe("12");
    expect(spokenOf(host)).toBe("12");
    expect(rolls(host)).toBe(false);
    expect(host.animations).toHaveLength(0);
  });

  it("rolls the places that change and leaves the others: from 12 to 13 the 2 goes out and the 3 comes in, and the 1 stays", () => {
    const [host] = show("12 versions", 12);
    show("13 versions", 13);
    expect(spokenOf(host)).toBe("13");
    expect(placesOf(host)).toEqual([
      { digit: "1", rolling: false, going: "" },
      { digit: "3", rolling: true, going: "2" },
    ]);
    settle(host);
    expect(placesOf(host)).toEqual([
      { digit: "1", rolling: false, going: "" },
      { digit: "3", rolling: false, going: "" },
    ]);
  });

  it("rolls both places of a number that changes in both, the right one first", () => {
    const [host] = show("19 versions", 19);
    show("20 versions", 20);
    expect(placesOf(host).map((place) => place.rolling)).toEqual([true, true]);
    const delays = host.children[1].children.map((cell) => Math.min(...cell.children.flatMap((glyph) => glyph.animations.map((animation) => Number(animation.options.delay)))));
    expect(delays[1]).toBeLessThan(delays[0]);
  });

  it("rolls a number that gains a place, and one that loses it", () => {
    const [host] = show("9 versions", 9);
    show("10 versions", 10);
    expect(spokenOf(host)).toBe("10");
    expect(host.children[1].children).toHaveLength(2);
    expect(rolls(host)).toBe(true);
    settle(host);
    expect(shownOf(host)).toBe("10");
    show("9 versions", 9);
    expect(spokenOf(host)).toBe("9");
    settle(host);
    expect(shownOf(host)).toBe("9");
    expect(host.children[1].children).toHaveLength(1);
  });

  it("plays nothing for a number that stays, however often the page is drawn", () => {
    const [host] = show("12 versions", 12);
    show("12 versions", 12);
    show("12 versions", 12);
    expect(host.animations).toHaveLength(0);
    expect(host.children[1].children.every((cell) => cell.children.every((glyph) => glyph.animations.length === 0))).toBe(true);
    // The words are another matter for the number: it stays where the count does, in the other language too.
    setLang("zh");
    show("12 个版本", 12);
    expect(rolls(host)).toBe(false);
    expect(spokenOf(host)).toBe("12");
  });

  it("keeps the same element for the number as the words round it change: one version, then two", () => {
    const [host] = show(tn("oneVersion", "nVersions", 1), 1);
    const [next] = show(tn("oneVersion", "nVersions", 2), 2);
    expect(next).toBe(host);
    expect(placesOf(host)).toEqual([{ digit: "2", rolling: true, going: "1" }]);
    expect(spokenOf(host)).toBe("2");
  });

  it("is a new element, which shows its number at once, where the words had none to roll", () => {
    expect(show("the folder is not there", 3)).toHaveLength(0);
    const [host] = show("3 missing", 3);
    expect(shownOf(host)).toBe("3");
    expect(host.animations).toHaveLength(0);
  });

  it("is in place at once for a person who asks for less motion, with nothing that plays", () => {
    const [host] = show("12 versions", 12);
    reduce(true);
    show("13 versions", 13);
    expect(spokenOf(host)).toBe("13");
    expect(shownOf(host)).toBe("13");
    expect(rolls(host)).toBe(false);
    expect(host.children[1].children.every((cell) => cell.children.every((glyph) => glyph.animations.length === 0))).toBe(true);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The style sheet

describe("the style sheet of the counts", () => {
  const of = (selector: string) => declarations(cssRules(), selector);

  it("keeps the words that assistive technology reads out of the flow and out of the census: no room, clipped, transparent, and not hidden from it", () => {
    expect(of(".countspoken")).toMatchObject({ position: "absolute", width: "1px", height: "1px", overflow: "hidden", "clip-path": "inset(50%)", "white-space": "nowrap", opacity: "0" });
    // What is not shown (display, visibility) is not read either: it stays where it is, transparent.
    expect(of(".countspoken")).not.toHaveProperty("display");
    expect(of(".countspoken")).not.toHaveProperty("visibility");
  });

  it("has the number in a box of its own, whose digits are of one width, and which moves nothing by itself", () => {
    const number = of(".countnum");
    expect(number).toMatchObject({ display: "inline-block", "font-variant-numeric": "tabular-nums" });
    // The roll is the script's, on the transform and the opacity of the digits: the style sheet has none for the counts.
    for (const selector of [".countnum", ".countspoken"]) {
      expect(of(selector).animation, selector).toBeUndefined();
      expect(of(selector).transition, selector).toBeUndefined();
    }
  });

  // The census of the web interface (shared/tooling/internal/webheap/audit.js) read the text of the number that the counter holds, a pixel wide and
  // clipped, as a word, and as a text that is cut where it is in a button (a row of the toolchain, a tab): it is transparent, as the words said whole are.
  it("makes the text that the counter holds its number in transparent, and that text only: the digits that are seen are not", () => {
    expect(of(".countnum>span:not([aria-hidden])")).toMatchObject({ opacity: "0" });
    const [host] = new Counters().draw(countedText("12 versions", 12));
    // What the selector hits: the first span of the counter, which has no aria-hidden; the digits, which it has, are the other.
    expect(host.children[0].attributes.has("aria-hidden")).toBe(false);
    expect(host.children[0].textContent).toBe("12");
    expect(host.children[1].attributes.get("aria-hidden")).toBe("true");
    expect(host.children).toHaveLength(2);
  });

  // A number that loses a place (12 to 3) has the place that goes first in its box of digits, with no glyph in the flow of its own while it rolls, and the browser takes
  // the baseline of the box from the bottom edge of that place: in Chrome the number stood 7 px higher than its words, and they 7 px lower, for as long as it rolled
  // (the count of the download page, narrowed). The box stands on the top of its line, which is as tall as it is, and no baseline is asked of it.
  it("has the box of the digits stand on the top of its line, and not on its baseline, which a place that goes would move", () => {
    expect(of(".countnum>[aria-hidden]")).toMatchObject({ "vertical-align": "top" });
    // What the selector hits: the box of the digits, which has aria-hidden, and not the text that the counter holds its number in, which has none.
    const [host] = new Counters().draw(countedText("12 versions", 12));
    expect(host.children[1].attributes.get("aria-hidden")).toBe("true");
    expect(host.children[0].attributes.has("aria-hidden")).toBe(false);
    // The host stays an inline box of its own, on the baseline of the words round it, which is the baseline of the line that the box of digits stands in.
    expect(of(".countnum")).toMatchObject({ display: "inline-block" });
    expect(of(".countnum")["vertical-align"]).toBeUndefined();
  });

  it("is the same box as the counter of the dock has, so that the counts of the pages and of the dock are drawn alike", () => {
    const dock = declarations(cssRules(readFileSync(new URL("./tasks.css", import.meta.url), "utf8")), ".dockcount");
    expect(of(".countnum")).toEqual(dock);
    const spoken = declarations(cssRules(readFileSync(new URL("./tasks.css", import.meta.url), "utf8")), ".dockspoken");
    expect(of(".countspoken")).toEqual(spoken);
    // And its box of digits stands on the top of its line, as that of the pages does, so that a place that goes moves no word of the dock.
    const digits = declarations(cssRules(readFileSync(new URL("./tasks.css", import.meta.url), "utf8")), ".dockcount>[aria-hidden]");
    expect(digits).toMatchObject({ "vertical-align": "top" });
    expect(of(".countnum>[aria-hidden]")).toEqual(digits);
  });
});
