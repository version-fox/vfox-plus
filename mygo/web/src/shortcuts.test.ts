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
import { closePalette, openPalette, paletteShown } from "./palette";
import { goBack, goUp, navigate, openedFrom } from "./router";
import { onShortcut, shortcutLabel } from "./shortcuts";
import { state } from "./state";

vi.mock("./router", () => ({ navigate: vi.fn(), goUp: vi.fn(), goBack: vi.fn(), openedFrom: vi.fn(() => null) }));
vi.mock("./palette", () => ({ closePalette: vi.fn(), openPalette: vi.fn(), paletteShown: vi.fn(() => false) }));

const open = new Set<string>();
// The search of the page, which the style may hide, as the list beside the details on a narrow screen.
let laidOut = true;
const search = { focus: vi.fn(), select: vi.fn(), getClientRects: () => (laidOut ? [{}] : []) };
let found: string[] = [];
let wide = false;

beforeEach(() => {
  vi.mocked(navigate).mockReset();
  vi.mocked(goUp).mockReset();
  vi.mocked(goBack).mockReset();
  vi.mocked(openedFrom).mockReturnValue(null);
  vi.mocked(openPalette).mockReset();
  vi.mocked(closePalette).mockReset();
  vi.mocked(paletteShown).mockReturnValue(false);
  search.focus.mockReset();
  laidOut = true;
  open.clear();
  found = ["#sdkSearch"];
  state.route = { page: "toolchain", sdk: null, download: false };
  vi.stubGlobal("navigator", { platform: "Linux x86_64" });
  wide = false;
  vi.stubGlobal("matchMedia", () => ({ matches: wide }));
  vi.stubGlobal("history", { back: vi.fn() });
  vi.stubGlobal("document", {
    getElementById: (id: string) => ({ classList: { contains: () => open.has(id) } }),
    querySelector: (selector: string) => (found.some((id) => selector.includes(id)) ? search : null),
  });
});

afterEach(() => vi.unstubAllGlobals());

const press = (key: string, over: Record<string, unknown> = {}, target: { tagName?: string; blur?: () => void } = {}) => {
  const event = { key, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, target, preventDefault: vi.fn(), ...over };
  onShortcut(event as unknown as KeyboardEvent);
  return event;
};

