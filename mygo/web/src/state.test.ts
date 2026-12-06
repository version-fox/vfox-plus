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
import { FakePage } from "./fake-page";
import { setLive, state } from "./state";

let page: FakePage;

beforeEach(() => {
  page = new FakePage();
  page.element("offline");
  vi.stubGlobal("document", page);
  state.ended = false;
  state.live = false;
});

afterEach(() => vi.unstubAllGlobals());

const banner = () => page.getElementById("offline")!;

describe("whether the events of the application arrive", () => {
  it("hides the banner that says that the page reconnects while they do, and shows it while they do not", () => {
    setLive(false);
    expect(banner().hidden).toBe(false);
    setLive(true);
    expect(banner().hidden).toBe(true);
    expect(state.live).toBe(true);
  });

  // The session of this browser ended with a change that the page asked for, and said so: the page does not reconnect to what is
  // gone, and a banner that says that it does would be wrong.
  it("shows no banner of a reconnection once the session ended", () => {
    state.ended = true;
    setLive(false);
    expect(banner().hidden).toBe(true);
    expect(state.live).toBe(false);
  });
});
