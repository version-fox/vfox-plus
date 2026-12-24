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
import { api, ApiError, confirmDlg, copyText, showError, snack, type Project } from "./api";
import { Counters, numbersIn, placesOf, rolls, spokenOf } from "./count-fake";
import { loadTasks, reloadProjects } from "./data";
import { allBound, bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { openMenu, openSheet, type MenuItem, type Sheet } from "./overlay";
import { takeDrop } from "./project-motion";
import { projectsPage } from "./projects";
import { forgetRows } from "./row-memory";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), confirmDlg: vi.fn(), copyText: vi.fn(async () => {}), showError: vi.fn(), snack: vi.fn() }));
vi.mock("./data", async (original) => ({
  ...(await original<typeof import("./data")>()),
  reloadProjects: vi.fn(async () => state.projects),
  loadProjects: vi.fn(async () => {}),
  loadTasks: vi.fn(async () => state.tasks),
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
  // What the lists drew before this test is no row that leaves.
  forgetRows();
});

afterEach(() => {
  vi.unstubAllGlobals();
  setLang("en");
});

describe("a tool that a version file such as .nvmrc asks for", () => {
  it("is not offered to be removed from the project, whose .vfox.toml does not have it", () => {
    const tools = [
      { sdk: "nodejs", required: "20", plugin: true, current: "20.18.1", legacy: true },
      { sdk: "java", required: "21", plugin: true, current: "21" },
    ];
    show({ ...broken, error: undefined, file: true, tools, missing: 0 } as Project);
    const page = drawn(projectsPage());
    expect(page).not.toContain("data-tool-menu=nodejs");
    expect(page).toContain("data-tool-menu=java");
    expect(page).toContain("From a version file such as .nvmrc");
  });
});

// A tool that a task worked on had only a spinner and a percentage: no word of what it did, and no way to cancel it.
describe("a tool that a task works on", () => {
  const waiting = { ...broken, error: undefined, file: true, tools: [{ sdk: "nodejs", required: "22", plugin: true }], missing: 1 } as Project;
  const task = (status: "queued" | "running", progress: number | null = null) =>
    ({ id: 5, status, operation: "install", sdk: "nodejs", version: "22", progress, environment: "local" }) as never;

  beforeEach(() => vi.mocked(api).mockReset().mockResolvedValue({}));
  afterEach(() => (state.tasks = []));

  it("shows how far it is, with the button that cancels the task", () => {
    state.tasks = [task("running", 0.45)];
    show(waiting);
    const page = drawn(projectsPage());
    expect(page).toContain('role="progressbar"');
    expect(page).toContain("Downloading 45%");
    (bound(projectsPage(), "data-cancel-tool=", "@click=") as () => void)();
    expect(api).toHaveBeenCalledWith("/api/tasks/5/cancel", { method: "POST" });
  });

  it("says that it waits where the task is queued", () => {
    state.tasks = [task("queued")];
    show(waiting);
    expect(drawn(projectsPage())).toContain("Queued");
  });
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

    // The dialog said that there are no versions while the installed ones were still being read.
    it("waits while the installed versions are read, and says nothing of there being none", () => {
      state.inventory = null;
      open();
      expect(drawn(view())).toContain('role="progressbar"');
      expect(drawn(view())).not.toContain("No versions installed yet.");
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

// Removing a tool from a project had no way back.
describe("removing a tool from a project", () => {
  const project = (tool: object) => ({ ...broken, error: undefined, file: true, tools: [tool], missing: 0 }) as Project;
  const removeEntry = () => {
    (allBound(projectsPage(), "data-tool-menu=", "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    return (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[])[0];
  };

  beforeEach(() => {
    vi.mocked(api).mockReset().mockResolvedValue({ id: 3 });
    vi.mocked(snack).mockReset();
    vi.mocked(confirmDlg).mockReset();
    state.tasks = [];
  });

  it("is done at once, with Undo that has the project use the version again", async () => {
    show(project({ sdk: "java", required: "21", plugin: true, current: "21" }));
    removeEntry().onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    expect(confirmDlg).not.toHaveBeenCalled();
    const [message, , undo] = vi.mocked(snack).mock.lastCall!;
    expect(message).toBe("Removed java from shop");
    vi.mocked(api).mockClear();
    undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "use", sdk: "java", version: "21", scope: "project", path: "/work/shop" }) }));
    // The files of the projects are read anew first, which change by hand, too.
    expect(reloadProjects).toHaveBeenCalled();
  });

  /** Removes java from the project, and presses Undo once the project has what `now` says of the tool. */
  async function undone(now: object) {
    show(project({ sdk: "java", required: "21", plugin: true, current: "21" }));
    removeEntry().onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    vi.mocked(reloadProjects).mockImplementationOnce(async () => (show(project({ sdk: "java", plugin: true, ...now })), state.projects));
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    undo!();
  }

  // Undo wrote the version of before over the one that was written into the project elsewhere meanwhile.
  it("is not undone where another version was written into the project meanwhile", async () => {
    await undone({ required: "17", current: "17" });
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Not undone: it was changed since"));
    expect(api).not.toHaveBeenCalledWith("/api/tasks", expect.objectContaining({ method: "POST" }));
  });

  it("is not undone where the project's unlink option changed meanwhile", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 3 }).mockResolvedValueOnce({
      id: 3, taken: "17", takenUnlink: true, takenReady: true, takenKnown: true,
    });
    show(project({ sdk: "java", required: "21", plugin: true, current: "21" }));
    removeEntry().onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    show(project({ sdk: "java", required: "17", unlink: false, plugin: true, current: "17" }));
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Not undone: it was changed since"));
    expect(api).not.toHaveBeenCalledWith("/api/tasks", expect.objectContaining({ method: "POST" }));
  });

  // A terminal wrote another version into the project file before the task ran, while the page still showed the old one:
  // the task took the new one, and Undo has the project use that again.
  it("has the project use what the computer had when the task removed the tool", async () => {
    vi.mocked(api).mockReset().mockResolvedValueOnce({ id: 3, takenReady: false }).mockResolvedValueOnce({
      id: 3, taken: "17", takenUnlink: true, takenReady: true, takenKnown: true,
    });
    show(project({ sdk: "java", required: "21", plugin: true, current: "21" }));
    removeEntry().onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    show({ ...state.projects!.projects[0], tools: [] });
    undo!();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", { method: "POST", body: JSON.stringify({ operation: "use", sdk: "java", version: "17", scope: "project", path: "/work/shop", unlink: true }) }));
    expect(vi.mocked(api).mock.calls.some(([, options]) => String(JSON.stringify(options?.body) ?? "").includes('"version":"21"'))).toBe(false);
  });

  // The tool was taken out on the page, and a terminal wrote another version of it into the file, which the page has not read: it
  // still shows the project without the tool. Undo asks the computer to read the folder again, and does not go by what the page shows.
  it("is not undone where a terminal wrote another version into the file, which the page has not read", async () => {
    const real = await vi.importActual<typeof import("./data")>("./data");
    show(project({ sdk: "java", required: "21", plugin: true, current: "21" }));
    removeEntry().onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    const [shown] = state.projects!.projects;
    const computer = { projects: [{ ...shown, tools: [{ sdk: "java", required: "17", plugin: true, current: "17" }] }], suggestions: [] };
    show({ ...shown, tools: [] });
    vi.mocked(api).mockReset().mockImplementation(async (path) => (path === "/api/projects?refresh=true" ? computer : []));
    vi.mocked(reloadProjects).mockImplementationOnce(real.reloadProjects);
    vi.mocked(snack).mockClear();
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Not undone: it was changed since"));
    expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual(["/api/tasks/3?wait=taken", "/api/projects?refresh=true", "/api/groups"]);
  });

  // What a version file such as .nvmrc asks for is none of the project file, which the removal left without the tool.
  it("is undone where only a version file asks for the tool afterwards", async () => {
    await undone({ required: "17", current: "17", legacy: true });
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/tasks", expect.objectContaining({ method: "POST" })));
  });

  // The computer could not be asked, or had not read the folder again, and Undo had the project use the version all the same.
  it("is not undone where the project cannot be read anew", async () => {
    show(project({ sdk: "java", required: "21", plugin: true, current: "21" }));
    removeEntry().onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    const without = { ...state.projects!.projects[0], tools: [] };
    for (const fail of [
      () => vi.mocked(loadTasks).mockResolvedValueOnce(null),
      () => vi.mocked(reloadProjects).mockResolvedValueOnce(null),
      () => vi.mocked(reloadProjects).mockResolvedValueOnce({ projects: [{ ...without, loading: true }], suggestions: [] }),
      () => vi.mocked(reloadProjects).mockResolvedValueOnce({ projects: [{ ...without, error: ".vfox.toml: toml: line 2" }], suggestions: [] }),
    ]) {
      fail();
      vi.mocked(api).mockClear();
      vi.mocked(snack).mockClear();
      undo!();
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Could not check it, so it was not undone."));
      expect(api).not.toHaveBeenCalledWith("/api/tasks", expect.objectContaining({ method: "POST" }));
    }
  });

  // Another version chosen for the project, whose task waits, was written over by Undo, which queued the old one after it.
  it("is not undone where the use of another version waits to be written", async () => {
    show(project({ sdk: "java", required: "21", plugin: true, current: "21" }));
    removeEntry().onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    state.tasks = [{ id: 9, status: "queued", operation: "use", sdk: "java", version: "17", path: "/work/shop", environment: "local" }] as typeof state.tasks;
    vi.mocked(api).mockClear();
    vi.mocked(snack).mockClear();
    undo!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Not undone: it was changed since"));
    expect(api).not.toHaveBeenCalledWith("/api/tasks", expect.objectContaining({ method: "POST" }));
    state.tasks = [];
  });

  // A tool taken out again, which waits, left the file as Undo wanted it, and Undo wrote the tool back after it.
  it("is not undone where the tool was changed since, which may wait or have run", async () => {
    show(project({ sdk: "java", required: "21", plugin: true, current: "21" }));
    removeEntry().onclick!();
    await vi.waitFor(() => expect(snack).toHaveBeenCalled());
    const [, , undo] = vi.mocked(snack).mock.lastCall!;
    for (const since of [
      { id: 4, status: "queued", operation: "unuse", sdk: "java", version: "", path: "/work/shop", environment: "local" },
      { id: 5, status: "queued", operation: "uninstall", sdk: "java", version: "21", environment: "local" },
      { id: 6, status: "queued", operation: "removePlugin", sdk: "java", version: "", environment: "local" },
    ]) {
      state.tasks = [since] as typeof state.tasks;
      vi.mocked(api).mockClear();
      vi.mocked(snack).mockClear();
      undo!();
      await vi.waitFor(() => expect(snack).toHaveBeenCalledWith("Not undone: it was changed since"));
      expect(api).not.toHaveBeenCalledWith("/api/tasks", expect.objectContaining({ method: "POST" }));
    }
    state.tasks = [];
  });

  it("asks first where the version is not installed, which could not be put back", async () => {
    vi.mocked(confirmDlg).mockResolvedValue(false);
    show(project({ sdk: "java", required: "21", plugin: true }));
    removeEntry().onclick!();
    await vi.waitFor(() => expect(confirmDlg).toHaveBeenCalled());
    expect(api).not.toHaveBeenCalled();
  });
});

