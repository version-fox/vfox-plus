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
import { api, ApiError, showError, snack, type Finding } from "./api";
import { changesOf, findingAction, findingRequest, findingSubject, findingTitle, fixing, ignoreFinding, openFinding, severityText, stopIgnoring, versionFindings } from "./findings";
import { drawn } from "./fake-page";
import { openSheet, type Sheet } from "./overlay";
import { setLang } from "./i18n";
import { emptyDoctor, state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), snack: vi.fn(), showError: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadDoctor: vi.fn(), loadNotices: vi.fn() }));
vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));

const finding = (over: Partial<Finding>): Finding => ({ id: "sdk.drift", severity: "warn", sdk: "flutter", version: "3.47.7-x64", message: "changed", action: "none", ...over });

afterEach(() => {
  setLang("en");
  state.doctor = emptyDoctor();
});

describe("findingTitle", () => {
  it("says a finding in a few words, in the language of the page", () => {
    expect(findingTitle(finding({}))).toBe("flutter@3.47.7-x64 changed");
    expect(findingTitle(finding({ id: "path.unusable", sdk: "", version: "" }))).toBe("A vfox folder cannot be used");
    setLang("zh");
    expect(findingTitle(finding({ id: "sdk.link-dangling", sdk: "java", version: "11-system" }))).toBe("java@11-system 链接的目录已丢失");
  });
  it("keeps the message of vfox for a finding that it does not know, or that is about no SDK", () => {
    expect(findingTitle(finding({ id: "sdk.new", message: "something new" }))).toBe("something new");
    expect(findingTitle(finding({ id: "sdk.drift", sdk: "", message: "" }))).toBe("sdk.drift");
    expect(findingSubject(finding({ sdk: "" }))).toBe("sdk.drift");
    expect(findingSubject(finding({ version: "" }))).toBe("flutter");
  });
  it("ranks them as vfox does", () => {
    expect([severityText("error"), severityText("warn"), severityText("info"), severityText("odd")]).toEqual(["Error", "Warning", "Notice", "odd"]);
  });
});

describe("findingRequest", () => {
  it.each([
    ["reinstall", { operation: "install", sdk: "flutter", version: "3.47.7-x64", reinstall: true }],
    ["adopt", { operation: "doctorAdopt", sdk: "flutter", version: "3.47.7-x64" }],
    ["unlink", { operation: "uninstall", sdk: "flutter", version: "3.47.7-x64" }],
    ["install", { operation: "install", sdk: "flutter", version: "3.47.7-x64" }],
    ["addPlugin", { operation: "add", source: "flutter" }],
    ["unsetAlias", { operation: "aliasUnset", sdk: "flutter", alias: "old" }],
    ["none", null],
  ])("runs what the action %s says", (action, request) => {
    expect(findingRequest(finding({ action, alias: "old" }))).toEqual(request);
    expect(findingAction(finding({ action, alias: "old" }))?.label ?? null).toEqual(request ? expect.any(String) : null);
  });
  it("asks first before what removes something", () => {
    for (const action of ["reinstall", "unlink", "unsetAlias"]) expect(findingAction(finding({ action }))?.confirm, action).toBeDefined();
    for (const action of ["adopt", "install", "addPlugin"]) expect(findingAction(finding({ action }))?.confirm, action).toBeUndefined();
  });
});

describe("changesOf", () => {
  it("lists the facts of a drift by name, and none of another finding", () => {
    const drift = finding({ detail: { launcher: "a -> b", head: "9e4f -> 7c1a", odd: "no arrow" } });
    expect(changesOf(drift)).toEqual([
      { fact: "head", was: "9e4f", now: "7c1a" },
      { fact: "launcher", was: "a", now: "b" },
    ]);
    expect(changesOf(finding({ id: "sdk.no-receipt", detail: { head: "a -> b" } }))).toEqual([]);
  });
});

describe("versionFindings", () => {
  it("are those of the report about the version that vfox is not told to ignore", () => {
    state.doctor.report = { ok: false, findings: [finding({}), finding({ version: "other" }), finding({ ignored: true })] };
    expect(versionFindings("flutter", "3.47.7-x64")).toEqual([finding({})]);
  });
});

// An older vfox+ has no route to ignore a finding: its details offered to, and it failed.
describe("the details of a finding", () => {
  const details = (features?: string[]) => {
    state.inventory = { vfox: { availability: "ready", version: "1.1.1" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] }, features };
    openFinding(finding({}));
    const body = (vi.mocked(openSheet).mock.lastCall![0] as Sheet).body(() => {});
    state.inventory = null;
    return drawn(body);
  };

  it("offer to ignore it where the computer can, and say nothing of ignoring where it cannot", () => {
    const able = details(["ignoreFindings"]);
    expect(able).toContain('id="findingIgnore"');
    expect(able).toContain("vfox+ stops showing it");
    const without = details();
    expect(without).not.toContain('id="findingIgnore"');
    expect(without).not.toContain("vfox+ stops showing it");
  });
});

// An install that makes its version global runs: the finding offered to install the version again beside it.
describe("a finding that an install puts right", () => {
  it("is being fixed while an install of its version waits or runs, such as one that makes it global", () => {
    state.tasks = [{ id: 1, status: "running", operation: "installUse", sdk: "flutter", version: "3.47.7-x64", environment: "local" }] as typeof state.tasks;
    expect(fixing(finding({ action: "install" }))).toBe(true);
    state.tasks = [];
  });
});

