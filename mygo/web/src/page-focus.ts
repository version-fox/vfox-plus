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

// Where the focus is after a change of page. A change of page hides the element that had it, the row that was opened or the back
// button of the page that was left, and the focus falls to the body: a person with a keyboard starts again from the top of the
// document, and a screen reader says nothing of the page that came. So the focus goes where a person would look: back to what
// opened the page that is shown again, else to the heading of the page, which takes it for that. It stays where it is while that
// is still shown, as a row beside the details that it opened, or a button of the navigation that was pressed.

import { routeHash, type Route } from "./route";

/** What had the focus when a page was left for the one that it opened, by the address of the page that was left. */
const openers = new Map<string, HTMLElement>();

// The heading of the details that a route opened, which sit beside the list or in its place, and the heading of the page: its
// own title, which a phone leaves out of a first page for the title of its top bar (the first that is drawn is the one).
const DETAILS = ["#pages > .page.active .pane-detail .detailhead h2", "#pages > .page.active .pane-detail .pagetitle"];
const PAGE = ["#pages > .page.active .pagetitle", "#pageTitle"];

/**
 * Whether the element is drawn where it can take the focus, which one that a change of page hides or removes is not. Nor is one
 * that it only closes, as the dock of the tasks: it is still laid out, inert or hidden by its style, and the browser takes the
 * focus from it only a moment later.
 */
const shown = (element: Element | null | undefined): element is HTMLElement =>
  !!element?.isConnected && element.getClientRects().length > 0 && !element.closest("[inert]") && getComputedStyle(element).visibility !== "hidden";

function opensDetails(route: Route): boolean {
  return (route.page === "toolchain" && route.sdk !== null) || (route.page === "projects" && route.project !== null);
}

function headingOf(route: Route): HTMLElement | null {
  for (const selector of opensDetails(route) ? [...DETAILS, ...PAGE] : PAGE) {
    const found = document.querySelector<HTMLElement>(selector);
    if (shown(found)) return found;
  }
  return null;
}

/** Has going back to the page of `route` give the focus to `element`, as where what opened the page that is left is gone. */
export function returnTo(route: Route, element: HTMLElement): void {
  openers.set(routeHash(route), element);
}

// Gives the focus to the heading of the page of `route`, which takes it for that.
function focusHeading(route: Route): void {
  const heading = headingOf(route);
  if (!heading) return;
  // A heading is no stop of the Tab key, and takes the focus that the page gives it all the same.
  heading.tabIndex = -1;
  heading.focus({ preventScroll: true });
}

/**
 * Gives the focus back to `element` as what lay over the page of `route` closes, or to the heading of that page where the element
 * is not shown any more, as where a command of the palette went to another page before it opened its dialog.
 */
export function giveBack(element: HTMLElement, route: Route): void {
  if (shown(element)) element.focus({ preventScroll: true });
  else focusHeading(route);
}

/** Notes what has the focus as the page `from` is left for one that it opens, which going back to it gives the focus again. */
export function leaving(from: Route, back: boolean): void {
  // What has the focus as a page is left by the way back is not what opened that page.
  if (back) return;
  const active = document.activeElement as HTMLElement | null;
  if (active && active !== document.body) openers.set(routeHash(from), active);
  // Nothing has it, as after a button of a message that went: what opened a page from here before did not open this one.
  else openers.delete(routeHash(from));
}

/** Puts the focus where it belongs once the page of `route` is drawn, where a change of page took it from what had it. */
export function arrived(route: Route, back: boolean): void {
  const active = document.activeElement;
  if (active && active !== document.body && shown(active)) return;
  const opener = back ? openers.get(routeHash(route)) : undefined;
  if (shown(opener)) {
    opener.focus({ preventScroll: true });
    // What does not take it, as a button that turned unavailable meanwhile, leaves it to the heading.
    if (document.activeElement === opener) return;
  }
  focusHeading(route);
}
