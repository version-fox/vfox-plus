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
import { dismissEnvironmentSnacks, snack } from "./api";
import { selectEnvironment } from "./environments";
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

// The little of the page that a snack bar needs: the stack of the messages, and elements that can be added to it and taken away.
class Node {
  className = "";
  textContent = "";
  type = "";
  dataset: Record<string, string> = {};
  onclick: (() => void) | null = null;
  children: Node[] = [];
  parent: Node | null = null;
  removed = false;
  inert = false;
  private attributes = new Map<string, string>();
  constructor(readonly tag: string) {}
  setAttribute(name: string, value: string) {
    this.attributes.set(name, value);
  }
  appendChild(child: Node) {
    child.parent = this;
    this.children.push(child);
  }
  remove() {
    this.removed = true;
  }
  get isConnected(): boolean {
    return !this.removed;
  }
  get classList() {
    return { add: (name: string) => void (this.className = [this.className, name].filter(Boolean).join(" ")) };
  }
  // What the copy that plays the leaving of a bar needs (leaveCopy): a bar holds no field whose value it would copy.
  cloneNode(): Node {
    const copy = new Node(this.tag);
    Object.assign(copy, { className: this.className, textContent: this.textContent, type: this.type, dataset: { ...this.dataset } });
    for (const child of this.children) copy.appendChild(child.cloneNode());
    return copy;
  }
  after(node: Node) {
    node.parent = this.parent;
    this.parent!.children.splice(this.parent!.children.indexOf(this) + 1, 0, node);
  }
  querySelector(selector: string): Node | null {
    return selector === "span" ? (this.children.find((child) => child.tag === "span") ?? null) : null;
  }
  querySelectorAll(_selector: string): Node[] {
    return [];
  }
}

class Stack extends Node {
  // The bars that have the classes and the data attributes that the selector asks for, `.x` and `[data-x]`, and none of those that
  // it refuses, `:not(…)`.
  override querySelectorAll(selector: string): Node[] {
    const conditions = (text: string) =>
      [...text.matchAll(/\[data-(\w+)\]|\.([\w-]+)/g)].map(([, data, name]) => (node: Node) => (data ? data in node.dataset : node.className.split(" ").includes(name)));
    const refused = [...selector.matchAll(/:not\(([^)]*)\)/g)].flatMap((found) => conditions(found[1]));
    const wanted = conditions(selector.replace(/:not\([^)]*\)/g, ""));
    return this.children.filter((child) => !child.removed && wanted.every((has) => has(child)) && !refused.some((has) => has(child)));
  }
}

let stack: Stack | null;
const timers: { run: () => void; wait: number }[] = [];

beforeEach(() => {
  stack = new Stack("div");
  timers.length = 0;
  vi.stubGlobal("document", { getElementById: (id: string) => (id === "snacks" ? stack : null), createElement: (tag: string) => new Node(tag) });
  vi.stubGlobal("window", { setTimeout: (run: () => void, wait: number) => timers.push({ run, wait }) });
});
afterEach(() => vi.unstubAllGlobals());

