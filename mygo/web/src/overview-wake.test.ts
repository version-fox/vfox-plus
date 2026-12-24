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

// What the pages of the overview and of the notices say to their marks once they are drawn: the first drawing of a visit is the page that is
// shown, which has its marks come awake for their entrance again; any other drawing only keeps them following what touches them.

import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeDoc, FakeEl } from "./overview-fake";

// What `afterOverview` and `afterNotices` ask of the marks is what is read: the marks themselves are held by calm.test.ts.
vi.mock("./calm", async (original) => ({ ...(await original<typeof import("./calm")>()), wireCalm: vi.fn(() => []) }));
import { wireCalm } from "./calm";
import { afterNotices, afterOverview, beginNoticesVisit, beginVisit } from "./overview-motion";
import { forgetRows } from "./row-memory";

const page = new FakeDoc();
const asElement = (node: FakeEl): HTMLElement => node as unknown as HTMLElement;
/** What each call asked of the marks: the host that they use (none: the browser's) and whether the page is shown. */
const asked = () => vi.mocked(wireCalm).mock.calls.map(([, host, entering]) => [host, entering]);

beforeEach(() => {
  vi.mocked(wireCalm).mockClear();
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  forgetRows();
});

describe("the marks of the pages of the overview and of the notices", () => {
  it("come awake for their entrance as the overview is shown, and only follow what touches them as it is drawn again", () => {
    const root = new FakeEl(page);
    afterOverview({ first: true, spinning: false, motion: undefined }, asElement(root));
    afterOverview({ first: false, spinning: false, motion: undefined }, asElement(root));
    afterOverview({ first: false, spinning: true, motion: undefined }, asElement(root));
    expect(asked()).toEqual([
      [undefined, true],
      [undefined, false],
      [undefined, false],
    ]);
    // And as it is shown again.
    vi.mocked(wireCalm).mockClear();
    afterOverview({ first: true, spinning: false, motion: undefined }, asElement(root));
    expect(asked()).toEqual([[undefined, true]]);
  });

  it("come awake for their entrance as the page of the notices is shown, and not as it is drawn again", () => {
    const root = new FakeEl(page);
    afterNotices(asElement(root), true);
    afterNotices(asElement(root), false);
    afterNotices(asElement(root));
    expect(asked()).toEqual([
      [undefined, true],
      [undefined, false],
      [undefined, false],
    ]);
  });

  it("are asked of for a visit of each page of its own: the notices are shown when the overview is not, and the other way round", () => {
    // The frame has every list forget what it drew as a page is shown: the drawing after that is a first one, for each page that draws.
    expect([beginVisit(), beginNoticesVisit(), beginVisit(), beginNoticesVisit()]).toEqual([true, true, false, false]);
    forgetRows();
    expect([beginNoticesVisit(), beginVisit(), beginNoticesVisit()]).toEqual([true, true, false]);
  });
});
