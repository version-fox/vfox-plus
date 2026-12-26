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
import { api, ApiError, errorText, failureOf, showError } from "./api";
import { bound, drawn, overlaidPage } from "./fake-page";
import { setLang, t } from "./i18n";
import { openSheet, type Sheet } from "./overlay";
import { registryPage } from "./registry";
import { validSpec } from "./sdk-dialogs";

vi.mock("./overlay", () => ({ openSheet: vi.fn(), openMenu: vi.fn() }));
vi.mock("./data", () => ({ loadInventory: vi.fn(), loadTasks: vi.fn(), onTasks: vi.fn(), reloadRegistry: vi.fn() }));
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

  // What has no JSON of the application is a line of plain text that a person can read, said as it is, or nothing (see below).
  it("is said as it is where it is a short line of plain text, and not at all where it is anything else", () => {
    expect(errorText("Method not allowed.\n")).toBe("Method not allowed.");
    expect(errorText('{"message":"no"}')).toBe("");
    expect(errorText("null")).toBe("");
    expect(errorText("")).toBe("");
  });
});

// The documents put a reverse proxy, a tunnel or the gateway in front of the application, and what the gateway passes on is what
// the application said: the 502 or the 504 of a proxy, or the 413 of nginx for a plugin above its limit of 1 MiB, reached the toast
// as the source of an HTML page, a 200 that is a page of sign-in as the SyntaxError of the browser, and a connection that was cut
// as "Failed to fetch", in English in the Chinese interface and in another text in each browser.
describe("an answer that is not the JSON of the application", () => {
  afterEach(() => setLang("en"));

  const nginx = (status: number) =>
    new Response(
      `<!DOCTYPE html>\n<html>\n<head><title>${status} Bad Gateway</title></head>\n<body>\n<center><h1>${status} Bad Gateway</h1></center>\n<hr><center>nginx/1.24.0 (Ubuntu)</center>\n</body>\n</html>\n`,
      { status, headers: { "Content-Type": "text/html" } },
    );
  const answering = (answer: () => Response | Promise<Response>) => vi.stubGlobal("fetch", vi.fn(async () => answer()));
  // What the page says of the call that "Reinstall" makes.
  const said = async () => {
    const error = await api("/api/tasks", { method: "POST", body: "{}" }).then(
      () => new Error("no error"),
      (failure: unknown) => failure,
    );
    expect(error).toBeInstanceOf(ApiError);
    return error as ApiError;
  };

  it("is said by its status where a proxy answers with a page, and not by the source of the page", async () => {
    answering(() => nginx(502));
    const error = await said();
    expect([error.message, error.status]).toEqual(["Request failed (502).", 502]);
    setLang("zh");
    expect((await said()).message).toBe("请求失败（502）。");
    // A page of 40 KB does not fill the toast.
    answering(() => new Response("<html>" + "x".repeat(40 * 1024) + "</html>", { status: 500, headers: { "Content-Type": "text/html" } }));
    expect((await said()).message).toBe("请求失败（500）。");
  });

  it("is said as it is where it is a short line of plain text, which is words and not a page", async () => {
    answering(() => new Response("Too Many Requests\n", { status: 429, headers: { "Content-Type": "text/plain; charset=utf-8" } }));
    expect([(await said()).message, (await said()).status]).toEqual(["Too Many Requests", 429]);
  });

  it("is said by its status where it is JSON that is not the refusal of the application, or plain text that is no words", async () => {
    const bodies: [string, string][] = [
      ['{"message":"boom"}', "application/json"],
      ['{"message":"boom"}', "text/plain"],
      ["null", "application/json"],
      ["", "text/plain"],
      ["<html><body>login</body></html>", "text/plain"],
      ["Gateway Timeout\nupstream timed out after 60 s\n  at proxy.go:123", "text/plain"],
      ["x".repeat(500), "text/plain"],
      ["Bad Gateway", "application/octet-stream"],
    ];
    for (const [body, type] of bodies) {
      answering(() => new Response(body, { status: 500, headers: { "Content-Type": type } }));
      expect((await said()).message, `${type}: ${body.slice(0, 20)}`).toBe("Request failed (500).");
    }
  });

  it("is still the message in the language of the page where it is the refusal of the application, with a code", async () => {
    setLang("zh");
    answering(() => new Response(JSON.stringify({ error: "The computer did not answer in time.", code: "timeout" }), { status: 504, headers: { "Content-Type": "application/json" } }));
    const error = await said();
    expect([error.message, error.status, error.code]).toEqual(["电脑没有及时响应。如果你要求的是修改，它可能仍会执行。", 504, "timeout"]);
  });

  it("says that the connection was lost where there is no answer, in the language of the page, as the same error", async () => {
    answering(() => Promise.reject(new TypeError("Failed to fetch")));
    const error = await said();
    expect([error.message, error.status]).toEqual(["The connection to the computer was lost. Check the network, and that vfox+ runs on the computer.", 0]);
    setLang("zh");
    expect((await said()).message).toBe("与电脑的连接已中断。请检查网络，并确认电脑上的 vfox+ 正在运行。");
    // The browsers say it in other words: none of them reaches the page.
    for (const raw of ["NetworkError when attempting to fetch resource.", "Load failed"]) {
      answering(() => Promise.reject(new TypeError(raw)));
      expect((await said()).message).not.toContain(raw);
    }
  });

  it("says that the answer cannot be read where a 200 is not JSON, such as the page of a sign-in that a proxy shows", async () => {
    answering(() => new Response("<html>login</html>", { status: 200, headers: { "Content-Type": "text/html" } }));
    const error = await said();
    expect(error.message).toBe("The answer is not from vfox+ and cannot be read. Something between this page and the computer may have answered instead.");
    expect(error.message).not.toContain("Unexpected token");
    setLang("zh");
    expect((await said()).message).toBe("收到的回答不是来自 vfox+，无法读取。可能是此页面与电脑之间的某个环节作了回答。");
  });

  it("says that the connection was lost where it breaks while the answer arrives", async () => {
    const cut = new Response(
      new ReadableStream({
        start(stream) {
          stream.error(new TypeError("network error"));
        },
      }),
      { status: 200 },
    );
    answering(() => cut);
    expect((await said()).message).toContain("connection to the computer was lost");
    // And a refusal whose body does not arrive is said by its status.
    answering(
      () =>
        new Response(
          new ReadableStream({
            start(stream) {
              stream.error(new TypeError("network error"));
            },
          }),
          { status: 503 },
        ),
    );
    expect((await said()).message).toBe("Request failed (503).");
  });

  it("is said the same for the plugin that is uploaded: its dialog says what the page says of any other call", async () => {
    const on = overlaidPage();
    vi.stubGlobal("document", on.page);
    vi.stubGlobal("window", { setTimeout: () => 0, clearTimeout: () => {} });
    const upload = async (answer: () => Response | Promise<Response>) => {
      answering(answer);
      vi.mocked(openSheet).mockClear();
      const add = bound(registryPage(), 'id="addPluginBtn"', "@click=") as () => void;
      add();
      const sheet = vi.mocked(openSheet).mock.lastCall![0] as Sheet;
      const send = bound(sheet.body(() => {}), 'id="addFile"', "@change=") as (event: unknown) => Promise<void>;
      await send({ target: { files: [new Blob(["-- a plugin"])] } });
      return drawn(sheet.body(() => {}));
    };
    // The 413 of nginx for a file above its limit, and a connection that was cut.
    expect(await upload(() => nginx(413))).toContain('role="alert">Request failed (413).</div>');
    expect(await upload(() => Promise.reject(new TypeError("Failed to fetch")))).toContain("connection to the computer was lost");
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
