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

import { describe, expect, it } from "vitest";
import { cssRules, declarations } from "./style-sheet";

const rules = cssRules();
const of = (selector: string, media = "") => declarations(rules, selector, media);
const px = (value: string | undefined) => parseFloat(value ?? "");

// The compact layout of a window narrower than 600 dp, and the two panes beside each other from 840.
const COMPACT = "@media (max-width:599.98px)";
const SIDE_BY_SIDE = "@media (min-width:840px) and (min-height:360px)";
const PANES = "body:is([data-page=projects],[data-page=toolchain]):not(.env-blocked) ";

describe("the style sheet", () => {
  it("is read", () => {
    expect(rules.length).toBeGreaterThan(300);
    expect(of(".menu")).toMatchObject({ position: "fixed" });
  });

  // docs/en/dev/ui-spec.md#accessibility: text follows the platform text scale. A size in px did not follow the font size
  // that the browser is set to.
  it("sizes every text in rem, so that it follows the font size of the browser", () => {
    const sizes = rules.flatMap((rule) =>
      rule.declarations
        .filter(([property]) => property === "font-size" || property === "font" || property === "line-height")
        .map(([property, value]) => `${rule.selectors.join(",")}{${property}:${value}}`),
    );
    expect(sizes.length).toBeGreaterThan(40);
    // px only caps a size in rem: min(.75rem, 15.6px) grows with the font up to 130 %.
    expect(sizes.filter((size) => /\d(\.\d+)?px/.test(size.replace(/min\([^)]*rem[^)]*px\)/g, "")))).toEqual([]);
  });

  // docs/en/dev/design-system.md#typography: the supporting text of a row, the lines under its title, is body medium, 14 in a
  // line of 20, as the desktop draws it (kit.BodyMedium). The web interface drew it in 12, the size of a label: its census
  // counted 15 small lines of four words or more on the page of the SDKs of the computer, where 3 may be.
  it("has body medium for the supporting text of a row, as the desktop", () => {
    const body = of(".t-body");
    expect(body["font-size"]).toBe(".875rem");
    expect(px(body["line-height"]) * 14).toBeCloseTo(20, 2);
    expect(body["font-weight"]).toBe("400");
    // The lines of rows that the sheet sizes itself, which take the size of body medium, or of code for a path or a key: the
    // state of a task and what failed of it, and the state of an environment in the list that chooses one.
    for (const selector of [".taskrow .muted", ".tasklog .failure", ".envlist .envstate", "code.path", "code.key"]) {
      expect(of(selector)["font-size"], selector).toBeUndefined();
    }
  });

  // The cards of the plugins were at least 240 px wide whatever the text, so that larger text left them cramped, with their
  // lines cut short.
  it("makes a card as wide as its text asks, and never wider than the page", () => {
    expect(of(".grid-cards")["grid-template-columns"]).toBe("repeat(auto-fill,minmax(min(15rem,100%),1fr))");
  });

  it("draws the navigation bar in a window narrower than 600 dp, and the rail from there", () => {
    expect(of(".rail", COMPACT)).toMatchObject({ display: "none" });
    expect(of(".navbar", COMPACT)).toMatchObject({ display: "flex" });
    expect(rules.map((rule) => rule.media).filter((media) => /\b70[01](\.\d+)?px/.test(media))).toEqual([]);
  });

  it("centres the logo and the menu button of the collapsed rail over the destinations, and aligns them when it is expanded", () => {
    // The rail is 96 wide, with 12 on each side of what it holds.
    expect(of(".rail").width).toContain("96px");
    expect(of(".rail").padding).toContain(" 12px ");
    const start = 12;
    const middle = 48;
    expect(start + px(of(".rail .iconbtn")["margin-left"]) + px(of(".iconbtn").width) / 2).toBe(middle);
    expect(start + px(of(".rail .brand").padding.split(" ").pop()) + px(of(".rail .mark").width) / 2).toBe(middle);
    const pill = start + px(of(".dest .pill").width) / 2;
    expect(start + px(of(".rail.expanded .iconbtn")["margin-left"]) + px(of(".iconbtn").width) / 2).toBe(pill);
    expect(start + px(of(".rail.expanded .brand")["padding-left"]) + px(of(".rail .mark").width) / 2).toBe(pill);
    expect(of(".rail.expanded .envswitch").padding).toBe("0 12px 0 0");
  });

  // On phones in landscape, Toolchain and Settings were below the window, and the rail did not scroll.
  it("lets the rail reach every destination in a short window", () => {
    expect(of(".rail").overflow).toBe("hidden auto");
    expect(of(".rail .brand", "@media (max-height:560px)")).toMatchObject({ display: "none" });
  });

  it("scrolls the list and its details on their own beside each other", () => {
    expect(of(PANES + ".app", SIDE_BY_SIDE)).toMatchObject({ height: "100dvh" });
    expect(of(PANES + ":is(.pane-list,.pane-detail)", SIDE_BY_SIDE).overflow).toBe("hidden auto");
  });

  // A transition of the visibility hides what opens until its first frame, in which a change of page that goes back cannot give it
  // the focus: only what closes stays visible while it collapses.
  it("shows the dock and the toolbar at once as they open, and keeps them visible while they close", () => {
    for (const wrap of [".dockwrap", ".toolbarwrap"]) {
      expect(of(wrap).transition, wrap).toContain("visibility");
      expect(of(wrap + ".open").transition, wrap).toContain("grid-template-rows");
      expect(of(wrap + ".open").transition, wrap).not.toContain("visibility");
    }
  });

  // A name without a place to break, as of a folder, a host or a version that was linked, ran out of its row, its card or its
  // state on a phone, and the page scrolled sideways: the titles of the states cut off its start.
  it("breaks a long name rather than let it run out of its row, its card or its state", () => {
    const holding = [".list .item .grow", ".pcard .lead .names", ".state h2", ".taskrow b", ".dialog h2", ".detailhead h2", ".envname"];
    for (const selector of holding) {
      expect(of(selector)["overflow-wrap"], selector).toBe("anywhere");
    }
    // The title of a state is centred in it, and no wider than it.
    expect(of(".state h2")["max-width"]).toBe("100%");
  });

  // The buttons of a state come in on turns of their own (ui.ts: stateBlock), each in a box that is what rises. The box must add nothing to the row of the
  // buttons: they wrap, are centred and are spaced as they were when they were its children, and each has the size that it had. A real Chrome laid
  // the row out both ways at six widths with no difference in the box of any button, and a margin on the box showed in all of them.
  it("holds each button of a state in a box that is a flex container with nothing of its own, so that the row is laid out as it was", () => {
    expect(of(".stateactions")).toEqual({ display: "flex", "flex-wrap": "wrap", "justify-content": "center", gap: "8px", "margin-top": "8px" });
    // As a flex container it holds the button as a flex item, which no line of text, whatever its size, adds room round: it has the size of the
    // button, which fills it. It has no margin, padding, border, size or flex of its own, in any width of the window.
    expect(of(".stateaction")).toEqual({ display: "flex" });
    const asked = rules.filter((rule) => rule.selectors.some((selector) => /stateaction\b/.test(selector) && !/stateactions/.test(selector)));
    expect(asked).toHaveLength(1);
    expect(asked[0].media).toBe("");
    // Nothing else of the sheet reaches into the row or its boxes, as it would to the buttons that were its children.
    expect(rules.filter((rule) => rule.selectors.some((selector) => /stateactions?\s*[>+~ ]/.test(selector)))).toEqual([]);
  });

  it("scrolls a menu that is taller than its room, without scrolling the page behind", () => {
    expect(of(".menu")).toMatchObject({ overflow: "hidden auto", "overscroll-behavior": "contain" });
  });

  // docs/en/dev/design-system.md#components: segmented lists, the switch of Material 3 and connected button groups.
  it("draws the settings with the components of the design system", () => {
    expect(of(".switch").border).toBe("2px solid var(--m3-outline)");
    expect(of(".switch::after").transform).toBe("scale(.6667)");
    expect(of(".seg button:first-child")["border-radius"]).toBe("20px 8px 8px 20px");
    expect(of('.seg button[aria-pressed="true"]')["border-radius"]).toBe("20px");
    // A row title is no section heading, whatever the width of the window.
    expect(rules.filter((rule) => rule.selectors.some((s) => /t-title-m/.test(s))).map((rule) => rule.media)).toEqual([""]);
    expect(of(".t-title-m").color).toBeUndefined();
  });
});
