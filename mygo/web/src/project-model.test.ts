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

import { afterEach, describe, expect, it } from "vitest";
import type { Project, ProjectTool, Projects, Task } from "./api";
import { setLang } from "./i18n";
import {
  defaultProject,
  findProject,
  installableTools,
  isInstallable,
  isMissing,
  namesApart,
  projectsUsing,
  projectState,
  projectsWithTools,
  toolDetail,
  summarize,
  toolInUse,
  toolsInOrder,
  toolTask,
} from "./project-model";
import { LOCAL } from "./scope";

const fine: ProjectTool = { sdk: "java", required: "25.0.1+9-tem", current: "25.0.1+9-tem", plugin: true };
const absent: ProjectTool = { sdk: "golang", required: "1.27.0", plugin: true };
const stranger: ProjectTool = { sdk: "python", required: "3.13.1", plugin: false };
const other: ProjectTool = { sdk: "nodejs", required: "22", plugin: true, candidates: ["22.21.0", "22.20.0"] };

const project = (name: string, tools: ProjectTool[], more: Partial<Project> = {}): Project => ({
  path: "/work/" + name,
  name,
  source: "added",
  loading: false,
  file: true,
  tools,
  missing: tools.filter((tool) => !tool.current).length,
  ...more,
});

const list: Projects = {
  projects: [
    project("done", [fine]),
    project("shop", [fine, absent, stranger, other]),
    project("empty", [], { file: false }),
    project("gone", [], { file: false, error: "the folder is not there" }),
  ],
  suggestions: [],
};

afterEach(() => setLang("en"));

describe("the tools of a project", () => {
  it("are missing when vfox puts no version in effect", () => {
    expect([fine, absent, stranger, other].map(isMissing)).toEqual([false, true, true, true]);
  });
  it("can be installed when no installed version stands for the required one", () => {
    expect([fine, absent, stranger, other].map(isInstallable)).toEqual([false, true, true, false]);
    expect(installableTools(list.projects[1])).toEqual([absent, stranger]);
  });
  it("are not installed when vfox may not be asked for them, and say why", () => {
    // A .vfox.toml may name anything, and vfox takes a version into the paths of its folders (version-fox/vfox#899).
    const path: ProjectTool = { sdk: "gradle", required: "x?/../../../../Documents", plugin: false, refused: "path" };
    const form: ProjectTool = { sdk: "nodejs", required: "20 || 22", plugin: true, refused: "invalid" };
    expect([path, form].map(isInstallable)).toEqual([false, false]);
    expect([path, form].map(isMissing)).toEqual([true, true]);
    expect([path, form].map(toolDetail)).toEqual([
      "Refused: with a path as a name or version, vfox could delete other folders",
      "Refused: vfox takes no such plugin name or version",
    ]);
    expect(installableTools(project("bad", [path, form, absent]))).toEqual([absent]);
    setLang("zh");
    expect(toolDetail(path)).toBe("已拒绝：名称或版本是路径时，vfox 可能删除其他文件夹");
  });
  it("say what is in effect, or what it takes", () => {
    expect([fine, absent, stranger, other].map(toolDetail)).toEqual([
      "Uses 25.0.1+9-tem",
      "Not installed",
      "Plugin not added",
      "Installed: 22.21.0, 22.20.0",
    ]);
    setLang("zh");
    expect(toolDetail(other)).toBe("已装：22.21.0、22.20.0");
    expect(toolDetail(absent)).toBe("未安装");
  });
  // vfox 1.1.1 says what a terminal uses in the place of a version that is missing, and which versions come from files such as .nvmrc.
  it("say what is used instead of a version that is missing, and that one comes from a version file", () => {
    expect(toolDetail({ ...absent, fallback: "20.18.1" })).toBe("Not installed · Terminals use 20.18.1 instead");
    expect(toolDetail({ ...fine, legacy: true })).toBe("Uses 25.0.1+9-tem · From a version file such as .nvmrc");
    setLang("zh");
    expect(toolDetail({ ...absent, fallback: "20.18.1" })).toBe("未安装 · 终端实际使用 20.18.1");
  });
  it("are listed in use with the version in effect, or the one that is required and missing", () => {
    expect(toolInUse(fine)).toEqual({ text: "java 25.0.1+9-tem", missing: false });
    expect(toolInUse(other)).toEqual({ text: "nodejs 22", missing: true });
  });
});

