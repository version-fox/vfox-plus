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
import { ApiError, showError, snack, type Plan, type Task } from "./api";
import { bound, drawn } from "./fake-page";
import { setLang, t } from "./i18n";
import { openSheet, type Sheet } from "./overlay";
import { applyPlan, openPlan, previewPlan } from "./plan";
import { state } from "./state";

// What the computer answers where a plan is refused, as the page says it: the calls of the plan go through the real `api`, over a `fetch` that
// answers as the computer, the gateway and a proxy in front of them do (docs/en/dev/remote-protocol.md, "Groups, backup and plan"): the
// preview and the application answer 502 where vfox cannot say what is installed and 504 where it does not answer in time, and the undo
// answers 409 where the plan was taken back already (it answered 400). Each is said in the words of the page, in the language of the page.

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), showError: vi.fn(), snack: vi.fn(() => () => {}) }));
vi.mock("./overlay", () => ({ openSheet: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn() }));

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
const page = (status: number) =>
  new Response(`<html><head><title>${status}</title></head><body><center><h1>${status}</h1></center><hr><center>nginx</center></body></html>`, {
    status,
    headers: { "Content-Type": "text/html" },
  });
const plan = (extra: Partial<Plan> = {}): Plan => ({ plugins: [], versions: [], uses: [], env: [], conflicts: [], problems: [], commands: [], ...extra });
const ended = (id: number): Task => ({ id, operation: "install", sdk: "nodejs", version: "22", status: "succeeded" }) as Task;

/** Has the calls of the page answered by `routes`, by the address of each, and an empty list for any other. */
const answering = (routes: Record<string, () => Response>) =>
  vi.stubGlobal("fetch", vi.fn(async (address: string) => (routes[address] ?? (() => json(200, [])))()));

beforeEach(() => {
  setLang("en");
  state.environment = "local";
  vi.mocked(showError).mockClear();
  vi.mocked(snack).mockClear();
  vi.mocked(openSheet).mockReset();
});

afterEach(() => {
  setLang("en");
  vi.unstubAllGlobals();
});

// What the computer or a proxy answers where vfox does not: by the status, the body, and the words of each language that a person reads.
const REFUSED: { name: string; answer: () => Response; status: number; en: string; zh: string }[] = [
  {
    name: "the computer, which did not answer in time",
    answer: () => json(504, { error: "vfox did not answer in time.", code: "timeout" }),
    status: 504,
    en: "The computer did not answer in time. If you asked for a change, it may still happen.",
    zh: "电脑没有及时响应。如果你要求的是修改，它可能仍会执行。",
  },
  {
    name: "the computer, which stopped vfox for it did not answer in time",
    answer: () => json(502, { error: "vfox did not answer in time, and was stopped.", code: "vfoxTimedOut" }),
    status: 502,
    en: "vfox did not answer in time, and was stopped.",
    zh: "vfox 没有及时回应，已停止。",
  },
  {
    name: "the computer, whose environment does not run",
    answer: () => json(502, { error: "The environment is not running.", code: "environmentNotRunning" }),
    status: 502,
    en: "The environment is not running. Start it first.",
    zh: "该环境没有运行，请先启动它。",
  },
  {
    name: "the computer, whose environment cannot be reached, with why",
    answer: () => json(502, { error: "The environment cannot be reached: connection refused", code: "environmentUnreachable", params: { reason: "connection refused" } }),
    status: 502,
    en: "The environment cannot be reached: connection refused",
    zh: "无法连接该环境：connection refused",
  },
  {
    // What vfox said is said as it is, as with every refusal that has no words of the page.
    name: "vfox, in its own words",
    answer: () => json(502, { error: "vfox: cannot read the list of the installed versions" }),
    status: 502,
    en: "vfox: cannot read the list of the installed versions",
    zh: "vfox: cannot read the list of the installed versions",
  },
  {
    name: "a proxy that answers 502 with a page of its own",
    answer: () => page(502),
    status: 502,
    en: "Request failed (502).",
    zh: "请求失败（502）。",
  },
  {
    name: "a proxy that answers 504 with a page of its own",
    answer: () => page(504),
    status: 504,
    en: "Request failed (504).",
    zh: "请求失败（504）。",
  },
];

describe("a plan that the computer cannot work out or queue", () => {
  // The error that the call fails with; a call that does not fail is a failure of the test.
  const failure = async (call: () => Promise<unknown>): Promise<ApiError> => {
    try {
      await call();
    } catch (error) {
      return error as ApiError;
    }
    throw new Error("the call did not fail");
  };

  it.each(REFUSED)("is said in the words of the page, in the language of the page, where $name answers", async ({ answer, status, en, zh }) => {
    answering({ "/api/plan": answer, "/api/plan/apply": answer });
    for (const [language, words] of [["en", en], ["zh", zh]] as const) {
      setLang(language);
      const previewed = await failure(() => previewPlan([{ sdk: "nodejs", version: "22" }]));
      expect(previewed, `${language}: the preview`).toBeInstanceOf(ApiError);
      expect([previewed.message, previewed.status], `${language}: the preview`).toEqual([words, status]);
      // The application is the same call to the sheet of the plan, which says what this returns.
      expect(await applyPlan([{ sdk: "nodejs", version: "22" }]), `${language}: the application`).toBe(words);
    }
  });
});

