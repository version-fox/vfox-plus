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
import { api, apiIn, ApiError, showError, snack, type Notice, type Notices } from "./api";
import { loadNotices } from "./data";
import { setLang } from "./i18n";
import { markAllRead, markNotices, onUndone } from "./notices-actions";
import { noticesOf } from "./notices-model";
import { answerOf, asRead, found, project, storeOf, system } from "./notice-fixtures";
import { forgetEnvironmentData, state } from "./state";

vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), apiIn: vi.fn(async () => ({ notices: [], unread: 0, changed: [] })), showError: vi.fn(), snack: vi.fn(() => vi.fn()) }));

// What the computer is asked, with the answer that the test gives when it likes.
interface Asked {
  path: string;
  method: string;
  body: Record<string, unknown> | null;
  answer: (value: Notices | Error) => void;
}
let asked: Asked[];

const shop = project("shop");
const api2 = project("api", [["java", "21"]]);
const drift = found();
const states = () => noticesOf(state.notices)!.map((n) => n.name ?? n.id).map((name, i) => name + ":" + noticesOf(state.notices)![i].state);
const waitFor = (count: number) => vi.waitFor(() => expect(asked).toHaveLength(count));
/** The notices as the computer has them once it marked `marked` as read in a list of `notices`. */
const answered = (notices: Notice[], marked: string[], changed = marked) =>
  answerOf(notices.map((n) => (marked.includes(n.id) ? asRead(n) : n)), changed);

beforeEach(() => {
  vi.mocked(api).mockReset();
  vi.mocked(showError).mockReset();
  vi.mocked(snack).mockReset().mockImplementation(() => vi.fn());
  vi.mocked(apiIn).mockClear();
  asked = [];
  vi.mocked(api).mockImplementation(
    (path: string, init?: RequestInit) =>
      new Promise((resolve, reject) =>
        asked.push({
          path,
          method: init?.method ?? "GET",
          body: init?.body ? JSON.parse(String(init.body)) : null,
          answer: (value) => (value instanceof Error ? reject(value) : resolve(value)),
        }),
      ),
  );
  state.environment = "local";
  forgetEnvironmentData();
  state.notices = storeOf([shop, api2, drift, system(), asRead(project("old"))]);
  onUndone(() => {});
});
// A request that a test did not answer would hold the line of the environment for those after it: they are answered when it is over.
afterEach(async () => {
  setLang("en");
  for (let round = 0; round < 6; round++) {
    await new Promise((resolve) => setTimeout(resolve, 0));
    const pending = asked.splice(0);
    if (!pending.length) break;
    for (const one of pending) one.answer(answerOf([]));
  }
});

