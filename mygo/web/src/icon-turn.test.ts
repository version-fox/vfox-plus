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

// The refresh icon that turns while its work runs and comes to rest upright (icon-turn.ts), held to the contract that the desktop and the
// phone keep (iconTurn of mygo/ui/overview_motion.go): a turn each second, and, as the work ends, the next whole turn that is at least
// 45 degrees on, on the fast spatial spring and at the speed that it had. A motion is read by the value of its keyframes frame after
// frame, which a browser would draw; the clock is a fake one, and nothing is left running once it has come to rest.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FakeDoc, FakeEl, FRAME, numbersOf, walk } from "./overview-fake";
import { restAngle, settledAngle, settling, TURN_LEAD, TURN_LIMIT, TURN_PERIOD, TURN_SPEED, Turner, turning, wrapped } from "./icon-turn";
import { SPRINGS } from "./spring";

const page = new FakeDoc();
const icon = (): FakeEl => new FakeEl(page, "svg");
const asElement = (node: FakeEl): HTMLElement => node as unknown as HTMLElement;

/** Whether the person asks for less motion. */
function asks(less: boolean): void {
  vi.stubGlobal("matchMedia", () => ({ matches: less }));
}

let frames: ReturnType<typeof vi.fn>;

beforeEach(() => {
  // Nothing runs to make a motion, and nothing runs at rest: no timer and no frame is ever asked for.
  vi.useFakeTimers();
  frames = vi.fn();
  vi.stubGlobal("requestAnimationFrame", frames);
  vi.stubGlobal("window", globalThis);
  asks(false);
});

