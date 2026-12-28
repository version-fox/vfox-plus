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
import { api, ApiError, showError, snack, type Project, type Projects } from "./api";
import { addProject, removeProject } from "./project-actions";
import { dropFrom, takeDrop } from "./project-motion";
import { navigate } from "./router";
import { state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), snack: vi.fn(), showError: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadProjects: vi.fn(async () => {}), loadTasks: vi.fn(async () => {}) }));
vi.mock("./render", () => ({ update: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn() }));
vi.mock("./transition", async (original) => ({ ...(await original<typeof import("./transition")>()), growFrom: vi.fn() }));

const project = (path: string, name: string): Project => ({ path, name, source: "added", loading: false, file: true, tools: [], missing: 0 }) as Project;

// Removing a project asks nothing: it is done, and the snack bar that says so has the button that has the computer take the
// folder again, which it does for a while after a removal.
describe("removing a project", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    vi.mocked(snack).mockReset();
    vi.mocked(showError).mockReset();
    vi.mocked(navigate).mockReset();
    state.environment = "local";
    state.projects = { projects: [project("/work/app", "app"), project("/work/web", "web")], suggestions: [] } as Projects;
    state.route = { page: "projects", project: "/work/app" } as typeof state.route;
  });

  it("is done at once, and said with Undo", async () => {
    vi.mocked(api).mockResolvedValueOnce({ projects: [project("/work/web", "web")], suggestions: [] });
    await removeProject("/work/app");
    expect(vi.mocked(api).mock.calls).toEqual([["/api/projects?path=%2Fwork%2Fapp", { method: "DELETE" }]]);
    expect(state.projects?.projects.map((p) => p.name)).toEqual(["web"]);
    expect(vi.mocked(snack)).toHaveBeenCalledTimes(1);
    const [message, action, , stays, environment] = vi.mocked(snack).mock.calls[0];
    expect(message).toBe("Removed app");
    expect(action).toBe("Undo");
    // It goes by itself, and is of the environment that it was removed from, which its button adds the folder to again.
    expect([stays, environment]).toEqual([false, "local"]);
  });

  // Two snack bars that read the same would not tell which folder each of them puts back.
  it("is said with its folder where another project is called as it is", async () => {
    state.projects = { projects: [project("/work/a/api", "api"), project("/work/b/api", "api")], suggestions: [] } as Projects;
    vi.mocked(api).mockResolvedValueOnce({ projects: [project("/work/b/api", "api")], suggestions: [] });
    await removeProject("/work/a/api");
    expect(vi.mocked(snack).mock.calls[0][0]).toBe("Removed /work/a/api");
    // The one that is left is the only one of its name.
    vi.mocked(api).mockResolvedValueOnce({ projects: [], suggestions: [] });
    await removeProject("/work/b/api");
    expect(vi.mocked(snack).mock.calls[1][0]).toBe("Removed api");
  });

  // The computer removes the project and then says that it could not write its settings (pair/projects.go): it is gone, so the
  // way back is offered as for any removal, and what failed is said beside it.
  it("is said with Undo too where the computer could not save the settings, which removed it all the same", async () => {
    const unsaved = new ApiError("Could not save the settings: read-only file system.", 500, "settingsNotSaved", { reason: "read-only file system" });
    vi.mocked(api).mockRejectedValueOnce(unsaved);
    await removeProject("/work/app");
    expect(vi.mocked(showError)).toHaveBeenCalledWith("Could not save the settings: read-only file system.");
    expect(vi.mocked(snack)).toHaveBeenCalledTimes(1);
    expect(vi.mocked(snack).mock.calls[0].slice(0, 2)).toEqual(["Removed app", "Undo"]);
    // The page of the project that is gone is left for the list.
    expect(vi.mocked(navigate)).toHaveBeenCalledWith({ page: "projects", project: null }, { replace: true, back: true });
  });

  it("is put back by Undo, with the folder that was removed", async () => {
    vi.mocked(api).mockResolvedValueOnce({ projects: [], suggestions: [] });
    await removeProject("/work/app");
    const undo = vi.mocked(snack).mock.calls[0][2];
    vi.mocked(api).mockResolvedValueOnce({ projects: [project("/work/app", "app")], suggestions: [] });
    undo?.();
    await vi.waitFor(() => expect(vi.mocked(api).mock.calls).toHaveLength(2));
    expect(vi.mocked(api).mock.calls[1]).toEqual(["/api/projects", { method: "POST", body: JSON.stringify({ path: "/work/app" }) }]);
    await vi.waitFor(() => expect(state.projects?.projects.map((p) => p.name)).toEqual(["app"]));
  });

  // The computer puts the project back and then says that it could not write its settings: it is there all the same, so it is
  // opened, as the desktop opens it, with what failed said.
  it("is put back by Undo and opened where the computer cannot save the settings", async () => {
    const unsaved = () => new ApiError("Could not save the settings: read-only file system.", 500, "settingsNotSaved", { reason: "read-only file system" });
    vi.mocked(api).mockRejectedValueOnce(unsaved());
    await removeProject("/work/app");
    const undo = vi.mocked(snack).mock.calls[0][2];
    vi.mocked(showError).mockReset();
    vi.mocked(navigate).mockReset();
    vi.mocked(api).mockRejectedValueOnce(unsaved());
    undo?.();
    await vi.waitFor(() => expect(vi.mocked(navigate)).toHaveBeenCalledWith({ page: "projects", project: "/work/app" }));
    expect(vi.mocked(showError).mock.calls).toEqual([["Could not save the settings: read-only file system."]]);
  });

  it("says nothing of a removal that failed, and says why", async () => {
    vi.mocked(api).mockRejectedValueOnce(new Error("No such project."));
    await removeProject("/work/app");
    expect(vi.mocked(snack)).not.toHaveBeenCalled();
    expect(vi.mocked(showError)).toHaveBeenCalledTimes(1);
  });

  // The project that Undo puts back rises into its place: no button added it, and none that added it before is remembered.
  it("forgets where the button was that added the project, so that the project that Undo puts back has no place to drop from", async () => {
    dropFrom("project:/work/app", { getBoundingClientRect: () => ({ left: 1, top: 2, width: 30, height: 40 }) } as Element);
    vi.mocked(api).mockResolvedValueOnce({ projects: [project("/work/web", "web")], suggestions: [] });
    await removeProject("/work/app");
    expect(takeDrop("project:/work/app")).toBeNull();
  });

  it("is put back by the same call that adds a folder that the computer suggests", async () => {
    vi.mocked(api).mockResolvedValueOnce({ projects: [project("/work/app", "app")], suggestions: [] });
    expect(await addProject("/work/app")).toBe(true);
  });
});
