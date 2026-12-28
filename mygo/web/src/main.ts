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

import "./theme.css";
import { render } from "lit-html";
import type { Task } from "./api";
import { initChrome, renderChrome } from "./chrome";
import { pulseChangedKeys } from "./config";
import { loadInventory, loadNotices, loadProjects, loadTasks, loadTheme, onInventory, onTasks, outdate, refreshAll, sceneChanged } from "./data";
import { renderDock, seenFailures } from "./dock";
import { el } from "./dom";
import { chosenEnvironment, chosenVfox, initEnvironments, loadEnvironments, renderEnvironments, restoreEnvironment } from "./environments";
import { setLang, systemLang } from "./i18n";
import { installerChanged, reconcileInstaller, reconnectInstaller } from "./installer";
import { TWO_PANES, twoPanes } from "./layout";
import { foldResolved, noticesPage, reconcileNotices } from "./notices";
import { closeOverlays, renderSheet } from "./overlay";
import { closePalette, renderPalette } from "./palette";
import { foldNew, overviewPage, reconcileOverview } from "./overview";
import { arrived, leaving } from "./page-focus";
import { chosenLanguage } from "./page-language";
import { projectsPage, reconcileProjects } from "./projects";
import { registryPage } from "./registry";
import { renderNow, setRenderer, update } from "./render";
import { depthOf, destinationOf, isOver, routeHash, type Page, type Route } from "./route";
import { navigate, startRouter } from "./router";
import { forgetRows } from "./row-memory";
import { eventEnvironment, LOCAL } from "./scope";
import { updatedPlugins, updateDetail } from "./sdk-data";
import { sessionHolds } from "./session";
import { initShortcuts } from "./shortcuts";
import { forgetSettings, loadWeb, reconcileSettings, settingsChanged, settingsPage } from "./settings";
import { reconcileSystem, renderSelectionBar, systemPage } from "./system";
import { setLive, state } from "./state";
import { dismissResults, followLogs, refreshOutputs, tasksPage, watchTasks } from "./tasks";
import { followAppearance } from "./theme";
import { reconcileToolchain, toolchainPage } from "./toolchain";
import { takeOpening, transition, type Motion } from "./transition";
import { isEnding } from "./version-model";

const PAGES: Record<Page, () => unknown> = {
  overview: overviewPage,
  projects: projectsPage,
  toolchain: toolchainPage,
  registry: registryPage,
  system: systemPage,
  tasks: tasksPage,
  notices: noticesPage,
  settings: settingsPage,
};

// Asks what the page that is shown needs and does not have yet.
function reconcile(): void {
  reconcileInstaller(chosenVfox(), chosenEnvironment());
  // The page of the notices keeps its times true while it is open, and nothing runs while it is not.
  reconcileNotices();
  switch (state.route.page) {
    case "overview":
      reconcileOverview();
      break;
    case "projects":
      reconcileProjects();
      break;
    case "toolchain":
      reconcileToolchain();
      break;
    case "system":
      reconcileSystem();
      break;
    case "settings":
      reconcileSettings();
      break;
    case "tasks":
      // Opening the list of the tasks shows every failure.
      seenFailures().see(state.tasks);
      dismissResults();
      break;
  }
}

function renderAll(): void {
  reconcile();
  const focused = document.activeElement as HTMLElement | null;
  renderChrome();
  renderEnvironments();
  const page = state.route.page;
  for (const section of document.querySelectorAll<HTMLElement>("#pages > .page")) {
    section.classList.toggle("active", section.id === "page-" + page);
  }
  render(PAGES[page](), el("page-" + page));
  // A list that is drawn again may put a row in another place, which a browser takes the focus from, as it does from what is removed
  // for a moment: what had it and is there still has it back.
  if (focused && focused !== document.body && focused.isConnected && document.activeElement === document.body) focused.focus({ preventScroll: true });
  // The logs that are open show the lines that arrived.
  followLogs();
  renderSelectionBar();
  renderDock();
  renderSheet();
  renderPalette();
}