describe("the tools of a row", () => {
  it("name what is missing first, and the first of many, counting the rest", () => {
    expect(toolsInOrder([fine, absent, stranger]).map((tool) => tool.sdk)).toEqual(["golang", "python", "java"]);
    expect(summarize([1, 2, 3, 4])).toEqual({ named: [1, 2, 3, 4], more: 0 });
    expect(summarize([1, 2, 3, 4, 5])).toEqual({ named: [1, 2, 3], more: 2 });
  });
});

describe("the state of a project", () => {
  it("is the first thing that matters of an error, its load, its file and what it misses", () => {
    expect(projectState(list.projects[3])).toEqual({ text: "the folder is not there", error: true });
    expect(projectState(project("new", [], { loading: true }))).toEqual({ text: "Loading…", error: false });
    expect(projectState(list.projects[2])).toEqual({ text: "No .vfox.toml", error: false });
    expect(projectState(list.projects[1])).toEqual({ text: "3 missing", error: true, count: 3, counts: "missing" });
    expect(projectState(list.projects[0])).toEqual({ text: "1 tool", error: false, count: 1, counts: "tools" });
    expect(projectState(project("two", [fine, { ...fine, sdk: "maven" }]))).toEqual({ text: "2 tools", error: false, count: 2, counts: "tools" });
  });
  // The number of what a project misses and the number of the tools that it has are the ones that roll (the desktop's lines do the same,
  // mygo/ui/projects_motion.go), each in a line of its own that says what it counts: the words of an error, of a load and of a missing file
  // are nobody's number. A number rolls only into another of what it counts, which `counts` says (projects.ts keys the counter by it).
  it("has the number that it counts where it says what is missing or how many tools there are, and none in what else it says", () => {
    expect([projectState(list.projects[1]).count, projectState(list.projects[1]).counts]).toEqual([3, "missing"]);
    expect([projectState(project("legacy", [{ ...absent, legacy: true }], { file: false })).count]).toEqual([1]);
    expect([projectState(list.projects[0]).count, projectState(list.projects[0]).counts]).toEqual([1, "tools"]);
    expect([projectState(project("two", [fine, { ...fine, sdk: "maven" }])).count]).toEqual([2]);
    // A project that has a file and no tool says that it has none: 0 tools, which is a count as well.
    expect(projectState(project("empty", [], { file: true }))).toEqual({ text: "0 tools", error: false, count: 0, counts: "tools" });
    for (const none of [list.projects[2], list.projects[3], project("new", [], { loading: true })]) {
      const state = projectState(none);
      expect([state.count, state.counts], state.text).toEqual([undefined, undefined]);
    }
  });
  it("has the number in the words that count it, in either language", () => {
    for (const lang of ["en", "zh"] as const) {
      setLang(lang);
      for (const [one, counted] of [[list.projects[1], 3], [list.projects[0], 1], [project("two", [fine, { ...fine, sdk: "maven" }]), 2]] as const) {
        const { text, count } = projectState(one);
        expect(count).toBe(counted);
        expect(text, lang).toContain(String(count));
      }
    }
  });
  // A folder with a .tool-versions alone has no project file, and what it asks for was said to be none: "No .vfox.toml",
  // while a notice said that one of its versions was missing.
  it("is what version files ask for where there is no .vfox.toml", () => {
    const legacy = project("legacy", [{ ...absent, legacy: true }], { file: false });
    expect(projectState(legacy)).toEqual({ text: "1 missing", error: true, count: 1, counts: "missing" });
    expect(projectsWithTools({ projects: [legacy], suggestions: [] })).toEqual([legacy]);
  });
  it("is in the language of the page", () => {
    setLang("zh");
    expect(projectState(list.projects[1]).text).toBe("缺 3 个版本");
    expect(projectState(list.projects[0]).text).toBe("1 个工具");
  });
});

describe("the projects", () => {
  it("that ask for versions are in use", () => {
    expect(projectsWithTools(list).map((p) => p.name)).toEqual(["done", "shop"]);
  });
  it("name those that use a version", () => {
    expect(projectsUsing(list, "java", "25.0.1+9-tem")).toEqual(["done", "shop"]);
    expect(projectsUsing(list, "nodejs", "22.21.0")).toEqual([]);
    expect(projectsUsing(null, "java", "25.0.1+9-tem")).toEqual([]);
  });
  it("are found by their folder", () => {
    expect(findProject(list, "/work/shop")?.name).toBe("shop");
    expect(findProject(list, "/work/none")).toBeUndefined();
    expect(findProject(list, null)).toBeUndefined();
  });
  it("show the first that misses a version beside the list, else the first", () => {
    expect(defaultProject(list)?.name).toBe("shop");
    expect(defaultProject({ projects: [list.projects[0], list.projects[2]], suggestions: [] })?.name).toBe("done");
    expect(defaultProject(null)).toBeUndefined();
  });
});

