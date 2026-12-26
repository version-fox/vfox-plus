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
import { api, ApiError, showError, snack } from "./api";
import { backupSection, differenceText, exportSettings, importSettings, MAX_IMPORT_SIZE, REVOKE_AFTER_MS, type Difference } from "./backup";
import { allBound, drawn } from "./fake-page";
import { setLang, tf } from "./i18n";
import { openSheet, type Sheet } from "./overlay";
import { update } from "./render";
import { state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), snack: vi.fn(() => () => {}), showError: vi.fn() }));
vi.mock("./overlay", () => ({ openSheet: vi.fn() }));
vi.mock("./render", () => ({ update: vi.fn() }));

const sheet = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;
/** A file as the page reads one: its size in bytes, which the page looks at before anything, and its text, which it reads once it is not too large. */
const file = (text: string, size = new TextEncoder().encode(text).length) => ({ size, text: vi.fn(async () => text) }) as unknown as File;

beforeEach(() => {
  setLang("en");
  vi.mocked(api).mockReset();
  vi.mocked(snack).mockClear();
  vi.mocked(showError).mockReset();
  vi.mocked(openSheet).mockReset();
  vi.mocked(update).mockClear();
});

// What the computer says of an import that changes each setting that the settings page has a word for, and adds to the lists, the maps and
// the groups (core/settings Differences): the same cases as the test of the preview on the desktop (mygo/ui/backup_test.go), as the file
// writes them: a switch as true or false, a colour as the ARGB in hexadecimal without its leading zeros, the others by their names.
const IMPORT: Difference[] = [
  { field: "theme", was: "system", now: "dark" },
  { field: "useSystemColor", was: "true", now: "false" },
  { field: "seedColor", was: "ff6750a4", now: "ff7e57c2" },
  { field: "motion", was: "system", now: "reduced" },
  { field: "language", was: "system", now: "simplifiedChinese" },
  { field: "railExpanded", was: "false", now: "true" },
  { field: "overviewList", was: "false", now: "true" },
  { field: "lightweight", was: "false", now: "true" },
  { field: "editor", now: "code" },
  { field: "updateMirror", now: "https://gh-proxy.org/" },
  { field: "searches", subject: "java", now: "tem" },
  { field: "extraEnvironment", subject: "FOO", now: "bar" },
  { field: "projects", subject: "/work/app" },
  { field: "ignoredFindings", subject: "plugin-update" },
  { field: "groups", subject: "web", now: "nodejs@24" },
  { field: "groups", subject: "api", was: "maven@3.9.16", now: "maven@3.9.15" },
];

// The lines of those changes, as the desktop says them, but for the language of the application: this page titles that row by the
// application ("Application language", as the phone does), since it has the language of the page beside it, where the desktop says "Language".
const LINES: Record<"en" | "zh", string[]> = {
  en: [
    "Theme: System → Dark",
    "Use the desktop accent color: On → Off",
    "Color: #6750A4 → #7E57C2",
    "Animation: System → Reduced",
    "Application language: System → 简体中文",
    "Show labels: Off → On",
    "Overview: Map → List",
    "Lightweight mode: Off → On",
    "Editor command: — → code",
    "Update mirror: — → https://gh-proxy.org/",
    "Searches java: — → tem",
    "Environment variables FOO: — → bar",
    "Projects: + /work/app",
    "Ignored findings: + plugin-update",
    "Groups web: — → nodejs@24",
    "Groups api: maven@3.9.16 → maven@3.9.15",
  ],
  zh: [
    "主题：跟随系统 → 深色",
    "使用桌面强调色：开 → 关",
    "颜色：#6750A4 → #7E57C2",
    "动画：跟随系统 → 减弱",
    "应用语言：跟随系统 → 简体中文",
    "显示标签：关 → 开",
    "总览：地图 → 列表",
    "轻量模式：关 → 开",
    "编辑器命令：— → code",
    "更新镜像：— → https://gh-proxy.org/",
    "搜索 java：— → tem",
    "环境变量 FOO：— → bar",
    "项目：+ /work/app",
    "已忽略的发现：+ plugin-update",
    "分组 web：— → nodejs@24",
    "分组 api：maven@3.9.16 → maven@3.9.15",
  ],
};

