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
import { FakeElement, FakePage } from "./fake-page";
import { arrived, leaving } from "./page-focus";
import type { Route } from "./route";

// What the page has that a change of page hides or shows: the row of a list, the heading of the details that it opens and their
// back button, the heading of the page, and the title of the top bar of a phone.
let page: FakePage;
let row: FakeElement;
let detailHeading: FakeElement;
let back: FakeElement;
let pageHeading: FakeElement;
let topTitle: FakeElement;

const list: Route = { page: "toolchain", sdk: null, download: false };
const details: Route = { page: "toolchain", sdk: "golang", download: false };

const DETAILS = "#pages > .page.active .pane-detail .detailhead h2";
const PAGE = "#pages > .page.active .pagetitle";

beforeEach(() => {
  page = new FakePage();
  row = page.element("row");
  back = page.element("detailBack");
  detailHeading = page.element("detailHeading");
  pageHeading = page.element("pageHeading");
  topTitle = page.element("pageTitle");
  page.one.set(DETAILS, detailHeading);
  page.one.set(PAGE, pageHeading);
  page.one.set("#pageTitle", topTitle);
  vi.stubGlobal("document", page);
});

afterEach(() => vi.unstubAllGlobals());

// A change of page hides the element that had the focus: the row that was opened, or the back button of the page that was left.
// The focus dropped to the body, so that the next Tab started from the top of the document and nothing announced the new page.
describe("the focus after a change of page", () => {
  it("goes to the heading of the details that a row opened, where the row is hidden", () => {
    row.focus();
    leaving(list, false);
    row.shown = false;
    arrived(details, false);
    expect(page.activeElement).toBe(detailHeading);
    // A heading takes the focus for this, and is no stop of the Tab key.
    expect(detailHeading.tabIndex).toBe(-1);
  });

  it("goes to the heading of the page that is shown, where what had the focus is gone", () => {
    row.focus();
    page.activeElement = page.body;
    arrived({ page: "tasks" }, false);
    expect(page.activeElement).toBe(pageHeading);
    expect(pageHeading.tabIndex).toBe(-1);
  });

  it("is where it was where that is still shown, as a row beside the details or a button of the navigation", () => {
    row.focus();
    leaving(list, false);
    arrived(details, false);
    expect(page.activeElement).toBe(row);
    expect(detailHeading.tabIndex).toBe(0);
  });

  it("goes back to the element that opened the page that is shown again", () => {
    row.focus();
    leaving(list, false);
    row.shown = false;
    arrived(details, false);
    expect(page.activeElement).toBe(detailHeading);
    // Back: the details, and their back button, go, and the list with its row comes again.
    back.focus();
    leaving(details, true);
    back.shown = false;
    row.shown = true;
    arrived(list, true);
    expect(page.activeElement).toBe(row);
  });

  it("goes to the heading of the page that is shown again where what opened it is gone", () => {
    row.focus();
    leaving(list, false);
    row.shown = false;
    arrived(details, false);
    back.focus();
    leaving(details, true);
    back.shown = false;
    // The list has no such row any more, as after a plugin was removed.
    arrived(list, true);
    expect(page.activeElement).toBe(pageHeading);
  });

  it("takes what opened a page from a step forward only, and the last one", () => {
    const other = page.element("other");
    row.focus();
    leaving(list, false);
    other.focus();
    leaving(list, false);
    row.shown = false;
    other.shown = false;
    arrived(details, false);
    other.shown = true;
    back.focus();
    leaving(details, true);
    back.shown = false;
    arrived(list, true);
    expect(page.activeElement).toBe(other);
  });

  it("notes nothing as it goes back: the back button is no opener of the page that it leaves", () => {
    back.focus();
    leaving(details, true);
    back.shown = false;
    // The details are shown again by another way back, from a page that was opened from them.
    arrived(details, true);
    expect(page.activeElement).toBe(detailHeading);
  });

  it("takes the title of the top bar for a first page of a phone, whose own title is not drawn", () => {
    pageHeading.shown = false;
    row.focus();
    row.shown = false;
    arrived({ page: "settings" }, false);
    expect(page.activeElement).toBe(topTitle);
  });

  it("takes no heading of the details for a page that opens none", () => {
    row.focus();
    row.shown = false;
    // The details beside the list show a plugin that the route did not open.
    arrived(list, false);
    expect(page.activeElement).toBe(pageHeading);
  });

  it("goes nowhere where no heading is drawn", () => {
    pageHeading.shown = false;
    topTitle.shown = false;
    row.focus();
    row.shown = false;
    arrived({ page: "overview" }, false);
    expect(page.activeElement).toBe(row);
  });
});
