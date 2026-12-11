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

// The keyboard shortcuts of the page, those of the desktop: Ctrl+K opens the command palette, Ctrl+1 to Ctrl+5 the main
// pages, Ctrl+, the settings, Ctrl+F or / the search of the page, or the palette where it has none, and Escape goes back; ⌘ in
// the place of Ctrl on a Mac.
// The keys that reload the page are the browser's.

import { composing, onMac, SHORTCUT_PAGES } from "./keys";
import { twoPanes } from "./layout";
import { closePalette, openPalette, paletteShown } from "./palette";
import { destinationOf, isOver, isSubPage, parentRoute, type Route } from "./route";
import { goBack, goUp, navigate, openedFrom } from "./router";
import { state } from "./state";

// The search fields of the pages, of which the one that is shown takes the focus: one that the style hides, as the list beside
// the details where there is no room for both, is none.
const SEARCHES = ["#vSearch", "#pluginSearch", "#sdkSearch"];

const typing = (target: EventTarget | null) => {
  const element = target as (HTMLElement & { isContentEditable?: boolean }) | null;
  return !!element && (/^(INPUT|TEXTAREA|SELECT)$/.test(element.tagName ?? "") || !!element.isContentEditable);
};

// What lies over the pages takes the keys itself.
const covered = () => ["sheet", "scrim", "menu"].some((id) => document.getElementById(id)?.classList.contains("open"));

function pageSearch(): HTMLElement | null {
  for (const selector of SEARCHES) {
    const field = document.querySelector<HTMLElement>("#pages > .page.active " + selector);
    if (field?.getClientRects().length) return field;
  }
  return null;
}

// The pages whose list has a search, which lacks it where there is nothing to search, as without a plugin, or where the list
// could not be read.
const searched = (route: Route) => route.page === "registry" || (route.page === "toolchain" && (route.sdk === null || route.download));

// Where Escape leads from the page on show, null where it leads nowhere: where its back button does, as the tasks and the
// notices go back to the page that they were opened from, and a page below another up to it. Where a list and its details are
// side by side, the details have no back button: Escape leads back only to another page that opened them, as on the desktop.
function wayOut(route: Route): (() => void) | null {
  if (!isSubPage(route)) return null;
  if (isOver(route)) return () => goBack(parentRoute(route));
  const chosen = (route.page === "toolchain" && route.sdk !== null && !route.download) || (route.page === "projects" && route.project !== null);
  if (!chosen || !twoPanes()) return () => goUp(parentRoute(route));
  const from = openedFrom();
  return from && destinationOf(from) !== destinationOf(route) ? () => history.back() : null;
}

/** Does what a key of the page is for, where it is one and nothing over the pages takes it. */
export function onShortcut(event: KeyboardEvent): void {
  if (event.altKey || event.defaultPrevented || composing(event)) return;
  const mod = onMac() ? event.metaKey : event.ctrlKey;
  const key = event.key;
  if (mod && !event.shiftKey && key.toLowerCase() === "k") {
    if (covered()) return;
    event.preventDefault();
    if (paletteShown()) closePalette();
    else openPalette();
    return;
  }
  if (paletteShown() || covered()) return;
  if (mod && !event.shiftKey) {
    const number = Number(key);
    if (number >= 1 && number <= SHORTCUT_PAGES.length) {
      event.preventDefault();
      navigate(SHORTCUT_PAGES[number - 1]);
    } else if (key === ",") {
      event.preventDefault();
      navigate({ page: "settings" });
    } else if (key.toLowerCase() === "f") {
      const search = pageSearch();
      // Elsewhere the search of the browser is of use.
      if (!search && !searched(state.route)) return;
      event.preventDefault();
      if (!search) {
        openPalette();
        return;
      }
      search.focus();
      (search as HTMLInputElement).select?.();
    }
    return;
  }
  if (event.ctrlKey || event.metaKey) return;
  if (key === "/" && !typing(event.target)) {
    event.preventDefault();
    const search = pageSearch();
    // A page without a search finds with the palette, as on the desktop.
    if (search) search.focus();
    else openPalette();
    return;
  }
  if (key !== "Escape") return;
  if (typing(event.target)) {
    // A search field empties itself first; then the key leaves it.
    if (!(event.target as HTMLInputElement).value) (event.target as HTMLElement).blur();
    return;
  }
  const out = wayOut(state.route);
  if (out) {
    event.preventDefault();
    out();
  }
}

export { shortcutLabel } from "./keys";

/** Listens for the shortcuts of the page, and opens the palette from the buttons of the navigation. */
export function initShortcuts(): void {
  document.addEventListener("keydown", onShortcut);
  for (const id of ["paletteRail", "paletteTop"]) {
    const button = document.getElementById(id);
    if (button) button.onclick = () => openPalette();
  }
}
