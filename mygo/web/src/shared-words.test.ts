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

// The preview of an import, the messages of an Undo, what the preview of a plan puts in effect and the count of the versions to download say
// the same words on the web interface as on the desktop and the phone: those of shared/i18n, which the page has again in its own table (it reads no catalogue of the desktop). Each message
// is held to the one of the application, by the key of the page and the key of the catalogue, which is the same where one is given. A message
// that the page names otherwise has its reason. The refusals are held to it by refusal-words.test.ts, and the notices by notices-words.test.ts.

type Catalog = Record<string, string>;
const arb = (file: string) => JSON.parse(readFileSync(new URL("../../../shared/i18n/" + file, import.meta.url), "utf8")) as Catalog;
const catalogs: [string, Catalog, Catalog][] = [
  ["English", en as Catalog, arb("app_en.arb")],
  ["Chinese", zh as Catalog, arb("app_zh.arb")],
];

// The titles of what an import changes, and the values that it sets: as the settings page names them.
const preview: [string, string?][] = [
  ["settingsTheme"],
  ["settingsSystemColor"],
  ["settingsColor"],
  ["settingsMotion"],
  // The remote pages (this one and the phone) title the language of the computer's application by the application, as they have the
  // language of their own page beside it; the desktop has no other and says "Language".
  ["applicationLanguage", "phoneApplicationLanguage"],
  ["navExpand"],
  ["overview", "navOverview"],
  ["webLight", "settingsLightweight"],
  ["settingsEditor"],
  ["updateMirror"],
  ["backupSearches"],
  ["extraEnv", "settingsEnvironment"],
  ["projects", "navProjects"],
  ["backupIgnored"],
  ["projectGroups"],
  ["themeSystem"],
  ["themeLight"],
  ["themeDark"],
  ["motionSystem"],
  ["motionFull"],
  ["motionReduced"],
  ["langSystem", "languageSystem"],
  ["viewList"],
  ["viewMap"],
  ["backupOn"],
  ["backupOff"],
  ["backupSet"],
  ["backupAdded"],
  // What the page says of an import that was applied, and of one that changed nothing: the settings were as the file has them already.
  ["backupApplied"],
  ["backupNothing"],
];

// What an Undo says where it leaves something as it is, and why, while it is going on and where there was nothing to take back.
const undo: [string, string?][] = [
  ["listSeparator"],
  ["undoChangedSince"],
  ["undoUnknown"],
  ["undoUnwritable"],
  ["undoChangedProjects"],
  ["groupUndoMore"],
  ["undoRunning"],
  ["undoAbout"],
  ["undoItemGlobal"],
  ["undoItemProject"],
  ["undoItemAlias"],
  ["planUndoneNothing"],
  ["planUndoSkipped"],
  ["planUndoSkip"],
  ["planUndoSkipUnknown"],
  ["planUndoSkipUnwritable"],
  ["planUndoSkipAmbiguous"],
  ["planUndoSkipChanged"],
  ["planUndoSkipUnread"],
  ["planUndoSkipInUse"],
  ["planUndoSkipMore"],
];

// What the preview of a plan says of a version that it puts in effect.
const planned: [string, string?][] = [["planUseSame"], ["planUseChange"], ["planUseWrite"]];

// The messages that count, which the page says by a pair (tn): the one for one, and the one for any other number, which has the count as {n}.
// The message of the catalogue is a plural of ICU, or one plain message that holds the count, which says it the same way for both.
const counted: [one: string, many: string, message: string][] = [["oneVersion", "nVersions", "availableCount"]];

function words(message: string): { one: string; many: string } {
  const plural = /^\{count, plural, =1\{([^{}]*)\} other\{(.*)\}\}$/.exec(message);
  if (plural) return { one: plural[1], many: plural[2].replace(/\{count\}/g, "{n}") };
  return { one: message.replace(/\{count\}/g, "1"), many: message.replace(/\{count\}/g, "{n}") };
}

describe.each(catalogs)("the words of an import, of a plan and of an Undo in %s", (_language, page, shared) => {
  it.each(preview)("say %s as the application does", (key, message = key) => {
    expect(shared[message], `${message} is in the messages of shared/i18n`).toBeDefined();
    expect(page[key], key).toBe(shared[message]);
  });

  it.each(undo)("say %s as the application does", (key, message = key) => {
    expect(shared[message], `${message} is in the messages of shared/i18n`).toBeDefined();
    expect(page[key], key).toBe(shared[message]);
  });

  it.each(planned)("say %s as the application does", (key, message = key) => {
    expect(shared[message], `${message} is in the messages of shared/i18n`).toBeDefined();
    expect(page[key], key).toBe(shared[message]);
  });

  it.each(counted)("say %s and %s as the application does, for one and for the others", (one, many, message) => {
    expect(shared[message], `${message} is in the messages of shared/i18n`).toBeDefined();
    expect([page[one], page[many]]).toEqual([words(shared[message]).one, words(shared[message]).many]);
  });
});
