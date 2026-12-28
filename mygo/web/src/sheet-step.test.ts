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
import { render } from "lit-html";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { computedStyle, drawn, overlaidPage } from "./fake-page";
import { closeOverlays, openSheet, renderSheet, stepWay, type Sheet } from "./overlay";
import { cssRules, declarations } from "./style-sheet";

vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

// A sheet that has more than one step (the plan: what to install, and then what it comes to; a group: the group, and then the question
// that it asks) moves the step that comes in from the side that it lies on, as a page that opens over another does
// (docs/en/dev/design-system.md#motion). The style sheet moves it on the springs of the design system, and the script only makes the step
// its own element, which plays the way that it came by. This has no browser to draw it: the moving is checked in the style sheet and in
// the curve of its spring, and by the checks of the page that run in a browser (shared/tooling/internal/chrome/motioncheck.go).

describe("the way that a step arrives", () => {
  it("is none for the first, which the sheet itself comes in with", () => {
    expect(stepWay(undefined, 0, "")).toBe("");
    expect(stepWay(undefined, 1, "")).toBe("");
  });

  it("is forward for a step that is further on, and back for one that is behind", () => {
    expect(stepWay(0, 1, "")).toBe("forward");
    expect(stepWay(1, 0, "forward")).toBe("back");
    expect(stepWay(1, 2, "back")).toBe("forward");
    expect(stepWay(2, 0, "forward")).toBe("back");
  });

  it("is the way that the step came by where it is the same step, which its element still plays", () => {
    expect(stepWay(1, 1, "forward")).toBe("forward");
    expect(stepWay(0, 0, "back")).toBe("back");
    expect(stepWay(0, 0, "")).toBe("");
  });
});

