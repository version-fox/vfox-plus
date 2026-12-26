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
import { api, ApiError, confirmDlg, showError, type Device, type WebState } from "./api";
import { allBound, bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { sessionEnded } from "./session";
import { settingsPage } from "./settings";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), confirmDlg: vi.fn(), showError: vi.fn(), snack: vi.fn() }));
vi.mock("./data", () => ({ loadInventory: vi.fn(), refreshAll: vi.fn() }));
vi.mock("./session", () => ({ sessionEnded: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const web: WebState = {
  remote: true,
  port: 8369,
  error: "",
  listening: true,
  addresses: ["192.168.1.20"],
  publicAddress: "",
  fingerprint: "C1:32:60",
  lightweight: false,
};

const page = () => settingsPage();
// The switches of the connections, in the order of the page: other devices, then the lightweight mode.
const switches = () => allBound(page(), 'role="switch"', "@click=") as (() => Promise<void>)[];
const typePort = (value: string) => (bound(page(), 'id="webPort"', "@input=") as (event: unknown) => void)({ target: { value } });
const leavePort = (value: string) => (bound(page(), 'id="webPort"', "@change=") as (event: unknown) => Promise<void>)({ target: { value } });
const portField = () => (bound(page(), 'id="webPort"', ".value=") as { values: string[] }).values[0];
const puts = () => vi.mocked(api).mock.calls.filter(([path, init]) => path === "/api/web" && init?.method === "PUT").map(([, init]) => JSON.parse(String(init!.body)));
const asked = () => vi.mocked(confirmDlg).mock.calls[0];
// What the computer answers where it put a change in force and could not write the settings that say so.
const unsavedWords = "vfox+ made the change and could not save the settings.";
const notSaved = () => new ApiError(unsavedWords, 500, "settingsNotSaved");

beforeEach(() => {
  forgetRows();
  vi.mocked(api)
    .mockReset()
    .mockImplementation(async (path: string, init?: RequestInit) => (path === "/api/web" && init?.method === "PUT" ? { ...state.web, ...JSON.parse(String(init.body)) } : {}));
  vi.mocked(confirmDlg).mockReset().mockResolvedValue(true);
  vi.mocked(showError).mockReset();
  vi.mocked(sessionEnded).mockReset();
  state.web = { ...web };
  state.devices = null;
  state.devicesUnsupported = false;
  state.pairing = null;
});

afterEach(() => setLang("en"));

// Switching other devices off applied at once: the page said "Reconnecting…", every paired device had to pair again, and nothing
// said so before. The phone asks, and the question says that the phone loses its connection with the others.
describe("turning other devices off", () => {
  it("asks first, in a question of the destructive kind that says that this browser and every paired device pair again", async () => {
    await switches()[0]();
    expect(asked()).toEqual([
      "Stop other devices?",
      "This browser and every paired device lose their connection, and must pair again with a new link.",
      "Stop",
      true,
    ]);
  });

  it("changes nothing where the question is declined", async () => {
    vi.mocked(confirmDlg).mockResolvedValue(false);
    await switches()[0]();
    expect(puts()).toEqual([]);
    expect(state.web?.remote).toBe(true);
    expect(sessionEnded).not.toHaveBeenCalled();
  });

  it("turns them off once it is accepted, and says that this browser lost its connection, where it pairs again", async () => {
    await switches()[0]();
    expect(puts()).toEqual([{ remote: false }]);
    expect(state.web?.remote).toBe(false);
    expect(sessionEnded).toHaveBeenCalledWith(
      "Other devices are off, and this browser has lost its connection.",
    );
  });

  it("says what the computer refuses with, and the page goes on, where it refuses", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("the computer did not answer", 502));
    await switches()[0]();
    expect(showError).toHaveBeenCalledWith("the computer did not answer");
    expect(sessionEnded).not.toHaveBeenCalled();
    expect(state.web?.remote).toBe(true);
  });

  // The computer turns them off and cannot write the settings that say so: it answers 500 settingsNotSaved and ends the sessions all the same
  // (pair/webapi.go changeWeb). The page said the error and went on as if they were on, with a session that had ended.
  it("goes on as for a change that was taken where the computer could not save it, and says that", async () => {
    vi.mocked(api).mockRejectedValue(notSaved());
    await switches()[0]();
    expect(showError).toHaveBeenCalledWith(unsavedWords);
    expect(sessionEnded).toHaveBeenCalledWith("Other devices are off, and this browser has lost its connection.");
    expect(state.web?.remote).toBe(false);
  });

  it("asks in the language of the page", async () => {
    setLang("zh");
    await switches()[0]();
    expect(asked().slice(0, 3)).toEqual([
      "停止其他设备的访问？",
      "这个浏览器和所有已配对的设备都会断开连接，需要用新链接重新配对。",
      "停止",
    ]);
  });
});

describe("allowing other devices", () => {
  it("asks first, without the question of the destructive kind, and ends no session", async () => {
    state.web = { ...web, remote: false, listening: false };
    await switches()[0]();
    expect(asked()[0]).toBe("Allow other devices?");
    expect(asked()[3]).toBe(false);
    expect(puts()).toEqual([{ remote: true }]);
    expect(sessionEnded).not.toHaveBeenCalled();
  });

  it("shows them as allowed where the computer could not save it, and says that", async () => {
    state.web = { ...web, remote: false, listening: false };
    vi.mocked(api).mockRejectedValue(notSaved());
    await switches()[0]();
    expect(showError).toHaveBeenCalledWith(unsavedWords);
    expect(state.web?.remote).toBe(true);
    expect(sessionEnded).not.toHaveBeenCalled();
  });
});

describe("the lightweight mode", () => {
  it("is switched at once, since it ends no session", async () => {
    await switches()[1]();
    expect(confirmDlg).not.toHaveBeenCalled();
    expect(puts()).toEqual([{ lightweight: true }]);
    expect(sessionEnded).not.toHaveBeenCalled();
  });
});

// The port changed when the field was left, with no question, and a port that was in use locked the device out.
describe("changing the port", () => {
  it("asks first, in a question of the destructive kind that says that this browser and every paired device pair again", async () => {
    typePort("9444");
    await leavePort("9444");
    expect(asked()).toEqual([
      "Use port 9444?",
      "This browser and every paired device lose their connection, and must pair again with a new link.",
      "Change port",
      true,
    ]);
  });

  it("changes nothing where the question is declined, and the field holds the port that is set", async () => {
    vi.mocked(confirmDlg).mockResolvedValue(false);
    typePort("9444");
    await leavePort("9444");
    expect(puts()).toEqual([]);
    expect(portField()).toBe("8369");
    expect(sessionEnded).not.toHaveBeenCalled();
  });

  it("moves to the port once it is accepted, and says that this browser lost its connection, where it pairs again", async () => {
    typePort("9444");
    await leavePort("9444");
    expect(puts()).toEqual([{ port: 9444 }]);
    expect(sessionEnded).toHaveBeenCalledWith("vfox+ listens on port 9444 now, and this browser has lost its connection. Pair it again with a new link.");
  });

  it("moves to the port where the computer could not save it, says that, and says that this browser lost its connection", async () => {
    vi.mocked(api).mockRejectedValue(notSaved());
    typePort("9444");
    await leavePort("9444");
    expect(showError).toHaveBeenCalledWith(unsavedWords);
    expect(sessionEnded).toHaveBeenCalledWith("vfox+ listens on port 9444 now, and this browser has lost its connection. Pair it again with a new link.");
    expect(portField()).toBe("9444");
    // It is no refusal of the port, which the settings would say beside the field.
    expect(drawn(page())).not.toContain(unsavedWords);
  });

  // 409 portUnavailable: nothing was saved, and the device stays paired.
  it("shows the refusal for a port that cannot be listened on in the settings, and puts the port that is set back in the field", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("Cannot listen on port 9444: bind: address already in use. Nothing was changed.", 409, "portUnavailable", { port: "9444", reason: "bind: address already in use" }));
    typePort("9444");
    await leavePort("9444");
    expect(portField()).toBe("8369");
    const shown = drawn(page());
    expect(shown).toContain('role="alert">Cannot listen on port 9444: bind: address already in use. Nothing was changed.');
    expect(sessionEnded).not.toHaveBeenCalled();
    expect(showError).not.toHaveBeenCalled();
    expect(state.web?.port).toBe(8369);
  });

  it("forgets the refusal once the port is edited again", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("Cannot listen on port 9444: in use. Nothing was changed.", 409, "portUnavailable"));
    typePort("9444");
    await leavePort("9444");
    expect(drawn(page())).toContain("Cannot listen on port 9444");
    typePort("9445");
    expect(drawn(page())).not.toContain("Cannot listen on port 9444");
    expect(drawn(page())).toContain("Allow it in the firewall.");
  });

  it("asks nothing where the port is the one that is set", async () => {
    typePort("8369");
    await leavePort("8369");
    expect(confirmDlg).not.toHaveBeenCalled();
    expect(puts()).toEqual([]);
  });

  it("says before it asks that a port is none, with the range, and keeps the port that is set", async () => {
    for (const value of ["80", "abc", "", "65536", "8369.5"]) {
      typePort(value);
      await leavePort(value);
      expect(drawn(page()), value).toContain("Choose a port between 1024 and 65535.");
      expect(portField()).toBe("8369");
    }
    expect(confirmDlg).not.toHaveBeenCalled();
    expect(puts()).toEqual([]);
  });

  it("asks in the language of the page", async () => {
    setLang("zh");
    typePort("9444");
    await leavePort("9444");
    expect(asked().slice(0, 3)).toEqual([
      "改用端口 9444？",
      "这个浏览器和所有已配对的设备都会断开连接，需要用新链接重新配对。",
      "更改端口",
    ]);
  });
});

describe("the paired devices in the settings", () => {
  const device = (over: Partial<Device>): Device => ({ id: "a", kind: "gateway", pairedAt: "2026-12-01T09:00:00Z", lastSeenAt: "2026-12-01T10:15:00Z", current: true, ...over });

  it("are a group of their own after the connections, and before the application", () => {
    state.devices = [device({})];
    const shown = drawn(page());
    expect(shown.indexOf('id="webCard"')).toBeLessThan(shown.indexOf('id="devicesCard"'));
    expect(shown.indexOf('id="devicesCard"')).toBeLessThan(shown.indexOf('id="appList"'));
    expect(shown).toContain("Paired devices");
  });

  it("are not a group while the computer has not said them", () => {
    expect(drawn(page())).not.toContain('id="devicesCard"');
  });
});