describe("marking a notice as read", () => {
  it("shows it at once, asks the computer, and takes what the computer says in place of the mark", async () => {
    const done = markNotices([shop.id], true);
    // The notice has left those that are new before the computer answers.
    // Among those that were read, where the page knows no order of the projects, after the one that was as far as it.
    expect(states()).toEqual(["api:new", drift.id + ":new", "system:new", "old:read", "shop:read"]);
    expect(state.notices.marks).toHaveLength(1);
    await waitFor(1);
    expect(asked[0]).toMatchObject({ path: "/api/notices", method: "POST", body: { action: "read", ids: [shop.id] } });
    const truth = answered(state.notices.confirmed!.notices, [shop.id]);
    asked[0].answer(truth);
    await done;
    expect(state.notices.marks).toEqual([]);
    expect(state.notices.confirmed).toEqual(truth);
  });

  it("says so in a snack bar with Undo, which marks exactly those that changed the other way", async () => {
    const done = markNotices([shop.id], true);
    await waitFor(1);
    asked[0].answer(answered(state.notices.confirmed!.notices, [shop.id]));
    await done;
    expect(snack).toHaveBeenCalledTimes(1);
    const [message, action, undo] = vi.mocked(snack).mock.calls[0];
    // It goes by itself, and is of the environment that was marked, which its button marks again.
    expect(vi.mocked(snack).mock.calls[0].slice(3)).toEqual([false, "local"]);
    expect([message, action]).toEqual(["Marked as read", "Undo"]);
    undo!();
    // Back at once, before the computer says it.
    expect(noticesOf(state.notices)!.find((n) => n.id === shop.id)?.state).toBe("new");
    await waitFor(2);
    expect(asked[1].body).toEqual({ action: "unread", ids: [shop.id] });
    asked[1].answer(answerOf(state.notices.confirmed!.notices.map((n) => (n.id === shop.id ? { ...n, state: "new" as const } : n)), [shop.id]));
    await vi.waitFor(() => expect(state.notices.marks).toEqual([]));
    expect(vi.mocked(snack).mock.calls[1][0]).toBe("Marked as unread");
  });

  it("says it in the language of the page", async () => {
    setLang("zh");
    const done = markNotices([shop.id, api2.id], true);
    await waitFor(1);
    asked[0].answer(answered(state.notices.confirmed!.notices, [shop.id, api2.id]));
    await done;
    expect(vi.mocked(snack).mock.calls[0].slice(0, 2)).toEqual(["已将 2 项标为已读", "撤销"]);
  });

  it("tells the page where the notices that an undo brings back are, to give the focus there", async () => {
    const undone = vi.fn();
    onUndone(undone);
    const done = markNotices([shop.id], true);
    await waitFor(1);
    asked[0].answer(answered(state.notices.confirmed!.notices, [shop.id]));
    await done;
    vi.mocked(snack).mock.calls[0][2]!();
    expect(undone).toHaveBeenCalledWith([shop.id], false);
  });

  // The page of another environment may show a notice of the same name, which the undo is not about: the focus goes to no button of it.
  it("gives the focus to the title, and to no notice of the same name, where the undo is pressed as another environment is shown", async () => {
    const undone = vi.fn();
    onUndone(undone);
    const done = markNotices([shop.id], true);
    await waitFor(1);
    asked[0].answer(answered(state.notices.confirmed!.notices, [shop.id]));
    await done;
    state.environment = "container:abc";
    forgetEnvironmentData();
    state.notices = storeOf([shop]);
    vi.mocked(snack).mock.calls[0][2]!();
    expect(undone.mock.calls).toEqual([[[], true]]);
  });

  it("makes a notice that was read new again, and says it", async () => {
    const done = markNotices(["project:/work/old"], false);
    expect(noticesOf(state.notices)!.find((n) => n.id === "project:/work/old")?.state).toBe("new");
    await waitFor(1);
    expect(asked[0].body).toEqual({ action: "unread", ids: ["project:/work/old"] });
    asked[0].answer(answerOf(state.notices.confirmed!.notices.map((n) => (n.state === "read" ? { ...n, state: "new" as const } : n)), ["project:/work/old"]));
    await done;
    expect(vi.mocked(snack).mock.calls[0][0]).toBe("Marked as unread");
  });
});

describe("marking every notice that is new", () => {
  it("marks them all in one request, and says how many the computer changed, which is what Undo marks", async () => {
    const done = markAllRead();
    expect(noticesOf(state.notices)!.filter((n) => n.state === "new")).toEqual([]);
    await waitFor(1);
    expect(asked[0].body).toEqual({ action: "read", all: true });
    // The computer knew a notice that the page did not: it marks it too.
    const ids = [shop.id, api2.id, drift.id, "system", "project:/work/late"];
    asked[0].answer(answered(state.notices.confirmed!.notices, ids.slice(0, 4), ids));
    await done;
    const [message, , undo] = vi.mocked(snack).mock.calls[0];
    expect(message).toBe("5 marked as read");
    undo!();
    await waitFor(2);
    expect(asked[1].body).toMatchObject({ action: "unread", ids: expect.arrayContaining(ids) });
    asked[1].answer(answerOf([]));
  });

  it("asks nothing where nothing is new", async () => {
    state.notices = storeOf([asRead(shop)]);
    await markAllRead();
    expect(asked).toEqual([]);
    expect(snack).not.toHaveBeenCalled();
  });

  it("asks nothing before the computer said anything", async () => {
    forgetEnvironmentData();
    await markAllRead();
    await markNotices([shop.id], true);
    expect(asked).toEqual([]);
  });
});

