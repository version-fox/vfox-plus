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

import { afterEach, describe, expect, it, vi } from "vitest";
import {
  AWAKE_REST,
  Awake,
  AwakeLoop,
  ENTRANCE_ARRIVAL,
  ENTRANCE_BURST,
  ENTRANCE_DEFAULT,
  ENTRANCE_RELEASE,
  followWindow,
  GRACE,
  touches,
  WEB_TAIL,
  type AwakeHost,
  type Pulse,
  type Touch,
  type Touchable,
} from "./awake";

/** The last of a list. */
function last<T>(list: T[]): T {
  return list[list.length - 1];
}

/** The time that the clock comes to rest at, stepping it every `step` ms from `from`; null if it is still awake `limit` ms later. */
function restsAt(clock: Awake, from: number, limit = 60_000, step = 16): number | null {
  for (let now = from; now <= from + limit; now += step) if (!clock.advance(now).awake) return now;
  return null;
}

/** Steps the clock every `step` ms from `from` to `to`, and gives what it said in each frame. */
function frames(clock: Awake, from: number, to: number, step = 16): Pulse[] {
  const pulses: Pulse[] = [];
  for (let now = from; now <= to; now += step) pulses.push(clock.advance(now));
  return pulses;
}

describe("the clock of a region", () => {
  it("is awake on its entrance for a burst of full energy, and then eases down on the quick release of an entrance and rests", () => {
    const clock = new Awake({ tail: 2000, entrance: ENTRANCE_BURST });
    const first = clock.advance(0);
    expect(first).toMatchObject({ awake: true, touched: true, age: 0 });
    // The energy rises on the spring of the fast effects: all but there within a tenth of a second.
    expect(last(frames(clock, 16, 100)).energy).toBeGreaterThan(0.95);
    // It holds the full energy for the burst, and does not begin to ease before it is over.
    const burst = ENTRANCE_BURST - ENTRANCE_RELEASE;
    for (const pulse of frames(clock, 300, burst - 32)) expect(pulse.energy).toBeCloseTo(1, 3);
    expect(clock.advance(burst + 160).energy).toBeLessThan(1);
    // The entrance has no tail of its own: it rests as it ends, in the last of its length, and not a tail after the burst.
    const rest = restsAt(clock, burst + 176)!;
    expect(rest).toBeGreaterThanOrEqual(ENTRANCE_BURST - 32);
    expect(rest).toBeLessThanOrEqual(ENTRANCE_BURST + 32);
    expect(clock.advance(rest + 16)).toMatchObject({ energy: 0, awake: false, touched: false });
  });

  it("has the entrance of a region that says nothing, and no more than the longest that there is", () => {
    // It rests as the entrance of 600 ms ends, in frames of any size, and a longer one is held to the burst.
    for (const step of [8, 16, 33]) {
      const clock = new Awake({ tail: 2000 });
      let lastAwake = -1;
      for (let now = 0; now <= 4000; now += step) if (clock.advance(now).awake) lastAwake = now;
      expect(lastAwake).toBeGreaterThanOrEqual(ENTRANCE_DEFAULT - ENTRANCE_RELEASE);
      expect(lastAwake).toBeLessThanOrEqual(ENTRANCE_DEFAULT + step);
    }
    const long = new Awake({ tail: 2000, entrance: 60_000 });
    expect(restsAt(long, 0)! - 0).toBeGreaterThanOrEqual(ENTRANCE_BURST - 32);
    expect(restsAt(new Awake({ tail: 2000, entrance: 0 }), 0)!).toBeLessThanOrEqual(ENTRANCE_DEFAULT + 32);
  });

  it("has no burst where the entrance is asked away", () => {
    const clock = new Awake({ entrance: -1 });
    expect(clock.advance(0)).toMatchObject({ energy: 0, awake: false });
    expect(clock.advance(5000)).toMatchObject({ energy: 0, awake: false });
  });

  it("keeps its entrance to the length that is allowed, and the last frame of it comes as it ends, in frames of any size", () => {
    for (const step of [8, 16, 33, 50]) {
      for (const entrance of [300, 600, ENTRANCE_BURST, 60_000]) {
        const clock = new Awake({ tail: 2000, entrance });
        let lastAwake = -1;
        for (let now = 0; now <= 4000; now += step) if (clock.advance(now).awake) lastAwake = now;
        const length = Math.min(entrance, ENTRANCE_BURST);
        expect(lastAwake).toBeGreaterThanOrEqual(length - ENTRANCE_RELEASE);
        expect(lastAwake).toBeLessThanOrEqual(length + step);
      }
    }
  });

  it("holds the full energy for the whole of an entrance that asks for no quick release, and has the tail follow it", () => {
    const clock = new Awake({ tail: 2000, entrance: 500, entranceRelease: -1 });
    clock.advance(0);
    for (const pulse of frames(clock, 200, 480)) expect(pulse.energy).toBeCloseTo(1, 3);
    const rest = restsAt(clock, 496)!;
    expect(rest).toBeGreaterThanOrEqual(500 + 2000 - GRACE - 32);
    expect(rest).toBeLessThanOrEqual(500 + 2000 - GRACE + 32);
  });

  it("takes a touch in the burst of its entrance for part of it, whatever it is: the region rests as the entrance ends", () => {
    const kinds: Touch[] = ["pointer", "key", "scroll", "state"];
    for (const kind of kinds) {
      const clock = new Awake({ tail: 2000, entrance: ENTRANCE_BURST });
      clock.advance(0);
      clock.poke(kind, 100);
      clock.hold(kind, true, 120);
      clock.hold(kind, false, 200);
      const rest = restsAt(clock, 216)!;
      expect(rest).toBeLessThanOrEqual(ENTRANCE_BURST + 32);
    }
    // A touch that is held to the end of the burst, as a pointer that is where the window opened is, keeps the region awake.
    const held = new Awake({ tail: 2000, entrance: ENTRANCE_BURST });
    held.advance(0);
    held.hold("pointer", true, 1);
    expect(held.advance(ENTRANCE_BURST + 5000)).toMatchObject({ awake: true, touched: true });
    // It is let go after the burst, and then the tail of a touch follows.
    held.hold("pointer", false, ENTRANCE_BURST + 5000);
    const rest = restsAt(held, ENTRANCE_BURST + 5016)!;
    expect(rest).toBeGreaterThanOrEqual(ENTRANCE_BURST + 5000 + 2000 - 80);
    expect(rest).toBeLessThanOrEqual(ENTRANCE_BURST + 5000 + 2000 + 32);
  });

  it("has the tail of a touch follow one that comes after the burst of its entrance", () => {
    const burst = ENTRANCE_BURST - ENTRANCE_RELEASE;
    for (const kind of ["pointer", "key", "scroll"] as Touch[]) {
      for (const when of [burst + 10, ENTRANCE_BURST - 10, ENTRANCE_BURST + 10, ENTRANCE_BURST + 1000]) {
        const clock = new Awake({ tail: 2000, entrance: ENTRANCE_BURST });
        clock.advance(0);
        clock.advance(when - 5);
        clock.poke(kind, when);
        // The entrance is held to its end, and a touch after it for the grace: the tail follows the later.
        const want = Math.max(ENTRANCE_BURST, when + GRACE) + 2000 - GRACE;
        const rest = restsAt(clock, when + 16)!;
        expect(rest).toBeGreaterThanOrEqual(want - 100);
        expect(rest).toBeLessThanOrEqual(want + 50);
      }
    }
    // A change of state joins the entrance in its release, as the page that is arriving does; a later one is a touch.
    const joining = new Awake({ tail: 2000, entrance: ENTRANCE_BURST });
    joining.advance(0);
    joining.advance(burst + 10);
    joining.poke("state", burst + 20);
    expect(restsAt(joining, burst + 36)!).toBeLessThanOrEqual(ENTRANCE_BURST + 32);
    const later = new Awake({ tail: 2000, entrance: ENTRANCE_BURST });
    later.advance(0);
    later.advance(ENTRANCE_BURST + 500);
    later.poke("state", ENTRANCE_BURST + 510);
    expect(restsAt(later, ENTRANCE_BURST + 526)!).toBeGreaterThanOrEqual(ENTRANCE_BURST + 510 + 2000 - 80);
  });

  it("has what touches a region that names its arrival, after it, have the tail follow, in the burst or after it, and a change of its state too", () => {
    const burst = ENTRANCE_BURST - ENTRANCE_RELEASE;
    const spec = { tail: 2000, entrance: ENTRANCE_BURST, arrival: ENTRANCE_ARRIVAL };
    for (const kind of ["pointer", "key", "scroll", "state"] as Touch[]) {
      // In the arrival what touches it joins the entrance.
      const joined = new Awake(spec);
      joined.advance(0);
      joined.poke(kind, 1);
      joined.poke(kind, ENTRANCE_ARRIVAL - 60);
      joined.hold(kind, true, ENTRANCE_ARRIVAL - 50);
      joined.hold(kind, false, ENTRANCE_ARRIVAL - 20);
      expect(restsAt(joined, ENTRANCE_ARRIVAL)!).toBeLessThanOrEqual(ENTRANCE_BURST + 32);
      // After it the tail follows the touch, or the end of the whole entrance (release and all), whichever is later.
      for (const when of [ENTRANCE_ARRIVAL + 20, 700, burst - 10, burst + 50, ENTRANCE_BURST - 10, ENTRANCE_BURST + 10]) {
        const clock = new Awake(spec);
        clock.advance(0);
        clock.advance(when - 5);
        clock.poke(kind, when);
        const want = Math.max(ENTRANCE_BURST, when + GRACE) + 2000 - GRACE;
        const rest = restsAt(clock, when + 16)!;
        expect(rest).toBeGreaterThanOrEqual(want - 100);
        expect(rest).toBeLessThanOrEqual(want + 50);
      }
    }
    // A touch that is held through the arrival has the tail follow as it is let go.
    const held = new Awake(spec);
    held.advance(0);
    held.hold("pointer", true, 10);
    held.advance(ENTRANCE_ARRIVAL + 500);
    held.hold("pointer", false, ENTRANCE_ARRIVAL + 510);
    const rest = restsAt(held, ENTRANCE_ARRIVAL + 526)!;
    const want = Math.max(ENTRANCE_BURST, ENTRANCE_ARRIVAL + 510 + GRACE) + 2000 - GRACE;
    expect(rest).toBeGreaterThanOrEqual(want - 100);
    expect(rest).toBeLessThanOrEqual(want + 50);
    // An arrival is in the burst at the most.
    const long = new Awake({ tail: 2000, entrance: ENTRANCE_BURST, arrival: 60_000 });
    long.advance(0);
    long.poke("pointer", burst - 10);
    expect(restsAt(long, burst + 6)!).toBeLessThanOrEqual(ENTRANCE_BURST + 32);
  });

  it("moves its entrance with a pause", () => {
    const burst = ENTRANCE_BURST - ENTRANCE_RELEASE;
    const joined = new Awake({ tail: 2000, entrance: ENTRANCE_BURST });
    joined.advance(0);
    joined.pause(true, 100);
    joined.pause(false, 100 + 60_000);
    joined.poke("pointer", 100 + 60_000 + 100);
    expect(restsAt(joined, 60_000 + 116)!).toBeLessThanOrEqual(60_000 + ENTRANCE_BURST + 32);
    const touched = new Awake({ tail: 2000, entrance: ENTRANCE_BURST });
    touched.advance(0);
    touched.pause(true, 100);
    touched.pause(false, 100 + 60_000);
    touched.poke("pointer", 100 + 60_000 + (burst - 100) + 20);
    expect(restsAt(touched, 60_000 + burst + 40)!).toBeGreaterThan(60_000 + ENTRANCE_BURST + 500);
  });

  it.each([2000, 3000, WEB_TAIL])("keeps moving for a tail of %i ms after a touch, with the energy easing to 0, and then rests", (tail) => {
    const clock = new Awake({ tail, entrance: -1 });
    clock.advance(0);
    clock.poke("key", 1000);
    const pulses = frames(clock, 1016, 1000 + tail + 400);
    const rest = 1016 + pulses.findIndex((pulse) => !pulse.awake) * 16;
    expect(rest).toBeGreaterThanOrEqual(1000 + tail - 32);
    expect(rest).toBeLessThanOrEqual(1000 + tail + 32);
    // The touch holds the full energy for its moment, and then the energy eases down and never comes up again or below 0.
    const awake = pulses.filter((pulse) => pulse.awake);
    expect(awake[0].energy).toBeGreaterThan(0.2);
    for (let i = 1; i < awake.length; i++) {
      expect(awake[i].energy).toBeLessThanOrEqual(Math.max(awake[i - 1].energy, 1) + 1e-9);
      if (i > 20 + GRACE / 16) expect(awake[i].energy).toBeLessThan(awake[i - 1].energy);
      expect(awake[i].energy).toBeGreaterThan(0);
    }
    expect(last(awake).energy).toBeGreaterThanOrEqual(AWAKE_REST * 0.9);
    expect(last(awake).energy).toBeLessThan(AWAKE_REST * 3);
    // Then it is 0 until the next touch, whatever the time that passes.
    expect(clock.advance(1000 + tail + 60_000)).toMatchObject({ energy: 0, awake: false, touched: false });
  });

  it("touches for a moment as a key, a scroll or a change of state does, and for as long as a hold lasts", () => {
    for (const kind of ["key", "scroll", "state", "pointer"] as Touch[]) {
      const clock = new Awake({ tail: 2000, entrance: -1 });
      clock.advance(0);
      clock.poke(kind, 100);
      expect(clock.advance(116).awake).toBe(true);
      expect(clock.advance(100 + GRACE - 16).touched).toBe(true);
      expect(clock.advance(100 + GRACE + 16).touched).toBe(false);
    }
    const clock = new Awake({ tail: 2000, entrance: -1 });
    clock.advance(0);
    clock.hold("pointer", true, 100);
    // A pointer that stays over the region keeps it awake at full energy for a minute, and more.
    for (const pulse of frames(clock, 116, 60_000, 160).slice(1)) expect(pulse).toMatchObject({ energy: expect.closeTo(1, 3), awake: true, touched: true });
    clock.hold("pointer", false, 60_100);
    expect(clock.advance(60_116).awake).toBe(true);
    expect(restsAt(clock, 60_132)).toBeLessThanOrEqual(60_100 + 2000 + 32);
  });

  it("holds each kind of touch by itself, and begins its tail with the last one let go", () => {
    const clock = new Awake({ tail: 2000, entrance: -1 });
    clock.advance(0);
    clock.hold("pointer", true, 0);
    clock.hold("state", true, 0);
    expect([clock.held("pointer"), clock.held("state"), clock.held("key")]).toEqual([true, true, false]);
    frames(clock, 16, 1000);
    clock.hold("pointer", false, 1000);
    // Something still runs: the region is held at full energy.
    expect(frames(clock, 1016, 5000).every((pulse) => pulse.touched && pulse.energy > 0.999)).toBe(true);
    clock.hold("state", false, 5000);
    const rest = restsAt(clock, 5016)!;
    expect(rest).toBeGreaterThan(5000 + 1500);
    expect(rest).toBeLessThanOrEqual(5000 + 2000 + 32);
    // A kind that was not held does not touch when it is let go.
    clock.hold("key", false, rest + 100);
    expect(clock.advance(rest + 200).awake).toBe(false);
  });

  it("rises again from where it was as a touch comes in the tail, without a jump", () => {
    const clock = new Awake({ tail: 3000, entrance: -1 });
    clock.advance(0);
    clock.poke("key", 0);
    frames(clock, 16, 1500);
    const before = clock.advance(1516);
    expect(before.energy).toBeGreaterThan(0.1);
    expect(before.energy).toBeLessThan(0.9);
    clock.poke("scroll", 1520);
    const after = clock.advance(1536);
    expect(after.energy).toBeGreaterThanOrEqual(before.energy);
    expect(after.energy - before.energy).toBeLessThan(0.5);
    expect(clock.advance(1700).energy).toBeGreaterThan(0.95);
  });

  it("stops at once while paused, and goes on where it stopped without counting the time that it was stopped", () => {
    const clock = new Awake({ tail: 2000, entrance: -1 });
    clock.advance(0);
    clock.poke("key", 0);
    frames(clock, 16, 1000);
    const stopped = clock.advance(1016);
    clock.pause(true, 1016);
    expect(clock.paused).toBe(true);
    // Whatever the time that passes, the picture stays as it was and asks for no frame.
    expect(clock.advance(1032)).toEqual({ ...stopped, awake: false });
    expect(clock.advance(1016 + 600_000)).toEqual({ ...stopped, awake: false });
    expect(clock.awake(1016 + 600_000)).toBe(false);
    clock.pause(false, 1016 + 600_000);
    const resumed = clock.advance(1016 + 600_016);
    expect(resumed.awake).toBe(true);
    expect(resumed.energy).toBeCloseTo(stopped.energy, 1);
    const rest = restsAt(clock, 1016 + 600_032)!;
    expect(rest - (1016 + 600_000)).toBeLessThanOrEqual(2000);
    expect(rest - (1016 + 600_000)).toBeGreaterThan(500);
  });

  // The map reveals its water by the age (atlas-model.ts): a window that lost the focus during the entrance came back with the age of the
  // end of the pause, and the reveal jumped to its end.
  it("does not count the time that it was stopped in its age, so that an entrance that a pause cut goes on from where it was", () => {
    const clock = new Awake({ tail: 2000, entrance: ENTRANCE_BURST });
    clock.advance(0);
    expect(clock.advance(400).age).toBeCloseTo(0.4, 6);
    clock.pause(true, 400);
    // Stopped, the age stays where it was, whatever the time that passes.
    expect(clock.advance(400 + 600_000).age).toBeCloseTo(0.4, 6);
    clock.pause(false, 400 + 600_000);
    expect(clock.advance(400 + 600_000).age).toBeCloseTo(0.4, 6);
    expect(clock.advance(400 + 600_000 + 300).age).toBeCloseTo(0.7, 6);
    // A second pause counts the same: only the time that the region ran is its age, here the 400 seconds from the time that it was back.
    clock.pause(true, 1_000_000);
    clock.pause(false, 1_000_000 + 50_000);
    expect(clock.advance(1_000_000 + 50_000).age).toBeCloseTo(400, 6);
  });

  it("has no age to shift where it was never drawn, and a pause leaves it so", () => {
    const clock = new Awake({ tail: 2000, entrance: -1 });
    clock.pause(true, 100);
    clock.pause(false, 5000);
    expect(clock.advance(5000)).toMatchObject({ age: 0 });
  });

  it("lasts a touch made inside a pause from the time that the page is back, whatever the length of the pause or the time into it", () => {
    for (const pause of [10_000, 60_000, 3_600_000]) {
      for (const into of [0, pause / 2, pause - 1000]) {
        const clock = new Awake({ tail: 2000, entrance: -1 });
        clock.advance(0);
        clock.pause(true, 100);
        clock.poke("state", 100 + into);
        clock.hold("pointer", true, 100 + into);
        clock.hold("pointer", false, 100 + into);
        const back = 100 + pause;
        clock.pause(false, back);
        expect(clock.awake(back), `${pause} ms, ${into} ms into it`).toBe(true);
        // It lasts as long as a touch does, and no longer for the pause or for the time into it.
        expect(clock.advance(back + 60_000).awake, `${pause} ms, ${into} ms into it, long after`).toBe(false);
      }
    }
  });

  it("is still, with nothing moving and no frame asked for, while the person asks for less motion", () => {
    const clock = new Awake({ tail: 2000 });
    expect(clock.advance(0, true)).toEqual({ energy: 0, phase: 0, age: 0, awake: false, touched: false });
    clock.hold("pointer", true, 100);
    expect(clock.advance(116, true)).toEqual({ energy: 0, phase: 0, age: 0, awake: false, touched: false });
    clock.hold("pointer", false, 200);
    expect(clock.advance(300, true).awake).toBe(false);
    // Reduced motion is over: a touch wakes it as ever.
    clock.poke("key", 1000);
    expect(clock.advance(1016, false).awake).toBe(true);
  });

  it("rests at once where the region asks for it, unless it is touched", () => {
    const clock = new Awake({ tail: 8000, entrance: -1 });
    clock.advance(0);
    clock.hold("pointer", true, 0);
    frames(clock, 16, 500);
    clock.rest(500);
    expect(clock.advance(516)).toMatchObject({ awake: true, energy: expect.closeTo(1, 6) });
    clock.hold("pointer", false, 600);
    frames(clock, 616, 900);
    clock.rest(900);
    expect(clock.advance(916)).toMatchObject({ awake: false, energy: 0 });
    // The next touch wakes it as ever.
    clock.poke("key", 5000);
    expect(clock.advance(5016).awake).toBe(true);
  });

  it("starts anew when it is restarted, with an entrance, and keeps what pauses it", () => {
    const clock = new Awake({ tail: 2000 });
    frames(clock, 0, 6000);
    expect(clock.advance(6016).awake).toBe(false);
    clock.restart();
    const again = clock.advance(10_000);
    expect(again).toMatchObject({ awake: true, age: 0 });
    expect(clock.advance(10_000 + 800).age).toBeCloseTo(0.8, 1);
    clock.restart();
    clock.pause(true, 11_000);
    clock.restart();
    expect(clock.paused).toBe(true);
  });

  it("measures its phase by the energy: it advances while awake, slows as it settles, and stays where it came to", () => {
    const clock = new Awake({ tail: 3000, entrance: -1 });
    clock.advance(0);
    clock.poke("key", 0);
    const pulses = frames(clock, 16, 6000);
    let last = 0;
    for (const pulse of pulses) {
      expect(pulse.phase).toBeGreaterThanOrEqual(last);
      // No more than the time between two frames, whatever the energy.
      expect(pulse.phase - last).toBeLessThanOrEqual(0.016 + 1e-9);
      last = pulse.phase;
    }
    // It moves on faster at full energy than in the tail.
    expect(pulses[30].phase - pulses[29].phase).toBeGreaterThan(pulses[150].phase - pulses[149].phase);
    // At rest it does not move at all.
    const rested = clock.advance(10_000);
    expect(rested.awake).toBe(false);
    expect(clock.advance(10_016).phase).toBe(rested.phase);
    expect(clock.phase(1_000_000)).toBe(rested.phase);
    expect(clock.energy(1_000_000)).toBe(0);
  });

  it("moves its phase by a tenth of a second at most for a frame that comes late, and by the same whenever it comes after the tail", () => {
    const late = (at: number) => {
      const clock = new Awake({ tail: 2000, entrance: -1 });
      clock.advance(0);
      clock.hold("pointer", true, 0);
      frames(clock, 16, 1000);
      const before = clock.advance(1016).phase;
      clock.hold("pointer", false, 1016);
      const pulse = clock.advance(at);
      return { moved: pulse.phase - before, pulse };
    };
    const soon = late(1016 + 4000);
    expect(soon.moved).toBeLessThanOrEqual(0.1 + 1e-9);
    expect(soon.pulse.awake).toBe(false);
    for (const at of [1016 + 5000, 1016 + 60_000, 1016 + 3_600_000]) expect(late(at).pulse).toEqual(soon.pulse);
  });

  it("counts its age from the first frame, up to an hour", () => {
    const clock = new Awake({ tail: 2000 });
    clock.advance(500);
    expect(clock.advance(1500).age).toBeCloseTo(1, 3);
    expect(clock.advance(500 + 10_000_000).age).toBe(3600);
  });

  it("never goes back in time", () => {
    const clock = new Awake({ tail: 2000, entrance: -1 });
    clock.advance(1000);
    clock.poke("key", 1000);
    const a = clock.advance(1500);
    // A frame with an earlier time, as the clocks of two events can be, steps by nothing.
    expect(clock.advance(1400)).toEqual(a);
    expect(clock.advance(1500)).toEqual(a);
  });

  it("makes its tail as long as the spec says, and no shorter than twice its moment", () => {
    expect(new Awake().tail).toBe(WEB_TAIL);
    expect(new Awake({ tail: 3000 }).tail).toBe(3000);
    expect(new Awake({ tail: 10 }).tail).toBe(2 * GRACE);
    expect(new Awake().rate).toBe(30);
    expect(new Awake({ rate: 24 }).rate).toBe(24);
  });
});

