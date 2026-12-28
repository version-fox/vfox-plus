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

// The colours that the pictures are drawn in: the roles of the colour scheme of the page, which are read from its style,
// and what the drawings of the desktop do with colours (mygo/ui/picture).

import { stableHash } from "./dom";

/** A colour: red, green and blue from 0 to 255, and how opaque it is from 0 to 1. */
export interface Color {
  r: number;
  g: number;
  b: number;
  a: number;
}

export const BLACK: Color = { r: 0, g: 0, b: 0, a: 1 };
export const WHITE: Color = { r: 255, g: 255, b: 255, a: 1 };

const clamp01 = (v: number) => Math.min(Math.max(v, 0), 1);

/** A number of a colour function: `103`, `103.5`, `.5`, `1e-7` or `50%`. */
const NUMBER = /^[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?%?$/i;

/** The value of a number of a colour function, `unit` times itself where it is a plain number, and a share of 255 where it is a percentage; null for what is no number. */
function channelOf(token: string | undefined, unit: number): number | null {
  if (token === undefined || !NUMBER.test(token)) return null;
  const value = parseFloat(token);
  return token.endsWith("%") ? (value / 100) * 255 : value * unit;
}

/** The colour of `rgb(103, 80, 164)`, `rgba(103 80 164 / 50%)` and `color(srgb 0.4 0.3 0.6 / 0.5)`, null for anything else (or for the other spaces of `color()`). */
function parseFunction(text: string): Color | null {
  const call = /^(rgba?|color)\(\s*([^()]*?)\s*\)$/i.exec(text);
  if (!call) return null;
  const color = call[1].toLowerCase() === "color";
  let args = call[2];
  if (color) {
    // The colours of the other spaces (`display-p3`, `oklab`) are not those of the screen of this page: they are not read.
    const space = /^srgb\s+/i.exec(args);
    if (!space) return null;
    args = args.slice(space[0].length);
  }
  const [channels, fraction, ...more] = args.split("/").map((part) => part.trim());
  if (more.length > 0) return null;
  const tokens = channels.split(/[\s,]+/).filter(Boolean);
  // `rgba(103, 80, 164, 0.5)` has its opacity after the comma, as the colours of the old writing do.
  const opacity = fraction ?? (!color && tokens.length === 4 ? tokens.pop() : undefined);
  if (tokens.length !== 3) return null;
  // The numbers of `rgb()` go from 0 to 255, and those of `color(srgb)` from 0 to 1.
  const [r, g, b] = tokens.map((token) => channelOf(token, color ? 255 : 1));
  if (r === null || g === null || b === null) return null;
  let a = 1;
  if (opacity !== undefined) {
    if (!NUMBER.test(opacity)) return null;
    a = clamp01(opacity.endsWith("%") ? parseFloat(opacity) / 100 : parseFloat(opacity));
  }
  const byte = (value: number) => Math.min(Math.max(Math.round(value), 0), 255);
  return { r: byte(r), g: byte(g), b: byte(b), a };
}

/**
 * The colour of `#rrggbb` or `#rgb`, as the style sheet writes the roles, and of what the browser says of a colour that it knows
 * (a property that was registered as a `<color>`, as theme-fade.ts does with the roles, is given back as `rgb(103, 80, 164)`,
 * `rgba(0, 0, 0, 0.32)`, or `color(srgb 0.5 0 0.5)` where it was mixed, and with fractions where it is on its way between two
 * colours): the three notations of `rgb()` (with commas, with spaces and a `/` for the opacity, and with percentages) and
 * `color(srgb …)`, whose channels are rounded to a whole number from 0 to 255. Null for anything else.
 */
export function parseColor(text: string): Color | null {
  const trimmed = text.trim();
  const hex = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(trimmed)?.[1];
  if (!hex) return parseFunction(trimmed);
  const full = hex.length === 3 ? [...hex].map((c) => c + c).join("") : hex;
  const value = parseInt(full, 16);
  return { r: value >> 16, g: (value >> 8) & 255, b: value & 255, a: 1 };
}

/** The colour as a style of a canvas. */
export function css(c: Color): string {
  return `rgba(${c.r},${c.g},${c.b},${+c.a.toFixed(4)})`;
}

/** The colour, `factor` times as opaque. */
export function alpha(c: Color, factor: number): Color {
  return { ...c, a: clamp01(c.a * factor) };
}

/** The colour between `a` and `b`, with `t` from 0 (a) to 1 (b). */
export function mix(a: Color, b: Color, t: number): Color {
  const k = clamp01(t);
  const channel = (x: number, y: number) => Math.floor(x + (y - x) * k + 0.5);
  return { r: channel(a.r, b.r), g: channel(a.g, b.g), b: channel(a.b, b.b), a: a.a + (b.a - a.a) * k };
}

/** The colour darker by `k`, or lighter by `-k`. */
export function shade(c: Color, k: number): Color {
  return k > 0 ? mix(c, { ...BLACK, a: c.a }, k) : mix(c, { ...WHITE, a: c.a }, -k);
}

/** The roles that the pictures draw with. */
export const ROLES = [
  "surface",
  "surfaceContainer",
  "surfaceContainerLow",
  "surfaceContainerHigh",
  "surfaceContainerHighest",
  "onSurface",
  "onSurfaceVariant",
  "outline",
  "outlineVariant",
  "primary",
  "onPrimary",
  "primaryContainer",
  "onPrimaryContainer",
  "primaryFixedDim",
  "onPrimaryFixed",
  "secondary",
  "onSecondary",
  "secondaryContainer",
  "onSecondaryContainer",
  "tertiary",
  "onTertiary",
  "tertiaryContainer",
  "onTertiaryContainer",
  "error",
  "onError",
  "errorContainer",
  "onErrorContainer",
] as const;

/** The colour scheme of the page. */
export type Palette = Record<(typeof ROLES)[number], Color>;

/** The custom property of the style sheet that holds a role: `--m3-surface-container-low`. */
export function variableOf(role: string): string {
  return "--m3-" + role.replace(/[A-Z]/g, (c) => "-" + c.toLowerCase());
}

/** The scheme whose custom properties `value` reads, such as those of the computed style of the document. */
export function readPalette(value: (property: string) => string): Palette {
  return Object.fromEntries(ROLES.map((role) => [role, parseColor(value(variableOf(role))) ?? BLACK])) as Palette;
}

/** The colour of a plugin over a ground, which goes with the colours of its avatar. */
export function accentColor(cs: Palette, name: string): Color {
  switch (stableHash(name) % 3) {
    case 1:
      return cs.secondary;
    case 2:
      return cs.tertiary;
    default:
      return cs.primary;
  }
}

/** The colours of the avatar of a name, one of three pairs picked by its hash: those of the page (see avatarClass). */
export function avatarColors(cs: Palette, name: string): { background: Color; foreground: Color } {
  switch (stableHash(name) % 3) {
    case 1:
      return { background: cs.secondary, foreground: cs.onSecondary };
    case 2:
      return { background: cs.tertiaryContainer, foreground: cs.onTertiaryContainer };
    default:
      return { background: cs.primaryFixedDim, foreground: cs.onPrimaryFixed };
  }
}
