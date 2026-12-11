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

// What lies over the pages is none of these tests'.
vi.mock("./overlay", () => ({ closeOverlays: vi.fn(), openSheet: vi.fn() }));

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