describe("a change of an import in a line", () => {
  it("says a value that changed, one that was set, and one that was added, in the words of the settings page", () => {
    expect(differenceText({ field: "theme", was: "light", now: "dark" })).toBe("Theme: Light → Dark");
    expect(differenceText({ field: "theme", now: "dark" })).toBe("Theme: — → Dark");
    expect(differenceText({ field: "projects", subject: "/work/a" })).toBe("Projects: + /work/a");
    expect(differenceText({ field: "groups", subject: "web", now: "2" })).toBe("Groups web: — → 2");
  });

  it.each(["en", "zh"] as const)("says each change of an import as the settings page does, line by line, in %s", (language) => {
    expect(IMPORT).toHaveLength(16);
    setLang(language);
    IMPORT.forEach((one, at) => {
      const line = differenceText(one);
      expect(line, `${language}: ${one.field}`).toBe(LINES[language][at]);
      // The names of the file that have more than one word are in camel case, which no word of the page is; the others, one word, may be one.
      if (/[A-Z]/.test(one.field)) expect(line, `${language}: the name of the file`).not.toContain(one.field);
      for (const raw of ["true", "false", "ff7e57c2", "ff6750a4"]) expect(line, `${language}: a value as the file holds it`).not.toContain(raw);
    });
  });

  it("follows the language as the sheet draws it again, and shows none of the names of the file", async () => {
    vi.mocked(api).mockResolvedValue({ differences: IMPORT, applied: false });
    await importSettings(file("{}"), () => {});
    for (const language of ["en", "zh"] as const) {
      setLang(language);
      const shown = drawn(sheet().body(() => {}));
      for (const line of LINES[language]) expect(shown, line).toContain(line);
      for (const raw of ["seedColor", "useSystemColor", "railExpanded", "overviewList", "ignoredFindings", "extraEnvironment", "updateMirror"]) {
        expect(shown, `${language}: ${raw}`).not.toContain(raw);
      }
    }
  });

  it("says a colour as #RRGGBB of the RGB that the file holds, also where it writes it without its leading zeros", () => {
    const colour = (was: string, now: string) => differenceText({ field: "seedColor", was, now });
    expect(colour("ffffffff", "ff000000")).toBe("Color: #FFFFFF → #000000");
    // The file writes a number: the alpha and the red that are 0 are not written, and the colour is the same one.
    expect(colour("ff00", "7f0a0b0c")).toBe("Color: #00FF00 → #0A0B0C");
    expect(colour("0", "ff6750a4")).toBe("Color: #000000 → #6750A4");
    expect(differenceText({ field: "seedColor", now: "ff6750a4" })).toBe("Color: — → #6750A4");
  });

  it("says what the settings page has no word for as the file says it, and never a word of the table that the file did not mean", () => {
    // A setting of an application that is newer, and a value that is none of those that the page knows, are as the file has them.
    expect(differenceText({ field: "highContrast", was: "false", now: "true" })).toBe("highContrast: false → true");
    expect(differenceText({ field: "theme", was: "system", now: "midnight" })).toBe("Theme: System → midnight");
    expect(differenceText({ field: "language", was: "system", now: "klingon" })).toBe("Application language: System → klingon");
    expect(differenceText({ field: "seedColor", was: "ff6750a4", now: "teal" })).toBe("Color: #6750A4 → teal");
    expect(differenceText({ field: "seedColor", was: "1ffffffff", now: "ff6750a4" })).toBe("Color: 1ffffffff → #6750A4");
    expect(differenceText({ field: "lightweight", was: "false", now: "maybe" })).toBe("Lightweight mode: Off → maybe");
    // The names and the values of a file are no keys of a table that every object has.
    expect(differenceText({ field: "constructor", was: "toString", now: "__proto__" })).toBe("constructor: toString → __proto__");
    expect(differenceText({ field: "theme", was: "constructor", now: "__proto__" })).toBe("Theme: constructor → __proto__");
    expect(differenceText({ field: "toString", subject: "valueOf" })).toBe("toString: + valueOf");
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

  it("shows what a file would change before it changes anything, and sends the export as the object that it is", async () => {
    vi.mocked(api).mockResolvedValue({ differences: [{ field: "theme", was: "light", now: "dark" }], applied: false });
    await importSettings(file('{"a":1}'), () => {});
    // Not as a string that holds the file, whose quotes and line breaks would be escaped inside it: the computer takes an object as well.
    expect(api).toHaveBeenCalledWith("/api/backup", { method: "POST", body: JSON.stringify({ bundle: { a: 1 }, apply: false }) });
    expect(drawn(sheet().body(() => {}))).toContain("Theme: Light → Dark");
  });

  it("says in a message what the computer refused the file with, and opens no sheet", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("not an export", 400, "notExport"));
    await importSettings(file("{}"), () => {});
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
    expect(api).toHaveBeenLastCalledWith("/api/backup", { method: "POST", body: JSON.stringify({ bundle: {}, apply: true }) });
    expect(close).toHaveBeenCalled();
    expect(changed).toHaveBeenCalled();
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("Settings imported.");
    // The settings belong to the computer, not to the environment that is shown: the snack bar is of no environment, and names none, and it
    // goes by itself, as it does not stay.
    expect(vi.mocked(snack).mock.lastCall!.slice(3)).toEqual([]);
    vi.mocked(api).mockClear().mockResolvedValue({});
    (vi.mocked(snack).mock.lastCall![2] as () => void)();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/backup/undo", { method: "POST" }));
  });
});

