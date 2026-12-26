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
import { allBound, bound, drawn, FakeElement, FakePage } from "./fake-page";
import { setLang } from "./i18n";
import { forgetSettings, reconcileSettings, settingsChanged, settingsPage } from "./settings";
import { LOCAL } from "./scope";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn() }));
vi.mock("./data", () => ({ loadInventory: vi.fn(), refreshAll: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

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

/** The markup of a row of the settings, the row of the vfox executable (`vfoxRow`) or of the environment variables (`envRow`). */
function row(id: string): string {
  const page = drawn(settingsPage());
  const start = page.indexOf(`id=${id}>`);
  expect(start, `the settings have the row ${id}`).toBeGreaterThanOrEqual(0);
  return page.slice(start, page.indexOf("</div>", start));
}

// The choice of an application language is the group of buttons of languages, "system", "english", "simplifiedChinese", that
// follows the six of the theme and of the animation.
const chooseLanguage = (index: number) => (allBound(settingsPage(), "data-l=", "@click=")[6 + index] as () => void)();

beforeEach(() => {
  computer = { vfoxExecutable: "/usr/bin/vfox", extraEnvironment: { FOO: "bar", A: "1" }, language: "system" };
  vi.mocked(api).mockReset().mockImplementation(async (path: string, init?: RequestInit) => {
    if (path === "/api/settings" && init?.method === "PUT") {
      const change = JSON.parse(String(init.body)) as Partial<typeof computer>;
      computer = { ...computer, ...change };
      return computer;
    }
    return path === "/api/settings" ? { ...computer } : {};
  });
  vi.stubGlobal("document", new FakePage());
  state.environment = LOCAL;
  state.web = null;
  forgetSettings();
});

afterEach(() => {
  setLang("en");
  vi.unstubAllGlobals();
  state.environment = LOCAL;
});

// The settings of the page had a field of the path of vfox and one of the variables, each with a button that saved it, which
// set the program that the tasks of the computer start and what it runs with. The computer alone changes them now, and refuses
// another device (changeOnComputer): the page shows them, and says where they are changed.
describe("the vfox executable and the environment variables", () => {
  it("are shown as the computer has them, with no field and no button, and with where they are changed", async () => {
    await read();
    const executable = row("vfoxRow");
    const variables = row("envRow");
    expect(executable).toContain("vfox executable");
    expect(executable).toContain("<code>/usr/bin/vfox</code>");
    // A line each, sorted by name, as the computer writes them.
    expect(variables).toContain("Environment variables");
    expect(variables).toContain("<code>A=1</code><code>FOO=bar</code>");
    for (const shown of [executable, variables]) {
      expect(shown).toContain("Change this on the computer.");
      expect(shown).not.toMatch(/<input|<textarea|<button|@click|@input/);
    }
    const page = drawn(settingsPage());
    for (const id of ["setVfox", "saveVfox", "setEnv", "saveEnv"]) expect(page).not.toContain(id);
  });

  it("say where they are changed in the language of the page", async () => {
    await read();
    setLang("zh");
    expect(row("vfoxRow")).toContain("请在电脑上修改。");
    expect(row("envRow")).toContain("请在电脑上修改。");
  });

  it("say that the computer looks for vfox itself, and that there are no variables, where none is set", async () => {
    computer = { ...computer, vfoxExecutable: "", extraEnvironment: {} };
    await read();
    expect(row("vfoxRow")).toContain("Detected automatically");
    expect(row("vfoxRow")).not.toContain("<code>");
    expect(row("envRow")).toContain("None");
    setLang("zh");
    expect(row("vfoxRow")).toContain("自动检测");
    expect(row("envRow")).toContain("无");
  });

  it("are shown anew when the computer changes them, as a change of the desktop has the page read them", async () => {
    await read();
    computer = { ...computer, vfoxExecutable: "/opt/vfox/vfox", extraEnvironment: { OTHER: "1" } };
    await read();
    expect(row("vfoxRow")).toContain("<code>/opt/vfox/vfox</code>");
    expect(row("envRow")).toContain("<code>OTHER=1</code>");
    expect(row("envRow")).not.toContain("FOO=bar");
  });

  it("are those of the environment that the page shows", async () => {
    await read();
    state.environment = "wsl:Ubuntu";
    forgetSettings();
    computer = { ...computer, vfoxExecutable: "/home/me/.local/bin/vfox", extraEnvironment: { UBUNTU: "1" } };
    await read();
    expect(row("vfoxRow")).toContain("<code>/home/me/.local/bin/vfox</code>");
    expect(row("envRow")).toContain("<code>UBUNTU=1</code>");
  });

  /** The markup of a row up to the next row, for a row that holds markup of its own, which row() would cut short. */
  const untilNext = (id: string) => {
    const page = drawn(settingsPage());
    const start = page.indexOf(`id=${id}>`);
    const end = page.indexOf('class="item setting', start);
    return page.slice(start, end < 0 ? undefined : end);
  };

  // The rows said "Detected automatically" and "None" before the computer had answered, of a computer that may have chosen a vfox
  // of its own and set variables, and said it for good where it did not answer.
  it("are not said to be none before they are read, which a loading indicator says", () => {
    for (const id of ["vfoxRow", "envRow"]) {
      const shown = untilNext(id);
      expect(shown).toContain('role="progressbar"');
      expect(shown).not.toContain("Detected automatically");
      expect(shown).not.toContain("None");
      expect(shown).toContain("Change this on the computer.");
    }
  });

  it("say why they could not be read, with a button that reads them again, and are never said to be none", async () => {
    vi.mocked(showError).mockReset();
    vi.mocked(api).mockImplementation(async (path: string) => {
      if (path === "/api/settings") throw new ApiError("The gateway cannot reach vfox+.", 502, "instanceUnreachable");
      return {};
    });
    await read();
    expect(showError).toHaveBeenCalledWith("The gateway cannot reach vfox+.");
    for (const id of ["vfoxRow", "envRow"]) {
      const shown = untilNext(id);
      expect(shown).toContain("The gateway cannot reach vfox+.");
      expect(shown).toContain("data-reread");
      expect(shown).not.toContain("Detected automatically");
      expect(shown).not.toContain("None");
    }
    vi.mocked(api).mockImplementation(async (path: string) => (path === "/api/settings" ? { ...computer } : {}));
    (bound(settingsPage(), "data-reread", "@click=") as () => void)();
    await vi.waitFor(() => expect(untilNext("vfoxRow")).toContain("<code>/usr/bin/vfox</code>"));
    expect(untilNext("envRow")).toContain("<code>A=1</code><code>FOO=bar</code>");
    expect(drawn(settingsPage())).not.toContain("data-reread");
  });

  // The loading indicator took the place of the button that was pressed, which dropped the focus of who pressed it with the
  // keyboard to the top of the document.
  describe("the button that reads them again", () => {
    let page: FakePage;
    let vfoxRow: FakeElement;
    let retry: FakeElement;
    const press = () => (bound(settingsPage(), "data-reread", "@click=") as () => void)();
    const fail = () =>
      vi.mocked(api).mockImplementation(async (path: string) => {
        if (path === "/api/settings") throw new ApiError("The gateway cannot reach vfox+.", 502, "instanceUnreachable");
        return {};
      });
    // The computer answers when the test says so.
    const hold = () => {
      let answer!: (value: unknown) => void;
      vi.mocked(api).mockImplementation(() => new Promise((resolve) => (answer = resolve)));
      return (value: unknown) => answer(value);
    };

    beforeEach(async () => {
      page = new FakePage();
      vi.stubGlobal("document", page);
      vfoxRow = page.element("vfoxRow");
      vfoxRow.classes.add("item");
      retry = page.element("", vfoxRow);
      retry.setAttribute("data-reread", "");
      fail();
      await read();
      retry.focus();
    });

    it("stays while they are read again, with the focus, and a press meanwhile asks nothing", async () => {
      const answer = hold();
      const asked = vi.mocked(api).mock.calls.length;
      press();
      press();
      expect(vi.mocked(api).mock.calls).toHaveLength(asked + 1);
      for (const id of ["vfoxRow", "envRow"]) {
        expect(untilNext(id)).toContain("data-reread aria-disabled=true");
        expect(untilNext(id)).toContain('role="progressbar"');
      }
      answer({ ...computer });
      await vi.waitFor(() => expect(drawn(settingsPage())).not.toContain("data-reread"));
    });

    it("leaves the focus to its row as it goes, once they are read", async () => {
      const answer = hold();
      press();
      answer({ ...computer });
      await vi.waitFor(() => expect(page.activeElement).toBe(vfoxRow));
      // A row is no stop of the Tab key, and takes the focus that the page gives it.
      expect(vfoxRow.tabIndex).toBe(-1);
    });

    it("takes no focus that is elsewhere by then", async () => {
      const elsewhere = page.element("langSeg");
      const answer = hold();
      press();
      elsewhere.focus();
      answer({ ...computer });
      await vi.waitFor(() => expect(drawn(settingsPage())).not.toContain("data-reread"));
      expect(page.activeElement).toBe(elsewhere);
    });

    it("can be pressed again where they cannot be read once more", async () => {
      fail();
      press();
      await vi.waitFor(() => expect(untilNext("vfoxRow")).toContain("data-reread aria-disabled=false"));
      expect(untilNext("vfoxRow")).toContain("The gateway cannot reach vfox+.");
      expect(page.activeElement).toBe(retry);
    });
  });

  it("stay as they were read where reading them again fails", async () => {
    await read();
    vi.mocked(api).mockImplementation(async () => {
      throw new ApiError("The connection to the computer was lost.", 0);
    });
    await read();
    expect(row("vfoxRow")).toContain("<code>/usr/bin/vfox</code>");
    expect(drawn(settingsPage())).not.toContain("data-reread");
  });

  it("have no language of the application chosen before it is read", async () => {
    // A page that has read nothing: the modules anew, as the language, which is of the application, is kept from one environment
    // to the next.
    vi.resetModules();
    const { api: asked } = await import("./api");
    vi.mocked(asked).mockImplementation(async () => ({ language: "english" }));
    const page = await import("./settings");
    const languages = () => {
      const shown = drawn(page.settingsPage());
      const start = shown.indexOf("id=langSeg");
      return shown.slice(start, shown.indexOf("</div>", start));
    };
    expect(languages()).toContain("data-l=system");
    expect(languages()).not.toContain("aria-pressed=true");
    page.reconcileSettings();
    await vi.waitFor(() => expect(languages()).toContain("data-l=english aria-pressed=true"));
  });

  it("are not sent with the language that is chosen", async () => {
    await read();
    chooseLanguage(1);
    await vi.waitFor(() => expect(puts()).toEqual([["/api/settings", { language: "english" }]]));
  });
});
