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

import { afterEach, describe, expect, it, vi } from "vitest";
import { SPRINGS } from "./spring";
import { cssRules, declarations } from "./style-sheet";
import { lessMotion, springTime } from "./transition";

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
