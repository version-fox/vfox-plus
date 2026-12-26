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
import { renameEnvironmentSnacks, snack } from "./api";
import { selectEnvironment } from "./environments";
import { FakeNode, stubStack, type FakeStack } from "./snack-fake";
import { state } from "./state";
import { arrive, depart } from "./surfaces";

// What lies over the pages is none of these tests'.
vi.mock("./overlay", () => ({ closeOverlays: vi.fn(), openSheet: vi.fn() }));
// How a bar comes and goes is surfaces.ts' and has its tests there: the calls are what these read, and they go on to the real ones, which
// play nothing on a page that cannot animate and make the copy that is left behind.
vi.mock("./surfaces", async (original) => {
  const real = await original<typeof import("./surfaces")>();
  return { ...real, arrive: vi.fn(real.arrive), depart: vi.fn(real.depart) };
});

let stack: FakeStack;
const timers: { run: () => void; wait: number }[] = [];

beforeEach(() => {
  timers.length = 0;
  stack = stubStack(timers);
});
afterEach(() => vi.unstubAllGlobals());

describe("a snack bar", () => {
  it("is added to the stack of the messages, with its words and the action that it offers", () => {
    snack("Marked as read", "Undo", () => {});
    const [bar] = stack.children;
    expect(bar.className).toBe("snack");
    expect(bar.children.map((child) => [child.tag, child.textContent])).toEqual([["span", "Marked as read"], ["button", "Undo"]]);
  });

  it("goes by itself, after the longer time that one with an action is given", () => {
    snack("Copied");
    snack("Marked as read", "Undo", () => {});
    expect(timers.map((timer) => timer.wait)).toEqual([4000, 8000]);
  });

  it("is taken away by what it answers, which a page that has a newer one to say uses, and only once", () => {
    const dismiss = snack("Marked as read", "Undo", () => {});
    const [bar] = stack.children;
    expect(bar.removed).toBe(false);
    dismiss();
    expect(bar.removed).toBe(true);
    // Nor does the time that it was given take away anything that is not there.
    bar.removed = false;
    dismiss();
    timers[0].run();
    expect(bar.removed).toBe(false);
  });

  it("is taken away, and does what it offers, where its action is pressed", () => {
    const undo = vi.fn();
    const dismiss = snack("Marked as read", "Undo", undo);
    const button = stack.children[0].children[1];
    button.onclick!();
    expect(stack.children[0].removed).toBe(true);
    expect(undo).toHaveBeenCalledTimes(1);
    dismiss();
    expect(undo).toHaveBeenCalledTimes(1);
  });

  it("about an environment says its name while another one is shown, and not once it is shown again", () => {
    state.environments = { environments: [{ id: "local", kind: "local", name: "", running: true }, { id: "wsl:Ubuntu", kind: "wsl", name: "Ubuntu", running: true }], discovering: false };
    try {
      snack("Removed api", "Undo", () => {}, false, "local");
      // What is about no environment, such as of the settings of the computer, names none.
      snack("Copied");
      state.environment = "wsl:Ubuntu";
      renameEnvironmentSnacks();
      expect(stack.said()).toEqual(["This computer: Removed api", "Copied"]);
      // One that comes while the other is shown is named from the start, and keeps its words without the name.
      snack("Undoing\u2026", undefined, undefined, true, "local");
      snack("Removed web", "Undo", () => {}, false, "wsl:Ubuntu");
      expect(stack.said().slice(2)).toEqual(["This computer: Undoing\u2026", "Removed web"]);
      state.environment = "local";
      renameEnvironmentSnacks();
      expect(stack.said()).toEqual(["Removed api", "Copied", "Undoing\u2026", "Ubuntu: Removed web"]);
    } finally {
      state.environment = "local";
      state.environments = null;
    }
  });

  // The person chooses another environment: what was offered stays, and its button asks the environment of the change (environment-snacks.test.ts).
  it("about an environment stays as the person chooses another one, which names it", () => {
    vi.stubGlobal("localStorage", { setItem: () => {} });
    state.environments = { environments: [{ id: "local", kind: "local", name: "", running: true }, { id: "wsl:Ubuntu", kind: "wsl", name: "Ubuntu", running: true }], discovering: false };
    snack("Removed api", "Undo", () => {}, false, "local");
    snack("Copied");
    try {
      selectEnvironment("wsl:Ubuntu");
      expect(stack.shown().map((bar) => bar.removed)).toEqual([false, false]);
      expect(stack.said()).toEqual(["This computer: Removed api", "Copied"]);
    } finally {
      state.environment = "local";
      state.environments = null;
    }
  });

  // A bar is a live region: a screen reader reads again what is written in it, also where the words are those that it had.
  it("is not written again where what it says does not change as another environment is shown", () => {
    state.environments = { environments: [{ id: "local", kind: "local", name: "", running: true }, { id: "wsl:Ubuntu", kind: "wsl", name: "Ubuntu", running: true }, { id: "container:dev", kind: "container", name: "dev", running: true }], discovering: false };
    try {
      snack("Removed api", "Undo", () => {}, false, "local");
      const span = stack.children[0].children[0];
      let text = span.textContent;
      const written = vi.fn((next: string) => void (text = next));
      Object.defineProperty(span, "textContent", { get: () => text, set: written });
      // From one other environment to another, the words stay those of the one that is left.
      for (const shown of ["wsl:Ubuntu", "container:dev", "local"]) {
        state.environment = shown;
        renameEnvironmentSnacks();
      }
      expect(written.mock.calls).toEqual([["This computer: Removed api"], ["Removed api"]]);
    } finally {
      state.environment = "local";
      state.environments = null;
    }
  });

  // A bar that was closed is none of those that a switch says again: its copy only plays its leaving.
  it("leaves the copy of one that is leaving as it was", () => {
    state.environments = { environments: [{ id: "local", kind: "local", name: "", running: true }, { id: "wsl:Ubuntu", kind: "wsl", name: "Ubuntu", running: true }], discovering: false };
    try {
      snack("Marked as read", "Undo", () => {}, false, "local")();
      state.environment = "wsl:Ubuntu";
      renameEnvironmentSnacks();
      const [leaving] = stack.children.filter((bar) => bar.className === "snack leaving");
      expect(leaving.querySelector("span")?.textContent).toBe("Marked as read");
    } finally {
      state.environment = "local";
      state.environments = null;
    }
  });

  it("is given no time where it stays, with no action, and about an environment, and goes by what it answers", () => {
    const dismiss = snack("Undoing\u2026", undefined, undefined, true, "local");
    snack("Copied");
    expect(timers.map((timer) => timer.wait)).toEqual([4000]);
    const [going] = stack.children;
    expect(going.children.map((child) => child.tag)).toEqual(["span", "button"]);
    expect([going.dataset.stays, going.dataset.environment]).toEqual(["", "local"]);
    dismiss();
    expect(going.removed).toBe(true);
  });

  it("takes the place of one that says the same, where neither undoes anything", () => {
    snack("Copied");
    snack("Copied");
    expect(stack.children.map((bar) => bar.removed)).toEqual([true, false]);
  });

  // The folders of two projects have one name, and both are removed: each has its own way back.
  it("is not taken away by another that says the same, where its action undoes what was done in the environment", () => {
    snack("Removed api", "Undo", () => {}, false, "local");
    snack("Removed api", "Undo", () => {}, false, "local");
    snack("Removed api");
    expect(stack.children.map((bar) => bar.removed)).toEqual([false, false, false]);
  });

  // Many undos, as of findings that are ignored one after the other, would fill the window: three at most, the newest, as the
  // desktop shows them. One that only says something is no part of them.
  it("keeps three of those that offer something or stay, the newest", () => {
    snack("one", "Undo", () => {});
    snack("two", "Undo", () => {});
    snack("Copied");
    snack("three", "Undo", () => {});
    expect(stack.children.map((bar) => bar.removed)).toEqual([false, false, false, false]);
    snack("four", undefined, undefined, true);
    expect(stack.children.map((bar) => bar.removed)).toEqual([true, false, false, false, false]);
  });

  // What goes by itself is there for a while only anyway; what stays is what nobody has closed, such as why something was not undone.
  it("takes away the oldest of those that go by themselves before any that stays", () => {
    snack("Install java@21 failed", "View", () => {}, true);
    snack("two", "Undo", () => {});
    snack("three", "Undo", () => {});
    snack("four", "Undo", () => {});
    expect(stack.said()).toEqual(["Install java@21 failed", "three", "four"]);
    snack("Not undone: a", undefined, undefined, true);
    expect(stack.said()).toEqual(["Install java@21 failed", "four", "Not undone: a"]);
  });

  it("shows the newest one too where all the others stay, and takes the oldest of those", () => {
    for (const one of ["a", "b", "c"]) snack("Not undone: " + one, undefined, undefined, true);
    snack("Removed api", "Undo", () => {});
    expect(stack.said()).toEqual(["Not undone: b", "Not undone: c", "Removed api"]);
    // The one that goes by itself makes room for one that stays, though it is newer than the others.
    snack("Not undone: d", undefined, undefined, true);
    expect(stack.said()).toEqual(["Not undone: b", "Not undone: c", "Not undone: d"]);
  });

  // The copy that plays the leaving of one that was closed was counted as one of the three, and the oldest of them, a failure
  // that nobody had read, went in its place.
  it("does not count the copy that plays the leaving of one that was closed", () => {
    snack("Install java@21 failed", "View", () => {}, true);
    snack("Install java@22 failed", "View", () => {}, true);
    // A newer mark of the notices takes the place of the one before, which leaves as it does. Its Undo is about the environment
    // that is shown, and so no bar that says the same takes the copy away.
    snack("Marked as read", "Undo", () => {}, false, "local")();
    expect(stack.children.filter((bar) => bar.className === "snack leaving")).toHaveLength(1);
    snack("Marked as read", "Undo", () => {}, false, "local");
    const shown = stack.children.filter((bar) => !bar.removed && bar.className === "snack");
    expect(shown.map((bar) => bar.children[0].textContent)).toEqual(["Install java@21 failed", "Install java@22 failed", "Marked as read"]);
  });

  it("says nothing, and answers something that takes nothing away, where the page has no stack of messages", () => {
    vi.stubGlobal("document", { getElementById: () => null });
    const dismiss = snack("Marked as read", "Undo", () => {});
    expect(dismiss).toBeTypeOf("function");
    expect(() => dismiss()).not.toThrow();
    expect(timers).toEqual([]);
  });
});