describe("a mark that fails", () => {
  it("puts the notice back and says why, in the words of the computer, with no snack bar to undo it", async () => {
    const done = markNotices([shop.id], true);
    expect(noticesOf(state.notices)!.find((n) => n.id === shop.id)?.state).toBe("read");
    await waitFor(1);
    asked[0].answer(new ApiError("The disk is full.", 500, "serverFailed"));
    await done;
    expect(noticesOf(state.notices)!.find((n) => n.id === shop.id)?.state).toBe("new");
    expect(state.notices.marks).toEqual([]);
    expect(showError).toHaveBeenCalledWith("The disk is full.");
    expect(snack).not.toHaveBeenCalled();
  });

  it("puts back that mark only, where another that came after it waits", async () => {
    const first = markNotices([shop.id], true);
    const second = markNotices([api2.id], true);
    await waitFor(1);
    asked[0].answer(new ApiError("no", 500));
    await first;
    // The first is back; the second still shows as it was marked, and is asked for now.
    expect(states().filter((s) => s.startsWith("shop") || s.startsWith("api"))).toEqual(["shop:new", "api:read"]);
    await waitFor(2);
    asked[1].answer(answered(state.notices.confirmed!.notices, [api2.id]));
    await second;
    expect(states().filter((s) => s.startsWith("shop") || s.startsWith("api"))).toEqual(["shop:new", "api:read"]);
  });
});

describe("marks that follow one another", () => {
  it("are asked one after the other, in the order that they were made in, each shown at once", async () => {
    const first = markNotices([shop.id], true);
    const second = markNotices([api2.id], true);
    expect(state.notices.marks).toHaveLength(2);
    await waitFor(1);
    expect(asked.map((a) => a.body?.ids)).toEqual([[shop.id]]);
    asked[0].answer(answered(state.notices.confirmed!.notices, [shop.id]));
    await first;
    // The answer to the first does not hold the second, which is shown all the same.
    expect(noticesOf(state.notices)!.filter((n) => n.state === "read").map((n) => n.name)).toEqual(expect.arrayContaining(["shop", "api"]));
    await waitFor(2);
    expect(asked[1].body?.ids).toEqual([api2.id]);
    asked[1].answer(answered(state.notices.confirmed!.notices, [shop.id, api2.id], [api2.id]));
    await second;
    expect(state.notices.marks).toEqual([]);
  });

  it("replace the snack bar of the one before, which is taken away, so that the last mark is the one that can be undone", async () => {
    const dismissed = [vi.fn(), vi.fn()];
    vi.mocked(snack).mockImplementationOnce(() => dismissed[0]).mockImplementationOnce(() => dismissed[1]);
    for (const note of [shop, api2]) {
      const done = markNotices([note.id], true);
      await vi.waitFor(() => expect(asked.length).toBeGreaterThan(0));
      asked.shift()!.answer(answerOf(state.notices.confirmed!.notices.map((n) => (n.id === note.id ? asRead(n) : n)), [note.id]));
      await done;
    }
    expect(snack).toHaveBeenCalledTimes(2);
    expect(dismissed[0]).toHaveBeenCalledTimes(1);
    expect(dismissed[1]).not.toHaveBeenCalled();
  });

  it("have a snack bar that is taken away where a newer mark changed nothing, which has nothing to undo", async () => {
    const dismissed = vi.fn();
    vi.mocked(snack).mockImplementationOnce(() => dismissed);
    let done = markNotices([shop.id], true);
    await waitFor(1);
    asked[0].answer(answered(state.notices.confirmed!.notices, [shop.id]));
    await done;
    done = markNotices([api2.id], true);
    await waitFor(2);
    // Another device marked it first: the answer holds it, and says that it changed nothing.
    asked[1].answer(answered(state.notices.confirmed!.notices, [api2.id], []));
    await done;
    expect(dismissed).toHaveBeenCalledTimes(1);
    expect(snack).toHaveBeenCalledTimes(1);
  });
});

