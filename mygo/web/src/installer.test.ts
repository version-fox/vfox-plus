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

import { nothing, render } from "lit-html";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError, showError, type Environment, type Installer, type InstallPlan, type VfoxStatus } from "./api";
import { chosenVfox, renderEnvironments, startEnvironment } from "./environments";
import { setLang } from "./i18n";
import { computerBlock, installButton, installerChanged, installOffered, openInstaller, reconcileInstaller, reconnectInstaller, wantsInstall } from "./installer";
import { closeSheet } from "./overlay";
import { setRenderer, update } from "./render";
import { navigate } from "./router";
import { findEnvironment } from "./environment-text";
import { forgetEnvironmentData, state } from "./state";

// The sheet that is open, which the mock of the overlay keeps.
const sheets = vi.hoisted(() => ({ current: null as null | { title: () => string; body: (close: () => void) => unknown; onClose?: () => void } }));

vi.mock("./overlay", () => ({
  openSheet: vi.fn((sheet) => {
    sheets.current?.onClose?.();
    sheets.current = sheet;
    return () => {};
  }),
  closeSheet: vi.fn(() => {
    const sheet = sheets.current;
    sheets.current = null;
    sheet?.onClose?.();
  }),
  closeOverlays: vi.fn(),
  openMenu: vi.fn(),
}));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

/** The markup and the values that a template of lit-html holds, with what its directives draw: the items of repeat, and the part of keyed. */
function drawn(part: unknown): string {
  if (part === nothing || part === null || part === undefined || typeof part === "function") return "";
  if (Array.isArray(part)) return part.map(drawn).join("");
  if (typeof part !== "object") return String(part);
  const { strings, values, _$litDirective$: directive } = part as { strings?: string[]; values?: unknown[]; _$litDirective$?: unknown };
  if (directive) return drawnByDirective(values as unknown[]).map(drawn).join("");
  return (strings ?? []).map((text, index) => text + (index < (values ?? []).length ? drawn(values![index]) : "")).join("");
}

// What repeat(items, key, draw) or keyed(key, part) draws.
function drawnByDirective(values: unknown[]): unknown[] {
  const [first, second, draw] = values;
  if (typeof draw === "function") return (first as unknown[]).map((item, index) => draw(item, index));
  return [second];
}

/** What a press of the element that its template marks, such as `id="installConfirm"`, calls, as the template binds it. */
function handlerOf(part: unknown, mark: string): (() => void) | undefined {
  if (Array.isArray(part)) {
    for (const one of part) {
      const found = handlerOf(one, mark);
      if (found) return found;
    }
    return undefined;
  }
  if (!part || typeof part !== "object") return undefined;
  const { strings, values = [], _$litDirective$: directive } = part as { strings?: string[]; values?: unknown[]; _$litDirective$?: unknown };
  if (directive) return handlerOf(drawnByDirective(values), mark);
  const at = (strings ?? []).findIndex((text) => text.includes(mark));
  if (at >= 0) {
    for (let i = at; i < values.length; i++) if (strings![i].endsWith("@click=")) return values[i] as () => void;
  }
  return handlerOf(values, mark);
}

const vfox = (over: Partial<VfoxStatus> = {}): VfoxStatus => ({ availability: "notFound", version: "", ...over });
const computer: Environment = { id: "local", kind: "local", name: "", running: true };
const distribution = (over: Partial<Environment> = {}): Environment => ({ id: "wsl:Debian", kind: "wsl", name: "Debian", running: true, ...over });

const plan: InstallPlan = {
  version: "1.1.0",
  page: "https://github.com/version-fox/vfox/releases/tag/v1.1.0",
  path: "/home/u/.local/bin/vfox",
  // As the computer answers them: those that need no administrator first.
  commands: [
    { id: "script", manager: "install script", script: "(cd \"$(mktemp -d)\" && curl -sSL https://raw.githubusercontent.com/version-fox/vfox/v1.1.0/install.sh | bash -s -- --user --version 1.1.0)" },
    { id: "homebrew", manager: "Homebrew", script: "brew install vfox" },
    { id: "apt", manager: "apt", script: "echo \"deb\" | sudo tee /etc/apt/sources.list.d/versionfox.list\nsudo apt-get install vfox", administrator: true, unsigned: true },
  ],
};
const answer = (over: Partial<Installer> = {}): Installer => ({ vfox: vfox(), phase: "planned", plan, ...over });

