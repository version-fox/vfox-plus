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
import { render } from "lit-html";
import { confirmDlg, type Task } from "./api";
import { pulseChangedKeys } from "./config";
import { loadNotices, onInventory, onTasks, outdate } from "./data";
import { initEnvironments } from "./environments";
import { computedStyle, FakeElement, overlaidPage } from "./fake-page";
import { foldResolved, noticesPage, reconcileNotices } from "./notices";
import { foldNew } from "./overview";
import { loadWeb, settingsChanged } from "./settings";
import { openSheet, sheetOpen } from "./overlay";
import { closePalette } from "./palette";
import { renderNow } from "./render";
import type { Route } from "./route";
import { forgetRows } from "./row-memory";
import { state } from "./state";
import { watchTasks } from "./tasks";
import { transition } from "./transition";

const router = vi.hoisted(() => ({ apply: (_route: unknown, _back: boolean) => {} }));
// The function that draws the page, which the page gives the module of the drawing.
const drawing = vi.hoisted(() => ({ draw: () => {} }));
vi.mock("./router", () => ({ startRouter: vi.fn((apply) => (router.apply = apply)), navigate: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));
// The pages, which main.ts draws, are none of these tests.
vi.mock("./chrome", () => ({ initChrome: vi.fn(), renderChrome: vi.fn() }));
vi.mock("./data", () => ({
  loadInventory: vi.fn(),
  loadNotices: vi.fn(),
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
vi.mock("./notices", () => ({ foldResolved: vi.fn(), noticesPage: vi.fn(), reconcileNotices: vi.fn() }));
vi.mock("./palette", () => ({ closePalette: vi.fn(), renderPalette: vi.fn() }));
vi.mock("./overview", () => ({ foldNew: vi.fn(), overviewPage: vi.fn(), reconcileOverview: vi.fn() }));
vi.mock("./projects", () => ({ projectsPage: vi.fn(), reconcileProjects: vi.fn() }));
vi.mock("./registry", () => ({ registryPage: vi.fn() }));
vi.mock("./render", () => ({ renderNow: vi.fn(), setRenderer: vi.fn((draw: () => void) => (drawing.draw = draw)), update: vi.fn() }));
vi.mock("./row-memory", () => ({ forgetRows: vi.fn() }));
vi.mock("./sdk-data", () => ({ updateDetail: vi.fn(), updatedPlugins: vi.fn() }));
vi.mock("./settings", () => ({ forgetSettings: vi.fn(), loadWeb: vi.fn(), reconcileSettings: vi.fn(), settingsChanged: vi.fn(), settingsPage: vi.fn() }));
vi.mock("./system", () => ({ reconcileSystem: vi.fn(), renderSelectionBar: vi.fn(), systemPage: vi.fn() }));
vi.mock("./tasks", () => ({ dismissResults: vi.fn(), followLogs: vi.fn(), refreshOutputs: vi.fn(), tasksPage: vi.fn(), watchTasks: vi.fn() }));
vi.mock("./theme", () => ({ followAppearance: vi.fn() }));
vi.mock("./toolchain", () => ({ reconcileToolchain: vi.fn(), toolchainPage: vi.fn() }));
vi.mock("./transition", () => ({ leaveCopy: vi.fn(), lessMotion: () => false, takeOpening: () => null, transition: vi.fn((_motion: unknown, apply: () => void) => apply()) }));

// The stream of the events, as the browser opens it: one that the tests end by hand. It reads no status, as none does.
class FakeEventSource {
  static opened: FakeEventSource[] = [];
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  closed = false;
  readonly listeners = new Map<string, ((event: { data: string }) => void)[]>();
  constructor(readonly url: string) {
    FakeEventSource.opened.push(this);
  }
  addEventListener(name: string, run: (event: { data: string }) => void): void {
    this.listeners.set(name, [...(this.listeners.get(name) ?? []), run]);
  }
  /** The server tells the page of a change: the event with its data. */
  tell(name: string, data = "{}"): void {
    for (const run of this.listeners.get(name) ?? []) run({ data });
  }
  close(): void {
    this.closed = true;
  }
}

let on: ReturnType<typeof overlaidPage>;
let details: FakeElement & { getBoundingClientRect(): { top: number }; scrollIntoView(): void };
// The reconnection of the stream waits three seconds: the page asks the window for the timer, and the tests run it by hand.
const retries: (() => void)[] = [];

const go = (route: Route, back = false) => router.apply(route, back);
// What the page does as it comes to show another environment, which it hands to the module of the environments.
let showEnvironment: () => void;
// What the page has called whenever the inventory is read, which it hands to the module that reads it.
let inventoryListeners: (() => void)[];
// What reads the tasks that the page was told of, which it hands to the module that loads them.
let readTasks: (tasks: Task[], read: number) => void;
const toolchain = (sdk: string | null): Route => ({ page: "toolchain", sdk, download: false });

beforeAll(async () => {
  on = overlaidPage();
  for (const id of ["page-overview", "page-projects", "page-toolchain", "page-registry", "page-system", "page-tasks", "page-notices", "page-settings"]) on.page.element(id);
  details = Object.assign(on.page.element(""), { getBoundingClientRect: () => ({ top: 20 }), scrollIntoView: () => {} });
  on.page.one.set("#pages > .page.active .pane-detail", details);
  on.page.element("offline");
  vi.stubGlobal("document", on.page);
  vi.stubGlobal("getComputedStyle", computedStyle);
  vi.stubGlobal("window", {
    scrollY: 0,
    scrollTo: vi.fn(),
    setTimeout: (run: () => void, delay: number) => (delay === 3000 ? retries.push(run) : setTimeout(run, delay)),
  });
  vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: () => {} }));
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {} });
  vi.stubGlobal("EventSource", FakeEventSource);
  await import("./main");
  showEnvironment = vi.mocked(initEnvironments).mock.calls[0][0];
  readTasks = vi.mocked(onTasks).mock.calls[0][0];
  inventoryListeners = vi.mocked(onInventory).mock.calls.map(([listener]) => listener);
  go(toolchain("nodejs"));
});

