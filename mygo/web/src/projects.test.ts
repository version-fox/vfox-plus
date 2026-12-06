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
import { api, ApiError, showError, type Project } from "./api";
import { reloadProjects } from "./data";
import { bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { openSheet, type Sheet } from "./overlay";
import { projectsPage } from "./projects";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn() }));
vi.mock("./data", async (original) => ({
  ...(await original<typeof import("./data")>()),
  reloadProjects: vi.fn(async () => {}),
  loadProjects: vi.fn(async () => {}),
  loadTasks: vi.fn(async () => {}),
}));
vi.mock("./router", async (original) => ({ ...(await original<typeof import("./router")>()), navigate: vi.fn() }));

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

// The sheets of the projects sent what the person picked and closed before the computer answered, so that a refusal came as a
// message of four seconds, with the sheet gone.
describe("the sheets of the projects", () => {
  const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
  const close = vi.fn();
  const view = () => sheet().body(close);

  const shop: Project = {
    path: "/work/shop",
    name: "shop",
    source: "added",
    loading: false,
    file: true,
    tools: [],
    missing: 0,
  };

  beforeEach(() => {
    vi.mocked(api).mockReset().mockResolvedValue({ projects: [], suggestions: [] });
    vi.mocked(openSheet).mockReset();
    vi.mocked(showError).mockReset();
    close.mockReset();
    // A page that opens from the element that was pressed asks what an element is.
    vi.stubGlobal("Element", class {});
    state.inventory = {
      vfox: { availability: "ready", version: "1.1.0" },
      installed: { value: [{ Name: "nodejs", Versions: ["24.11.1", "22.21.0"], HasCurrent: true, Current: "24.11.1" }] },
      registry: { value: [] },
      config: { value: [] },
    };
  });

  describe("that adds a tool to a project", () => {
    const open = () => {
      show(shop);
      (bound(projectsPage(), 'id="addTool"', "@click=") as () => void)();
    };
    const submit = () => (bound(view(), "<form", "@submit=") as (event: unknown) => Promise<void>)({ preventDefault: () => {} });

    it("stays where the computer refuses the task, and says why", async () => {
      vi.mocked(api).mockRejectedValue(new ApiError("From another device, only the global scope and the listed projects can be changed.", 400, "scopeNotOffered"));
      open();
      await submit();
      expect(close).not.toHaveBeenCalled();
      expect(drawn(view())).toContain('id="toolProblem" role="alert">From another device');
      expect(showError).not.toHaveBeenCalled();
    });

    it("closes once the computer has taken it, and waits meanwhile", async () => {
      let accept!: (answer: unknown) => void;
      vi.mocked(api).mockImplementation(() => new Promise((resolve) => (accept = resolve)));
      open();
      const sent = submit();
      await vi.waitFor(() => expect(api).toHaveBeenCalled());
      expect(close).not.toHaveBeenCalled();
      expect(bound(view(), 'id="toolOk"', "?disabled=")).toBe(true);
      accept({ id: 1 });
      await sent;
      expect(vi.mocked(api).mock.calls[0]).toEqual([
        "/api/tasks",
        { method: "POST", body: JSON.stringify({ operation: "use", sdk: "nodejs", version: "24.11.1", scope: "project", path: "/work/shop" }) },
      ]);
      expect(close).toHaveBeenCalledTimes(1);
    });
  });

  describe("that adds a folder that the computer suggests", () => {
    const open = () => {
      state.projects = { projects: [], suggestions: ["/work/gone"] };
      state.route = { page: "projects", project: null };
      // The button of the empty page is the only one that adds a project there.
      (bound(projectsPage(), 'type="button" class=', "@click=") as () => void)();
    };
    const add = () => (bound(view(), "data-suggestion=", "@click=") as () => Promise<void>)();

    it("stays where the computer refuses the folder, and says why", async () => {
      vi.mocked(api).mockRejectedValue(new ApiError("The folder /work/gone does not exist.", 400, "noDirectory", { path: "/work/gone" }));
      open();
      await add();
      expect(close).not.toHaveBeenCalled();
      expect(drawn(view())).toContain('id="addProjectProblem" role="alert">The folder /work/gone does not exist.');
      expect(showError).not.toHaveBeenCalled();
    });

    it("is closed by the page that the project opens, once the computer has taken the folder", async () => {
      vi.mocked(api).mockResolvedValue({ projects: [{ ...shop, path: "/work/gone", name: "gone" }], suggestions: [] });
      open();
      await add();
      expect(close).toHaveBeenCalledTimes(1);
      expect(state.projects?.projects.map((project) => project.path)).toEqual(["/work/gone"]);
    });
  });
});
