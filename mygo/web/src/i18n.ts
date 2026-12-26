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

// The message catalogs, one per language, with the key type shared: a
// missing key in either language is a compile error, not a blank label.
import { en } from "./i18n-en";
import { zh } from "./i18n-zh";

export type Key = keyof typeof en;

// The Chinese catalog must carry exactly the keys of the English one.
const _zhComplete: Record<Key, string> = zh;

export type Lang = "en" | "zh";

const catalogs: Record<Lang, Record<Key, string>> = { en, zh: _zhComplete };

let lang: Lang = "en";

export function setLang(l: Lang): void {
  lang = l;
}

export function getLang(): Lang {
  return lang;
}

export function systemLang(): Lang {
  try {
    return (navigator.language || "en").toLowerCase().startsWith("zh") ? "zh" : "en";
  } catch {
    return "en";
  }
}

/**
 * What each language of the application is called, in itself and so the same in every language of the page: a person who cannot read
 * the page finds their own by it. The settings page offers them by these names, and the preview of an import says them as it does.
 */
export const LANGUAGE_NAMES = { english: "English", simplifiedChinese: "简体中文" } as const;

/** The message for the key in the current language, English to fall back on. */
export function t(k: Key): string {
  return catalogs[lang][k] ?? en[k] ?? k;
}

/**
 * The placeholders that the catalogues of the applications declare as `int` (shared/i18n/app_en.arb, `"type": "int"`): the counts that a
 * message says. A count of a thousand and more is written with the separators of its groups of three digits, as the desktop and the phone
 * write it (`1,234 versions`, `1,234 个版本`), and the page keeps this list the same as the catalogues' (i18n-numbers.test.ts reads them).
 * `projects` and `versions` are also declared `String` by a message or two, which say a list of names where the others say how many: a
 * value that is a string is written as it is, as the applications do, and only a number is a count.
 */
export const INT_PLACEHOLDERS: readonly string[] = ["count", "days", "percent", "plugins", "projects", "shown", "total", "versions"];

/** What this page calls the count that `tn` fills, which the catalogues of the applications say as {count}. It is no placeholder of theirs. */
export const COUNT_NAME = "n";

const COUNTS: ReadonlySet<string> = new Set([...INT_PLACEHOLDERS, COUNT_NAME]);

/**
 * A count as the applications write it: its digits in groups of three, with a comma between them, in every language of the page. The format
 * is fixed, and not the browser's: it reads the same on every machine, as the desktop's does, and a count that a label says is the count
 * that its counter rolls (count-text.ts). A number that is no integer is written as it is.
 */
export function formatCount(n: number): string {
  if (!Number.isSafeInteger(n)) return String(n);
  return (n < 0 ? "-" : "") + String(Math.abs(n)).replace(/\B(?=(\d{3})+$)/g, ",");
}

/**
 * The message with its {names} replaced by the values. A function replaces them,
 * so that no `$` of a value, such as a path, is read as a pattern, and a name that
 * is not given stays. A number that a count placeholder takes is written with the
 * separators of its groups (`formatCount`); that of a port, or a version, is not.
 */
export function tf(k: Key, values: Record<string, string | number>): string {
  return filled(t(k), values);
}

/** The English message for the key, with its {names} replaced: the words by which the palette finds a command in either language. */
export function english(k: Key, values: Record<string, string | number> = {}): string {
  return filled(en[k], values);
}

/** What a value is where its placeholder stands: a number that a count placeholder takes is a count, and any other value is written as it is. */
const written = (name: string, value: string | number): string => (typeof value === "number" && COUNTS.has(name) ? formatCount(value) : String(value));

const filled = (message: string, values: Record<string, string | number>) =>
  message.replace(/\{(\w+)\}/g, (all, name: string) => (Object.prototype.hasOwnProperty.call(values, name) ? written(name, values[name]) : all));

/** The message that counts: the one for one, or the one for any other number, which has it as {n}. */
export function tn(one: Key, many: Key, n: number, values: Record<string, string | number> = {}): string {
  return tf(n === 1 ? one : many, { ...values, [COUNT_NAME]: n });
}
