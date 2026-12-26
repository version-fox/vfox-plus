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

// What the rhythm of a picture remembers between its frames (rhythm-memory.ts): the touches that begin once, the press that holds
// the pads down on a spring, the pointer that is forgotten when it leaves, the entrance of a picture that was away, the phase at which
// a piece ended, the share of the groove that moves on a spring, and the pointer that the page tells it of.

import { describe, expect, it } from "vitest";
import { recordingPainter } from "./canvas-recorder";
import { AWAY, memoryOf, RhythmMemory, watchPointer } from "./rhythm-memory";
import { SPRING, WAITING_GROOVE, rhythmStep } from "./rhythm-motion";

/** A memory with the frames that come at 60 a second from a given time on. */
function frames(from = 7000) {
  const m = new RhythmMemory();
  let now = from;
  return {
    m,
    now: () => now,
    frame: (over: boolean, pressed: boolean, still = false) => {
      now += 16;
      return m.step(now, over, pressed, still);
    },
    skip: (ms: number) => void (now += ms),
  };
}

describe("the touches of a picture", () => {
  it("begin once: the pointer coming over it, and a press", () => {
    const { m, frame, now } = frames();
    const first = frame(false, false);
    expect([first.entered, first.pressed, m.born]).toEqual([false, false, now()]);
    const entered = frame(true, false);
    expect(entered).toEqual({ entered: true, pressed: false });
    expect(m.overAt).toBe(now());
    expect(frame(true, false).entered).toBe(false);
    const pressed = frame(true, true);
    expect(pressed).toEqual({ entered: false, pressed: true });
    expect(m.pressedAt).toBe(now());
    for (let i = 0; i < 6; i++) expect(frame(true, true).pressed, "a press that is held presses again").toBe(false);
  });

  it("have the pads down on the spring of a press that is held: more than half of the way within 100 ms, past it, and settled", () => {
    const { m, frame } = frames();
    frame(true, false);
    frame(true, true);
    for (let i = 0; i < 6; i++) frame(true, true);
    expect(m.down, "after 100 ms of a press").toBeGreaterThan(0.5);
    let most = m.down;
    for (let i = 0; i < 20; i++) {
      frame(true, true);
      most = Math.max(most, m.down);
    }
    expect(most, "the spring goes past where the pads are held").toBeGreaterThan(1);
    expect(Math.abs(m.down - 1)).toBeLessThan(0.01);
    // It is over: the pads come back to where they stood, and stay there, exactly.
    for (let i = 0; i < 130; i++) frame(true, false);
    expect([m.down, m.downVelocity]).toEqual([0, 0]);
  });

  it("forget the pointer that left, and begin again as it comes back, with the picture as old as it was", () => {
    const { m, frame } = frames();
    frame(false, false);
    const born = m.born;
    frame(true, false);
    m.point(120, 60);
    frame(true, false);
    expect(m.seen).toBe(true);
    frame(false, false);
    expect(m.seen, "the pointer is remembered after it left").toBe(false);
    expect(frame(true, false).entered).toBe(true);
    expect(m.born).toBe(born);
  });

  it("are none with less motion, and nothing is down", () => {
    const { m, frame } = frames();
    frame(true, false);
    m.point(10, 10);
    frame(true, true);
    expect(m.down).toBeGreaterThan(0);
    const still = frame(true, true, true);
    expect(still).toEqual({ entered: false, pressed: false });
    expect([m.seen, m.over, m.pressed, m.down, m.downVelocity]).toEqual([false, false, false, 0, 0]);
  });

  it("move the spring of a frame that comes late by one step at the most", () => {
    const { m, frame, skip } = frames();
    frame(true, true);
    m.down = m.downVelocity = 0;
    skip(10 * 3600 * 1000);
    m.step(m.last! + 10 * 3600 * 1000, true, true, false);
    expect(Number.isFinite(m.down)).toBe(true);
    expect(m.down).toBeLessThan(1.5);
  });
});

describe("a picture that was away", () => {
  it("has its entrance again where it was not drawn for longer than its tail, and the pointer is not over it", () => {
    const { m, frame, skip } = frames();
    frame(false, false);
    const born = m.born!;
    frame(false, false);
    expect(m.born, "frames that follow each other").toBe(born);
    skip(AWAY + 1);
    frame(false, false);
    expect(m.born).toBe(m.last);
    expect(m.born).toBeGreaterThan(born);
  });

  it("keeps its age where the pointer is what woke it: the wave of the pointer is what greets it", () => {
    const { m, frame, skip } = frames();
    frame(false, false);
    const born = m.born;
    skip(AWAY * 3);
    frame(true, false);
    expect(m.born).toBe(born);
    expect(m.overAt).toBe(m.last);
  });
});

describe("the phase at which a piece ended", () => {
  it("is the one of the first frame that saw the end, which the frames of the same end find again", () => {
    const m = new RhythmMemory();
    expect(m.frozenPhase(null, 12.5), "a piece that ended before the picture was drawn has no moment to stop at").toBe(12.5);
    expect(m.frozenPhase(900, 20.25)).toBe(20.25);
    for (const phase of [20.4, 21, 44]) expect(m.frozenPhase(900, phase)).toBe(20.25);
    // Another end freezes at its own phase.
    expect(m.frozenPhase(900 + 60000, 77)).toBe(77);
    expect(m.frozenPhase(900 + 60000, 78)).toBe(77);
  });
});

