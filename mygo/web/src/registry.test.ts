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
import { api, ApiError, showError } from "./api";
import { loadInventory, loadTasks } from "./data";
import { bound, drawn } from "./fake-page";
import { openSheet, type Sheet } from "./overlay";
import { registryPage } from "./registry";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadInventory: vi.fn(), loadTasks: vi.fn(), reloadRegistry: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
const close = vi.fn();
const view = () => sheet().body(close);
const submit = () => (bound(view(), "<form", "@submit=") as (event: unknown) => Promise<void>)({ preventDefault: () => {} });
const typeInto = (id: string, value: string) => (bound(view(), `id="${id}"`, "@input=") as (event: unknown) => void)({ target: { value } });
const typed = (id: string) => (bound(view(), `id="${id}"`, ".value=") as { values: string[] }).values[0];

const open = () => {
  (bound(registryPage(), 'id="addPluginBtn"', "@click=") as () => void)();
  typeInto("addSource", "/home/someone/plugin.lua");
  typeInto("addAlias", "mine");
};

beforeEach(() => {
  vi.mocked(api).mockReset().mockResolvedValue({ id: 1 });
  vi.mocked(openSheet).mockReset();
  vi.mocked(showError).mockReset();
  vi.mocked(loadTasks).mockClear();
  vi.mocked(loadInventory).mockClear();
  close.mockReset();
});

// "Add from source" closed before the computer answered: a source that it refuses took what was typed with it.
describe("adding a plugin from a source", () => {
  it("stays where the computer refuses the source, with the reason and what was typed", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("A plugin is added from the registry or a web address, not from a file of the computer.", 400, "pluginSourceRefused"));
    open();
    await submit();
    expect(close).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("not from a file of the computer.");
    expect(showError).not.toHaveBeenCalled();
    expect([typed("addSource"), typed("addAlias")]).toEqual(["/home/someone/plugin.lua", "mine"]);
    // The tasks and the plugins are read again either way, as the computer may have done something.
    expect(loadTasks).toHaveBeenCalled();
  });

  it("closes once the computer has taken it, and waits for it meanwhile", async () => {
    let accept!: (answer: unknown) => void;
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => (accept = resolve)));
    open();
    const sent = submit();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/plugins", { method: "POST", body: JSON.stringify({ source: "/home/someone/plugin.lua", alias: "mine" }) }));
    expect(close).not.toHaveBeenCalled();
    expect(bound(view(), 'id="addBtn"', "?disabled=")).toBe(true);
    accept({ id: 3 });
    await sent;
    expect(close).toHaveBeenCalledTimes(1);
  });

  it("forgets the reason once the source is edited", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("refused", 400));
    open();
    await submit();
    expect(drawn(view())).toContain("refused");
    typeInto("addSource", "https://example.com/plugin.zip");
    expect(drawn(view())).not.toContain("refused");
  });

  it("says a refusal that comes after the dialog was closed in a message", async () => {
    let refuse!: (error: Error) => void;
    vi.mocked(api).mockImplementation(() => new Promise((_resolve, reject) => (refuse = reject)));
    open();
    const sent = submit();
    await vi.waitFor(() => expect(api).toHaveBeenCalled());
    sheet().onClose!();
    refuse(new ApiError("the computer did not answer", 502));
    await sent;
    expect(showError).toHaveBeenCalledWith("the computer did not answer");
  });

  it("stays where the computer refuses a file that was chosen, which can be chosen again", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ error: "The uploaded file could not be read.", code: "uploadUnreadable" }), { status: 400 })));
    (bound(registryPage(), 'id="addPluginBtn"', "@click=") as () => void)();
    const chosen = { files: [new Blob(["x"])], value: "C:\\fakepath\\plugin.lua" };
    await (bound(view(), 'id="addFile"', "@change=") as (event: unknown) => Promise<void>)({ target: chosen });
    expect(close).not.toHaveBeenCalled();
    expect(drawn(view())).toContain("The uploaded file could not be read.");
    expect(chosen.value).toBe("");
    vi.unstubAllGlobals();
  });
});
