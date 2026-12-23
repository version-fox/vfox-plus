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
import { drawn } from "./fake-page";
import { api, ApiError, type Plan } from "./api";
import { applyPlan, forgetPicked, parsePlanLines, pickedPlugins, planBody, previewPlan, togglePick, USE_GLOBAL, USE_NOWHERE, USE_PROJECT, withScope } from "./plan";
import { state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn(), snack: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn() }));

const plan = (extra: Partial<Plan> = {}): Plan => ({ plugins: [], versions: [], uses: [], env: [], conflicts: [], problems: [], commands: [], ...extra });

describe("the entries of the plan", () => {
  it("are a plugin on each line or several on one, with a version after @, and leave out blank lines and comments", () => {
    expect(parsePlanLines("nodejs@22\n\n# no\njava@21, python  go@1.23\nmaven")).toEqual([
      { sdk: "nodejs", version: "22" },
      { sdk: "java", version: "21" },
      { sdk: "python" },
      { sdk: "go", version: "1.23" },
      { sdk: "maven" },
    ]);
    expect(parsePlanLines("@1 , ")).toEqual([]);
  });

  it("are used where the choice says, and only a plugin with a version is used", () => {
    const entries = parsePlanLines("nodejs@22 maven");
    expect(withScope(entries, USE_NOWHERE)).toEqual(entries);
    expect(withScope(entries, USE_GLOBAL)).toEqual([{ sdk: "nodejs", version: "22", scope: "global" }, { sdk: "maven" }]);
    expect(withScope(entries, USE_PROJECT + "/work/app")[0]).toEqual({ sdk: "nodejs", version: "22", scope: "project", project: "/work/app" });
  });

  it("are picked in the registry, once each, and forgotten", () => {
    forgetPicked();
    togglePick("nodejs");
    togglePick("java");
    togglePick("nodejs");
    expect(pickedPlugins()).toEqual(["java"]);
    forgetPicked();
    expect(pickedPlugins()).toEqual([]);
  });
});

describe("the plan that the computer works out", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
  });

  it("is asked for the entries, and runs nothing", async () => {
    vi.mocked(api).mockResolvedValue(plan());
    await previewPlan([{ sdk: "nodejs", version: "22" }]);
    expect(api).toHaveBeenCalledWith("/api/plan", { method: "POST", body: JSON.stringify({ entries: [{ sdk: "nodejs", version: "22" }] }) });
  });

  it("is said in the order that it is done, with what may stand in the way and what cannot be done", () => {
    const text = drawn(
      planBody(
        plan({
          plugins: [{ name: "nodejs", added: true }],
          versions: [{ sdk: "nodejs", version: "22", command: "vfox install nodejs@22" }],
          uses: [{ sdk: "nodejs", version: "22", scope: "global", was: "20", command: "vfox use --global nodejs@22" }],
          env: [{ sdk: "nodejs", variable: "PATH" }],
          conflicts: [{ sdk: "nodejs", kind: "system", path: "/usr/bin/node" }],
          problems: [{ entry: { sdk: "nope" }, unknown: true }],
          commands: [{ line: "vfox install nodejs@22", operation: "install" }],
        }),
      ),
    );
    const ids = [...text.matchAll(/data-plan=(.+?)(?:>|\s)/g)].map((one) => one[1]);
    expect(ids).toEqual(["plugin:nodejs", "version:nodejs@22", "use0", "env:nodejs", "conflict0", "problem0", "command0"]);
    expect(text).toContain("nodejs is added; skipped");
    expect(text).toContain("nodejs is on the PATH at /usr/bin/node.");
    expect(text).toContain("nodejs globally: 20 → 22");
    expect(text).toContain("nope: not in the registry");
  });

  it("says that there is nothing to do where there are no commands", () => {
    expect(drawn(planBody(plan()))).toContain("data-plan=none");
  });

  it("is applied as one run, and says why where the computer refused", async () => {
    vi.mocked(api).mockResolvedValueOnce({ id: "r1", plan: plan(), tasks: [{ id: 1 }, { id: 2 }] }).mockResolvedValue([]);
    expect(await applyPlan([{ sdk: "nodejs", version: "22" }])).toBeNull();
    expect(vi.mocked(api).mock.calls[0][0]).toBe("/api/plan/apply");
    vi.mocked(api).mockRejectedValueOnce(new ApiError("The plan has nothing to do.", 409, "planEmpty"));
    expect(await applyPlan([{ sdk: "nodejs" }])).toBe("The plan has nothing to do.");
  });
});