// What the settings page does with what the computer answers to an import that is applied and to the Undo that takes it back (the desktop does the
// same: mygo/ui/backup.go applyImport). The computer answers that it changed nothing where the settings are as the file has them (`applied: false`),
// and answers 500 settingsNotSaved where it put the change in force and could not write the settings that say so: the change is made, and is
// used until vfox+ ends, so that the page goes on as for a change that was saved, and says what failed.
describe("applying an import", () => {
  const PREVIEW = { differences: [{ field: "theme", was: "light", now: "dark" }], applied: false };
  /** The words of the page for a change that was used and could not be saved, as the page has them from the answer of the computer. */
  const notSaved = (reason = "the disk is full") => new ApiError(tf("refusalSettingsNotSaved", { reason }), 500, "settingsNotSaved", { reason });

  /** Opens the sheet of an import of a file and presses Apply, which the computer answers with `answer` (an error where it is one). */
  async function applying(answer: unknown) {
    vi.mocked(api).mockResolvedValue(PREVIEW);
    const changed = vi.fn();
    await importSettings(file("{}"), changed);
    const close = vi.fn();
    const body = sheet().body(close);
    if (answer instanceof Error) vi.mocked(api).mockRejectedValue(answer);
    else vi.mocked(api).mockResolvedValue(answer);
    await (allBound(body, 'id="backupApply"', "@click=")[0] as () => Promise<void>)();
    return { changed, close, drawing: () => drawn(sheet().body(close)) };
  }

  it("says that nothing changes where the computer found the settings as the file has them, and offers no Undo", async () => {
    const { changed, close, drawing } = await applying({ differences: [], applied: false });
    // Another device imported the same file while the sheet was open: the sheet is done with, and nothing is said that was not so.
    expect(close).toHaveBeenCalledTimes(1);
    expect(snack).toHaveBeenCalledTimes(1);
    expect(vi.mocked(snack).mock.lastCall).toEqual(["Nothing changes."]);
    expect(showError).not.toHaveBeenCalled();
    // The page reads the settings again, which another device changed, and the sheet has no refusal.
    expect(changed).toHaveBeenCalledTimes(1);
    expect(drawing()).not.toContain("backupProblem");
  });

  it("says it in Chinese too, in the words of the desktop", async () => {
    setLang("zh");
    await applying({ differences: [], applied: false });
    expect(vi.mocked(snack).mock.lastCall).toEqual(["没有变更。"]);
  });

  it("offers Undo for an import that it applied, and for no other", async () => {
    await applying({ differences: [], applied: true });
    const [text, action, onclick] = vi.mocked(snack).mock.lastCall!;
    expect([text, action, typeof onclick]).toEqual(["Settings imported.", "Undo", "function"]);
  });

  it.each(["en", "zh"] as const)("goes on as for an import that was saved where the computer could not save the settings, and says what failed, in %s", async (language) => {
    setLang(language);
    const refusal = notSaved("the disk is full");
    const { changed, close, drawing } = await applying(refusal);
    // It was applied: the sheet is closed, the page reads the settings that the computer uses, and the Undo that takes it back is offered.
    expect(close).toHaveBeenCalledTimes(1);
    expect(changed).toHaveBeenCalledTimes(1);
    const [text, action, onclick, ...more] = vi.mocked(snack).mock.lastCall!;
    expect([text, action, typeof onclick, more]).toEqual([language === "en" ? "Settings imported." : "设置已导入。", language === "en" ? "Undo" : "撤销", "function", []]);
    // What failed is said, in the words of the computer for it, and the sheet shows no refusal: the import was not refused.
    expect(showError).toHaveBeenCalledTimes(1);
    expect(showError).toHaveBeenCalledWith(refusal.message);
    expect(refusal.message).toContain(language === "en" ? "Could not save the settings: the disk is full" : "无法保存设置：the disk is full");
    expect(drawing()).not.toContain("backupProblem");
  });

  it("takes the import back where the computer could not save the settings, as it does for one that was saved", async () => {
    const { changed } = await applying(notSaved());
    vi.mocked(api).mockReset().mockResolvedValue({});
    (vi.mocked(snack).mock.lastCall![2] as () => void)();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/backup/undo", { method: "POST" }));
    await vi.waitFor(() => expect(changed).toHaveBeenCalledTimes(2));
  });

  it("keeps the sheet open with the refusal where the computer refused the import, and reads and offers nothing", async () => {
    // A 500 of another code is a refusal too: only the answer that says that the settings were used and not saved is the import done.
    for (const refusal of [
      new ApiError("not an export", 400, "notExport"),
      new ApiError("The computer did not answer", 502),
      new ApiError("The body is too large", 413, "requestTooLarge"),
      new ApiError("The computer failed", 500, "serverFailed"),
      new ApiError("The computer failed", 500),
    ]) {
      vi.mocked(snack).mockClear();
      vi.mocked(showError).mockReset();
      const { changed, close, drawing } = await applying(refusal);
      expect(close, refusal.message).not.toHaveBeenCalled();
      expect(changed, refusal.message).not.toHaveBeenCalled();
      expect(snack, refusal.message).not.toHaveBeenCalled();
      expect(showError, refusal.message).not.toHaveBeenCalled();
      expect(drawing(), refusal.message).toContain(`<p class="t-label bad" id="backupProblem" role="alert">${refusal.message}</p>`);
    }
  });

  it("tells the page of what the computer did where the sheet was closed while it asked, which has nowhere to say it", async () => {
    vi.mocked(api).mockResolvedValue(PREVIEW);
    const changed = vi.fn();
    await importSettings(file("{}"), changed);
    const close = vi.fn();
    const body = sheet().body(close);
    let answer!: (value: unknown) => void;
    vi.mocked(api).mockImplementation(() => new Promise((resolve) => (answer = resolve)));
    const pressed = (allBound(body, 'id="backupApply"', "@click=")[0] as () => Promise<void>)();
    // The person closes the sheet before the computer answers: the import is made all the same, and can be taken back.
    sheet().onClose!();
    answer({ differences: [], applied: true });
    await pressed;
    expect(close).not.toHaveBeenCalled();
    expect(changed).toHaveBeenCalledTimes(1);
    expect(vi.mocked(snack).mock.lastCall![0]).toBe("Settings imported.");
  });
});

