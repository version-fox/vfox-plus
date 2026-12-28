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
import { api, ApiError, showError, type WebState } from "./api";
import { loadInventory } from "./data";
import { allBound, bound, drawn } from "./fake-page";
import { setLang, tf } from "./i18n";
import { openMenu, openSheet, type MenuItem, type Sheet } from "./overlay";
import { settingsPage, showPairing } from "./settings";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn() }));
vi.mock("./data", () => ({ loadInventory: vi.fn(), loadProjects: vi.fn(), loadStorage: vi.fn(), refreshAll: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const web: WebState = {
  remote: true,
  port: 8369,
  error: "",
  listening: true,
  addresses: ["192.168.1.20", "10.0.0.2"],
  publicAddress: "",
  fingerprint: "C1:32:60",
  lightweight: false,
};

/** The sheet that was opened last. */
const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
const close = vi.fn();
const view = () => sheet().body(close);

beforeEach(() => {
  forgetRows();
  vi.mocked(api).mockReset();
  vi.mocked(openSheet).mockReset();
  vi.mocked(openMenu).mockReset();
  vi.mocked(loadInventory).mockReset();
  vi.mocked(showError).mockReset();
  close.mockReset();
  state.web = web;
  state.pairing = null;
  state.inventory = {
    vfox: { availability: "ready", version: "1.1.0" },
    installed: { value: [] },
    registry: { value: [] },
    config: { value: [{ Key: "registry.address", Value: "https://old.example" }, { Key: "path.preserve", Value: "[]", List: true }] },
  };
});

afterEach(() => {
  vi.unstubAllGlobals();
  setLang("en");
});

// The configuration of vfox was edited in the prompt() of the browser, which says nothing of a value that vfox refuses.
describe("editing a key of the configuration of vfox", () => {
  async function edit(key: string): Promise<MenuItem[]> {
    const more = bound(settingsPage(), `data-more=`, "@click=") as (event: unknown) => void;
    more({ currentTarget: key });
    return vi.mocked(openMenu).mock.lastCall![1];
  }

  const type = (value: string) => (bound(view(), 'id="configValue"', "@input=") as (event: unknown) => void)({ target: { value } });
  const submit = () => (bound(view(), "<form", "@submit=") as (event: unknown) => Promise<void>)({ preventDefault: () => {} });

  it("is done in a dialog with a field, which starts with the value", async () => {
    vi.stubGlobal("prompt", vi.fn());
    (await edit("registry.address"))[0].onclick!();
    expect(prompt).not.toHaveBeenCalled();
    expect(sheet().title()).toBe("Plugin registry");
    expect(bound(view(), 'id="configValue"', ".value=")).toBeDefined();
    type(" https://new.example ");
    await submit();
    expect(api).toHaveBeenCalledWith("/api/config", { method: "PUT", body: JSON.stringify({ key: "registry.address", value: "https://new.example" }) });
    expect(loadInventory).toHaveBeenCalled();
    expect(close).toHaveBeenCalled();
  });

  it("resets a key whose field is emptied, as the desktop does", async () => {
    (await edit("registry.address"))[0].onclick!();
    type("");
    await submit();
    expect(api).toHaveBeenCalledWith("/api/config?key=registry.address", { method: "DELETE" });
  });

  it("keeps the dialog open with what the computer says where it refuses the value", async () => {
    (await edit("registry.address"))[0].onclick!();
    vi.mocked(api).mockRejectedValue(new ApiError("invalid address", 400));
    type("nonsense");
    await submit();
    expect(close).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("invalid address");
    type("nonsense2");
    expect(drawn(view())).not.toContain("invalid address");
  });
});

// The code was drawn in the page below the settings, with two buttons and the triangle of <details>.
describe("pairing a phone", () => {
  it("shows the code in a dialog with the link and the fingerprint, and makes another on request", async () => {
    vi.mocked(api).mockImplementation(async () => ({ url: "https://192.168.1.20:8369/auth/connect/abc", svg: "<svg/>", host: "" }));
    await showPairing();
    expect(api).toHaveBeenCalledWith("/api/web/pairing", { method: "POST", body: JSON.stringify({ host: "" }) });
    expect(sheet().title()).toBe("Pair a phone");
    const shown = drawn(view());
    expect(shown).toContain("data:image/svg+xml");
    expect(shown).toContain("https://192.168.1.20:8369/auth/connect/abc");
    expect(shown).toContain("C1:<wbr>32:<wbr>60");
    expect(shown).not.toContain("<details");
    for (const id of ["pairNew", "pairCopy", "pairClose"]) expect(shown).toContain(`id="${id}"`);
    (bound(view(), 'id="pairNew"', "@click=") as () => void)();
    expect(api).toHaveBeenLastCalledWith("/api/web/pairing", { method: "POST", body: JSON.stringify({ host: "192.168.1.20" }) });
    sheet().onClose!();
    expect(state.pairing).toBeNull();
  });

  // The code takes the computer a moment: its dialog came over the page that the person had gone to meanwhile.
  it("opens no dialog once the page is left", async () => {
    let answer!: (value: unknown) => void;
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => (answer = resolve)));
    state.route = { page: "settings" };
    const shown = showPairing();
    state.route = { page: "overview" };
    answer({ url: "https://192.168.1.20:8369/auth/connect/abc", svg: "<svg/>", host: "" });
    await shown;
    expect(openSheet).not.toHaveBeenCalled();
    expect(state.pairing).toBeNull();
  });

  it("opens no dialog where the computer makes no code", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("no address", 503));
    await showPairing();
    expect(openSheet).not.toHaveBeenCalled();
    expect(showError).toHaveBeenCalledWith("no address");
  });
});

