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

// What the frame hands to the motions as it is drawn (chrome.ts): the pill goes to the destination that is open in both navigations, with every
// frame, and the badge and the icons of the destinations play what they do once it has (nav-motion.ts); the rail wakes when the destination
// changes and not when it is drawn again; the elements of a page enter once for a page, after the page is drawn, along the axis that the change
// has; and the title of the bar of a phone rises when its name changes, and not as it is first shown. The motions have their tests (rail-motion,
// nav-motion, rail-life, page-motion, motion); here they are spies.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FakePage } from "./fake-page";

const seen = vi.hoisted(() => ({
  placed: [] as unknown[],
  settled: [] as unknown[],
  order: [] as string[],
  stirred: 0,
  entered: [] as unknown[][],
  risen: [] as unknown[][],
}));

vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));
vi.mock("./rail-motion", () => ({
  place: (nav: unknown) => {
    seen.placed.push(nav);
    seen.order.push("place");
  },
  snap: () => {},
  glideRail: (_rail: unknown, change: () => void) => change(),
}));
vi.mock("./nav-motion", () => ({
  settleNav: (nav: unknown) => {
    seen.settled.push(nav);
    seen.order.push("settle");
  },
}));
vi.mock("./rail-life", () => ({ startRailLife: () => {}, stirRail: () => void (seen.stirred += 1) }));
vi.mock("./page-motion", () => ({ enterPage: (...args: unknown[]) => void seen.entered.push(args) }));
vi.mock("./motion", async (original) => ({
  ...(await original<typeof import("./motion")>()),
  enter: (...args: unknown[]) => {
    seen.risen.push(args);
    return undefined;
  },
}));

beforeEach(() => {
  seen.placed.length = 0;
  seen.settled.length = 0;
  seen.order.length = 0;
  seen.stirred = 0;
  seen.entered.length = 0;
  seen.risen.length = 0;
});

afterEach(() => {
  vi.unstubAllGlobals();
});

// The frame as it was before anything was drawn: a module of its own (what it remembers of the last frame is in the module), and the page of the frame.
async function frame(animates = true) {
  vi.resetModules();
  const chrome = await import("./chrome");
  const { state } = await import("./state");
  const page = new FakePage();
  const ids = ["railNav", "barNav", "pageTitle", "offlineText", "railToggle", "rail", "pages"];
  const elements = Object.fromEntries(ids.map((id) => [id, page.element(id)]));
  if (animates) (elements.pageTitle as unknown as { animate: () => void }).animate = () => {};
  vi.stubGlobal("document", page);
  return { renderChrome: chrome.renderChrome, state, page, elements };
}

describe("the pill of the navigation", () => {
  it("goes to the destination that is open, in the rail and in the bar, with every frame that is drawn", async () => {
    const { renderChrome, state, elements } = await frame();
    state.route = { page: "overview" };
    state.destination = "overview";
    renderChrome();
    expect(seen.placed).toEqual([elements.railNav, elements.barNav]);
    renderChrome();
    expect(seen.placed).toEqual([elements.railNav, elements.barNav, elements.railNav, elements.barNav]);
  });
});

describe("the badge and the icons of the navigation", () => {
  it("play what they do for the rail and for the bar, once both are drawn and their pills are where they go, with every frame that is drawn", async () => {
    const { renderChrome, state, elements } = await frame();
    state.route = { page: "overview" };
    state.destination = "overview";
    renderChrome();
    expect(seen.settled).toEqual([elements.railNav, elements.barNav]);
    expect(seen.order).toEqual(["place", "place", "settle", "settle"]);
    // The motion remembers what it showed: the frame hands it the navigation each time, and it plays what is new.
    renderChrome();
    expect(seen.settled).toEqual([elements.railNav, elements.barNav, elements.railNav, elements.barNav]);
  });
});

describe("the rail", () => {
  it("wakes when the destination changes, and not when it is drawn again", async () => {
    const { renderChrome, state } = await frame();
    state.route = { page: "overview" };
    state.destination = "overview";
    renderChrome();
    renderChrome();
    expect(seen.stirred).toBe(1);
    state.route = { page: "settings" };
    state.destination = "settings";
    renderChrome();
    expect(seen.stirred).toBe(2);
    renderChrome();
    expect(seen.stirred).toBe(2);
  });
});

describe("the page that comes", () => {
  it("has its elements enter once the page is drawn, once for a page however often the frame is drawn, along the axis of the change", async () => {
    const { renderChrome, state, page, elements } = await frame();
    state.route = { page: "overview" };
    state.destination = "overview";
    renderChrome();
    // Not while the frame is drawn: once the page has been.
    expect(seen.entered).toHaveLength(0);
    await Promise.resolve();
    expect(seen.entered).toEqual([[elements.pages, undefined]]);
    renderChrome();
    await Promise.resolve();
    expect(seen.entered).toHaveLength(1);
    page.documentElement.dataset.motion = "forward";
    state.route = { page: "settings" };
    state.destination = "settings";
    renderChrome();
    await Promise.resolve();
    expect(seen.entered).toEqual([
      [elements.pages, undefined],
      [elements.pages, "forward"],
    ]);
  });

  it("is told of a page that is another of the same destination, as the route says", async () => {
    const { renderChrome, state, elements } = await frame();
    state.route = { page: "toolchain", sdk: null, download: false };
    state.destination = "toolchain";
    renderChrome();
    await Promise.resolve();
    state.route = { page: "toolchain", sdk: "java", download: false };
    renderChrome();
    await Promise.resolve();
    expect(seen.entered).toEqual([
      [elements.pages, undefined],
      [elements.pages, undefined],
    ]);
  });
});

describe("the title of the bar of a phone", () => {
  it("rises when its name changes, and not as it is first shown or while it stays", async () => {
    const { renderChrome, state, elements } = await frame();
    state.route = { page: "overview" };
    state.destination = "overview";
    renderChrome();
    expect(elements.pageTitle.textContent).toBe("Overview");
    expect(seen.risen).toEqual([]);
    renderChrome();
    expect(seen.risen).toEqual([]);
    state.route = { page: "settings" };
    state.destination = "settings";
    renderChrome();
    expect(elements.pageTitle.textContent).toBe("Settings");
    expect(seen.risen).toEqual([[elements.pageTitle, 0]]);
    renderChrome();
    expect(seen.risen).toHaveLength(1);
  });

  it("changes its name and moves nothing where the browser cannot animate", async () => {
    const { renderChrome, state, elements } = await frame(false);
    state.route = { page: "overview" };
    state.destination = "overview";
    renderChrome();
    state.route = { page: "settings" };
    state.destination = "settings";
    renderChrome();
    expect(elements.pageTitle.textContent).toBe("Settings");
    expect(seen.risen).toEqual([]);
  });
});