/** How the page changes from one route to another. */
function motionBetween(from: Route, to: Route, back: boolean): Motion {
  // The tasks and the notices open over the page that opened them, and go back to it.
  if (isOver(to)) return "forward";
  if (isOver(from)) return "back";
  if (destinationOf(from) !== destinationOf(to)) return "destination";
  // Beside the list, what the details show fades through in their pane.
  if (twoPanes() && from.page === to.page && (to.page === "projects" || to.page === "toolchain")) return "detail";
  if (to.page === "registry" || to.page === "system") return "forward";
  if (from.page === "registry" || from.page === "system") return to.page === "toolchain" && !to.sdk ? "back" : "forward";
  if (depthOf(to) > depthOf(from)) return "forward";
  if (depthOf(to) < depthOf(from)) return "back";
  return back ? "back" : "detail";
}

// Where each page was scrolled to when it was left: the window, and the details of a page that has them beside its list, which
// scroll on their own there.
const scrolls = new Map<string, { page: number; details: number }>();

const detailsPane = () => document.querySelector<HTMLElement>("#pages > .page.active .pane-detail");

function scrollTo(route: Route, back: boolean, motion: Motion): void {
  const pane = detailsPane();
  const left = back ? scrolls.get(routeHash(route)) : undefined;
  // The details that are shown start at their top, and those gone back to where they were left. The list beside them keeps its
  // place by itself.
  if (pane) pane.scrollTop = left?.details ?? 0;
  if (back) {
    window.scrollTo(0, left?.page ?? 0);
    return;
  }
  if (motion !== "detail") {
    window.scrollTo(0, 0);
    return;
  }
  // The list keeps its place, and the top of the details is shown.
  if (pane && pane.getBoundingClientRect().top < 0) pane.scrollIntoView({ block: "start" });
}

let started = false;

function applyRoute(route: Route, back: boolean): void {
  const previous = state.route;
  const first = !started;
  const motion: Motion = started ? motionBetween(previous, route, back) : "none";
  const opening = takeOpening();
  if (started) scrolls.set(routeHash(previous), { page: window.scrollY, details: detailsPane()?.scrollTop ?? 0 });
  started = true;
  // What is over the pages is about the page that was shown: a confirmation would act from another one.
  closeOverlays();
  closePalette();
  // The lists that fold their rows away and grow them in do so for what changes while they are shown, not for the page that comes.
  forgetRows();
  // The settings of the application change with no event to say so: the page reads them anew as it is opened.
  if (route.page === "settings" && previous.page !== "settings") settingsChanged();
  // What has the focus is what opened the next page, which going back to this one gives the focus again.
  if (!first) leaving(previous, back);
  transition(
    motion,
    () => {
      state.route = route;
      state.destination = destinationOf(route) ?? state.destination;
      // Without the room for both, the list leaves the plugin that was open: opening it again reads it anew.
      if (route.page === "toolchain" && !route.sdk && !twoPanes()) state.detail = null;
      renderNow();
      scrollTo(route, back, motion);
      // The change of page hid what had the focus, which fell to the body: the page that came takes it. The first page does
      // not: the browser opens it with the focus at its start.
      if (!first) arrived(route, back);
    },
    // An item of a list grows into the page of its details.
    motion === "forward" && opening
      ? { from: opening, to: () => document.querySelector<HTMLElement>("#pages > .page.active .detailhead") }
      : undefined,
  );
}

// The pages show another environment: they forget what they showed of the last one.
function showEnvironment(): void {
  // The palette lists what the environment before had.
  closePalette();
  forgetSettings();
  forgetRows();
  // Its notices are others, which are listed from the top as the desktop does: the resolved ones folded, and the first few of
  // the new ones on the overview.
  foldResolved();
  foldNew();
  const route = state.route;
  if (route.page === "projects" && route.project !== null) navigate({ page: "projects", project: null }, { replace: true });
  else if (route.page === "toolchain" && route.sdk !== null) navigate({ page: "toolchain", sdk: null, download: false }, { replace: true });
  update();
  void refreshAll();
}

// Opens the stream of the events again in a while: once a revocation that this page asked for is answered, which says whether
// the session ended with it, and not where it did.
function reconnect(): void {
  window.setTimeout(() => {
    if (state.revoking) reconnect();
    else if (!state.ended) connectEvents();
  }, 3000);
}

