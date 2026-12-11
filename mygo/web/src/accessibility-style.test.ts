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

import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { cssRules, declarations } from "./style-sheet";

// The style sheet and what a person who cannot rely on its colours sees (docs/en/dev/ui-spec.md#accessibility): the boundary of a
// field, which WCAG 1.4.11 asks 3:1 of, and the page where the system forces its own colours. The sheet is read as text, as there is
// no browser here to draw it; the pictures of a browser are what the rules are checked against by hand.

const source = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
const rules = cssRules(source);
const FORCED = "@media (forced-colors:active)";
const of = (selector: string, media = "") => declarations(rules, selector, media);

/** The colours of a scheme by the name of the role, from the custom properties of the sheet. */
function scheme(name: "light" | "dark"): Record<string, string> {
  const block = new RegExp(`:root\\[data-theme=${name}\\]\\s*\\{([^}]*)\\}`).exec(source)?.[1] ?? "";
  return Object.fromEntries([...block.matchAll(/--m3-([a-z0-9-]+):\s*(#[0-9a-f]{6})/gi)].map((found) => [found[1], found[2]]));
}

// WCAG 2: the relative luminance of a colour, and the contrast of two.
const channel = (value: number) => ((value /= 255) <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4);
function luminance(hex: string): number {
  const n = parseInt(hex.slice(1), 16);
  return 0.2126 * channel(n >> 16) + 0.7152 * channel((n >> 8) & 255) + 0.0722 * channel(n & 255);
}
function contrast(a: string, b: string): number {
  const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (light + 0.05) / (dark + 0.05);
}

/** The role that a value of a style takes its colour from: `var(--m3-outline)` is `outline`. */
const roleOf = (value: string | undefined) => /var\(--m3-([a-z0-9-]+)\)/.exec(value ?? "")?.[1] ?? "";

describe("the border of a field", () => {
  // The fill of a field is hardly lighter or darker than the page (1.2 in the light, 1.5 in the dark), so the border is what tells
  // where the field is. It was the variant of the outline, 1.6 and 2.0 against the page.
  it("is 3:1 against the page and against the fill, in the light and in the dark", () => {
    for (const field of ["input", "select", "textarea"]) {
      const style = of(field);
      const border = roleOf(style.border);
      const fill = roleOf(style.background);
      expect(border, field).not.toBe("");
      for (const name of ["light", "dark"] as const) {
        const colours = scheme(name);
        expect(contrast(colours[border], colours.surface), `${field} on the page, ${name}`).toBeGreaterThanOrEqual(3);
        expect(contrast(colours[border], colours[fill]), `${field} on its fill, ${name}`).toBeGreaterThanOrEqual(3);
      }
    }
  });

  // So that the test above measures what WCAG measures: the numbers of the audit, for the tokens that it named.
  it("is measured as WCAG measures contrast", () => {
    expect(contrast("#000000", "#ffffff")).toBeCloseTo(21, 5);
    expect(contrast("#837469", "#fff8f5")).toBeCloseTo(4.28, 1);
    expect(contrast("#9e8e82", "#19120c")).toBeCloseTo(5.86, 1);
    expect(contrast("#d6c3b6", "#fff8f5")).toBeCloseTo(1.62, 1);
    expect(contrast("#51443b", "#19120c")).toBeCloseTo(1.98, 1);
  });
});

describe("the page in forced colours", () => {
  const forced = (selector: string) => of(selector, FORCED);
  // What a colour is where the block says nothing of it: the system puts its colour of the page in the place of the colour of the
  // sheet, which is Canvas for a fill and ButtonText for a line.
  const fill = (selector: string) => forced(selector).background ?? "Canvas";

  // Windows High Contrast put its own colours in the place of those of the page: the track and the thumb of every switch were
  // rgb(255, 255, 255) with no check on it, so that a switch that opens the computer to the network read as one that does not.
  it("draws a switch that is on and one that is off differently, and a thumb that is not its track", () => {
    const off = { track: fill(".switch"), thumb: fill(".switch::after") };
    const on = { track: fill('.switch[aria-checked="true"]'), thumb: fill('.switch[aria-checked="true"]::after') };
    expect(off.thumb).not.toBe(off.track);
    expect(on.thumb).not.toBe(on.track);
    expect(on.track).not.toBe(off.track);
    // The check mark is on the thumb of the switch that is on.
    expect(fill(".switch::before")).not.toBe(on.thumb);
    expect(on).toEqual({ track: "Highlight", thumb: "HighlightText" });
  });

  it("keeps the thumb in its colour while the pointer is over it", () => {
    expect(fill(".switch:hover::after")).toBe(fill(".switch::after"));
    expect(fill('.switch[aria-checked="true"]:hover::after')).toBe(fill('.switch[aria-checked="true"]::after'));
  });

  // The choice that was made had the colour of the fill, and so looked like the others: Map and List, System, English and Chinese,
  // the filters of a list.
  it("draws the segment that is pressed in the colours of what is selected, and the others not", () => {
    const pressed = ['.seg button[aria-pressed="true"]', '.seg button[aria-selected="true"]', '.connected button[aria-pressed="true"]'];
    for (const selector of pressed) {
      expect(forced(selector), selector).toMatchObject({ background: "Highlight", color: "HighlightText" });
      expect(forced(selector + ":hover"), selector).toMatchObject({ background: "Highlight" });
      // The system would draw a box of the colour of the page behind its text, over the Highlight.
      expect(forced(selector)["forced-color-adjust"], selector).toBe("none");
    }
    expect(forced(".seg button").background).toBeUndefined();
    expect(forced(".seg button")["forced-color-adjust"]).toBeUndefined();
  });

  it("gives a button, a segment, an icon button and the bar of a search an edge, which the fill that was its shape no longer gives", () => {
    for (const selector of [".btn", ".iconbtn", ".seg button", ".connected button", ".search"]) {
      expect(forced(selector).border, selector).toBe("1px solid ButtonText");
    }
  });

  // A loading indicator is a shape of one fill: in forced colours a page that was being read was an empty one.
  it("draws a loading indicator, and the dot of an environment that is ready, in a colour of the system", () => {
    for (const selector of [".loader .blob", ".health.good"]) {
      expect(of(selector).background, selector).toBeDefined();
      expect(forced(selector).background, selector).toBe("CanvasText");
    }
  });

  // What was chosen in a list or a menu was told by its fill alone: the row whose details were shown beside its list read as the
  // others.
  it("draws a bar of Highlight at the start of the row chosen of a list, and of the entry chosen of a menu", () => {
    const chosen = ['.list .item[aria-current="true"]', ".list .item.linkrow.selected", ".envlist .envitem.chosen", ".menu button[aria-checked=true]"];
    for (const selector of chosen) {
      // Each of them is marked by a fill.
      expect(of(selector).background, selector).toBeDefined();
      expect(forced(selector)["border-inline-start"], selector).toBe("4px solid Highlight");
      // No ring: that is where the focus is, which these leave alone.
      expect(forced(selector).border, selector).toBeUndefined();
      expect(forced(selector).outline, selector).toBeUndefined();
    }
    // The bar takes its room from the padding, so that nothing moves as another is chosen.
    expect(of(".list .item").padding).toBe("var(--pad-y) var(--pad-x)");
    expect(forced(".list .item.linkrow.selected")["padding-inline-start"]).toBe("calc(var(--pad-x) - 4px)");
    // An environment is chosen by the button of its row, which has the padding.
    expect(of(".envpick").padding).toBe("12px 4px 12px 16px");
    expect(forced(".envlist .envitem.chosen .envpick")["padding-inline-start"]).toBe("12px");
    expect(of(".menu button").padding).toBe("10px 16px");
    expect(forced(".menu button[aria-checked=true]")["padding-inline-start"]).toBe("12px");
    // A menu cuts off what is outside its entries as it scrolls, the ring of their focus among it.
    expect(forced(".menu button:focus-visible")["outline-offset"]).toBe("-2px");
  });

  // What the block says is said in the colours of the system, which the person's theme decides: a colour of the page in it would
  // be forced away, or would stay and not follow the theme.
  it("says every colour in a colour of the system", () => {
    const colours = /^(Canvas|CanvasText|ButtonFace|ButtonText|Highlight|HighlightText|LinkText|GrayText|transparent|currentColor|none)$/;
    const said = rules
      .filter((rule) => rule.media === FORCED)
      .flatMap((rule) => rule.declarations)
      .filter(([property]) => /color|background|border|outline/.test(property) && property !== "forced-color-adjust");
    expect(said.length).toBeGreaterThan(10);
    for (const [property, value] of said) {
      const words = value.split(/\s+/).filter((word) => !/^-?\d+px$|^solid$/.test(word));
      for (const word of words) expect(word, `${property}: ${value}`).toMatch(colours);
    }
  });
});

describe("a heading that takes the focus for a change of page", () => {
  // It is no stop of the Tab key, and a ring around it would say that it is a control.
  it("draws no ring", () => {
    expect(of('h1[tabindex="-1"]:focus')).toMatchObject({ outline: "none" });
    expect(of('h2[tabindex="-1"]:focus')).toMatchObject({ outline: "none" });
  });
});