// Removing a project, or a version, left the focus on the body: the next Tab started from the top of the page.
describe("the focus once a project is removed", () => {
  it("goes to the row beside the one that is gone", async () => {
    const other = { ...broken, path: "/work/web", name: "web", error: undefined, file: true } as Project;
    state.projects = { projects: [{ ...broken, error: undefined, file: true }, other], suggestions: [] };
    state.route = { page: "projects", project: "/work/shop" };
    const row = { focus: vi.fn() };
    const asked: string[] = [];
    const body = {};
    vi.stubGlobal("document", { querySelector: (selector: string) => (asked.push(selector), row), activeElement: body, body });
    vi.mocked(api).mockReset().mockResolvedValue({ projects: [other], suggestions: [] });
    (allBound(projectsPage(), 'id="projectMenu"', "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    const remove = (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[]).find((item) => item.id === "remove")!;
    remove.onclick!();
    await vi.waitFor(() => expect(row.focus).toHaveBeenCalled());
    expect(asked).toContain('#projectList [data-project="/work/web"] .rowopen');
  });
});

// Removing a project is a request that takes a moment, after which the focus was taken from what the person had gone to.
describe("the focus that the person moved while a project was removed", () => {
  it("stays where it is", async () => {
    const other = { ...broken, path: "/work/web", name: "web", error: undefined, file: true } as Project;
    state.projects = { projects: [{ ...broken, error: undefined, file: true }, other], suggestions: [] };
    state.route = { page: "projects", project: "/work/shop" };
    const row = { focus: vi.fn() };
    vi.stubGlobal("document", { querySelector: () => row, activeElement: {}, body: {} });
    vi.mocked(api).mockReset().mockResolvedValue({ projects: [other], suggestions: [] });
    (allBound(projectsPage(), 'id="projectMenu"', "@click=")[0] as (event: unknown) => void)({ currentTarget: {} });
    const remove = (vi.mocked(openMenu).mock.lastCall![1] as MenuItem[]).find((item) => item.id === "remove")!;
    remove.onclick!();
    await vi.waitFor(() => expect(api).toHaveBeenCalled());
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(row.focus).not.toHaveBeenCalled();
  });
});

// A long path filled five lines of a phone.
describe("the path of a project in its details", () => {
  it("is one line whose middle gives way, with the button that copies it", () => {
    show({ ...broken, path: "/home/someone/work/clients/acme/services/shop", error: undefined, file: true } as Project);
    const page = drawn(projectsPage());
    expect(page).toContain('<span class="pathhead">/home/someone/work/clients/acme/services/</span><span class="pathtail">shop</span>');
    (bound(projectsPage(), 'id="copyProjectPath"', "@click=") as () => void)();
    expect(copyText).toHaveBeenCalledWith("/home/someone/work/clients/acme/services/shop");
  });
});

// A folder with a .tool-versions alone has no project file: what it asks for was hidden behind "No .vfox.toml yet".
describe("a project with version files alone", () => {
  it("lists what they ask for", () => {
    show({ ...broken, error: undefined, tools: [{ sdk: "nodejs", required: "20.18.1", fallback: "24.11.1", legacy: true, plugin: true }] } as Project);
    const page = drawn(projectsPage());
    expect(page).toContain("data-tool=nodejs");
    expect(page).not.toContain("No .vfox.toml yet");
  });
});

// The projects are awake when they are touched (project-motion.ts, docs/en/dev/design-system.md#awake-on-touch): their rows are alive, the row
// of a project that misses tools says so for its tile to shake, the rows come and go on the springs of the lists, a folder that is added
// drops from the button that added it, and the version of a tool rolls to the one that replaces it.
describe("the motion of the page of the projects", () => {
  const timers: (() => void)[] = [];
  const tool = (sdk: string, extra: object = {}) => ({ sdk, required: "22.21.0", plugin: true, ...extra });
  const named = (name: string, tools: object[] = []) => ({ path: "/work/" + name, name, source: "added", loading: false, file: true, tools, missing: 0 }) as Project;
  const projects = (...list: Project[]) => (state.projects = { projects: list, suggestions: [] });
  const list = () => drawn(projectsPage()).replace(/\s+/g, " ");

  beforeEach(() => {
    timers.length = 0;
    vi.stubGlobal("window", { setTimeout: (run: () => void) => timers.push(run), clearTimeout: () => {} });
    // A page that opens from the element that was pressed asks what an element is.
    vi.stubGlobal("Element", class {});
    state.route = { page: "projects", project: null };
  });

  it("has the rows alive, and says of the row of a project that misses tools that it does, for its tile to shake", () => {
    projects(named("app", [tool("nodejs")]), named("web", [tool("java", { current: "21" })]));
    const page = list();
    expect(page).toContain("data-container data-living data-missing=true data-project=/work/app>");
    expect(page).toContain("data-container data-living data-missing= data-project=/work/web>");
  });

  it("has a project that is added after the list was shown grow in as a row that arrives, and one that goes fold away", () => {
    projects(named("app"), named("web"));
    expect(list()).not.toMatch(/arriving|leaving/);
    projects(named("app"), named("web"), named("docs"));
    expect(list()).toMatch(/class=nrow arriving \?inert=false aria-hidden=><div class="nclip"><div class=item linkrow data-container data-living data-missing= data-project=\/work\/docs>/);
    projects(named("app"), named("docs"));
    expect(list()).toMatch(/class=nrow leaving \?inert=true aria-hidden=true><div class="nclip"><div class=item linkrow data-container data-living data-missing= data-project=\/work\/web>/);
    // It is kept for as long as it folds away, and is gone then.
    expect(timers).toHaveLength(1);
    timers[0]();
    expect(list()).not.toContain("data-project=/work/web");
  });

  it("has every row in its place at once for a person who asks for less motion", () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    projects(named("app"), named("web"));
    list();
    projects(named("app"), named("web"), named("docs"));
    expect(list()).not.toMatch(/arriving|leaving/);
    projects(named("app"));
    expect(list()).not.toMatch(/arriving|leaving/);
    expect(timers).toHaveLength(0);
  });

  it("remembers where the button of a suggested folder was pressed, for the project that it adds to drop from", async () => {
    vi.mocked(api).mockReset().mockResolvedValue({ projects: [named("app"), named("docs")], suggestions: [] });
    state.projects = { projects: [named("app")], suggestions: ["/work/docs"] };
    const button = { getBoundingClientRect: () => ({ left: 500, top: 400, width: 80, height: 40 }) };
    (bound(projectsPage(), "data-suggestion=", "@click=") as (event: unknown) => void)({ currentTarget: button });
    await vi.waitFor(() => expect(api).toHaveBeenCalledTimes(1));
    expect(takeDrop("project:/work/docs")).toEqual({ left: 500, top: 400, width: 80, height: 40 });
    // The place is taken once, and a press that says nothing of its button leaves none.
    expect(takeDrop("project:/work/docs")).toBeNull();
    state.projects = { projects: [named("app")], suggestions: ["/work/web"] };
    (bound(projectsPage(), "data-suggestion=", "@click=") as () => void)();
    expect(takeDrop("project:/work/web")).toBeNull();
  });

  it("has the suggestions alive as well: their tiles breathe, and the button is where the project that it adds comes from", () => {
    state.projects = { projects: [named("app")], suggestions: ["/work/docs"] };
    expect(list()).toContain('<div class="item suggestion" data-living>');
  });

  it("shows the version of a tool in an element that rolls it to the one that replaces it", () => {
    projects(named("app", [tool("nodejs", { current: "22.21.0" })]));
    state.route = { page: "projects", project: "/work/app" };
    expect(list()).toMatch(/<b><code>nodejs<\/code> <span class="ver" 22\.21\.0><\/span><\/b>/);
  });
});

// The number of what a project misses, in its row, says its words whole for assistive technology (in the row, as the label of its button and its title
// say them), and rolls among the words as the project comes to miss more or less, as the chip of the desktop's row does (mygo/ui/projects_motion.go).
// The page has no DOM here: the template is read, and the counters are those of motion.ts on fake elements that the test keeps, one for each row, as
// lit-html keeps the nodes of a template that it renders again.
describe("the count of what a project misses", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  /** A project that asks for `tools` and lacks `lacking` of them. */
  const asking = (name: string, tools: number, lacking: number): Project =>
    ({
      path: "/work/" + name,
      name,
      source: "added",
      loading: false,
      file: true,
      missing: lacking,
      tools: Array.from({ length: tools }, (_, at) => ({ sdk: "tool" + at, required: "1", plugin: true, ...(at < lacking ? {} : { current: "1" }) })),
    }) as Project;
  const listed = (...projects: Project[]) => {
    state.projects = { projects, suggestions: [] };
    state.route = { page: "projects", project: null };
  };

  beforeEach(() => {
    vi.useFakeTimers();
    frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    counters = new Counters();
  });

  afterEach(() => {
    // A row that goes is kept for the fold that takes it away, which has a timer of its own (row-memory.ts): that is no count.
    forgetRows();
    vi.runOnlyPendingTimers();
    // Nothing runs at rest, whatever rolled.
    expect(frames, "frames asked for").not.toHaveBeenCalled();
    expect(vi.getTimerCount(), "timers left running").toBe(0);
    vi.useRealTimers();
    state.projects = null;
  });

  it("says its words whole in the line of the row, in a text that is not seen, and in the label and the title that the row has, and has the number rolled among the words that are seen", () => {
    listed(asking("shop", 3, 3));
    const shown = drawn(projectsPage());
    expect(shown).toContain('<span class="countspoken">3 missing</span><span aria-hidden="true"><span class="countnum" 3></span> missing</span>');
    expect(shown).toContain("aria-label=shop, /work/shop, 3 missing");
    expect(shown).toContain("title=3 missing>");
    expect(numbersIn(projectsPage())).toEqual(["3"]);
  });

  it("says them in the language of the page, with the number where it puts it", () => {
    listed(asking("shop", 3, 3));
    setLang("zh");
    const shown = drawn(projectsPage());
    expect(shown).toContain('<span class="countspoken">缺 3 个版本</span><span aria-hidden="true">缺 <span class="countnum" 3></span> 个版本</span>');
    expect(shown).toContain("aria-label=shop, /work/shop, 缺 3 个版本");
  });

  it("has no counter in a line that does not count what is missing: the tools that a project has, an error, a project that is read, and one with no file", () => {
    listed(
      asking("fine", 2, 0),
      { ...broken, name: "broken" } as Project,
      { ...asking("loading", 0, 0), loading: true, file: false } as Project,
      { ...asking("bare", 0, 0), file: false } as Project,
    );
    const shown = drawn(projectsPage());
    expect(numbersIn(projectsPage())).toEqual([]);
    expect(shown).toContain("2 tools");
    expect(shown).not.toContain("countspoken");
  });

  it("rolls the number of the row that comes to miss less, and leaves the number of the other rows where it is", () => {
    listed(asking("shop", 3, 3), asking("api", 2, 2));
    const [shop, api] = counters.draw(projectsPage());
    expect([spokenOf(shop), spokenOf(api)]).toEqual(["3", "2"]);
    expect([rolls(shop), rolls(api)]).toEqual([false, false]);
    listed(asking("shop", 3, 2), asking("api", 2, 2));
    const [next, other] = counters.draw(projectsPage());
    expect([next, other]).toEqual([shop, api]);
    expect(drawn(projectsPage())).toContain('<span class="countspoken">2 missing</span>');
    expect(spokenOf(shop)).toBe("2");
    expect(placesOf(shop)).toEqual([{ digit: "2", rolling: true, going: "3" }]);
    expect(rolls(api)).toBe(false);
    expect(api.animations).toHaveLength(0);
  });

  it("rolls it up as the project comes to miss more", () => {
    listed(asking("shop", 3, 1));
    const [host] = counters.draw(projectsPage());
    listed(asking("shop", 3, 3));
    counters.draw(projectsPage());
    expect(placesOf(host)).toEqual([{ digit: "3", rolling: true, going: "1" }]);
  });

  it("comes in with no roll where the project that was right comes to miss a version, and goes where it is put right", () => {
    listed(asking("shop", 3, 0));
    expect(counters.draw(projectsPage())).toHaveLength(0);
    listed(asking("shop", 3, 1));
    const [host] = counters.draw(projectsPage());
    expect(spokenOf(host)).toBe("1");
    expect(placesOf(host)).toEqual([{ digit: "1", rolling: false, going: "" }]);
    expect(host.animations).toHaveLength(0);
    listed(asking("shop", 3, 0));
    expect(counters.draw(projectsPage())).toHaveLength(0);
    expect(drawn(projectsPage())).toContain("3 tools");
  });

  it("plays nothing where the page is drawn again with the same number", () => {
    listed(asking("shop", 3, 2));
    const [host] = counters.draw(projectsPage());
    counters.draw(projectsPage());
    counters.draw(projectsPage());
    expect(host.animations).toHaveLength(0);
    expect(rolls(host)).toBe(false);
  });

  it("is the new number at once for a person who asks for less motion", () => {
    // What the person asks for is the less motion, and not the wide window that has the details beside the list.
    vi.stubGlobal("matchMedia", (query: string) => ({ matches: query.includes("prefers-reduced-motion") }));
    listed(asking("shop", 3, 3));
    const [host] = counters.draw(projectsPage());
    listed(asking("shop", 3, 2));
    counters.draw(projectsPage());
    expect(spokenOf(host)).toBe("2");
    expect(placesOf(host)).toEqual([{ digit: "2", rolling: false, going: "" }]);
    expect(host.animations).toHaveLength(0);
  });
});
