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
import { formatEnvironmentLines, invalidLinesText, parseEnvironmentLines } from "./environment-lines";
import { setLang } from "./i18n";

afterEach(() => setLang("en"));

// The cases of TestEnvironmentLines of mygo/core/settings, which these rules are: the desktop reads the lines so.
describe("parseEnvironmentLines", () => {
  it("reads what the desktop reads: blank lines and comments are skipped, and the spaces around a name and a value go", () => {
    const parsed = parseEnvironmentLines("# mirrors\nA=1\n\n B = x=y \nnot valid\n1X=2\n");
    expect(parsed.variables).toEqual({ A: "1", B: "x=y" });
    expect(parsed.invalidLines).toEqual([5, 6]);
  });

  // The lines that the audit found, which the web interface dropped without a word, or kept under a name that is none.
  it("names the lines that are not KEY=VALUE, and keeps no variable of them", () => {
    const parsed = parseEnvironmentLines("JAVA_OPTS -Xmx2g\n=oops\nFOO=bar");
    expect(parsed.invalidLines).toEqual([1, 2]);
    expect(parsed.variables).toEqual({ FOO: "bar" });
  });

  it("does not take a name with a space, a dash or an export in it", () => {
    const parsed = parseEnvironmentLines("HTTP_PROXY http://proxy:3128\n#NO_PROXY=localhost\nexport FOO=bar\n  BAZ = 1");
    expect(parsed.invalidLines).toEqual([1, 3]);
    expect(parsed.variables).toEqual({ BAZ: "1" });
    expect(parseEnvironmentLines("A-B=1\nA.B=1\n_A1=1").invalidLines).toEqual([1, 2]);
  });

  it("takes a name of letters, digits and underscores that does not begin with a digit", () => {
    expect(parseEnvironmentLines("a=1\nA_1=2\n_=3\nZ9=4").invalidLines).toEqual([]);
    expect(parseEnvironmentLines("9A=1\nÄ=1").invalidLines).toEqual([1, 2]);
  });

  it("keeps an empty value, and what follows the first equal sign as the value", () => {
    expect(parseEnvironmentLines("EMPTY=\nURL=https://x.test/?a=b").variables).toEqual({ EMPTY: "", URL: "https://x.test/?a=b" });
  });

  it("reads lines that end in carriage returns as the others", () => {
    const parsed = parseEnvironmentLines("A=1\r\n\r\n# c\r\nB = 2 \r\n");
    expect(parsed.variables).toEqual({ A: "1", B: "2" });
    expect(parsed.invalidLines).toEqual([]);
  });

  it("keeps a variable called like a property of every object", () => {
    const parsed = parseEnvironmentLines("__proto__=x\nconstructor=y");
    expect(Object.keys(parsed.variables)).toEqual(["__proto__", "constructor"]);
    expect(JSON.parse(JSON.stringify(parsed.variables)) as unknown).toMatchObject({ constructor: "y" });
  });

  it("has no variable and no invalid line for no text", () => {
    expect(parseEnvironmentLines("")).toEqual({ variables: {}, invalidLines: [] });
    expect(parseEnvironmentLines("\n  \n# only a comment")).toEqual({ variables: {}, invalidLines: [] });
  });
});

describe("formatEnvironmentLines", () => {
  it("writes the variables as lines, sorted by name, as the computer does", () => {
    expect(formatEnvironmentLines({ B: "2", A: "1" })).toBe("A=1\nB=2");
    expect(formatEnvironmentLines({})).toBe("");
  });
});

describe("invalidLinesText", () => {
  it("names the line that is wrong, or the lines, in the words of the desktop", () => {
    expect(invalidLinesText([3])).toBe("Line 3 is not KEY=VALUE.");
    expect(invalidLinesText([1, 3])).toBe("Lines 1, 3 are not KEY=VALUE.");
  });

  it("says it in the language of the page", () => {
    setLang("zh");
    expect(invalidLinesText([3])).toBe("第 3 行不是 KEY=VALUE 格式。");
    expect(invalidLinesText([1, 3])).toBe("第 1、3 行不是 KEY=VALUE 格式。");
  });
});
