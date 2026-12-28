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

// The style sheet of the notices (docs/en/dev/ui-spec.md#notices), read as text: there is no browser here to draw it. What a row does as
// it goes and comes is the style sheet's, on the springs of the design system; the script only keeps the row there for as long as
// that takes (row-memory.ts).

const source = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
const rules = cssRules(source);
const of = (selector: string, media = "") => declarations(rules, selector, media);

const scheme = (name: "light" | "dark"): Record<string, string> => {
  const block = new RegExp(`:root\\[data-theme=${name}\\]\\s*\\{([^}]*)\\}`).exec(source)?.[1] ?? "";
  return Object.fromEntries([...block.matchAll(/--m3-([a-z0-9-]+):\s*(#[0-9a-f]{6})/gi)].map((found) => [found[1], found[2]]));
};
const channel = (value: number) => ((value /= 255) <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4);
const luminance = (hex: string) => {
  const n = parseInt(hex.slice(1), 16);
  return 0.2126 * channel(n >> 16) + 0.7152 * channel((n >> 8) & 255) + 0.0722 * channel(n & 255);
};
const contrast = (a: string, b: string) => {
  const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (light + 0.05) / (dark + 0.05);
};

describe("a row of a list of notices", () => {
  it("folds its height away on the default spatial spring while it leaves, and fades on the effects spring", () => {
    const row = of(".nrow");
    expect(row.display).toBe("grid");
    expect(row["grid-template-rows"]).toBe("1fr");
    expect(row.transition).toContain("grid-template-rows var(--sp-default-spatial-t) var(--sp-default-spatial)");
    expect(row.transition).toContain("opacity var(--sp-default-effects-t) var(--sp-default-effects)");
    expect(of(".nrow.leaving")).toMatchObject({ "grid-template-rows": "0fr", opacity: "0" });
    // What it holds is clipped as it folds, and may be smaller than its content.
    expect(of(".nrow>.nclip")).toMatchObject({ "min-height": "0", overflow: "hidden" });
  });

  it("grows from nothing on the same springs where it arrives, from the height that it folds to", () => {
    expect(of(".nrow.arriving").animation).toBe("rowIn var(--sp-default-spatial-t) var(--sp-default-spatial),fadeIn var(--sp-default-effects-t) var(--sp-default-effects)");
    expect(source).toMatch(/@keyframes rowIn\{from\{grid-template-rows:0fr\}\}/);
    expect(source).toMatch(/@keyframes rowInList\{from\{grid-template-rows:0fr;margin-bottom:-2px\}\}/);
    expect(of(".nlist>.nrow.arriving").animation).toContain("rowInList var(--sp-default-spatial-t) var(--sp-default-spatial)");
  });

  it("takes the gap of its list with it as it folds, so that the rows below do not jump as it is gone", () => {
    expect(of(".list").gap).toBe("2px");
    expect(of(".nlist>.nrow.leaving")["margin-bottom"]).toBe("-2px");
  });

  it("moves on the springs of the design system and has no duration or curve of its own", () => {
    const moving = rules.filter((rule) => rule.selectors.some((selector) => /\.nrow|\.nlist/.test(selector)));
    expect(moving.length).toBeGreaterThan(5);
    for (const rule of moving) {
      for (const [property, value] of rule.declarations.filter(([name]) => name === "transition" || name === "animation")) {
        expect(value, rule.selectors.join(",") + " " + property).toMatch(/var\(--sp-/);
        expect(value, rule.selectors.join(",") + " " + property).not.toMatch(/(^|[\s,])\d*\.?\d+m?s\b|cubic-bezier/);
      }
    }
  });

  it("holds still where the person asks for less motion, as everything on the page does", () => {
    const reduced = of(":root:not([data-motion-pref=full]) *", "@media (prefers-reduced-motion:reduce)");
    expect(reduced["animation-duration"]).toBe(".01ms!important");
    expect(reduced["transition-duration"]).toBe(".01ms!important");
    // ... and where the settings of this browser ask for it, whatever the system asks.
    expect(of(":root[data-motion-pref=reduced] *")["transition-duration"]).toBe(".01ms!important");
  });

  it("has the corners of a segmented list by its place in it, as the rows of any other list do", () => {
    for (const [wrapped, plain] of [
      [".nlist>.nrow:first-child .item", ".list .item:first-child"],
      [".nlist>.nrow:last-child .item", ".list .item:last-child"],
      [".nlist>.nrow:only-child .item", ".list .item:only-child"],
      [".nlist>.nrow .item", ".list .item:not(:first-child):not(:last-child)"],
      [".nlist>.nrow .item:hover", ".list .item:hover"],
    ]) {
      expect(of(wrapped)["border-radius"], wrapped).toBe(of(plain)["border-radius"]);
    }
  });

  it("is drawn after the rules that it overrides, and above them in weight, so that its corners are the ones that show", () => {
    const at = (selector: string) => rules.findIndex((rule) => rule.selectors.includes(selector));
    for (const selector of [".nlist>.nrow .item", ".nlist>.nrow:first-child .item", ".nlist>.nrow:last-child .item", ".nlist>.nrow:only-child .item"]) {
      expect(at(selector), selector).toBeGreaterThan(at(".list .item:only-child"));
    }
    // The corners of a pointed-at row come after those by place, which they replace.
    expect(at(".nlist>.nrow .item:hover")).toBeGreaterThan(at(".nlist>.nrow:only-child .item"));
  });

  it("keeps its buttons, which are in a trail that goes under the text as a whole, at their size", () => {
    expect(of(".linkrow>.trail")).toMatchObject({ display: "flex", "flex-wrap": "wrap", "justify-content": "flex-end", "margin-left": "auto" });
    expect([of(".trail>.btn").flex, of(".trail>.iconbtn").flex]).toEqual(["none", "none"]);
    expect(of(".trail>.btn")["white-space"]).toBe("nowrap");
    expect(of(".notice .grow>*")["overflow-wrap"]).toBe("anywhere");
  });

  // On a phone the buttons stayed beside the text, which broke its title into a narrow column of two and three lines.
  it("lets its buttons go under the text before the text gets narrow", () => {
    expect(of(".list .item.linkrow.notice .grow")["flex-basis"]).toBe("12rem");
  });
});

describe("the badge of the overview", () => {
  const badge = of(".dest .pill .badge");

  it("sits on the corner of the icon, takes no room of its own, and is no target of the pointer", () => {
    expect(badge).toMatchObject({ position: "absolute", top: "0", "pointer-events": "none", height: "16px", "min-width": "16px" });
    expect(badge["border-radius"]).toBe("8px");
  });

  it("is read in the colours of errors, at 4.5:1 and more in both schemes", () => {
    expect(badge.background).toBe("var(--m3-error)");
    expect(badge.color).toBe("var(--m3-on-error)");
    for (const name of ["light", "dark"] as const) {
      const colours = scheme(name);
      expect(contrast(colours["on-error"], colours.error), name).toBeGreaterThanOrEqual(4.5);
    }
  });

  // It pops in and out by the script of the navigation (nav-motion.ts), from nothing and with no fade, on the quick spring of space, and
  // rolls its number as it changes (chrome.ts): the style sheet has no animation for it, which would play as the script's does.
  it("has no animation of its own, which the script of the navigation plays from its centre; the check mark of a selected SDK springs in by the style sheet", () => {
    expect(badge.animation).toBeUndefined();
    expect(badge["transform-origin"]).toBe("50% 50%");
    expect(of(".selectmark .ic").animation).toBe("selectIn var(--sp-fast-spatial-t) var(--sp-fast-spatial),fadeIn var(--sp-fast-effects-t) var(--sp-fast-effects)");
  });

  it("is on the type scale, and grows with the text up to 130 % as the labels of the navigation do", () => {
    expect(badge["font-size"]).toBe("min(.6875rem,14.3px)");
    expect(of(".dest .lbl")["font-size"]).toBe("min(.75rem,15.6px)");
  });

  it("has an edge where the system forces its colours, which takes the fill that was its shape", () => {
    expect(of(".dest .pill .badge", "@media (forced-colors:active)").border).toBe("1px solid ButtonText");
  });
});

describe("the page of the notices", () => {
  it("has its groups 8 px apart, and the first of them against its header", () => {
    expect(of("#noticesPage .group")["margin-top"]).toBe("8px");
    expect(of("#noticesPage>.ngroup:first-child .group")["margin-top"]).toBe("0");
  });

  it("has the title of the resolved ones, which are folded away, in the line of the other titles", () => {
    expect(of(".sectionlabel>.foldbtn")["margin-left"]).toBe("-12px");
    // They fold on the spring that the other folds of the page do.
    expect(of(".fold").transition).toContain("var(--sp-default-spatial-t) var(--sp-default-spatial)");
    expect(of(".fold")["grid-template-rows"]).toBe("0fr");
    expect(of(".fold").visibility).toBe("hidden");
  });
});
