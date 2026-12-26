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

import { describe, expect, it } from "vitest";
import { cssRules } from "./style-sheet";

// What the style sheet does for a person who asks for less motion, read as text (there is no browser here): everything that moves by a
// transition or an animation does it in a duration that is none, and nothing waits to begin. The two ways to ask are the system's
// (a media query, unless the person chose the full motion in this browser) and this browser's own choice.

const rules = cssRules();
const ROOTS = [
  { how: "the system asks", root: ":root:not([data-motion-pref=full])", media: "@media (prefers-reduced-motion:reduce)" },
  { how: "this browser is asked", root: ":root[data-motion-pref=reduced]", media: "" },
];

/** The rule of the style sheet that has the selector among its own, in the block of the conditions. */
const ruleOf = (selector: string, media: string) => rules.find((rule) => rule.media === media && rule.selectors.includes(selector));

describe("the style sheet for a person who asks for less motion", () => {
  it.each(ROOTS)("has everything, and what the placeholder of a field is neither before nor after of, move in no time when $how", ({ root, media }) => {
    for (const selector of [`${root} *`, `${root} *::before`, `${root} *::after`, `${root} *::placeholder`]) {
      const rule = ruleOf(selector, media);
      expect(rule, selector).toBeDefined();
      expect(Object.fromEntries(rule!.declarations), selector).toMatchObject({
        "animation-duration": ".01ms!important",
        "transition-duration": ".01ms!important",
      });
    }
  });

  it.each(ROOTS)("has nothing wait to begin to move, where a field has a placeholder that does, when $how", ({ root, media }) => {
    // The placeholder of a field fades after a third of the fast spring (the delay that the rule of the field gives it), and a duration that is
    // none does not take that away: the change would come only after it.
    const field = rules.find((rule) => rule.media === "" && rule.selectors.includes(".field>input::placeholder"));
    expect(field, "the placeholder of a field").toBeDefined();
    expect(Object.fromEntries(field!.declarations)["transition-delay"]).toMatch(/\S/);
    for (const selector of [`${root} *`, `${root} *::before`, `${root} *::after`, `${root} *::placeholder`]) {
      const rule = ruleOf(selector, media);
      expect(Object.fromEntries(rule!.declarations)["transition-delay"], selector).toBe("0s!important");
    }
  });

  it("has them in one rule per way of asking, which every selector of them belongs to", () => {
    for (const { root, media } of ROOTS) {
      const all = rules.filter((rule) => rule.media === media && rule.selectors.includes(`${root} *::placeholder`));
      expect(all, root).toHaveLength(1);
      expect(all[0].selectors, root).toEqual([`${root} *`, `${root} *::before`, `${root} *::after`, `${root} *::placeholder`]);
    }
  });
});