describe("a sheet that has steps", () => {
  let on: ReturnType<typeof overlaidPage>;
  let step = 0;

  beforeEach(() => {
    vi.useFakeTimers();
    on = overlaidPage();
    vi.stubGlobal("document", on.page);
    vi.stubGlobal("window", globalThis);
    vi.stubGlobal("getComputedStyle", computedStyle);
    vi.mocked(render).mockClear();
    step = 0;
  });

  afterEach(() => {
    closeOverlays();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  const open = (more: Partial<Sheet> = {}) => openSheet({ title: () => "Plan", body: () => "the body of step " + step, step: () => step, ...more });

  // What the page drew into the body of the sheet last.
  const lastRender = () => {
    const box = on.page.getElementById("sheetBody") as unknown;
    const calls = vi.mocked(render).mock.calls.filter(([, where]) => (where as unknown) === box);
    return calls[calls.length - 1];
  };

  // What the page draws in the body of the sheet at the last drawing: the keys of the sheet and of the step, and the element of the step.
  const lastBody = () => {
    const call = lastRender();
    const sheet = call[0] as unknown as { values: [number, { values: [number, unknown] }] };
    const [sheetKey, inner] = sheet.values;
    const [stepKey, element] = inner.values;
    return { sheetKey, stepKey, markup: drawn(element) };
  };

  it("draws the first step as an element of its own that does not move: the sheet itself comes in", () => {
    open();
    const { markup, stepKey } = lastBody();
    expect(stepKey).toBe(0);
    expect(markup).toBe("<div class=sheetstep>the body of step 0</div>");
  });

  it("draws the step that comes after it as a new element, which arrives from the end", () => {
    open();
    const first = lastBody();
    step = 1;
    renderSheet();
    const second = lastBody();
    expect(second.markup).toBe("<div class=sheetstep forward>the body of step 1</div>");
    // A new key makes the page make a new element, which is what plays the animation of the style sheet: the old one is gone.
    expect(second.stepKey).not.toBe(first.stepKey);
    expect(second.sheetKey).toBe(first.sheetKey);
  });

  it("draws the step that comes after it with no way for a person who asks for less motion: it is there at once", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    open();
    step = 1;
    renderSheet();
    expect(lastBody().markup).toBe("<div class=sheetstep>the body of step 1</div>");
    step = 0;
    renderSheet();
    expect(lastBody().markup).toBe("<div class=sheetstep>the body of step 0</div>");
    // A person who asks for no less has the step move, the way that it goes.
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    step = 1;
    renderSheet();
    expect(lastBody().markup).toBe("<div class=sheetstep forward>the body of step 1</div>");
  });

  it("draws the way back as a new element that arrives from the start, and the way on again from the end", () => {
    open();
    step = 1;
    renderSheet();
    step = 0;
    renderSheet();
    expect([lastBody().markup, lastBody().stepKey]).toEqual(["<div class=sheetstep back>the body of step 0</div>", 0]);
    step = 1;
    renderSheet();
    expect(lastBody().markup).toBe("<div class=sheetstep forward>the body of step 1</div>");
  });

  // The page draws the sheet again with every change of what it shows (a letter that is typed): the element that arrived must stay
  // the element that it is, which plays its animation to the end once, and not start it again.
  it("draws the same step again as the same element, with the way that it arrived by", () => {
    open();
    step = 1;
    renderSheet();
    const arrived = lastBody();
    renderSheet();
    renderSheet();
    expect(lastBody()).toEqual(arrived);
    expect(arrived.markup).toContain("sheetstep forward");
  });

  it("starts from the first step again where another sheet takes its place", () => {
    open();
    step = 1;
    renderSheet();
    open({ title: () => "Other", body: () => "other" });
    expect(lastBody().markup).toBe("<div class=sheetstep>other</div>");
  });

  it("draws a sheet that has one step as before, without an element for a step", () => {
    openSheet({ title: () => "Backup", body: () => "the body" });
    expect(drawn(lastRender()[0])).toBe("the body");
  });
});

describe("the style sheet of a step that arrives", () => {
  const source = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
  const rules = cssRules(source);
  const of = (selector: string, media = "") => declarations(rules, selector, media);

  // The curve of a spring of the style sheet: how far of its way a spring has gone after `t` milliseconds. linear() puts its stops at
  // equal times over the time that the spring needs to settle, and a time past it is the last stop.
  const spring = (name: string) => {
    const stops = (/linear\(([^)]*)\)/.exec(of(":root", "@supports (transition-timing-function:linear(0,1))")["--sp-" + name])?.[1] ?? "").split(",").map(Number);
    const time = parseFloat(of(":root")["--sp-" + name + "-t"]);
    return {
      time,
      stops,
      at: (t: number) => {
        if (t >= time) return stops[stops.length - 1];
        const place = (t / time) * (stops.length - 1);
        const at = Math.floor(place);
        return stops[at] + (stops[at + 1] - stops[at]) * (place - at);
      },
    };
  };

  it("moves the step that comes in from the end and the one that comes back from the start, on the spring of a page that opens", () => {
    const wanted = "var(--sp-default-spatial-t) var(--sp-default-spatial)";
    expect(of(".sheetstep.forward").animation).toBe(`vtFromEnd ${wanted},fadeIn var(--sp-default-effects-t) var(--sp-default-effects)`);
    expect(of(".sheetstep.back").animation).toBe(`vtFromStart ${wanted},fadeIn var(--sp-default-effects-t) var(--sp-default-effects)`);
    // ... which are the ones that a page that opens over another has.
    expect(of("#pages.enter-forward").animation).toBe(of(".sheetstep.forward").animation);
    expect(of("#pages.enter-back").animation).toBe(of(".sheetstep.back").animation);
    expect(source).toMatch(/@keyframes vtFromEnd\{from\{transform:translateX\(40px\)\}to\{transform:none\}\}/);
    expect(source).toMatch(/@keyframes vtFromStart\{from\{transform:translateX\(-40px\)\}to\{transform:none\}\}/);
  });

  it("has no duration or curve of its own, and plays once", () => {
    for (const selector of [".sheetstep.forward", ".sheetstep.back"]) {
      const rule = of(selector);
      expect(rule.animation, selector).toMatch(/var\(--sp-/);
      expect(rule.animation, selector).not.toMatch(/(^|[\s,])\d*\.?\d+m?s\b|cubic-bezier|infinite/);
      expect(Object.keys(rule), selector).toEqual(["animation"]);
    }
  });

  it("is cut at the sides of the sheet, so that it neither shows past it nor makes it scroll as it moves in", () => {
    expect(of("#sheetBody").overflow).toBe("hidden auto");
  });

  it("holds still where the person asks for less motion, as everything on the page does", () => {
    const reduced = of(":root:not([data-motion-pref=full]) *", "@media (prefers-reduced-motion:reduce)");
    expect(reduced["animation-duration"]).toBe(".01ms!important");
    expect(of(":root[data-motion-pref=reduced] *")["animation-duration"]).toBe(".01ms!important");
  });

  // The picture of the step that arrives, frame by frame at the rate of a screen: it is 40 px off at the start, between that and its place
  // while it moves, and in its place when the spring has settled, which is the last of its frames (the animation plays once).
  it("is between its place and the side that it comes from while it moves, and in its place once the spring has settled", () => {
    const moving = spring("default-spatial");
    expect(moving.time).toBeGreaterThan(0);
    expect(moving.stops[0]).toBe(0);
    expect(moving.stops[moving.stops.length - 1]).toBe(1);
    const offset = (t: number) => 40 * (1 - moving.at(t));
    const frames: number[] = [];
    for (let t = 16; t < moving.time; t += 16) frames.push(offset(t));
    expect(frames.length).toBeGreaterThan(20);
    // the frames of the way in are all between the side that it comes from and its place, as far as the spring goes
    const way = frames.slice(0, frames.findIndex((x) => x <= 0));
    expect(way.length).toBeGreaterThan(8);
    expect(way.every((x) => x > 0 && x < 40)).toBe(true);
    expect(way).toEqual([...way].sort((a, b) => b - a));
    // the spring may go past its place a little (the spatial springs overshoot) and settles in it
    expect(Math.min(...frames)).toBeGreaterThan(-1);
    expect(offset(moving.time)).toBe(0);
    expect(offset(moving.time + 5000)).toBe(0);
  });

  it("fades in on the effects spring, which does not overshoot", () => {
    const fading = spring("default-effects");
    const opacity = Array.from({ length: Math.floor(fading.time / 16) }, (_, at) => fading.at((at + 1) * 16));
    // between nothing and all while it fades (the curve is sampled to three digits, so that its last frames are the whole of it)
    expect(opacity.slice(0, 8).every((x) => x > 0 && x < 1)).toBe(true);
    expect(opacity).toEqual([...opacity].sort((a, b) => a - b));
    expect(fading.at(fading.time)).toBe(1);
    expect(Math.max(...fading.stops)).toBeLessThanOrEqual(1);
  });

  it("takes the springs of the page and makes none of its own: the times are the same as the toolkit's", () => {
    expect(of(":root")["--sp-default-spatial-t"]).toMatch(/^\d+ms$/);
    expect(of(":root")["--sp-default-effects-t"]).toMatch(/^\d+ms$/);
  });
});