// The switch of the lightweight mode moved only once the computer had answered.
describe("the lightweight mode", () => {
  it("moves at once, and back where the computer refuses it", async () => {
    let refuse!: (error: Error) => void;
    vi.mocked(api).mockImplementation(() => new Promise((_, reject) => (refuse = reject)));
    // The switch of the lightweight mode is the second of the page, after that of the other devices.
    (allBound(settingsPage(), 'role="switch"', "@click=")[1] as () => void)();
    expect(state.web!.lightweight).toBe(true);
    refuse(new ApiError("no", 400));
    await vi.waitFor(() => expect(state.web!.lightweight).toBe(false));
    expect(showError).toHaveBeenCalledWith("no");
  });

  /** Presses the switch, which does its work after the press returns: it is done where the page has said what the computer answered. */
  async function press(): Promise<void> {
    (allBound(settingsPage(), 'role="switch"', "@click=")[1] as () => void)();
    await vi.waitFor(() => expect(showError).toHaveBeenCalled());
  }

  // The computer changes the mode and then tries to write the settings that say so: where it cannot it answers 500 settingsNotSaved, with the change
  // in force until vfox+ ends (pair/webapi.go changeWeb). The page that took the switch back said the opposite of the computer, which the desktop
  // does not: it shows the new state and says that the settings were not kept (a.settingsSaved).
  it.each(["en", "zh"] as const)("stays where the computer has it where the computer used the change and could not save it, and says so, in %s", async (language) => {
    setLang(language);
    const reason = "the disk is full";
    const words = tf("refusalSettingsNotSaved", { reason });
    for (const was of [false, true]) {
      vi.mocked(showError).mockReset();
      state.web = { ...web, lightweight: was };
      vi.mocked(api).mockRejectedValue(new ApiError(words, 500, "settingsNotSaved", { reason }));
      await press();
      expect(state.web!.lightweight, `from ${was}`).toBe(!was);
      expect(showError).toHaveBeenCalledTimes(1);
      expect(showError).toHaveBeenCalledWith(words);
      expect(words).toContain(reason);
    }
  });

  it("goes back for any other refusal, also a 500, and keeps what another change set meanwhile", async () => {
    for (const refusal of [new ApiError("failed", 500, "serverFailed"), new ApiError("failed", 500), new ApiError("port", 409, "portUnavailable")]) {
      vi.mocked(showError).mockReset();
      state.web = { ...web, lightweight: false };
      vi.mocked(api).mockImplementation(async () => {
        // Another change sets the port while this one is under way.
        state.web = { ...state.web!, port: 9000 };
        throw refusal;
      });
      await press();
      expect(state.web, refusal.message).toMatchObject({ lightweight: false, port: 9000 });
      expect(showError).toHaveBeenCalledWith(refusal.message);
    }
  });
});

describe("the settings", () => {
  // Quit vfox+ was outlined text in the colour of errors on the web alone: the desktop and the phone have a tonal button, since the
  // confirmation that it asks is the one in the colour of errors.
  it("have Quit vfox+ as a tonal button, as the desktop and the phone have, while the lightweight mode is on", () => {
    expect(drawn(settingsPage())).not.toContain('id="webQuit"');
    state.web = { ...state.web!, lightweight: true };
    const page = drawn(settingsPage());
    expect(page).toContain('class="btn tonal" id="webQuit"');
    expect(page).not.toContain('class="btn danger" id="webQuit"');
  });

  it("are rows of segmented lists, with titles of rows and choices of one", () => {
    const page = drawn(settingsPage());
    expect(page).toContain('class="item setting"');
    expect(page).not.toMatch(/rowitem|t-title-m|confrow|class="pane"/);
    expect(page).toContain('class="seg" id=langSeg role="group"');
  });
});
