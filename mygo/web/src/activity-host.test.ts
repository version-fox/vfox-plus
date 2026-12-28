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

// The element that draws the work that the computer runs (<vfox-activity>, activity.ts), which the page makes and the tests of the
// drawings and of the clock never did: what it does with its clock (awake.ts) as what it shows changes, and as the window comes and goes. The
// element is the real one, on the real clock, models and memory of the rhythm; the browser is a small one with a clock of its own, which
// the test steps (the frames of the screen come every 16 ms of it), and what is drawn is counted: the drawing itself is held by the tests
// of the drawings.
//
// What is held here is the contract of awake on touch (docs/en/dev/design-system.md#awake-on-touch) for a task that ends: the picture is
// touched where what it shows changes, so that the ending is drawn within the tail that follows it (8 s of the web interface), and it
// rests after it, with no timer and no frame asked for. The rhythm plays its entrance again where its frames were away for longer than the
// tail (rhythm-memory.ts, AWAY): the frames of the picture are what makes that so, and are looked at through that memory.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ActivityPicture } from "./activity";
import { drawActivity } from "./activity-draw";
import { followed } from "./activity-model";
import { ENTRANCE_BURST, WEB_TAIL } from "./awake";
import type { Family } from "./family";
import { setLang, t } from "./i18n";
import { AWAY, RhythmMemory } from "./rhythm-memory";
import type { Parcel, Pipeline } from "./scene";
import { forgetMotionQuery } from "./transition";

// What draws the picture is not the matter here.
vi.mock("./activity-draw", () => ({ drawActivity: vi.fn() }));

// The browser that the element asks of its page, which these tests have none of. It is made before anything is imported.
const browser = vi.hoisted(() => {
  type Heard = (event: { type: string }) => void;

  class FakeTarget {
    private readonly heard = new Map<string, Set<Heard>>();
    addEventListener(type: string, listener: Heard): void {
      this.heard.set(type, (this.heard.get(type) ?? new Set<Heard>()).add(listener));
    }
    removeEventListener(type: string, listener: Heard): void {
      this.heard.get(type)?.delete(listener);
    }
    dispatchEvent(event: { type: string }): boolean {
      for (const listener of [...(this.heard.get(event.type) ?? [])]) listener(event);
      return true;
    }
  }

  class FakeElement extends FakeTarget {
    isConnected = false;
    tabIndex = 0;
    style: Record<string, string> = {};
    parentElement: FakeElement | null = null;
    private readonly attributes = new Map<string, string>();
    setAttribute(name: string, value: string): void {
      this.attributes.set(name, value);
    }
    getAttribute(name: string): string | null {
      return this.attributes.get(name) ?? null;
    }
    hasAttribute(name: string): boolean {
      return this.attributes.has(name);
    }
    prepend(child: FakeElement): void {
      child.parentElement = this;
    }
    getBoundingClientRect(): { left: number; top: number; width: number; height: number } {
      return { left: 0, top: 0, width: 800, height: 300 };
    }
    matches(): boolean {
      return false;
    }
  }

  // A canvas whose context takes any call and answers none: what is drawn is not looked at.
  class FakeCanvas extends FakeElement {
    width = 0;
    height = 0;
    getContext(): object {
      return new Proxy({}, { get: (_target, property) => (property === "canvas" ? this : () => undefined), set: () => true });
    }
  }

  type Resize = (entries: { contentRect: { width: number; height: number } }[]) => void;
  const resizers: Resize[] = [];
  class FakeResizeObserver {
    constructor(callback: Resize) {
      resizers.push(callback);
    }
    observe(): void {}
    disconnect(): void {}
  }
  class FakeIntersectionObserver {
    observe(): void {}
    disconnect(): void {}
  }

  /** Whether the person asks for less motion, which the page reads from its media query. */
  const reduced = { on: false };
  const media = (query: string) => ({ matches: reduced.on && query.includes("reduce"), addEventListener: () => {}, removeEventListener: () => {} });

  const window = Object.assign(new FakeTarget(), {
    devicePixelRatio: 1,
    matchMedia: media,
    // The timers of the page are looked up as they are called: those that a test fakes.
    setTimeout: (...args: Parameters<typeof setTimeout>) => setTimeout(...args),
    clearTimeout: (id: number) => clearTimeout(id),
  });
  const document = Object.assign(new FakeTarget(), {
    hidden: false,
    documentElement: new FakeElement(),
    body: new FakeElement(),
    createElement: () => new FakeCanvas(),
    querySelector: () => null,
  });
  Object.assign(globalThis, {
    window,
    document,
    HTMLElement: FakeElement,
    customElements: { define: () => {} },
    ResizeObserver: FakeResizeObserver,
    IntersectionObserver: FakeIntersectionObserver,
    matchMedia: media,
    getComputedStyle: () => ({ getPropertyValue: () => "#808080", fontSize: "16px", fontFamily: "sans-serif" }),
    // A frame of the screen comes 16 ms after it is asked for.
    requestAnimationFrame: (callback: (now: number) => void) => setTimeout(() => callback(performance.now()), 16),
    cancelAnimationFrame: (id: number) => clearTimeout(id),
  });
  return { window, resizers, reduced };
});

