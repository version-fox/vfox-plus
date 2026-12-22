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
import { forgetRows } from "./row-memory";
import { allBound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { settingsPage } from "./settings";
import { state } from "./state";
import { motionChoice, themeChoice } from "./theme";
import { lessMotion } from "./transition";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn() }));
vi.mock("./data", () => ({ loadInventory: vi.fn(), loadProjects: vi.fn(), loadStorage: vi.fn(), refreshAll: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const page = () => drawn(settingsPage());
/** The handler of the button of the segment `id` that chooses `value`. */
const choose = (id: string, value: string) => {
  const segment = page().split(`id=${id}`)[1].split("</div>")[0];
  expect(segment).toContain(`data-l=${value}`);
  const at = allBound(settingsPage(), "data-l=", "@click=");
  return at;
};

beforeEach(() => {
  forgetRows();
  setLang("en");
  state.web = null;
  state.devices = null;
});
afterEach(() => vi.unstubAllGlobals());

describe("the appearance of the settings", () => {
  it("has the light or the dark and the animation, with the choices of the desktop", () => {
    const shown = page();
    expect(shown).toContain("Appearance");
    for (const word of ["Theme", "System", "Light", "Dark", "Animation", "Full", "Reduced"]) expect(shown).toContain(word);
    for (const symbol of ["i-brightness-auto", "i-light-mode", "i-dark-mode", "i-animation"]) expect(shown).toContain("#" + symbol);
    expect(choose("themeSeg", "dark")).toBeDefined();
    expect(choose("motionSeg", "reduced")).toBeDefined();
  });

  it("follows the system until a choice is made, here that the browser asks for less motion", () => {
    expect(themeChoice()).toBe("system");
    expect(motionChoice()).toBe("system");
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    expect(lessMotion()).toBe(true);
  });

  it("says in Chinese too", () => {
    setLang("zh");
    const shown = page();
    for (const word of ["外观", "主题", "浅色", "深色", "动画", "减弱", "关于"]) expect(shown).toContain(word);
  });
});

describe("the about group of the settings", () => {
  it("names vfox+ and its license, and links the source, the documentation and the licenses in tabs of their own", () => {
    const shown = page();
    expect(shown).toContain("About");
    expect(shown).toContain("Apache License 2.0.");
    for (const address of ["https://github.com/version-fox/vfox-plus", "https://vfox.dev/", "https://github.com/version-fox/vfox-plus/blob/main/LICENSE"]) {
      expect(shown).toContain(`href=${address}`);
    }
    expect(shown.match(/rel="?noopener noreferrer/g)).toHaveLength(3);
  });
});