interface Asked {
  path: string;
  body?: string;
  resolve: (value: unknown) => void;
  reject: (error: unknown) => void;
}

/** The requests of the page to the application, which the test answers when it likes. */
function requests(): Asked[] {
  const asked: Asked[] = [];
  vi.mocked(api).mockImplementation(
    (path, init) => new Promise((resolve, reject) => asked.push({ path, body: init?.body as string | undefined, resolve, reject })),
  );
  return asked;
}

// Lets the page draw itself, and what it asked be answered.
const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

// What the dialog shows, and a press of one of its buttons.
const view = () => drawn(sheets.current?.body(closeSheet));
async function press(id: string): Promise<void> {
  const handler = handlerOf(sheets.current?.body(closeSheet), `id="${id}"`);
  expect(handler, id).toBeDefined();
  handler!();
  await settle();
}

// The statuses that the computer answers HEAD /api/vfox/installer with.
let installable = 405;
const probe = vi.fn(async () => ({ status: installable }));

let shown: Environment = computer;

beforeEach(() => {
  vi.stubGlobal("fetch", probe);
  vi.mocked(api).mockReset();
  vi.mocked(showError).mockReset();
  vi.mocked(navigate).mockReset();
  probe.mockClear();
  installable = 405;
  shown = computer;
  forgetEnvironmentData();
  state.environment = "local";
  state.environments = null;
  state.installable = null;
  reconnectInstaller();
  setRenderer(() => reconcileInstaller(state.inventory?.vfox ?? vfox(), shown));
});

afterEach(async () => {
  closeSheet();
  await settle();
  vi.unstubAllGlobals();
  setLang("en");
});

describe("where vfox is installed", () => {
  it("is where there is none, one that does not work, or one that is too old", () => {
    for (const availability of ["notFound", "broken", "outdated"]) expect(wantsInstall(vfox({ availability }), computer), availability).toBe(true);
    for (const availability of ["ready", "checking", "unknown", "stopped"]) expect(wantsInstall(vfox({ availability }), computer), availability).toBe(false);
    expect(wantsInstall(undefined, computer)).toBe(false);
  });
  it("is in another environment only where it runs, and a broken one only where it was reached", () => {
    expect(wantsInstall(vfox(), distribution())).toBe(true);
    expect(wantsInstall(vfox({ availability: "outdated" }), distribution())).toBe(true);
    expect(wantsInstall(vfox(), distribution({ running: false }))).toBe(false);
    // An environment that was never reached says nothing of how its shells activate vfox.
    expect(wantsInstall(vfox({ availability: "broken" }), distribution())).toBe(false);
    expect(wantsInstall(vfox({ availability: "broken", activations: [] }), distribution())).toBe(false);
    const activations = [{ shell: "bash", name: "Bash", kind: "startup" as const, command: "eval" }];
    expect(wantsInstall(vfox({ availability: "broken", activations }), distribution())).toBe(true);
  });
  it("is offered once the computer says that it installs vfox", () => {
    expect(installOffered(vfox(), computer)).toBe(false);
    state.installable = false;
    expect(installOffered(vfox(), computer)).toBe(false);
    state.installable = true;
    expect(installOffered(vfox(), computer)).toBe(true);
    expect(installOffered(vfox({ availability: "ready" }), computer)).toBe(false);
  });
});

describe("asking whether the computer installs vfox", () => {
  const ask = async (environment = computer, status: VfoxStatus = vfox()) => {
    reconcileInstaller(status, environment);
    await settle();
  };

  it("asks with HEAD, which starts nothing, once it needs to know", async () => {
    await ask(computer, vfox({ availability: "ready" }));
    expect(probe).not.toHaveBeenCalled();
    await ask();
    await ask();
    expect(probe.mock.calls).toEqual([["/api/vfox/installer", { method: "HEAD", credentials: "same-origin" }]]);
    expect(state.installable).toBe(true);
  });
  it("takes an older computer's 404 for a computer that does not install it", async () => {
    installable = 404;
    await ask();
    expect(state.installable).toBe(false);
  });
  it("asks again once the page connects again, and keeps what it knew while it cannot be told", async () => {
    await ask();
    installable = 502;
    reconnectInstaller();
    await ask();
    expect(probe).toHaveBeenCalledTimes(2);
    expect(state.installable).toBe(true);
    probe.mockRejectedValueOnce(new Error("offline"));
    reconnectInstaller();
    await ask();
    expect(state.installable).toBe(true);
    installable = 404;
    reconnectInstaller();
    await ask();
    expect(state.installable).toBe(false);
  });
  it("closes the dialog of a computer that turns out to install nothing", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    installable = 404;
    asked[0].reject(new ApiError("404 page not found", 404));
    await settle();
    expect(sheets.current).toBeNull();
    expect(state.installable).toBe(false);
  });
});