// How a bar comes and goes is surfaces.ts' (it has the tests of how); here it is that the page asks it to, in the order that it needs.
describe("the motion of a snack bar", () => {
  beforeEach(() => {
    vi.mocked(arrive).mockClear();
    vi.mocked(depart).mockClear();
  });

  it("rises into its place when it is added, and its action, if it has one, pulses once", () => {
    // It is in the stack when it is asked to come: its place is what it rises into.
    const placed: boolean[] = [];
    const real = vi.mocked(arrive).getMockImplementation()!;
    vi.mocked(arrive).mockImplementationOnce((bar, action) => {
      placed.push(stack.children.includes(bar as unknown as FakeNode));
      real(bar, action);
    });
    snack("Copied");
    snack("Marked as read", "Undo", () => {});
    const [plain, asked] = stack.children;
    const calls = vi.mocked(arrive).mock.calls;
    expect(calls.length).toBe(2);
    expect(calls[0][0]).toBe(plain);
    expect(calls[0][1] ?? null).toBeNull();
    expect(placed).toEqual([true]);
    expect(calls[1][0]).toBe(asked);
    expect(calls[1][1]).toBe(asked.children[1]);
    expect((calls[1][1] as unknown as FakeNode).tag).toBe("button");
  });

  it("sinks away on a copy of itself when it is dismissed, once, while it is still in the stack, and goes at once", () => {
    const seen: boolean[] = [];
    const real = vi.mocked(depart).getMockImplementation()!;
    vi.mocked(depart).mockImplementationOnce((bar) => {
      seen.push((bar as unknown as FakeNode).removed);
      real(bar);
    });
    const dismiss = snack("Copied");
    const [bar] = stack.children;
    dismiss();
    dismiss();
    expect(vi.mocked(depart).mock.calls.length).toBe(1);
    expect(vi.mocked(depart).mock.calls[0][0]).toBe(bar);
    // It is asked to go before it is taken out, as the copy that plays it is put after it; and it is out of the stack as it goes.
    expect(seen).toEqual([false]);
    expect(bar.removed).toBe(true);
    expect(stack.children.filter((one) => one.className === "snack leaving")).toHaveLength(1);
  });

  it("leaves as it does when its own action is pressed, and when a newer bar takes its place", () => {
    snack("Marked as read", "Undo", () => {});
    stack.children[0].children[1].onclick!();
    expect(vi.mocked(depart).mock.calls.length).toBe(1);
    snack("Copied");
    snack("Copied");
    expect(vi.mocked(depart).mock.calls.length).toBe(1);
    // The bar that a newer one replaces is taken out of the stack where it is, and has no leaving of its own to play: the copy that is
    // left is the one of the bar whose action was pressed.
    expect(stack.children.filter((one) => !one.removed && one.className === "snack").map((one) => one.children[0].textContent)).toEqual(["Copied"]);
    expect(stack.children.filter((one) => one.className === "snack leaving")).toHaveLength(1);
  });
});