// The person sees those words in the sheet of the plan: under its field where the preview is refused, and under the preview where the
// application is, with what was typed and what was previewed kept, so that the person can try again.
describe("the sheet of the plan where the computer refuses", () => {
  beforeEach(() => vi.stubGlobal("document", { querySelector: () => null, getElementById: () => null }));

  const view = () => (vi.mocked(openSheet).mock.lastCall![0] as Sheet).body(() => {});
  const typed = (text: string) => (bound(view(), 'id="planText"', "@input=") as (event: unknown) => void)({ target: { value: text } });
  const previewed = () => (bound(view(), "<form", "@submit=") as (event: unknown) => Promise<void>)({ preventDefault: () => {} });
  const applied = () => (bound(view(), 'id="planApply"', "@click=") as () => Promise<void>)();
  const problem = (words: string) => `id="planProblem" role="alert">${words}</p>`;

  it.each(["en", "zh"] as const)("says why the preview was refused, under the field that holds what was typed (%s)", async (language) => {
    setLang(language);
    answering({ "/api/plan": () => json(504, { error: "vfox did not answer in time.", code: "timeout" }) });
    openPlan();
    typed("nodejs@22");
    await previewed();
    const words = language === "en" ? "The computer did not answer in time. If you asked for a change, it may still happen." : "电脑没有及时响应。如果你要求的是修改，它可能仍会执行。";
    const shown = drawn(view());
    expect(shown).toContain(problem(words));
    expect(shown).toContain('id="planText"');
    expect(shown).not.toContain('id="planApply"');
  });

  it.each(["en", "zh"] as const)("says why the application was refused, under the preview that was shown, which stays (%s)", async (language) => {
    setLang(language);
    answering({
      "/api/plan": () => json(200, plan({ commands: [{ line: "vfox install nodejs@22", operation: "install" }] })),
      "/api/plan/apply": () => json(502, { error: "vfox did not answer in time, and was stopped.", code: "vfoxTimedOut" }),
    });
    openPlan();
    typed("nodejs@22");
    await previewed();
    expect(drawn(view())).toContain("vfox install nodejs@22");
    await applied();
    const words = language === "en" ? "vfox did not answer in time, and was stopped." : "vfox 没有及时回应，已停止。";
    const shown = drawn(view());
    expect(shown).toContain(problem(words));
    expect(shown).toContain("vfox install nodejs@22");
  });

  // The choice of another environment closes the sheet (overlay.ts: closeOverlays), so that the refusal is said in a message of the page,
  // which would else be read as of the environment that is shown.
  it("names the environment that the application was asked of, where another one is shown by then", async () => {
    state.environment = "wsl:Ubuntu";
    state.environments = { environments: [{ id: "local", kind: "local", name: "", running: true }, { id: "wsl:Ubuntu", kind: "wsl", name: "Ubuntu", running: true }], discovering: false };
    try {
      answering({
        "/api/environments/wsl%3AUbuntu/plan": () => json(200, plan({ commands: [{ line: "vfox install nodejs@22", operation: "install" }] })),
        "/api/environments/wsl%3AUbuntu/plan/apply": () => {
          state.environment = "local";
          (vi.mocked(openSheet).mock.lastCall![0] as Sheet).onClose!();
          return json(502, { error: "vfox did not answer in time, and was stopped.", code: "vfoxTimedOut" });
        },
      });
      openPlan();
      typed("nodejs@22");
      await previewed();
      await applied();
      expect(vi.mocked(showError).mock.calls).toEqual([["Ubuntu: vfox did not answer in time, and was stopped."]]);
    } finally {
      state.environments = null;
    }
  });
});

describe("the undo of a plan that was taken back already", () => {
  // Applies a plan whose one command succeeded, presses the Undo that the page offers, and answers it as `undo` says.
  const pressed = async (undo: () => Response) => {
    answering({
      "/api/plan/apply": () => json(201, { id: "r9", plan: plan(), tasks: [{ id: 61 }] }),
      // The tasks are listed for every environment (scope.ts).
      "/api/tasks?environment=all": () => json(200, [ended(61)]),
      "/api/plan/undo": undo,
    });
    await applyPlan([{ sdk: "nodejs", version: "22" }]);
    let press: (() => void) | undefined;
    await vi.waitFor(() => {
      press = vi.mocked(snack).mock.calls.find(([, action]) => action === t("actionUndo"))?.[2];
      expect(press).toBeDefined();
    });
    press!();
    await vi.waitFor(() => expect(showError).toHaveBeenCalled());
  };

  // The words go by the code that the computer gives, and not by the status that it answers with: it answered 400, and answers 409.
  it.each([
    ["en", 409, "This plan was taken back already."],
    ["zh", 409, "这个计划已经撤销过了。"],
    ["en", 400, "This plan was taken back already."],
    ["zh", 400, "这个计划已经撤销过了。"],
  ] as const)("is said in the words of the page that it has for its code (%s, %i)", async (language, status, words) => {
    setLang(language);
    await pressed(() => json(status, { error: "This plan was taken back already.", code: "planUndone" }));
    expect(showError).toHaveBeenCalledTimes(1);
    expect(showError).toHaveBeenLastCalledWith(words);
  });
});
