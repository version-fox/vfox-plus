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

// The list shows times in the time of the browser; the tests are in UTC.
process.env.TZ = "UTC";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetRows } from "./row-memory";
import { api, ApiError, confirmDlg, showError, type Device } from "./api";
import { deviceLines, deviceName, devicesSection, deviceTime, endsThisConnection, loadDevices } from "./devices";
import { allBound, bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { sessionEnded } from "./session";
import { state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), confirmDlg: vi.fn(), showError: vi.fn() }));
vi.mock("./session", () => ({ sessionEnded: vi.fn() }));

const device = (over: Partial<Device>): Device => ({
  id: "9f2c41d0a7b3e586",
  kind: "phone",
  name: "Pixel 9",
  address: "192.168.1.20",
  pairedAt: "2026-12-01T09:00:00Z",
  lastSeenAt: "2026-12-01T10:15:00Z",
  current: false,
  ...over,
});

// The gateway that this page is connected through, which invited a phone; and a browser that the computer paired itself.
const gateway = device({ id: "gw", kind: "gateway", name: undefined, address: "172.17.0.2", current: true });
const phone = device({ id: "ph", invitedBy: "gw" });
const browser = device({ id: "br", kind: "browser", name: "Firefox · Windows", address: "192.168.1.30" });

beforeEach(() => {
  forgetRows();
  vi.mocked(api).mockReset();
  vi.mocked(confirmDlg).mockReset().mockResolvedValue(true);
  vi.mocked(showError).mockReset();
  vi.mocked(sessionEnded).mockReset();
  state.devices = [gateway, phone, browser];
  state.devicesError = "";
  state.devicesUnsupported = false;
});

afterEach(() => setLang("en"));

describe("what a device is called", () => {
  it("is its kind, and what else it says of itself after a dot", () => {
    expect(deviceName(browser)).toBe("Browser · Firefox · Windows");
    expect(deviceName(phone)).toBe("Phone · Pixel 9");
    expect(deviceName(gateway)).toBe("Gateway");
    expect(deviceName(device({ kind: "other", name: "curl" }))).toBe("Other device · curl");
    // A kind that a newer computer names is an other device.
    expect(deviceName(device({ kind: "toaster", name: undefined }))).toBe("Other device");
  });

  it("is said in the language of the page", () => {
    setLang("zh");
    expect(deviceName(browser)).toBe("浏览器 · Firefox · Windows");
    expect(deviceName(gateway)).toBe("网关");
  });
});

describe("the lines under a device", () => {
  it("say when it paired and was seen last, in one way in every language, from where, and who invited it", () => {
    expect(deviceTime("2026-12-01T09:00:00Z")).toBe("2026-12-01 09:00");
    expect(deviceLines(phone, state.devices!)).toEqual(["Paired 2026-12-01 09:00 · last seen 2026-12-01 10:15", "From 192.168.1.20", "Invited by Gateway"]);
    expect(deviceLines(gateway, state.devices!)).toEqual(["Paired 2026-12-01 09:00 · last seen 2026-12-01 10:15", "From 172.17.0.2"]);
  });

  it("say that the device that invited it is paired no longer, where it is not listed", () => {
    expect(deviceLines(device({ invitedBy: "gone" }), state.devices!)[2]).toBe("Invited by a device that is no longer paired");
  });

  it("leave out where it paired from, where the computer does not say", () => {
    expect(deviceLines(device({ address: undefined }), [])).toHaveLength(1);
  });

  it("are said in the language of the page", () => {
    setLang("zh");
    expect(deviceLines(phone, state.devices!)).toEqual(["配对于 2026-12-01 09:00 · 最近活动 2026-12-01 10:15", "来自 192.168.1.20", "由“网关”邀请"]);
  });

  it("show a time that is none as the computer wrote it", () => {
    expect(deviceTime("never")).toBe("never");
  });
});

