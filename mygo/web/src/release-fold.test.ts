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
import { api, type Release } from "./api";
import { drawn } from "./fake-page";
import { releaseRow, releaseState } from "./release";
import { forgetRows } from "./row-memory";
import { settingsPage } from "./settings";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn() }));
vi.mock("./data", () => ({ loadInventory: vi.fn(), loadProjects: vi.fn(), loadStorage: vi.fn(), refreshAll: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

// The row of the About group for the newest release comes after the page was shown (the computer is asked as the group is opened): it
// grows in on the spring of the lists of the page, and a page that is shown with the answer has it in place (rows.ts).

const newest: Release = { current: "0.1.0", version: "0.2.0", newer: true, notes: ["- a fix"] };
const timers: (() => void)[] = [];
const row = () => drawn(releaseRow()).replace(/\s+/g, " ");

beforeEach(() => {
  timers.length = 0;
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  vi.stubGlobal("window", { setTimeout: (run: () => void) => timers.push(run), clearTimeout: () => {} });
  vi.stubGlobal("getComputedStyle", () => ({ getPropertyValue: (name: string) => (name === "--sp-default-spatial-t" ? "487ms" : "") }));
  vi.stubGlobal("document", { documentElement: {} });
  vi.mocked(api).mockReset();
  releaseState.release = null;
  releaseState.missing = false;
  forgetRows();
});

afterEach(() => vi.unstubAllGlobals());

describe("the row of the newest release", () => {
  it("is nothing where the computer has none", () => {
    expect(row()).toBe("");
  });

  it("is in place where the page is shown with the answer already", () => {
    releaseState.release = newest;
    const markup = row();
    expect(markup).toMatch(/^<div class=nrow \?inert=false aria-hidden=><div class="nclip"><button type="button" class="item setting" id="aboutRelease"/);
    expect(markup).not.toMatch(/arriving|leaving/);
  });

  it("grows in where the answer comes after the page was shown, as one row of the list", () => {
    row();
    releaseState.release = newest;
    const markup = row();
    expect(markup).toMatch(/^<div class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><button type="button" class="item setting" id="aboutRelease"/);
    expect(markup).toContain("Update 0.2.0 available");
    // It stays what it is, which the style sheet plays once, while the page is drawn again.
    expect(row()).toBe(markup);
  });

  it("folds away where the answer goes, with what it said, and is gone once its fold is over", () => {
    releaseState.release = newest;
    row();
    releaseState.release = null;
    const markup = row();
    expect(markup).toMatch(/^<div class=nrow leaving \?inert=true aria-hidden=true><div class="nclip"><button type="button" class="item setting" id="aboutRelease"/);
    expect(markup).toContain("Update 0.2.0 available");
    expect(timers).toHaveLength(1);
    timers[0]();
    expect(row()).toBe("");
  });

  it("is in place at once for a person who asks for less motion", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    row();
    releaseState.release = newest;
    expect(row()).not.toMatch(/arriving|leaving/);
    releaseState.release = null;
    expect(row()).toBe("");
    expect(timers).toHaveLength(0);
  });
});

describe("the list of the About group", () => {
  it("is a list of rows that fold, so that the rows that follow the release follow it as it grows", () => {
    state.web = null;
    const about = drawn(settingsPage()).replace(/\s+/g, " ");
    expect(about).toContain('<div class="list nlist" id="aboutList">');
  });
});
