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

// A page that has only the stack of the messages, for the tests of the snack bars, which have no browser: the little of the
// elements that a snack bar reads and writes. Only tests import it.

import { vi } from "vitest";

export class FakeNode {
  className = "";
  textContent = "";
  type = "";
  dataset: Record<string, string> = {};
  onclick: (() => void) | null = null;
  children: FakeNode[] = [];
  parent: FakeNode | null = null;
  removed = false;
  inert = false;
  private attributes = new Map<string, string>();
  constructor(readonly tag: string) {}
  setAttribute(name: string, value: string) {
    this.attributes.set(name, value);
  }
  appendChild(child: FakeNode) {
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
  cloneNode(): FakeNode {
    const copy = new FakeNode(this.tag);
    Object.assign(copy, { className: this.className, textContent: this.textContent, type: this.type, dataset: { ...this.dataset } });
    for (const child of this.children) copy.appendChild(child.cloneNode());
    return copy;
  }
  after(node: FakeNode) {
    node.parent = this.parent;
    this.parent!.children.splice(this.parent!.children.indexOf(this) + 1, 0, node);
  }
  querySelector(selector: string): FakeNode | null {
    return selector === "span" ? (this.children.find((child) => child.tag === "span") ?? null) : null;
  }
  querySelectorAll(_selector: string): FakeNode[] {
    return [];
  }
}

export class FakeStack extends FakeNode {
  // The bars that have the classes and the data attributes that the selector asks for, `.x` and `[data-x]`, and none of those that
  // it refuses, `:not(…)`.
  override querySelectorAll(selector: string): FakeNode[] {
    const conditions = (text: string) =>
      [...text.matchAll(/\[data-(\w+)\]|\.([\w-]+)/g)].map(([, data, name]) => (node: FakeNode) => (data ? data in node.dataset : node.className.split(" ").includes(name)));
    const refused = [...selector.matchAll(/:not\(([^)]*)\)/g)].flatMap((found) => conditions(found[1]));
    const wanted = conditions(selector.replace(/:not\([^)]*\)/g, ""));
    return this.children.filter((child) => !child.removed && wanted.every((has) => has(child)) && !refused.some((has) => has(child)));
  }

  /** The bars that are shown: not those that were taken away, nor the copies that play the leaving of one. */
  shown(): FakeNode[] {
    return this.querySelectorAll(".snack:not(.leaving)");
  }

  /** What the bars that are shown say, the oldest first. */
  said(): string[] {
    return this.shown().map((bar) => bar.querySelector("span")?.textContent ?? "");
  }

  /** Presses the button that offers something on the bar that says `text`. */
  press(text: string): void {
    const bar = this.shown().find((one) => one.querySelector("span")?.textContent === text);
    if (!bar) throw new Error(`no snack bar says ${JSON.stringify(text)}, of ${JSON.stringify(this.said())}`);
    const action = bar.children.find((child) => child.tag === "button" && child.className !== "snackclose");
    if (!action?.onclick) throw new Error(`the snack bar that says ${JSON.stringify(text)} offers nothing`);
    action.onclick();
  }
}

/** Stubs the page with a new stack of the messages, which it answers, and keeps the time that the bars are given. */
export function stubStack(timers: { run: () => void; wait: number }[] = []): FakeStack {
  const stack = new FakeStack("div");
  // Nothing else of the page is there: what looks for a row of a page finds none.
  vi.stubGlobal("document", {
    getElementById: (id: string) => (id === "snacks" ? stack : null),
    createElement: (tag: string) => new FakeNode(tag),
    querySelector: () => null,
    querySelectorAll: () => [],
  });
  vi.stubGlobal("window", { setTimeout: (run: () => void, wait: number) => timers.push({ run, wait }) });
  return stack;
}
