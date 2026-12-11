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
import { bound, drawn } from "./fake-page";
import { openSheet, type Sheet } from "./overlay";
import { detect, type DetailState } from "./sdk-data";
import { detectedList, openLinkDetected } from "./sdk-found";
import { state } from "./state";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn() }));
vi.mock("./data", async (original) => ({ ...(await original<typeof import("./data")>()), loadTasks: vi.fn(async () => {}) }));
vi.mock("./sdk-data", async (original) => ({ ...(await original<typeof import("./sdk-data")>()), detect: vi.fn(), mayDetect: () => true }));
vi.mock("./system", () => ({ installAction: vi.fn(), reconcileSystem: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));

const go = {
  name: "go",
  detection: { status: "done", found: [{ version: "1.22.0", path: "/usr/local/go" }], error: "" },
  profileRead: true,
  linking: false,
} as unknown as DetailState;

const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
const close = vi.fn();
const view = () => sheet().body(close);
const link = (part: unknown) => (bound(part, "data-link=", "@click=") as () => Promise<void>)();

beforeEach(() => {
  vi.mocked(api).mockReset().mockResolvedValue({ id: 1 });
  vi.mocked(openSheet).mockReset();
  vi.mocked(showError).mockReset();
  close.mockReset();
  state.tasks = [];
  state.system.value = null;
});

// The link of an install that the plugin found closed the dialog first, and the reason of a refusal went by in a message.
describe("the dialog that links an install of the computer", () => {
  it("stays where the computer refuses the link, and says why", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("go already has a version 1.22.0 installed.", 400, "linkNameInstalled"));
    openLinkDetected(go);
    await link(view());
    expect(close).not.toHaveBeenCalled();
    expect(drawn(view())).toContain('id="linkProblem" role="alert">go already has a version 1.22.0 installed.');
    expect(showError).not.toHaveBeenCalled();
  });

  it("closes once the computer has taken the link, and waits meanwhile", async () => {
    let accept!: (answer: unknown) => void;
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => (accept = resolve)));
    openLinkDetected(go);
    const sent = link(view());
    await vi.waitFor(() => expect(api).toHaveBeenCalled());
    expect(close).not.toHaveBeenCalled();
    expect(bound(view(), "data-link=", "?disabled=")).toBe(true);
    accept({ id: 1 });
    await sent;
    expect(vi.mocked(api).mock.calls[0]).toEqual(["/api/tasks", { method: "POST", body: JSON.stringify({ operation: "link", sdk: "go", version: "1.22.0", path: "/usr/local/go" }) }]);
    expect(close).toHaveBeenCalledTimes(1);
  });

  it("forgets the reason once a link is sent again", async () => {
    vi.mocked(api).mockRejectedValueOnce(new ApiError("refused", 400));
    openLinkDetected(go);
    await link(view());
    expect(drawn(view())).toContain("refused");
    vi.mocked(api).mockResolvedValue({ id: 2 });
    await link(view());
    expect(drawn(view())).not.toContain("refused");
    expect(close).toHaveBeenCalledTimes(1);
  });
});

// A search for installs that failed left only the button that chooses a folder: neither the dialog nor the page could look again.
describe("a search for installs that failed", () => {
  const failed = { ...go, detection: { status: "error", found: [], error: "vfox did not answer in time, and was stopped." } } as unknown as DetailState;

  it("says why, with the button that looks again", () => {
    vi.mocked(detect).mockReset();
    const view = detectedList(failed, "detectedList");
    expect(drawn(view)).toContain("vfox did not answer in time, and was stopped.");
    (bound(view, "data-detect-again", "@click=") as () => void)();
    expect(detect).toHaveBeenCalledWith(failed);
  });
});

// The installs of other tools followed those that the plugin found with nothing that told them apart.
describe("the installs that other tools made", () => {
  it("have a heading of their own under those that the plugin found", () => {
    state.system.value = {
      vfox: { version: "1.1.1", availability: "ready" },
      scanning: false,
      plugins: [],
      suggestions: [],
      outside: [{ plugin: "go", added: true, commands: [], installs: [{ version: "1.21.0", path: "/opt/go1.21", sources: [{ id: "manual" }] }] }],
    };
    const shown = drawn(detectedList(go, "detectedList"));
    expect(shown).toContain('<h3 class="sectionlabel" id=detectedListOthers>Installed by other tools</h3>');
    expect(shown.indexOf("/usr/local/go")).toBeLessThan(shown.indexOf("Installed by other tools"));
    expect(shown.indexOf("Installed by other tools")).toBeLessThan(shown.indexOf("/opt/go1.21"));
  });
});

describe("the list of the installs on the page of a plugin", () => {
  // It has no dialog to stay in: the refusal is said in a message.
  it("says a refusal in a message", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("go already has a version 1.22.0 installed.", 400));
    await link(detectedList(go, "detectedList"));
    expect(showError).toHaveBeenCalledWith("go already has a version 1.22.0 installed.");
  });
});