describe("a snack bar", () => {
  it("is added to the stack of the messages, with its words and the action that it offers", () => {
    snack("Marked as read", "Undo", () => {});
    const [bar] = stack!.children;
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
    const [bar] = stack!.children;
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
    const button = stack!.children[0].children[1];
    button.onclick!();
    expect(stack!.children[0].removed).toBe(true);
    expect(undo).toHaveBeenCalledTimes(1);
    dismiss();
    expect(undo).toHaveBeenCalledTimes(1);
  });

  it("whose action is about the environment that is shown goes as another one is shown, and the others stay", () => {
    snack("Marked as read", "Undo", () => {}, false, true);
    snack("Copied");
    dismissEnvironmentSnacks();
    expect(stack!.children.map((bar) => bar.removed)).toEqual([true, false]);
  });

  // The Undo of a change of a group says that it is going on with a bar that stays and is about the environment (groups.ts), and has no action:
  // it is there as long as the undo takes, which no time that it is given would match, and goes as another environment is shown, or by what it answers.
  it("that stays, has no action and is about the environment that is shown is given no time, goes as another one is shown, and by what it answers", () => {
    const dismiss = snack("Undoing…", undefined, undefined, true, true);
    snack("Copied");
    expect(timers.map((timer) => timer.wait)).toEqual([4000]);
    const [going] = stack!.children;
    expect(going.children.map((child) => child.tag)).toEqual(["span", "button"]);
    expect([going.dataset.stays, going.dataset.environment]).toEqual(["", ""]);
    dismissEnvironmentSnacks();
    expect(stack!.children.map((bar) => bar.removed)).toEqual([true, false]);
    // What it answers takes away one that is shown, and nothing where it is gone already.
    const next = snack("Undoing…", undefined, undefined, true, true);
    const shown = stack!.children[2];
    expect(shown.removed).toBe(false);
    next();
    expect(shown.removed).toBe(true);
    dismiss();
    // The bar that was closed while it was shown leaves a copy behind, which plays its leaving (depart): it is the fourth.
    expect(stack!.children.slice(0, 3).map((bar) => bar.removed)).toEqual([true, false, true]);
  });

  // Choosing another environment takes them away, so that their button does not act on it.
  it("whose action is about the environment that is shown goes as the person chooses another one", () => {
    vi.stubGlobal("localStorage", { setItem: () => {} });
    snack("Removed api", "Undo", () => {}, false, true);
    snack("Copied");
    try {
      selectEnvironment("wsl:Ubuntu");
      expect(stack!.children.map((bar) => bar.removed)).toEqual([true, false]);
    } finally {
      state.environment = "local";
    }
  });

  it("takes the place of one that says the same, where neither undoes anything", () => {
    snack("Copied");
    snack("Copied");
    expect(stack!.children.map((bar) => bar.removed)).toEqual([true, false]);
  });

  // The folders of two projects have one name, and both are removed: each has its own way back.
  it("is not taken away by another that says the same, where its action undoes what was done in the environment", () => {
    snack("Removed api", "Undo", () => {}, false, true);
    snack("Removed api", "Undo", () => {}, false, true);
    snack("Removed api");
    expect(stack!.children.map((bar) => bar.removed)).toEqual([false, false, false]);
  });

  // Many undos, as of findings that are ignored one after the other, would fill the window: three at most, the newest, as the
  // desktop shows them. One that only says something is no part of them.
  it("keeps three of those that offer something or stay, the newest", () => {
    snack("one", "Undo", () => {});
    snack("two", "Undo", () => {});
    snack("Copied");
    snack("three", "Undo", () => {});
    expect(stack!.children.map((bar) => bar.removed)).toEqual([false, false, false, false]);
    snack("four", undefined, undefined, true);
    expect(stack!.children.map((bar) => bar.removed)).toEqual([true, false, false, false, false]);
  });

  // The copy that plays the leaving of one that was closed was counted as one of the three, and the oldest of them, a failure
  // that nobody had read, went in its place.
  it("does not count the copy that plays the leaving of one that was closed", () => {
    snack("Install java@21 failed", "View", () => {}, true);
    snack("Install java@22 failed", "View", () => {}, true);
    // A newer mark of the notices takes the place of the one before, which leaves as it does. Its Undo is about the environment
    // that is shown, and so no bar that says the same takes the copy away.
    snack("Marked as read", "Undo", () => {}, false, true)();
    expect(stack!.children.filter((bar) => bar.className === "snack leaving")).toHaveLength(1);
    snack("Marked as read", "Undo", () => {}, false, true);
    const shown = stack!.children.filter((bar) => !bar.removed && bar.className === "snack");
    expect(shown.map((bar) => bar.children[0].textContent)).toEqual(["Install java@21 failed", "Install java@22 failed", "Marked as read"]);
  });

  it("says nothing, and answers something that takes nothing away, where the page has no stack of messages", () => {
    stack = null;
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
      placed.push(stack!.children.includes(bar as unknown as Node));
      real(bar, action);
    });
    snack("Copied");
    snack("Marked as read", "Undo", () => {});
    const [plain, asked] = stack!.children;
    const calls = vi.mocked(arrive).mock.calls;
    expect(calls.length).toBe(2);
    expect(calls[0][0]).toBe(plain);
    expect(calls[0][1] ?? null).toBeNull();
    expect(placed).toEqual([true]);
    expect(calls[1][0]).toBe(asked);
    expect(calls[1][1]).toBe(asked.children[1]);
    expect((calls[1][1] as unknown as Node).tag).toBe("button");
  });

  it("sinks away on a copy of itself when it is dismissed, once, while it is still in the stack, and goes at once", () => {
    const seen: boolean[] = [];
    const real = vi.mocked(depart).getMockImplementation()!;
    vi.mocked(depart).mockImplementationOnce((bar) => {
      seen.push((bar as unknown as Node).removed);
      real(bar);
    });
    const dismiss = snack("Copied");
    const [bar] = stack!.children;
    dismiss();
    dismiss();
    expect(vi.mocked(depart).mock.calls.length).toBe(1);
    expect(vi.mocked(depart).mock.calls[0][0]).toBe(bar);
    // It is asked to go before it is taken out, as the copy that plays it is put after it; and it is out of the stack as it goes.
    expect(seen).toEqual([false]);
    expect(bar.removed).toBe(true);
    expect(stack!.children.filter((one) => one.className === "snack leaving")).toHaveLength(1);
  });

  it("leaves as it does when its own action is pressed, and when a newer bar takes its place", () => {
    snack("Marked as read", "Undo", () => {});
    stack!.children[0].children[1].onclick!();
    expect(vi.mocked(depart).mock.calls.length).toBe(1);
    snack("Copied");
    snack("Copied");
    expect(vi.mocked(depart).mock.calls.length).toBe(1);
    // The bar that a newer one replaces is taken out of the stack where it is, and has no leaving of its own to play: the copy that is
    // left is the one of the bar whose action was pressed.
    expect(stack!.children.filter((one) => !one.removed && one.className === "snack").map((one) => one.children[0].textContent)).toEqual(["Copied"]);
    expect(stack!.children.filter((one) => one.className === "snack leaving")).toHaveLength(1);
  });
});
