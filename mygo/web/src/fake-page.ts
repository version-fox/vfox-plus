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

// A page for the tests of what lies over the pages and of the frame, which have no browser: elements with the little that
// these read and write, of which one has the focus, as a browser gives it, and helpers that read the templates of
// lit-html, whose drawing the tests replace. Only tests import it.

import { nothing } from "lit-html";

export class FakeElement {
  id: string;
  classes = new Set<string>();
  attributes = new Map<string, string>();
  parentElement: FakeElement | null = null;
  children: FakeElement[] = [];
  /** What querySelector answers, by selector. */
  found = new Map<string, FakeElement>();
  textContent = "";
  scrollTop = 0;
  offsetHeight = 0;
  title = "";
  hidden = false;
  /** Whether a style draws it (not display: none), which a test turns off for what a change of page hides. */
  shown = true;
  /** The visibility that its style gives it, which a test sets to "hidden" for what is laid out and not seen; what it holds is hidden with it. */
  visibility = "visible";
  /** Whether it is a control that is unavailable, which takes no focus. */
  disabled = false;
  /** The order of the Tab key: what takes the focus without being a stop of it is set to -1. */
  tabIndex = 0;
  className = "";
  dataset: Record<string, string> = {};
  onclick: ((event: unknown) => void) | null = null;
  private inertness = false;
  style: Record<string, string> & { setProperty(name: string, value: string): void } = Object.assign(
    {} as Record<string, string>,
    { setProperty: (name: string, value: string) => void (this.style[name] = value) },
  );

  constructor(
    private page: FakePage,
    id = "",
  ) {
    this.id = id;
  }

  classList = {
    add: (name: string) => void this.classes.add(name),
    remove: (name: string) => void this.classes.delete(name),
    contains: (name: string) => this.classes.has(name),
    toggle: (name: string, force?: boolean) => {
      const on = force ?? !this.classes.has(name);
      if (on) this.classes.add(name);
      else this.classes.delete(name);
      return on;
    },
  };

  get inert(): boolean {
    return this.inertness;
  }

  // What becomes inert loses the focus, which the page then has.
  set inert(value: boolean) {
    this.inertness = value;
    if (value && this.holds(this.page.activeElement)) this.page.activeElement = this.page.body;
  }

  /** Whether it is in the page: not once it was taken away. */
  private removed = false;

  get isConnected(): boolean {
    return !this.removed;
  }

  /**
   * A copy of it with what it holds, as cloneNode(true) makes it: no listener comes with it, and getElementById does not find
   * it, which finds the first of an id.
   */
  cloneNode(): FakeElement {
    const copy = new FakeElement(this.page, this.id);
    for (const name of this.classes) copy.classes.add(name);
    for (const [name, value] of this.attributes) copy.attributes.set(name, value);
    Object.assign(copy, { textContent: this.textContent, className: this.className, shown: this.shown, dataset: { ...this.dataset } });
    for (const child of this.children) copy.appendChild(child.cloneNode());
    return copy;
  }

  /** Puts an element beside it, after it. */
  after(element: FakeElement): void {
    const parent = this.parentElement;
    if (!parent) return;
    element.parentElement = parent;
    parent.children.splice(parent.children.indexOf(this) + 1, 0, element);
  }

  remove(): void {
    if (this.parentElement) this.parentElement.children = this.parentElement.children.filter((child) => child !== this);
    this.parentElement = null;
    this.removed = true;
  }

  private heard = new Map<string, Set<(event: unknown) => void>>();

  addEventListener(type: string, listener: (event: unknown) => void): void {
    if (!this.heard.has(type)) this.heard.set(type, new Set());
    this.heard.get(type)!.add(listener);
  }

  removeEventListener(type: string, listener: (event: unknown) => void): void {
    this.heard.get(type)?.delete(listener);
  }

  /** Tells its listeners of an event, such as the focusin that comes up from what it holds. */
  dispatch(type: string, event: object): void {
    for (const listener of [...(this.heard.get(type) ?? [])]) listener(event);
  }

  /** The fields of what is copied, whose values a copy takes over: the fake page has no field that holds one. */
  querySelectorAll(_selector: string): FakeElement[] {
    return [];
  }

  setAttribute(name: string, value: string): void {
    this.attributes.set(name, value);
  }

  getAttribute(name: string): string | null {
    return this.attributes.get(name) ?? null;
  }

  toggleAttribute(name: string, force?: boolean): boolean {
    const on = force ?? !this.attributes.has(name);
    if (on) this.attributes.set(name, "");
    else this.attributes.delete(name);
    return on;
  }

