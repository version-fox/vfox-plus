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

// The web interface has its words of its own, as the page reads no catalogue of the desktop, and says the notices in the same ones:
// those of the messages notices… of shared/i18n, which the desktop and the phone say them by. The plurals of those messages are the
// pairs of messages that the page counts with (tn): the one for one, and the one for any other number, which has it as {n}.

type Catalog = Record<string, string>;
const arb = (file: string) => JSON.parse(readFileSync(new URL("../../../shared/i18n/" + file, import.meta.url), "utf8")) as Catalog;
const catalogs: [string, Catalog, Catalog][] = [
  ["English", en as Catalog, arb("app_en.arb")],
  ["Chinese", zh as Catalog, arb("app_zh.arb")],
];

// A message of the catalogue as the page has it: in the one case and in the other, with the count as {n}.
function words(message: string): { one: string; many: string } {
  const plural = /^\{count, plural, =1\{([^{}]*)\} other\{([^{}]*)\}\}$/.exec(message);
  if (plural) return { one: plural[1].replace(/#/g, "1"), many: plural[2].replace(/#/g, "{n}") };
  return { one: message.replace(/\{count\}/g, "1"), many: message.replace(/\{count\}/g, "{n}") };
}

// The messages that the page says as the application does, by the key of the page and the key of the catalogue; the same where one is given.
const plain: [string, string?][] = [
  ["noticesTitle"],
  ["noticesAll"],
  ["noticesSubtitle"],
  ["noticesMarkRead"],
  ["noticesMarkReadNamed"],
  ["noticesMarkUnread"],
  ["noticesMarkUnreadNamed"],
  ["noticesMarkAllRead"],
  ["noticesGroupNew"],
  ["noticesGroupRead"],
  ["noticesGroupResolved"],
  ["noticesNoteRead"],
  ["noticesNoteResolved"],
  ["noticesSeen"],
  ["noticesReadAt"],
  ["noticesResolvedAt"],
  ["noticesAgoNow"],
  ["noticesShowAll"],
  ["noticesNothing"],
  ["noticesEmptyTitle"],
  ["noticesEmptyBody"],
  ["noticesLoadError"],
  ["noticesOld", "phoneNoticesOld"],
  ["actionUndo"],
];
// The messages that count: the page has one for one, and one for the others.
const counted: [one: string, many: string, message: string][] = [
  ["noticesMarkedReadOne", "noticesMarkedRead", "noticesMarkedRead"],
  ["noticesMarkedUnreadOne", "noticesMarkedUnread", "noticesMarkedUnread"],
  ["noticesAgoMinuteOne", "noticesAgoMinutes", "noticesAgoMinutes"],
  ["noticesAgoHourOne", "noticesAgoHours", "noticesAgoHours"],
  ["noticesAgoDayOne", "noticesAgoDays", "noticesAgoDays"],
  ["noticesNothingNewOne", "noticesNothingNew", "noticesNothingNew"],
  ["noticesBadgeNameOne", "noticesBadgeName", "noticesBadgeName"],
];

describe.each(catalogs)("the notices in %s", (_language, page, shared) => {
  it.each(plain)("say %s as the application does", (key, message = key) => {
    expect(shared[message], `${message} is in the messages of shared/i18n`).toBeDefined();
    expect(page[key]).toBe(words(shared[message]).many);
  });

  it.each(counted)("say %s and %s as the application does, for one and for the others", (one, many, message) => {
    expect(shared[message], `${message} is in the messages of shared/i18n`).toBeDefined();
    expect([page[one], page[many]]).toEqual([words(shared[message]).one, words(shared[message]).many]);
  });

  it("say the same of the health that the findings and the notices of the page said before", () => {
    // The message that the doctor row and the toggle of the findings were: not a notice, which the page no longer has.
    expect(page.doctorNoProblems).toBeUndefined();
    expect(page.findingsShowAll).toBeUndefined();
  });
});