afterAll(() => vi.unstubAllGlobals());

// A move that is cancelled rolls back after its task says so: the folders were read once, while the move still held them.
describe("a move of the installed versions that is cancelled", () => {
  it("has the folder read again once its process has ended", () => {
    const cancelled = { id: 9, operation: "migrate", status: "cancelled", environment: "local" } as Task;
    // The page counts the task as ended as soon as its status says so.
    vi.mocked(watchTasks).mockReturnValueOnce([cancelled]).mockReturnValue([]);
    readTasks([cancelled], 1);
    vi.mocked(outdate).mockClear();
    readTasks([cancelled], 2);
    expect(outdate).not.toHaveBeenCalled();
    readTasks([{ ...cancelled, finishedAt: "2026-12-11T17:00:00Z" }], 3);
    expect(outdate).toHaveBeenCalledWith("storage");
  });
});

describe("another environment that the pages show", () => {
  // The desktop lists the notices of each environment from the top, and the web interface kept what the person had unfolded.
  it("lists its notices from the top: the resolved ones folded, and the first of the new ones", () => {
    showEnvironment();
    expect(foldResolved).toHaveBeenCalledTimes(1);
    expect(foldNew).toHaveBeenCalledTimes(1);
  });

  // The palette stayed open over it, with the entries of the environment before.
  it("closes the command palette, which lists what the environment before had", () => {
    vi.mocked(closePalette).mockClear();
    showEnvironment();
    expect(closePalette).toHaveBeenCalledTimes(1);
  });
});

