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

// The task dock (dock.ts), as the desktop's has it (mygo/ui/pages/dock.go): one card for a task that goes on, one that failed and one that has just
// succeeded, which the dock stays on for the afterglow; and the line under its title, whose counts roll. The page has no DOM here: lit-html draws
// nowhere, and the template that it is given is read; the counts are the counter of motion.ts on fake elements, whose animations the tests step a frame
// at a time.

import { PartType, type Directive, type ElementPart, type PartInfo } from "lit-html/directive.js";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Task, TaskStatus } from "./api";
import { expectRollFrameByFrame } from "./count-fake";
import { counted } from "./dock-count";
import { dockLine, forgetDock, lineOf, renderDock } from "./dock";
import { drawn, textBetweenTags } from "./fake-page";
import { setLang } from "./i18n";
import { en } from "./i18n-en";
import { rollDuration, ROLL_STEP } from "./motion";
import { at, FakeDocument, FakeNode, FRAME, node } from "./motion-fake";
import { renderNow, setRenderer } from "./render";
import { state } from "./state";
import { AFTERGLOW } from "./task-motion";

const drawing = vi.hoisted(() => ({ result: undefined as unknown, renders: 0 }));
vi.mock("lit-html", async (original) => ({
  ...(await original<typeof import("lit-html")>()),
  render: (result: unknown) => {
    drawing.result = result;
    drawing.renders++;
  },
}));
vi.mock("./tasks", () => ({ cancelTask: vi.fn() }));
vi.mock("./router", () => ({ navigate: vi.fn() }));

// ---------------------------------------------------------------------------------------------------------------------
// The page

let nextId = 100;
const taskOf = (status: TaskStatus, extra: Partial<Task> = {}): Task =>
  ({ id: ++nextId, operation: "install", sdk: "nodejs", version: "24.11.0", status, errorMessage: "", environment: "local", progress: null, commandLine: "", droppedLines: 0, hasFullLog: false, log: [], ...extra }) as Task;

/** The dock of the page, and whether it is open. */
const dock = { open: false, inert: true };
let reduced = false;
let frames: ReturnType<typeof vi.fn>;

function reduce(on: boolean): void {
  reduced = on;
  vi.stubGlobal("matchMedia", () => ({ matches: reduced }));
}

beforeEach(() => {
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => {} });
  reduce(false);
  dock.open = false;
  dock.inert = true;
  drawing.result = undefined;
  drawing.renders = 0;
  vi.stubGlobal("document", {
    getElementById: (id: string) =>
      id === "dock" ? { classList: { toggle: (_: string, on: boolean) => void (dock.open = on) }, set inert(on: boolean) { dock.inert = on; } } : id === "dockContent" ? {} : null,
  });
  setRenderer(renderDock);
  forgetDock();
  state.route = { page: "registry" } as never;
  state.tasks = [];
  setLang("en");
});

