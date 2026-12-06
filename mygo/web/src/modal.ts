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

// What lies over the pages and keeps the keyboard from them: the sheet, and over it the confirmation. While one is open,
// what is behind it is inert, so that no key reaches it, and the focus is in the one on top
// (docs/en/dev/ui-spec.md#accessibility). The menu and the messages at the foot of the page, which are over both, stay.

// What takes the focus in a dialog, in the order of the page.
const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), summary, [tabindex]:not([tabindex="-1"])';

const isOpen = (id: string) => !!document.getElementById(id)?.classList.contains("open");

/** Makes inert what is behind the sheet and the confirmation that are open, and frees what no longer is. */
export function syncModality(): void {
  const confirmation = isOpen("scrim");
  const behind = confirmation || isOpen("sheet");
  for (const element of document.querySelectorAll<HTMLElement>(".app, #barNav")) element.inert = behind;
  const sheet = document.getElementById("sheet");
  // The confirmation lies over the sheet.
  if (sheet) sheet.inert = confirmation;
}

/** Moves the focus into a dialog: to the control that asks for it, else to its first one, else to the dialog itself. */
export function focusInto(dialog: HTMLElement): void {
  const target = dialog.querySelector<HTMLElement>("[data-autofocus]") ?? dialog.querySelector<HTMLElement>(FOCUSABLE) ?? dialog;
  target.focus({ preventScroll: true });
}
