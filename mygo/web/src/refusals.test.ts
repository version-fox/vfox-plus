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
import { ApiError, refused, refusalOf } from "./api";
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

  it("is all of it as the message where it is no refusal", () => {
    expect(refusalOf("Method not allowed.\n")).toEqual({ message: "Method not allowed." });
    expect(refusalOf('{"message":"no"}')).toEqual({ message: '{"message":"no"}' });
    expect(refusalOf("null")).toEqual({ message: "null" });
    expect(refusalOf("")).toEqual({ message: "" });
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

  it("says that it failed where there is nothing else to say", async () => {
    expect((await refused(answer("", 500))).message).toBe("Request failed.");
  });
});
