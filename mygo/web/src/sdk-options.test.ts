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

import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError, showError, snack, type Profile } from "./api";
import { setConfig } from "./config";
import { loadTasks } from "./data";
import { allBound, bound, drawn } from "./fake-page";
import { readAliases, type DetailState } from "./sdk-data";
import { optionsTab } from "./sdk-options";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
// An Undo reads the environment of its change (apiIn), which is the computer here, whose answers `api` gives.
const toApi = vi.hoisted(() => (api: (path: string, opts?: RequestInit) => unknown) => (_: string, path: string, opts?: RequestInit) => (opts === undefined ? api(path) : api(path, opts)));
vi.mock("./api", async (original) => {
  const api = vi.fn();
  return { ...(await original<typeof import("./api")>()), api, apiIn: toApi(api), showError: vi.fn(), snack: vi.fn() };
});
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadTasks: vi.fn(async () => state.tasks) }));
vi.mock("./config", async (original) => ({ ...(await original<typeof import("./config")>()), setConfig: vi.fn(async () => true) }));
vi.mock("./sdk-data", async (original) => ({ ...(await original<typeof import("./sdk-data")>()), readAliases: vi.fn(async () => {}) }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const profile = { variables: [], legacyFiles: [], tips: [], docs: [] } as unknown as Profile;

const detail = (over: Partial<DetailState>) =>
  ({ name: "nodejs", profile, aliases: [], aliasesRead: true, aliasesError: "", ...over }) as DetailState;

beforeEach(() => vi.mocked(readAliases).mockClear());

// The page wrote "installed" and "available", which vfox takes without a word and does not know, so that the choice did
// nothing, and a configuration that had a strategy of vfox pressed no button at all.
describe("the strategy of the version files", () => {
  it("is written and read as vfox names it", () => {
    state.inventory = {
      vfox: { availability: "ready", version: "1.1.1" },
      installed: { value: [] },
      registry: { value: [] },
      config: { value: [{ Key: "legacyVersionFile.strategy", Value: "latest_installed" }] },
    };
    const files = detail({ profile: { ...profile, legacyFiles: [".nvmrc"], legacyStrategy: true } });
    const view = optionsTab(files);
    expect(drawn(view)).toContain("data-s=latest_installed aria-pressed=true");
    expect(drawn(view)).toContain("data-s=latest_available aria-pressed=false");
    (allBound(view, "data-s=", "@click=")[2] as () => void)();
    expect(setConfig).toHaveBeenCalledWith("legacyVersionFile.strategy", "latest_available");
    state.inventory = null;
  });
});

// The aliases that could not be read left only the reason: no way to ask again, and the button that names one was gone.
describe("the aliases of a plugin", () => {
  it("offer another look where they could not be read, and still to name one", () => {
    const failed = detail({ aliasesError: "vfox did not answer in time, and was stopped." });
    const view = optionsTab(failed);
    expect(drawn(view)).toContain("vfox did not answer in time, and was stopped.");
    expect(drawn(view)).toContain('id="aliasAdd"');
    (bound(view, 'id="aliasRetry"', "@click=") as () => void)();
    expect(readAliases).toHaveBeenCalledWith(failed);
    expect(failed.aliasesRead).toBe(false);
  });

  it("are removed at once, with Undo that names the version again", async () => {
    vi.mocked(api).mockReset().mockImplementation(async (path) => (path.endsWith("/aliases") ? [] : { id: 4 }));
    vi.mocked(snack).mockReset();
    const listed = detail({ aliases: [{ sdk: "nodejs", alias: "lts", target: "nodejs@24.11.1" }] });
    (bound(optionsTab(listed), "data-unalias=", "@click=") as () => void)();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "aliasUnset", sdk: "nodejs", alias: "lts" }) });
    const [message, action, undo] = vi.mocked(snack).mock.lastCall!;
    expect([message, action]).toEqual(["Removed alias lts", "Undo"]);
    vi.mocked(api).mockClear();
    undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "aliasSet", sdk: "nodejs", alias: "lts", version: "24.11.1" }) }));
    expect(api).toHaveBeenCalledWith("/api/sdks/nodejs/aliases");
  });

  // A terminal gave the alias another target before the task ran, while the page still showed the old one: the task took
  // the new target, and Undo names that again.
  it("name again what the computer had when the task removed the alias", async () => {
    vi.mocked(api).mockReset().mockImplementation(async (path) => {
      if (path.endsWith("/aliases")) return [];
      if (path.includes("?wait=taken")) return { id: 4, taken: "26.13.0", takenReady: true, takenKnown: true };
      return { id: 4, takenReady: false };
    });
    vi.mocked(snack).mockReset();
    const listed = detail({ aliases: [{ sdk: "nodejs", alias: "lts", target: "nodejs@24.11.1" }] });
    (bound(optionsTab(listed), "data-unalias=", "@click=") as () => void)();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "aliasSet", sdk: "nodejs", alias: "lts", version: "26.13.0" }) }));
    expect(vi.mocked(api).mock.calls.some(([, options]) => String(JSON.stringify(options?.body) ?? "").includes("24.11.1"))).toBe(false);
  });

  // Undo named the version again over the one that the alias was given elsewhere meanwhile.
  it("are not named again where the alias was given to another version meanwhile", async () => {
    let given: { sdk: string; alias: string; target: string }[] = [];
    vi.mocked(api).mockReset().mockImplementation(async (path) => (path.endsWith("/aliases") ? given : { id: 4 }));
    vi.mocked(snack).mockReset();
    const listed = detail({ aliases: [{ sdk: "nodejs", alias: "lts", target: "nodejs@24.11.1" }] });
    (bound(optionsTab(listed), "data-unalias=", "@click=") as () => void)();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    given = [{ sdk: "nodejs", alias: "lts", target: "nodejs@26.13.0" }];
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Alias lts of nodejs \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
    expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual(["/api/tasks/4?wait=taken", "/api/sdks/nodejs/aliases"]);
  });

  // The alias named again and removed again, which waits, left nothing of the later removal for Undo to read.
  it("are not named again where the alias was changed since, which may wait or have run", async () => {
    vi.mocked(api).mockReset().mockImplementation(async (path) => (path.endsWith("/aliases") ? [] : { id: 4 }));
    vi.mocked(snack).mockReset();
    const listed = detail({ aliases: [{ sdk: "nodejs", alias: "lts", target: "nodejs@24.11.1" }] });
    (bound(optionsTab(listed), "data-unalias=", "@click=") as () => void)();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    state.tasks = [{ id: 5, status: "queued", operation: "aliasUnset", sdk: "nodejs", version: "", alias: "lts", environment: "local" }] as typeof state.tasks;
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Alias lts of nodejs \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
    expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual(["/api/tasks/4?wait=taken", "/api/sdks/nodejs/aliases"]);
    // The plugin was removed since, which the computer names removePlugin, though the request for it says remove.
    state.tasks = [{ id: 6, status: "succeeded", operation: "removePlugin", sdk: "nodejs", version: "", environment: "local" }] as typeof state.tasks;
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Alias lts of nodejs \u00b7 Not undone: it was changed since", undefined, undefined, true, "local"));
    expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual(["/api/tasks/4?wait=taken", "/api/sdks/nodejs/aliases"]);
    state.tasks = [];
    // Nothing is written where the tasks, which would show what waits, cannot be read.
    vi.mocked(loadTasks).mockResolvedValueOnce(null);
    vi.mocked(api).mockClear();
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Alias lts of nodejs \u00b7 Could not check it, so it was not undone.", undefined, undefined, true, "local"));
    expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual(["/api/tasks/4?wait=taken", "/api/sdks/nodejs/aliases"]);
  });

  // The alias was removed while a task that gave it another version waited: Undo named the version of the list, which
  // dropped what was chosen last.
  it("are named again with the version that was asked for last, where that was not given yet", async () => {
    vi.mocked(api).mockReset().mockImplementation(async (path) => (path.endsWith("/aliases") ? [] : { id: 4 }));
    vi.mocked(snack).mockReset();
    state.tasks = [{ id: 3, status: "queued", operation: "aliasSet", sdk: "nodejs", version: "22.12.0", alias: "lts", environment: "local" }] as typeof state.tasks;
    const listed = detail({ aliases: [{ sdk: "nodejs", alias: "lts", target: "nodejs@24.11.1" }] });
    (bound(optionsTab(listed), "data-unalias=", "@click=") as () => void)();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    state.tasks = [
      { ...state.tasks[0], status: "succeeded" },
      { id: 4, status: "succeeded", operation: "aliasUnset", sdk: "nodejs", version: "", alias: "lts", environment: "local" },
    ] as typeof state.tasks;
    vi.mocked(api).mockClear();
    undo!();
    await vi.waitFor(() =>
      expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "aliasSet", sdk: "nodejs", alias: "lts", version: "22.12.0" }) }),
    );
    state.tasks = [];
  });

  it("are asked for again by the button of their heading", () => {
    const listed = detail({ aliases: [{ sdk: "nodejs", alias: "lts", target: "nodejs@24.11.1" }] });
    (bound(optionsTab(listed), 'id="aliasRefresh"', "@click=") as () => void)();
    expect(readAliases).toHaveBeenCalledWith(listed);
  });
});

