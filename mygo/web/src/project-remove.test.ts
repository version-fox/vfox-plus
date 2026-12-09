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
import { api, showError, snack, type Project, type Projects } from "./api";
import { addProject, removeProject } from "./project-actions";
import { state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), snack: vi.fn(), showError: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadProjects: vi.fn(async () => {}), loadTasks: vi.fn(async () => {}) }));
vi.mock("./render", () => ({ update: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn() }));
vi.mock("./transition", () => ({ growFrom: vi.fn() }));

const project = (path: string, name: string): Project => ({ path, name, source: "added", loading: false, file: true, tools: [], missing: 0 }) as Project;

// Removing a project asks nothing: it is done, and the snack bar that says so has the button that has the computer take the
// folder again, which it does for a while after a removal.
describe("removing a project", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    vi.mocked(snack).mockReset();
    vi.mocked(showError).mockReset();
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
    const [message, action] = vi.mocked(snack).mock.calls[0];
    expect(message).toBe("Removed app");
    expect(action).toBe("Undo");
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

  it("says nothing of a removal that failed, and says why", async () => {
    vi.mocked(api).mockRejectedValueOnce(new Error("No such project."));
    await removeProject("/work/app");
    expect(vi.mocked(snack)).not.toHaveBeenCalled();
    expect(vi.mocked(showError)).toHaveBeenCalledTimes(1);
  });

  it("is put back by the same call that adds a folder that the computer suggests", async () => {
    vi.mocked(api).mockResolvedValueOnce({ projects: [project("/work/app", "app")], suggestions: [] });
    expect(await addProject("/work/app")).toBe(true);
  });
});
