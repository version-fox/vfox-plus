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

import { describe, expect, it } from "vitest";
import type { Facet, VersionEntry } from "./api";
import { facetGroups, filterVersions, type Kind } from "./search-model";

const version = (name: string, facets: Record<string, string[]>, note = ""): VersionEntry => ({
  Version: name,
  Note: note,
  HasNote: !!note,
  Additions: [],
  facets,
});
const versions = [
  version("24.11.1", { channel: ["lts"], arch: ["x64"] }, "LTS"),
  version("25.2.0", { channel: ["current"], arch: ["x64", "arm64"] }),
  version("22.21.0", { channel: ["lts"], arch: ["arm64"] }),
];
const facets: Facet[] = [
  { id: "channel", label: { en: "Channel", zh: "通道" }, values: ["current", "lts", "nightly"] },
  { id: "libc", label: { en: "C library", zh: "C 库" }, values: ["musl"] },
];

describe("facetGroups", () => {
  it("offers the values that some version has, in the order of the profile", () => {
    expect(facetGroups(facets, versions)).toEqual([{ ...facets[0], values: ["current", "lts"] }]);
  });
});

describe("filterVersions", () => {
  const names = (chosen: Parameters<typeof filterVersions>[1], query = "") => filterVersions(versions, chosen, query).map((v) => v.Version);

  it("keeps the versions that have one of the chosen values of each facet", () => {
    expect(names({})).toEqual(["24.11.1", "25.2.0", "22.21.0"]);
    expect(names({ channel: { lts: true } })).toEqual(["24.11.1", "22.21.0"]);
    expect(names({ channel: { lts: true, current: true } })).toHaveLength(3);
    expect(names({ channel: { lts: true }, arch: { arm64: true } })).toEqual(["22.21.0"]);
    expect(names({ channel: {} })).toHaveLength(3);
  });
  it("keeps the versions whose name or note holds the search", () => {
    expect(names({}, "25.")).toEqual(["25.2.0"]);
    expect(names({}, "lts")).toEqual(["24.11.1"]);
    expect(names({ channel: { current: true } }, "22")).toEqual([]);
  });

  // The filter of the view of the versions to download: all of them, those with a note such as LTS, and those that are installed.
  describe("by what kind of version they are", () => {
    const of = (kind: Kind, installed: string[] = [], chosen: Parameters<typeof filterVersions>[1] = {}, query = "") =>
      filterVersions(versions, chosen, query, kind, new Set(installed)).map((v) => v.Version);

    it("keeps them all, which is also what it does without a kind", () => {
      expect(of("all")).toEqual(["24.11.1", "25.2.0", "22.21.0"]);
      expect(filterVersions(versions, {}, "")).toHaveLength(3);
    });

    it("keeps the versions that have a note, for the tagged", () => {
      expect(of("tagged")).toEqual(["24.11.1"]);
    });

    it("keeps the versions that are installed, for the installed", () => {
      expect(of("installed", ["22.21.0", "9.9.9"])).toEqual(["22.21.0"]);
      expect(of("installed")).toEqual([]);
    });

    it("narrows the list with the chips and the search, as each of them does", () => {
      expect(of("installed", ["24.11.1", "22.21.0", "25.2.0"], { channel: { lts: true } })).toEqual(["24.11.1", "22.21.0"]);
      expect(of("installed", ["24.11.1", "22.21.0"], { channel: { lts: true } }, "22")).toEqual(["22.21.0"]);
      expect(of("tagged", [], { channel: { current: true } })).toEqual([]);
    });
  });
});
