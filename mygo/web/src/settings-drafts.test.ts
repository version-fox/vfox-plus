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
import { api, ApiError, showError } from "./api";
import { bound, drawn, FakePage } from "./fake-page";
import { setLang } from "./i18n";
import { forgetSettings, reconcileSettings, settingsChanged, settingsPage } from "./settings";
import { LOCAL } from "./scope";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn() }));
vi.mock("./data", () => ({ loadInventory: vi.fn(), refreshAll: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

let runs = 0;

// What the computer has in its settings, which the page reads, and what it was asked to change.
let computer: { vfoxExecutable: string; extraEnvironment: Record<string, string>; language: string };
const puts = () => vi.mocked(api).mock.calls.filter(([, init]) => init?.method === "PUT").map(([path, init]) => [path, JSON.parse(String(init!.body))] as const);

/** What the page reads of the settings, once it has asked. */
async function read(): Promise<void> {
  settingsChanged();
  reconcileSettings();
  await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/settings"));
  await new Promise((resolve) => setTimeout(resolve, 0));
}

// The fields as the page draws them: what a text field shows, and the handlers that its template binds.
const page = () => settingsPage();
const shown = (id: string) => (bound(page(), `id="${id}"`, ".value=") as { values: string[] }).values[0];
const typeInto = (id: string, value: string) => (bound(page(), `id="${id}"`, "@input=") as (event: unknown) => void)({ target: { value } });
const press = (id: string) => (bound(page(), `id="${id}"`, "@click=") as () => Promise<void>)();

// Every value that a template binds where its markup has `binding` after `mark`, in the order of the page.
function allBound(part: unknown, mark: string, binding: string): unknown[] {
  if (Array.isArray(part)) return part.flatMap((one) => allBound(one, mark, binding));
  if (!part || typeof part !== "object") return [];
  const { strings = [], values = [], _$litDirective$: directive } = part as { strings?: string[]; values?: unknown[]; _$litDirective$?: unknown };
  const found = strings.some((text) => text.includes(mark)) ? values.filter((_, at) => strings[at].endsWith(binding)) : [];
  // What repeat() and keyed() draw is among their values.
  return [...found, ...allBound(directive ? values.filter((value) => typeof value !== "function") : values, mark, binding)];
}

// The choice of an application language is the first group of buttons of languages, "system", "english", "simplifiedChinese".
const chooseLanguage = (index: number) => (allBound(page(), "data-l=", "@click=")[index] as () => void)();

beforeEach(() => {
  computer = { vfoxExecutable: "/usr/bin/vfox", extraEnvironment: { FOO: "bar" }, language: "system" };
  vi.mocked(api).mockReset().mockImplementation(async (path: string, init?: RequestInit) => {
    if (path === "/api/settings" && init?.method === "PUT") {
      const change = JSON.parse(String(init.body)) as Partial<typeof computer>;
      computer = { ...computer, ...change };
      return computer;
    }
    return path === "/api/settings" ? { ...computer } : {};
  });
  vi.mocked(showError).mockReset();
  // Nothing in the page has the focus, as where a button was pressed or the task of another client ended.
  vi.stubGlobal("document", new FakePage());
  // What was typed is kept for each environment, so that each test has one of its own.
  state.environment = "wsl:Test" + ++runs;
  state.web = null;
  forgetSettings();
});

afterEach(() => {
  setLang("en");
  vi.unstubAllGlobals();
  state.environment = LOCAL;
});

// `JAVA_OPTS -Xmx2g` and `=oops` were dropped without a message: saving replaces every variable, so a line that is
// dropped deletes its variable.
describe("the lines of the environment variables", () => {
  it("name the lines that are not KEY=VALUE, and are not saved while there is one", async () => {
    await read();
    typeInto("setEnv", "JAVA_OPTS -Xmx2g\n=oops\nFOO=bar");
    await press("saveEnv");
    expect(puts()).toEqual([]);
    expect(drawn(page())).toContain("Lines 1, 2 are not KEY=VALUE.");
    // What was typed is still there to be put right.
    expect(shown("setEnv")).toBe("JAVA_OPTS -Xmx2g\n=oops\nFOO=bar");
  });

  it("name a single line in the singular, and in the language of the page", async () => {
    await read();
    typeInto("setEnv", "FOO=bar\nexport BAZ=1");
    await press("saveEnv");
    expect(drawn(page())).toContain("Line 2 is not KEY=VALUE.");
    setLang("zh");
    expect(drawn(page())).toContain("第 2 行不是 KEY=VALUE 格式。");
  });

  it("say it to assistive technology, with the field that it is about", async () => {
    await read();
    typeInto("setEnv", "oops");
    await press("saveEnv");
    const shownPage = drawn(page());
    expect(shownPage).toContain('role="alert"');
    expect(shownPage).toContain("aria-invalid=true");
    expect(shownPage).toContain("aria-describedby=envProblem");
    typeInto("setEnv", "FOO=bar");
    expect(drawn(page())).toContain("aria-invalid=false");
  });

  it("go away once the person edits the field again", async () => {
    await read();
    typeInto("setEnv", "oops");
    await press("saveEnv");
    typeInto("setEnv", "oops=1");
    expect(drawn(page())).not.toContain("is not KEY=VALUE");
  });

  it("are saved as the desktop reads them, once every line is right", async () => {
    await read();
    typeInto("setEnv", "# mirrors\n A = 1 \n\nB=x=y\r\n");
    await press("saveEnv");
    expect(puts()).toEqual([["/api/settings", { extraEnvironment: { A: "1", B: "x=y" } }]]);
    expect(drawn(page())).not.toContain("is not KEY=VALUE");
    // The field shows what the computer has now, as it writes it, before the page has read it again.
    expect(shown("setEnv")).toBe("A=1\nB=x=y");
  });

  it("are all taken away by an empty field, as the desktop does", async () => {
    await read();
    typeInto("setEnv", "");
    await press("saveEnv");
    expect(puts()).toEqual([["/api/settings", { extraEnvironment: {} }]]);
  });
});

// Text that was typed and not saved was overwritten by what the computer had, when Save beside the vfox executable was
// pressed, when an application language was chosen, and when a task of another client finished while the field had no focus.
describe("what is typed and not saved", () => {
  it("stays where Save beside the vfox executable is pressed, which saves the executable alone", async () => {
    await read();
    typeInto("setEnv", "UNSAVED=1");
    typeInto("setVfox", "/opt/vfox/bin/vfox ");
    await press("saveVfox");
    expect(puts()).toEqual([["/api/settings", { vfoxExecutable: "/opt/vfox/bin/vfox" }]]);
    await read();
    expect(shown("setEnv")).toBe("UNSAVED=1");
    expect(shown("setVfox")).toBe("/opt/vfox/bin/vfox");
  });

  it("stays where an application language is chosen", async () => {
    await read();
    typeInto("setEnv", "UNSAVED=1");
    typeInto("setVfox", "/typed/vfox");
    chooseLanguage(1);
    await vi.waitFor(() => expect(puts()).toEqual([["/api/settings", { language: "english" }]]));
    await read();
    expect([shown("setEnv"), shown("setVfox")]).toEqual(["UNSAVED=1", "/typed/vfox"]);
  });

  it("stays where a task of another client ends, which has the page read the settings again", async () => {
    await read();
    typeInto("setEnv", "UNSAVED=1");
    computer.extraEnvironment = { OTHER: "1" };
    await read();
    expect(shown("setEnv")).toBe("UNSAVED=1");
  });

  it("is not what a field that nothing was typed in shows: that is what the computer has", async () => {
    await read();
    expect([shown("setEnv"), shown("setVfox")]).toEqual(["FOO=bar", "/usr/bin/vfox"]);
    computer = { ...computer, vfoxExecutable: "/other/vfox", extraEnvironment: { OTHER: "1" } };
    await read();
    expect([shown("setEnv"), shown("setVfox")]).toEqual(["OTHER=1", "/other/vfox"]);
  });

  it("stays where the computer refuses the save, with what it says", async () => {
    await read();
    typeInto("setEnv", "UNSAVED=1");
    vi.mocked(api).mockImplementation(async (_path: string, init?: RequestInit) => {
      if (init?.method === "PUT") throw new ApiError("invalid request", 400);
      return { ...computer };
    });
    await press("saveEnv");
    expect(showError).toHaveBeenCalledWith("invalid request");
    await read();
    expect(shown("setEnv")).toBe("UNSAVED=1");
  });

  it("is kept for the environment that it was typed for, which another one does not show", async () => {
    await read();
    typeInto("setEnv", "UNSAVED=1");
    const typedFor = state.environment;
    state.environment = typedFor + "-other";
    forgetSettings();
    computer = { ...computer, extraEnvironment: { UBUNTU: "1" } };
    await read();
    expect(shown("setEnv")).toBe("UBUNTU=1");
    state.environment = typedFor;
    forgetSettings();
    computer = { ...computer, extraEnvironment: { FOO: "bar" } };
    await read();
    expect(shown("setEnv")).toBe("UNSAVED=1");
  });
});
