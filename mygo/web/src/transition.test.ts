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

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SPRINGS } from "./spring";
import { cssRules, declarations } from "./style-sheet";
import { leaveCopy, lessMotion, springTime } from "./transition";

afterEach(() => vi.unstubAllGlobals());

describe("how long a spring takes", () => {
  // The variables that the style sheet gives each spring: the time that it needs to settle, which what moves on it waits for.
  const sheet = (variables: Record<string, string>) => {
    vi.stubGlobal("document", { documentElement: {} });
    vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: (name: string) => variables[name] ?? "" }));
  };

  it("is what the style sheet says of it, in milliseconds, by its name", () => {
    sheet({ "--sp-default-spatial-t": "487ms", "--sp-fast-effects-t": " 183ms" });
    expect(springTime("default-spatial")).toBe(487);
    expect(springTime("fast-effects")).toBe(183);
  });

  it("is none where the page has no such spring, or says it in no time that can be read", () => {
    sheet({ "--sp-slow-spatial-t": "soon" });
    expect(springTime("default-spatial")).toBe(0);
    expect(springTime("slow-spatial")).toBe(0);
  });

  it("is told by the style sheet of the page for each of the springs that the pictures move on", () => {
    const root = declarations(cssRules(), ":root");
    for (const name of Object.keys(SPRINGS)) {
      const variable = "--sp-" + name.replace(/[A-Z]/g, (letter) => "-" + letter.toLowerCase()) + "-t";
      expect(parseFloat(root[variable]), variable).toBeGreaterThan(0);
      expect(root[variable], variable).toMatch(/^\d+ms$/);
    }
  });
});

describe("less motion", () => {
  it("is what the person asks the browser for, and read where it is asked", () => {
    const asked: string[] = [];
    for (const asks of [true, false]) {
      vi.stubGlobal("matchMedia", (query: string) => {
        asked.push(query);
        return { matches: asks };
      });
      expect(lessMotion()).toBe(asks);
    }
    expect(asked).toEqual(["(prefers-reduced-motion: reduce)", "(prefers-reduced-motion: reduce)"]);
  });
});

// Dialogs, sheets, menus and messages came with a spring and went at once.
describe("the leaving of what is closed", () => {
  const element = () => {
    const field = { value: "typed" };
    const copy = {
      classList: { add: vi.fn() },
      setAttribute: vi.fn(),
      inert: false,
      remove: vi.fn(),
      querySelectorAll: () => [{ value: "" }],
    };
    const original = { isConnected: true, cloneNode: () => copy, after: vi.fn(), querySelectorAll: () => [field] };
    return { original: original as unknown as HTMLElement, copy, field, after: original.after };
  };

  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal("window", globalThis);
    vi.stubGlobal("document", { documentElement: {} });
    vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: () => "200ms" }));
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
  });
  afterEach(() => vi.useRealTimers());

  it("is a copy that takes no input, moves away and is gone after the time of its spring", () => {
    const { original, copy, after } = element();
    leaveCopy(original);
    expect(after).toHaveBeenCalledWith(copy);
    expect(copy.classList.add).toHaveBeenCalledWith("leaving");
    expect([copy.inert, copy.setAttribute.mock.calls]).toEqual([true, [["aria-hidden", "true"]]]);
    expect(copy.remove).not.toHaveBeenCalled();
    vi.advanceTimersByTime(200);
    expect(copy.remove).toHaveBeenCalled();
  });

  it("is none for a person who asks for less motion", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    const { original, after } = element();
    leaveCopy(original);
    expect(after).not.toHaveBeenCalled();
  });
});

// The copy of a dialog that leaves is still open to the style sheet: the messages stayed at the top of a phone's screen,
// over it, and jumped down once it was gone.
describe("a copy that leaves", () => {
  it("moves nothing else of the page: a rule for an open dialog or sheet leaves the copy out", () => {
    const selectors = cssRules().flatMap((rule) => rule.selectors).filter((selector) => selector.includes(":has(.scrim.open"));
    expect(selectors.length).toBeGreaterThan(0);
    for (const selector of selectors) expect(selector).toContain(":has(.scrim.open:not(.leaving))");
  });
});