  querySelector(selector: string): FakeElement | null {
    return this.found.get(selector) ?? null;
  }

  appendChild(child: FakeElement): void {
    if (child.parentElement) child.parentElement.children = child.parentElement.children.filter((c) => c !== child);
    child.parentElement = this;
    this.children.push(child);
  }

  holds(other: FakeElement | null): boolean {
    for (let at = other; at; at = at.parentElement) if (at === this) return true;
    return false;
  }

  /** The boxes that it is drawn in: none for what a style hides, as a browser says, which cannot be focused either. */
  getClientRects(): unknown[] {
    return this.shown ? [{}] : [];
  }

  /** Whether the selector matches it: `[inert]`, another attribute such as `[data-x]`, or a class, which are all that the code under test asks for. */
  matches(selector: string): boolean {
    if (selector === "[inert]") return this.inert;
    const attribute = /^\[([\w-]+)\]$/.exec(selector)?.[1];
    if (attribute) return this.attributes.has(attribute);
    const name = /^\.([\w-]+)$/.exec(selector)?.[1];
    if (name) return this.classes.has(name);
    throw new Error("the fake page knows no selector " + selector);
  }

  /** It, or the nearest element that holds it, that the selector matches (see matches). */
  closest(selector: string): FakeElement | null {
    for (let at: FakeElement | null = this; at; at = at.parentElement) if (at.matches(selector)) return at;
    return null;
  }

  /** Whether it or one that holds it is hidden by its style. */
  hiddenByStyle(): boolean {
    for (let at: FakeElement | null = this; at; at = at.parentElement) if (at.visibility === "hidden") return true;
    return false;
  }

  focus(): void {
    if (this.closest("[inert]") || this.hiddenByStyle() || this.disabled || !this.shown) return;
    this.page.activeElement = this;
  }
}

/**
 * What getComputedStyle answers of an element of the fake page, of which the code under test reads the visibility, and the custom
 * properties of the style sheet, which the page has none of.
 */
export const computedStyle = (element: FakeElement): { visibility: string; getPropertyValue(name: string): string } => ({
  visibility: element.hiddenByStyle() ? "hidden" : "visible",
  getPropertyValue: () => "",
});

export class FakePage {
  body: FakeElement = new FakeElement(this, "body");
  activeElement: FakeElement = this.body;
  /** The title of the document, which the tab and the history say. */
  title = "";
  byId = new Map<string, FakeElement>();
  /** What querySelector answers, and querySelectorAll, by selector. */
  one = new Map<string, FakeElement>();
  all = new Map<string, FakeElement[]>();
  documentElement = new FakeElement(this, "html");
  private listeners = new Map<string, Set<(event: unknown) => void>>();

  element(id: string, parent: FakeElement = this.body): FakeElement {
    const element = new FakeElement(this, id);
    parent.appendChild(element);
    if (id) this.byId.set(id, element);
    return element;
  }

  getElementById(id: string): FakeElement | null {
    return this.byId.get(id) ?? null;
  }

  querySelector(selector: string): FakeElement | null {
    return this.one.get(selector) ?? null;
  }

  querySelectorAll(selector: string): FakeElement[] {
    return this.all.get(selector) ?? [];
  }

  addEventListener(type: string, listener: (event: unknown) => void): void {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type)!.add(listener);
  }

  removeEventListener(type: string, listener: (event: unknown) => void): void {
    this.listeners.get(type)?.delete(listener);
  }

  /** Presses a key, which the listeners of the page get, with what else the browser says of it, such as isComposing. */
  press(key: string, over: Record<string, unknown> = {}): void {
    for (const listener of [...(this.listeners.get("keydown") ?? [])]) listener({ key, preventDefault: () => {}, ...over });
  }
}

/**
 * The page of what lies over the pages (index.html): the frame and its navigation bar, the sheet, the confirmation over it,
 * the menu and the messages. A button on the page has the focus.
 */
export function overlaidPage() {
  const page = new FakePage();
  const app = page.element("app");
  const bar = page.element("barNav");
  page.all.set(".app, #barNav", [app, bar]);
  const button = page.element("button", app);
  const scrim = page.element("scrim");
  const confirmation = page.element("", scrim);
  scrim.found.set(".dialog", confirmation);
  for (const id of ["dlgTitle", "dlgBody", "dlgCancel", "dlgOk"]) page.element(id, confirmation);
  const sheet = page.element("sheet");
  const dialog = page.element("", sheet);
  sheet.found.set(".dialog", dialog);
  const field = page.element("field", dialog);
  dialog.found.set("[data-autofocus]", field);
  for (const id of ["sheetBody", "sheetTitle", "sheetIcon"]) page.element(id, dialog);
  page.element("menu");
  const snacks = page.element("snacks");
  page.element("error", snacks);
  button.focus();
  return { page, app, bar, button, scrim, confirmation, sheet, dialog, field, snacks };
}

