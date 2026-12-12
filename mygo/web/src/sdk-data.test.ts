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

import { describe, expect, it, vi } from "vitest";
import { api, type Task, type VersionEntry } from "./api";
import { ensureDetail, updatedPlugins, updateDetail } from "./sdk-data";
import { state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(() => new Promise(() => {})) }));

// The page kept what a plugin had said of itself, and the versions that it listed, once it was updated, until the person opened
// another plugin.
describe("the details of a plugin, after an update of it", () => {
  const ended = (over: Partial<Task>) =>
    ({ id: 1, status: "succeeded", operation: "updatePlugin", sdk: "nodejs", version: "", environment: "local", ...over }) as Task;
  let pluginVersion = "0.1.0";
  const answers = async (path: string) =>
    path.endsWith("/info") ? { Version: pluginVersion, Description: "", Homepage: "", InstallPath: "" } : path.endsWith("/aliases") ? [] : null;

  it("are read again, and the versions to download listed anew", async () => {
    vi.mocked(api).mockImplementation(answers);
    state.environment = "local";
    state.detail = null;
    const detail = ensureDetail("nodejs");
    await vi.waitFor(() => expect(detail.info?.Version).toBe("0.1.0"));
    detail.versions = [{ Version: "1.0.0" } as VersionEntry];
    pluginVersion = "0.5.6";
    // An update of another plugin, or of the same plugin of another environment, is none of these details'.
    updatedPlugins([ended({ sdk: "java" }), ended({ environment: "wsl:Ubuntu" }), ended({ operation: "install" })]);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(detail.versions).not.toBeNull();
    updatedPlugins([ended({})]);
    await vi.waitFor(() => expect(detail.info?.Version).toBe("0.5.6"));
    await vi.waitFor(() => expect(detail.versions).toBeNull());
    detail.versions = [];
    pluginVersion = "0.6.0";
    updatedPlugins([ended({ operation: "updateAllPlugins", sdk: "" })]);
    await vi.waitFor(() => expect(detail.info?.Version).toBe("0.6.0"));
    await vi.waitFor(() => expect(detail.versions).toBeNull());
  });
});

describe("the details of a plugin, after the inventory was read", () => {
  // A question about the aliases of a vfox that cannot run has the computer look for it again, and tell of that, which
  // would have the page read the inventory, and ask again, without end.
  it("ask a vfox that runs about the aliases, and no other", () => {
    const inventoryOf = (availability: string) => {
      state.inventory = { vfox: { availability, version: "" }, installed: { value: [] }, registry: { value: [] }, config: { value: [] } };
    };
    inventoryOf("ready");
    ensureDetail("nodejs");
    for (const availability of ["notFound", "broken", "checking", "unknown", "stopped", "ready", "outdated"]) {
      vi.mocked(api).mockClear();
      inventoryOf(availability);
      updateDetail();
      const asked = availability === "ready" || availability === "outdated" ? ["/api/sdks/nodejs/aliases"] : [];
      expect(vi.mocked(api).mock.calls.map(([path]) => path), availability).toEqual(asked);
    }
    vi.mocked(api).mockClear();
    state.inventory = null;
    updateDetail();
    expect(api).not.toHaveBeenCalled();
  });
});
