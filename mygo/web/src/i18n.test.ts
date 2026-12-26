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

import { afterEach, describe, expect, it } from "vitest";
import { formatCount, setLang, t, tf, tn, type Key } from "./i18n";
import { en } from "./i18n-en";
import { zh } from "./i18n-zh";

const names = (text: string) => [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();

afterEach(() => setLang("en"));

describe("the catalogs", () => {
  it("fill the same values into the same message", () => {
    for (const key of Object.keys(en) as Key[]) {
      expect(names(zh[key]), key).toEqual(names(en[key]));
    }
  });
});

describe("tf", () => {
  it("puts the values in, and a value that looks like a pattern as it is", () => {
    expect(tf("inProject", { project: "$& and $1" })).toBe("In $& and $1");
    setLang("zh");
    expect(tf("inProject", { project: "shop" })).toBe("项目：shop");
  });
  it("keeps a name that is not given", () => {
    expect(tf("inProject", {})).toBe(t("inProject"));
  });
});

describe("tn", () => {
  it("takes the message for one, or for another number", () => {
    expect(tn("oneTool", "nTools", 1)).toBe("1 tool");
    expect(tn("oneTool", "nTools", 0)).toBe("0 tools");
    expect(tn("missingOne", "missingMany", 2, { name: "shop" })).toBe("shop: 2 versions are missing");
  });
});

// A count of a thousand and more is written as the desktop and the phone write it: with a comma between the groups of three digits, in English
// and in Chinese alike (mygo/core/i18n/i18n_test.go says `1,234 versions`). Which placeholders are counts is i18n-numbers.test.ts's to hold.
describe("the count that a message says", () => {
  it("is written with its digits in groups of three, a comma between them, and none for a number below a thousand", () => {
    const written: [number, string][] = [[0, "0"], [7, "7"], [999, "999"], [1000, "1,000"], [1234, "1,234"], [12345, "12,345"], [123456, "123,456"], [1234567, "1,234,567"], [-1234, "-1,234"]];
    for (const [n, said] of written) expect(formatCount(n), String(n)).toBe(said);
    // A number that is no whole one is written as it is.
    for (const n of [2.5, NaN, Infinity, 2 ** 60]) expect(formatCount(n), String(n)).toBe(String(n));
  });

  it("is written so in the message that says it, in English and in Chinese, whether it is filled in by tf or chosen by tn, and in the same way of every language", () => {
    expect(tf("nVersions", { n: 1234 })).toBe("1,234 versions");
    expect(tn("oneVersion", "nVersions", 1234)).toBe("1,234 versions");
    expect(tn("oneVersion", "nVersions", 1)).toBe("1 version");
    expect(tn("oneVersion", "nVersions", 999)).toBe("999 versions");
    expect(tn("oneVersion", "nVersions", 1000)).toBe("1,000 versions");
    setLang("zh");
    expect(tf("nVersions", { n: 1234 })).toBe("1,234 个版本");
    expect(tn("oneVersion", "nVersions", 1234567)).toBe("1,234,567 个版本");
    expect(tn("oneVersion", "nVersions", 999)).toBe("999 个版本");
  });

  it("is written so under each name that the applications declare a count, and the count that a message of the page names n", () => {
    expect(tf("planOpenPicked", { count: 1234 })).toBe("Plan (1,234)");
    expect(tf("noticesNoteResolved", { days: 1000 })).toBe("These no longer need attention. They are kept for 1,000 days.");
    expect(tf("mapDescription", { projects: 12345, versions: 1234, plugins: 999 })).toContain("Projects: 12,345, versions: 1,234, plugins: 999.");
  });

  it("is not written so where the value is no count: a port, which a person types, or a list of names, which is a string", () => {
    expect(tf("webPortTitle", { port: 8443 })).toBe("Use port 8443?");
    expect(tf("webPortTitle", { port: 10000 })).toBe("Use port 10000?");
    expect(tf("planUsedBy", { projects: "shop, 1234" })).toBe("(asked for by shop, 1234)");
    // A string is written as it is, whatever it says and whatever its name is, as the applications write one.
    expect(tf("nVersions", { n: "1234" })).toBe("1234 versions");
    expect(tf("inProject", { project: 12345 })).toBe("In 12345");
  });
});
