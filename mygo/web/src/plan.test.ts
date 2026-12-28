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
import { drawn } from "./fake-page";
import { api, ApiError, snack, type Plan, type Task } from "./api";
import { loadTasks } from "./data";
import { setLang, t } from "./i18n";
import { applyPlan, forgetPicked, parsePlanLines, pickedPlugins, planBody, previewPlan, togglePick, USE_GLOBAL, USE_NOWHERE, USE_PROJECT, withScope } from "./plan";
import { state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), showError: vi.fn(), snack: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn() }));

const plan = (extra: Partial<Plan> = {}): Plan => ({ plugins: [], versions: [], uses: [], env: [], conflicts: [], problems: [], commands: [], ...extra });

describe("the entries of the plan", () => {
  it("are a plugin on each line or several on one, with a version after @, and leave out blank lines and comments", () => {
    expect(parsePlanLines("nodejs@22\n\n# no\njava@21, python  go@1.23\nmaven")).toEqual([
      { sdk: "nodejs", version: "22" },
      { sdk: "java", version: "21" },
      { sdk: "python" },
      { sdk: "go", version: "1.23" },
      { sdk: "maven" },
    ]);
    expect(parsePlanLines("@1 , ")).toEqual([]);
  });

  it("are used where the choice says, and only a plugin with a version is used", () => {
    const entries = parsePlanLines("nodejs@22 maven");
    expect(withScope(entries, USE_NOWHERE)).toEqual(entries);
    expect(withScope(entries, USE_GLOBAL)).toEqual([{ sdk: "nodejs", version: "22", scope: "global" }, { sdk: "maven" }]);
    expect(withScope(entries, USE_PROJECT + "/work/app")[0]).toEqual({ sdk: "nodejs", version: "22", scope: "project", project: "/work/app" });
  });

  it("are picked in the registry, once each, and forgotten", () => {
    forgetPicked();
    togglePick("nodejs");
    togglePick("java");
    togglePick("nodejs");
    expect(pickedPlugins()).toEqual(["java"]);
    forgetPicked();
    expect(pickedPlugins()).toEqual([]);
  });
});