describe("which revocation ends the connection of the page", () => {
  it("is that of the device that the page is connected through, and of one that invited it, through others too", () => {
    expect(endsThisConnection(gateway, state.devices!)).toBe(true);
    expect(endsThisConnection(phone, state.devices!)).toBe(false);
    expect(endsThisConnection(browser, state.devices!)).toBe(false);
    const chain = [device({ id: "root" }), device({ id: "mid", invitedBy: "root" }), device({ id: "me", invitedBy: "mid", current: true })];
    expect(endsThisConnection(chain[0], chain)).toBe(true);
    expect(endsThisConnection(chain[1], chain)).toBe(true);
  });

  it("is none where no device is the current one, or the invitations go round", () => {
    expect(endsThisConnection(phone, [device({ id: "a", invitedBy: "b" }), device({ id: "b", invitedBy: "a" })])).toBe(false);
    const loop = [device({ id: "a", invitedBy: "b" }), device({ id: "b", invitedBy: "a", current: true })];
    expect(endsThisConnection(device({ id: "zzz" }), loop)).toBe(false);
  });
});

describe("the list of the paired devices", () => {
  it("is read from the computer", async () => {
    vi.mocked(api).mockResolvedValue({ devices: [phone] });
    state.devices = null;
    await loadDevices();
    expect(api).toHaveBeenCalledWith("/api/devices");
    expect(state.devices).toEqual([phone]);
    expect([state.devicesError, state.devicesUnsupported]).toEqual(["", false]);
  });

  it("is read once at a time, and once more where it was asked for meanwhile", async () => {
    let answer!: (value: unknown) => void;
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => (answer = resolve)));
    const first = loadDevices();
    void loadDevices();
    void loadDevices();
    expect(api).toHaveBeenCalledTimes(1);
    answer({ devices: [phone] });
    await vi.waitFor(() => expect(api).toHaveBeenCalledTimes(2));
    answer({ devices: [phone, browser] });
    await first;
    expect(api).toHaveBeenCalledTimes(2);
    expect(state.devices).toHaveLength(2);
  });

  it("is left out where the computer has no such list: an older vfox+", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("404 page not found", 404));
    state.devices = null;
    await loadDevices();
    expect(state.devicesUnsupported).toBe(true);
    expect(drawn(devicesSection())).toBe("");
  });

  it("keeps the list that was read where it cannot be read again, with why", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("the computer did not answer", 502));
    await loadDevices();
    expect(state.devices).toHaveLength(3);
    expect(state.devicesError).toBe("the computer did not answer");
  });
});

describe("the group of the paired devices in the settings", () => {
  it("is a row for each device, with the avatar that tells them apart, its lines and the button that revokes it", () => {
    const shown = drawn(devicesSection());
    expect(shown).toContain("Paired devices");
    for (const id of ["gw", "ph", "br"]) expect(shown).toContain(`data-device=${id}`);
    expect(shown).toContain("<b>Browser · Firefox · Windows</b>");
    expect(shown).toContain("From 192.168.1.30");
    expect(shown).toContain("Invited by Gateway");
    expect(allBound(devicesSection(), "data-revoke=", "@click=")).toHaveLength(3);
    expect(shown).toContain(">Revoke<");
  });

  it("names the button of each row for the device that it revokes", () => {
    expect(drawn(devicesSection())).toContain("aria-label=Revoke Browser · Firefox · Windows");
  });

  it("says which of them is the connection of this page", () => {
    const shown = drawn(devicesSection());
    expect(shown.match(/This connection/g)).toHaveLength(1);
    expect(shown.indexOf("This connection")).toBeLessThan(shown.indexOf("data-device=ph"));
  });

  it("is left out until the computer has said the devices, and while none is paired", () => {
    state.devices = null;
    expect(drawn(devicesSection())).toBe("");
    state.devices = [];
    expect(drawn(devicesSection())).toBe("");
  });

  it("says why it could not be read, where nothing was, with a retry", () => {
    state.devices = null;
    state.devicesError = "the computer did not answer";
    const shown = drawn(devicesSection());
    expect(shown).toContain("the computer did not answer");
    vi.mocked(api).mockResolvedValue({ devices: [] });
    (bound(devicesSection(), 'id="devicesRetry"', "@click=") as () => void)();
    expect(api).toHaveBeenCalledWith("/api/devices");
  });

  it("is said in the language of the page", () => {
    setLang("zh");
    const shown = drawn(devicesSection());
    expect(shown).toContain("已配对设备");
    expect(shown).toContain("撤销");
    expect(shown).toContain("当前连接");
  });
});