describe("the dialog", () => {
  it("looks for the release, says what goes where, installs it once told, and says how it goes", async () => {
    const asked = requests();
    openInstaller(false);
    expect(sheets.current!.title()).toBe("Install vfox");
    await settle();
    expect(asked.map((r) => r.path)).toEqual(["/api/vfox/installer"]);
    expect(view()).toContain("Looking for the latest release…");
    expect(view()).toContain(">Cancel<");
    expect(view()).not.toContain("installConfirm");

    asked[0].resolve(answer());
    await settle();
    const planned = view();
    expect(planned).toContain("vfox 1.1.0 from github.com/version-fox/vfox goes to /home/u/.local/bin/vfox, once its SHA-256 matches the one GitHub publishes.");
    expect(planned).not.toContain("It replaces the file there.");
    expect(planned).toContain("Or run in a terminal");
    expect(planned).toContain("apt (its packages are not signed)");
    expect(planned).toContain("Homebrew");
    expect(planned).toContain("sudo apt-get install vfox");
    expect(planned).toContain("href=https://github.com/version-fox/vfox/releases/tag/v1.1.0");
    expect(planned).toContain(">Cancel<");
    expect(planned).toContain(">Install</button>");

    await press("installConfirm");
    expect(asked.map((r) => [r.path, r.body])).toEqual([
      ["/api/vfox/installer", undefined],
      ["/api/vfox/installer", '{"version":"1.1.0"}'],
    ]);
    // While the computer is asked, the button waits.
    expect(view()).toContain("?disabled=true");
    asked[1].resolve(answer({ phase: "downloading" }));
    await settle();
    expect(view()).toContain("Downloading vfox 1.1.0…");
    expect(view()).not.toContain("%");
    expect(view()).toContain(">Close<");
    // What went on meanwhile is read.
    expect(asked).toHaveLength(3);
    asked[2].resolve(answer({ phase: "downloading", progress: 0.427 }));
    await settle();
    expect(view()).toContain("<span aria-hidden=\"true\"> 42%</span>");
    expect(view()).toContain("aria-valuenow=43");

    installerChanged();
    await settle();
    asked[3].resolve(answer({ phase: "writing" }));
    await settle();
    expect(view()).toContain("Installing to /home/u/.local/bin/vfox…");
    expect(view()).toContain("wavy ind");

    installerChanged();
    await settle();
    asked[4].resolve(answer({ phase: "done", vfox: vfox({ availability: "ready", version: "1.1.0" }) }));
    await settle();
    expect(view()).toContain("vfox 1.1.0 is installed at /home/u/.local/bin/vfox.");
    expect(view()).toContain("Activate it in the shells of the computer to use it in a terminal there.");
    expect(view()).toContain(">Close<");
    expect(view()).toContain(">Show terminals<");

    vi.stubGlobal("window", { setTimeout: vi.fn() });
    vi.stubGlobal("document", { getElementById: () => null });
    await press("installTerminals");
    expect(sheets.current).toBeNull();
    expect(navigate).toHaveBeenCalledWith({ page: "overview" });
  });

  it("lists the ways that need no administrator first, and the others behind more ways", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer());
    await settle();
    const planned = view();
    const names = [...planned.matchAll(/data-manager=([^>]+)>/g)].map((found) => found[1]);
    expect(names).toEqual(["install script", "Homebrew", "apt"]);
    // The first two are under the heading that says that they need none; apt is in the part that a person opens, which is closed.
    const heading = planned.indexOf("Or run in a terminal");
    const none = planned.indexOf("These need no administrator.");
    const more = planned.indexOf("<details class=\"moreways\" data-more");
    expect(heading).toBeGreaterThan(-1);
    expect(none).toBeGreaterThan(heading);
    expect(planned.indexOf("data-manager=install script")).toBeGreaterThan(none);
    expect(planned.indexOf("data-manager=Homebrew")).toBeLessThan(more);
    expect(planned.indexOf("data-manager=apt")).toBeGreaterThan(more);
    expect(planned).toContain("<summary>More ways, which need an administrator</summary>");
    expect(planned).not.toMatch(/<details[^>]*data-more[^>]* open/);
    // The script is called what it is, with what to know of it.
    expect(planned).toContain("The install script of vfox");
    expect(planned).toContain("Installs into ~/.local/bin. Checks no digest of the download.");
    expect(planned).not.toContain("Your update mirror serves it unchecked.");
    expect(planned).toContain("--user --version 1.1.0)");
    setLang("zh");
    const zh = view();
    expect(zh).toContain("这些方式不需要管理员。");
    expect(zh).toContain("<summary>更多方式，需要管理员</summary>");
    expect(zh).toContain("vfox 的安装脚本");
    expect(zh).toContain("装进 ~/.local/bin。不核对下载文件的摘要。");
    expect(zh).toContain("apt");
    expect(zh).toContain("（软件包未签名）");
  });
  it("says that the update mirror serves the script, where it does", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    const mirrored = plan.commands.map((command) => (command.id === "script" ? { ...command, mirrored: true } : command));
    asked[0].resolve(answer({ plan: { ...plan, commands: mirrored } }));
    await settle();
    expect(view()).toContain("Installs into ~/.local/bin. Checks no digest of the download. Your update mirror serves it unchecked.");
    expect(view()).not.toContain("The update mirror is not an https address");
  });
  it("says on a line of its own that the script leaves out an update mirror that is not an https address", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    const leftOut = plan.commands.map((command) => (command.id === "script" ? { ...command, mirrorLeftOut: true } : command));
    asked[0].resolve(answer({ plan: { ...plan, commands: leftOut } }));
    await settle();
    const planned = view();
    // The note of the script stays as it is, and the line is under it, in the block of the script and of no other way.
    expect(planned).toContain('<p class="t-label muted">Installs into ~/.local/bin. Checks no digest of the download.</p>');
    expect(planned).toContain('<p class="t-label muted">The update mirror is not an https address, so the script comes from GitHub.</p>');
    const line = planned.indexOf("The update mirror is not an https address");
    expect(line).toBeGreaterThan(planned.indexOf("data-manager=install script"));
    expect(line).toBeLessThan(planned.indexOf("data-manager=Homebrew"));
    expect(planned.match(/The update mirror is not an https address/g)).toHaveLength(1);
    expect(planned).not.toContain("Your update mirror serves it unchecked.");
    setLang("zh");
    expect(view()).toContain("更新镜像不是 https 地址，所以脚本从 GitHub 获取。");
  });
  it("says nothing of a mirror that is left out where the computer does not say so", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer());
    await settle();
    expect(view()).not.toContain("The update mirror is not an https address");
  });
  it("has no part for more ways where every way needs no administrator", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer({ plan: { ...plan, commands: [plan.commands[1]] } }));
    await settle();
    expect(view()).toContain("brew install vfox");
    expect(view()).not.toContain("data-more");
    expect(view()).not.toContain("More ways");
  });
  it("has the ways that need an administrator behind more ways alone, where there are no others", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer({ plan: { ...plan, commands: [plan.commands[2]] } }));
    await settle();
    expect(view()).toContain("<summary>More ways, which need an administrator</summary>");
    expect(view()).toContain("sudo apt-get install vfox");
    expect(view()).not.toContain("Or run in a terminal");
    expect(view()).not.toContain("These need no administrator.");
  });
  it("lists the commands of an older computer as it lists them, which do not say that they need no administrator", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    // No way is named and none needs an administrator, as an older vfox+ answers.
    const older = [
      { manager: "apt", script: "sudo apt-get install vfox", unsigned: true },
      { manager: "Homebrew", script: "brew install vfox" },
    ];
    asked[0].resolve(answer({ plan: { ...plan, commands: older } }));
    await settle();
    const planned = view();
    expect(planned).toContain("Or run in a terminal");
    expect(planned).toContain("apt (its packages are not signed)");
    expect(planned).toContain("sudo apt-get install vfox");
    expect(planned).toContain("brew install vfox");
    expect(planned).not.toContain("These need no administrator.");
    expect(planned).not.toContain("data-more");
  });

  it("says that it replaces a file, and that it updates a vfox that is too old", async () => {
    const asked = requests();
    openInstaller(true);
    expect(sheets.current!.title()).toBe("Update vfox");
    await settle();
    asked[0].resolve(answer({ plan: { ...plan, replaces: true, commands: [] } }));
    await settle();
    expect(view()).toContain("It replaces the file there.");
    expect(view()).not.toContain("Or run in a terminal");
    setLang("zh");
    expect(sheets.current!.title()).toBe("更新 vfox");
    expect(view()).toContain("该位置已有的文件会被替换。");
  });

  it("does not offer a release page that is no web address", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer({ plan: { ...plan, page: "javascript:alert(1)" } }));
    await settle();
    expect(view()).not.toContain("installRelease");
  });

  it("looks again where the release could not be looked for before, or another vfox is installed now", async () => {
    for (const before of [answer({ phase: "failed", plan: undefined, error: "no network" }), answer({ phase: "done" })]) {
      const asked = requests();
      openInstaller(false);
      await settle();
      asked[0].resolve(before);
      await settle();
      expect(asked.map((r) => r.path), before.phase).toEqual(["/api/vfox/installer", "/api/vfox/installer?refresh=true"]);
      expect(view()).toContain("Looking for the latest release…");
      // Looking again, which fails at once, says why, and does not look once more.
      asked[1].resolve(answer({ phase: "failed", plan: undefined, error: "no network" }));
      await settle();
      installerChanged();
      await settle();
      expect(asked.map((r) => r.path), before.phase).toEqual(["/api/vfox/installer", "/api/vfox/installer?refresh=true", "/api/vfox/installer"]);
      asked[2].resolve(answer({ phase: "failed", plan: undefined, error: "no network" }));
      await settle();
      expect(view()).toContain("no network");
      expect(view()).toContain(">Retry</button>");
      await press("installRetry");
      expect(asked[asked.length - 1].path).toBe("/api/vfox/installer?refresh=true");
      closeSheet();
    }
  });

  it("shows how it stands when it opens again, such as an install that failed, with the commands", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer({ phase: "failed", error: "the download does not match the sha256" }));
    await settle();
    expect(asked).toHaveLength(1);
    expect(view()).toContain("the download does not match the sha256");
    expect(view()).toContain("brew install vfox");
    expect(view()).toContain(">Close<");

    // Retry installs the same release again.
    await press("installRetry");
    expect(asked[1].body).toBe('{"version":"1.1.0"}');
    asked[1].resolve(answer({ phase: "downloading" }));
    await settle();
    expect(view()).toContain("Downloading vfox 1.1.0…");
  });

  it("looks again where the computer refuses to install the release again", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer({ phase: "failed", error: "lost" }));
    await settle();
    await press("installRetry");
    asked[1].reject(new ApiError("look for it again", 409));
    await settle();
    expect(asked[asked.length - 1].path).toBe("/api/vfox/installer?refresh=true");
    expect(showError).not.toHaveBeenCalled();
  });

  it("reads again what the computer plans where it refuses an install, and says why it refused otherwise", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer());
    await settle();
    await press("installConfirm");
    asked[1].reject(new ApiError("the release to install is not the one that was planned", 409));
    await settle();
    expect(asked[2].path).toBe("/api/vfox/installer");
    expect(showError).not.toHaveBeenCalled();
    asked[2].resolve(answer({ plan: { ...plan, version: "1.2.0" } }));
    await settle();
    expect(view()).toContain("vfox 1.2.0 from");
    await press("installConfirm");
    expect(asked[3].body).toBe('{"version":"1.2.0"}');
    asked[3].reject(new ApiError("vfox is being installed already", 400));
    await settle();
    expect(showError).toHaveBeenCalledWith("vfox is being installed already");
    expect(asked[4].path).toBe("/api/vfox/installer");
  });

  it("drops a read that an install overtook, and reads again", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer());
    await settle();
    installerChanged();
    await settle();
    await press("installConfirm");
    asked[2].resolve(answer({ phase: "downloading" }));
    await settle();
    // The read was asked before the install, and answers what was planned then.
    asked[1].resolve(answer());
    await settle();
    expect(view()).toContain("Downloading");
    expect(asked[3].path).toBe("/api/vfox/installer");
  });

  it("drops a read that the person had the computer look past", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer({ phase: "failed", error: "lost" }));
    await settle();
    installerChanged();
    await settle();
    await press("installRetry");
    // The computer refuses to install the plan again, while the read is on its way still.
    asked[2].reject(new ApiError("look for it again", 409));
    await settle();
    asked[1].resolve(answer({ phase: "failed", error: "lost" }));
    await settle();
    expect(view()).toContain("Looking for the latest release…");
    expect(asked.map((r) => r.path)).toHaveLength(4);
    expect(asked[3].path).toBe("/api/vfox/installer?refresh=true");
  });

  it("gives the focus to Close when the button that goes on with installing goes", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer());
    await settle();
    const focus = vi.fn();
    const button = { parentElement: { querySelector: (selector: string) => (selector === "#installClose" ? { focus } : null) } };
    const confirm = handlerOf(sheets.current?.body(closeSheet), 'id="installConfirm"') as unknown as (event: unknown) => void;
    confirm({ currentTarget: button });
    await settle();
    expect(focus).toHaveBeenCalledOnce();
    expect(asked[1].body).toBe('{"version":"1.1.0"}');
  });

  it("reads once more after a change that came while it read", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    for (let i = 0; i < 5; i++) installerChanged();
    await settle();
    expect(asked).toHaveLength(1);
    asked[0].resolve(answer());
    await settle();
    expect(asked).toHaveLength(2);
    asked[1].resolve(answer({ phase: "downloading" }));
    await settle();
    expect(asked).toHaveLength(2);
  });

  it("says why it cannot ask the computer, and asks again", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].reject(new ApiError("The computer cannot be reached.", 502));
    await settle();
    expect(view()).toContain("The computer cannot be reached.");
    expect(view()).not.toContain("Looking for the latest release…");
    expect(view()).toContain(">Retry</button>");
    await press("installRetry");
    expect(asked[1].path).toBe("/api/vfox/installer");
    asked[1].resolve(answer());
    await settle();
    expect(view()).toContain("vfox 1.1.0 from");
    expect(view()).not.toContain("cannot be reached");
  });

  it("keeps what it read when a later read fails", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer({ phase: "downloading", progress: 0.5 }));
    await settle();
    installerChanged();
    await settle();
    asked[1].reject(new ApiError("The computer cannot be reached.", 502));
    await settle();
    expect(view()).toContain("50%");
    expect(view()).toContain("cannot be reached");
  });

  it("says nothing of a terminal of the computer for another environment, and asks it there", async () => {
    state.environment = "wsl:Debian";
    shown = distribution();
    const asked = requests();
    openInstaller(false);
    await settle();
    asked[0].resolve(answer({ phase: "done", vfox: vfox({ availability: "ready" }) }));
    await settle();
    expect(view()).toContain("is installed at");
    expect(view()).not.toContain("Activate it");
    expect(view()).not.toContain("installTerminals");
  });

  it("takes no answer to what a dialog asked that was closed, and opened again since", async () => {
    const asked = requests();
    const reopen = async () => {
      closeSheet();
      openInstaller(false);
      await settle();
    };
    // A read of the first dialog is on its way as it closes.
    openInstaller(false);
    await settle();
    await reopen();
    expect(asked).toHaveLength(2);
    asked[0].resolve(answer({ phase: "failed", plan: undefined, error: "stale" }));
    await settle();
    expect(view()).toContain("Looking for the latest release…");
    asked[1].resolve(answer());
    await settle();
    expect(view()).toContain("vfox 1.1.0 from");
    // So is an install, which the computer refuses after.
    await press("installConfirm");
    await reopen();
    asked[3].resolve(answer());
    await settle();
    asked[2].reject(new ApiError("look for it again", 409));
    await settle();
    expect(view()).toContain("vfox 1.1.0 from");
    expect(asked.map((r) => [r.path, r.body])).toEqual([
      ["/api/vfox/installer", undefined],
      ["/api/vfox/installer", undefined],
      ["/api/vfox/installer", '{"version":"1.1.0"}'],
      ["/api/vfox/installer", undefined],
    ]);
  });

  it("is of no environment that is shown no longer", async () => {
    const asked = requests();
    openInstaller(false);
    await settle();
    closeSheet();
    forgetEnvironmentData();
    state.environment = "wsl:Debian";
    asked[0].resolve(answer());
    await settle();
    expect(state.installer.value).toBeNull();
    // A closed dialog reads nothing.
    installerChanged();
    update();
    await settle();
    expect(asked).toHaveLength(1);
  });
});

