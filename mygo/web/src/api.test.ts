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

import { afterEach, describe, expect, it, vi } from "vitest";
import { api, errorText, failureOf, showError } from "./api";
import { bound, drawn, overlaidPage } from "./fake-page";
import { setLang, t } from "./i18n";
import { openSheet, type Sheet } from "./overlay";
import { registryPage } from "./registry";
import { validSpec } from "./sdk-dialogs";

vi.mock("./overlay", () => ({ openSheet: vi.fn(), openMenu: vi.fn() }));
vi.mock("./data", () => ({ loadInventory: vi.fn(), loadTasks: vi.fn(), reloadRegistry: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

afterEach(() => vi.unstubAllGlobals());

// What the gateway answers where it cannot reach the computer.
const refused = () => new Response(JSON.stringify({ error: "the computer did not answer" }), { status: 502 });

describe("an answer that is an error", () => {
  it("is said by its message", () => {
    expect(errorText('{"error":"vfox exited with code 1"}')).toBe("vfox exited with code 1");
  });

  it("is read the same whatever asked for it", async () => {
    await expect(failureOf(refused())).resolves.toMatchObject({ message: "the computer did not answer", status: 502 });
    vi.stubGlobal("fetch", vi.fn(async () => refused()));
    await expect(api("/api/web")).rejects.toThrow(/^the computer did not answer$/);
  });

  // The upload of a plugin showed the JSON of the answer, {"error":…}, in the message of the error. The dialog of the form stays
  // where the computer refuses the file, and says it.
  it("is said by its message for a plugin that is uploaded, too", async () => {
    const on = overlaidPage();
    vi.stubGlobal("document", on.page);
    vi.stubGlobal("window", { setTimeout: () => 0, clearTimeout: () => {} });
    vi.stubGlobal("fetch", vi.fn(async () => refused()));
    const add = bound(registryPage(), 'id="addPluginBtn"', "@click=") as () => void;
    add();
    const sheet = vi.mocked(openSheet).mock.lastCall![0] as Sheet;
    const upload = bound(sheet.body(() => {}), 'id="addFile"', "@change=") as (event: unknown) => Promise<void>;
    await upload({ target: { files: [new Blob(["-- a plugin"])] } });
    const said = drawn(sheet.body(() => {}));
    expect(said).toContain('role="alert">the computer did not answer</div>');
    expect(said).not.toContain('{"error"');
  });

  // The error toast and the snack bars were placed on their own, and one lay over the other.
  it("is the newest message of the stack of the messages of the page", () => {
    const on = overlaidPage();
    vi.stubGlobal("document", on.page);
    vi.stubGlobal("window", { setTimeout: () => 0, clearTimeout: () => {} });
    const copied = on.page.element("", on.snacks);
    showError("no");
    expect(on.snacks.children).toEqual([copied, on.page.getElementById("error")]);
  });

  it("is said as it is where it has none", () => {
    expect(errorText("Method not allowed.\n")).toBe("Method not allowed.");
    expect(errorText('{"message":"no"}')).toBe('{"message":"no"}');
    expect(errorText("null")).toBe("null");
    expect(errorText("")).toBe("");
  });
});

describe("a name of a version", () => {
  it("is one that vfox takes", () => {
    expect(["21-tem", "v1.2", "system", "lts"].filter(validSpec)).toHaveLength(4);
    expect(["", "-1", "21 tem", "21　tem", "java@21", "@21"].filter(validSpec)).toEqual([]);
  });

  // vfox joins a version into the paths of its folders as it is and removes the folder of a version before it installs it, so
  // that a name that is a path takes a folder of the user with it: the computer refuses it (core.IsPath), and so does the page,
  // before it asks.
  it("is no path: it holds no / or \\, and is not . or ..", () => {
    expect(["x/../../../../Documents", "a/b", "/etc", "a\\b", "..\\x", "C:\\Users", ".", "..", "../x", "x/.."].filter(validSpec)).toEqual([]);
    // A dot is no path where it is part of a name.
    expect(["1.0", "a..b", "..a", ".a", "a.", "...", "v1.2.3"].filter(validSpec)).toHaveLength(7);
  });

  it("is told in the words of the desktop, in both languages, where it is none", () => {
    expect(t("nameInvalid")).toBe("A version name has no spaces, / or \\, and does not start with a dash.");
    setLang("zh");
    expect(t("nameInvalid")).toBe("版本名称不能含空格、/ 或 \\，也不能以短横线开头。");
    setLang("en");
  });
});