// Back left a confirmation open over the page that it went back to, where its OK still uninstalled the version.
describe("a change of page", () => {
  // Back, as the gesture of a phone, left the palette open over the page that it went back to, which stayed inert behind it.
  it("closes the command palette", () => {
    go(toolchain("nodejs"));
    vi.mocked(closePalette).mockClear();
    go({ page: "overview" }, true);
    expect(closePalette).toHaveBeenCalledTimes(1);
  });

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

// A list that a page draws again puts a row in another place where the order changed, and a browser takes the focus from the row that
// was moved, as the answer of the computer to a notice that was marked, which is not where the page put it, does.
describe("the focus where the page is drawn again", () => {
  it("is given back to what had it, where drawing the page took it, and the body has it", () => {
    go({ page: "overview" });
    const row = on.page.element("moved");
    row.focus();
    vi.mocked(render).mockImplementationOnce((() => void (on.page.activeElement = on.page.body)) as never);
    drawing.draw();
    expect(on.page.activeElement).toBe(row);
  });

  it("is left where it is where what had it is gone, where it is elsewhere, and where nothing had it", () => {
    go({ page: "overview" });
    const gone = on.page.element("gone");
    gone.focus();
    Object.defineProperty(gone, "isConnected", { value: false });
    vi.mocked(render).mockImplementationOnce((() => void (on.page.activeElement = on.page.body)) as never);
    drawing.draw();
    expect(on.page.activeElement).toBe(on.page.body);
    // Another element took it while the page was drawn: it is that element's.
    const first = on.page.element("first");
    const second = on.page.element("second");
    first.focus();
    vi.mocked(render).mockImplementationOnce((() => second.focus()) as never);
    drawing.draw();
    expect(on.page.activeElement).toBe(second);
    on.page.activeElement = on.page.body;
    drawing.draw();
    expect(on.page.activeElement).toBe(on.page.body);
  });
});

// The settings of the application tell no events, and the page kept what it had read of them: after the connection was lost, and
// when the person came back to them.
describe("the settings", () => {
  beforeEach(() => {
    vi.mocked(settingsChanged).mockClear();
    vi.mocked(loadWeb).mockClear();
  });

  it("are read again once the events come back", () => {
    FakeEventSource.opened[0].tell("hello");
    expect(settingsChanged).toHaveBeenCalledTimes(1);
    expect(loadWeb).toHaveBeenCalledTimes(1);
  });

  it("are read again when they change on the computer or on another device", () => {
    vi.mocked(settingsChanged).mockClear();
    state.doctor.stale = false;
    FakeEventSource.opened[0].tell("settings");
    expect(settingsChanged).toHaveBeenCalledTimes(1);
    expect(state.doctor.stale).toBe(true);
  });

  // A key of the configuration that a terminal or another device changed pulses its row where the page learns of it, whichever page is shown.
  it("have the rows of the keys of the configuration that the inventory changed pulse, as the inventory is read", () => {
    expect(inventoryListeners).toContain(pulseChangedKeys);
  });

  it("are read again whenever their page is opened", () => {
    go({ page: "overview" });
    vi.mocked(settingsChanged).mockClear();
    go({ page: "settings" });
    expect(settingsChanged).toHaveBeenCalledTimes(1);
    go({ page: "overview" }, true);
    go({ page: "settings" });
    expect(settingsChanged).toHaveBeenCalledTimes(2);
  });
});

// What the page of the notices needs of the frame: a way in that is a page over the others, the lists that remember their rows made to
// forget them, and the events that say that the notices changed.
describe("the notices", () => {
  const shown = FakeEventSource.opened;
  const stream = () => shown[0];
  const motions = () => vi.mocked(transition).mock.calls.map(([motion]) => motion);

  beforeEach(() => {
    vi.mocked(transition).mockClear();
    vi.mocked(forgetRows).mockClear();
    vi.mocked(loadNotices).mockClear();
    state.environment = "local";
  });

  it("are read again where the application says that they changed, for the environment that is shown, and for no other", () => {
    stream().tell("notices", "{}");
    expect(loadNotices).toHaveBeenCalledTimes(1);
    stream().tell("notices", '{"environment":"local"}');
    expect(loadNotices).toHaveBeenCalledTimes(2);
    stream().tell("notices", '{"environment":"container:0123456789ab"}');
    expect(loadNotices).toHaveBeenCalledTimes(2);
    state.environment = "container:0123456789ab";
    stream().tell("notices", '{"environment":"container:0123456789ab"}');
    expect(loadNotices).toHaveBeenCalledTimes(3);
    stream().tell("notices", "{}");
    expect(loadNotices).toHaveBeenCalledTimes(3);
  });

  it("are a page that opens over the one that opened it, and goes back to it", () => {
    go({ page: "overview" });
    vi.mocked(transition).mockClear();
    go({ page: "notices" });
    go({ page: "overview" }, true);
    go({ page: "notices" });
    go({ page: "settings" });
    expect(motions()).toEqual(["forward", "back", "forward", "back"]);
  });

  it("make the lists forget their rows as the page changes, so that what is shown at arrival is no arrival", () => {
    go({ page: "overview" });
    vi.mocked(forgetRows).mockClear();
    go({ page: "notices" });
    expect(forgetRows).toHaveBeenCalledTimes(1);
    go({ page: "overview" }, true);
    expect(forgetRows).toHaveBeenCalledTimes(2);
  });

  it("have their page drawn where the address is theirs, and their clock kept at every drawing of the page", () => {
    go({ page: "notices" });
    vi.mocked(noticesPage).mockClear();
    vi.mocked(reconcileNotices).mockClear();
    drawing.draw();
    expect(noticesPage).toHaveBeenCalledTimes(1);
    expect(reconcileNotices).toHaveBeenCalledTimes(1);
    expect(state.route).toEqual({ page: "notices" });
    // The navigation stays where it was: the notices belong to no destination.
    go({ page: "projects", project: null });
    go({ page: "notices" });
    expect(state.destination).toBe("projects");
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

  // The stream of a device that the page revokes, and that it is connected through, ends before the answer of the revocation.
  it("asks nothing and opens no stream while a revocation of this page's is on its way, and none where it ended the session", async () => {
    answering(notPaired);
    const streams = FakeEventSource.opened.length;
    state.revoking = 1;
    try {
      latest().onerror!();
      await vi.waitFor(() => expect(retries).toHaveLength(1));
      // The answer is not there yet when the three seconds are over: another three.
      retries[0]();
      expect(retries).toHaveLength(2);
      // It says that the session ended: there is nothing to open.
      state.ended = true;
    } finally {
      state.revoking = 0;
    }
    retries[1]();
    expect(retries).toHaveLength(2);
    expect(asked).toEqual([]);
    expect(FakeEventSource.opened).toHaveLength(streams);
    expect(location.href).toBe("https://gateway:8080/app#/overview");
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
