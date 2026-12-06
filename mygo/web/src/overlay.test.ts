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
import { overlaidPage } from "./fake-page";
import { closeMenu, openMenu, placeMenu } from "./overlay";

vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

afterEach(() => vi.unstubAllGlobals());

const button = (top: number) => ({ top, bottom: top + 40 });

describe("where a menu goes", () => {
  it("is under its button where it fits there", () => {
    expect(placeMenu(button(100), 300, 800)).toEqual({ top: 146, maxHeight: 646 });
  });

  it("is over its button where it fits only there", () => {
    expect(placeMenu(button(700), 300, 800)).toEqual({ top: 394, maxHeight: 686 });
  });

  it("is on the side with the most room where it fits neither, as tall as that room, where it scrolls", () => {
    expect(placeMenu(button(300), 1168, 860)).toEqual({ top: 346, maxHeight: 506 });
    expect(placeMenu(button(500), 1168, 860)).toEqual({ top: 8, maxHeight: 486 });
  });

  it("lies over its button where neither side has the room of two entries", () => {
    expect(placeMenu(button(60), 400, 160)).toEqual({ top: 8, maxHeight: 144 });
  });
});

// A menu of 24 versions of a project was 1168 px tall on a phone of 860, and its last entries could not be reached.
describe("a menu", () => {
  it("that is longer than the window is no taller than the room beside its button", () => {
    const on = overlaidPage();
    const menu = on.page.getElementById("menu")!;
    Object.assign(menu, { offsetWidth: 220, offsetHeight: 1168 });
    vi.stubGlobal("document", on.page);
    vi.stubGlobal("window", { innerWidth: 412, innerHeight: 860, setTimeout: () => 0 });
    const anchor = { getBoundingClientRect: () => ({ ...button(300), left: 300, right: 340 }), setAttribute: () => {} };
    openMenu(anchor as unknown as Element, [{ icon: "check", label: "Use 4.0.0" }]);
    expect(menu.style).toMatchObject({ top: "346px", maxHeight: "506px", left: "184px" });
    closeMenu();
  });
});