describe("what the computer says while a mark waits", () => {
  it("does not take the mark back where it is older: the read waits its turn, and what it says is shown with the mark over it", async () => {
    // A read is on its way when the person marks: its answer is from before the mark.
    const reading = loadNotices();
    await waitFor(1);
    const done = markNotices([shop.id], true);
    const stale = state.notices.confirmed!.notices;
    asked[0].answer(answerOf(stale));
    await reading;
    expect(noticesOf(state.notices)!.find((n) => n.id === shop.id)?.state).toBe("read");
    await waitFor(2);
    expect(asked[1].method).toBe("POST");
    asked[1].answer(answered(stale, [shop.id]));
    await done;
    expect(noticesOf(state.notices)!.find((n) => n.id === shop.id)?.state).toBe("read");
  });

  it("is a read that comes after the mark, which says what it left", async () => {
    const done = markNotices([shop.id], true);
    const reading = loadNotices();
    await waitFor(1);
    asked[0].answer(answered(state.notices.confirmed!.notices, [shop.id]));
    await done;
    await waitFor(2);
    expect(asked[1]).toMatchObject({ path: "/api/notices", method: "GET" });
    asked[1].answer(answered(state.notices.confirmed!.notices, [shop.id]));
    await reading;
    expect(noticesOf(state.notices)!.find((n) => n.id === shop.id)?.state).toBe("read");
  });
});

