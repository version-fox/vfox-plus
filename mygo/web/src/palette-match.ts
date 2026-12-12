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

// What the command palette shows for what is typed: what words such as "use go", "install java 21" or "打开 api" ask for,
// which names and versions they name, and how well an entry answers them. They are the rules of the desktop (mygo/ui/palette),
// so that both find the same for the same words.

/** What the words of a query ask to do, none where they name no action. */
export type Verb = "use" | "install" | "open" | "add" | null;

/** An action, if a query names one, what it is about, and the version that it names. */
export interface Intent {
  verb: Verb;
  subject: string;
  version: string;
}

// The words that name an action, in English and in Chinese.
const VERBS: Record<string, Exclude<Verb, null>> = {
  use: "use", switch: "use", 使用: "use", 切换: "use", 用: "use",
  install: "install", get: "install", 安装: "install", 装: "install",
  open: "open", show: "open", go: "open", 打开: "open",
  add: "add", 添加: "add",
};

// Chinese writes a verb against the name that follows it: 安装node.
const CHINESE_PREFIXES = ["使用", "切换", "安装", "打开", "添加"];

const verbOf = (word: string): Verb => (Object.prototype.hasOwnProperty.call(VERBS, word) ? VERBS[word] : null);

// Whether a word starts as a version does, with a digit, or with v and a digit.
const startsVersion = (word: string) => /^v?\p{Nd}/iu.test(word);

/**
 * Reads a query as an intent: an optional verb, a name, and a version, which a number or an @ starts, such as
 * "install java 21", "node@24", "use go" or "安装 node 24". A name may have several words, as that of a project.
 */
export function parseIntent(query: string): Intent {
  let words = query.trim().split(/\s+/).filter(Boolean);
  const intent: Intent = { verb: null, subject: "", version: "" };
  if (!words.length) return intent;
  const first = words[0].toLowerCase();
  // "go" before a version is the short name of golang, not the verb that opens.
  if (verbOf(first) && words.length > 1 && !(first === "go" && startsVersion(words[1]))) {
    intent.verb = verbOf(first);
    words = words.slice(1);
  } else {
    const prefix = CHINESE_PREFIXES.find((verb) => words[0].startsWith(verb) && words[0].length > verb.length);
    if (prefix) {
      intent.verb = verbOf(prefix);
      words[0] = words[0].slice(prefix.length);
    }
  }
  // "add plugin zig" and "install plugin zig" name the plugin.
  if (words.length > 1 && (words[0].toLowerCase() === "plugin" || words[0] === "插件")) words = words.slice(1);
  const last = words.length - 1;
  const at = words[last].indexOf("@");
  if (at >= 0) {
    intent.version = words[last].slice(at + 1);
    words = at === 0 ? words.slice(0, last) : [...words.slice(0, last), words[last].slice(0, at)];
  } else if (last > 0 && startsVersion(words[last])) {
    intent.version = words[last];
    words = words.slice(0, last);
  }
  intent.subject = words.join(" ");
  return intent;
}

// The names that people give SDKs besides those of their plugins.
const SHORT_NAMES: Record<string, string[]> = {
  nodejs: ["node", "js"], golang: ["go"], python: ["py"], java: ["jdk"], dotnet: [".net"],
  flutter: ["flt"], kotlin: ["kt"], elixir: ["ex"], erlang: ["erl"], php: ["php"],
};

const shortNamesOf = (name: string): string[] => (Object.prototype.hasOwnProperty.call(SHORT_NAMES, name) ? SHORT_NAMES[name] : []);

/**
 * The names among `names` that `subject` names: one that is the name, or the short name of it, and else those that start
 * with it, the shortest first.
 */
export function matchNames(subject: string, names: string[]): string[] {
  const wanted = subject.trim().toLowerCase();
  if (!wanted) return [];
  const exact = names.filter((name) => name.toLowerCase() === wanted || shortNamesOf(name.toLowerCase()).includes(wanted));
  if (exact.length) return exact;
  return names.filter((name) => name.toLowerCase().startsWith(wanted)).sort((a, b) => a.length - b.length);
}

