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

// The frame of the page: the navigation of the rail and of the bar, the title of
// the top bar of a phone, the strip that says that the page reconnects, and the
// room that the dock and the toolbar take at the foot of the page.

import { html, nothing, render } from "lit-html";
import { repeat } from "lit-html/directives/repeat.js";
import { el } from "./dom";
import { getLang, t, type Key } from "./i18n";
import { pageKey, shortcutLabel } from "./keys";
import { badgeCount, badgeName, noticesOf, unreadOf } from "./notices-model";
import { findProject } from "./project-model";
import { destinationRoute, isSubPage, type Destination, type Route } from "./route";
import { navigate } from "./router";
import { state } from "./state";
import { icon } from "./ui";

export const DESTINATIONS: { page: Destination; label: Key; line: () => unknown; fill: () => unknown }[] = [
  { page: "overview", label: "overview", line: () => icon("space-dashboard", "line"), fill: () => icon("space-dashboard-fill", "fill") },
  { page: "projects", label: "projects", line: () => icon("folder-code", "line"), fill: () => icon("folder-code-fill", "fill") },
  { page: "toolchain", label: "toolchain", line: () => icon("construction", "line"), fill: () => icon("construction-fill", "fill") },
  { page: "settings", label: "settings", line: () => icon("settings", "line"), fill: () => icon("settings-fill", "fill") },
];

/** What a destination counts, on its icon: the overview, how many notices are new (at most 99); none for the others. */
function counted(page: Destination): number {
  return page === "overview" ? badgeCount(unreadOf(noticesOf(state.notices))) : 0;
}

/**
 * A destination of the navigation, as the rail and the bar draw it; the one that is open is the current page. The badge of the
 * overview tells from every other page that something needs attention. Assistive technology reads what it counts after the name
 * of the destination, as the description of the button, which `place` tells apart from that of the other navigation: the name
 * stays the label alone, as on the desktop.
 */
export function destinationButton(d: (typeof DESTINATIONS)[number], current: boolean, place: "rail" | "bar" = "rail") {
  const count = counted(d.page);
  const described = place + "-badge-name";
  return html`<button type="button" class="dest" data-tab=${d.page} aria-current=${current ? "page" : "false"}
    title=${t(d.label) + " (" + shortcutLabel(String(pageKey(d.page))) + ")"} aria-describedby=${count ? described : nothing} @click=${() => navigate(destinationRoute(d.page))}>
    <span class="pill">${d.line()}${d.fill()}${count ? html`<span class="badge" aria-hidden="true">${count}</span>` : nothing}</span><span class="lbl">${t(d.label)}</span>
    ${count ? html`<span id=${described} hidden>${badgeName(count)}</span>` : nothing}
  </button>`;
}

const navigation = (place: "rail" | "bar") =>
  repeat(
    DESTINATIONS,
    (d) => d.page,
    (d) => destinationButton(d, state.destination === d.page, place),
  );

/** The last folder of a path, as a computer of either kind writes it. */
const folderName = (path: string) => path.split(/[\\/]/).filter(Boolean).pop() ?? path;

/** What names the page that is shown, in the language of the page: its destination, or for a page below one, the page itself. */
function pageName(route: Route): string {
  switch (route.page) {
    case "projects":
      return route.project === null ? t("projects") : (findProject(state.projects, route.project)?.name ?? folderName(route.project));
    case "toolchain":
      if (route.sdk === null) return t("toolchain");
      return route.download ? t("downloadVersion") + " · " + route.sdk : route.sdk;
    case "registry":
      return t("plugins");
    case "system":
      return t("systemTitle");
    case "tasks":
      return t("tasks");
    case "notices":
      return t("noticesTitle");
    default:
      return t(route.page);
  }
}

/** The title of the document, which the tab, the history and the list of the windows say: the page that is shown, and the product. */
export function documentTitle(route: Route): string {
  return pageName(route) + " · vfox+";
}

export function renderChrome(): void {
  document.documentElement.lang = getLang() === "zh" ? "zh-CN" : "en";
  render(html`${navigation("rail")}`, el("railNav"));
  render(html`${navigation("bar")}`, el("barNav"));
  const route = state.route;
  document.title = documentTitle(route);
  // The bar of a phone names the destination; a page below it names itself, with its back button.
  el("pageTitle").textContent = t(state.destination);
  document.body.dataset.page = route.page;
  document.body.toggleAttribute("data-sub", isSubPage(route));
  el("offlineText").textContent = t("reconnecting");
  const toggle = el("railToggle");
  toggle.setAttribute("aria-label", t("menu"));
  toggle.title = t("menu");
  el("rail").setAttribute("aria-label", t("navigation"));
  el("barNav").setAttribute("aria-label", t("navigation"));
  for (const id of ["paletteRail", "paletteTop"]) {
    const button = document.getElementById(id);
    if (!button) continue;
    button.setAttribute("aria-label", t("paletteOpen"));
    button.title = t("paletteOpen") + " (" + shortcutLabel("K") + ")";
  }
}

// Where the browser keeps whether the rail is expanded (railExpanded of the desktop).
const RAIL = "vfox-plus-rail-expanded";

/** Whether the person left the rail expanded. */
export function railExpanded(): boolean {
  try {
    return localStorage.getItem(RAIL) === "true";
  } catch {
    return false; /* private mode */
  }
}

function widenRail(expanded: boolean): void {
  el("rail").classList.toggle("expanded", expanded);
  const toggle = el("railToggle");
  toggle.setAttribute("aria-expanded", String(expanded));
  toggle.querySelector("use")?.setAttribute("href", expanded ? "#i-menu-open" : "#i-menu");
}

// The messages at the foot of the page stay above the dock and the toolbar of a selection, which are as high as what they
// say makes them (see #snacks in the style sheet).
function keepAboveFoot(): void {
  const foot = document.querySelector<HTMLElement>(".foot");
  const messages = document.getElementById("snacks");
  if (!foot || !messages) return;
  new ResizeObserver(() => messages.style.setProperty("--foot-room", foot.offsetHeight + "px")).observe(foot);
}

/** Wires the parts of the frame that are not drawn again: the button that widens the rail, and the room of the foot. */
export function initChrome(): void {
  const rail = el("rail");
  // The rail comes as it was left, without growing into it.
  rail.classList.add("still");
  widenRail(railExpanded());
  void rail.offsetWidth;
  rail.classList.remove("still");
  el("railToggle").onclick = () => {
    const expanded = !rail.classList.contains("expanded");
    widenRail(expanded);
    try {
      localStorage.setItem(RAIL, String(expanded));
    } catch {
      /* private mode */
    }
  };
  keepAboveFoot();
}
