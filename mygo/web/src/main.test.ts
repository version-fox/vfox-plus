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

import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { confirmDlg } from "./api";
import { FakeElement, overlaidPage } from "./fake-page";
import { openSheet, sheetOpen } from "./overlay";
import { renderNow } from "./render";
import type { Route } from "./route";
import { state } from "./state";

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

// The stream of the events, as the browser opens it: one that the tests end by hand. It reads no status, as none does.
class FakeEventSource {
  static opened: FakeEventSource[] = [];
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  closed = false;
  constructor(readonly url: string) {
    FakeEventSource.opened.push(this);
  }
  addEventListener(): void {}
  close(): void {
    this.closed = true;
  }
}

let on: ReturnType<typeof overlaidPage>;
let details: FakeElement & { getBoundingClientRect(): { top: number }; scrollIntoView(): void };
// The reconnection of the stream waits three seconds: the page asks the window for the timer, and the tests run it by hand.
const retries: (() => void)[] = [];

const go = (route: Route, back = false) => router.apply(route, back);
const toolchain = (sdk: string | null): Route => ({ page: "toolchain", sdk, download: false });

beforeAll(async () => {
  on = overlaidPage();
  details = Object.assign(on.page.element(""), { getBoundingClientRect: () => ({ top: 20 }), scrollIntoView: () => {} });
  on.page.one.set("#pages > .page.active .pane-detail", details);
  on.page.element("offline");
  vi.stubGlobal("document", on.page);
  vi.stubGlobal("window", {
    scrollY: 0,
    scrollTo: vi.fn(),
    setTimeout: (run: () => void, delay: number) => (delay === 3000 ? retries.push(run) : setTimeout(run, delay)),
  });
  vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: () => {} }));
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {} });
  vi.stubGlobal("EventSource", FakeEventSource);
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

// The change of page hid the row that had the focus, and the focus fell to the body: the next Tab started from the top of the
// document, and nothing said that the page had changed.
describe("the focus after a change of page", () => {
  it("goes to the heading of the page that came, and back to the row that opened the page that is shown again", () => {
    const row = on.page.element("sdkRow");
    const heading = on.page.element("sdkHeading");
    const detailBack = on.page.element("detailBack");
    on.page.one.set("#pages > .page.active .pane-detail .detailhead h2", heading);
    go(toolchain(null));
    row.focus();
    // The details are drawn in place of the list, which a style hides.
    vi.mocked(renderNow).mockImplementationOnce(() => void (row.shown = false));
    go(toolchain("golang"));
    expect(on.page.activeElement).toBe(heading);
    expect(heading.tabIndex).toBe(-1);
    detailBack.focus();
    vi.mocked(renderNow).mockImplementationOnce(() => {
      detailBack.shown = false;
      row.shown = true;
    });
    go(toolchain(null), true);
    expect(on.page.activeElement).toBe(row);
  });
});

// An EventSource cannot read the status of the answer, so a session that ended from outside (the device revoked at the
// application, the application started again, the gateway paired with another) looked like a connection that broke: the page
// said "Reconnecting…" and asked every three seconds for ever, each time answered 401, and never went to the page that pairs
// the browser again.
describe("the stream of the events that ends", () => {
  const asked: string[] = [];
  const notPaired = () => new Response(JSON.stringify({ error: "The gateway is not paired with a vfox+.", code: "gatewayNotPaired" }), { status: 401 });
  const latest = () => FakeEventSource.opened[FakeEventSource.opened.length - 1];
  // Lets the call that the page made about the session settle.
  const settle = () => vi.waitFor(() => expect(asked.length).toBeGreaterThan(0)).then(() => new Promise((resolve) => setTimeout(resolve, 10)));

  const answering = (answer: () => Response | Promise<Response>) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        asked.push(url);
        return answer();
      }),
    );
  };

  beforeEach(() => {
    asked.length = 0;
    retries.length = 0;
    state.ended = false;
    state.live = true;
    vi.stubGlobal("location", { href: "https://gateway:8080/app#/overview" });
  });

  it("asks for something through api(), whose 401 sends the page to where the browser pairs again, and does not reconnect", async () => {
    answering(notPaired);
    const streams = FakeEventSource.opened.length;
    latest().onerror!();
    await settle();
    expect(asked).toEqual(["/api/theme"]);
    expect(location.href).toBe("/");
    expect(state.ended).toBe(true);
    // The chip that says that the page reconnects goes with it, and nothing is opened again.
    expect(on.page.getElementById("offline")!.hidden).toBe(true);
    expect(retries).toHaveLength(0);
    expect(FakeEventSource.opened).toHaveLength(streams);
  });

  it("opens the stream again in three seconds where the connection broke, as it did", async () => {
    answering(() => Promise.reject(new TypeError("Failed to fetch")));
    const streams = FakeEventSource.opened.length;
    const broken = latest();
    broken.onerror!();
    await settle();
    expect(broken.closed).toBe(true);
    expect(location.href).toBe("https://gateway:8080/app#/overview");
    expect(state.ended).toBe(false);
    expect(on.page.getElementById("offline")!.hidden).toBe(false);
    await vi.waitFor(() => expect(retries).toHaveLength(1));
    retries[0]();
    expect(FakeEventSource.opened).toHaveLength(streams + 1);
  });

  it("opens it again where the application answers, or answers that it fails for another reason", async () => {
    for (const answer of [() => new Response("{}", { status: 200 }), () => new Response("Bad Gateway", { status: 502 }), () => new Response("404 page not found", { status: 404 })]) {
      asked.length = 0;
      retries.length = 0;
      answering(answer);
      latest().onerror!();
      await settle();
      await vi.waitFor(() => expect(retries).toHaveLength(1));
      expect(location.href).toBe("https://gateway:8080/app#/overview");
      expect(state.ended).toBe(false);
    }
  });

  it("asks nothing where the page said that its session ended", async () => {
    answering(notPaired);
    state.ended = true;
    latest().onerror!();
    await new Promise((resolve) => setTimeout(resolve, 10));
    expect(asked).toEqual([]);
    expect(retries).toHaveLength(0);
  });
});