/** A screen with a clock and `requestAnimationFrame` of its own, which the tests drive. */
class Screen {
  time = 0;
  hidden = false;
  blurred = false;
  reduce = false;
  /** How many frames were asked for and how many were cancelled. */
  requested = 0;
  cancelled = 0;
  private next = 1;
  private pending = new Map<number, (now: number) => void>();
  private watchers: (() => void)[] = [];

  readonly host: AwakeHost = {
    now: () => this.time,
    requestFrame: (callback) => {
      this.requested++;
      const id = this.next++;
      this.pending.set(id, callback);
      return id;
    },
    cancelFrame: (id) => {
      this.cancelled++;
      this.pending.delete(id);
    },
    away: () => this.hidden || this.blurred,
    reduced: () => this.reduce,
    watch: (changed) => {
      this.watchers.push(changed);
      return () => {
        this.watchers = this.watchers.filter((watcher) => watcher !== changed);
      };
    },
  };

  get watching(): number {
    return this.watchers.length;
  }

  /** Whether a frame is waiting for the screen. */
  get waiting(): boolean {
    return this.pending.size > 0;
  }

  /** Runs the screen for `ms` at `hertz` frames a second: each frame calls what was asked for. */
  run(ms: number, hertz = 60): void {
    for (const end = this.time + ms; this.time < end; ) {
      this.time += 1000 / hertz;
      const due = [...this.pending.values()];
      this.pending.clear();
      for (const callback of due) callback(this.time);
    }
  }

