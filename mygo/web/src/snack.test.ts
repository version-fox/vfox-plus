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

// The little of the page that a snack bar needs: the stack of the messages, and elements that can be added to it and taken away.
class Node {
  className = "";
  textContent = "";
  type = "";
  dataset: Record<string, string> = {};
  onclick: (() => void) | null = null;
  children: Node[] = [];
  removed = false;
  private attributes = new Map<string, string>();
  constructor(readonly tag: string) {}
  setAttribute(name: string, value: string) {
    this.attributes.set(name, value);
  }
  appendChild(child: Node) {
    this.children.push(child);
  }
  remove() {
    this.removed = true;
  }
  querySelector(selector: string): Node | null {
    return selector === "span" ? (this.children.find((child) => child.tag === "span") ?? null) : null;
  }
}

class Stack extends Node {
  querySelectorAll(selector: string): Node[] {
    const stays = selector.includes("[data-stays]");
    const environment = selector.includes("[data-environment]");
    return this.children.filter(
      (child) =>
        !child.removed && (environment ? "environment" in child.dataset : selector.includes(":not") ? !("stays" in child.dataset) : stays ? "stays" in child.dataset : true),
    );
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

  it("says nothing, and answers something that takes nothing away, where the page has no stack of messages", () => {
    stack = null;
    const dismiss = snack("Marked as read", "Undo", () => {});
    expect(dismiss).toBeTypeOf("function");
    expect(() => dismiss()).not.toThrow();
    expect(timers).toEqual([]);
  });
});
