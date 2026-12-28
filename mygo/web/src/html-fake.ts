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

// The markup that a template of lit-html draws (`drawn` of fake-page.ts), made into the elements of motion-fake.ts, each with a box, so
// that the motion of a page can be read on the page that the code draws and not on one that a test builds by hand: which of its
// elements come in, in which order. It reads what `drawn` prints, which is not HTML as a browser takes it: what a template binds is not
// quoted, and may hold spaces (`class=item linkrow found selected data-found=a@1`), a handler leaves nothing after its `@click=`, and a
// boolean binding says its value (`?data-system=false`). A name that follows an unquoted value without an `=` after it is taken for a
// part of the value (`class=btn text data-fill @click=` has a class `data-fill`), which a class selector of the code under test never
// meets. Only tests import it.

import { FakeDocument, FakeNode } from "./motion-fake";

/** The elements that have no end tag. */
const VOID = new Set(["area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr"]);

export type Token = { kind: "open"; tag: string; attributes: [string, string][]; closed: boolean } | { kind: "close"; tag: string } | { kind: "text"; text: string };

// What follows the end of an unquoted value: the `>` of its tag, or the next attribute, which is a name and an `=` after a space.
const AFTER_VALUE = /\s+(?:\/?>|[^\s=>"']+=)/y;

/** Takes the markup apart into its tags and its text. */
export function tokenize(markup: string): Token[] {
  const tokens: Token[] = [];
  let at = 0;
  let text = "";
  const flush = () => {
    if (text) tokens.push({ kind: "text", text });
    text = "";
  };
  while (at < markup.length) {
    if (markup.startsWith("<!--", at)) {
      const end = markup.indexOf("-->", at);
      at = end < 0 ? markup.length : end + 3;
      continue;
    }
    const next = markup[at + 1] ?? "";
    if (markup[at] !== "<" || !/[A-Za-z/]/.test(next)) {
      text += markup[at++];
      continue;
    }
    flush();
    if (next === "/") {
      const end = markup.indexOf(">", at);
      tokens.push({ kind: "close", tag: markup.slice(at + 2, end < 0 ? markup.length : end).trim().toLowerCase() });
      at = end < 0 ? markup.length : end + 1;
      continue;
    }
    const tag = /^[A-Za-z][\w:-]*/.exec(markup.slice(at + 1))![0];
    at += 1 + tag.length;
    const attributes: [string, string][] = [];
    let closed = false;
    for (;;) {
      while (at < markup.length && /\s/.test(markup[at])) at++;
      if (at >= markup.length) break;
      if (markup[at] === ">") {
        at++;
        break;
      }
      if (markup.startsWith("/>", at)) {
        closed = true;
        at += 2;
        break;
      }
      const start = at;
      while (at < markup.length && !/[\s=>]/.test(markup[at])) at++;
      let name = markup.slice(start, at);
      if (name.endsWith("/") && markup[at] === ">") {
        name = name.slice(0, -1);
        closed = true;
      }
      let value = "";
      if (markup[at] === "=") {
        at++;
        const quote = markup[at];
        if (quote === '"' || quote === "'") {
          const end = markup.indexOf(quote, at + 1);
          value = markup.slice(at + 1, end < 0 ? markup.length : end);
          at = end < 0 ? markup.length : end + 1;
        } else {
          const from = at;
          for (; at < markup.length; at++) {
            if (markup[at] === ">") break;
            if (/\s/.test(markup[at])) {
              AFTER_VALUE.lastIndex = at;
              if (AFTER_VALUE.test(markup)) break;
            }
          }
          value = markup.slice(from, at).trim();
        }
      }
      if (name) attributes.push([name, value]);
    }
    tokens.push({ kind: "open", tag: tag.toLowerCase(), attributes, closed: closed || VOID.has(tag.toLowerCase()) });
  }
  flush();
  return tokens;
}

/** The attributes of a template that a browser would take as attributes: not the handlers (`@click`), the properties (`.value`) and the booleans (`?hidden`), which are the template's own. */
const ordinary = (name: string) => !/^[@.?]/.test(name);

/** Builds the elements of the markup under `parent`, and gives back those that are directly in it. */
export function build(page: FakeDocument, markup: string, parent: FakeNode): FakeNode[] {
  const made: FakeNode[] = [];
  const open: FakeNode[] = [];
  const texts = new Map<FakeNode, string>();
  for (const token of tokenize(markup)) {
    if (token.kind === "text") {
      const into = open[open.length - 1];
      if (into && token.text.trim()) texts.set(into, (texts.get(into) ?? "") + token.text);
      continue;
    }
    if (token.kind === "close") {
      // The nearest element that this one ends; a stray end tag ends nothing.
      for (let index = open.length - 1; index >= 0; index--) {
        if (open[index].tag === token.tag) {
          open.length = index;
          break;
        }
      }
      continue;
    }
    const element = page.createElement(token.tag);
    for (const [name, value] of token.attributes) {
      if (!ordinary(name)) continue;
      if (name === "hidden") element.hidden = true;
      // `data-tab` is `dataset.tab`, and `data-found-by` is `dataset.foundBy`, as the browser has it.
      if (name.startsWith("data-")) element.dataset[name.slice(5).replace(/-([a-z])/g, (_, letter: string) => letter.toUpperCase())] = value;
      element.setAttribute(name, value);
    }
    const into = open[open.length - 1];
    (into ?? parent).append(element);
    if (!into) made.push(element);
    if (!token.closed) open.push(element);
  }
  // What an element says is what it holds directly, where it holds no element.
  for (const [element, text] of texts) if (element.children.length === 0) element.text = text.replace(/\s+/g, " ").trim();
  return made;
}

// ---------------------------------------------------------------------------------------------------------------------
// Boxes

/** The height of what the page lays out as a block of its own, by class; what has none is as tall as what it holds. */
export const HEIGHTS: Record<string, number> = { pagehead: 72, grouphead: 40, search: 56, item: 56, note: 24, chips: 40, state: 320, loader: 48 };

/** The width of the page that the boxes are laid out in, and its distance from the left. */
export const WIDTH = 700;

const closedFold = (node: FakeNode) => node.classes.has("fold") && !node.classes.has("open");

/**
 * Lays out the elements under `node` as a browser does for the page that the style sheet makes: blocks one under the other, each
 * `HEIGHTS[class]` tall where its class says so and as tall as what it holds where not. What is hidden (`hidden`) has no box, and a
 * fold that is closed has none either, though what it holds is laid out inside of it as the browser lays it out: the fold is
 * `grid-template-rows: 0fr` with its content clipped, so that the rows in it keep boxes that are not empty (the rects that Chrome
 * gives them are those of the rows of the fold that is open, and `visibility: hidden` is all that says they are not seen).
 */
export function layOut(node: FakeNode, top = 0, left = 0): number {
  if (node.hidden) {
    node.box = { left, top, width: 0, height: 0 };
    zero(node);
    return 0;
  }
  const own = [...node.classes].map((name) => HEIGHTS[name]).find((height) => height !== undefined);
  let used = 0;
  if (closedFold(node)) {
    for (const child of node.children) {
      // Its one content box is clipped to the nothing that the fold gives it; what is in the box is laid out where it is.
      let inner = 0;
      for (const grandchild of child.children) inner += layOut(grandchild, top + inner, left);
      child.box = { left, top, width: WIDTH, height: 0 };
    }
    node.box = { left, top, width: WIDTH, height: 0 };
    return 0;
  }
  for (const child of node.children) used += layOut(child, top + used, left);
  const height = own ?? used;
  node.box = { left, top, width: WIDTH, height };
  return height;
}

function zero(node: FakeNode): void {
  for (const child of node.children) {
    child.box = { left: node.box.left, top: node.box.top, width: 0, height: 0 };
    zero(child);
  }
}

/**
 * The page that a template draws, as the pages of the interface are: `<main id="pages">` with an active `section.page` that holds
 * the markup, laid out from the top. Gives back the `pages` element that `enterPage` takes, and the active page that `unitsOf` takes.
 */
export function pageFrom(page: FakeDocument, markup: string): { pages: FakeNode; active: FakeNode } {
  const pages = page.createElement("main");
  pages.id = "pages";
  const active = page.createElement("section");
  active.className = "page active";
  pages.append(active);
  page.body.append(pages);
  build(page, markup, active);
  layOut(active);
  pages.box = { ...active.box };
  return { pages, active };
}
