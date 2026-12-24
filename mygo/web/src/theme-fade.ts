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

// The colours of the page fade into those of the theme that was chosen, in the light or in the dark (docs/en/dev/design-system.md#settings-in-motion).
// It is not a transition of the page, which would take a picture of the old page and blend it with the new one: the colour of every role
// (`--m3-primary` and the others of the style sheet) is a colour that the browser knows, and moves from the old value to the new one
// on the slow spring of effects, which does not overshoot, so that each element goes from its old colour to its new one, and what
// the page draws with them follows. The style sheet gives no `transition` to a colour of a role; this one is set on the root of
// the page for the length of the fade and taken away, and with it everything that runs: a timer for the length of the fade, and
// no frame of the script. A person who asks for less motion, and a browser that cannot make a colour of a role move
// (`CSS.registerProperty`), get the new colours at once.

import { lessMotion, springTime } from "./transition";

/** The name of the spring of effects that the colours move on, in the style sheet (`--sp-slow-effects-t`). */
const SPRING = "slow-effects";

/** The colours of the roles that were made colours that the browser knows, so that they move. */
const known = new Set<string>();

/** The names of the properties of the colours of the roles that the style sheets of the page set, in the order that they set them in; none that the page cannot read. */
export function rolesOf(doc: Pick<Document, "styleSheets">): string[] {
  const found = new Set<string>();
  const read = (rules: CSSRuleList | undefined): void => {
    for (const rule of Array.from(rules ?? [])) {
      const style = (rule as CSSStyleRule).style;
      if (style) {
        for (let i = 0; i < style.length; i++) {
          if (style[i].startsWith("--m3-")) found.add(style[i]);
        }
      }
      // The rules of a media query and of a layer hold rules.
      read((rule as CSSGroupingRule).cssRules);
    }
  };
  for (const sheet of Array.from(doc.styleSheets)) {
    try {
      read(sheet.cssRules);
    } catch {
      /* a sheet of another origin, which the page cannot read */
    }
  }
  return [...found];
}

/**
 * Makes the colours of the roles that are colours colours that move, once, and says which are. Every value is read before the first
 * colour is made known: making one known makes the style of the whole page stale, and a value that is read after it is worked out
 * for every element again, once for each role (the 48 roles of the page cost 270 ms of the first click when each was read and then
 * made known, and under 10 ms when all are read and then all made known).
 *
 * A colour that the browser knows is given back by it as `rgb(136, 82, 28)`, and no longer as the `#88521c` that the style sheet
 * writes (and for good: a registered property cannot be taken back): what reads the roles afterwards, the pictures and the parts that
 * draw on a canvas (`readPalette` of color.ts), has to read that notation too, or it reads black. `parseColor` does.
 */
function movable(names: string[]): string[] {
  const computed = globalThis.getComputedStyle?.(document.documentElement);
  const colours = names.filter((name) => {
    if (known.has(name)) return true;
    // A role that is not a colour stays what it is: the browser would read it as nothing.
    const value = computed?.getPropertyValue(name).trim() ?? "";
    return value !== "" && !!globalThis.CSS?.supports?.("color", value);
  });
  return colours.filter((name) => {
    if (known.has(name)) return true;
    try {
      CSS.registerProperty({ name, syntax: "<color>", inherits: true, initialValue: "transparent" });
    } catch {
      // One that was registered already, by the style sheet or by another script, is left as it is.
      return false;
    }
    known.add(name);
    return true;
  });
}

/** The fade that is under way: what ends it, so that a change in the middle of one takes it over and does not cut it short. */
let ending: ReturnType<typeof setTimeout> | undefined;
let before = "";

/**
 * Has the colours of the page fade to those that `change` gives it: it sets the transition of the colours of the roles on the root,
 * calls `change`, which sets the theme, and takes the transition away once it has run, and calls `settled`, for what draws on a
 * canvas and reads the colours of the page: those read the colour that the fade is at, and want the colours it ends at. It does
 * what `change` does, and no fade, where nothing can move or the person asks for less motion.
 */
export function fadeColours(change: () => void, settled: () => void = () => {}): void {
  const time = springTime(SPRING);
  const names = !time || lessMotion() || typeof globalThis.CSS?.registerProperty !== "function" ? [] : movable(rolesOf(document));
  if (names.length === 0) {
    change();
    return;
  }
  const root = document.documentElement;
  if (ending === undefined) before = root.style.transition;
  else clearTimeout(ending);
  root.style.transition = names.map((name) => `${name} ${time}ms var(--sp-${SPRING})`).join(",");
  change();
  ending = setTimeout(() => {
    ending = undefined;
    root.style.transition = before;
    settled();
  }, time + 50);
}