// vfox+ hides a finding until the person takes that back; vfox is not asked to ignore anything.
describe("ignoring a finding", () => {
  const rule = "sdk.drift:flutter@3.47.7-x64";
  const report = () => ({ ok: false, findings: [finding({}), finding({ version: "other" })] });

  it("hides it at once, says so with Undo, which takes it back", async () => {
    vi.mocked(api).mockReset().mockResolvedValue({ rule });
    vi.mocked(snack).mockReset();
    state.doctor.report = report();
    await ignoreFinding(finding({}));
    expect(api).toHaveBeenCalledWith("/api/doctor/ignore", { method: "POST", body: JSON.stringify({ id: "sdk.drift", sdk: "flutter", version: "3.47.7-x64" }) });
    expect(state.doctor.report!.findings.map((one) => [one.ignored, one.rule])).toEqual([
      [true, rule],
      [undefined, undefined],
    ]);
    const [message, action, undo] = vi.mocked(snack).mock.lastCall!;
    expect([message, action]).toEqual(["Ignored: flutter@3.47.7-x64 changed", "Undo"]);
    vi.mocked(api).mockResolvedValue({ restored: true });
    await undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/doctor/ignore?rule=" + encodeURIComponent(rule), { method: "DELETE" }));
    expect(state.doctor.report!.findings[0].ignored).toBeFalsy();
  });

  // The Undo of the snack bar stayed after the rule was taken back from the list of the ignored findings, and then took
  // back a rule that was not there.
  it("takes the snack bar with its Undo away once it is taken back by another way", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ rule }).mockResolvedValue({ restored: true });
    const dismiss = vi.fn();
    vi.mocked(snack).mockReset().mockReturnValue(dismiss);
    state.doctor.report = report();
    await ignoreFinding(finding({}));
    expect(dismiss).not.toHaveBeenCalled();
    await stopIgnoring(state.doctor.report!.findings[0]);
    expect(dismiss).toHaveBeenCalledTimes(1);
  });

  it("is taken back for one that the person ignored, by its rule", async () => {
    vi.mocked(api).mockReset().mockResolvedValue({ restored: true });
    state.doctor.report = { ok: true, findings: [finding({ ignored: true, rule })] };
    await stopIgnoring(state.doctor.report.findings[0]);
    expect(api).toHaveBeenCalledWith("/api/doctor/ignore?rule=" + encodeURIComponent(rule), { method: "DELETE" });
    expect(state.doctor.report!.findings[0].ignored).toBeFalsy();
  });

  // The computer keeps the rule in force until vfox+ ends, and says that it could not save it (500 settingsNotSaved, pair/system.go serveIgnore).
  // The page showed the finding again, as if it had not been hidden, while the computer went on hiding it.
  const unsavedWords = "vfox+ made the change and could not save the settings.";
  const refuseUnsaved = () => {
    vi.mocked(api).mockReset().mockRejectedValue(new ApiError(unsavedWords, 500, "settingsNotSaved"));
    vi.mocked(snack).mockReset();
    vi.mocked(showError).mockReset();
  };

  it.each([
    ["a version of a plugin", finding({}), rule],
    ["a plugin", finding({ id: "plugin.broken", version: "" }), "plugin.broken:flutter"],
    ["no plugin", finding({ id: "path.unusable", sdk: "", version: "" }), "path.unusable"],
  ])("keeps a finding of %s hidden where the computer could not save the rule, says so, and offers the Undo of the rule that the computer makes", async (_, one, made) => {
    refuseUnsaved();
    state.doctor.report = { ok: false, findings: [one] };
    await ignoreFinding(one);
    expect(showError).toHaveBeenCalledWith(unsavedWords);
    expect(state.doctor.report!.findings.map((each) => [each.ignored, each.rule])).toEqual([[true, made]]);
    const [, action, undo] = vi.mocked(snack).mock.lastCall!;
    expect(action).toBe("Undo");
    // The computer takes it back and cannot save that either: it is taken back all the same.
    await undo!();
    await vi.waitFor(() => expect(state.doctor.report!.findings[0].ignored).toBeFalsy());
    expect(api).toHaveBeenLastCalledWith("/api/doctor/ignore?rule=" + encodeURIComponent(made), { method: "DELETE" });
    expect(showError).toHaveBeenCalledTimes(2);
  });

  it("shows a finding again where the computer could not save that it is, and says so", async () => {
    refuseUnsaved();
    state.doctor.report = { ok: true, findings: [finding({ ignored: true, rule })] };
    await stopIgnoring(state.doctor.report.findings[0]);
    expect(showError).toHaveBeenCalledWith(unsavedWords);
    expect(state.doctor.report!.findings[0].ignored).toBeFalsy();
  });

  it("is taken back where the computer refuses it, and stays hidden where the computer refuses to take it back", async () => {
    vi.mocked(api).mockReset().mockRejectedValue(new ApiError("refused", 500, "serverFailed"));
    vi.mocked(snack).mockReset();
    state.doctor.report = report();
    await ignoreFinding(finding({}));
    expect(state.doctor.report!.findings[0].ignored).toBeFalsy();
    expect(snack).not.toHaveBeenCalled();
    state.doctor.report = { ok: true, findings: [finding({ ignored: true, rule })] };
    await stopIgnoring(state.doctor.report.findings[0]);
    expect(state.doctor.report!.findings[0].ignored).toBe(true);
  });
});
