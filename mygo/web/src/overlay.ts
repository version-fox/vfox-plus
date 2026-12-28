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

// What lies over the pages: the menu of a button, and the sheet that is a dialog
// with a form. Both are templates of lit-html, which the page draws again with
// the rest, so that a sheet can show what arrives while it is open.

import { html, nothing, render } from "lit-html";
import { keyed } from "lit-html/directives/keyed.js";
import { repeat } from "lit-html/directives/repeat.js";
import { dismissConfirm } from "./api";
import { composing } from "./keys";
import { closeOnScrim, focusInto, syncModality } from "./modal";
import { giveBack } from "./page-focus";
import { update } from "./render";
import { state } from "./state";
import { popIn, popOut, roll, takeOpener, unroll } from "./surfaces";
import { lessMotion } from "./transition";
import { icon } from "./ui";

export interface MenuItem {
  id?: string;
  /** What tells the entry from the others of the menu where two of them read the same: the label where it is left out. */
  key?: string;
  icon: string;
  label: string;
  danger?: boolean;
  /** Set on the entries of a menu of choices: whether this one holds the choice. */
  selected?: boolean;
  onclick?: () => void;
}

// The button that opened the menu, which gets the focus back.
let opener: HTMLElement | null = null;

const menuElement = () => document.getElementById("menu");

// The room between a menu and its button, between a menu and the edges of the window, and the least that a side of a button
// has for a menu to lie there: two entries.
const MENU_GAP = 6;
const MENU_EDGE = 8;
const MENU_LEAST = 96;

/**
 * Where a menu of this height goes in a window of this height, beside the button at `anchor`, and how tall it may be there: under
 * the button where it fits, else over it where it fits there, else on the side with the most room, where it scrolls (kit.Menu of
 * the desktop). Where neither side has the room of two entries, as in a very short window, it lies over its button.
 */
export function placeMenu(anchor: { top: number; bottom: number }, height: number, viewport: number): { top: number; maxHeight: number } {
  const below = viewport - MENU_EDGE - (anchor.bottom + MENU_GAP);
  const above = anchor.top - MENU_GAP - MENU_EDGE;
  const under = { top: Math.max(MENU_EDGE, anchor.bottom + MENU_GAP), maxHeight: below };
  const over = { top: Math.max(MENU_EDGE, anchor.top - MENU_GAP - Math.min(height, above)), maxHeight: above };
  if (height <= below) return under;
  if (height <= above) return over;
  if (Math.max(below, above) < Math.min(height, MENU_LEAST)) return { top: MENU_EDGE, maxHeight: viewport - 2 * MENU_EDGE };
  return below >= above ? under : over;
}

/** Opens a menu under `anchor`, whose end the menu aligns with where `alignEnd`, as for a button at the end of a row. */
export function openMenu(anchor: Element, items: MenuItem[], { alignEnd = false } = {}): void {
  const menu = menuElement();
  if (!menu) return;
  closeMenu();
  opener = anchor as HTMLElement;
  render(
    html`${repeat(
      items,
      (item) => item.key ?? item.label,
      (item) => html`<button type="button" role=${item.selected === undefined ? "menuitem" : "menuitemradio"}
        aria-checked=${item.selected === undefined ? nothing : String(item.selected)} class=${item.danger ? "danger" : ""} data-item=${item.id ?? ""}
        @click=${() => {
          closeMenu();
          // A dialog that the item opens gives the focus back to the button of the menu.
          opener?.focus({ preventScroll: true });
          item.onclick?.();
        }}>${icon(item.icon)}<span>${item.label}</span></button>`,
    )}`,
    menu,
  );
  menu.classList.add("open");
  anchor.setAttribute("aria-expanded", "true");
  // Measured at the start of the window, where nothing narrows it, as wide and as tall as its entries are.
  Object.assign(menu.style, { left: "0px", top: "0px", minWidth: "", maxHeight: "" });
  menu.scrollTop = 0;
  const box = anchor.getBoundingClientRect();
  const width = Math.max(220, menu.offsetWidth);
  const x = Math.min(alignEnd ? box.right - width : box.left, window.innerWidth - width - MENU_EDGE);
  const { top, maxHeight } = placeMenu(box, menu.offsetHeight, window.innerHeight);
  menu.style.minWidth = width + "px";
  menu.style.left = Math.max(MENU_EDGE, x) + "px";
  menu.style.top = top + "px";
  menu.style.maxHeight = maxHeight + "px";
  // It grows from the point where its box meets that of its anchor (surfaces.ts: pivot), and its entries come after one another.
  unroll(menu, box, alignEnd);
  // The focus starts on the choice of a menu of choices, and else on the first entry, which a long menu scrolls to.
  const first = menu.querySelector<HTMLElement>('button[aria-checked="true"]') ?? menu.querySelector<HTMLElement>("button");
  first?.focus({ preventScroll: true });
  if (first && first.offsetTop + first.offsetHeight > menu.clientHeight) menu.scrollTop = first.offsetTop - (menu.clientHeight - first.offsetHeight) / 2;
  window.setTimeout(() => {
    document.addEventListener("click", closeMenu, { once: true });
    document.addEventListener("keydown", menuKeys);
  }, 0);
}

function menuKeys(event: KeyboardEvent): void {
  const menu = menuElement();
  if (!menu?.classList.contains("open") || composing(event)) return;
  if (event.key === "Escape" || event.key === "Tab") {
    const to = opener;
    closeMenu();
    to?.focus({ preventScroll: true });
    if (event.key === "Escape") event.preventDefault();
    return;
  }
  if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
  event.preventDefault();
  const buttons = [...menu.querySelectorAll<HTMLElement>("button")];
  const at = buttons.indexOf(document.activeElement as HTMLElement);
  const step = event.key === "ArrowDown" ? 1 : -1;
  buttons[(at + step + buttons.length) % buttons.length]?.focus();
}

