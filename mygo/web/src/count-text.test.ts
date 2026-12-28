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
import { Counters, expectInPlaceAtOnce, expectRollFrameByFrame, numbersIn, placesOf, rolls, settle, shownOf, spokenOf } from "./count-fake";
import { at, type FakeNode } from "./motion-fake";
import { ROLL_STEP } from "./motion";
import { counting, countedText } from "./count-text";
import { drawn } from "./fake-page";
import { type Lang, setLang, tf, tn } from "./i18n";
import { cssRules, declarations } from "./style-sheet";
import { chip } from "./ui";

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
    expect(counting(text, n)).toEqual({ before, number: String(n), after });
  });

  it("takes the number whole, and not a part of a longer one", () => {
    expect(counting("Versions (112)", 12)).toEqual({ before: "Versions (112)", after: "" });
    expect(counting("Versions (21)", 1)).toEqual({ before: "Versions (21)", after: "" });
    // Nor the start of one: the 12 of 120 and the 1 of 10 are no count of 12 and of 1.
    expect(counting("120 versions", 12)).toEqual({ before: "120 versions", after: "" });
    expect(counting("Versions (10)", 1)).toEqual({ before: "Versions (10)", after: "" });
    // The one that is the number is found where the longer ones are not.
    expect(counting("Versions (112) of 12", 12)).toEqual({ before: "Versions (112) of ", number: "12", after: "" });
  });

  // A point or a comma between digits goes on a number (the desktop cuts its lines the same way: kit.SplitAtNumber).
  it("is not cut at a digit of a number with a point or a comma in it, and is where a sentence ends in the number", () => {
    expect(counting("1.5 GB in 5 versions", 5)).toEqual({ before: "1.5 GB in ", number: "5", after: " versions" });
    expect(counting("1,500 files, 500 new", 500)).toEqual({ before: "1,500 files, ", number: "500", after: " new" });
    expect(counting("v1.2.3 · 2 uses", 2)).toEqual({ before: "v1.2.3 · ", number: "2", after: " uses" });
    expect(counting("Installed 5.", 5)).toEqual({ before: "Installed ", number: "5", after: "." });
    expect(counting("5, 6 and 7", 6)).toEqual({ before: "5, ", number: "6", after: " and 7" });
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

  // The number of a thousand and more is the whole of what the text writes for it, with the separators of its groups of three digits, and it is cut
  // from the text as the desktop cuts it: these are the cases of kit.SplitNumber (mygo/ui/kit/counted_sep_test.go), each held to the same cut here.
  it.each<[text: string, n: number, before: string, number: string, after: string, ok: boolean]>([
    // What the formatter of the applications writes, in English and in Chinese, and what other languages write.
    ["Versions (1,234)", 1234, "Versions (", "1,234", ")", true],
    ["1,234 versions", 1234, "", "1,234", " versions", true],
    ["版本（1,234）", 1234, "版本（", "1,234", "）", true],
    ["1,234 个版本", 1234, "", "1,234", " 个版本", true],
    ["New · 12", 12, "New · ", "12", "", true],
    ["New · 1,234,567", 1234567, "New · ", "1,234,567", "", true],
    ["1,000 versions", 1000, "", "1,000", " versions", true],
    ["999 versions", 999, "", "999", " versions", true],
    ["1.234 Versionen", 1234, "", "1.234", " Versionen", true],
    ["1\u202f234 versions", 1234, "", "1\u202f234", " versions", true],
    ["1\u00a0234 версии", 1234, "", "1\u00a0234", " версии", true],
    ["1234 versions", 1234, "", "1234", " versions", true],
    ["Installed 1,234.", 1234, "Installed ", "1,234", ".", true],
    ["1,234, 5,678", 5678, "1,234, ", "5,678", "", true],
    ["1,234, 5,678", 1234, "", "1,234", ", 5,678", true],
    // A group of digits of a number is no number of its own, nor is a part of a number with separators.
    ["1,234 versions", 234, "", "", "", false],
    ["1,234 versions", 1, "", "", "", false],
    ["1,234 versions", 34, "", "", "", false],
    ["1,234 versions", 123, "", "", "", false],
    ["1,234,567 files", 1234, "", "", "", false],
    ["1,234,567 files", 567, "", "", "", false],
    // A number that goes on as a number does is no count: a size, a version, a decimal.
    ["1.5 GB", 15, "", "", "", false],
    ["1,234.5 MB", 1234, "", "", "", false],
    ["1,234.567", 1234567, "", "", "", false],
    ["v1.2.3", 123, "", "", "", false],
    ["v1.2.3 used 123 times", 123, "v1.2.3 used ", "123", " times", true],
    // Groups of another size, or another separator in the same number, or a space that breaks, are no groups of a number.
    ["1,23 files", 123, "", "", "", false],
    ["12,34 files", 1234, "", "", "", false],
    ["1,2345 files", 12345, "", "", "", false],
    ["1234,567 files", 1234567, "", "", "", false],
    ["1,234 567 files", 1234567, "", "", "", false],
    ["12 345 files", 12345, "", "", "", false],
    ["12 345 files", 345, "12 ", "345", " files", true],
    ["0,123 files", 123, "", "", "", false],
    // A group of two digits among the groups is no group of three either, where the last has three, as the lakhs of one country are written.
    ["1,23,456 files", 123456, "", "", "", false],
    ["12,34,567 files", 1234567, "", "", "", false],
    // And what was a number before is one still.
    ["3 versions", 3, "", "3", " versions", true],
    ["12 files", 2, "", "", "", false],
    ["No version installed", 0, "", "", "", false],
    ["3 versions", -1, "", "", "", false],
  ])("is cut as the desktop cuts it, with the separators in the number: %s for %i", (text, n, before, number, after, ok) => {
    expect(counting(text, n)).toEqual(ok ? { before, number, after } : { before: text, after: "" });
  });

  // A text that writes the count in more than one number cannot say which of them is the count, as where the name of a source or of a plugin
  // holds its digits (`jdk21 (21)`): it has none, and the line is all words until it writes the count once (the cases of kit.SplitNumber,
  // mygo/ui/kit/counted_twice_test.go).
  it.each<[text: string, n: number]>([
    ["jdk21 (21)", 21],
    ["Node 22 22", 22],
    ["Install 22 (22)", 22],
    ["jdk21 21", 21],
    ["jdk21 (21) · 21", 21],
    ["x3 (3)", 3],
    ["v1 (1)", 1],
    ["节点21（21）", 21],
    ["21 个，共 21 个", 21],
    ["2 of 2 ready", 2],
    ["21, 21", 21],
    ["1,234 of 1,234", 1234],
  ])("has no number where it writes the count more than once: %s for %i", (text, n) => {
    expect(counting(text, n)).toEqual({ before: text, after: "" });
  });

  it.each<[text: string, n: number, before: string, number: string, after: string]>([
    ["jdk21 (3)", 3, "jdk21 (", "3", ")"],
    ["jdk21 (22)", 22, "jdk21 (", "22", ")"],
    ["jdk21 (211)", 211, "jdk21 (", "211", ")"],
    ["jdk21 (1,234)", 1234, "jdk21 (", "1,234", ")"],
    ["Node 22 23", 23, "Node 22 ", "23", ""],
    ["节点21（3）", 3, "节点21（", "3", "）"],
    ["007 (7)", 7, "007 (", "7", ")"],
    ["2 of 3 ready", 2, "", "2", " of 3 ready"],
    ["2 of 3 ready", 3, "2 of ", "3", " ready"],
    ["1,234 of 5", 1234, "", "1,234", " of 5"],
    // A version is no number that writes the count, so it is no second one: the digits of `22.21.0` go on.
    ["nodejs 22.21.0 (22)", 22, "nodejs 22.21.0 (", "22", ")"],
    ["22 · nodejs 22.21.0", 22, "", "22", " · nodejs 22.21.0"],
  ])("has the number that writes the count where it is the only one that does, wherever it stands: %s for %i", (text, n, before, number, after) => {
    expect(counting(text, n)).toEqual({ before, number, after });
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
        for (const n of [0, 1, 2, 9, 10, 11, 21, 99, 100, 101, 999, 1000, 1234, 12345, 123456, 1234567]) {
          const said = text(n);
          const pieces = counting(said, n);
          // The number is the one that the words write for it, the digits of a thousand and more in groups of three with a comma between them.
          expect(pieces.number, said).toBe(n.toLocaleString("en-US"));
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

  // A name that holds digits writes the count twice at one count only: the line is all words there, and the number is there at once at the
  // next count, with nothing that rolls into it, as where the words had none to roll from.
  it("is all words at the count that a name of the line holds too, and has its number at once at the next", () => {
    const [host] = show("jdk21 (20)", 20);
    expect(shownOf(host)).toBe("20");
    expect(show("jdk21 (21)", 21)).toHaveLength(0);
    const [next] = show("jdk21 (22)", 22);
    expect(next).not.toBe(host);
    expect(shownOf(next)).toBe("22");
    expect(spokenOf(next)).toBe("22");
    expect(rolls(next)).toBe(false);
    expect(next.animations).toHaveLength(0);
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
// The roll, frame after frame

// Each of the places that rolls in the pages of the web interface is held to this one roll (count-fake.ts: expectRollFrameByFrame), a frame at a time
// of a screen of 60 Hz: the places that change set off a step apart from the right, the digits move and fade as the fast springs have them, and the
// number that was asked for is there, and nothing runs, when the roll has been.
describe("the roll of a count, frame after frame", () => {
  let counters: Counters;
  const show = (text: string, n: number) => counters.draw(countedText(text, n));

  beforeEach(() => {
    counters = new Counters();
  });

  it.each<[from: number, to: number]>([
    [12, 13],
    [3, 2],
    [19, 20],
    [9, 10],
    [10, 9],
    [99, 100],
    [100, 99],
    [1, 12],
  ])("goes from %i to %i a place at a time, the places that change from the right, and rests with the new number", (from, to) => {
    const [host] = show(`${from} versions`, from);
    show(`${to} versions`, to);
    expectRollFrameByFrame(host, String(from), String(to));
  });

  it("goes the same way in Chinese, where the words come before the number", () => {
    setLang("zh");
    const [host] = show("缺 3 个版本", 3);
    show("缺 2 个版本", 2);
    expectRollFrameByFrame(host, "3", "2");
  });

  it("is in place at once, with nothing that plays, for a person who asks for less motion", () => {
    const [host] = show("12 versions", 12);
    reduce(true);
    show("13 versions", 13);
    expectInPlaceAtOnce(host, "13");
    show("9 versions", 9);
    expectInPlaceAtOnce(host, "9");
  });

  it("is a roll that comes to rest where it went, and plays no frame and sets no timer: the guard of every test of this file", () => {
    const [host] = show("19 versions", 19);
    show("20 versions", 20);
    expectRollFrameByFrame(host, "19", "20");
    expect(frames).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// A count of a thousand and more

// The number that a line says is the whole of what it writes for it, with the separators of its groups of digits (`1,234 versions`, `1,234 个版本`,
// as the desktop and the phone say it), and it rolls place by place from the right as one without them does: the places that do not change stay
// where they are, the separators among them, and a separator comes with the digit of the thousand that it belongs to, and goes with it
// (kit.Counter: mygo/ui/kit/counter.go; its cases are those of counted_sep_test.go).
describe("a count of a thousand and more", () => {
  let counters: Counters;
  const WRITTEN = (n: number): string => n.toLocaleString("en-US");

  beforeEach(() => {
    counters = new Counters();
  });

  /** What each language says for a count, as the pages say it. */
  const says: [Lang, string, (n: number) => string][] = [
    ["en", "English", (n) => tn("oneVersion", "nVersions", n)],
    ["zh", "Chinese", (n) => tn("oneVersion", "nVersions", n)],
  ];

  const show = (text: string, n: number): FakeNode[] => counters.draw(countedText(text, n));

  /** What a person sees of a count at rest: the words before its number, the digits that the counter shows, and the words after it. */
  function seen(host: FakeNode, text: string, n: number): string {
    const made = /<span aria-hidden="true">(.*)<span class="countnum"[^>]*><\/span>(.*)<\/span>$/.exec(drawn(countedText(text, n)));
    expect(made, text).not.toBeNull();
    return made![1] + shownOf(host) + made![2];
  }

  it("is the number as it is written, in the words that say it, and nothing else", () => {
    for (const [lang, , say] of says) {
      setLang(lang);
      for (const n of [12, 999, 1000, 1234, 12345, 1234567]) {
        const text = say(n);
        expect(numbersIn(countedText(text, n)), text).toEqual([WRITTEN(n)]);
        expect(drawn(countedText(text, n)), text).toContain(`<span class="countspoken">${text}</span>`);
      }
    }
  });

  for (const [lang, language, say] of says) {
    it(`rolls from 12 to 1,234, to 999, to 1,000 and back to 12 in ${language}, each roll frame after frame, with the whole line spoken at once and the plain line at rest`, () => {
      setLang(lang);
      const [host] = show(say(12), 12);
      expect(seen(host, say(12), 12)).toBe(say(12));
      let from = 12;
      for (const to of [1234, 999, 1000, 12]) {
        show(say(to), to);
        // The number that was asked for is said whole at once, and its digits roll to it: from the right, the way that the number goes.
        expectRollFrameByFrame(host, WRITTEN(from), WRITTEN(to));
        // At rest the line that is drawn is the line that the text says, to the letter, and the counter has a place for each character of the number.
        expect(seen(host, say(to), to), `the line at rest after ${to}`).toBe(say(to));
        expect(host.children[1].children, `the places of ${WRITTEN(to)}`).toHaveLength(WRITTEN(to).length);
        expect(spokenOf(host)).toBe(WRITTEN(to));
        from = to;
      }
    });

    it(`is in place at once in ${language}, with nothing that plays, for a person who asks for less motion`, () => {
      setLang(lang);
      const [host] = show(say(12), 12);
      reduce(true);
      for (const to of [1234, 999, 1000, 12]) {
        show(say(to), to);
        expectInPlaceAtOnce(host, WRITTEN(to));
        expect(seen(host, say(to), to)).toBe(say(to));
      }
    });
  }

  // The places that do not change stay as they are, and a separator is one of them: no animation is played in it.
  it.each<[from: number, to: number, rolling: boolean[]]>([
    [1234, 1235, [false, false, false, false, true]],
    [1234, 5234, [true, false, false, false, false]],
    [1234, 1299, [false, false, false, true, true]],
    [1234567, 1234568, [false, false, false, false, false, false, false, false, true]],
    [1234567, 1244567, [false, false, false, true, false, false, false, false, false]],
  ])("rolls the places of %i that change when it goes to %i, and leaves the separators where they are", (from, to, rolling) => {
    const [host] = show(`${WRITTEN(from)} versions`, from);
    show(`${WRITTEN(to)} versions`, to);
    expect(placesOf(host).map((place) => place.rolling)).toEqual(rolling);
    // The separators are among those that stay, and are what they were.
    const places = placesOf(host);
    WRITTEN(to).split("").forEach((char, place) => {
      if (char === ",") expect(places[place], `the separator at ${place}`).toEqual({ digit: ",", rolling: false, going: "" });
    });
    expectRollFrameByFrame(host, WRITTEN(from), WRITTEN(to));
  });

  it("brings a separator in with the digit of the thousand that it belongs to, in its place, and the digits that come in are in the order of the number", () => {
    const [host] = show("999 versions", 999);
    show("1,000 versions", 1000);
    // The two places that the number gains are to the left of its others, the thousand and its separator, in that order.
    expect(placesOf(host).map((place) => place.digit)).toEqual(["1", ",", "0", "0", "0"]);
    expect(placesOf(host).map((place) => place.going)).toEqual(["", "", "9", "9", "9"]);
    const [thousand, comma] = host.children[1].children;
    // Each comes in from below and clear, the separator after the digits to its right and before the digit of the thousand, a step apart from the right.
    const [one, separator] = [thousand.children[0].animations[0], comma.children[0].animations[0]];
    expect([one.options.delay, separator.options.delay]).toEqual([4 * ROLL_STEP, 3 * ROLL_STEP]);
    for (const animation of [one, separator]) expect([at(animation, "opacity", 0), at(animation, "transform", 0, 0)]).toEqual([0, 100]);
    for (const animation of [one, separator]) expect([at(animation, "opacity", animation.options.duration as number), at(animation, "transform", animation.options.duration as number)]).toEqual([1, 0]);
    // It has the place that it needs in the flow from the start of the roll, as the glyph that comes is in it.
    expect(comma.children.map((glyph) => glyph.style.position)).toEqual([undefined]);
    settle(host);
    expect(shownOf(host)).toBe("1,000");
    expect(host.children[1].children.map((cell) => cell.style.overflow)).toEqual(["", "", "", "", ""]);
  });

  it("takes a separator away with the digit of the thousand that it belongs to, and keeps the room that it has until it has gone", () => {
    const [host] = show("1,000 versions", 1000);
    show("999 versions", 999);
    expect(spokenOf(host)).toBe("999");
    const cells = host.children[1].children;
    expect(placesOf(host).map((place) => place.digit)).toEqual(["", "", "9", "9", "9"]);
    expect(placesOf(host).map((place) => place.going)).toEqual(["1", ",", "0", "0", "0"]);
    const comma = cells[1];
    // The comma is drawn at the start, and clear at the end; and it is in the flow of its place, which has no width of its own, so that the place keeps
    // the width of the comma for as long as it rolls and the line round it does not move before its digits have.
    const [leaving] = comma.children[0].animations;
    expect([at(leaving, "opacity", 0), at(leaving, "opacity", leaving.options.duration as number)]).toEqual([1, 0]);
    expect([comma.children[0].style.position, comma.style.width, comma.style.overflow]).toEqual([undefined, "", "hidden"]);
    // Where the place of a digit that goes holds its own width.
    expect([cells[0].children[0].style.position, cells[0].style.width]).toEqual([undefined, "1ch"]);
    settle(host);
    expect(shownOf(host)).toBe("999");
    expect(host.children[1].children).toHaveLength(3);
  });

  it("goes on from what shows where the number changes while it rolls over a thousand, and rests as the words say it", () => {
    const [host] = show("999 versions", 999);
    show("1,000 versions", 1000);
    // The roll is cut across by another, the other way: each place is at the character that it is nearer to, and the number that was asked for is the one that shows.
    show("999 versions", 999);
    expect(spokenOf(host)).toBe("999");
    settle(host);
    expect(shownOf(host)).toBe("999");
    expect(host.children[1].children).toHaveLength(3);
    expect(seen(host, "999 versions", 999)).toBe("999 versions");
  });

  it("is written so by the chip that says how many it leaves, whole for assistive technology and in the number that rolls", () => {
    const chipcount = (count: number) => /<span class="chipcount">(.*?)<\/span><\/button>/.exec(drawn(chip({ label: "nvm", count, pressed: false, onClick: () => undefined })))?.[1];
    const said = (written: string) => `<span class="countspoken">${written}</span><span aria-hidden="true"><span class="countnum" ${written}></span></span>`;
    for (const [count, written] of [[2, "2"], [999, "999"], [1000, "1,000"], [1234, "1,234"], [1234567, "1,234,567"]] as const) expect(chipcount(count), written).toBe(said(written));
  });

  it("is the words of the number that are said whole, in a text that is not seen, and the pieces of them that are seen are hidden from assistive technology", () => {
    expect(drawn(countedText("1,234 versions", 1234))).toBe('<span class="countspoken">1,234 versions</span><span aria-hidden="true"><span class="countnum" 1,234></span> versions</span>');
    setLang("zh");
    expect(drawn(countedText("版本（1,234）", 1234))).toBe('<span class="countspoken">版本（1,234）</span><span aria-hidden="true">版本（<span class="countnum" 1,234></span>）</span>');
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