// The settings are the computer's, whichever environment is shown: what is said of an import names none.
describe("an import that is refused once another environment is shown", () => {
  it("is said as it is, as it is of no environment", async () => {
    vi.mocked(api).mockResolvedValue({ differences: [{ field: "theme", was: "light", now: "dark" }], applied: false });
    await importSettings(file("{}"), vi.fn());
    const body = sheet().body(() => {});
    state.environments = { environments: [{ id: "local", kind: "local", name: "", running: true }, { id: "wsl:Ubuntu", kind: "wsl", name: "Ubuntu", running: true }], discovering: false };
    try {
      vi.mocked(api).mockImplementation(async () => {
        state.environment = "wsl:Ubuntu";
        sheet().onClose!();
        throw new ApiError("The file is not an export.", 400);
      });
      await (allBound(body, 'id="backupApply"', "@click=")[0] as () => Promise<void>)();
      expect(vi.mocked(showError).mock.calls).toEqual([["The file is not an export."]]);
    } finally {
      state.environment = "local";
      state.environments = null;
    }
  });
});

describe("taking an import back", () => {
  /** Applies an import and presses the Undo that is offered, which the computer answers with `answer` (an error where it is one). */
  async function undoing(answer: unknown) {
    vi.mocked(api).mockResolvedValue({ differences: [{ field: "theme", was: "light", now: "dark" }], applied: false });
    const changed = vi.fn();
    await importSettings(file("{}"), changed);
    vi.mocked(api).mockResolvedValue({ differences: [], applied: true });
    await (allBound(sheet().body(() => {}), 'id="backupApply"', "@click=")[0] as () => Promise<void>)();
    changed.mockClear();
    vi.mocked(showError).mockReset();
    vi.mocked(update).mockClear();
    vi.mocked(api).mockReset();
    if (answer instanceof Error) vi.mocked(api).mockRejectedValue(answer);
    else vi.mocked(api).mockResolvedValue(answer);
    (vi.mocked(snack).mock.lastCall![2] as () => void)();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/backup/undo", { method: "POST" }));
    // The answer settles in the microtasks that follow the request.
    await new Promise((resolve) => setTimeout(resolve, 0));
    return changed;
  }

  it("reads the settings again, which are as they were", async () => {
    const changed = await undoing({ differences: [], applied: true });
    expect(changed).toHaveBeenCalledTimes(1);
    expect(update).toHaveBeenCalledTimes(1);
    expect(showError).not.toHaveBeenCalled();
  });

  it("goes on as for settings that were saved where the computer could not save the ones that it put back, and says what failed", async () => {
    const refusal = new ApiError(tf("refusalSettingsNotSaved", { reason: "the disk is full" }), 500, "settingsNotSaved", { reason: "the disk is full" });
    const changed = await undoing(refusal);
    // They are as they were whatever came of the save, and the record of the import is gone with them: the page shows them as they are.
    expect(changed).toHaveBeenCalledTimes(1);
    expect(update).toHaveBeenCalledTimes(1);
    expect(showError).toHaveBeenCalledTimes(1);
    expect(showError).toHaveBeenCalledWith("Could not save the settings: the disk is full. The change is used until vfox+ ends.");
  });

  it("says why and reads nothing where there is nothing to take back, as the settings changed since", async () => {
    const changed = await undoing(new ApiError("Not undone: it was changed since", 409, "nothingToUndo"));
    expect(showError).toHaveBeenCalledWith("Not undone: it was changed since");
    expect(changed).not.toHaveBeenCalled();
    expect(update).not.toHaveBeenCalled();
  });

  it("says why and reads nothing where the computer cannot be reached", async () => {
    const changed = await undoing(new ApiError("The computer did not answer", 502));
    expect(showError).toHaveBeenCalledWith("The computer did not answer");
    expect(changed).not.toHaveBeenCalled();
    expect(update).not.toHaveBeenCalled();
  });
});