describe("the plan that the computer works out", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    state.environment = "local";
  });
  afterEach(() => setLang("en"));

  // The projects that ask for a version are a list of the sentence, which each language joins in its own way, as the desktop does.
  it.each([
    ["en", "(asked for by alpha, beta)"],
    ["zh", "（alpha、beta 需要）"],
  ] as const)("names the projects that ask for a version, joined as the language joins a list (%s)", (language, said) => {
    setLang(language);
    const version = { sdk: "nodejs", version: "22", command: "vfox install nodejs@22", usedBy: ["/work/alpha", "/work/beta"] };
    expect(drawn(planBody(plan({ versions: [version] })))).toContain(said);
  });

  it("is asked for the entries, and runs nothing", async () => {
    vi.mocked(api).mockResolvedValue(plan());
    await previewPlan([{ sdk: "nodejs", version: "22" }]);
    expect(api).toHaveBeenCalledWith("/api/plan", { method: "POST", body: JSON.stringify({ entries: [{ sdk: "nodejs", version: "22" }] }) });
  });

  it("is said in the order that it is done, with what may stand in the way and what cannot be done", () => {
    const text = drawn(
      planBody(
        plan({
          plugins: [{ name: "nodejs", added: true }],
          versions: [{ sdk: "nodejs", version: "22", command: "vfox install nodejs@22" }],
          uses: [{ sdk: "nodejs", version: "22", scope: "global", was: "20", command: "vfox use --global nodejs@22" }],
          env: [{ sdk: "nodejs", variable: "PATH" }],
          conflicts: [{ sdk: "nodejs", kind: "system", path: "/usr/bin/node" }],
          problems: [{ entry: { sdk: "nope" }, unknown: true }],
          commands: [{ line: "vfox install nodejs@22", operation: "install" }],
        }),
      ),
    );
    const ids = [...text.matchAll(/data-plan=(.+?)(?:>|\s)/g)].map((one) => one[1]);
    expect(ids).toEqual(["plugin:nodejs", "version:nodejs@22", "use0", "env:nodejs", "conflict0", "problem0", "command0"]);
    expect(text).toContain("nodejs is added; skipped");
    expect(text).toContain("nodejs is on the PATH at /usr/bin/node.");
    expect(text).toContain("nodejs globally: 20 → 22");
    expect(text).toContain("nope: not in the registry");
  });

  // A version that the settings name already and that is not in effect, such as one that is not installed, is used by the plan: the
  // preview says that it is used, and not that it changes into itself, as the desktop says it.
  it.each([
    ["en", "nodejs in shop: use 22", "nodejs in shop: 22 → 22"],
    ["zh", "nodejs 在 shop 中：使用 22", "nodejs 在 shop 中：22 → 22"],
  ] as const)("says that a version that is not in effect is used (%s)", (language, said, unwanted) => {
    setLang(language);
    const use = { sdk: "nodejs", version: "22", scope: "project" as const, project: "/work/shop", was: "22", command: "vfox use --project nodejs@22" };
    const text = drawn(planBody(plan({ uses: [use] })));
    expect(text).toContain(said);
    expect(text).not.toContain(unwanted);
  });

  it("says that there is nothing to do where there are no commands", () => {
    expect(drawn(planBody(plan()))).toContain("data-plan=none");
  });

  it("is applied as one run, and says why where the computer refused", async () => {
    vi.mocked(api).mockResolvedValueOnce({ id: "r1", plan: plan(), tasks: [{ id: 1 }, { id: 2 }] }).mockResolvedValue([]);
    expect(await applyPlan([{ sdk: "nodejs", version: "22" }])).toBeNull();
    expect(vi.mocked(api).mock.calls[0][0]).toBe("/api/plan/apply");
    vi.mocked(api).mockRejectedValueOnce(new ApiError("The plan has nothing to do.", 409, "planEmpty"));
    expect(await applyPlan([{ sdk: "nodejs" }])).toBe("The plan has nothing to do.");
  });
});

