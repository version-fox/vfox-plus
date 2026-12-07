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

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { setLang, t } from "./i18n";
import { chosenLanguage, languageCookie } from "./page-language";
import { setPageLang } from "./settings";
import { state } from "./state";

vi.mock("./data", () => ({ loadInventory: vi.fn(), refreshAll: vi.fn() }));

// The cookies of the page, as a browser keeps them: a line that is written sets one, or takes it away with Max-Age=0; what
// is read is every name and value.
let jar: Map<string, string>;
let written: string[];
let stored: Map<string, string>;

beforeEach(() => {
  jar = new Map();
  written = [];
  stored = new Map();
  vi.stubGlobal("document", {
    get cookie() {
      return [...jar].map(([name, value]) => name + "=" + value).join("; ");
    },
    set cookie(line: string) {
      written.push(line);
      const [pair, ...attributes] = line.split(";").map((part) => part.trim());
      const [name, ...value] = pair.split("=");
      if (attributes.some((attribute) => attribute.toLowerCase() === "max-age=0")) jar.delete(name);
      else jar.set(name, value.join("="));
    },
  });
  vi.stubGlobal("location", { protocol: "https:" });
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => void stored.set(key, value),
    removeItem: (key: string) => void stored.delete(key),
  });
  vi.stubGlobal("navigator", { language: "en-US" });
});

afterEach(() => {
  vi.unstubAllGlobals();
  setLang("en");
  state.langMode = "system";
});

// The pages of the gateway and this interface are in the language that the person chose on either of them: the gateway keeps
// the choice in its cookie, which the interface reads as it starts and writes when the person chooses here. The interface
// kept its own in the storage of the browser, which the gateway cannot read, and read nothing of the gateway's: a person who
// chose Chinese on the pages of the gateway got the interface in English, and the other way round.
describe("the language of the pages", () => {
  it("is the one that the person chose on a page of the gateway", () => {
    jar.set(languageCookie, "zh");
    expect(chosenLanguage()).toBe("zh");
  });

  it("is kept where the gateway reads it when the person chooses it here, and forgotten for the browser's", () => {
    setPageLang("zh");
    expect(t("pageLang")).toBe("页面语言");
    expect(jar.get(languageCookie)).toBe("zh");
    expect(written[written.length - 1]).toBe(languageCookie + "=zh; Max-Age=31536000; Path=/; SameSite=Lax; Secure");
    expect(stored.size).toBe(0);
    // The next page that starts, of the interface or of the gateway, is in Chinese.
    expect(chosenLanguage()).toBe("zh");
    setPageLang("system");
    expect(jar.has(languageCookie)).toBe(false);
    expect(chosenLanguage()).toBe("system");
  });

  it("moves a choice that the interface kept in the storage of the browser to the cookie, once", () => {
    stored.set("vfox-plus-lang", "zh");
    expect(chosenLanguage()).toBe("zh");
    expect(jar.get(languageCookie)).toBe("zh");
    expect(stored.has("vfox-plus-lang")).toBe(false);
    // A choice made since, on a page of the gateway, wins over what the storage still held.
    stored.set("vfox-plus-lang", "zh");
    jar.set(languageCookie, "en");
    expect(chosenLanguage()).toBe("en");
    expect(stored.has("vfox-plus-lang")).toBe(false);
  });

  it("follows the browser where nobody chose one", () => {
    stored.set("vfox-plus-lang", "system");
    expect(chosenLanguage()).toBe("system");
    expect(jar.size).toBe(0);
    jar.set(languageCookie, "fr");
    expect(chosenLanguage()).toBe("system");
  });
});