describe("the share of the groove that the stage plays", () => {
  it("moves on a spring as the removal begins to play, from where it was and never past 1 (the numbers of the desktop)", () => {
    const m = new RhythmMemory();
    expect(m.groove(WAITING_GROOVE, 1000, false), "the first frame").toBe(WAITING_GROOVE);
    expect(m.groove(WAITING_GROOVE, 6000, false), "a stage that goes on waiting").toBe(WAITING_GROOVE);
    expect(m.groove(1, 6000, false), "the frame that sees the removal begin is where the share was").toBe(WAITING_GROOVE);
    for (const [after, want] of [
      [50, 0.50238],
      [150, 0.82761],
      [400, 1],
      [2000, 1],
    ]) {
      expect(m.groove(1, 6000 + after, false), `${after} ms after`).toBeCloseTo(want, 4);
    }
    for (let after = 0; after < 2000; after += 10) {
      const got = m.groove(1, 6000 + after, false);
      expect(got, `${after} ms after`).toBeLessThanOrEqual(1);
      expect(got, `${after} ms after`).toBeGreaterThanOrEqual(WAITING_GROOVE);
    }
  });

  it("moves from where it is as the removal goes back to waiting, with no jump", () => {
    const m = new RhythmMemory();
    m.groove(WAITING_GROOVE, 1000, false);
    m.groove(1, 6000, false);
    const was = m.groove(1, 6100, false);
    expect(was).toBeCloseTo(WAITING_GROOVE + (1 - WAITING_GROOVE) * rhythmStep(SPRING.settle, 0.1), 5);
    expect(m.groove(WAITING_GROOVE, 6100, false), "the frame that sees it").toBeCloseTo(was, 6);
    const later = m.groove(WAITING_GROOVE, 6200, false);
    expect(later).toBeLessThan(was);
    expect(later).toBeGreaterThan(WAITING_GROOVE);
  });

  it("is where the target says, at once, with less motion, and nothing of it is remembered", () => {
    const m = new RhythmMemory();
    expect(m.groove(1, 1000, true)).toBe(1);
    expect(m.groove(WAITING_GROOVE, 1000, true)).toBe(WAITING_GROOVE);
    expect(m.grooveSet).toBe(false);
  });
});

describe("the pointer that the page tells of", () => {
  /** An event of the pointer, at a place of the page. */
  const event = (type: string, clientX: number, clientY: number) => Object.assign(new Event(type), { clientX, clientY });

  function watched() {
    const target = new EventTarget();
    const m = new RhythmMemory();
    const stop = watchPointer(target, () => ({ left: 100, top: 40 }), m);
    return { target, m, stop };
  }

  it("is where it moves over the picture, from the top left corner of it, and over it", () => {
    const { target, m } = watched();
    target.dispatchEvent(event("pointermove", 250, 100));
    expect([m.px, m.py, m.seen, m.hovering, m.holding]).toEqual([150, 60, true, true, false]);
    target.dispatchEvent(event("pointerenter", 130, 70));
    expect([m.px, m.py]).toEqual([30, 30]);
  });

  it("presses the pads as it presses the picture, and lets go as it lets go", () => {
    const { target, m } = watched();
    target.dispatchEvent(event("pointerdown", 300, 140));
    expect([m.px, m.py, m.hovering, m.holding]).toEqual([200, 100, true, true]);
    target.dispatchEvent(event("pointerup", 300, 140));
    expect([m.hovering, m.holding]).toEqual([true, false]);
  });

  it("is forgotten as it leaves, which lets go of what it held, as a pointer that is cancelled does", () => {
    for (const leaving of ["pointerleave", "pointercancel"]) {
      const { target, m } = watched();
      target.dispatchEvent(event("pointerdown", 300, 140));
      target.dispatchEvent(event(leaving, 0, 0));
      expect([m.hovering, m.holding], leaving).toEqual([false, false]);
    }
  });

  it("is no more told of once the listeners are taken away", () => {
    const { target, m, stop } = watched();
    stop();
    target.dispatchEvent(event("pointermove", 250, 100));
    expect(m.seen).toBe(false);
  });

  it("makes a frame that sees the touch begin: a wave from the pad that the pointer is near", () => {
    const { target, m } = watched();
    let now = 1000;
    m.step(now, m.hovering, m.holding, false);
    target.dispatchEvent(event("pointerdown", 300, 140));
    now += 16;
    expect(m.step(now, m.hovering, m.holding, false)).toEqual({ entered: true, pressed: true });
  });
});

describe("the memory of a canvas", () => {
  it("is one for each context, and a canvas that is in no page has no pointer to watch", () => {
    const [a, b] = [recordingPainter().painter.ctx, recordingPainter().painter.ctx];
    expect(memoryOf(a)).toBe(memoryOf(a));
    expect(memoryOf(a)).not.toBe(memoryOf(b));
    expect(memoryOf(a).seen).toBe(false);
  });
});