// The page had no keyboard shortcut of its own.
describe("the shortcuts of the page", () => {
  it("open the palette with Ctrl+K, and close it again", () => {
    expect(press("k", { ctrlKey: true }).preventDefault).toHaveBeenCalled();
    expect(openPalette).toHaveBeenCalled();
    vi.mocked(paletteShown).mockReturnValue(true);
    press("k", { ctrlKey: true });
    expect(closePalette).toHaveBeenCalled();
  });

  it("use ⌘ on a Mac", () => {
    vi.stubGlobal("navigator", { platform: "MacIntel" });
    press("k", { ctrlKey: true });
    expect(openPalette).not.toHaveBeenCalled();
    press("k", { metaKey: true });
    expect(openPalette).toHaveBeenCalled();
    expect(shortcutLabel("K")).toBe("⌘K");
  });

  it("go to the main pages with Ctrl+1 to Ctrl+5, and to the settings with Ctrl+,", () => {
    for (const [key, page] of [["1", "overview"], ["2", "projects"], ["3", "toolchain"], ["4", "settings"], ["5", "tasks"], [",", "settings"]]) {
      vi.mocked(navigate).mockReset();
      expect(press(key, { ctrlKey: true }).preventDefault).toHaveBeenCalled();
      expect(navigate, key).toHaveBeenCalledWith(expect.objectContaining({ page }));
    }
    expect(shortcutLabel("1")).toBe("Ctrl+1");
  });

  it("find on the page with / and Ctrl+F, where the page has a search", () => {
    expect(press("/").preventDefault).toHaveBeenCalled();
    expect(search.focus).toHaveBeenCalledTimes(1);
    expect(press("f", { ctrlKey: true }).preventDefault).toHaveBeenCalled();
    // A "/" that is typed into a field is its own.
    press("/", {}, { tagName: "INPUT" });
    expect(search.focus).toHaveBeenCalledTimes(2);
    // A page without a search leaves Ctrl+F to the browser, whose own search is of use there; "/" opens the palette, as on
    // the desktop.
    found = [];
    state.route = { page: "overview" };
    expect(press("f", { ctrlKey: true }).preventDefault).not.toHaveBeenCalled();
    expect(openPalette).not.toHaveBeenCalled();
    expect(press("/").preventDefault).toHaveBeenCalled();
    expect(openPalette).toHaveBeenCalled();
  });

  // Where there is no room beside it, the list of the plugins is hidden behind the details with its search, which took "/" and
  // Ctrl+F: nothing came of either, and the browser's own search was kept from the person too.
  it("take a search that is not laid out for none", () => {
    laidOut = false;
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    expect(press("f", { ctrlKey: true }).preventDefault).not.toHaveBeenCalled();
    expect(search.focus).not.toHaveBeenCalled();
    press("/");
    expect(search.focus).not.toHaveBeenCalled();
    expect(openPalette).toHaveBeenCalled();
  });

  // With no plugin, or a list that could not be read, the toolchain has no search, and Ctrl+F did nothing of the page.
  it("open the palette with Ctrl+F where a page that has a search lacks it", () => {
    found = [];
    for (const route of [{ page: "toolchain", sdk: null, download: false }, { page: "toolchain", sdk: "nodejs", download: true }, { page: "registry" }] as const) {
      state.route = route;
      vi.mocked(openPalette).mockClear();
      expect(press("f", { ctrlKey: true }).preventDefault, route.page).toHaveBeenCalled();
      expect(openPalette, route.page).toHaveBeenCalled();
    }
  });

  // Escape took the tasks to the overview, whose back button goes back to the page that they were opened from.
  it("go where the back button of the page does with Escape", () => {
    state.route = { page: "tasks" };
    press("Escape");
    expect(goBack).toHaveBeenCalledWith({ page: "overview" });
    expect(goUp).not.toHaveBeenCalled();
  });

  // Beside its list, a plugin or a project is chosen, not gone into: Escape leads back only to another page that opened it.
  it("leave the plugin that is chosen beside the list, unless another page opened it", () => {
    wide = true;
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    expect(press("Escape").preventDefault).not.toHaveBeenCalled();
    vi.mocked(openedFrom).mockReturnValue({ page: "overview" });
    expect(press("Escape").preventDefault).toHaveBeenCalled();
    expect(history.back).toHaveBeenCalledTimes(1);
    expect(goUp).not.toHaveBeenCalled();
    // The versions to download lie over the plugin.
    state.route = { page: "toolchain", sdk: "nodejs", download: true };
    press("Escape");
    expect(goUp).toHaveBeenCalledWith({ page: "toolchain", sdk: "nodejs", download: false });
  });

  it("go up a level with Escape, and leave a field with it first", () => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    press("Escape");
    expect(goUp).toHaveBeenCalledWith({ page: "toolchain", sdk: null, download: false });
    vi.mocked(goUp).mockReset();
    const field = { tagName: "INPUT", blur: vi.fn() };
    press("Escape", {}, field);
    expect(field.blur).toHaveBeenCalled();
    expect(goUp).not.toHaveBeenCalled();
    state.route = { page: "overview" };
    press("Escape");
    expect(goUp).not.toHaveBeenCalled();
  });

  it("leave the keys to a dialog, a sheet or a menu while one is open", () => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    for (const id of ["sheet", "scrim", "menu"]) {
      open.clear();
      open.add(id);
      press("Escape");
      press("1", { ctrlKey: true });
      press("/");
    }
    expect(goUp).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
    expect(search.focus).not.toHaveBeenCalled();
  });

  // Enter and Escape confirm and cancel what an input method composes, as for Chinese and Japanese, and are not the page's.
  it("take no key of an input method that composes", () => {
    state.route = { page: "toolchain", sdk: "nodejs", download: false };
    // Safari ends the composition first, and sends the key that ended it afterwards, with the key code 229.
    for (const composing of [{ isComposing: true }, { keyCode: 229 }]) {
      press("Escape", composing);
      press("/", composing);
      press("k", { ctrlKey: true, ...composing });
    }
    expect([goUp, openPalette, search.focus].map((run) => vi.mocked(run).mock.calls.length)).toEqual([0, 0, 0]);
  });

  it("do not take the keys that reload the page", () => {
    expect(press("r", { ctrlKey: true }).preventDefault).not.toHaveBeenCalled();
    expect(press("F5").preventDefault).not.toHaveBeenCalled();
  });
});
