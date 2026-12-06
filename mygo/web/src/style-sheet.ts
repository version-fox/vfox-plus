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

// The rules of the style sheet of the page, for the tests of its layout, which have no browser to draw it. Only tests
// import it.

import { readFileSync } from "node:fs";

export interface Rule {
  /** The conditions of the @media and @supports blocks around the rule, empty at the top. */
  media: string;
  selectors: string[];
  declarations: [property: string, value: string][];
}

// Splits at a separator that is not inside parentheses, brackets or quotes.
function split(text: string, separator: string): string[] {
  const parts: string[] = [];
  let depth = 0;
  let quote = "";
  let from = 0;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quote) {
      if (c === quote) quote = "";
    } else if (c === '"' || c === "'") quote = c;
    else if (c === "(" || c === "[") depth++;
    else if (c === ")" || c === "]") depth--;
    else if (c === separator && depth === 0) {
      parts.push(text.slice(from, i));
      from = i + 1;
    }
  }
  parts.push(text.slice(from));
  return parts.map((part) => part.trim()).filter(Boolean);
}

/** The rules of theme.css, in their order; those of @keyframes are left out. */
export function cssRules(source = readFileSync(new URL("./theme.css", import.meta.url), "utf8")): Rule[] {
  const css = source.replace(/\/\*[\s\S]*?\*\//g, "");
  const rules: Rule[] = [];
  // What a block belongs to: the conditions around it, and whether it is one of keyframes.
  const around: { media: string; frames: boolean }[] = [{ media: "", frames: false }];
  let from = 0;
  let quote = "";
  for (let i = 0; i < css.length; i++) {
    const c = css[i];
    if (quote) {
      if (c === quote) quote = "";
      continue;
    }
    if (c === '"' || c === "'") {
      quote = c;
    } else if (c === "{") {
      const head = css.slice(from, i).trim();
      const outer = around[around.length - 1];
      if (head.startsWith("@")) {
        const frames = head.startsWith("@keyframes");
        around.push({ media: [outer.media, head].filter(Boolean).join(" "), frames: outer.frames || frames });
      } else {
        const end = css.indexOf("}", i);
        if (!outer.frames) {
          rules.push({
            media: outer.media,
            selectors: split(head, ","),
            declarations: split(css.slice(i + 1, end), ";").map((one) => {
              const colon = one.indexOf(":");
              return [one.slice(0, colon).trim(), one.slice(colon + 1).trim()];
            }),
          });
        }
        i = end;
      }
      from = i + 1;
    } else if (c === "}") {
      around.pop();
      from = i + 1;
    }
  }
  return rules;
}

/** What the rules of a selector declare, at the top or in a block of the conditions given, the last of each property. */
export function declarations(rules: Rule[], selector: string, media = ""): Record<string, string> {
  return Object.fromEntries(rules.filter((rule) => rule.media === media && rule.selectors.includes(selector)).flatMap((rule) => rule.declarations));
}