describe("revoking a device", () => {
  const revoke = (id: string) => (allBound(devicesSection(), "data-revoke=", "@click=")[["gw", "ph", "br"].indexOf(id)] as () => Promise<void>)();

  it("asks first, as a destructive question that says what is lost with it", async () => {
    vi.mocked(api).mockResolvedValue({ revoked: ["ph"] });
    await revoke("ph");
    expect(confirmDlg).toHaveBeenCalledWith(
      "Revoke this device?",
      "Phone · Pixel 9 loses access at once, and so does every device that it invited. Pair again with a new link to come back.",
      "Revoke",
      true,
    );
  });

  it("revokes nothing where the question is declined", async () => {
    vi.mocked(confirmDlg).mockResolvedValue(false);
    await revoke("ph");
    expect(api).not.toHaveBeenCalled();
  });

  it("revokes the device, and reads the list again, which is without it and those that it invited", async () => {
    vi.mocked(api).mockImplementation(async (_path: string, init?: RequestInit) => (init?.method === "DELETE" ? { revoked: ["ph"] } : { devices: [gateway, browser] }));
    await revoke("ph");
    expect(api).toHaveBeenCalledWith("/api/devices/ph", { method: "DELETE" });
    expect(api).toHaveBeenLastCalledWith("/api/devices");
    expect(state.devices?.map((one) => one.id)).toEqual(["gw", "br"]);
    expect(sessionEnded).not.toHaveBeenCalled();
  });

  it("asks the way of an id that is not plain", async () => {
    vi.mocked(api).mockResolvedValue({ revoked: [] });
    state.devices = [device({ id: "a/b c" })];
    await (allBound(devicesSection(), "data-revoke=", "@click=")[0] as () => Promise<void>)();
    expect(api).toHaveBeenCalledWith("/api/devices/a%2Fb%20c", { method: "DELETE" });
  });

  // The device that the page is connected through: its next request answers 401, and the page said "Reconnecting…" for ever.
  it("says that this browser loses its connection too where the device is the one of this page, which a device of another says not", async () => {
    vi.mocked(api).mockResolvedValue({ revoked: ["gw", "ph"] });
    await revoke("gw");
    expect(vi.mocked(confirmDlg).mock.calls[0][1]).toBe(
      "Gateway loses access at once, and so do this browser and every device that it invited. Pair again with a new link to come back.",
    );
    vi.mocked(confirmDlg).mockClear();
    vi.mocked(api).mockResolvedValue({ revoked: ["br"] });
    await revoke("br");
    expect(vi.mocked(confirmDlg).mock.calls[0][1]).toBe(
      "Browser · Firefox · Windows loses access at once, and so does every device that it invited. Pair again with a new link to come back.",
    );
  });

  it("says it in the language of the page, as it says the other", async () => {
    setLang("zh");
    vi.mocked(api).mockResolvedValue({ revoked: ["gw", "ph"] });
    await revoke("gw");
    expect(vi.mocked(confirmDlg).mock.calls[0][1]).toBe("“网关”会立即失去访问权限，这个浏览器和它邀请过的设备也一样。需要用新链接重新配对才能回来。");
    vi.mocked(confirmDlg).mockClear();
    vi.mocked(api).mockResolvedValue({ revoked: ["ph"] });
    await revoke("ph");
    expect(vi.mocked(confirmDlg).mock.calls[0][1]).toBe("“手机 · Pixel 9”会立即失去访问权限，它邀请过的设备也一样。需要用新链接重新配对才能回来。");
  });

  it("says afterwards that the page lost its connection, and where it pairs again, without asking the computer more", async () => {
    vi.mocked(api).mockResolvedValue({ revoked: ["gw", "ph"] });
    await revoke("gw");
    expect(sessionEnded).toHaveBeenCalledWith("Gateway was revoked, and this browser has lost its connection. Pair it again with a new link.");
    expect(api).toHaveBeenCalledTimes(1);
  });

  // The computer ends the stream of the events of what it revokes before it answers: a call that asked then whether the session
  // holds would send the page away before the answer says what was revoked.
  it("is on its way while the computer has not answered, and says that the session ended before it stops being so", async () => {
    let answer!: (value: unknown) => void;
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => (answer = resolve)));
    const revoking = revoke("gw");
    await vi.waitFor(() => expect(api).toHaveBeenCalledTimes(1));
    expect(state.revoking).toBe(1);
    let onItsWay = 0;
    vi.mocked(sessionEnded).mockImplementation(() => (onItsWay = state.revoking));
    answer({ revoked: ["gw", "ph"] });
    await revoking;
    expect([onItsWay, state.revoking]).toEqual([1, 0]);
  });

  it("is on its way no longer where the computer refuses it", async () => {
    vi.mocked(api).mockImplementation(async (_path: string, init?: RequestInit) => {
      if (init?.method === "DELETE") throw new ApiError("no", 500);
      return { devices: [gateway] };
    });
    await revoke("ph");
    expect(state.revoking).toBe(0);
  });

  it("says it of a device that invited the page, too", async () => {
    state.devices = [device({ id: "root", kind: "phone", name: "Pixel 9" }), device({ id: "me", kind: "gateway", name: undefined, invitedBy: "root", current: true })];
    vi.mocked(api).mockResolvedValue({ revoked: ["root", "me"] });
    await (allBound(devicesSection(), "data-revoke=", "@click=")[0] as () => Promise<void>)();
    expect(vi.mocked(confirmDlg).mock.calls[0][1]).toContain("and so do this browser and every device that it invited");
    expect(sessionEnded).toHaveBeenCalledTimes(1);
  });

  it("says that the page lost its connection where the computer revoked it with the device, whatever the page knew", async () => {
    // The list of the page did not have the device that invited the current one, as the computer lists those whose sessions last.
    state.devices = [device({ id: "ph" }), device({ id: "me", kind: "gateway", name: undefined, invitedBy: "unlisted", current: true })];
    vi.mocked(api).mockResolvedValue({ revoked: ["ph", "me"] });
    await (allBound(devicesSection(), "data-revoke=", "@click=")[0] as () => Promise<void>)();
    expect(sessionEnded).toHaveBeenCalledTimes(1);
  });

  it("says why where the computer refuses, which may be that the device is gone, and reads the list again", async () => {
    vi.mocked(api).mockImplementation(async (_path: string, init?: RequestInit) => {
      if (init?.method === "DELETE") throw new ApiError("No paired device has that ID. It may be revoked already.", 404, "noSuchDevice");
      return { devices: [gateway, browser] };
    });
    await revoke("ph");
    expect(showError).toHaveBeenCalledWith("No paired device has that ID. It may be revoked already.");
    expect(state.devices?.map((one) => one.id)).toEqual(["gw", "br"]);
    expect(sessionEnded).not.toHaveBeenCalled();
  });

  it("asks in the language of the page", async () => {
    vi.mocked(api).mockResolvedValue({ revoked: ["ph"] });
    setLang("zh");
    await revoke("ph");
    expect(vi.mocked(confirmDlg).mock.calls[0].slice(0, 3)).toEqual([
      "撤销这台设备？",
      "“手机 · Pixel 9”会立即失去访问权限，它邀请过的设备也一样。需要用新链接重新配对才能回来。",
      "撤销",
    ]);
  });
});