  /** The page was hidden or shown, or the window lost or gained the focus, or the motion setting changed. */
  change(): void {
    for (const watcher of [...this.watchers]) watcher();
  }
}

describe("the loop of a region that is no picture", () => {
  const loopOf = (screen: Screen, options: ConstructorParameters<typeof Awake>[0] = {}) => {
    const painted: { pulse: Pulse; now: number }[] = [];
    const clock = new Awake({ tail: WEB_TAIL, entrance: ENTRANCE_BURST, ...options });
    const loop = new AwakeLoop(clock, (pulse, now) => painted.push({ pulse, now }), screen.host);
    return { loop, clock, painted };
  };

  it("asks for frames while the region is awake, and for none once its tail is over, whatever the time that passes", () => {
    const screen = new Screen();
    const { loop, painted } = loopOf(screen);
    loop.connect();
    expect(loop.scheduled).toBe(true);
    screen.run(ENTRANCE_BURST + WEB_TAIL + 1000);
    expect(loop.scheduled).toBe(false);
    expect(screen.waiting).toBe(false);
    expect(last(painted).pulse.awake).toBe(false);
    // From now on no frame is asked for: no timer, no animation frame.
    const asked = screen.requested;
    const drawn = loop.frames;
    screen.run(60_000);
    expect(screen.requested).toBe(asked);
    expect(loop.frames).toBe(drawn);
  });

  it("keeps moving for the tail of 8 s after the last touch, and not much longer", () => {
    const screen = new Screen();
    const { loop, painted } = loopOf(screen, { entrance: -1 });
    loop.connect();
    screen.run(2000);
    expect(loop.scheduled).toBe(false);
    const touched = screen.time;
    loop.poke("key");
    screen.run(12_000);
    const ended = last(painted).now;
    expect(ended - touched).toBeGreaterThan(WEB_TAIL - 150);
    expect(ended - touched).toBeLessThan(WEB_TAIL + 150);
    expect(loop.scheduled).toBe(false);
  });

  it.each([60, 120, 144])("paints about thirty times a second, and never more than that, on a screen of %i Hz", (hertz) => {
    const screen = new Screen();
    const { loop } = loopOf(screen, { tail: 20_000 });
    loop.connect();
    screen.run(1000, hertz);
    // The screen is asked for a frame at each of its own, as the page does for a thing that moves; the region keeps its rate.
    expect(screen.requested).toBeGreaterThan(hertz - 5);
    expect(loop.frames).toBeGreaterThanOrEqual(27);
    expect(loop.frames).toBeLessThanOrEqual(31);
  });

  it("paints no more often than the rate that its clock says, which a screen of 60 Hz can only keep to by every third frame", () => {
    const screen = new Screen();
    const { loop } = loopOf(screen, { rate: 24, tail: 20_000 });
    loop.connect();
    screen.run(1000);
    expect(loop.frames).toBeGreaterThanOrEqual(19);
    expect(loop.frames).toBeLessThanOrEqual(24);
  });

  it("wakes at a touch that comes at rest, and not at one that comes in the tail", () => {
    const screen = new Screen();
    const { loop } = loopOf(screen, { tail: 2000, entrance: -1 });
    loop.connect();
    screen.run(1000);
    expect(screen.waiting).toBe(false);
    loop.poke("scroll");
    expect(loop.scheduled).toBe(true);
    const asked = screen.requested;
    // A touch in the tail asks for nothing more: a frame is waiting already.
    loop.poke("key");
    loop.hold("pointer", true);
    expect(screen.requested).toBe(asked);
    screen.run(10_000);
    // The pointer is held: the region has not rested.
    expect(loop.scheduled).toBe(true);
    loop.hold("pointer", false);
    screen.run(5000);
    expect(loop.scheduled).toBe(false);
  });

  it("stops at once while the page is hidden, or the window has lost the focus, and goes on where it was when it is back", () => {
    for (const away of ["hidden", "blurred"] as const) {
      const screen = new Screen();
      const { loop, painted } = loopOf(screen, { tail: 4000, entrance: -1 });
      loop.connect();
      loop.poke("key");
      screen.run(1500);
      expect(loop.scheduled).toBe(true);
      screen[away] = true;
      screen.change();
      expect(loop.scheduled).toBe(false);
      expect(screen.waiting).toBe(false);
      const asked = screen.requested;
      const drawn = loop.frames;
      screen.run(600_000);
      expect(screen.requested).toBe(asked);
      expect(loop.frames).toBe(drawn);
      // Back: the tail goes on from where it stopped, and does not begin again or end at once.
      screen[away] = false;
      screen.change();
      expect(loop.scheduled).toBe(true);
      const back = screen.time;
      screen.run(6000);
      expect(loop.scheduled).toBe(false);
      const ended = last(painted).now;
      expect(ended - back).toBeGreaterThan(500);
      expect(ended - back).toBeLessThan(3500);
    }
  });

  it("does not wake for a touch while the window is away, and wakes as it is back", () => {
    const screen = new Screen();
    const { loop } = loopOf(screen, { tail: 2000, entrance: -1 });
    loop.connect();
    screen.run(500);
    screen.blurred = true;
    screen.change();
    const drawn = loop.frames;
    loop.poke("key");
    expect(loop.scheduled).toBe(false);
    screen.run(10_000);
    expect(loop.frames).toBe(drawn);
    screen.blurred = false;
    screen.change();
    expect(loop.scheduled).toBe(true);
  });

  it("moves nothing while the person asks for less motion: its state is drawn once, still, and no frame is asked for", () => {
    const screen = new Screen();
    screen.reduce = true;
    const { loop, painted } = loopOf(screen);
    loop.connect();
    expect(painted).toHaveLength(1);
    expect(painted[0].pulse).toEqual({ energy: 0, phase: 0, age: 0, awake: false, touched: false });
    expect(screen.requested).toBe(0);
    loop.poke("key");
    loop.hold("pointer", true);
    screen.run(10_000);
    expect(screen.requested).toBe(0);
    expect(loop.frames).toBe(0);
    // The setting changes: the region moves as ever.
    loop.hold("pointer", false);
    screen.reduce = false;
    screen.change();
    expect(loop.scheduled).toBe(true);
    screen.run(500);
    expect(loop.frames).toBeGreaterThan(5);
    // And back: it is drawn still at once.
    screen.reduce = true;
    screen.change();
    expect(loop.scheduled).toBe(false);
    expect(last(painted).pulse).toEqual({ energy: 0, phase: 0, age: 0, awake: false, touched: false });
  });

  it("asks for no frame and watches nothing once it is disconnected", () => {
    const screen = new Screen();
    const { loop } = loopOf(screen);
    loop.connect();
    expect(screen.watching).toBe(1);
    loop.connect();
    expect(screen.watching).toBe(1);
    expect(loop.scheduled).toBe(true);
    loop.disconnect();
    expect(loop.scheduled).toBe(false);
    expect(screen.waiting).toBe(false);
    expect(screen.watching).toBe(0);
    const asked = screen.requested;
    screen.run(5000);
    expect(screen.requested).toBe(asked);
  });
});