// The page reads the tasks again after it queued a run, and an answer that was asked for before that can be handled after the answer
// that queued the run: the list has none of the tasks of the run, which is not their end.
describe("the tasks of a plan that was applied", () => {
  const ended = (id: number): Task => ({ id, operation: "install", sdk: "nodejs", version: "22", status: "succeeded" }) as Task;
  const undoSnacks = () => vi.mocked(snack).mock.calls.filter(([, action]) => action === "Undo").map(([message]) => message);

  beforeEach(() => {
    vi.mocked(api).mockReset();
    vi.mocked(snack).mockClear();
    state.environment = "local";
  });

  it("are not ended by a list that was read before they were queued, and have their Undo once a list holds them ended", async () => {
    let early!: (tasks: Task[]) => void;
    vi.mocked(api)
      .mockImplementationOnce(() => new Promise((resolve) => (early = resolve)))
      .mockResolvedValueOnce({ id: "r7", plan: plan(), tasks: [{ id: 41 }, { id: 42 }] })
      .mockResolvedValue([ended(41), ended(42)]);
    const reading = loadTasks();
    expect(await applyPlan([{ sdk: "nodejs", version: "22" }])).toBeNull();
    // The answer of the first read, which the computer gave before the run existed, is handled after the answer of the plan; the read
    // that the page asks for after the plan comes after it, and is the one that holds the tasks.
    early([]);
    await reading;
    expect(undoSnacks()).toEqual(["2 commands done."]);
  });

  it("have no Undo where none of them succeeded, and none a second time", async () => {
    vi.mocked(api)
      .mockResolvedValueOnce({ id: "r8", plan: plan(), tasks: [{ id: 51 }] })
      .mockResolvedValue([{ ...ended(51), status: "failed" }]);
    await applyPlan([{ sdk: "nodejs", version: "22" }]);
    await loadTasks();
    await loadTasks();
    expect(undoSnacks()).toEqual([]);
  });

  // The computer keeps 50 tasks that have ended, and "Clear finished" takes them all: a task that ended between two reads is in no list, and
  // a run that waited for a list to hold it would wait for ever, and never say what it did.
  describe("where the computer forgot some of them before a list held them", () => {
    /** Applies a run of `ids` as the computer answers it, and has each list that the page asks for after that be what `lists()` says. */
    const applied = async (ids: number[], lists: () => Task[]): Promise<void> => {
      vi.mocked(api).mockImplementation(async (path: string) => (path === "/api/plan/apply" ? { id: "r12", plan: plan(), tasks: ids.map((id) => ({ id })) } : lists()));
      await applyPlan([{ sdk: "nodejs", version: "22" }]);
      // The read that the page asks for after it queued the run, and the one that its answer makes the page ask for again.
      await loadTasks();
    };
    const listed = (id: number, status: Task["status"], over: Partial<Task> = {}): Task => ({ ...ended(id), status, ...over });

    it("say what they did once the tasks that are left have ended: a run that ends and drops its first tasks between two reads", async () => {
      let now: Task[] = [listed(93, "running")];
      // The first two of the three ended and were dropped before the first list that was asked for after the answer.
      await applied([91, 92, 93], () => now);
      expect(undoSnacks()).toEqual([]);
      now = [ended(93)];
      await loadTasks();
      expect(undoSnacks()).toEqual(["1 command done."]);
      // Once, and not again by a list that follows.
      await loadTasks();
      expect(undoSnacks()).toEqual(["1 command done."]);
    });

    // The read that the page asks for as it queued the run is sent after the answer, and is the first that counts: nothing more is asked for.
    it("say what they did from the first list that the page asks for after the answer, with no other read asked for", async () => {
      vi.mocked(api).mockImplementation(async (path: string) =>
        path === "/api/plan/apply" ? { id: "r14", plan: plan(), tasks: [{ id: 111 }, { id: 112 }] } : [ended(112)],
      );
      await applyPlan([{ sdk: "nodejs", version: "22" }]);
      await vi.waitFor(() => expect(undoSnacks()).toEqual(["1 command done."]));
      expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual(["/api/plan/apply", "/api/tasks"]);
    });

    it("have the tasks that ended in a list before it was cleared counted, as that list told", async () => {
      let now: Task[] = [ended(94), listed(95, "running")];
      await applied([94, 95], () => now);
      // "Clear finished": the first is gone from the list now, and the second ends.
      now = [listed(95, "running")];
      await loadTasks();
      expect(undoSnacks()).toEqual([]);
      now = [ended(95)];
      await loadTasks();
      expect(undoSnacks()).toEqual(["2 commands done."]);
    });

    it("are over, with nothing said, where the list is empty by the time a list that was asked for after the answer is read", async () => {
      let now: Task[] = [];
      await applied([96, 97], () => now);
      expect(undoSnacks()).toEqual([]);
      // What a later list holds of the tasks, such as what undoing the clearing gives back, is no change that the page waits for any more.
      now = [ended(96), ended(97)];
      await loadTasks();
      expect(undoSnacks()).toEqual([]);
    });
  });

  // vfox goes on with a task that was cancelled while it ran until it has stopped, which the computer says with finishedAt: the commands are
  // not done, and their Undo not offered, while vfox still works on one of them.
  it("are not ended while a task that was cancelled while it ran has not stopped", async () => {
    let now: Task[] = [ended(98), { ...ended(99), status: "cancelled" }];
    vi.mocked(api).mockImplementation(async (path: string) => (path === "/api/plan/apply" ? { id: "r13", plan: plan(), tasks: [{ id: 98 }, { id: 99 }] } : now));
    await applyPlan([{ sdk: "nodejs", version: "22" }]);
    await loadTasks();
    expect(undoSnacks()).toEqual([]);
    now = [ended(98), { ...ended(99), status: "cancelled", finishedAt: "2026-12-11T17:00:00Z" }];
    await loadTasks();
    expect(undoSnacks()).toEqual(["1 command done."]);
  });
});