afterEach(() => {
  expect(vi.getTimerCount(), "timers left running").toBe(0);
  expect(frames, "frames asked for").not.toHaveBeenCalled();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const last = <T>(items: T[]): T => items[items.length - 1];
const angleOf = (keyframe: Keyframe): number => numbersOf(keyframe, "transform")[0];

describe("where the icon comes to rest", () => {
  it("is the next whole turn that is at least 45 degrees on, which is a turn, or two near the end of one", () => {
    expect([TURN_PERIOD, TURN_LEAD, TURN_LIMIT, TURN_SPEED]).toEqual([1000, 45, 120, 360]);
    const table: Array<[number, number]> = [
      [0, 360],
      [10, 360],
      [180, 360],
      [314.99, 360],
      // At exactly 45 degrees short of the turn it is just far enough on; a hair past it, it takes the next turn.
      [315, 360],
      [315.01, 720],
      [359.9, 720],
    ];
    for (const [angle, rest] of table) expect(restAngle(angle), `from ${angle}`).toBe(rest);
    // An angle that has gone round is the angle of the turn that it is in.
    expect([wrapped(450), wrapped(-90), wrapped(360), wrapped(0)]).toEqual([90, 270, 0, 0]);
    expect(restAngle(450)).toBe(360);
    for (let angle = 0; angle < 360; angle += 0.37) {
      const to = restAngle(angle);
      expect(to - angle, `from ${angle}`).toBeGreaterThanOrEqual(TURN_LEAD - 1e-9);
      expect(to % 360).toBe(0);
    }
  });
});

describe("the settling of the icon", () => {
  it("is the fast spatial spring, from where the icon is and at the speed that it had, which is the curve of the keyframes", () => {
    const spring = SPRINGS.fastSpatial;
    for (const from of [0, 90, 200, 314, 330]) {
      const { keyframes, duration, to } = settling(from);
      expect(angleOf(keyframes[0]), `from ${from}`).toBeCloseTo(from, 2);
      expect(keyframes[0].offset).toBe(0);
      expect(last(keyframes).transform).toBe(`rotate(${to}deg)`);
      expect(last(keyframes).offset).toBe(1);
      // Each keyframe is the curve of the spring at its time, to the thousandth of a degree.
      for (const keyframe of keyframes.slice(0, -1)) {
        const seconds = ((keyframe.offset as number) * duration) / 1000;
        expect(angleOf(keyframe)).toBeCloseTo(settledAngle(spring, from, to, TURN_SPEED, seconds), 2);
      }
      // It takes what the spring needs, and no more than a spring of this stiffness ever does.
      expect(duration).toBeGreaterThan(300);
      expect(duration).toBeLessThan(700);
    }
  });

  it("goes on at the speed that the turn had and does not jump from where it was: its speed at the first instant is the speed of the turn", () => {
    const spring = SPRINGS.fastSpatial;
    for (const from of [0, 120, 300, 330]) {
      const to = restAngle(from);
      // The angle at the first instant is where the icon is, and its speed there is the 360 degrees a second that it turned at.
      expect(settledAngle(spring, from, to, TURN_SPEED, 0), `from ${from}`).toBeCloseTo(from, 9);
      const speed = (settledAngle(spring, from, to, TURN_SPEED, 1e-6) - settledAngle(spring, from, to, TURN_SPEED, 0)) / 1e-6;
      expect(speed, `from ${from}`).toBeCloseTo(TURN_SPEED, 0);
      // The first frame goes the way that it was turning, and at least as far as the turn would have, since the spring pulls it on.
      const { keyframes } = settling(from);
      const step = angleOf(keyframes[1]) - angleOf(keyframes[0]);
      expect(step, `from ${from}`).toBeGreaterThanOrEqual((TURN_SPEED * FRAME) / 1000 - 0.01);
    }
  });

  it("goes the way that it was turning, goes past its end by what its spring goes and back, and is at its end for good", () => {
    for (let from = 0; from < 360; from += 17) {
      const { keyframes, to } = settling(from);
      const gap = to - wrapped(from);
      const angles = keyframes.map(angleOf);
      let peak = -Infinity;
      let crossed = false;
      angles.forEach((angle, f) => {
        peak = Math.max(peak, angle);
        // One way, until it has come to its end for the first time: the icon never turns back before that.
        if (angle >= to) crossed = true;
        if (!crossed && f > 0) expect(angle, `from ${from}, frame ${f}`).toBeGreaterThan(angles[f - 1] - 1e-9);
      });
      // It goes a little past its end, as the fast spatial spring does (about 9.5 % of the way, and not more than 12 %).
      expect(peak - to, `from ${from}`).toBeGreaterThan(0);
      expect(peak - to, `from ${from}`).toBeLessThanOrEqual(gap * 0.12);
      // And is exactly at it once it is at rest, upright.
      expect(last(angles)).toBe(to);
      expect(to % 360).toBe(0);
    }
  });
});

describe("the icon that turns", () => {
  it("turns a turn each second on the browser's own clock while the work runs, from upright, with no class", () => {
    const node = icon();
    const turner = new Turner(asElement(node));
    expect([turner.busy, turner.working, node.animations]).toEqual([false, false, []]);
    turner.set(true);
    expect(node.animations).toHaveLength(1);
    const [turn] = node.animations;
    expect(turn.keyframes.map((keyframe) => keyframe.transform)).toEqual(["rotate(0deg)", "rotate(360deg)"]);
    expect(turn.options).toEqual({ duration: 1000, iterations: TURN_LIMIT, easing: "linear" });
    expect([turner.busy, turner.working]).toEqual([true, true]);
    // It is asked again by a page that is drawn again, which does not make a second turn.
    turner.set(true);
    turner.set(true);
    expect(node.animations).toHaveLength(1);
    expect(node.classes.size).toBe(0);
    turner.stop();
  });

  it("comes to rest from where it is when the work ends, on the next whole turn, and nothing plays after it", () => {
    for (const [time, angle, rest] of [[250, 90, 360], [1250, 90, 360], [700, 252, 360], [900, 324, 720], [15_900, 324, 720]]) {
      const node = icon();
      const turner = new Turner(asElement(node));
      turner.set(true);
      const [turn] = node.animations;
      turn.currentTime = time;
      expect(turner.angle()).toBeCloseTo(angle, 6);
      turner.set(false);
      // The turn is over where it was, and the settling goes on from there at once, in the same frame: no jump.
      expect(turn.state).toBe("cancelled");
      expect(node.animations).toHaveLength(2);
      const [, settle] = node.animations;
      expect(angleOf(settle.keyframes[0])).toBeCloseTo(angle, 2);
      expect(last(settle.keyframes).transform).toBe(`rotate(${rest}deg)`);
      expect(settle.options.fill).toBeUndefined();
      // As the frames show it, it goes one way to its end, past it by a little, and is there.
      const way = walk(settle, "transform");
      expect(Math.max(...way) - rest).toBeLessThanOrEqual((rest - angle) * 0.12);
      expect(last(way)).toBe(rest);
      expect([turner.busy, turner.working]).toEqual([true, false]);
      settle.finish();
      // At rest, nothing plays: the icon is as it is drawn, upright.
      expect([turner.busy, node.playing, settle.state]).toEqual([false, [], "finished"]);
    }
  });

  it("does nothing for a work that was never started, and takes the turn away when asked to stop", () => {
    const node = icon();
    const turner = new Turner(asElement(node));
    turner.set(false);
    expect(node.animations).toEqual([]);
    turner.set(true);
    turner.stop();
    expect([node.playing, turner.busy]).toEqual([[], false]);
  });

  it("goes on from where the settling is when the work starts again, at once, and does not wait for it", () => {
    const node = icon();
    const turner = new Turner(asElement(node));
    turner.set(true);
    node.animations[0].currentTime = 150;
    turner.set(false);
    const [, settle] = node.animations;
    settle.currentTime = 120;
    // The icon was at 54 degrees as the work ended, and the spring has taken it past the turn, to a little after upright, by 120 ms.
    const there = turner.angle();
    expect(there).toBeCloseTo(wrapped(settledAngle(SPRINGS.fastSpatial, 54, 360, TURN_SPEED, 0.12)), 6);
    expect(there).toBeGreaterThan(0);
    turner.set(true);
    expect(settle.state).toBe("cancelled");
    const [, , second] = node.animations;
    // The turn begins at the angle that the icon was drawn at, so that it does not jump.
    expect(angleOf(second.keyframes[0])).toBeCloseTo(there, 6);
    expect(angleOf(second.keyframes[1])).toBeCloseTo(there + 360, 6);
    turner.stop();
  });

  it("is left upright when a work goes on past the limit of two minutes", () => {
    const node = icon();
    const turner = new Turner(asElement(node));
    turner.set(true);
    node.animations[0].finish();
    expect([turner.busy, node.playing]).toEqual([false, []]);
    // The work is over later: there is nothing to settle.
    turner.set(false);
    expect(node.animations).toHaveLength(1);
  });

  it("does not turn at all for a person who asks for less motion, and puts away what turned when the person asks while it turns", () => {
    asks(true);
    const node = icon();
    const turner = new Turner(asElement(node));
    turner.set(true);
    turner.set(false);
    expect([node.animations, turner.busy]).toEqual([[], false]);
    asks(false);
    turner.set(true);
    expect(node.playing).toHaveLength(1);
    asks(true);
    turner.set(true);
    expect([node.playing, turner.busy]).toEqual([[], false]);
  });

  it("is the one turner that an element has, for a page that renders again", () => {
    const node = icon();
    const first = turning(asElement(node), true);
    expect(turning(asElement(node), true)).toBe(first);
    expect(node.animations).toHaveLength(1);
    turning(asElement(node), false);
    node.animations[1].finish();
    expect(node.playing).toEqual([]);
    expect(turning(asElement(icon()), false)).not.toBe(first);
  });
});
