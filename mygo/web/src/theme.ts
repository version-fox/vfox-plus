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

// The colours of the page: the scheme of the seed of the application (GET /api/theme), set over the defaults of the style
// sheet, which are the scheme of the default seed, in the light or in the dark as the system asks. What draws on a canvas
// reads the colours of the document, and is told when they change.

/** The colour scheme of the application (pair.ThemeDTO): the colour of every role, light and dark, by its name. */
export interface Theme {
  seed: string;
  light: Record<string, string>;
  dark: Record<string, string>;
}

const ROLE = /^[a-z0-9-]+$/;
const COLOR = /^#[0-9a-f]{6}$/i;

/** The rules of a style sheet that give the page the colours of a theme; what is no role or no colour is left out. */
export function themeRules(theme: Theme): string {
  return (["light", "dark"] as const)
    .map((appearance) => {
      const declarations = Object.entries(theme[appearance] ?? {})
        .filter(([role, color]) => ROLE.test(role) && typeof color === "string" && COLOR.test(color))
        .map(([role, color]) => `--m3-${role}:${color}`);
      return declarations.length ? `:root[data-theme=${appearance}]{${declarations.join(";")}}` : "";
    })
    .join("");
}

const listeners = new Set<() => void>();

/** Calls `listener` whenever the colours of the page change. Returns what stops that. */
export function onThemeChange(listener: () => void): () => void {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

function changed(): void {
  listeners.forEach((listener) => listener());
}

// The style element that holds the rules of the application's scheme, after the style sheet of the page, whose defaults
// the rules override.
const RULES = "scheme";

/** Gives the page the colours of a theme. */
export function applyTheme(theme: Theme): void {
  const css = themeRules(theme);
  let style = document.getElementById(RULES) as HTMLStyleElement | null;
  if (!style) {
    if (!css) return;
    style = document.createElement("style");
    style.id = RULES;
    document.head.appendChild(style);
  }
  if (style.textContent === css) return;
  style.textContent = css;
  // The bars of the browser are in the surface of the page, of the scheme that the system asks for.
  for (const appearance of ["light", "dark"] as const) {
    const surface = theme[appearance]?.surface;
    if (surface && COLOR.test(surface)) {
      document.querySelector(`meta[name="theme-color"][media="(prefers-color-scheme: ${appearance})"]`)?.setAttribute("content", surface);
    }
  }
  changed();
}

/** How the page is lit: as the system asks, or always in the light or in the dark. */
export type ThemeChoice = "system" | "light" | "dark";

/** How the page moves: as the system asks, in full, or with less. */
export type MotionChoice = "system" | "full" | "reduced";

// What the person chose for this browser, which the page keeps in the storage of the browser: the computer's own choices (the
// settings of the desktop application) are another person's, on another screen.
const THEME_KEY = "vfox-plus-theme";
const MOTION_KEY = "vfox-plus-motion";

function kept<T extends string>(key: string, choices: readonly T[]): T {
  try {
    const value = localStorage.getItem(key);
    return choices.find((choice) => choice === value) ?? choices[0];
  } catch {
    /* private mode */
    return choices[0];
  }
}

function keep(key: string, value: string): void {
  try {
    if (value === "system") localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    /* private mode */
  }
}

const THEMES = ["system", "light", "dark"] as const;
const MOTIONS = ["system", "full", "reduced"] as const;
let theme: ThemeChoice = kept(THEME_KEY, THEMES);
let motion: MotionChoice = kept(MOTION_KEY, MOTIONS);
let dark: MediaQueryList | null = null;

/** The light or the dark that the person chose for this browser. */
export const themeChoice = (): ThemeChoice => theme;

/** How the person chose that the page moves. */
export const motionChoice = (): MotionChoice => motion;

// Puts the page in the light or in the dark that it is chosen to be, or that the system asks for.
function paint(): void {
  document.documentElement.dataset.theme = theme === "system" ? (dark?.matches ? "dark" : "light") : theme;
  document.documentElement.dataset.motionPref = motion;
  changed();
}

/** Keeps the choice of the light or the dark, and shows the page so. */
export function chooseTheme(choice: ThemeChoice): void {
  theme = choice;
  keep(THEME_KEY, choice);
  paint();
}

/** Keeps the choice of how the page moves, and shows the page so. */
export function chooseMotion(choice: MotionChoice): void {
  motion = choice;
  keep(MOTION_KEY, choice);
  paint();
}

/** Shows the page in the light or in the dark, as the person chose or the system asks, and follows the system from now on. */
export function followAppearance(): void {
  const query = window.matchMedia("(prefers-color-scheme: dark)");
  dark = query;
  const apply = paint;
  apply();
  try {
    query.addEventListener("change", apply);
  } catch {
    /* older browsers */
  }
}
