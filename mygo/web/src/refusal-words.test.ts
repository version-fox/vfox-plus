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
import { describe, expect, it } from "vitest";
import { en } from "./i18n-en";
import { zh } from "./i18n-zh";

// The web interface says every refusal of the computer in the words of the desktop and the phone (docs/en/dev/remote-protocol.md,
// "Errors"; docs/en/dev/ui-spec.md), which are the messages refusal… of shared/i18n. The page reads no catalogue of the desktop, so its
// table has them again, and a word that one changes and the other does not is a refusal that two programs say in two ways to one person.
// The messages are compared as they are written: a placeholder is {name} in both, and none of these counts, which is checked, as a message
// that did would have to be read as notices-words.test.ts reads the plurals before it could be compared.

type Catalog = Record<string, string>;
const arb = (file: string) => JSON.parse(readFileSync(new URL("../../../shared/i18n/" + file, import.meta.url), "utf8")) as Catalog;
const catalogs: [string, Catalog, Catalog][] = [
  ["English", en as Catalog, arb("app_en.arb")],
  ["Chinese", zh as Catalog, arb("app_zh.arb")],
];

// The messages of a refusal, by their keys. The keys of the catalogue that start with @ describe its messages, and are none.
const refusals = (catalog: Catalog) => Object.keys(catalog).filter((key) => key.startsWith("refusal"));

/** The messages that the page says in other words than the application, on purpose, each with why. There is none. */
const differs: Record<string, string> = {};

/** The messages of the page that the application has under another name, with the same words, by the name that the application gives. */
const named: Record<string, string> = {
  refusalNotExport: "backupNotExport",
  refusalInvalidPort: "webPortInvalid",
  refusalPortUnavailable: "webPortRefused",
  // The desktop takes an import back in its own process and says undoChangedSince where the settings changed since; the route that a device
  // takes it back by (POST /api/backup/undo, 409 nothingToUndo) answers the same situation, so it says the same words.
  refusalNothingToUndo: "undoChangedSince",
};

/** The refusals that only the page says, each with why. There is none. */
const pageOnly: Record<string, string> = {};

/** The refusals that only the application says, each with why. There is none: a refusal that the page lacks is said in English. */
const applicationOnly: Record<string, string> = {};

describe.each(catalogs)("the refusals in %s", (_language, page, shared) => {
  it("say what the application says, word for word, wherever the page has the message of the same name", () => {
    const apart = refusals(page)
      .filter((key) => key in shared && !(key in differs) && page[key] !== shared[key])
      .map((key) => `${key}: the page says ${JSON.stringify(page[key])}, and the application ${JSON.stringify(shared[key])}`);
    expect(apart).toEqual([]);
  });

  it("say what the application says under another name, for the messages that the page names otherwise", () => {
    for (const [key, message] of Object.entries(named)) {
      expect(shared[message], `${message} is a message of shared/i18n`).toBeDefined();
      expect(page[key], key).toBe(shared[message]);
    }
  });

  it("differ from the application only where the list of the differences says why, and that list holds none that is the same", () => {
    for (const key of Object.keys(differs)) {
      expect(key in page && key in shared && page[key] !== shared[key], `${key} is on the list of the differences, and says what the application says`).toBe(true);
    }
  });

  it("lack none that the application says, unless the list of those that only it says gives a reason", () => {
    expect(
      refusals(shared).filter((key) => !(key in page) && !(key in applicationOnly)),
      "the refusals of shared/i18n that the page does not have",
    ).toEqual([]);
    for (const key of Object.keys(applicationOnly)) expect(key in shared && !(key in page), `${key} is on the list of those that the page lacks`).toBe(true);
  });

  it("have none that only the page says, unless the lists of those that it names otherwise or says alone give a reason", () => {
    expect(
      refusals(page).filter((key) => !(key in shared) && !(key in named) && !(key in pageOnly)),
      "the refusals of the page that shared/i18n does not have",
    ).toEqual([]);
    for (const key of Object.keys(named)) expect(key in page, `${key} is on the list of those that are named otherwise`).toBe(true);
    for (const key of Object.keys(pageOnly)) expect(key in page && !(key in shared), `${key} is on the list of those that only the page says`).toBe(true);
  });

  it("are none that counts, which the comparison of the words as they are written could not tell", () => {
    const counting = refusals(shared).filter((key) => /\{\w+\s*,\s*(plural|select|selectordinal)\b/.test(shared[key]) || shared[key].includes("#"));
    expect(counting).toEqual([]);
  });
});