let start = 0;

/** Lets the page run for `ms` milliseconds: the frames that it asks for are drawn. */
const run = (ms: number): void => void vi.advanceTimersByTime(ms);
/** The milliseconds since the test began. */
const since = (): number => performance.now() - start;

/** A frame that the picture drew, `at` milliseconds into the test. */
interface Seen {
  at: number;
  awake: boolean;
  energy: number;
  done: boolean;
}
const frames = (): Seen[] =>
  vi.mocked(drawActivity).mock.calls.map(([, frame]) => ({ at: frame.now - start, awake: frame.awake, energy: frame.energy, done: frame.done }));
const between = (from: number, to: number): Seen[] => frames().filter((frame) => frame.at >= from && frame.at < to);
/** The last of a list. */
const last = <T>(items: readonly T[]): T => items[items.length - 1];
/** What the picture wrote with, in the last frame that it drew. */
const lastTexts = () => last(vi.mocked(drawActivity).mock.calls)?.[3];

const parcel = (status: Parcel["status"], over: Partial<Parcel> = {}): Parcel => ({
  task: 7,
  operation: "uninstall",
  environment: "local",
  sdk: "java",
  version: "21",
  status,
  ...over,
});
const running = (over: Partial<Parcel> = {}): Pipeline => ({ current: parcel("running", over), queue: [], ended: [] });
const ended = (status: Parcel["status"], over: Partial<Parcel> = {}): Pipeline => ({ queue: [], ended: [parcel(status, over)] });

/** The pictures that a test put in the page, which the page takes out when it is over: they listen to its window. */
const inPage: ActivityPicture[] = [];

/** The picture of a family, as the page makes it and puts it in: given what it shows, then connected. */
function show(family: Family, pipeline: Pipeline): ActivityPicture {
  const picture = new ActivityPicture();
  inPage.push(picture);
  picture.family = family;
  picture.pipeline = pipeline;
  (picture as unknown as { isConnected: boolean }).isConnected = true;
  picture.connectedCallback();
  for (const resize of browser.resizers) resize([{ contentRect: { width: 800, height: 300 } }]);
  return picture;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "performance", "Date"] });
  start = performance.now();
  browser.resizers.length = 0;
});

afterEach(() => {
  for (const picture of inPage.splice(0)) picture.disconnectedCallback();
  // A window that a test left without the focus has it back, for the next.
  browser.window.dispatchEvent({ type: "focus" });
  browser.reduced.on = false;
  forgetMotionQuery();
  vi.useRealTimers();
  vi.mocked(drawActivity).mockClear();
  setLang("en");
});