describe("toolTask", () => {
  const task = (more: Partial<Task>): Task => ({
    id: 1,
    status: "running",
    operation: "install",
    sdk: "golang",
    version: "1.27.0",
    progress: null,
    errorMessage: "",
    commandLine: "",
    droppedLines: 0,
    hasFullLog: false,
    log: [],
    ...more,
  });

  it("is the task that installs the required version", () => {
    expect(toolTask([task({})], LOCAL, absent, "/work/app")).toBeDefined();
    expect(toolTask([task({ operation: "installUse", status: "queued" })], LOCAL, absent, "/work/app")).toBeDefined();
  });
  it("is the task that uses one of the candidates in the project", () => {
    const use = task({ operation: "use", sdk: "nodejs", version: "22.20.0", path: "/work/app" });
    expect(toolTask([use], LOCAL, other, "/work/app")).toBe(use);
    expect(toolTask([use], LOCAL, other, "/work/web")).toBeUndefined();
    expect(toolTask([task({ operation: "use", sdk: "nodejs", version: "20.0.0", path: "/work/app" })], LOCAL, other, "/work/app")).toBeUndefined();
  });
  it("is the task that removes the tool from the project", () => {
    const unuse = task({ operation: "unuse", sdk: "nodejs", version: "", path: "/work/app" });
    expect(toolTask([unuse], LOCAL, other, "/work/app")).toBe(unuse);
    expect(toolTask([unuse], LOCAL, other, "/work/web")).toBeUndefined();
  });
  it("is of the environment, goes on and is of the tool", () => {
    expect(toolTask([task({ environment: "container:abc" })], LOCAL, absent, "/work/app")).toBeUndefined();
    expect(toolTask([task({ environment: "container:abc" })], "container:abc", absent, "/work/app")).toBeDefined();
    expect(toolTask([task({ status: "succeeded" })], LOCAL, absent, "/work/app")).toBeUndefined();
    expect(toolTask([task({ sdk: "java" })], LOCAL, absent, "/work/app")).toBeUndefined();
    expect(toolTask([task({ operation: "uninstall" })], LOCAL, absent, "/work/app")).toBeUndefined();
  });
});

describe("the names that tell the projects of a list apart", () => {
  const at = (...paths: string[]) => namesApart(paths.map((path) => ({ path, name: path.replace(/[/\\]+$/, "").split(/[/\\]/).pop()! })));

  it("are the names of the projects, in their order, where no two have the same", () => {
    expect(at("/work/app", "/work/web", "/home/me/docs")).toEqual(["app", "web", "docs"]);
    expect(at()).toEqual([]);
  });

  it("have the folder that holds each of two projects of one name after it", () => {
    expect(at("/home/a/app", "/home/b/app", "/home/a/web")).toEqual(["app · a", "app · b", "web"]);
  });

  it("have as many folders as it takes to make the names differ, and no more", () => {
    expect(at("/x/a/app", "/y/a/app", "/z/b/app")).toEqual(["app · x/a", "app · y/a", "app · z/b"]);
    // The first folder tells these apart already, so that the second is not said.
    expect(at("/home/a/app", "/home/b/app", "/srv/c/app")).toEqual(["app · a", "app · b", "app · c"]);
  });

  it("have a project that is not held by a folder as it is, where the folder of the other is enough to tell them apart", () => {
    expect(at("/app", "/a/app")).toEqual(["app", "app · a"]);
  });

  it("have the whole of the folders where none fewer tell the projects apart, as the drives of a computer with Windows are", () => {
    expect(at("C:\\work\\app", "D:\\work\\app")).toEqual(["app · C:/work", "app · D:/work"]);
    // One path that ends the other's: the longer is the one with more folders.
    expect(at("/a/app", "/x/a/app")).toEqual(["app · a", "app · x/a"]);
  });

  it("tell each set of projects of one name apart on its own", () => {
    expect(at("/p/a/app", "/p/b/app", "/q/a/web", "/q/b/web", "/q/docs")).toEqual(["app · a", "app · b", "web · a", "web · b", "docs"]);
  });

  it("ignore a separator at the end of a folder", () => {
    expect(at("/home/a/app/", "/home/b/app/")).toEqual(["app · a", "app · b"]);
  });
});
