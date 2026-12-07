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

import { readdirSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

// The names of plugins, versions, paths and the messages of vfox come from the computer and from the internet. lit-html
// puts each into the page as text or as an attribute value, and nothing of the page may turn a string into markup, which
// would let one of them run as script.
describe("the views", () => {
  const sources = readdirSync(new URL(".", import.meta.url))
    .filter((name) => name.endsWith(".ts") && !name.endsWith(".test.ts"))
    .map((name) => [name, readFileSync(new URL(name, import.meta.url), "utf8")] as const);

  it("are read", () => {
    expect(sources.length).toBeGreaterThan(20);
  });

  it("turn no string into markup", () => {
    const markup = /\b(innerHTML|outerHTML|insertAdjacentHTML|createContextualFragment|setHTMLUnsafe|DOMParser|unsafeHTML|unsafeSVG|unsafeStatic)\b|document\.write/;
    expect(sources.filter(([, text]) => markup.test(text)).map(([name]) => name)).toEqual([]);
  });

  // docs/en/dev/design-system.md#typography: what a row says under its title is body medium (t-body), as on the desktop, and the
  // size of a label (t-label, 12) is for what is meant to be small.
  it("draw what a row says under its title in body medium", () => {
    const rows = sources.flatMap(([name, text]) => rowTexts(text).map((row) => [name, row] as const));
    expect(rows.length).toBeGreaterThan(40);
    const small = rows
      .filter(([, row]) => /\bt-label\b/.test(withoutWhatIsSmall(row)))
      .map(([name, row]) => name + ": " + row.replace(/\s+/g, " ").slice(0, 120));
    expect(small).toEqual([]);
  });
});

/**
 * A row without what stays small in it, as on the desktop: the path of a project in the list of the projects (body small there),
 * and the help or the error of a field of the row, which the field names (aria-describedby), as the supporting text of a field.
 */
function withoutWhatIsSmall(row: string): string {
  let rest = row.replace(/class="muted t-label pathline"/g, "");
  for (const [, id] of row.matchAll(/aria-describedby=[^>]*?"([\w-]+)"/g)) rest = rest.replace(new RegExp(`class="[^"]*" id="${id}"`, "g"), "");
  return rest;
}

/** The text of every row that a source draws: each `<span class="grow">` of its templates, to the end of that span. */
function rowTexts(source: string): string[] {
  const rows: string[] = [];
  for (const start of source.matchAll(/<span class="grow[ "]/g)) {
    const tags = /<span\b|<\/span>/g;
    tags.lastIndex = start.index;
    for (let depth = 0, tag = tags.exec(source); tag; tag = tags.exec(source)) {
      depth += tag[0] === "</span>" ? -1 : 1;
      if (depth === 0) {
        rows.push(source.slice(start.index, tags.lastIndex));
        break;
      }
    }
  }
  return rows;
}
