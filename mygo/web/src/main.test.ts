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

import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import { confirmDlg } from "./api";
import { FakeElement, overlaidPage } from "./fake-page";
import { openSheet, sheetOpen } from "./overlay";
import type { Route } from "./route";

const router = vi.hoisted(() => ({ apply: (_route: unknown, _back: boolean) => {} }));
vi.mock("./router", () => ({ startRouter: vi.fn((apply) => (router.apply = apply)), navigate: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));
// The pages, which main.ts draws, are none of these tests.
vi.mock("./chrome", () => ({ initChrome: vi.fn(), renderChrome: vi.fn() }));
vi.mock("./data", () => ({
  loadInventory: vi.fn(),
  loadProjects: vi.fn(),
  loadTasks: vi.fn(),
  loadTheme: vi.fn(),
  onInventory: vi.fn(),
  onTasks: vi.fn(),
  outdate: vi.fn(),
  refreshAll: vi.fn(),
  sceneChanged: vi.fn(),
}));
vi.mock("./dock", () => ({ renderDock: vi.fn(), seenFailures: vi.fn() }));
vi.mock("./environments", () => ({
  chosenEnvironment: vi.fn(),
  chosenVfox: vi.fn(),
  initEnvironments: vi.fn(),
  loadEnvironments: vi.fn(async () => {}),
  renderEnvironments: vi.fn(),
  restoreEnvironment: vi.fn(),
}));
vi.mock("./installer", () => ({ installerChanged: vi.fn(), reconcileInstaller: vi.fn(), reconnectInstaller: vi.fn() }));
vi.mock("./layout", () => ({ TWO_PANES: "(min-width: 840px)", twoPanes: () => true }));
vi.mock("./overview", () => ({ overviewPage: vi.fn(), reconcileOverview: vi.fn() }));
vi.mock("./projects", () => ({ projectsPage: vi.fn(), reconcileProjects: vi.fn() }));
vi.mock("./registry", () => ({ registryPage: vi.fn() }));
vi.mock("./render", () => ({ renderNow: vi.fn(), setRenderer: vi.fn(), update: vi.fn() }));
vi.mock("./sdk-data", () => ({ updateDetail: vi.fn() }));
vi.mock("./settings", () => ({ forgetSettings: vi.fn(), loadWeb: vi.fn(), reconcileSettings: vi.fn(), settingsChanged: vi.fn(), settingsPage: vi.fn() }));
vi.mock("./system", () => ({ reconcileSystem: vi.fn(), renderSelectionBar: vi.fn(), systemPage: vi.fn() }));
vi.mock("./tasks", () => ({ followLogs: vi.fn(), refreshOutputs: vi.fn(), tasksPage: vi.fn(), watchTasks: vi.fn() }));
vi.mock("./theme", () => ({ followAppearance: vi.fn() }));
vi.mock("./toolchain", () => ({ reconcileToolchain: vi.fn(), toolchainPage: vi.fn() }));
vi.mock("./transition", () => ({ takeOpening: () => null, transition: (_motion: unknown, apply: () => void) => apply() }));

let on: ReturnType<typeof overlaidPage>;
let details: FakeElement & { getBoundingClientRect(): { top: number }; scrollIntoView(): void };

const go = (route: Route, back = false) => router.apply(route, back);
const toolchain = (sdk: string | null): Route => ({ page: "toolchain", sdk, download: false });

beforeAll(async () => {
  on = overlaidPage();
  details = Object.assign(on.page.element(""), { getBoundingClientRect: () => ({ top: 20 }), scrollIntoView: () => {} });
  on.page.one.set("#pages > .page.active .pane-detail", details);
  on.page.element("offline");
  vi.stubGlobal("document", on.page);
  vi.stubGlobal("window", { scrollY: 0, scrollTo: vi.fn(), setTimeout });
  vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: () => {} }));
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {} });
  await import("./main");
  go(toolchain("nodejs"));
});

afterAll(() => vi.unstubAllGlobals());

// Back left a confirmation open over the page that it went back to, where its OK still uninstalled the version.
describe("a change of page", () => {
  it("dismisses a confirmation and closes the sheet, which were about the page before", async () => {
    go(toolchain("nodejs"));
    const answer = confirmDlg("Uninstall", "22.21.0", "Uninstall", true);
    go({ page: "overview" }, true);
    await expect(Promise.race([answer, new Promise((resolve) => setTimeout(() => resolve("still open"), 50))])).resolves.toBe(false);
    openSheet({ title: () => "Install by name", body: () => "" });
    go(toolchain("java"));
    expect(sheetOpen()).toBe(false);
  });
});

describe("the details beside a list", () => {
  it("start at their top, and are where they were left once the page goes back to them", () => {
    go(toolchain("nodejs"));
    details.scrollTop = 200;
    go(toolchain("scala"));
    expect(details.scrollTop).toBe(0);
    details.scrollTop = 50;
    go(toolchain("nodejs"), true);
    expect(details.scrollTop).toBe(200);
  });
});
