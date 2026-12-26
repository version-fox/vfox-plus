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

import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { eventEnvironment, LOCAL, scopedPath } from "./scope";

const box = "container:0123456789ab";
const under = "/api/environments/container%3A0123456789ab";

describe("scopedPath", () => {
  it("asks the routes of the computer for the computer", () => {
    expect(scopedPath("/api/inventory", "GET", LOCAL)).toBe("/api/inventory");
    expect(scopedPath("/api/sdks/java/versions?search=tem", "GET", LOCAL)).toBe("/api/sdks/java/versions?search=tem");
  });
  it("asks the routes of an environment for its vfox", () => {
    for (const path of ["/api/inventory", "/api/doctor", "/api/settings", "/api/config?key=proxy.url", "/api/sdks/java/profile"]) {
      expect(scopedPath(path, "GET", box)).toBe(under + path.slice(4));
    }
    expect(scopedPath("/api/tasks", "POST", box)).toBe(under + "/tasks");
    expect(scopedPath("/api/plugins", "POST", box)).toBe(under + "/plugins");
    expect(scopedPath("/api/inventory", "GET", "wsl:Ubuntu 24.04")).toBe("/api/environments/wsl%3AUbuntu%2024.04/inventory");
  });
  it("asks the projects of the environment that is shown", () => {
    expect(scopedPath("/api/projects", "GET", LOCAL)).toBe("/api/projects");
    expect(scopedPath("/api/projects", "GET", box)).toBe(under + "/projects");
    expect(scopedPath("/api/projects", "POST", box)).toBe(under + "/projects");
    expect(scopedPath("/api/projects?path=%2Fwork%2Fapp", "DELETE", box)).toBe(under + "/projects?path=%2Fwork%2Fapp");
    expect(scopedPath("/api/projects/install", "POST", box)).toBe(under + "/projects/install");
    expect(scopedPath("/api/sdks/java/detect", "GET", box)).toBe(under + "/sdks/java/detect");
  });
  it("asks the shells and the SDKs of the system of the environment that is shown", () => {
    expect(scopedPath("/api/shells", "GET", box)).toBe(under + "/shells");
    expect(scopedPath("/api/system?refresh=true", "GET", box)).toBe(under + "/system?refresh=true");
    expect(scopedPath("/api/shells", "GET", LOCAL)).toBe("/api/shells");
  });
  it("asks the groups of the environment that is shown, for the versions that they hold as for the others, as the undo of a change puts them back", () => {
    for (const route of ["/api/groups", "/api/groups/use", "/api/groups/versions"]) {
      expect(scopedPath(route, "PUT", LOCAL), route).toBe(route);
      expect(scopedPath(route, "PUT", box), route).toBe(under + route.slice("/api".length));
    }
  });
  it("asks the notices of the environment that is shown", () => {
    expect(scopedPath("/api/notices", "GET", LOCAL)).toBe("/api/notices");
    expect(scopedPath("/api/notices", "GET", box)).toBe(under + "/notices");
    expect(scopedPath("/api/notices", "POST", box)).toBe(under + "/notices");
    expect(scopedPath("/api/notices", "POST", "wsl:Ubuntu 24.04")).toBe("/api/environments/wsl%3AUbuntu%2024.04/notices");
  });
  it("installs vfox in the environment that is shown", () => {
    expect(scopedPath("/api/vfox/installer", "GET", LOCAL)).toBe("/api/vfox/installer");
    expect(scopedPath("/api/vfox/installer?refresh=true", "GET", box)).toBe(under + "/vfox/installer?refresh=true");
    expect(scopedPath("/api/vfox/installer", "POST", box)).toBe(under + "/vfox/installer");
  });
  it("asks the scene of the environment that is shown, and the colours of the computer", () => {
    expect(scopedPath("/api/scene", "GET", LOCAL)).toBe("/api/scene");
    expect(scopedPath("/api/scene", "GET", box)).toBe(under + "/scene");
    expect(scopedPath("/api/theme", "GET", box)).toBe("/api/theme");
  });
  it("lists the tasks of every environment, whatever is shown", () => {
    for (const environment of [LOCAL, box]) {
      expect(scopedPath("/api/tasks", "GET", environment)).toBe("/api/tasks?environment=all");
      expect(scopedPath("/api/tasks/finished", "DELETE", environment)).toBe("/api/tasks/finished?environment=all");
      expect(scopedPath("/api/tasks/finished/restore", "POST", environment)).toBe("/api/tasks/finished/restore?environment=all");
    }
  });
  // A call that the list of the page lacked went to the computer instead of the environment, and ignored a finding or read the
  // folder of the versions there; the routes are those that the computer registers, so that a new one cannot be forgotten.
  it("asks the environment for every call that the computer serves for each environment", () => {
    const server = readFileSync(new URL("../../pair/environments.go", import.meta.url), "utf8");
    const served = [...server.matchAll(/environment\.HandleFunc\("(\/api\/[^"]*)"/g)].map((match) => match[1]);
    expect(served).toEqual(expect.arrayContaining(["/api/doctor/ignore", "/api/storage", "/api/sdks/", "/api/tasks/"]));
    // "/api/" is the answer to what no environment has, and the routes of one task are asked of the computer, which finds it
    // in any of them.
    for (const route of served.filter((route) => route !== "/api/" && route !== "/api/tasks/")) {
      const path = route.endsWith("/") ? route + "java/path" : route;
      expect(scopedPath(path, "POST", box), path).toBe(under + path.slice("/api".length));
    }
  });
  it("leaves the computer's own calls", () => {
    for (const path of ["/api/tasks/7", "/api/tasks/7/cancel", "/api/web", "/api/web/pairing", "/api/quit", "/api/events", "/api/environments"]) {
      expect(scopedPath(path, "POST", box)).toBe(path);
    }
  });
});

describe("eventEnvironment", () => {
  it("is the environment that the data names, and the computer without one", () => {
    expect(eventEnvironment('{"environment":"wsl:Ubuntu"}')).toBe("wsl:Ubuntu");
    expect(eventEnvironment("{}")).toBe(LOCAL);
    expect(eventEnvironment("")).toBe(LOCAL);
  });
});