describe("a mark of an environment that was left", () => {
  it("is not shown in the notices of the one that is shown, and offers the Undo of its own environment, which asks that one", async () => {
    const done = markNotices([shop.id], true);
    await waitFor(1);
    state.environment = "container:abc";
    forgetEnvironmentData();
    const other = state.notices;
    asked[0].answer(answered([shop, api2], [shop.id]));
    await done;
    expect(state.notices).toBe(other);
    expect(other.confirmed).toBeNull();
    const [message, action, undo, ...more] = vi.mocked(snack).mock.lastCall!;
    expect([message, action, more]).toEqual(["Marked as read", "Undo", [false, "local"]]);
    undo!();
    // The page shows the notices of another environment: the request goes to the one of the mark (apiIn), and shows nothing here.
    await vi.waitFor(() => expect(vi.mocked(apiIn)).toHaveBeenCalledWith("local", "/api/notices", { method: "POST", body: JSON.stringify({ action: "unread", ids: [shop.id] }) }));
    expect(other.marks).toEqual([]);
    expect(asked).toHaveLength(1);
  });

  it("asks the environment of the mark where the page shows another as the Undo waits for its turn", async () => {
    const done = markNotices([shop.id], true);
    await waitFor(1);
    asked[0].answer(answered(state.notices.confirmed!.notices, [shop.id]));
    await done;
    const undo = vi.mocked(snack).mock.lastCall![2]!;
    // A mark that holds the line while the page goes to another environment.
    const holding = markNotices([api2.id], true);
    await waitFor(2);
    undo();
    state.environment = "container:abc";
    forgetEnvironmentData();
    const other = state.notices;
    asked[1].answer(answered([shop, api2], [api2.id]));
    await holding;
    await vi.waitFor(() => expect(vi.mocked(apiIn)).toHaveBeenCalledWith("local", "/api/notices", { method: "POST", body: JSON.stringify({ action: "unread", ids: [shop.id] }) }));
    expect(other.marks).toEqual([]);
    expect(showError).not.toHaveBeenCalled();
  });

  it("says that its Undo failed, named after the environment that it was for", async () => {
    state.environments = { environments: [{ id: "local", kind: "local", name: "", running: true }, { id: "container:abc", kind: "container", name: "Dev", running: true }], discovering: false };
    try {
      const done = markNotices([shop.id], true);
      await waitFor(1);
      asked[0].answer(answered(state.notices.confirmed!.notices, [shop.id]));
      await done;
      const undo = vi.mocked(snack).mock.lastCall![2]!;
      state.environment = "container:abc";
      forgetEnvironmentData();
      vi.mocked(apiIn).mockRejectedValueOnce(new ApiError("The environment is busy.", 500));
      undo();
      await vi.waitFor(() => expect(showError).toHaveBeenCalledWith("This computer: The environment is busy."));
    } finally {
      state.environments = null;
    }
  });

  // What the person pressed is made where they pressed it, however long it waits for its turn: the page showed it as made.
  it.each([
    ["a mark of one notice as read", () => markNotices([api2.id], true), { action: "read", ids: [api2.id] }, [api2.id], "Marked as read"],
    ["a mark of one notice as new again", () => markNotices(["project:/work/old"], false), { action: "unread", ids: ["project:/work/old"] }, ["project:/work/old"], "Marked as unread"],
    ["the mark of all as read", () => markAllRead(), { action: "read", all: true }, [api2.id, drift.id], "2 marked as read"],
  ])("makes %s there where its turn comes after the person chose another environment, and offers its Undo", async (_, press, body, changed, said) => {
    // The request of an earlier mark holds the line; this one waits behind it.
    const first = markNotices([shop.id], true);
    const waiting = press();
    await waitFor(1);
    state.environment = "container:abc";
    forgetEnvironmentData();
    const other = state.notices;
    vi.mocked(apiIn).mockResolvedValueOnce(answered([shop, api2, drift], changed));
    asked[0].answer(answered([shop, api2, drift], [shop.id]));
    await Promise.all([first, waiting]);
    expect(vi.mocked(apiIn).mock.calls).toEqual([["local", "/api/notices", { method: "POST", body: JSON.stringify(body) }]]);
    // The page shows the notices of another environment, which none of this is.
    expect(state.notices).toBe(other);
    expect([other.confirmed, other.marks]).toEqual([null, []]);
    const [message, action, , ...more] = vi.mocked(snack).mock.lastCall!;
    expect([message, action, more]).toEqual([said, "Undo", [false, "local"]]);
  });

  it("says that a mark which waited its turn failed, named after the environment that it was for", async () => {
    state.environments = { environments: [{ id: "local", kind: "local", name: "", running: true }, { id: "container:abc", kind: "container", name: "Dev", running: true }], discovering: false };
    try {
      const first = markNotices([shop.id], true);
      const waiting = markNotices([api2.id], true);
      await waitFor(1);
      state.environment = "container:abc";
      forgetEnvironmentData();
      const other = state.notices;
      vi.mocked(apiIn).mockRejectedValueOnce(new ApiError("The environment is busy.", 500));
      asked[0].answer(new ApiError("The disk is full.", 500));
      await Promise.all([first, waiting]);
      // Both, the one that was under way and the one that waited.
      expect(vi.mocked(showError).mock.calls).toEqual([["This computer: The disk is full."], ["This computer: The environment is busy."]]);
      expect([other.confirmed, other.marks]).toEqual([null, []]);
      expect(snack).not.toHaveBeenCalled();
    } finally {
      state.environments = null;
    }
  });

  it("does not ask for a read that waits its turn behind the mark", async () => {
    const first = markNotices([shop.id], true);
    const reading = loadNotices();
    await waitFor(1);
    state.environment = "container:abc";
    forgetEnvironmentData();
    asked[0].answer(answered([shop, api2], [shop.id]));
    await Promise.all([first, reading]);
    expect(asked).toHaveLength(1);
    expect(apiIn).not.toHaveBeenCalled();
  });
});

describe("a notice that is not as the page shows it", () => {
  it("is not asked for where the page shows it as the mark would leave it", async () => {
    await markNotices(["project:/work/old"], true);
    await markNotices([shop.id], false);
    await markNotices(["no-such-notice"], true);
    expect(asked).toEqual([]);
  });
});