describe("what the pages offer", () => {
  it("is a button that installs, or updates, vfox", async () => {
    requests();
    const button = installButton(vfox({ availability: "outdated" }));
    expect(drawn(button)).toContain("Update vfox");
    expect(drawn(installButton(vfox()))).toContain("Install vfox");
    handlerOf(button, "data-install")!();
    expect(sheets.current!.title()).toBe("Update vfox");
  });

  it("is, on a computer without vfox, the installer, to look again and the guide", () => {
    const retry = vi.fn();
    handlerOf(computerBlock(vfox(), retry), "data-act")!();
    expect(retry).toHaveBeenCalledOnce();
    const block = drawn(computerBlock(vfox(), retry));
    expect(block).toContain("vfox is not installed");
    expect(block).toContain("data-install");
    expect(block).toContain(">Retry</button>");
    expect(block).toContain("href=https://vfox.dev/guides/quick-start.html");
    const broken = drawn(computerBlock(vfox({ availability: "broken", error: "exit status 2" }), retry));
    expect(broken).toContain("vfox does not respond");
    expect(broken).toContain("exit status 2");
  });

  // Each of the three has a turn of its own, in a box of its own that adds nothing to the row (ui.ts: stateBlock, state-motion.test.ts).
  it("holds the installer, the look again and the guide each in a box of its own, in the order of the page", () => {
    const block = drawn(computerBlock(vfox(), () => {})).replace(/\s+/g, " ");
    const held = [...block.matchAll(/<div class="stateaction" ?>(.*?)<\/div>/g)].map(([, button]) => button);
    expect(held).toHaveLength(3);
    expect(held[0]).toContain("data-install");
    expect(held[1]).toContain("data-act");
    expect(held[2]).toContain("data-guide");
  });

  // The block had a button that went to the field of the path of vfox in the settings, which saved it: the computer alone changes
  // the path now, and the block says so where it offered the button, in the language of the page.
  it("says that the path of vfox is set on the computer, and offers to set it nowhere here", () => {
    const missing = drawn(computerBlock(vfox(), () => {}));
    const broken = drawn(computerBlock(vfox({ availability: "broken", error: "exit status 2" }), () => {}));
    for (const block of [missing, broken]) {
      expect(block).not.toContain("data-locate");
      expect(block).not.toContain("Locate vfox");
      expect(block).toContain("data-install");
    }
    expect(missing).toContain("Install vfox 1.1.1 or newer, or set its path in the settings of vfox+ on the computer.");
    expect(broken).toContain("To use another vfox, set its path in the settings of vfox+ on the computer.");
    setLang("zh");
    expect(drawn(computerBlock(vfox(), () => {}))).toContain("请安装 vfox 1.1.1 或更新版本，或在电脑上的 vfox+ 设置中指定它的位置。");
    expect(drawn(computerBlock(vfox({ availability: "broken" }), () => {}))).toContain("要使用另一个 vfox，请在电脑上的 vfox+ 设置中填写它的路径。");
  });

  // The pages of the environments, drawn into elements that keep the templates.
  function drawPages() {
    const elements = new Map<string, Record<string, unknown>>();
    const element = (id: string) => {
      // The tile of the switcher turns in as another environment is shown (environments.ts: arrive), which looks for its icon.
      if (!elements.has(id))
        elements.set(id, { id, hidden: false, title: "", setAttribute: () => {}, classList: { toggle: () => {} }, querySelector: () => null, querySelectorAll: () => [] });
      return elements.get(id)!;
    };
    const classes = new Map<string, boolean>();
    vi.stubGlobal("document", {
      getElementById: element,
      body: { classList: { toggle: (name: string, on: boolean) => classes.set(name, on) } },
    });
    vi.mocked(render).mockReset();
    renderEnvironments();
    const template = (id: string) => vi.mocked(render).mock.calls.find((c) => (c[1] as unknown as { id: string }).id === id)?.[0];
    return { classes, hidden: (id: string) => element(id).hidden, template, into: (id: string) => drawn(template(id)) };
  }

  const inventoryOf = (status: VfoxStatus) => {
    state.inventory = { vfox: status, installed: { value: [] }, registry: { value: [] }, config: { value: [] } };
  };

  it("says, while the computer connects to an SSH host, that it is answered there", async () => {
    const build: Environment = { id: "ssh:0123456789ab", kind: "ssh", name: "Build box", running: false };
    shown = build;
    state.environment = build.id;
    state.environments = { discovering: false, environments: [computer, build] };
    expect(drawPages().into("envBlock")).toContain("enter it on the computer");
    const asked = requests();
    const connecting = startEnvironment(build.id);
    expect(drawPages().into("envBlock")).toContain("enter it on the computer");
    asked[0].resolve({ discovering: false, environments: [computer, { ...build, running: true }] });
    await connecting;
  });

  it("takes the place of the pages of a computer without vfox, which installs it", () => {
    inventoryOf(vfox());
    expect(drawPages().hidden("envBlock")).toBe(true);
    state.installable = true;
    const pages = drawPages();
    expect(pages.hidden("envBlock")).toBe(false);
    expect(pages.classes.get("env-blocked")).toBe(true);
    expect(pages.into("envBlock")).toContain("vfox is not installed");
    const asked = requests();
    handlerOf(pages.template("envBlock"), "data-act")!();
    expect(asked.map((r) => r.path)).toEqual(["/api/environments/refresh"]);
    // Its pages stay as they are for an older computer.
    state.installable = false;
    expect(drawPages().classes.get("env-blocked")).toBe(false);
    // A vfox that is too old is read, with the banner that updates it.
    state.installable = true;
    inventoryOf(vfox({ availability: "outdated", version: "1.0.13" }));
    const outdated = drawPages();
    expect(outdated.classes.get("env-blocked")).toBe(false);
    expect(outdated.into("envBanner")).toContain("Update vfox");
    expect(outdated.into("envBanner")).toContain("How to upgrade");
    state.installable = false;
    expect(drawPages().into("envBanner")).not.toContain("Update vfox");
  });

  it("installs vfox first in another environment that has none, and keeps what it did before for an older computer", () => {
    shown = distribution();
    state.environment = shown.id;
    state.environments = { discovering: false, environments: [computer, distribution({ vfox: vfox() })] };
    expect(chosenVfox()).toEqual(vfox());
    expect(findEnvironment(state.environments, shown.id).name).toBe("Debian");
    const before = drawPages().into("envBlock");
    expect(before).toContain("vfox is not installed in Debian");
    expect(before).toContain('class="btn primary"');
    expect(before).not.toContain("data-install");
    // Where it is not installed from here, its path is set on the computer, which the page says either way.
    expect(before).toContain("or set its path in the settings of vfox+ on the computer.");
    state.installable = true;
    const offered = drawPages().into("envBlock");
    expect(offered).toContain("data-install");
    expect(offered).toContain('class="btn tonal"');
    expect(offered).toContain("or set its path in the settings of vfox+ on the computer.");
    // The installer and the look again each come in on a turn of their own, in a box of each, the installer first (ui.ts: stateBlock).
    const held = [...offered.replace(/\s+/g, " ").matchAll(/<div class="stateaction" ?>(.*?)<\/div>/g)].map(([, button]) => button);
    expect(held).toHaveLength(2);
    expect(held[0]).toContain("data-install");
    expect(held[1]).toContain('class="btn tonal"');
    // Where it is not offered, the look again is the one button, in a box of its own.
    expect([...before.replace(/\s+/g, " ").matchAll(/<div class="stateaction" ?>/g)]).toHaveLength(1);
    // An environment that was not reached has nothing to install vfox in.
    state.environments = { discovering: false, environments: [computer, distribution({ vfox: vfox({ availability: "broken", error: "unreachable" }) })] };
    expect(drawPages().into("envBlock")).not.toContain("data-install");
  });
});