afterEach(() => {
  forgetDock();
  setRenderer(() => {});
  setLang("en");
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** Draws the dock as the page does, for `tasks` on `page`, and gives what it drew. */
function show(tasks: Task[], page = "registry"): string {
  state.route = { page } as never;
  state.tasks = tasks;
  renderDock();
  return drawn(drawing.result);
}

/** What is said between the tags of a piece of markup. */
const textOf = (markup: string): string => textBetweenTags(markup).replace(/\s+/g, " ").trim();

// ---------------------------------------------------------------------------------------------------------------------
// The line under the title

describe("the line under the title of the dock", () => {
  const running = (progress: number | null = 0.42) => taskOf("running", { progress });
  const line = (task: Task, others: number, waiting: number) => dockLine({ task, running: others, queued: waiting });

  it("says how the task stands, how many others run, and how many wait, whole as it always did", () => {
    expect(lineOf(line(running(), 1, 2))).toBe("Downloading 42% · 1 more running · 2 queued");
    expect(lineOf(line(running(), 0, 2))).toBe("Downloading 42% · 2 queued");
    expect(lineOf(line(running(), 3, 0))).toBe("Downloading 42% · 3 more running");
    expect(lineOf(line(running(null), 0, 0))).toBe("Running");
    expect(lineOf(line(taskOf("queued"), 0, 1))).toBe("Queued · 1 queued");
  });

  it("is pieces, each of its words round its number, the separator at the end of the piece before it and in no text of its own, the others that run before those that wait", () => {
    expect(line(running(), 1, 2)).toEqual([
      { key: "doing", before: "Downloading 42%", after: " · " },
      { key: "running", before: "", number: 1, after: " more running · " },
      { key: "queued", before: "", number: 2, after: " queued" },
    ]);
    // A count of none is not there, and nor is the separator that went with it.
    expect(line(running(), 0, 2)).toEqual([
      { key: "doing", before: "Downloading 42%", after: " · " },
      { key: "queued", before: "", number: 2, after: " queued" },
    ]);
    expect(line(running(), 0, 0)).toEqual([{ key: "doing", before: "Downloading 42%", after: "" }]);
  });

  it("says a count of a thousand and more with the separators of its groups, as every count of the page is said, whole and in its pieces", () => {
    expect(lineOf(line(running(), 1234, 12345))).toBe("Downloading 42% · 1,234 more running · 12,345 queued");
    expect(lineOf(line(running(), 999, 1000))).toBe("Downloading 42% · 999 more running · 1,000 queued");
    // The piece keeps the count that it is for, which the number that rolls is written from.
    expect(line(running(), 1234, 0)[1]).toEqual({ key: "running", before: "", number: 1234, after: " more running" });
    setLang("zh");
    expect(lineOf(line(running(), 1234, 0))).toBe("下载中 42% · 另有 1,234 个运行中");
  });

  it("puts the number where the language does, so that Chinese reads right", () => {
    setLang("zh");
    expect(line(running(), 1, 2)).toEqual([
      { key: "doing", before: "下载中 42%", after: " · " },
      { key: "running", before: "另有 ", number: 1, after: " 个运行中 · " },
      { key: "queued", before: "还有 ", number: 2, after: " 个排队" },
    ]);
    expect(lineOf(line(running(), 1, 2))).toBe("下载中 42% · 另有 1 个运行中 · 还有 2 个排队");
  });

  it("is all text where a language has no place for the number, which is then said in it", () => {
    const words = en.nQueued;
    (en as Record<string, string>).nQueued = "queued: n";
    try {
      expect(line(running(), 0, 2)[1]).toEqual({ key: "queued", before: "queued: n", after: "" });
    } finally {
      (en as Record<string, string>).nQueued = words;
    }
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The card

describe("the card of the dock", () => {
  it("is the dock of a task that runs: its mark, its title and the line under it, its stages and its wave, the button that cancels it and the one that views the tasks", () => {
    const markup = show([taskOf("running", { progress: 0.42, stage: "download" } as Partial<Task>), taskOf("running"), taskOf("queued"), taskOf("queued")].map((one, at) => ({ ...one, id: 200 - at })));
    expect(dock.open).toBe(true);
    expect(dock.inert).toBe(false);
    expect(markup).toContain("class=dock active");
    expect(markup).toContain('role="region"');
    expect(markup).toContain("data-touch");
    expect(markup).toContain("<vfox-task-mark");
    expect(markup).toContain("status=running");
    expect(markup).toContain("<vfox-task-stages");
    expect(markup).toContain("stage=download");
    expect(markup).toContain("<vfox-task-wave");
    expect(markup).toContain("progress=0.42");
    expect(markup).toContain("Install nodejs@24.11.0");
    expect(markup).toContain("dockcancel");
    expect(markup).toContain("dockview");
    expect(markup).not.toContain("dockdismiss");
    expect(markup).toContain('aria-live="polite"');
  });

  it("names the card by its title and its line, as it always did, and the line by the words whole in a text that is not seen, its pieces hidden from assistive technology", () => {
    const markup = show([{ ...taskOf("running", { progress: 0.42 }), id: 300 }, { ...taskOf("running"), id: 299 }, { ...taskOf("queued"), id: 298 }, { ...taskOf("queued"), id: 297 }]);
    const whole = "Downloading 42% · 1 more running · 2 queued";
    expect(markup).toContain(`aria-label=Install nodejs@24.11.0, ${whole}`);
    expect(markup).toContain(`<span class="dockspoken">${whole}</span>`);
    expect(markup).toContain('<span aria-hidden="true">');
    // What is seen is the same words in pieces, which the counters hold the numbers of.
    const seen = markup.slice(markup.indexOf('<span aria-hidden="true">'));
    expect(textOf(seen.slice(0, seen.indexOf("</span></span>")))).toContain("Downloading 42% · ");
    expect(seen.match(/class="dockcount"/g)).toHaveLength(2);
  });

  it("names the line whole in Chinese too", () => {
    setLang("zh");
    const markup = show([{ ...taskOf("running", { progress: 0.42 }), id: 310 }, { ...taskOf("running"), id: 309 }, { ...taskOf("queued"), id: 308 }, { ...taskOf("queued"), id: 307 }]);
    expect(markup).toContain('<span class="dockspoken">下载中 42% · 另有 1 个运行中 · 还有 2 个排队</span>');
    expect(markup).toContain("下载中 42% · 另有 1 个运行中 · 还有 2 个排队");
  });

  it("has no stages for what is no installation, and a closed fold for what does not run", () => {
    const use = show([taskOf("running", { operation: "use" as never, progress: 0.2 })]);
    expect(use).not.toContain("<vfox-task-stages");
    expect(use).toContain("<vfox-task-wave");
    expect(use).toContain("taskfold open");
    const waiting = show([taskOf("queued")]);
    expect(waiting).toContain("class=taskfold>");
    expect(waiting).not.toContain("taskfold open");
  });

  it("is the card of a failure for as long as it is not dismissed, with its words, and the buttons that view it and dismiss it", () => {
    const failed = taskOf("failed", { errorMessage: "no such version", stage: "verify" } as Partial<Task>);
    const markup = show([failed]);
    expect(dock.open).toBe(true);
    expect(markup).toContain("class=dock failed");
    expect(markup).toContain("Install nodejs@24.11.0 failed");
    expect(markup).toContain("no such version");
    expect(markup).toContain("status=failed");
    expect(markup).toContain("dockdismiss");
    expect(markup).not.toContain("dockcancel");
    expect(markup).not.toContain("taskfold open");
    // It stays: no timer runs for it.
    vi.advanceTimersByTime(60_000);
    expect(vi.getTimerCount()).toBe(0);
    expect(dock.open).toBe(true);
  });

  it("is one card for them all, so that its mark, its stages and its wave follow the task from one state to the next", () => {
    const running = taskOf("running", { progress: 0.5 });
    show([running]);
    const first = (drawing.result as { strings: TemplateStringsArray }).strings;
    show([{ ...running, status: "failed" }]);
    expect((drawing.result as { strings: TemplateStringsArray }).strings).toBe(first);
    show([{ ...running, status: "succeeded" }]);
    expect((drawing.result as { strings: TemplateStringsArray }).strings).toBe(first);
  });

  it("is on the pages that have it, and folds away, saying what it said, on those that have not", () => {
    show([taskOf("running")]);
    expect(dock.open).toBe(true);
    const said = show([taskOf("running")], "overview");
    expect(dock.open).toBe(false);
    expect(dock.inert).toBe(true);
    // What it said last is still drawn while it folds.
    expect(said).toContain("class=dock active");
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The afterglow

describe("the last task that ends well", () => {
  it("is not said away at once: the dock stays on it, done, for the afterglow, its mark ringing the check, and then folds away", async () => {
    const task = taskOf("running", { progress: 0.9 });
    show([task]);
    expect(dock.open).toBe(true);
    const done = show([{ ...task, status: "succeeded", progress: 1 }]);
    expect(AFTERGLOW).toBe(1400);
    expect(dock.open).toBe(true);
    expect(dock.inert).toBe(false);
    expect(done).toContain("class=dock done");
    expect(done).toContain("status=succeeded");
    expect(done).toContain("Install nodejs@24.11.0");
    expect(done).toContain("Done");
    // It is viewed, and nothing is cancelled or dismissed.
    expect(done).toContain("dockview");
    expect(done).not.toContain("dockcancel");
    expect(done).not.toContain("dockdismiss");
    expect(done).toContain("aria-label=Install nodejs@24.11.0, Done");
    // It stays for as long as the rings take, and goes by itself.
    await vi.advanceTimersByTimeAsync(AFTERGLOW - 1);
    expect(dock.open).toBe(true);
    await vi.advanceTimersByTimeAsync(2);
    expect(dock.open).toBe(false);
    expect(dock.inert).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
    // And it stays folded: no timer, no frame.
    await vi.advanceTimersByTimeAsync(60_000);
    expect(dock.open).toBe(false);
    expect(frames).not.toHaveBeenCalled();
  });

  it("goes at once where the task was cancelled", () => {
    const task = taskOf("running");
    show([task]);
    show([{ ...task, status: "cancelled" }]);
    expect(dock.open).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("goes on to the next at once where another task waits or runs, and does not say the one that is over", () => {
    const first = taskOf("running");
    const second = taskOf("queued");
    show([first, second]);
    const markup = show([{ ...first, status: "succeeded" }, { ...second, status: "running" }]);
    expect(markup).toContain("class=dock active");
    expect(markup).not.toContain("class=dock done");
    expect(vi.getTimerCount()).toBe(0);
    // When that one ends too, the dock stays on it.
    const last = show([{ ...first, status: "succeeded" }, { ...second, status: "succeeded" }]);
    expect(last).toContain("class=dock done");
    expect(last).toContain("status=succeeded");
  });

  it("is a failure where the task failed, which stays", () => {
    const task = taskOf("running");
    show([task]);
    const markup = show([{ ...task, status: "failed", errorMessage: "boom" }]);
    expect(markup).toContain("class=dock failed");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("is not there for a task that was done before the dock was shown, nor where the page leaves for one that has no dock, which is where the dock folds at once", async () => {
    expect(show([taskOf("succeeded")])).toBe("");
    expect(dock.open).toBe(false);
    const task = taskOf("running");
    show([task]);
    show([{ ...task, status: "succeeded" }]);
    expect(dock.open).toBe(true);
    show([{ ...task, status: "succeeded" }], "tasks");
    expect(dock.open).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
    await vi.advanceTimersByTimeAsync(AFTERGLOW * 2);
    // Back on a page with the dock: nothing is said of what is over.
    show([{ ...task, status: "succeeded" }]);
    expect(dock.open).toBe(false);
  });

  it("is not kept for a task that the list no longer has", async () => {
    const task = taskOf("running");
    show([task]);
    show([{ ...task, status: "succeeded" }]);
    expect(dock.open).toBe(true);
    show([]);
    expect(dock.open).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The counts roll

/** What lit-html makes of `counted`: the directive and what it was given. */
type Made = { _$litDirective$: new (info: PartInfo) => Directive; values: unknown[] };
const countedOf = (counted("") as unknown as Made)._$litDirective$;

/** The numbers that roll in what the dock drew, each with the piece that it is in and the number that it shows. */
function counts(part: unknown, key = ""): { key: string; text: string }[] {
  if (Array.isArray(part)) return part.flatMap((one) => counts(one, key));
  if (!part || typeof part !== "object") return [];
  const { values = [], _$litDirective$: directive } = part as { values?: unknown[]; _$litDirective$?: unknown };
  if (directive === countedOf) return [{ key, text: String(values[0]) }];
  // What repeat() draws, each by its own key.
  if (directive && Array.isArray(values[0]) && typeof values[1] === "function" && typeof values[2] === "function") {
    const [items, keyOf, draw] = values as [unknown[], (item: unknown) => string, (item: unknown, at: number) => unknown];
    return items.flatMap((item, at) => counts(draw(item, at), keyOf(item)));
  }
  return values.flatMap((one) => counts(one, key));
}

describe("the counts of the line", () => {
  let page: FakeDocument;
  /** The elements that the page keeps for the counts, by the piece that they are in: as lit-html keeps the nodes of a template that it renders again. */
  let hosts: Map<string, FakeNode>;

  beforeEach(() => {
    page = new FakeDocument();
    hosts = new Map();
  });

  /** Draws the dock for a task that goes on, with `others` more running and `waiting` waiting, and puts the numbers in the elements that hold them. */
  function draw(others: number, waiting: number): void {
    const list: Task[] = [{ ...taskOf("running", { progress: 0.42 }), id: 900 }];
    for (let i = 0; i < others; i++) list.push({ ...taskOf("running"), id: 899 - i });
    for (let i = 0; i < waiting; i++) list.push({ ...taskOf("queued"), id: 800 - i });
    show(list);
    const now = counts(drawing.result);
    for (const key of [...hosts.keys()]) if (!now.some((one) => one.key === key)) hosts.delete(key);
    for (const { key, text } of now) {
      let host = hosts.get(key);
      if (!host) hosts.set(key, (host = node(page, "span", "dockcount")));
      const made = counted(text) as unknown as Made;
      new made._$litDirective$({ type: PartType.ELEMENT } as PartInfo).update({ element: host } as unknown as ElementPart, made.values as never);
    }
  }

  const cellsOf = (host: FakeNode): FakeNode[] => host.children[1].children;
  const going = (cell: FakeNode): FakeNode[] => cell.children.filter((glyph) => glyph.style.position === "absolute");
  const coming = (cell: FakeNode): FakeNode[] => cell.children.filter((glyph) => glyph.style.position !== "absolute");
  /** What the digits of a counter show, and what is spoken of the number. */
  const shown = (host: FakeNode): string => cellsOf(host).map((cell) => coming(cell).map((glyph) => glyph.textContent).join("")).join("");
  const spoken = (host: FakeNode): string => host.children[0].textContent;

  it("has a counter for each count, which holds its number whole for assistive technology and its digits, which it does not", () => {
    draw(1, 2);
    expect([...hosts.keys()]).toEqual(["running", "queued"]);
    expect(spoken(hosts.get("running")!)).toBe("1");
    expect(spoken(hosts.get("queued")!)).toBe("2");
    expect(hosts.get("queued")!.children[1].attributes.get("aria-hidden")).toBe("true");
    expect(shown(hosts.get("queued")!)).toBe("2");
  });

  it("rolls the number of those that wait from 2 to 1, in the frames between: the old digit goes out and the new one comes in, the new one is there once the roll has been, and nothing is left to run", () => {
    draw(0, 2);
    const host = hosts.get("queued")!;
    expect(host.children[1].children[0].animations).toHaveLength(0);
    draw(0, 1);
    // The number is the new one for assistive technology at once.
    expect(spoken(host)).toBe("1");
    const [cell] = cellsOf(host);
    const [out] = going(cell);
    const [incoming] = coming(cell);
    expect([out.textContent, incoming.textContent]).toEqual(["2", "1"]);
    const [leaving, entering] = [out.animations[0], incoming.animations[0]];
    // A number that goes down rolls the other way: the old digit down and out, the new one in from above.
    const duration = rollDuration(1);
    expect(leaving.options.duration).toBe(duration);
    expect(entering.options.duration).toBe(duration);
    let before = { out: 0, in: -100, fadeOut: 1, fadeIn: 0 };
    expect([at(leaving, "transform", 0), at(entering, "transform", 0)]).toEqual([0, -100]);
    expect([at(leaving, "opacity", 0), at(entering, "opacity", 0)]).toEqual([1, 0]);
    for (let frame = 1; frame * FRAME <= duration; frame++) {
      const ms = frame * FRAME;
      const now = { out: at(leaving, "transform", ms), in: at(entering, "transform", ms), fadeOut: at(leaving, "opacity", ms), fadeIn: at(entering, "opacity", ms) };
      // Between the frames the digits move, the old one down and the new one down into its place, until the spring has taken them a little past it (it
      // overshoots, so that it settles), and the old one fades out as the new one fades in, which the other spring does not overshoot.
      if (frame <= 5) {
        expect(now.out, `the old digit at ${ms} ms`).toBeGreaterThan(before.out);
        expect(now.in, `the new digit at ${ms} ms`).toBeGreaterThan(before.in);
        expect(now.out, `the old digit at ${ms} ms is on its way`).toBeLessThan(100);
        expect(now.in, `the new digit at ${ms} ms is on its way`).toBeLessThan(0);
      }
      expect(now.fadeOut, `the old digit at ${ms} ms fades`).toBeLessThanOrEqual(before.fadeOut);
      expect(now.fadeIn, `the new digit at ${ms} ms shows`).toBeGreaterThanOrEqual(before.fadeIn);
      before = now;
    }
    // They are in their places when the roll has been: the old one a line below and clear, the new one where it belongs.
    expect([Math.round(at(leaving, "transform", duration)), at(entering, "transform", duration)]).toEqual([100, 0]);
    expect([at(leaving, "opacity", duration), at(entering, "opacity", duration)]).toEqual([0, 1]);
    leaving.finish();
    entering.finish();
    expect(shown(host)).toBe("1");
    expect(going(cell)).toHaveLength(0);
    expect([cell.playing, out.playing, incoming.playing]).toEqual([[], [], []]);
    expect(host.children[1].children.every((one) => one.style.overflow === "")).toBe(true);
    // Nothing runs at rest: no frame was asked for, and no timer set.
    expect(frames).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  // Each of the two counts is held to the frames of the roll as well, the one that runs and the one that waits, with more than one place and in both
  // directions (count-fake.ts: expectRollFrameByFrame): what is left once it has been is the new number, with nothing that plays and no place clipped.
  it.each<[from: number, to: number]>([
    [1, 2],
    [9, 10],
    [10, 9],
    [3, 2],
  ])("rolls the number of those that run from %i to %i frame after frame, and leaves the number of those that wait where it is", (from, to) => {
    draw(from, 4);
    const running = hosts.get("running")!;
    const waiting = hosts.get("queued")!;
    draw(to, 4);
    expect(hosts.get("running")).toBe(running);
    expectRollFrameByFrame(running, String(from), String(to));
    expect(spoken(waiting)).toBe("4");
    expect(waiting.children[1].children.every((cell) => cell.children.every((glyph) => glyph.animations.length === 0))).toBe(true);
  });

  it.each<[from: number, to: number]>([
    [1, 2],
    [9, 10],
    [10, 9],
    [2, 1],
  ])("rolls the number of those that wait from %i to %i frame after frame, and rests with the new number and nothing that plays", (from, to) => {
    draw(0, from);
    const waiting = hosts.get("queued")!;
    draw(0, to);
    expect(hosts.get("queued")).toBe(waiting);
    expectRollFrameByFrame(waiting, String(from), String(to));
    expect(frames).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("writes a count of a thousand and more with its separators, in the number that is said and in the digits that are seen", () => {
    draw(1234, 0);
    expect([...hosts.keys()]).toEqual(["running"]);
    expect(spoken(hosts.get("running")!)).toBe("1,234");
    expect(shown(hosts.get("running")!)).toBe("1,234");
    expect(cellsOf(hosts.get("running")!)).toHaveLength(5);
    // It rolls to the number that is a thousand more, and the comma stays where it is while the digit around it changes.
    draw(1235, 0);
    expect([spoken(hosts.get("running")!), shown(hosts.get("running")!)]).toEqual(["1,235", "1,235"]);
    expect(cellsOf(hosts.get("running")!).map((cell) => cell.children.flatMap((glyph) => glyph.animations).length)).toEqual([0, 0, 0, 0, 2]);
  });

  it("rolls the places of a number that has two from the right, a step apart", () => {
    draw(0, 9);
    draw(0, 10);
    const host = hosts.get("queued")!;
    expect(spoken(host)).toBe("10");
    const delays = cellsOf(host).flatMap((cell) => cell.children.map((glyph) => glyph.animations[0]?.options.delay));
    expect(delays).toContain(ROLL_STEP);
    expect(delays).toContain(0);
  });

  it("brings a count in at once where it was none, with no roll, and takes it away at once where it becomes none", () => {
    draw(0, 2);
    expect([...hosts.keys()]).toEqual(["queued"]);
    draw(2, 2);
    const running = hosts.get("running")!;
    expect([...hosts.keys()].sort()).toEqual(["queued", "running"]);
    expect(spoken(running)).toBe("2");
    expect(shown(running)).toBe("2");
    expect(running.children[1].children.every((cell) => cell.children.every((glyph) => glyph.animations.length === 0))).toBe(true);
    // The one that waits is the same element, and its number did not change: nothing rolls in it.
    expect(hosts.get("queued")!.children[1].children[0].children.every((glyph) => glyph.animations.length === 0)).toBe(true);
    draw(0, 2);
    expect([...hosts.keys()]).toEqual(["queued"]);
    expect(spoken(hosts.get("queued")!)).toBe("2");
  });

  it("keeps the counter of each count as the other one comes and goes: the number that is left rolls from its own", () => {
    draw(1, 2);
    const queued = hosts.get("queued")!;
    draw(0, 1);
    expect(hosts.get("queued")).toBe(queued);
    expect(spoken(queued)).toBe("1");
    expect(going(cellsOf(queued)[0]).map((glyph) => glyph.textContent)).toEqual(["2"]);
  });

  it("is in place at once for a person who asks for less motion: the number is the new one in the first frame, and nothing plays", () => {
    draw(0, 2);
    reduce(true);
    draw(0, 1);
    const host = hosts.get("queued")!;
    expect(spoken(host)).toBe("1");
    expect(shown(host)).toBe("1");
    expect(cellsOf(host).every((cell) => going(cell).length === 0 && cell.children.every((glyph) => glyph.animations.length === 0))).toBe(true);
    expect(frames).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("draws once per render and no more: a dock that is drawn again as it was asks for nothing", () => {
    draw(1, 2);
    const renders = drawing.renders;
    renderNow();
    expect(drawing.renders).toBe(renders + 1);
    expect(frames).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });
});
