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

// The colours of the page fade into those of a new theme (theme-fade.ts). The page has no browser here: the style sheets that the
// roles are read from, the colours that the browser knows (CSS.registerProperty), the root whose transition is set, and the clock
// are what the module reads and writes, and the tests say what each does and when.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const SHEET = ["--m3-surface", "--m3-on-surface", "--m3-primary", "--background", "--m3-error"];

/** The rules of a style sheet that set the custom properties with the names: one rule, and a rule of a media query that holds another. */
function sheetOf(names: string[]) {
  const rule = (list: string[]) => ({ style: Object.assign(list.slice(), { length: list.length }), cssRules: undefined });
  return { cssRules: [rule(names.slice(0, 2)), { style: undefined, cssRules: [rule(names.slice(2))] }] };
}

let root: { style: { transition: string } };
let registered: { name: string; syntax: string; inherits: boolean; initialValue: string }[];
let values: Record<string, string>;
let less: boolean;
let sheets: unknown[];

beforeEach(() => {
  vi.useFakeTimers();
  vi.resetModules();
  root = { style: { transition: "" } };
  registered = [];
  less = false;
  sheets = [sheetOf(SHEET)];
  values = { "--sp-slow-effects-t": "367ms", "--m3-surface": "#fff8f5", "--m3-on-surface": "#221a14", "--m3-primary": "#88521c", "--m3-error": "#ba1a1a" };
  vi.stubGlobal("document", { documentElement: root, get styleSheets() { return sheets; } });
  vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: (name: string) => values[name] ?? "" }));
  vi.stubGlobal("matchMedia", () => ({ matches: less }));
  vi.stubGlobal("CSS", {
    supports: (property: string, value: string) => property === "color" && /^#[0-9a-f]{6}$/i.test(value),
    registerProperty: (definition: (typeof registered)[number]) => void registered.push(definition),
  });
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const fade = async () => (await import("./theme-fade")).fadeColours;

describe("the roles of the colours of the page", () => {
  it("are the properties `--m3-…` that the rules of the style sheets set, those of a media query too, in the order that they are set", async () => {
    const { rolesOf } = await import("./theme-fade");
    expect(rolesOf({ styleSheets: sheets as unknown as StyleSheetList })).toEqual(["--m3-surface", "--m3-on-surface", "--m3-primary", "--m3-error"]);
  });

  it("are read from the sheets that can be read, and not from those of another origin that refuse", async () => {
    const { rolesOf } = await import("./theme-fade");
    const closed = {
      get cssRules(): never {
        throw new DOMException("blocked", "SecurityError");
      },
    };
    expect(rolesOf({ styleSheets: [closed, sheetOf(["--m3-a", "--m3-b"])] as unknown as StyleSheetList })).toEqual(["--m3-a", "--m3-b"]);
  });
});

