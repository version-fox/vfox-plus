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

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "./api";
import { reloadProjects } from "./data";
import { bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { projectsPage } from "./projects";
import { state } from "./state";

vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), reloadProjects: vi.fn(async () => {}), loadProjects: vi.fn() }));

const broken: Project = {
  path: "/work/shop",
  name: "shop",
  source: "added",
  loading: false,
  error: ".vfox.toml: toml: line 2: expected '=' but got a new line",
  file: false,
  tools: [],
  missing: 0,
};

const show = (project: Project) => {
  state.projects = { projects: [project], suggestions: [] };
  state.route = { page: "projects", project: project.path };
};

beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  vi.mocked(reloadProjects).mockClear();
});

afterEach(() => {
  vi.unstubAllGlobals();
  setLang("en");
});

// A folder that could not be read offered only to forget it, though the file may be put right and the folder asked again.
describe("a project that cannot be read", () => {
  it("says so, with the reason, and offers a retry before it offers to forget the folder", () => {
    show(broken);
    const page = drawn(projectsPage());
    expect(page).toContain("Cannot read the project");
    expect(page).toContain(broken.error);
    expect(page.indexOf('id="retryProject"')).toBeGreaterThan(-1);
    expect(page.indexOf('id="retryProject"')).toBeLessThan(page.indexOf('id="removeFailed"'));
  });

  it("reads the projects again where the retry is pressed, and offers it once at a time", async () => {
    show(broken);
    const retry = bound(projectsPage(), 'id="retryProject"', "@click=") as () => Promise<void>;
    const first = retry();
    void retry();
    await first;
    expect(reloadProjects).toHaveBeenCalledTimes(1);
    await retry();
    expect(reloadProjects).toHaveBeenCalledTimes(2);
  });

  it("is a project of a development container too, which cannot be forgotten but is read again", () => {
    show({ ...broken, source: "container" });
    const page = drawn(projectsPage());
    expect(page).toContain('id="retryProject"');
    expect(page).not.toContain('id="removeFailed"');
  });

  it("is said in the language of the page", () => {
    setLang("zh");
    show(broken);
    const page = drawn(projectsPage());
    expect(page).toContain("无法读取项目");
    expect(page).toContain("重试");
  });
});