describe("following the window", () => {
  it("pauses the clock while the window is away and lets it go on when it is back, and tells the region of each change", () => {
    const screen = new Screen();
    const clock = new Awake({ tail: 2000, entrance: -1 });
    clock.advance(0);
    clock.poke("key", 0);
    let changes = 0;
    const stop = followWindow(clock, screen.host, () => changes++);
    expect(clock.paused).toBe(false);
    screen.time = 500;
    screen.hidden = true;
    screen.change();
    expect([clock.paused, changes]).toEqual([true, 1]);
    screen.time = 900_000;
    screen.hidden = false;
    screen.change();
    expect([clock.paused, changes]).toEqual([false, 2]);
    expect(clock.advance(900_016).awake).toBe(true);
    stop();
    expect(screen.watching).toBe(0);
  });

  it("starts paused where the window is away already", () => {
    const screen = new Screen();
    screen.blurred = true;
    const clock = new Awake();
    followWindow(clock, screen.host, () => undefined);
    expect(clock.paused).toBe(true);
  });
});

describe("what touches a region", () => {
  /** A region that notes what touches it. */
  function recorder(): Touchable & { calls: string[] } {
    const calls: string[] = [];
    return {
      calls,
      poke: (kind) => void calls.push(`poke ${kind}`),
      hold: (kind, on) => void calls.push(`${on ? "hold" : "let go"} ${kind}`),
    };
  }

  it("is the pointer that comes, moves and goes, the keyboard that comes and presses, and the wheel", () => {
    const target = new EventTarget();
    const region = recorder();
    const stop = touches(target as HTMLElement, region);
    for (const type of ["pointerenter", "pointermove", "pointerdown", "pointerleave", "pointercancel", "focus", "blur", "keydown", "wheel"]) {
      target.dispatchEvent(new Event(type));
    }
    expect(region.calls).toEqual([
      "hold pointer",
      "poke pointer",
      "poke pointer",
      "let go pointer",
      "let go pointer",
      // The keyboard touches for a moment: a focus that stays is no touch, so a focused picture does not move for ever.
      "poke key",
      "poke key",
      "poke scroll",
    ]);
    stop();
    target.dispatchEvent(new Event("pointermove"));
    target.dispatchEvent(new Event("keydown"));
    expect(region.calls).toHaveLength(8);
  });

  // A control or a mark that the pointer rests on is no touch: the desktop pokes it as the pointer comes and moves, and it rests after the tail.
  it("is a touch for a moment where the pointer comes onto a region that is poked and moves over it, and the pointer that goes holds nothing", () => {
    const target = new EventTarget();
    const region = recorder();
    const stop = touches(target as HTMLElement, region, "poked");
    for (const type of ["pointerenter", "pointermove", "pointerdown", "pointerleave", "pointercancel", "focus", "keydown", "wheel"]) {
      target.dispatchEvent(new Event(type));
    }
    // Nothing is held, so nothing is let go: the tail follows the last touch.
    expect(region.calls).toEqual(["poke pointer", "poke pointer", "poke pointer", "poke key", "poke key", "poke scroll"]);
    stop();
    target.dispatchEvent(new Event("pointerenter"));
    target.dispatchEvent(new Event("pointermove"));
    expect(region.calls).toHaveLength(6);
  });

  it("has a region that is poked rest after its tail with the pointer still over it, and one that is held stay awake for as long as the pointer stays", () => {
    for (const over of ["poked", "held"] as const) {
      const screen = new Screen();
      const clock = new Awake({ tail: 2000, entrance: -1 });
      const loop = new AwakeLoop(clock, () => undefined, screen.host);
      loop.connect();
      screen.run(500);
      const target = new EventTarget();
      touches(target as HTMLElement, loop, over);
      target.dispatchEvent(new Event("pointerenter"));
      expect(loop.scheduled, over).toBe(true);
      // A minute with the pointer where it came: no move, no leave.
      screen.run(60_000);
      expect(loop.scheduled, over).toBe(over === "held");
      expect(screen.waiting, over).toBe(over === "held");
      if (over === "poked") {
        // And it is awake again for a tail of its own where the pointer moves.
        target.dispatchEvent(new Event("pointermove"));
        expect(loop.scheduled, over).toBe(true);
        screen.run(5000);
        expect(loop.scheduled, over).toBe(false);
      }
    }
  });

  it("wakes a region from rest by the keyboard and lets it rest again", () => {
    const screen = new Screen();
    const clock = new Awake({ tail: 2000, entrance: -1 });
    const loop = new AwakeLoop(clock, () => undefined, screen.host);
    loop.connect();
    screen.run(500);
    const target = new EventTarget();
    touches(target as HTMLElement, loop);
    expect(loop.scheduled).toBe(false);
    target.dispatchEvent(new Event("keydown"));
    expect(loop.scheduled).toBe(true);
    screen.run(5000);
    expect(loop.scheduled).toBe(false);
  });
});

