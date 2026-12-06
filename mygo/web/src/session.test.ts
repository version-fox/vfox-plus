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
import { snack } from "./api";
import { FakePage } from "./fake-page";
import { setLang } from "./i18n";
import { sessionEnded } from "./session";
import { setLive, state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), snack: vi.fn() }));

let page: FakePage;

beforeEach(() => {
  vi.mocked(snack).mockReset();
  state.ended = false;
  state.live = false;
  page = new FakePage();
  page.element("offline");
  vi.stubGlobal("document", page);
  vi.stubGlobal("location", { href: "https://gateway:8080/app#/settings" });
});

afterEach(() => {
  vi.unstubAllGlobals();
  setLang("en");
});

// The computer ended every session with a change that this page made: it cannot go on, and said "Reconnecting…" for ever.
describe("a session that ended", () => {
  it("is noted, so that the page does not try to reconnect to what is gone", () => {
    sessionEnded("Other devices are off.");
    expect(state.ended).toBe(true);
  });

  it("is said in a message that stays, with the button that leads to where the browser pairs again", () => {
    sessionEnded("Other devices are off.");
    expect(snack).toHaveBeenCalledTimes(1);
    const [message, action, onclick, stays] = vi.mocked(snack).mock.calls[0];
    expect([message, action, stays]).toEqual(["Other devices are off.", "Pair again", true]);
    onclick!();
    expect(location.href).toBe("/");
  });

  // The stream of the events of a device that is revoked ends before the answer of the request that revoked it arrives: the page
  // has said that it reconnects by then.
  it("takes away the banner that says that the page reconnects, where it was shown already", () => {
    setLive(false);
    expect(page.getElementById("offline")!.hidden).toBe(false);
    sessionEnded("Gateway was revoked.");
    expect(page.getElementById("offline")!.hidden).toBe(true);
  });

  it("says the button in the language of the page", () => {
    setLang("zh");
    sessionEnded("其他设备已停止访问。");
    expect(vi.mocked(snack).mock.calls[0][1]).toBe("重新配对");
  });
});
