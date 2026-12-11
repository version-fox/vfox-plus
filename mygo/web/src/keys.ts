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

// The keys of the shortcuts (shortcuts.ts) and how a tooltip says them. Light on purpose, as the navigation says them too.

import type { Route } from "./route";

/** The pages of Ctrl+1 to Ctrl+5: the destinations of the navigation and the list of the tasks. */
export const SHORTCUT_PAGES: Route[] = [
  { page: "overview" },
  { page: "projects", project: null },
  { page: "toolchain", sdk: null, download: false },
  { page: "settings" },
  { page: "tasks" },
];

export const onMac = (): boolean => /Mac|iPhone|iPad/.test(globalThis.navigator?.platform ?? "");

/** A shortcut as a tooltip says it: Ctrl+K, or ⌘K on a Mac. */
export function shortcutLabel(key: string): string {
  return onMac() ? "⌘" + key : "Ctrl+" + key;
}

/**
 * Whether a key is part of what an input method composes, as for Chinese or Japanese, and so none of the page's: the Enter
 * that confirms it and the Escape that cancels it are the method's. Safari ends the composition first, and sends that key
 * afterwards, with the key code 229.
 */
export const composing = (event: Pick<KeyboardEvent, "isComposing" | "keyCode">): boolean => event.isComposing || event.keyCode === 229;

/** The number of the key that opens a page, 0 for a page without one. */
export const pageKey = (page: Route["page"]): number => SHORTCUT_PAGES.findIndex((route) => route.page === page) + 1;
