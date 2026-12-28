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

// What comes into the connections of the settings (arrivals.ts): the code that the phone scans scales in, turning upright, with a sheen
// of light that passes over it; the group of the paired devices comes in row by row; the row of a device that has just paired is lit.
// Read as the browser plays them: the keyframes frame after frame. The page has no browser here (motion-fake.ts).

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { arrived, enterGroup, FLASH_FROM, flashRow, loaded, qrIn, QR_FROM, QR_TURN, SHEEN_AFTER, SHEEN_LIGHT, watchArrivals } from "./arrivals";
import { settleTime, STAGGER_STEP } from "./motion";
import { FakeDocument, type FakeNode, node, numbersOf, played, walk } from "./motion-fake";
import { SPRINGS } from "./spring";

// What the person asks of the motion, which the tests turn.
const motion = vi.hoisted(() => ({ reduced: false }));
vi.mock("./transition", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./transition")>()),
  lessMotion: () => motion.reduced,
}));

let frames: ReturnType<typeof vi.fn>;

beforeEach(() => {
  // Nothing runs to make a motion, and what comes in is not taken away by a timer.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  motion.reduced = false;
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const asElement = (n: FakeNode): HTMLElement => n as unknown as HTMLElement;
const last = <T>(items: T[]): T => items[items.length - 1];

/** The pairing sheet's code: its box, with the image that loads in it. */
function qrOf() {
  const page = new FakeDocument();
  const qr = node(page, "div", "qr", { left: 100, top: 100, width: 248, height: 248 }, page.body);
  const image = node(page, "img", "", { left: 100, top: 100, width: 248, height: 248 }, qr);
  return { page, qr, image };
}

// ---------------------------------------------------------------------------------------------------------------------
// The code

describe("the code that the phone scans", () => {
  it("scales in from QR_FROM of its size, turned back, to its size and upright, and fades in", () => {
    const { qr } = qrOf();
    const [landing] = qrIn(asElement(qr)).map(played);
    expect(qr.animations[0]).toBe(landing);
    expect(landing.options.fill).toBe("backwards");
    expect(numbersOf(landing.keyframes[0], "transform")).toEqual([QR_TURN, QR_FROM]);
    expect(landing.keyframes[0].opacity).toBe(0);
    expect(numbersOf(last(landing.keyframes), "transform")).toEqual([0, 1]);
    expect(last(landing.keyframes).opacity).toBe(1);
    expect(landing.options.duration).toBeCloseTo(Math.max(settleTime(SPRINGS.fastSpatial), settleTime(SPRINGS.fastEffects)) * 1000, 6);
  });

  it("goes past its size by a little, on the quick spring of space, turns past upright and settles, and its fade never passes 1", () => {
    const { qr } = qrOf();
    const [landing] = qrIn(asElement(qr)).map(played);
    const scale = walk(landing, "transform", 1);
    const turn = walk(landing, "transform", 0);
    expect(scale[0]).toBe(QR_FROM);
    expect(Math.max(...scale)).toBeGreaterThan(1);
    expect(Math.max(...scale)).toBeLessThan(1 + 0.12 * (1 - QR_FROM));
    expect(turn[0]).toBe(QR_TURN);
    expect(Math.max(...turn)).toBeGreaterThan(0);
    expect(Math.max(...turn)).toBeLessThan(-QR_TURN * 0.12);
    const opacity = walk(landing, "opacity");
    for (let i = 1; i < opacity.length; i++) {
      expect(opacity[i]).toBeGreaterThanOrEqual(opacity[i - 1] - 1e-9);
      expect(opacity[i]).toBeLessThanOrEqual(1);
    }
    // It is whole before it has stopped turning.
    expect(opacity.findIndex((value) => value >= 0.999)).toBeLessThan(turn.findIndex((value, frame) => frame > 4 && Math.abs(value) < 0.05));
  });

  it("has a band of light pass over it once it has landed, from one side to the other, and take the band away when it has", () => {
    const { qr } = qrOf();
    const [, sweep] = qrIn(asElement(qr)).map(played);
    const sheen = qr.querySelector(".sheen")!;
    expect(sheen).not.toBeNull();
    expect(sheen.attributes.get("aria-hidden")).toBe("true");
    expect(sweep.node).toBe(sheen);
    expect(sweep.options.delay).toBe(SHEEN_AFTER);
    expect(sweep.options.fill).toBe("both");
    expect(sweep.options.duration).toBeCloseTo(settleTime(SPRINGS.slowEffects) * 1000, 6);
    // It crosses: from the left of the code to its right, at a slant, and is lit in the middle of its way and dark at either end.
    const across = walk(sweep, "transform", 0);
    expect(across[0]).toBe(-100);
    expect(last(across)).toBe(100);
    for (let i = 1; i < across.length; i++) expect(across[i]).toBeGreaterThanOrEqual(across[i - 1] - 1e-9);
    expect(numbersOf(sweep.keyframes[0], "transform")[1]).toBe(-20);
    const light = walk(sweep, "opacity");
    expect(light[0]).toBe(0);
    expect(last(light)).toBeCloseTo(0, 6);
    expect(Math.max(...light)).toBeGreaterThan(SHEEN_LIGHT * 0.9);
    expect(Math.max(...light)).toBeLessThanOrEqual(SHEEN_LIGHT + 1e-9);
    // When it is over, it is gone: nothing of it is left to the page.
    expect(qr.querySelector(".sheen")).not.toBeNull();
    sweep.finish();
    expect(qr.querySelector(".sheen")).toBeNull();
  });

  it("takes the band away if the animation is cancelled too, and leaves one band for a code that came twice", () => {
    const { qr } = qrOf();
    const [, first] = qrIn(asElement(qr)).map(played);
    first.cancel();
    expect(qr.querySelector(".sheen")).toBeNull();
    qrIn(asElement(qr));
    qrIn(asElement(qr));
    expect(qr.querySelectorAll(".sheen")).toHaveLength(2);
    for (const animation of qr.querySelectorAll(".sheen").flatMap((sheen) => sheen.animations)) animation.finish();
    expect(qr.querySelectorAll(".sheen")).toHaveLength(0);
  });

  it("is in place at once, with no sheen, for a person who asks for less motion", () => {
    motion.reduced = true;
    const { qr } = qrOf();
    expect(qrIn(asElement(qr))).toEqual([]);
    expect(qr.animations).toHaveLength(0);
    expect(qr.querySelector(".sheen")).toBeNull();
  });
});

describe("the code that loads", () => {
  it("scales in when the image of a code does, and for no other image", () => {
    const { qr, image } = qrOf();
    loaded({ target: image } as unknown as Event);
    expect(qr.animations).toHaveLength(1);
    // An image that is not in a code, and a target that is not an element.
    const page = new FakeDocument();
    const avatar = node(page, "img", "", { left: 0, top: 0, width: 40, height: 40 }, node(page, "div", "avatar", undefined, page.body));
    loaded({ target: avatar } as unknown as Event);
    expect(avatar.parentElement!.animations).toHaveLength(0);
    expect(() => loaded({ target: null } as unknown as Event)).not.toThrow();
    expect(() => loaded({ target: {} } as unknown as Event)).not.toThrow();
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The devices

describe("the row of a device that has just paired", () => {
  const rowOf = () => {
    const page = new FakeDocument();
    const list = node(page, "div", "list nlist", { left: 0, top: 0, width: 600, height: 400 }, page.body);
    const nrow = node(page, "div", "nrow arriving", { left: 0, top: 0, width: 600, height: 72 }, list);
    const row = node(page, "div", "item device", { left: 0, top: 0, width: 600, height: 72 }, nrow);
    return { page, list, nrow, row };
  };

  it("is lit by a layer of the colour of a container, which fades out on the slow spring of effects, with no overshoot", () => {
    const { row } = rowOf();
    const flash = played(flashRow(asElement(row)));
    const layer = row.querySelector(".flash")!;
    expect(layer).not.toBeNull();
    expect(layer.attributes.get("aria-hidden")).toBe("true");
    expect(flash.node).toBe(layer);
    expect(flash.options.delay).toBe(120);
    expect(flash.options.fill).toBe("both");
    expect(flash.options.duration).toBeCloseTo(settleTime(SPRINGS.slowEffects) * 1000, 6);
    const light = walk(flash, "opacity");
    expect(light[0]).toBe(FLASH_FROM);
    expect(last(light)).toBe(0);
    for (let i = 1; i < light.length; i++) expect(light[i]).toBeLessThanOrEqual(light[i - 1] + 1e-9);
    for (const value of light) {
      expect(value).toBeGreaterThanOrEqual(0);
      expect(value).toBeLessThanOrEqual(1);
    }
    // The light is gone, and so is its layer.
    flash.finish();
    expect(row.querySelector(".flash")).toBeNull();
  });

  it("is lit by nothing for a person who asks for less motion, and its layer goes with a cancelled animation", () => {
    const { row } = rowOf();
    const flash = played(flashRow(asElement(row)));
    flash.cancel();
    expect(row.querySelector(".flash")).toBeNull();
    motion.reduced = true;
    expect(flashRow(asElement(row))).toBeUndefined();
    expect(row.querySelector(".flash")).toBeNull();
  });
});

describe("the group of the devices that comes", () => {
  const groupOf = (rows = 3) => {
    const page = new FakeDocument();
    const group = node(page, "section", "group", { left: 0, top: 0, width: 600, height: 400 }, page.body);
    group.id = "devicesCard";
    node(page, "div", "grouphead", { left: 0, top: 0, width: 600, height: 40 }, group);
    const list = node(page, "div", "list nlist", { left: 0, top: 40, width: 600, height: rows * 72 }, group);
    const items = Array.from({ length: rows }, (_, at) => node(page, "div", "nrow", { left: 0, top: 40 + at * 72, width: 600, height: 72 }, list));
    return { page, group, items };
  };

  it("comes in row by row, STAGGER_STEP apart, after the group has set off", () => {
    const { group, items } = groupOf(3);
    expect(enterGroup(asElement(group))).toHaveLength(3);
    items.forEach((item, at) => {
      expect(item.animations).toHaveLength(1);
      expect(item.animations[0].options.delay).toBe(60 + at * STAGGER_STEP);
    });
  });

  it("is left to the page while a page comes (it enters by itself then), and enters where it is added to a page that is there", () => {
    const { page, group, items } = groupOf(2);
    page.documentElement.dataset.motion = "forward";
    arrived(asElement(group));
    for (const item of items) expect(item.animations).toHaveLength(0);
    delete page.documentElement.dataset.motion;
    arrived(asElement(group));
    for (const item of items) expect(item.animations).toHaveLength(1);
  });

  it("lights the row of a device that came after the list was shown, and no row that was there", () => {
    const page = new FakeDocument();
    const list = node(page, "div", "list nlist", { left: 0, top: 0, width: 600, height: 400 }, page.body);
    const there = node(page, "div", "nrow", { left: 0, top: 0, width: 600, height: 72 }, list);
    const old = node(page, "div", "item device", { left: 0, top: 0, width: 600, height: 72 }, there);
    const fresh = node(page, "div", "nrow arriving", { left: 0, top: 72, width: 600, height: 72 }, list);
    const row = node(page, "div", "item device", { left: 0, top: 72, width: 600, height: 72 }, fresh);
    arrived(asElement(there));
    arrived(asElement(fresh));
    expect(old.querySelector(".flash")).toBeNull();
    expect(row.querySelector(".flash")).not.toBeNull();
    // A node that is no element, such as a piece of text, and one that is nothing that is watched, is nothing.
    expect(() => arrived({ nodeType: 3 } as unknown as Node)).not.toThrow();
    expect(() => arrived(asElement(node(page, "span")))).not.toThrow();
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// What hears them come

describe("what hears the pages", () => {
  class FakeObserver {
    static made: FakeObserver[] = [];
    observed: { target: unknown; options: unknown }[] = [];
    disconnected = false;
    constructor(readonly callback: (records: { addedNodes: unknown[] }[]) => void) {
      FakeObserver.made.push(this);
    }
    observe(target: unknown, options: unknown): void {
      this.observed.push({ target, options });
    }
    disconnect(): void {
      this.disconnected = true;
    }
  }

  beforeEach(() => {
    FakeObserver.made = [];
    vi.stubGlobal("MutationObserver", FakeObserver);
  });

  it("hears the load of every image in the capture of the document, and the rows and groups that are added to the pages, and nothing else", () => {
    const page = new FakeDocument();
    const pages = node(page, "main", "", { left: 0, top: 0, width: 900, height: 900 }, page.body);
    pages.id = "pages";
    const { qr, image } = qrOf();
    const added: FakeNode[] = [];
    const stop = watchArrivals(page as unknown as Document);
    expect(FakeObserver.made).toHaveLength(1);
    const [observer] = FakeObserver.made;
    expect(observer.observed).toEqual([{ target: pages, options: { childList: true, subtree: true } }]);
    // An image loads: its code comes in.
    page.fire("load", { target: image });
    expect(qr.animations).toHaveLength(1);
    // A group is added to the pages.
    const group = node(page, "section", "group", { left: 0, top: 0, width: 600, height: 400 });
    group.id = "devicesCard";
    const list = node(page, "div", "list", { left: 0, top: 0, width: 600, height: 72 }, group);
    const item = node(page, "div", "nrow", { left: 0, top: 0, width: 600, height: 72 }, list);
    added.push(group);
    observer.callback([{ addedNodes: added }]);
    expect(item.animations).toHaveLength(1);
    // Stopped, it hears neither.
    stop();
    expect(observer.disconnected).toBe(true);
    page.fire("load", { target: image });
    expect(qr.animations).toHaveLength(1);
  });

  it("listens to the load on the document where there are no pages to watch", () => {
    const page = new FakeDocument();
    const { qr, image } = qrOf();
    const stop = watchArrivals(page as unknown as Document);
    expect(FakeObserver.made).toHaveLength(0);
    page.fire("load", { target: image });
    expect(qr.animations).toHaveLength(1);
    stop();
  });
});