describe("the host of the browser", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  /** The host as a page of a browser gets it: the globals of the page are these, and the module is loaded anew, as a page loads it. */
  async function load(page: { hidden: boolean; hasFocus: () => boolean }) {
    const win = new EventTarget();
    const doc = Object.assign(new EventTarget(), page);
    vi.stubGlobal("window", win);
    vi.stubGlobal("document", doc);
    vi.resetModules();
    const { browserHost } = await import("./awake");
    return { win, doc, host: browserHost(() => false) };
  }

  it("takes a window for lost from the events of the window and not from document.hasFocus(), which is false in a tab that never had the focus", async () => {
    const { win, doc, host } = await load({ hidden: false, hasFocus: () => false });
    // A tab that a person opened beside the one that they are in, and a browser that a check drives, show their pictures.
    expect(host.away()).toBe(false);
    win.dispatchEvent(new Event("blur"));
    expect(host.away()).toBe(true);
    win.dispatchEvent(new Event("focus"));
    expect(host.away()).toBe(false);
    doc.hidden = true;
    expect(host.away()).toBe(true);
  });

  it("has the flag read the change when the region is told of it, whichever handler came first", async () => {
    const { win, host } = await load({ hidden: false, hasFocus: () => true });
    const seen: boolean[] = [];
    const stop = host.watch(() => seen.push(host.away()));
    win.dispatchEvent(new Event("blur"));
    win.dispatchEvent(new Event("focus"));
    expect(seen).toEqual([true, false]);
    stop();
    win.dispatchEvent(new Event("blur"));
    expect(seen).toEqual([true, false]);
  });
});
