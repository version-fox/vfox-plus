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

import { readFileSync } from "node:fs";
import { afterEach, describe, expect, it } from "vitest";
import { COUNT_NAME, INT_PLACEHOLDERS, setLang, tf, type Key } from "./i18n";
import { en } from "./i18n-en";
import { zh } from "./i18n-zh";

// A count of a thousand and more is written with the separators of its groups of three digits on the desktop, the phone and this page
// (`1,234 versions`), and the formatter of the applications does that for the placeholders that shared/i18n/app_en.arb declares `int` and for
// no other: not for a port (`8443`), which it declares `String`. The page has its own table of those names (i18n.ts, INT_PLACEHOLDERS), as it
// has its own table of the words, and this holds it to the catalogue of the applications, so that a count that the applications gain, or lose,
// is a count that the page writes the same way, and the page cannot group a name that the applications write as it is.

interface Declared {
  placeholders?: Record<string, { type?: string }>;
}

const arb = JSON.parse(readFileSync(new URL("../../../shared/i18n/app_en.arb", import.meta.url), "utf8")) as Record<string, unknown>;

/** The types that the catalogue of the applications gives each placeholder name: a name is `int` in some messages and `String` in others (a list of names where the others say how many). */
const typesOf = (): Map<string, Set<string>> => {
  const types = new Map<string, Set<string>>();
  for (const [key, value] of Object.entries(arb)) {
    if (!key.startsWith("@") || key.startsWith("@@")) continue;
    for (const [name, placeholder] of Object.entries((value as Declared).placeholders ?? {})) {
      // The type is always written in that catalogue (a count is `int`, any other value `String`): none that is not is a count.
      types.set(name, (types.get(name) ?? new Set<string>()).add(placeholder.type ?? "String"));
    }
  }
  return types;
};
const types = typesOf();

/** The names that the catalogue of the applications declares `int` in at least one message. */
const declaredInt = (): string[] => [...types].filter(([, kinds]) => kinds.has("int")).map(([name]) => name).sort();

/** The names that the messages of the page fill in, with the messages that have them. */
function namesIn(catalog: Record<string, string>): Map<string, string[]> {
  const found = new Map<string, string[]>();
  for (const [key, text] of Object.entries(catalog)) {
    for (const name of new Set([...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]))) found.set(name, [...(found.get(name) ?? []), key]);
  }
  return found;
}

/**
 * What the page fills into its messages that the catalogue of the applications has no name for, and what each is: the count of `tn`, which the
 * catalogue of the applications says as `{count}`, and the words of a state and of an action, which are text. A name that is not here and not in the
 * catalogue of the applications is a decision that this test asks for: is it a count that is written with groups?
 */
const OWN: Record<string, "int" | "String"> = { n: "int", status: "String", action: "String" };

/** The messages of each language of the page. */
const catalogs = [
  ["en", "English", en as Record<string, string>],
  ["zh", "Chinese", zh as Record<string, string>],
] as const;

afterEach(() => setLang("en"));

describe("the counts that the page writes with the separators of their groups of digits", () => {
  it("are the placeholders that the catalogue of the applications declares int, and no others", () => {
    expect([...INT_PLACEHOLDERS].sort()).toEqual(declaredInt());
    expect(new Set(INT_PLACEHOLDERS).size, "a name that is listed twice").toBe(INT_PLACEHOLDERS.length);
  });

  it("have a name of their own for the count that the page counts with, which is none that the catalogue of the applications has", () => {
    expect(COUNT_NAME).toBe("n");
    expect(types.has(COUNT_NAME)).toBe(false);
    expect(INT_PLACEHOLDERS).not.toContain(COUNT_NAME);
    expect(Object.entries(OWN).filter(([, kind]) => kind === "int").map(([name]) => name)).toEqual([COUNT_NAME]);
  });

  it("leave a port, which the catalogue declares String, as it is, and every other name that it declares String and no int", () => {
    expect(types.get("port")).toEqual(new Set(["String"]));
    for (const [name, kinds] of types) if (!kinds.has("int")) expect(INT_PLACEHOLDERS, name).not.toContain(name);
  });

  it("are the names that the messages of the page fill in, in both of its languages, which are all of the catalogue of the applications or named here", () => {
    for (const [, language, catalog] of catalogs) {
      for (const [name, keys] of namesIn(catalog)) {
        expect(types.has(name) || name in OWN, `{${name}} of ${keys.slice(0, 3).join(", ")} in ${language} is no placeholder of the catalogue of the applications, and none of the page's own`).toBe(true);
      }
    }
  });

  // What the page does with each name that its messages fill in, whichever the language: a number under a name that the catalogue declares int
  // is written with its groups, and a number under any other name as it is.
  for (const [lang, language, catalog] of catalogs) {
    it(`are written with their groups by the page's messages, and the other numbers are not, for each name of its messages, in ${language}`, () => {
      setLang(lang);
      const grouped = (name: string): boolean => (types.has(name) ? types.get(name)!.has("int") : OWN[name] === "int");
      const names = namesIn(catalog);
      expect(names.size, "names that the messages fill in").toBeGreaterThan(20);
      for (const [name, keys] of names) {
        const key = keys[0] as Key;
        const values: Record<string, string | number> = {};
        for (const other of names.keys()) if (catalog[key].includes(`{${other}}`)) values[other] = "x";
        values[name] = 12345;
        const said = tf(key, values);
        expect(said, `${key}: {${name}} is ${grouped(name) ? "a count" : "no count"}`).toContain(grouped(name) ? "12,345" : "12345");
        expect(said, `${key}: {${name}} is ${grouped(name) ? "a count" : "no count"}`).not.toContain(grouped(name) ? "12345" : "12,345");
      }
    });
  }

  it("are the ones that the catalogue of the applications declares int somewhere, and are written as they are where a message gives a name", () => {
    // `projects` and `versions` are `int` in the messages that say how many and `String` in those that list names: the list is no count.
    for (const name of ["projects", "versions"]) expect(types.get(name), name).toEqual(new Set(["String", "int"]));
    expect(tf("planUsedBy", { projects: "12345, 23456" })).toBe("(asked for by 12345, 23456)");
    expect(tf("toolCandidates", { versions: "12345" })).toBe("Installed: 12345");
    expect(tf("mapDescription", { projects: 12345, versions: 1234, plugins: 999 })).toContain("Projects: 12,345, versions: 1,234, plugins: 999.");
  });
});
