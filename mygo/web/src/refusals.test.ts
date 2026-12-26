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

import { afterEach, describe, expect, it } from "vitest";
import { ApiError, plainTextOf, refused, refusalOf } from "./api";
import { setLang } from "./i18n";
import { refusalText } from "./refusals";

afterEach(() => setLang("en"));

const port = { message: "Choose a port between 1024 and 65535.", code: "invalidPort", params: { min: "1024", max: "65535" } };

describe("a refusal", () => {
  it("is said in the language of the page, by its code and the values that it names", () => {
    expect(refusalText(port)).toBe("Choose a port between 1024 and 65535.");
    setLang("zh");
    expect(refusalText(port)).toBe("请选择 1024 到 65535 之间的端口。");
    expect(refusalText({ message: "x", code: "linkNameInstalled", params: { sdk: "nodejs", name: "24.11.1" } })).toBe("已安装了名为 24.11.1 的 nodejs 版本。");
    expect(refusalText({ message: "x", code: "variableNotAddress", params: { key: "VFOX_NODEJS_MIRROR" } })).toBe("VFOX_NODEJS_MIRROR 必须是以 http:// 或 https:// 开头的地址。");
    expect(refusalText({ message: "x", code: "pluginSourceRefused" })).toBe("只能从插件库或网址添加插件，不能使用电脑上的文件。");
  });

  it("says why a group or a backup was refused, in both languages", () => {
    const codes: [string, string, string][] = [
      ["groupNameEmpty", "Give the group a name.", "请给分组起个名字。"],
      ["groupNameLong", "The name of the group is too long.", "分组名称太长。"],
      ["groupNameTaken", "Another group has this name.", "已有另一个分组使用这个名称。"],
      ["noSuchGroup", "That group is not in the list.", "列表中没有这个分组。"],
      ["planEmpty", "The plan has nothing to do.", "计划无事可做。"],
      ["noSuchPlanRun", "The computer no longer keeps this plan.", "电脑已不再保存这个计划。"],
      ["planUndone", "This plan was taken back already.", "这个计划已经撤销过了。"],
      ["notExport", "This file is not an export of vfox+ settings.", "此文件不是 vfox+ 设置的导出文件。"],
      // The undo of an import that the settings changed after: the words that the desktop says of the same (undoChangedSince).
      ["nothingToUndo", "Not undone: it was changed since", "未撤销：这期间它又被改过"],
    ];
    for (const [code, en, zh] of codes) {
      expect(refusalText({ message: "x", code })).toBe(en);
      setLang("zh");
      expect(refusalText({ message: "x", code })).toBe(zh);
      setLang("en");
    }
  });

  // A change of the settings that the computer uses and could not save says so, with why, and not that it was saved.
  it("says that the settings could not be saved, and why", () => {
    const unsaved = { message: "x", code: "settingsNotSaved", params: { reason: "permission denied" } };
    expect(refusalText(unsaved)).toBe("Could not save the settings: permission denied. The change is used until vfox+ ends.");
    setLang("zh");
    expect(refusalText(unsaved)).toBe("无法保存设置：permission denied。这项更改在 vfox+ 退出前仍然有效。");
  });

  // Another device does not change the program that vfox+ runs: the computer says so, and the page says where it is changed.
  it("says that the vfox executable and the environment variables are changed on the computer", () => {
    const refused = { message: "x", code: "changeOnComputer" };
    expect(refusalText(refused)).toBe("The vfox executable and the environment variables can only be changed on the computer.");
    setLang("zh");
    expect(refusalText(refused)).toBe("vfox 可执行文件和环境变量只能在电脑上修改。");
  });

  it("puts a value as it is, whatever it looks like", () => {
    expect(refusalText({ message: "x", code: "noDirectory", params: { path: "C:\\Users\\$1\\$&" } })).toBe("The folder C:\\Users\\$1\\$& does not exist.");
  });

  it("is said by its message where there is no code, the code is not known, or it has no words", () => {
    for (const code of [undefined, "", "somethingNew", "serverFailed", "constructor", "__proto__", "toString"]) {
      setLang("zh");
      expect(refusalText({ message: "vfox exited with code 1", code }), String(code)).toBe("vfox exited with code 1");
    }
  });

  it("is said by its message where it lacks a value that its words need", () => {
    expect(refusalText({ message: "Choose a port.", code: "invalidPort", params: { min: "1024" } })).toBe("Choose a port.");
    expect(refusalText({ message: "Choose a port.", code: "invalidPort" })).toBe("Choose a port.");
  });
});