describe("the fade of the colours into those of a theme", () => {
  it("makes each colour of a role a colour that moves, once, and no other property, and none that is not a colour", async () => {
    const fadeColours = await fade();
    values["--m3-error"] = "8px";
    fadeColours(() => {});
    expect(registered.map((one) => one.name)).toEqual(["--m3-surface", "--m3-on-surface", "--m3-primary"]);
    for (const one of registered) expect(one).toMatchObject({ syntax: "<color>", inherits: true, initialValue: "transparent" });
    // The colours that the browser knows stay known: a second change makes none anew.
    vi.advanceTimersByTime(1000);
    fadeColours(() => {});
    expect(registered).toHaveLength(3);
  });

  it("reads the value of every role before it makes the first colour known, as each registration makes the style of the page stale and each read after it works it out again", async () => {
    const fadeColours = await fade();
    const log: string[] = [];
    vi.stubGlobal("getComputedStyle", () => ({
      getPropertyValue: (name: string) => {
        log.push("read " + name);
        return values[name] ?? "";
      },
    }));
    vi.stubGlobal("CSS", {
      supports: (property: string, value: string) => property === "color" && /^#[0-9a-f]{6}$/i.test(value),
      registerProperty: (definition: { name: string }) => void log.push("register " + definition.name),
    });
    fadeColours(() => {});
    // The time of the spring and each role are read, and then each colour is made known: nothing is read after the first is.
    expect(log).toEqual([
      "read --sp-slow-effects-t",
      "read --m3-surface",
      "read --m3-on-surface",
      "read --m3-primary",
      "read --m3-error",
      "register --m3-surface",
      "register --m3-on-surface",
      "register --m3-primary",
      "register --m3-error",
    ]);
  });

  it("sets the transition of the colours on the root before the colours change, on the slow spring of effects, and takes it away once it has run", async () => {
    const fadeColours = await fade();
    root.style.transition = "";
    const order: string[] = [];
    let during = "";
    fadeColours(
      () => {
        during = root.style.transition;
        order.push("change");
      },
      () => order.push("settled"),
    );
    // What is set when the colours change is what moves them: each role for the time of the spring, on its curve.
    expect(during).toBe(["--m3-surface", "--m3-on-surface", "--m3-primary", "--m3-error"].map((name) => `${name} 367ms var(--sp-slow-effects)`).join(","));
    expect(root.style.transition).toBe(during);
    vi.advanceTimersByTime(367);
    expect(root.style.transition, "the fade is not over before its spring has settled").toBe(during);
    expect(order).toEqual(["change"]);
    vi.advanceTimersByTime(60);
    expect(root.style.transition).toBe("");
    expect(order).toEqual(["change", "settled"]);
  });

  it("leaves nothing behind: no timer once it has run, and the transition that the root had is the one that it has again", async () => {
    const fadeColours = await fade();
    root.style.transition = "opacity 1s";
    fadeColours(() => {});
    expect(vi.getTimerCount()).toBe(1);
    vi.advanceTimersByTime(1000);
    expect(vi.getTimerCount()).toBe(0);
    expect(root.style.transition).toBe("opacity 1s");
  });

  it("is taken over by a second change in its middle, which does not cut it short: the transition stays until the second has run", async () => {
    const fadeColours = await fade();
    const settled = vi.fn();
    const second = vi.fn();
    fadeColours(() => {}, settled);
    vi.advanceTimersByTime(200);
    fadeColours(() => {}, second);
    // The first would have ended at 417 ms; the second ends 417 ms after it was made, at 617.
    vi.advanceTimersByTime(300);
    expect(root.style.transition).not.toBe("");
    expect(settled).not.toHaveBeenCalled();
    vi.advanceTimersByTime(120);
    expect(root.style.transition).toBe("");
    expect(settled).not.toHaveBeenCalled();
    expect(second).toHaveBeenCalledTimes(1);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("changes the colours at once, with nothing set and no timer, for a person who asks for less motion", async () => {
    less = true;
    const fadeColours = await fade();
    const change = vi.fn();
    const settled = vi.fn();
    fadeColours(change, settled);
    expect(change).toHaveBeenCalledTimes(1);
    expect(root.style.transition).toBe("");
    expect(registered).toEqual([]);
    expect(vi.getTimerCount()).toBe(0);
    expect(settled, "what the change tells the canvases already says it").not.toHaveBeenCalled();
  });

  // Each of these is a page that the fade cannot move: the colours change at once, and nothing is set or left running.
  it.each([
    ["a browser without CSS.registerProperty", () => vi.stubGlobal("CSS", { supports: () => true })],
    ["a style sheet without the spring", () => void delete values["--sp-slow-effects-t"]],
    ["a page without roles", () => void (sheets = [])],
  ])("changes the colours at once on %s", async (_what, prepare) => {
    prepare();
    const fadeColours = await fade();
    const change = vi.fn();
    fadeColours(change);
    expect(change).toHaveBeenCalledTimes(1);
    expect(root.style.transition).toBe("");
    expect(registered).toEqual([]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("skips a role that was a colour that the browser knew already, and goes on with the others", async () => {
    const fadeColours = await fade();
    vi.stubGlobal("CSS", {
      supports: () => true,
      registerProperty: (definition: { name: string }) => {
        if (definition.name === "--m3-surface") throw new DOMException("registered", "InvalidModificationError");
        registered.push(definition as (typeof registered)[number]);
      },
    });
    fadeColours(() => {});
    expect(registered.map((one) => one.name)).toEqual(["--m3-on-surface", "--m3-primary", "--m3-error"]);
    expect(root.style.transition).not.toContain("--m3-surface ");
    expect(root.style.transition).toContain("--m3-primary 367ms");
  });
});

// A colour that the browser knows is given back as `rgb(…)`, and no longer as the hex that the style sheet writes (found in Chrome 156, and
// held to what it says in the web check, which presses Dark in the settings): what reads the roles after the first fade has to read that.
describe("the colours that the pages read once the roles are made known", () => {
  it("are what the browser gives back of a known colour, `rgb()` and no longer the hex of the style sheet, and are the colours of the sheet", async () => {
    const { BLACK, parseColor, readPalette } = await import("./color");
    const fadeColours = await fade();
    const sheet = { ...values };
    const known = new Set<string>();
    vi.stubGlobal("CSS", {
      supports: (property: string, value: string) => property === "color" && /^#[0-9a-f]{6}$/i.test(value),
      registerProperty: (definition: { name: string }) => void known.add(definition.name),
    });
    const rgb = (hex: string) => {
      const c = parseColor(hex)!;
      return `rgb(${c.r}, ${c.g}, ${c.b})`;
    };
    // What a registered `<color>` property reads as, and what an unregistered custom property does: its text as it was written.
    vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: (name: string) => (known.has(name) ? rgb(sheet[name]) : (sheet[name] ?? "")) }));
    const read = (property: string) => getComputedStyle(document.documentElement as unknown as Element).getPropertyValue(property);

    const roles = ["--m3-surface", "--m3-on-surface", "--m3-primary", "--m3-error"];
    const before = readPalette(read);
    for (const name of roles) expect(read(name), `${name} before the fade`).toMatch(/^#[0-9a-f]{6}$/);

    fadeColours(() => {});
    vi.advanceTimersByTime(1000);

    for (const name of roles) expect(read(name), `${name} after the fade`).toMatch(/^rgb\(\d+, \d+, \d+\)$/);
    const after = readPalette(read);
    expect(after.surface).toEqual(before.surface);
    expect(after.primary).toEqual(before.primary);
    expect(after.primary, "a palette that was read after the fade is not black").not.toEqual(BLACK);
    expect(after.onSurface).not.toEqual(BLACK);
  });
});