function connectEvents(): void {
  let es: EventSource;
  try {
    es = new EventSource("/api/events");
  } catch {
    setLive(false);
    return;
  }
  es.onopen = () => setLive(true);
  es.onerror = () => {
    setLive(false);
    es.close();
    // A session that ended, with a change that this page asked for, has nothing to reconnect to: the page said where to pair again.
    if (state.ended) return;
    // The stream cannot say why it ended, and a session that ended from outside looks like a connection that broke. A call
    // that reads the status can: its 401 sends the page to where the browser pairs again, and the stream is opened anew only
    // where the session holds.
    void sessionHolds().then((holds) => {
      if (holds && !state.ended) reconnect();
    });
  };
  // The events of another environment than the one that is shown change the list of them only.
  const shown = (event: Event) => eventEnvironment((event as MessageEvent<string>).data) === state.environment;
  es.addEventListener("task", () => {
    // The conveyor carries the installations of every environment.
    sceneChanged();
    void loadTasks();
  });
  es.addEventListener("inventory", (event) => {
    if (!shown(event)) return;
    state.doctor.stale = true;
    settingsChanged();
    sceneChanged();
    outdate("system", "storage");
    void loadInventory();
  });
  es.addEventListener("system", (event) => {
    if (shown(event)) outdate("system");
  });
  es.addEventListener("shells", (event) => {
    if (shown(event)) outdate("shells");
  });
  es.addEventListener("installer", (event) => {
    if (shown(event)) installerChanged();
  });
  es.addEventListener("projects", (event) => {
    if (!shown(event)) return;
    sceneChanged();
    void loadProjects();
  });
  // What needs attention changed, or another device marked it.
  es.addEventListener("notices", (event) => {
    if (shown(event)) void loadNotices();
  });
  es.addEventListener("vfox", (event) => {
    void loadEnvironments();
    if (!shown(event)) return;
    state.doctor.stale = true;
    settingsChanged();
    sceneChanged();
    outdate("system", "shells", "storage");
    void loadInventory();
    void loadProjects();
  });
  es.addEventListener("environments", () => {
    void loadEnvironments();
    // The folders that the computer suggests are those of its development containers.
    void loadProjects();
  });
  // The settings of the application changed, on the computer or on another device.
  es.addEventListener("settings", () => {
    // The findings that a person ignores are settings too, so the health is read again.
    state.doctor.stale = true;
    settingsChanged();
    update();
  });
  // The application says "web" when the colour of its scheme changed, too.
  es.addEventListener("web", () => {
    loadWeb();
    void loadTheme();
  });
  es.addEventListener("hello", () => {
    reconnectInstaller();
    // What changed while the connection was lost, of which no event says: the settings, the port and the devices.
    settingsChanged();
    loadWeb();
    void loadTheme();
    void loadEnvironments().then(() => refreshAll());
  });
}

/* boot */
followAppearance();
void loadTheme();
{
  // The language that the person chose, here or on a page of the gateway, which keeps it.
  const mode = chosenLanguage();
  state.langMode = mode;
  setLang(mode === "system" ? systemLang() : mode);
}
restoreEnvironment();
setRenderer(renderAll);
initChrome();
initShortcuts();
initEnvironments(showEnvironment);
onInventory(updateDetail);
// The keys of the configuration that the inventory changed pulse their rows, whoever changed them (settings-motion.ts).
onInventory(pulseChangedKeys);
// The moves of the installed versions that were cancelled and have not ended.
let movingBack: number[] = [];
onTasks((tasks) => {
  const ended = watchTasks(tasks);
  updatedPlugins(ended);
  // A move of the installed versions that ended, well or not, changed what the settings say of their folder. A cancelled one
  // says so before its process has put everything back, and the folder is read again once that has ended too.
  const move = (task: Task) => task.operation === "migrate" && (task.environment || LOCAL) === state.environment;
  const back = movingBack.filter((id) => !tasks.some((task) => task.id === id && isEnding(task)));
  movingBack = tasks.filter((task) => move(task) && isEnding(task)).map((task) => task.id);
  if (back.length || ended.some(move)) outdate("storage");
  refreshOutputs(tasks);
});
matchMedia(TWO_PANES).addEventListener("change", update);
startRouter(applyRoute);
// The environments come first: the page may have shown one that the computer no longer has.
void loadEnvironments().then(() => refreshAll());
connectEvents();