// What the computer answers to the Undo of a plan: the tasks that take back, and those that it leaves as they are, since a wrong guess
// would take away what the person had. The page says which were left, and why.
describe("the undo of a plan", () => {
  const ended = (id: number): Task => ({ id, operation: "install", sdk: "nodejs", version: "22", status: "succeeded" }) as Task;
  const skip = (task: number, line: string, reason: string, message?: string) => ({ task, line, reason, ...(message ? { message } : {}) });

  beforeEach(() => {
    setLang("en");
    vi.mocked(api).mockReset();
    vi.mocked(snack).mockClear();
    state.environment = "local";
  });
  afterEach(() => setLang("en"));

  // Applies a plan whose one command succeeded, presses the Undo that the page offers for it, the computer answering `answer`, and gives
  // the snack bars that the page shows of the answer: the message, and whether it stays.
  const pressed = async (answer: unknown): Promise<[message: string, stays: unknown][]> => {
    vi.mocked(snack).mockClear();
    vi.mocked(api).mockImplementation(async (path: string) => {
      if (path === "/api/plan/apply") return { id: "r9", plan: plan(), tasks: [{ id: 61 }] };
      if (path === "/api/plan/undo") return answer;
      return [ended(61)];
    });
    await applyPlan([{ sdk: "nodejs", version: "22" }]);
    let undo: (() => void) | undefined;
    await vi.waitFor(() => {
      undo = vi.mocked(snack).mock.calls.find(([, action]) => action === t("actionUndo"))?.[2];
      expect(undo).toBeDefined();
    });
    vi.mocked(snack).mockClear();
    undo!();
    await vi.waitFor(() => expect(vi.mocked(api).mock.calls.map(([path]) => path)).toContain("/api/plan/undo"));
    await new Promise((resolve) => setTimeout(resolve, 0));
    return vi.mocked(snack).mock.calls.map(([message, , , stays]) => [message, stays]);
  };

  it("says nothing more of the tasks that it queues to take back, which the page of the tasks shows", async () => {
    expect(await pressed({ tasks: [{ id: 62 }], undone: [61] })).toEqual([]);
  });

  it.each([
    ["en", "Nothing was left to undo."],
    ["zh", "没有可撤销的内容。"],
  ] as const)("says that nothing was left where it takes none back and leaves none, also where it dealt with a task (%s)", async (language, message) => {
    setLang(language);
    // The person has to see that nothing was taken back: it stays until it is dismissed, as on the desktop and the phone.
    expect(await pressed({ tasks: [] })).toEqual([[message, true]]);
    expect(await pressed({ tasks: [], undone: [61] })).toEqual([[message, true]]);
  });

  // Each of the three reasons that the computer gives, in the words of the page, and the one that is vfox's own.
  const left = [
    skip(61, "vfox install nodejs@22", "ambiguous", "it added more than one version"),
    skip(62, "vfox use nodejs@22 --global", "unknown", "what was there before was not read"),
    skip(63, "vfox install nodejs@x", "invalid", "invalid version: x"),
  ];

  it.each([
    ["en", "Not undone: vfox install nodejs@22: it added more than one version, vfox use nodejs@22 --global: what was there before was not read, vfox install nodejs@x: invalid version: x"],
    ["zh", "未撤销：vfox install nodejs@22：它添加了不止一个版本、vfox use nodejs@22 --global：之前的状态没有读到、vfox install nodejs@x：invalid version: x"],
  ] as const)("says which tasks it leaves, and why, where it takes none back, and the message stays (%s)", async (language, message) => {
    setLang(language);
    expect(await pressed({ tasks: [], undone: [61, 62, 63], skipped: left })).toEqual([[message, true]]);
  });

  // What a use replaced that cannot be written back as it was, such as a partial version of a .tool-versions, is not said as not read.
  it.each([
    ["en", "Not undone: vfox use --project nodejs@24: the version used before can't be written back"],
    ["zh", "未撤销：vfox use --project nodejs@24：之前用的版本无法原样写回"],
  ] as const)("says that the version before a use cannot be written back, in the words of the page (%s)", async (language, message) => {
    setLang(language);
    expect(await pressed({ tasks: [], skipped: [skip(61, "vfox use --project nodejs@24", "unwritable", "in English")] })).toEqual([[message, true]]);
  });

  // What is there is no longer what the command wrote, so that putting back what was there before would take away what was chosen since.
  it.each([
    ["en", "Not undone: vfox use --project nodejs@24: it was changed since"],
    ["zh", "未撤销：vfox use --project nodejs@24：这期间它又被改过"],
  ] as const)("says that what a command wrote was changed since, in the words of the page (%s)", async (language, message) => {
    setLang(language);
    expect(await pressed({ tasks: [], skipped: [skip(61, "vfox use --project nodejs@24", "changed", "in English")] })).toEqual([[message, true]]);
  });

  // What could not be read, and the version that a use may still point at.
  it.each([
    ["en", "Not undone: vfox use --global nodejs@24: it could not be checked, vfox install --yes nodejs@24: it is still in use"],
    ["zh", "未撤销：vfox use --global nodejs@24：无法核对、vfox install --yes nodejs@24：它还在被使用"],
  ] as const)("says that a use could not be checked and that a version is still in use, in the words of the page (%s)", async (language, message) => {
    setLang(language);
    const skipped = [skip(61, "vfox use --global nodejs@24", "unread", "in English"), skip(62, "vfox install --yes nodejs@24", "inUse", "in English")];
    expect(await pressed({ tasks: [], skipped })).toEqual([[message, true]]);
  });

  it("says which tasks it leaves where it takes others back, and says nothing of those that it takes back", async () => {
    expect(await pressed({ tasks: [{ id: 64 }], undone: [61, 62], skipped: [left[0]] })).toEqual([["Not undone: vfox install nodejs@22: it added more than one version", true]]);
  });

  // The message stays until it is dismissed, so it lists the first four of what was left and says how many more there are: with all of them it
  // would grow taller than a window (the phone measured 892 dp for eight, at the narrowest window and the largest text). The names are not in the
  // order of the alphabet, so that the first four are the first that the computer gave and not the first of a sort.
  const named = ["zeta", "alpha", "mu", "beta", "omega", "gamma", "nu", "delta", "xi"];
  const leftOf = (count: number) => named.slice(0, count).map((name, at) => skip(70 + at, `vfox install ${name}`, "invalid", `bad ${name}`));

  it.each([
    [4, "en", "Not undone: vfox install zeta: bad zeta, vfox install alpha: bad alpha, vfox install mu: bad mu, vfox install beta: bad beta"],
    [5, "en", "Not undone: vfox install zeta: bad zeta, vfox install alpha: bad alpha, vfox install mu: bad mu, vfox install beta: bad beta, and 1 more"],
    [9, "en", "Not undone: vfox install zeta: bad zeta, vfox install alpha: bad alpha, vfox install mu: bad mu, vfox install beta: bad beta, and 5 more"],
    [4, "zh", "未撤销：vfox install zeta：bad zeta、vfox install alpha：bad alpha、vfox install mu：bad mu、vfox install beta：bad beta"],
    [5, "zh", "未撤销：vfox install zeta：bad zeta、vfox install alpha：bad alpha、vfox install mu：bad mu、vfox install beta：bad beta、另有 1 条"],
    [9, "zh", "未撤销：vfox install zeta：bad zeta、vfox install alpha：bad alpha、vfox install mu：bad mu、vfox install beta：bad beta、另有 5 条"],
  ] as const)("lists the first four of the %i tasks that it leaves, as many more as there are as one item after them, and the message stays (%s)", async (count, language, message) => {
    setLang(language);
    expect(await pressed({ tasks: [], skipped: leftOf(count) })).toEqual([[message, true]]);
  });

  it("lists every one of fewer than five, with no item after them", async () => {
    for (const count of [1, 2, 3, 4]) {
      const [[message]] = await pressed({ tasks: [], skipped: leftOf(count) });
      expect(message, `${count} tasks`).not.toContain("more");
      expect(message.split(", "), `${count} tasks`).toHaveLength(count);
    }
  });

  it("counts the ones that it does not list from those that it leaves, and not from the tasks that it takes back, and names none of them", async () => {
    const [[message]] = await pressed({ tasks: [{ id: 99 }, { id: 98 }], undone: [61, 62, 63], skipped: leftOf(6) });
    expect(message).toBe("Not undone: vfox install zeta: bad zeta, vfox install alpha: bad alpha, vfox install mu: bad mu, vfox install beta: bad beta, and 2 more");
    for (const name of ["omega", "gamma"]) expect(message).not.toContain(name);
  });

  it("gives each of the first four the reason that is its own, and the item after them is no task of the list", async () => {
    const reasons = [skip(61, "vfox install a", "ambiguous"), skip(62, "vfox use b", "unknown"), skip(63, "vfox install c", "invalid", "invalid version: c"), skip(64, "vfox use d", "outdated", "vfox is too old"), skip(65, "vfox use e", "ambiguous")];
    expect(await pressed({ tasks: [], skipped: reasons })).toEqual([
      [
        "Not undone: vfox install a: it added more than one version, vfox use b: what was there before was not read, vfox install c: invalid version: c, vfox use d: vfox is too old, and 1 more",
        true,
      ],
    ]);
  });

  it("says that what was there before was not read where vfox's words for a name that it does not take are none, and says the others' as they are", async () => {
    const said = async (one: ReturnType<typeof skip>) => (await pressed({ tasks: [], skipped: [one] }))[0][0];
    expect(await said(skip(61, "vfox install x", "invalid"))).toBe("Not undone: vfox install x: what was there before was not read");
    // The page has its own words for the two reasons that it knows, whatever the computer wrote in English with them.
    expect(await said(skip(61, "vfox install x", "unknown", "something else"))).toBe("Not undone: vfox install x: what was there before was not read");
    expect(await said(skip(61, "vfox install x", "ambiguous", "something else"))).toBe("Not undone: vfox install x: it added more than one version");
    // A reason that a computer that is newer gives is said as it says it, and as the unknown where it says none.
    expect(await said(skip(61, "vfox install x", "outdated", "vfox is too old"))).toBe("Not undone: vfox install x: vfox is too old");
    expect(await said(skip(61, "vfox install x", "outdated"))).toBe("Not undone: vfox install x: what was there before was not read");
  });

  it("says the words of vfox on one line, as they stand in a list, and says that it was not read where they are only blanks", async () => {
    const said = async (one: ReturnType<typeof skip>) => (await pressed({ tasks: [], skipped: [one] }))[0][0];
    // The snack bar keeps the line breaks of what it shows, which would cut the list of the tasks in pieces.
    expect(await said(skip(61, "vfox install nodejs@x", "invalid", "invalid version: x\n  try \"vfox search nodejs\"\n"))).toBe(
      'Not undone: vfox install nodejs@x: invalid version: x try "vfox search nodejs"',
    );
    // What is left of words that are blanks is none, and the one thing that is true of a task that is left is that it was not read.
    for (const blank of [" ", "\n", " \t\r\n "]) {
      expect(await said(skip(61, "vfox install x", "invalid", blank)), JSON.stringify(blank)).toBe("Not undone: vfox install x: what was there before was not read");
    }
    // The line of a task is one line already, and is said as it is.
    expect(await said(skip(61, "vfox use --global nodejs@22", "unknown"))).toBe("Not undone: vfox use --global nodejs@22: what was there before was not read");
  });
});
