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

import { afterEach, describe, expect, it, vi } from "vitest";
import { api, type Environments, type Inventory } from "./api";
import { selectEnvironment, startEnvironment } from "./environments";
import { updateDetail } from "./sdk-data";
import { LOCAL } from "./scope";
import { state } from "./state";
import { becameGlobal, forgetToolchain, globalsKept, keepGlobals } from "./toolchain-motion";

// What lies over the pages, and the bars that say what was done, are none of these tests', and nothing is asked of the computer: the one
// answer that a test wants is given.
vi.mock("./overlay", () => ({ closeOverlays: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn(), dismissEnvironmentSnacks: vi.fn() }));

// The versions that the pages remember as the global one of each plugin (toolchain-motion.ts, becameGlobal), to tell which became it since
// the page drew the plugin last: a plugin that is gone has none that can become it, a page that is left for another environment has none
// that it knows, and a person who looks at plugins for days, as they come and go, leaves no more behind than the plugins that are there.

describe("the global versions that the pages remember", () => {
  afterEach(() => {
    forgetToolchain();
    state.inventory = null;
    state.environment = LOCAL;
    vi.unstubAllGlobals();
    vi.mocked(api).mockReset();
  });

  describe("as the plugins that are installed are told", () => {
    it("are those of the plugins that are listed, and the others are forgotten", () => {
      becameGlobal("nodejs", "22.0.0");
      becameGlobal("java", "21");
      becameGlobal("maven", "3.9.6");
      expect(globalsKept()).toBe(3);
      keepGlobals(["nodejs", "maven"]);
      expect(globalsKept()).toBe(2);
      // What a plugin that is listed had is kept, so that the version that became its global one since is told.
      expect(becameGlobal("nodejs", "24.1.0")).toBe("24.1.0");
      // One that comes again comes as new: its first drawing is no change, though its global version is not the one that it had.
      expect(becameGlobal("java", "17")).toBe("");
    });

    it("are not forgotten for a version that is gone from a plugin that is listed: the page has to say that another became global in its place", () => {
      becameGlobal("nodejs", "20.1.0");
      keepGlobals(["nodejs"]);
      expect(becameGlobal("nodejs", "22.2.0")).toBe("22.2.0");
      // Nor for a plugin that has none now: a global version that comes after it is a change from none.
      becameGlobal("java", "21");
      expect(becameGlobal("java", undefined)).toBe("");
      keepGlobals(["nodejs", "java"]);
      expect(becameGlobal("java", "17")).toBe("17");
    });

    it("are at most those of the plugins that are listed, however many the person looked at", () => {
      for (let i = 0; i < 300; i++) becameGlobal(`plugin${i}`, "1.0.0");
      expect(globalsKept()).toBe(300);
      keepGlobals(["plugin1", "plugin2", "plugin3"]);
      expect(globalsKept()).toBe(3);
      keepGlobals([]);
      expect(globalsKept()).toBe(0);
    });
  });

  // The pages are told with each inventory that is read (updateDetail is what they call).
  describe("as the inventory is read", () => {
    const sdk = (Name: string) => ({ Name, Versions: ["1.0.0"], HasCurrent: true, Current: "1.0.0" });
    const inventory = (names: string[], over: Partial<Inventory> = {}): Inventory =>
      ({ vfox: { availability: "ready", version: "1.1.0" }, installed: { value: names.map(sdk) }, registry: { value: [] }, config: { value: [] }, ...over }) as Inventory;

    it("go with the plugin that the list of the installed ones does not have any more", () => {
      state.inventory = inventory(["nodejs", "java"]);
      becameGlobal("nodejs", "22.0.0");
      becameGlobal("java", "21");
      becameGlobal("maven", "3.9.6");
      updateDetail();
      expect(globalsKept(), "maven was never installed in this list").toBe(2);
      state.inventory = inventory(["nodejs"]);
      updateDetail();
      expect(globalsKept()).toBe(1);
      expect(becameGlobal("nodejs", "24.1.0")).toBe("24.1.0");
      expect(becameGlobal("java", "17"), "java comes again as new").toBe("");
    });

    it("go with none where the list was not read to its end, which says nothing of which plugins are gone", () => {
      becameGlobal("nodejs", "22.0.0");
      becameGlobal("java", "21");
      const unread: Partial<Inventory>[] = [
        { installed: { value: null } },
        { installed: { value: [sdk("nodejs")], loading: true } },
        { installed: { value: [sdk("nodejs")], error: "vfox did not answer" } },
        { vfox: { availability: "missing", version: "" } },
      ];
      for (const over of unread) {
        state.inventory = inventory(["nodejs"], over);
        updateDetail();
        expect(globalsKept(), JSON.stringify(over)).toBe(2);
      }
    });

    it("go with the plugin that a vfox that is too old to change anything does not list either: its pages show what it lists", () => {
      state.inventory = inventory(["nodejs"], { vfox: { availability: "outdated", version: "1.0.13" } });
      becameGlobal("nodejs", "22.0.0");
      becameGlobal("java", "21");
      updateDetail();
      expect(globalsKept()).toBe(1);
    });
  });

  describe("as another environment is shown", () => {
    const started = { discovering: false, environments: [] } as Environments;

    it("are forgotten as the person chooses it: its first drawing of a plugin is no change from what the other had", () => {
      vi.stubGlobal("localStorage", { setItem: () => {} });
      becameGlobal("nodejs", "20.1.0");
      selectEnvironment("wsl:Ubuntu");
      expect(globalsKept()).toBe(0);
      expect(becameGlobal("nodejs", "22.2.0"), "nodejs is global at 22.2.0 there").toBe("");
    });

    it("are kept where the one that is chosen is the one that is shown", () => {
      vi.stubGlobal("localStorage", { setItem: () => {} });
      becameGlobal("nodejs", "20.1.0");
      selectEnvironment(LOCAL);
      expect(globalsKept()).toBe(1);
    });

    it("are forgotten as the computer of the environment that is shown starts", async () => {
      state.environment = "ssh:0123456789ab";
      becameGlobal("nodejs", "20.1.0");
      vi.mocked(api).mockResolvedValueOnce(started);
      await startEnvironment("ssh:0123456789ab");
      expect(globalsKept()).toBe(0);
    });

    it("are kept where the computer that starts is not of the environment that is shown", async () => {
      becameGlobal("nodejs", "20.1.0");
      vi.mocked(api).mockResolvedValueOnce(started);
      await startEnvironment("ssh:0123456789ab");
      expect(globalsKept()).toBe(1);
    });
  });
});
