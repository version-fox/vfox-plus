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

// The cases of the desktop (mygo/ui/palette/palette_test.go), so that both find the same for the same words.

import { describe, expect, it } from "vitest";
import { filterEntries, matchNames, matchVersions, parseIntent, type Entry, type Intent } from "./palette-match";

describe("the words of the command palette", () => {
  it("name an action, a thing and a version, in English or in Chinese", () => {
    const cases: [string, Partial<Intent>][] = [
      ["", {}],
      ["node 24", { subject: "node", version: "24" }],
      ["node@24", { subject: "node", version: "24" }],
      ["java v21", { subject: "java", version: "v21" }],
      ["install java 21", { verb: "install", subject: "java", version: "21" }],
      ["Use go", { verb: "use", subject: "go" }],
      ["switch nodejs 22", { verb: "use", subject: "nodejs", version: "22" }],
      ["打开 api", { verb: "open", subject: "api" }],
      ["安装node 24", { verb: "install", subject: "node", version: "24" }],
      ["add plugin zig", { verb: "add", subject: "zig" }],
      ["open my web app", { verb: "open", subject: "my web app" }],
      ["install", { subject: "install" }],
      ["java 21-tem", { subject: "java", version: "21-tem" }],
      ["maven@", { subject: "maven" }],
      ["flutter 3.47.7-x64", { subject: "flutter", version: "3.47.7-x64" }],
      // "go" before a version is golang, not the verb that opens.
      ["go 1.24", { subject: "go", version: "1.24" }],
    ];
    for (const [query, want] of cases) expect(parseIntent(query), query).toEqual({ verb: null, subject: "", version: "", ...want });
  });

  it("name an SDK by itself, by the short name that people give it, or by how it starts", () => {
    const names = ["gradle", "golang", "nodejs", "java", "groovy"];
    expect(matchNames("node", names)).toEqual(["nodejs"]);
    expect(matchNames("go", names)).toEqual(["golang"]);
    expect(matchNames("JDK", names)).toEqual(["java"]);
    expect(matchNames("gr", names)).toEqual(["gradle", "groovy"]);
    expect(matchNames("nodejs", names)).toEqual(["nodejs"]);
    expect(matchNames("ruby", names)).toEqual([]);
    expect(matchNames("", names)).toEqual([]);
  });

  it("name the versions whose numbers start with theirs, or else that hold them", () => {
    const versions = ["24.11.1", "22.21.0", "2.4.0", "21.0.8-tem", "21.0.8-zulu"];
    expect(matchVersions("", versions)).toEqual(versions);
    expect(matchVersions("2", versions)).toEqual(["2.4.0"]);
    expect(matchVersions("22", versions)).toEqual(["22.21.0"]);
    expect(matchVersions("v21", versions)).toEqual(["21.0.8-tem", "21.0.8-zulu"]);
    expect(matchVersions("tem", versions)).toEqual(["21.0.8-tem"]);
    expect(matchVersions("99", versions)).toEqual([]);
    expect(matchVersions("2.4", versions)).toEqual(["2.4.0"]);
    expect(matchVersions("24.1", versions)).toEqual(["24.11.1"]);
  });

  it("order what answers them by group, the best first, within the limit of each group", () => {
    const entries: Entry[] = [
      { id: "refresh", group: "commands", label: "Refresh" },
      { id: "health", group: "commands", label: "Check health", words: ["检查健康"] },
      { id: "settings", group: "commands", label: "Go to Settings" },
      { id: "node", group: "sdks", label: "Open nodejs", words: ["node"] },
      { id: "asked", group: "asked", label: "Use nodejs 24.11.1" },
      { id: "gradle", group: "sdks", label: "Open gradle" },
    ];
    const ids = (query: string, limits?: Parameters<typeof filterEntries>[2]) => filterEntries(query, entries, limits).map((one) => one.id);
    expect(ids("")).toEqual(["asked", "refresh", "health", "settings", "node", "gradle"]);
    expect(ids("health")).toEqual(["asked", "health"]);
    expect(ids("健康")).toEqual(["asked", "health"]);
    expect(ids("set")).toEqual(["asked", "settings"]);
    expect(ids("open g")).toEqual(["asked", "gradle"]);
    expect(ids("go to")).toEqual(["asked", "settings"]);
    expect(ids("zzz")).toEqual(["asked"]);
    expect(ids("", { commands: 1, sdks: 0 })).toEqual(["asked", "refresh"]);
  });
});