// A switch moved only once the computer had answered, which for a variable of a plugin that is set up took seconds.
describe("a switch of a variable", () => {
  const switchable = () => ({ key: "FLUTTER_STORAGE", label: { en: "Mirror", zh: "镜像" }, help: { en: "", zh: "" }, value: "", kind: "toggle", on: "1", off: "", presets: [] });

  it("moves at once, and back where the computer refuses it", async () => {
    let refuse!: (error: Error) => void;
    vi.mocked(api).mockReset().mockImplementation(() => new Promise((_, reject) => (refuse = reject)));
    const variable = switchable();
    const listed = detail({ profile: { ...profile, variables: [variable] } as unknown as Profile });
    (bound(optionsTab(listed), "data-toggle=", "@click=") as () => void)();
    await vi.waitFor(() => expect(api).toHaveBeenCalled());
    expect(drawn(optionsTab(listed))).toContain('data-toggle=FLUTTER_STORAGE aria-checked=true');
    refuse(new Error("no"));
    await vi.waitFor(() => expect(drawn(optionsTab(listed))).toContain('data-toggle=FLUTTER_STORAGE aria-checked=false'));
  });

  // The computer turns it and then cannot write the settings that say so, which it answers with a failure: the switch went back, though the
  // variable was turned.
  it("stays where it was turned where the computer turned it and could not save the settings, which is said", async () => {
    vi.mocked(api).mockReset().mockRejectedValue(new ApiError("The settings could not be saved.", 500, "settingsNotSaved"));
    vi.mocked(showError).mockClear();
    vi.mocked(snack).mockClear();
    const variable = switchable();
    const listed = detail({ profile: { ...profile, variables: [variable] } as unknown as Profile });
    (bound(optionsTab(listed), "data-toggle=", "@click=") as () => void)();
    await vi.waitFor(() => expect(showError).toHaveBeenCalledWith("The settings could not be saved."));
    expect(drawn(optionsTab(listed))).toContain('data-toggle=FLUTTER_STORAGE aria-checked=true');
    expect(snack).not.toHaveBeenCalled();
  });
});