describe("the picture of the work that the computer runs", () => {
  // Every channel of a picture asks whether motion is reduced at each of its frames, and the browser parses a query and makes an object of
  // it for each ask: the query is made once, and what it says is read from it.
  it("puts the question of less motion to the browser once over a hundred frames, and not at each frame", () => {
    const asked: string[] = [];
    vi.stubGlobal("matchMedia", (query: string) => (asked.push(query), browser.window.matchMedia(query)));
    forgetMotionQuery();
    show("uninstall", running());
    // What the picture asked as it was made is no frame of it.
    asked.length = 0;
    run(5_000);
    expect(frames().length).toBeGreaterThanOrEqual(100);
    expect(asked.filter((query) => query.includes("reduce")).length).toBeLessThanOrEqual(1);
    vi.unstubAllGlobals();
  });

  it("moves as it is shown, and rests after its entrance with no timer and no frame asked for", () => {
    show("uninstall", ended("succeeded"));
    run(10_000);
    const all = frames();
    expect(all.length).toBeGreaterThan(10);
    expect(last(all).at).toBeLessThan(ENTRANCE_BURST + 200);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("is held awake for as long as a task runs, at the pace of the clock", () => {
    show("uninstall", running());
    run(60_000);
    // 30 frames a second, to the last second: a minute of waiting is not a minute of rest.
    for (const from of [1_000, 20_000, 59_000]) expect(between(from, from + 1_000).length, `at ${from} ms`).toBeGreaterThan(20);
    expect(between(59_000, 60_000).every((frame) => frame.awake && frame.energy > 0.99)).toBe(true);
  });

  it.each(["succeeded", "failed", "cancelled"] as const)(
    "draws the ending of a task that %s at once, goes on through the tail that follows it, and rests after it",
    (status) => {
      const picture = show("uninstall", running());
      run(30_000);
      const end = since();
      picture.pipeline = ended(status);
      run(WEB_TAIL + 2_000);
      const after = frames().filter((frame) => frame.at >= end);
      // The frame that sees the ending comes with the next frame of the screen.
      expect(after[0].at - end).toBeLessThan(50);
      if (status === "succeeded") expect(after[0].done).toBe(true);
      // The tail begins there: it is awake to the last second of it, with its energy easing down, and it is over at its end.
      expect(between(end + WEB_TAIL - 1_000, end + WEB_TAIL).length).toBeGreaterThan(5);
      expect(last(after).at).toBeLessThanOrEqual(end + WEB_TAIL + 100);
      expect(last(after).energy).toBeLessThan(0.05);
      expect(vi.getTimerCount()).toBe(0);
    },
  );

  it("draws the ending of a task that never ran, which held nothing awake: the touch of the change is what wakes the picture for it", () => {
    const picture = show("uninstall", { queue: [parcel("queued")], ended: [] });
    run(20_000);
    expect(vi.getTimerCount(), "a task that waits asks for nothing").toBe(0);
    const end = since();
    picture.pipeline = ended("cancelled");
    run(WEB_TAIL + 2_000);
    expect(between(end, end + 100).length, "drawn at once").toBeGreaterThan(0);
    expect(between(end + WEB_TAIL - 1_000, end + WEB_TAIL).length, "awake to the end of the tail").toBeGreaterThan(5);
    expect(last(frames()).at).toBeLessThanOrEqual(end + WEB_TAIL + 100);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("is woken from rest by what it shows changing, and the change is drawn within the tail", () => {
    const base = { stage: "download", progress: 0.2, line: "Uninstalling java@21... 20%" } as const;
    const changes: [string, Pipeline][] = [
      ["a task that took its place", ended("failed", { ...base, task: 8 })],
      ["a status that it reached", ended("succeeded", base)],
      ["a stage that it reached", ended("failed", { ...base, stage: "verify" })],
      ["a line that vfox said", ended("failed", { ...base, line: "Uninstalling java@21... 80%" })],
      ["a download that went on", ended("failed", { ...base, progress: 0.3 })],
    ];
    for (const [what, pipeline] of changes) {
      vi.mocked(drawActivity).mockClear();
      const picture = show("uninstall", ended("failed", base));
      run(20_000);
      expect(vi.getTimerCount(), `${what}: at rest`).toBe(0);
      const from = since();
      picture.pipeline = pipeline;
      run(WEB_TAIL + 2_000);
      expect(between(from, from + 100).length, `${what}: drawn at once`).toBeGreaterThan(0);
      expect(between(from + WEB_TAIL - 1_000, from + WEB_TAIL).length, `${what}: awake to the end of the tail`).toBeGreaterThan(5);
      expect(vi.getTimerCount(), `${what}: rested after it`).toBe(0);
      // The page takes it out; the next is another picture, shown from where the clock of the page is.
      picture.disconnectedCallback();
      start = performance.now();
    }
  });

  it("is drawn again, and not woken, where the computer says the same of the tasks as it did: the page reads the scene for every event of the computer", () => {
    const picture = show("uninstall", ended("succeeded"));
    run(20_000);
    const before = frames().length;
    // A new object that says the same: a version was set, a project was added.
    picture.pipeline = ended("succeeded");
    run(10_000);
    expect(frames().length - before, "drawn once").toBe(1);
    expect(vi.getTimerCount()).toBe(0);
    // What is not the parcel that it shows, the tasks that wait or what the parcel says of its error, is drawn once as well.
    picture.pipeline = { ...ended("succeeded"), queue: [parcel("queued", { task: 9 })] };
    run(10_000);
    expect(frames().length - before, "a task that waits").toBe(2);
    picture.pipeline = ended("succeeded", { error: "another" });
    run(10_000);
    expect(frames().length - before, "an error that is said").toBe(3);
    expect(vi.getTimerCount()).toBe(0);
    // The same object again is no change at all.
    const same = ended("succeeded");
    picture.pipeline = same;
    run(1_000);
    const drawnSame = frames().length;
    picture.pipeline = same;
    run(1_000);
    expect(frames().length).toBe(drawnSame);
  });

  it("is held awake by the pointer that is over it, and its tail begins as the pointer leaves", () => {
    const picture = show("uninstall", ended("succeeded"));
    run(10_000);
    expect(vi.getTimerCount()).toBe(0);
    picture.dispatchEvent({ type: "pointerenter" } as Event);
    run(30_000);
    expect(between(39_000, 40_000).length).toBeGreaterThan(20);
    const left = since();
    picture.dispatchEvent({ type: "pointerleave" } as Event);
    run(WEB_TAIL + 2_000);
    expect(between(left + WEB_TAIL - 1_000, left + WEB_TAIL).length).toBeGreaterThan(5);
    expect(last(frames()).at).toBeLessThanOrEqual(left + WEB_TAIL + 100);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("stops while the window has lost the focus, and goes on with it", () => {
    show("uninstall", running());
    run(5_000);
    expect(between(4_000, 5_000).length).toBeGreaterThan(20);
    browser.window.dispatchEvent({ type: "blur" });
    run(500);
    const away = frames().length;
    run(10_000);
    expect(frames().length, "no frame while it is away").toBe(away);
    expect(vi.getTimerCount()).toBe(0);
    browser.window.dispatchEvent({ type: "focus" });
    run(1_000);
    expect(between(15_500, 16_500).length).toBeGreaterThan(20);
  });

  it("draws what changed while the window was away at once, and asks for no frame for it until the window is back", () => {
    const picture = show("uninstall", running());
    run(5_000);
    browser.window.dispatchEvent({ type: "blur" });
    run(1_000);
    const away = frames().length;
    picture.pipeline = ended("succeeded");
    run(500);
    expect(frames().length - away, "the change is drawn once").toBeGreaterThanOrEqual(1);
    expect(last(frames()).done).toBe(true);
  });

  it("draws nothing that moves with less motion: the ending is shown as it is reached, and no frame is asked for", () => {
    browser.reduced.on = true;
    // The page asks the browser once, and this stub answers what it is set to at the time: it is asked again for the new answer.
    forgetMotionQuery();
    const picture = show("uninstall", running());
    run(5_000);
    const before = frames().length;
    picture.pipeline = ended("succeeded");
    run(10_000);
    expect(frames().length - before).toBe(1);
    expect(last(frames()).done).toBe(true);
    expect(last(frames()).awake).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
  });
});

describe("the entrance that the rhythm plays again where its frames were away", () => {
  /** The memory of the rhythm, stepped through the frames that the picture drew, with the time that it began at in each. */
  function born(): (number | null)[] {
    const memory = new RhythmMemory();
    return frames().map((frame) => {
      memory.step(frame.at, false, false, false);
      return memory.born;
    });
  }

  it("is not played again in the middle of an ending: the frames of a task that runs, ends and is drawn through its tail have no gap", () => {
    const picture = show("uninstall", running());
    run(30_000);
    picture.pipeline = ended("succeeded");
    run(WEB_TAIL + 1_000);
    const all = frames();
    const gaps = all.slice(1).map((frame, i) => frame.at - all[i].at);
    expect(Math.max(...gaps), "the longest wait between two frames").toBeLessThan(100);
    expect(new Set(born()).size, "it began once").toBe(1);
  });

  it("is played again, and drawn, as a task comes after the picture rested for longer than the tail", () => {
    const picture = show("uninstall", running());
    run(10_000);
    picture.pipeline = ended("succeeded");
    run(WEB_TAIL + AWAY + 5_000);
    expect(vi.getTimerCount()).toBe(0);
    const rested = frames().length;
    const next = since();
    picture.pipeline = running({ task: 9 });
    run(3_000);
    const memory = born();
    // The first frame of the next task finds the frames away for longer than the tail: the entrance begins there.
    expect(memory[rested]).toBe(frames()[rested].at);
    expect(memory[rested]).toBeGreaterThanOrEqual(next);
    expect(memory[rested]).toBeGreaterThan(memory[rested - 1]!);
    // And the clock is awake for it: the frames go on for the burst of the entrance and beyond.
    expect(between(next, next + ENTRANCE_BURST).length).toBeGreaterThan(30);
  });

  it("is not played again as a task comes within the tail of the one before", () => {
    const picture = show("uninstall", running());
    run(10_000);
    picture.pipeline = ended("succeeded");
    run(WEB_TAIL / 2);
    const rested = frames().length;
    picture.pipeline = running({ task: 9 });
    run(3_000);
    const memory = born();
    expect(memory[rested]).toBe(memory[rested - 1]);
  });
});

describe("the words that the picture writes with", () => {
  it("say how a task stands in the language of the page, and follow it", () => {
    const picture = show("uninstall", running());
    run(100);
    const english = lastTexts()?.status;
    expect(english).toEqual({
      queued: t("statusQueued"),
      running: t("statusRunning"),
      done: t("statusDone"),
      failed: t("statusFailed"),
      cancelled: t("statusCancelled"),
    });
    setLang("zh");
    picture.language = "zh";
    run(100);
    const chinese = lastTexts()?.status;
    expect(chinese).toEqual({
      queued: t("statusQueued"),
      running: t("statusRunning"),
      done: t("statusDone"),
      failed: t("statusFailed"),
      cancelled: t("statusCancelled"),
    });
    for (const word of Object.keys(english!) as (keyof typeof english)[]) expect(chinese![word], word).not.toBe(english![word]);
  });

  it("are the ones of the conveyor where the picture is that of an installation", () => {
    show("install", running({ operation: undefined }));
    run(100);
    expect(lastTexts()?.status?.running).toBe(t("statusRunning"));
    expect(lastTexts()?.cancelled).toBe(t("statusCancelled"));
  });
});

describe("what the picture follows of the parcel that it shows", () => {
  const base = parcel("running", { stage: "download", progress: 0.4, line: "Downloading... 40%" });

  it("is nothing where it shows none", () => {
    expect(followed(null)).toBe("");
    expect(followed(base)).not.toBe("");
  });

  it("changes with the task, the stage, the status, what vfox said and how far the download has come", () => {
    const key = followed(base);
    const changed: Partial<Parcel>[] = [
      { task: 8 },
      { stage: "verify" },
      { status: "failed" },
      { status: "succeeded" },
      { line: "Downloading... 41%" },
      { progress: 0.41 },
    ];
    for (const over of changed) expect(followed({ ...base, ...over }), JSON.stringify(over)).not.toBe(key);
  });

  it("does not change with what the picture does not follow: the environment, the program and its version, the error and when it ended", () => {
    const key = followed(base);
    const same: Partial<Parcel>[] = [{ environment: "remote" }, { sdk: "go" }, { version: "22" }, { error: "no" }, { ended: 99 }, { target: "/x" }, { operation: "install" }];
    for (const over of same) expect(followed({ ...base, ...over }), JSON.stringify(over)).toBe(key);
  });

  it("tells a parcel that has no progress yet from one that has none to say: -1 is how vfox says nothing", () => {
    expect(followed({ ...base, progress: undefined })).toBe(followed({ ...base, progress: -1 }));
    expect(followed({ ...base, progress: 0 })).not.toBe(followed({ ...base, progress: undefined }));
  });
});