// A file is read whole into memory, and sent to the computer, which takes a body of 1 MiB at the most (mygo/pair/limits.go) and an export
// of 1 MiB at the most (core/settings MaxExportSize): the desktop reads no more than that and one byte beyond it.
describe("the file of an import", () => {
  const NOT_AN_EXPORT = "This file is not an export of vfox+ settings.";

  it("has the size that the computer takes", () => {
    expect(MAX_IMPORT_SIZE).toBe(1024 * 1024);
  });

  it("is refused above that before it is read, in the words of the desktop, and the computer is not asked", async () => {
    const huge = file("{}", MAX_IMPORT_SIZE + 1);
    await importSettings(huge, () => {});
    expect(showError).toHaveBeenCalledWith(NOT_AN_EXPORT);
    expect(huge.text).not.toHaveBeenCalled();
    expect(api).not.toHaveBeenCalled();
    expect(openSheet).not.toHaveBeenCalled();
  });

  it("is read at that size, which the computer takes", async () => {
    vi.mocked(api).mockResolvedValue({ differences: [], applied: false });
    const edge = file("{}", MAX_IMPORT_SIZE);
    await importSettings(edge, () => {});
    expect(edge.text).toHaveBeenCalledTimes(1);
    expect(showError).not.toHaveBeenCalled();
    expect(openSheet).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["en", NOT_AN_EXPORT],
    ["zh", "此文件不是 vfox+ 设置的导出文件。"],
  ] as const)("is no export where its text is no JSON, which the page says in %s without asking the computer", async (language, words) => {
    setLang(language);
    for (const text of ["not a file of settings", "", "{", '{"a":1}}', "<html></html>"]) {
      vi.mocked(showError).mockReset();
      await importSettings(file(text), () => {});
      expect(showError, JSON.stringify(text)).toHaveBeenCalledWith(words);
    }
    expect(api).not.toHaveBeenCalled();
    expect(openSheet).not.toHaveBeenCalled();
  });

  it("says in a message that the file could not be read where it cannot", async () => {
    const unreadable = { size: 10, text: vi.fn(async () => Promise.reject(new Error("The file could not be read"))) } as unknown as File;
    await importSettings(unreadable, () => {});
    expect(showError).toHaveBeenCalledWith("The file could not be read");
    expect(api).not.toHaveBeenCalled();
  });

  // The export of 5000 projects and 200 groups that the desktop writes with its indentation is some hundreds of KB; escaped inside a string
  // it grows by a byte for each quote and each line break, which took a file that the computer accepts over the limit of its body (413).
  it("is sent as the object that it holds, for the preview and for the apply, so that a file under the limit is under it as a request", async () => {
    const projects = Array.from({ length: 9_500 }, (_, at) => ({ path: "/work/project-" + at, name: "project-" + at, group: "backend" }));
    const bundle = { settings: { theme: "dark" }, projects };
    const text = JSON.stringify(bundle, null, 2);
    expect(text.length, "the file is under the limit").toBeLessThan(MAX_IMPORT_SIZE);
    expect(JSON.stringify({ bundle: text, apply: true }).length, "as a string it would not be").toBeGreaterThan(MAX_IMPORT_SIZE);
    vi.mocked(api).mockResolvedValue({ differences: [{ field: "theme", was: "light", now: "dark" }], applied: false });
    await importSettings(file(text), () => {});
    const preview = vi.mocked(api).mock.lastCall![1]!.body as string;
    expect(preview.length).toBeLessThan(MAX_IMPORT_SIZE);
    expect(JSON.parse(preview)).toEqual({ bundle, apply: false });
    vi.mocked(api).mockResolvedValue({ differences: [], applied: true });
    await (allBound(sheet().body(() => {}), 'id="backupApply"', "@click=")[0] as () => Promise<void>)();
    const applied = vi.mocked(api).mock.lastCall![1]!.body as string;
    expect(applied.length).toBeLessThan(MAX_IMPORT_SIZE);
    expect(JSON.parse(applied)).toEqual({ bundle, apply: true });
  });

  it("is sent as it is read, whatever it holds: a text that is a string, a number, a list or nothing is the computer's to refuse", async () => {
    vi.mocked(api).mockResolvedValue({ differences: [], applied: false });
    for (const text of ['"a string"', "12", "[1,2]", "null", "true"]) {
      vi.mocked(api).mockClear();
      await importSettings(file(text), () => {});
      expect(JSON.parse(vi.mocked(api).mock.lastCall![1]!.body as string).bundle, text).toEqual(JSON.parse(text));
    }
  });
});

describe("the file that an export saves", () => {
  let clicked: string[];
  let revoked: string[];

  beforeEach(() => {
    clicked = [];
    revoked = [];
    vi.useFakeTimers();
    vi.stubGlobal("window", globalThis);
    vi.stubGlobal("document", {
      createElement: () => ({ click() { clicked.push("click"); }, remove() {} }),
      body: { appendChild() {} },
    });
    vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:settings");
    vi.spyOn(URL, "revokeObjectURL").mockImplementation((address) => void revoked.push(address));
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  // Firefox and Safari read the file after the click returned: an address that was revoked by then cancelled the download.
  it("keeps its address for ten seconds after the click, and revokes it then, which frees what it holds", async () => {
    vi.mocked(api).mockResolvedValue({ settings: {} });
    await exportSettings();
    expect(clicked).toEqual(["click"]);
    expect(REVOKE_AFTER_MS).toBe(10_000);
    vi.advanceTimersByTime(0);
    expect(revoked).toEqual([]);
    vi.advanceTimersByTime(REVOKE_AFTER_MS - 1);
    expect(revoked).toEqual([]);
    vi.advanceTimersByTime(1);
    expect(revoked).toEqual(["blob:settings"]);
  });
});