describe("the body of an answer that refused", () => {
  it("has its message, its code and its values", () => {
    expect(refusalOf(JSON.stringify({ error: port.message, code: port.code, params: port.params }))).toEqual(port);
    expect(refusalOf('{"error":"vfox exited with code 1"}')).toEqual({ message: "vfox exited with code 1" });
  });

  it("keeps the values that are text, and leaves out the others", () => {
    expect(refusalOf('{"error":"x","code":"noDirectory","params":{"path":"/tmp","n":3,"list":["a"],"none":null}}')).toEqual({
      message: "x",
      code: "noDirectory",
      params: { path: "/tmp" },
    });
    expect(refusalOf('{"error":"x","code":7,"params":"nothing"}')).toEqual({ message: "x" });
    expect(refusalOf('{"error":"x","code":""}')).toEqual({ message: "x" });
  });

  // What is not the JSON of the application is not its refusal: the whole body as the message put the source of the page of a
  // proxy in the toast.
  it("is none where it is not the JSON of the application", () => {
    for (const body of ["Method not allowed.\n", '{"message":"no"}', "null", "[]", "", "<html>login</html>", '{"error":7}']) {
      expect(refusalOf(body), body).toBeNull();
    }
  });
});

describe("the plain text of an answer that is no refusal", () => {
  // What a reverse proxy or an older application writes for a person is short, and said as it is.
  it("is said as it is where it is a short line of text/plain", () => {
    expect(plainTextOf("Method not allowed.\n", "text/plain")).toBe("Method not allowed.");
    expect(plainTextOf("  Too Many Requests  ", "text/plain; charset=utf-8")).toBe("Too Many Requests");
    expect(plainTextOf("404 page not found\n", "TEXT/PLAIN")).toBe("404 page not found");
    expect(plainTextOf("x".repeat(200), "text/plain")).toBe("x".repeat(200));
  });

  it("is not said where it is of another type, empty, long, in several lines, markup, or JSON", () => {
    expect(plainTextOf("Bad Gateway", "text/html")).toBe("");
    expect(plainTextOf("Bad Gateway", "application/json")).toBe("");
    expect(plainTextOf("Bad Gateway", "")).toBe("");
    expect(plainTextOf("   \n", "text/plain")).toBe("");
    expect(plainTextOf("x".repeat(201), "text/plain")).toBe("");
    expect(plainTextOf("first\nsecond", "text/plain")).toBe("");
    expect(plainTextOf("<html>login</html>", "text/plain")).toBe("");
    expect(plainTextOf('{"message":"no"}', "text/plain")).toBe("");
    expect(plainTextOf("[1, 2]", "text/plain")).toBe("");
    expect(plainTextOf("null", "text/plain")).toBe("");
  });
});

describe("the error of an answer that refused", () => {
  const answer = (body: unknown, status: number) => new Response(typeof body === "string" ? body : JSON.stringify(body), { status });

  it("says it in the language of the page, and keeps what the computer said of why", async () => {
    setLang("zh");
    const error = await refused(answer({ error: "A version of nodejs called 24.11.1 is installed.", code: "linkNameInstalled", params: { sdk: "nodejs", name: "24.11.1" } }, 400));
    expect(error).toBeInstanceOf(ApiError);
    expect(error.message).toBe("已安装了名为 24.11.1 的 nodejs 版本。");
    expect([error.status, error.code, error.params]).toEqual([400, "linkNameInstalled", { sdk: "nodejs", name: "24.11.1" }]);
  });

  it("says the message of what is passed on as it is", async () => {
    setLang("zh");
    const error = await refused(answer({ error: "exit status 1: no such file" }, 502));
    expect([error.message, error.status, error.code]).toEqual(["exit status 1: no such file", 502, undefined]);
    expect((await refused(answer("Not paired. Open a pairing link first.\n", 401))).message).toBe("Not paired. Open a pairing link first.");
  });

  it("says that it failed, with the status, where there is nothing else to say", async () => {
    expect((await refused(answer("", 500))).message).toBe("Request failed (500).");
    setLang("zh");
    expect((await refused(answer({ message: "boom" }, 500))).message).toBe("请求失败（500）。");
  });
});
