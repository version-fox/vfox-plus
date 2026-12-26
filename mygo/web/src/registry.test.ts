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
import { Counters, expectRollFrameByFrame, numbersIn, placesOf, rolls, settle, spokenOf } from "./count-fake";
import { loadInventory, loadTasks } from "./data";
import { bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { openSheet, type Sheet } from "./overlay";
import { forgetPicked, togglePick } from "./plan";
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

// The button that opens the plan says how many plugins are picked ("Plan (3)"), and the number rolls as the person picks and lets go
// (count-text.ts): the words are the language's, the button is named by the whole label, and nothing runs at rest. The page has no DOM here:
// the template is read, and its counter is the one of motion.ts on a fake element that the test keeps, as lit-html keeps the nodes.
describe("the button that opens the plan", () => {
  let frames: ReturnType<typeof vi.fn>;
  let counters: Counters;
  const draw = () => counters.draw(registryPage());
  /** What the page draws inside the button: its icon and the label. */
  const button = () => /id="planBtn" @click=>(.*?)<\/button>/.exec(drawn(registryPage()))?.[1];
  const pick = (...names: string[]) => names.forEach(togglePick);

  beforeEach(() => {
    vi.useFakeTimers();
    frames = vi.fn();
    vi.stubGlobal("requestAnimationFrame", frames);
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    setLang("en");
    forgetPicked();
    counters = new Counters();
  });

  afterEach(() => {
    // Nothing runs at rest, whatever rolled.
    expect(frames, "frames asked for").not.toHaveBeenCalled();
    expect(vi.getTimerCount(), "timers left running").toBe(0);
    forgetPicked();
    vi.useRealTimers();
    vi.unstubAllGlobals();
    setLang("en");
  });

  it("is named by the whole label, as when it was a string, with the number rolled among the words that are seen", () => {
    pick("nodejs", "java", "golang");
    expect(button()).toContain('<span><span class="countspoken">Plan (3)</span><span aria-hidden="true">Plan (<span class="countnum" 3></span>)</span></span>');
    expect(drawn(registryPage())).toContain('id="planBtn"');
    expect(numbersIn(registryPage())).toEqual(["3"]);
  });

  it("says its words in the language of the page, with the number where the language has it", () => {
    setLang("zh");
    pick("nodejs", "java");
    expect(button()).toContain('<span class="countspoken">预演（2）</span><span aria-hidden="true">预演（<span class="countnum" 2></span>）</span>');
  });

  it("has no number to roll where nothing is picked: it is all words, and still named by them", () => {
    expect(numbersIn(registryPage())).toEqual([]);
    expect(button()).toContain('<span><span class="countspoken">Plan</span><span aria-hidden="true">Plan</span></span>');
    setLang("zh");
    expect(button()).toContain('<span class="countspoken">预演</span>');
  });

  it("rolls the number as plugins are picked and let go, in the one element that the page keeps", () => {
    pick("nodejs", "java");
    const [host] = draw();
    expect(spokenOf(host)).toBe("2");
    expect(rolls(host)).toBe(false);
    pick("golang");
    expect(draw()[0]).toBe(host);
    expect(spokenOf(host)).toBe("3");
    expect(placesOf(host)).toEqual([{ digit: "3", rolling: true, going: "2" }]);
    settle(host);
    // One is let go: 3 to 2, rolling the other way.
    pick("golang");
    draw();
    expect(spokenOf(host)).toBe("2");
    expect(placesOf(host)).toEqual([{ digit: "2", rolling: true, going: "3" }]);
  });

  // The roll is held to its frames, a screen of 60 Hz at a time (count-fake.ts): the places that change set off from the right, the old digit goes out
  // and fades as the new one comes in, and once it has been the new number is what shows and is said, with nothing that plays and no place that is clipped.
  it.each<[from: number, to: number]>([
    [2, 3],
    [9, 10],
    [10, 9],
  ])("rolls the number from %i to %i frame after frame as plugins are picked or let go, and rests with the new number and nothing that plays", (from, to) => {
    const names = Array.from({ length: 12 }, (_, at) => "plugin" + at);
    pick(...names.slice(0, from));
    const [host] = draw();
    pick(...(to > from ? names.slice(from, to) : names.slice(to, from)));
    expect(draw()[0]).toBe(host);
    expectRollFrameByFrame(host, String(from), String(to));
    expect(button()).toContain(`<span class="countspoken">Plan (${to})</span>`);
  });

  it("has the number appear at once where the first plugin is picked, and the words go back to a label of none where the last is let go", () => {
    expect(draw()).toHaveLength(0);
    pick("nodejs");
    const [host] = draw();
    // A number that is new has nothing to roll from.
    expect(spokenOf(host)).toBe("1");
    expect(rolls(host)).toBe(false);
    expect(host.animations).toHaveLength(0);
    pick("nodejs");
    expect(draw()).toHaveLength(0);
    expect(button()).toContain('<span class="countspoken">Plan</span>');
  });

  it("plays nothing where the page is drawn again with the same plugins", () => {
    pick("nodejs", "java");
    const [host] = draw();
    draw();
    draw();
    expect(rolls(host)).toBe(false);
    expect(host.animations).toHaveLength(0);
  });

  it("is the new number at once for a person who asks for less motion", () => {
    pick("nodejs", "java");
    const [host] = draw();
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    pick("golang");
    draw();
    expect(spokenOf(host)).toBe("3");
    expect(placesOf(host)).toEqual([{ digit: "3", rolling: false, going: "" }]);
    expect(host.animations).toHaveLength(0);
  });
});