export function closeMenu(): void {
  document.removeEventListener("click", closeMenu);
  document.removeEventListener("keydown", menuKeys);
  opener?.setAttribute("aria-expanded", "false");
  const menu = menuElement();
  if (!menu?.classList.contains("open")) return;
  roll(menu);
  menu.classList.remove("open");
}

/** A dialog with a form, over the pages. */
export interface Sheet {
  title: () => string;
  icon?: string;
  /** What the sheet shows; it is drawn again with the page. */
  body: (close: () => void) => unknown;
  /**
   * Which step of a flow the sheet shows, where it has more than one (the field that asks, and then what that asked for): the body
   * of a step that comes moves in from the end where the step is further on than the one before it, and from the start where it is
   * a step back, as a page that opens over another does (`.sheetstep` of the style sheet). The step that the sheet opens with does
   * not move: the sheet itself comes in.
   */
  step?: () => number;
  onClose?: () => void;
}

/** From which side the body of a step arrives: none for the first. */
export type StepWay = "" | "forward" | "back";

/**
 * The way that the body of the step arrives, where `before` is the step that was shown last (none for the first drawing) and `way`
 * is the way of the last change: the step that is further on comes forward, one that is behind it comes back, and the same step
 * keeps the way that it came, which its element still plays (a drawing again does not make the element again).
 */
export function stepWay(before: number | undefined, step: number, way: StepWay): StepWay {
  if (before === undefined || step === before) return way;
  return step > before ? "forward" : "back";
}

let current: { sheet: Sheet; key: number; step?: number; way: StepWay } | null = null;
let opened = 0;
// What had the focus before the sheet opened.
let before: HTMLElement | null = null;

const scrim = () => document.getElementById("sheet");

function onEscape(event: KeyboardEvent): void {
  if (event.key !== "Escape" || composing(event) || event.defaultPrevented) return;
  // What lies over the sheet takes the key first: the confirmation, and the menu of a button of the sheet. The listener of the menu
  // is added a moment after the menu opens, so this one, which is older, hears the key before it, and the menu is still open here;
  // it closes with this key, and the sheet with the next one (shortcuts.ts reads an open menu as covering the page the same way).
  if (document.getElementById("scrim")?.classList.contains("open") || menuElement()?.classList.contains("open")) return;
  closeSheet();
}

/** Opens a sheet, in the place of one that is open; the result closes it. */
export function openSheet(sheet: Sheet): () => void {
  const element = scrim();
  if (!element) return () => {};
  // The control that was pressed to open it, which the sheet grows from (surfaces.ts); none for a sheet that a timer or an answer opens.
  const opener = takeOpener();
  const coming = !element.classList.contains("open");
  if (!current) before = document.activeElement as HTMLElement | null;
  current?.sheet.onClose?.();
  const key = ++opened;
  current = { sheet, key, way: "" };
  element.classList.add("open");
  closeOnScrim(element, closeSheet);
  document.addEventListener("keydown", onEscape);
  renderSheet();
  syncModality();
  // The focus is in the sheet from the start, and on what asks for it once the sheet is shown, which takes a moment.
  const dialog = element.querySelector<HTMLElement>(".dialog");
  dialog?.focus({ preventScroll: true });
  window.setTimeout(() => {
    if (current?.key === key && dialog) focusInto(dialog);
  }, 50);
  update();
  // A sheet that replaces one that is open does not come again; the one that is opened grows from its control.
  if (coming) popIn(element, opener);
  return () => {
    if (current?.key === key) closeSheet();
  };
}

export function closeSheet(): void {
  const element = scrim();
  if (!current || !element) return;
  const sheet = current.sheet;
  current = null;
  // It goes back into the control that it grew from, on a copy of it (surfaces.ts), and is gone at once.
  popOut(element);
  element.classList.remove("open");
  closeOnScrim(element, null);
  document.removeEventListener("keydown", onEscape);
  renderSheet();
  // What is behind the sheet takes the focus again before the element that had it gets it back.
  syncModality();
  sheet.onClose?.();
  if (before) giveBack(before, state.route);
  before = null;
}

/** Closes what lies over the pages, which is about the page that was shown: the confirmation, the sheet and the menu. */
export function closeOverlays(): void {
  dismissConfirm();
  closeSheet();
  closeMenu();
}

/** Whether a sheet is open. */
export function sheetOpen(): boolean {
  return current !== null;
}

export function renderSheet(): void {
  const box = document.getElementById("sheetBody");
  const title = document.getElementById("sheetTitle");
  const mark = document.getElementById("sheetIcon");
  if (!box || !title || !mark) return;
  if (!current) {
    render(nothing, box);
    return;
  }
  const { sheet, key } = current;
  title.textContent = sheet.title();
  render(sheet.icon ? icon(sheet.icon) : nothing, mark);
  // A sheet that sends a request closes when the computer accepts it, which may be after another sheet took its place: the
  // close that it is given closes it alone.
  const body = sheet.body(() => (current?.key === key ? closeSheet() : undefined));
  if (!sheet.step) {
    render(keyed(key, body), box);
    return;
  }
  // A step is its own element, made as the step changes, which plays the way that it came by: the style sheet moves it. For a person
  // who asks for less motion it has no way to play, and is there at once: the style sheet would have it start from where it comes
  // for a frame.
  const step = sheet.step();
  current.way = stepWay(current.step, step, current.way);
  current.step = step;
  const way = lessMotion() ? "" : current.way;
  render(keyed(key, keyed(step, html`<div class=${("sheetstep " + way).trim()}>${body}</div>`)), box);
}
