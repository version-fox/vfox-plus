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
import { loadDoctor } from "./data";
import { reconcileToolchain, toolchainPage } from "./toolchain";
import { drawn } from "./fake-page";
import { emptyDoctor, state } from "./state";
import type { Route } from "./route";

vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadDoctor: vi.fn(), loadSystem: vi.fn() }));
// What the details of a plugin read is no concern of these tests.
vi.mock("./sdk-data", async (original) => ({
  ...(await original<typeof import("./sdk-data")>()),
  ensureDetail: (name: string) => ({ name, tab: "versions", detection: { status: "done", found: [], error: "" }, profileRead: true, profile: null }),
  detect: vi.fn(),
  readVersions: vi.fn(),
}));

const inventoryOf = (availability: string) => {
  state.inventory = {
    vfox: { availability, version: "1.1.0" },
    installed: { value: [{ Name: "java", Versions: ["21"], HasCurrent: true, Current: "21" }] },
    registry: { value: [] },
    config: { value: [] },
  };
};

const show = (route: Route) => {
  state.route = route;
  reconcileToolchain();
};

beforeEach(() => {
  vi.mocked(loadDoctor).mockClear();
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  inventoryOf("ready");
  state.doctor = emptyDoctor();
});

afterEach(() => vi.unstubAllGlobals());

// The list showed nothing of a plugin whose global version is not installed, whose terminals have none.
describe("a plugin whose global version is not installed", () => {
  it("is tagged with the version that is missing", () => {
    state.route = { page: "toolchain", sdk: null, download: false };
    state.inventory!.installed.value = [{ Name: "nodejs", Versions: [], HasCurrent: false, Current: "", Missing: "22.12.0" }];
    expect(drawn(toolchainPage())).toContain("Missing 22.12.0");
  });
});

// "Update all" stayed as it was while the update ran, and a second press queued another.
describe("the button that updates every plugin", () => {
  it("shows that the update runs in its place, while it waits or runs", () => {
    state.route = { page: "toolchain", sdk: null, download: false };
    state.tasks = [];
    expect(drawn(toolchainPage())).toContain('id="updateAllBtn"');
    state.tasks = [{ id: 1, status: "running", operation: "updateAllPlugins", sdk: "", version: "", environment: "local" }] as typeof state.tasks;
    expect(drawn(toolchainPage())).not.toContain('id="updateAllBtn"');
    expect(drawn(toolchainPage())).toContain('aria-label=Update all');
    state.tasks = [];
  });
});

// Only the overview asked the doctor for its report, so the tags of the versions that it finds wrong showed in the toolchain
// once the overview had been visited, and not in a page that was opened by its address.
describe("the doctor of the toolchain", () => {
  it("is asked while the details of a plugin show the versions that it finds wrong", () => {
    show({ page: "toolchain", sdk: "java", download: false });
    expect(loadDoctor).toHaveBeenCalledTimes(1);
  });

  it("is not asked again once it was read, nor while it is asked", () => {
    state.doctor.stale = false;
    show({ page: "toolchain", sdk: "java", download: false });
    state.doctor = { ...emptyDoctor(), loading: true };
    show({ page: "toolchain", sdk: "java", download: false });
    expect(loadDoctor).not.toHaveBeenCalled();
  });

  it("is asked again where something changed since the report", () => {
    state.doctor = { ...emptyDoctor(), report: { ok: true, findings: [] }, stale: true };
    show({ page: "toolchain", sdk: "java", download: false });
    expect(loadDoctor).toHaveBeenCalledTimes(1);
  });

  // A vfox that cannot run has the computer look for it again for each question, and tell of that, which would have the page
  // ask again without end.
  it("is asked about a vfox that runs, and no other", () => {
    for (const availability of ["notFound", "broken", "checking", "unknown", "outdated", "stopped"]) {
      inventoryOf(availability);
      show({ page: "toolchain", sdk: "java", download: false });
    }
    expect(loadDoctor).not.toHaveBeenCalled();
  });

  it("is not asked by the list, which shows no version", () => {
    show({ page: "toolchain", sdk: null, download: false });
    expect(loadDoctor).not.toHaveBeenCalled();
  });
});