/** The markup and the values that a template of lit-html holds, with what its directives repeat() and keyed() draw. */
export function drawn(part: unknown): string {
  if (part === nothing || part === null || part === undefined || typeof part === "function") return "";
  if (Array.isArray(part)) return part.map(drawn).join("");
  if (typeof part !== "object") return String(part);
  const { strings, values = [], _$litDirective$: directive } = part as { strings?: string[]; values?: unknown[]; _$litDirective$?: unknown };
  if (directive) return directed(values).map(drawn).join("");
  return (strings ?? []).map((text, index) => text + (index < values.length ? drawn(values[index]) : "")).join("");
}

/**
 * What the markup says between its tags: each tag, from a `<` to the next `>`, is taken out in one scan of the markup, and what stays is
 * the text (a `<` that no `>` follows stays with what comes after it). The tests read what a template says with it; it makes nothing
 * safe to put on a page, and none of them does, so that it is no replacement of a pattern, which leaves what the pattern makes of what it
 * takes out (CodeQL: incomplete multi-character sanitization).
 */
export function textBetweenTags(markup: string): string {
  let text = "";
  let at = 0;
  for (;;) {
    const open = markup.indexOf("<", at);
    const close = open < 0 ? -1 : markup.indexOf(">", open);
    if (close < 0) return text + markup.slice(at);
    text += markup.slice(at, open);
    at = close + 1;
  }
}

// What repeat(items, key, draw) or keyed(key, part) draws, and else the values of the directive.
function directed(values: unknown[]): unknown[] {
  const [first, second, draw] = values;
  if (typeof draw === "function") return (first as unknown[]).map((item, index) => draw(item, index));
  return values.length === 2 ? [second] : values;
}

/**
 * The value that a template binds where its markup has `binding` after each `mark`, in the order of the page: such as the handlers
 * `@click=` of the buttons that have `data-use=`, one for each button.
 */
export function allBound(part: unknown, mark: string, binding: string): unknown[] {
  if (Array.isArray(part)) return part.flatMap((one) => allBound(one, mark, binding));
  if (!part || typeof part !== "object") return [];
  const { strings = [], values = [], _$litDirective$: directive } = part as { strings?: string[]; values?: unknown[]; _$litDirective$?: unknown };
  const found: unknown[] = [];
  strings.forEach((text, at) => {
    if (!text.includes(mark)) return;
    const next = strings.findIndex((after, index) => index >= at && index < values.length && after.endsWith(binding));
    if (next >= 0) found.push(values[next]);
  });
  // What repeat() and keyed() draw is among their values.
  return [...found, ...allBound(directive ? directed(values) : values, mark, binding)];
}

/**
 * The values that a template gives each use of a directive, in the order of the page, with what repeat() and keyed() draw looked into: how a
 * test reads what the page asks of a directive that is bound to an element and has no markup to be found by. `made` is a result of calling the
 * directive, with whatever values.
 */
export function givenTo(part: unknown, made: unknown): unknown[][] {
  const wanted = (made as { _$litDirective$?: unknown })._$litDirective$;
  const found: unknown[][] = [];
  const look = (one: unknown): void => {
    if (Array.isArray(one)) return one.forEach(look);
    if (!one || typeof one !== "object") return;
    const { values = [], _$litDirective$: directive } = one as { values?: unknown[]; _$litDirective$?: unknown };
    if (directive === wanted) {
      found.push(values);
      return;
    }
    look(directive ? directed(values) : values);
  };
  look(part);
  return found;
}

/**
 * The value that a template binds where its markup has `binding` after `mark`, such as the handler `@click=` of the element
 * with `id="installConfirm"`; undefined where nothing does.
 */
export function bound(part: unknown, mark: string, binding: string): unknown {
  if (Array.isArray(part)) {
    for (const one of part) {
      const found = bound(one, mark, binding);
      if (found !== undefined) return found;
    }
    return undefined;
  }
  if (!part || typeof part !== "object") return undefined;
  const { strings = [], values = [], _$litDirective$: directive } = part as { strings?: string[]; values?: unknown[]; _$litDirective$?: unknown };
  if (directive) return bound(directed(values), mark, binding);
  for (let at = 0, marked = false; at < values.length; at++) {
    marked ||= strings[at].includes(mark);
    if (marked && strings[at].endsWith(binding)) return values[at];
  }
  return bound(values, mark, binding);
}
