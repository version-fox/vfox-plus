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

import { describe, expect, it } from "vitest";
import { trackerOf, untouched } from "./atlas-touch";

/** An element of a page that has no page: it keeps the listeners that are put on it, and says where it is. */
class Host {
  private readonly handlers = new Map<string, ((event: unknown) => void)[]>();
  constructor(private readonly left = 100, private readonly top = 50) {}
  addEventListener(type: string, handler: (event: unknown) => void): void {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), handler]);
  }
  getBoundingClientRect() {
    return { left: this.left, top: this.top };
  }
  fire(type: string, event: object = {}): void {
    for (const handler of this.handlers.get(type) ?? []) handler({ isPrimary: true, button: 0, ...event });
  }
  listeners(type: string): number {
    return this.handlers.get(type)?.length ?? 0;
  }
}

const track = (host: Host) => trackerOf(host as unknown as Element)!;

describe("what the pointer did on the map", () => {
  it("is none for no element, as in a test that draws without a page", () => {
    expect(trackerOf(null)).toBeNull();
    expect(trackerOf(undefined)).toBeNull();
    expect(trackerOf({} as Element)).toBeNull();
  });

  it("starts as a touch that nothing touched, and is one per element, which keeps its listeners once", () => {
    const host = new Host();
    const touch = track(host);
    expect(touch).toEqual(untouched());
    expect(touch.over).toBe(false);
    expect(touch.presses).toBe(0);
    expect(touch.pressedAt).toBe(-Infinity);
    expect(track(host)).toBe(touch);
    expect(host.listeners("pointermove")).toBe(1);
    expect(track(new Host())).not.toBe(touch);
  });

  it("notes where the pointer is over the element, in pixels of it, and that it left", () => {
    const host = new Host(100, 50);
    const touch = track(host);
    host.fire("pointermove", { clientX: 340, clientY: 120 });
    expect([touch.over, touch.x, touch.y]).toEqual([true, 240, 70]);
    host.fire("pointermove", { clientX: 150, clientY: 60 });
    expect([touch.x, touch.y]).toEqual([50, 10]);
    host.fire("pointerleave");
    expect(touch.over).toBe(false);
    // The place that it left from is kept, which a spring that lets go of it still reads.
    expect([touch.x, touch.y]).toEqual([50, 10]);
    host.fire("pointermove", { clientX: 160, clientY: 70 });
    host.fire("pointercancel");
    expect(touch.over).toBe(false);
  });

  it("notes a press of the primary button, once for each, where it was and when", () => {
    const host = new Host(100, 50);
    const touch = track(host);
    const before = performance.now();
    host.fire("pointerdown", { clientX: 300, clientY: 150 });
    expect(touch.presses).toBe(1);
    expect([touch.pressX, touch.pressY, touch.over, touch.x, touch.y]).toEqual([200, 100, true, 200, 100]);
    expect(touch.pressedAt).toBeGreaterThanOrEqual(before);
    expect(touch.pressedAt).toBeLessThanOrEqual(performance.now());
    host.fire("pointerdown", { clientX: 120, clientY: 90 });
    expect([touch.presses, touch.pressX, touch.pressY]).toEqual([2, 20, 40]);
  });

  it("takes no notice of a pointer that is not the first, or of a button that is not the main one", () => {
    const host = new Host();
    const touch = track(host);
    host.fire("pointermove", { clientX: 200, clientY: 100, isPrimary: false });
    host.fire("pointerdown", { clientX: 200, clientY: 100, isPrimary: false });
    host.fire("pointerdown", { clientX: 200, clientY: 100, button: 2 });
    expect(touch).toEqual(untouched());
  });
});
