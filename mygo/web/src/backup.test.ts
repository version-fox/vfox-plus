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
import { api, ApiError, showError, snack } from "./api";
import { backupSection, differenceText, importSettings } from "./backup";
import { drawn } from "./fake-page";
import { setLang } from "./i18n";
import { openSheet, type Sheet } from "./overlay";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), snack: vi.fn(() => () => {}), showError: vi.fn() }));
vi.mock("./overlay", () => ({ openSheet: vi.fn() }));

const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
const file = (text: string) => ({ text: async () => text }) as File;

beforeEach(() => {
  setLang("en");
  vi.mocked(api).mockReset();
  vi.mocked(snack).mockClear();
  vi.mocked(showError).mockReset();
  vi.mocked(openSheet).mockReset();
});

describe("a change of an import in a line", () => {
  it("says a value that changed, one that was set, and one that was added", () => {
    expect(differenceText({ field: "theme", was: "light", now: "dark" })).toBe("theme: light → dark");
    expect(differenceText({ field: "theme", now: "dark" })).toBe("theme: — → dark");
    expect(differenceText({ field: "projects", subject: "/work/a" })).toBe("projects: + /work/a");
    expect(differenceText({ field: "groups", subject: "web", now: "2" })).toBe("groups web: — → 2");
  });
});

describe("the backup of the settings", () => {
  it("offers to export and to import", () => {
    const page = drawn(backupSection(() => {}));
    expect(page).toContain("Export settings");
    expect(page).toContain("Import settings");
    expect(page).toContain("#i-upload-file");
    expect(page).toContain("#i-file-open");
  });

  it("shows what a file would change before it changes anything, and says it is not an export where it is none", async () => {
    vi.mocked(api).mockResolvedValue({ differences: [{ field: "theme", was: "light", now: "dark" }], applied: false });
    await importSettings(file('{"a":1}'), () => {});
    expect(api).toHaveBeenCalledWith("/api/backup", { method: "POST", body: JSON.stringify({ bundle: '{"a":1}', apply: false }) });
    expect(drawn(sheet().body(() => {}))).toContain("theme: light → dark");
    vi.mocked(openSheet).mockReset();
    vi.mocked(api).mockRejectedValue(new ApiError("not an export", 400, "notExport"));
    await importSettings(file("x"), () => {});
    expect(showError).toHaveBeenCalledWith("not an export");
    expect(openSheet).not.toHaveBeenCalled();
  });

  it("applies it where the person says so, with Undo that takes it back", async () => {
    vi.mocked(api).mockResolvedValue({ differences: [{ field: "theme", was: "light", now: "dark" }], applied: false });
    const changed = vi.fn();
    await importSettings(file("{}"), changed);
    const close = vi.fn();
    const apply = sheet().body(close);
    vi.mocked(api).mockResolvedValue({ differences: [], applied: true });
    const { allBound } = await import("./fake-page");
    await (allBound(apply, 'id="backupApply"', "@click=")[0] as () => Promise<void>)();
    expect(api).toHaveBeenLastCalledWith("/api/backup", { method: "POST", body: JSON.stringify({ bundle: "{}", apply: true }) });
    expect(close).toHaveBeenCalled();
    expect(changed).toHaveBeenCalled();
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("Settings imported.");
    vi.mocked(api).mockClear().mockResolvedValue({});
    (vi.mocked(snack).mock.lastCall![2] as () => void)();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/backup/undo", { method: "POST" }));
  });
});