const unprefixed = (version: string) => version.trim().toLowerCase().replace(/^v/, "");

/** Whether the numbers of a version start with those of `part`, as those of 21.0.8 do with 21 and those of 2.10 do not with 2.1. */
export function startsWithNumbers(version: string, part: string): boolean {
  const [lower, wanted] = [unprefixed(version), unprefixed(part)];
  const rest = lower.slice(wanted.length);
  return lower.startsWith(wanted) && (!rest || ".-+_".includes(rest[0]));
}

/**
 * The versions that `part` names, in their order: those whose numbers start with its numbers, or else those that hold it.
 * An empty part names all.
 */
export function matchVersions(part: string, versions: string[]): string[] {
  const wanted = unprefixed(part);
  if (!wanted) return [...versions];
  const numbered = versions.filter((version) => startsWithNumbers(version, wanted));
  return numbered.length ? numbered : versions.filter((version) => unprefixed(version).includes(wanted));
}

/** The names that find the entries of a plugin: its name, and the names that people give it besides. */
export function sdkWords(name: string): string[] {
  return [name, ...["node", "go", "py", "jdk", "js"].filter((short) => matchNames(short, [name]).length > 0)];
}

/** The groups of the palette, in the order that they are listed in. "asked" holds what the words ask for. */
export const GROUPS = ["asked", "commands", "sdks", "projects", "plugins"] as const;
export type Group = (typeof GROUPS)[number];

/** What an entry is found by: its title, and other words, such as the name of a command in another language. */
export interface Entry {
  id: string;
  group: Group;
  label: string;
  words?: string[];
}

// The score of a title that starts with the whole query, above any that the words of a query add up to.
const PHRASE = 1 << 20;

const startsWordOf = (text: string, word: string) => text.split(/[\s\-_/.:@]+/).some((each) => each.startsWith(word));

/**
 * How well an entry answers a query, higher the better, or null where it does not: every word of the query has to be found
 * in the title or the words of the entry, best at the start of a word. A title that starts with the whole query is best.
 */
export function score(query: string, entry: Entry): number | null {
  const wanted = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (!wanted.length) return 0;
  const title = entry.label.toLowerCase();
  if (title.startsWith(wanted.join(" "))) return PHRASE;
  const texts = [title, ...(entry.words ?? []).map((word) => word.toLowerCase())];
  let total = 0;
  for (const word of wanted) {
    let best = 0;
    texts.forEach((text, at) => {
      let found = text === word ? 100 : text.startsWith(word) ? 60 : startsWordOf(text, word) ? 40 : text.includes(word) ? 20 : 0;
      // What the title says counts for more than the other words of the entry.
      if (found && at === 0) found += 5;
      best = Math.max(best, found);
    });
    if (!best) return null;
    total += best;
  }
  return total;
}

/**
 * The entries that answer the query, by group in the order of the groups, the best of a group first and those that answer
 * as well in the order that they came in, at most `limits[group]` of a group. What the words ask for answers them.
 */
export function filterEntries<T extends Entry>(query: string, entries: T[], limits: Partial<Record<Group, number>> = {}): T[] {
  const found: { entry: T; points: number }[] = [];
  for (const entry of entries) {
    const points = entry.group === "asked" ? 0 : score(query, entry);
    if (points !== null) found.push({ entry, points });
  }
  // Array.prototype.sort is stable.
  found.sort((a, b) => GROUPS.indexOf(a.entry.group) - GROUPS.indexOf(b.entry.group) || b.points - a.points);
  const counts: Partial<Record<Group, number>> = {};
  const listed: T[] = [];
  for (const { entry } of found) {
    const limit = limits[entry.group];
    if (limit !== undefined && (counts[entry.group] ?? 0) >= limit) continue;
    counts[entry.group] = (counts[entry.group] ?? 0) + 1;
    listed.push(entry);
  }
  return listed;
}
