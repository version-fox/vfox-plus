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

// What is not a table in the sky of the orbit (mygo/ui/picture/orbit_sky.go): the places that it computes, the times of what happens once,
// the springs and the kinds of detail that it is made of, and the stars and the dust, which are inside the picture and the same on every
// call. The tables themselves are held to the desktop's by orbit-golden.test.ts.

import { afterEach, describe, expect, it } from "vitest";
import { position } from "./motion";
import {
  arc,
  beadSway,
  BLOOM_LEN,
  bloomAt,
  CROSS,
  drawn,
  dust,
  DUST_RINGS,
  ellipse,
  FLARE_LEN,
  flareAt,
  FOLLOW,
  GATHER,
  HOME,
  isDark,
  KINDS,
  leaveOut,
  LOCK,
  MOON_SPRING,
  NEAR,
  OrbitSpring,
  POP,
  PORT,
  pull,
  REACH,
  SEAT,
  SHOCK,
  skyStars,
  spot,
  spreadAt,
  swell,
} from "./orbit-sky";
import { SPRINGS } from "./spring";

afterEach(() => leaveOut());

/** Checks `got` against the desktop's `want`, which is a float64 and has as many of its digits as are given. */
const near = (got: number, want: number) => expect(Math.abs(got - want)).toBeLessThanOrEqual(1e-9 * Math.max(1, Math.abs(want)));

describe("the stars and the dust", () => {
  it("are inside the picture and the same on every call", () => {
    for (const star of skyStars()) {
      expect(star.x).toBeGreaterThanOrEqual(0);
      expect(star.x).toBeLessThan(1);
      expect(star.y).toBeGreaterThanOrEqual(0);
      expect(star.y).toBeLessThan(1);
    }
    expect(skyStars()).toBe(skyStars());
    expect(dust()).toBe(dust());
    dust().forEach((specks, ring) => expect(specks).toHaveLength(DUST_RINGS[ring].count));
  });
});

describe("the places of the ring", () => {
  it("leave a bead at its place at rest, wherever the clock is, and sway it as far as the energy lets it", () => {
    for (let i = 0; i < 10; i++) {
      const rest = beadSway(i, 0, 3.7);
      expect([Math.abs(rest.along), Math.abs(rest.across), Math.abs(rest.swing)]).toEqual([0, 0, 0]);
      expect(beadSway(i, 1, 3.7)).not.toEqual(beadSway(i, 1, 4.1));
    }
    for (const m of [PORT, SEAT, 0.3, -2]) {
      const at = spot({ x: 300, y: 200 }, 90, m, 0, 0, 0);
      near(at.x, 300 + 90 * Math.cos(m));
      near(at.y, 200 + 90 * Math.sin(m));
    }
  });

  it("put the seat opposite the port", () => {
    near(SEAT - PORT, Math.PI);
    const [port, seat] = [spot({ x: 0, y: 0 }, 100, PORT, 0, 0, 0), spot({ x: 0, y: 0 }, 100, SEAT, 0, 0, 0)];
    near(port.x, -seat.x);
    near(port.y, -seat.y);
  });

  it("go along the arc from one end to the other, bulging to the left of the way, and on past them as a spring that overshoots does", () => {
    const [a, b] = [{ x: 0, y: 0 }, { x: 100, y: 0 }];
    expect(arc(a, b, 0.32, 0)).toEqual(a);
    expect(arc(a, b, 0.32, 1)).toEqual(b);
    // With y downwards, the left of the way to the right is up.
    expect(arc(a, b, 0.32, 0.5).y).toBeLessThan(0);
    expect(arc(a, b, -0.32, 0.5).y).toBeGreaterThan(0);
    expect(arc(a, b, 0.32, 1.2).x).toBeGreaterThan(100);
  });

  it("have an ellipse's front in the half under its middle", () => {
    expect(ellipse({ x: 0, y: 0 }, 10, 4, Math.PI / 2, 0, 1).depth).toBeCloseTo(1);
    expect(ellipse({ x: 0, y: 0 }, 10, 4, -Math.PI / 2, 0, 1).depth).toBeCloseTo(-1);
    expect(ellipse({ x: 5, y: 7 }, 10, 4, 0, 0, 1)).toEqual({ x: 15, y: 7, depth: 0 });
  });
});

describe("the swell of the light and the pull of the pointer's mass", () => {
  it("stay between 0 and 1, and none where the mass has no weight, and less the farther it is", () => {
    for (let ph = 0; ph < 40; ph += 0.37) {
      expect(swell(ph)).toBeGreaterThanOrEqual(0);
      expect(swell(ph)).toBeLessThanOrEqual(1);
    }
    expect(pull(300, 120, 340, 150, 0, 0.07, 80)).toEqual({ x: 0, y: 0 });
    const close = Math.hypot(pull(300, 120, 340, 150, 1, 0.07, 80).x, pull(300, 120, 340, 150, 1, 0.07, 80).y);
    const far = Math.hypot(pull(300, 120, 640, 450, 1, 0.07, 80).x, pull(300, 120, 640, 450, 1, 0.07, 80).y);
    expect(far).toBeLessThan(close);
    const at = pull(100, 100, 200, 50, 1, 0.1, 120);
    expect(at.x).toBeGreaterThan(0);
    expect(at.y).toBeLessThan(0);
  });

  it("tell a dark sky from a light one by the ground, as the desktop does", () => {
    expect(isDark({ r: 255, g: 248, b: 240, a: 1 })).toBe(false);
    expect(isDark({ r: 34, g: 26, b: 22, a: 1 })).toBe(true);
    expect(isDark({ r: 128, g: 128, b: 128, a: 1 })).toBe(true);
  });
});

describe("what happens once, after a version came in", () => {
  it("blooms between the lock and the end of the bloom, and is not there before or after", () => {
    expect(bloomAt(0)).toBe(0);
    expect(bloomAt(LOCK)).toBe(0);
    expect(bloomAt(LOCK + 0.1)).toBeGreaterThan(0.1);
    expect(bloomAt(LOCK + BLOOM_LEN + 0.01)).toBe(0);
    let top = 0;
    for (let t = LOCK; t < LOCK + BLOOM_LEN; t += 0.01) top = Math.max(top, bloomAt(t));
    expect(top).toBeGreaterThan(0.5);
    expect(top).toBeLessThanOrEqual(1.2);
  });

  it("flares and is gone within its length, and spreads the scope from the seat to where it rests, past it a little", () => {
    expect(flareAt(LOCK - 0.01)).toBe(0);
    expect(flareAt(LOCK + 0.05)).toBeGreaterThan(0.2);
    expect(flareAt(LOCK + FLARE_LEN + 0.01)).toBe(0);
    expect(spreadAt(0)).toBe(0);
    expect(spreadAt(LOCK)).toBe(0);
    let top = 0;
    for (let t = LOCK; t < LOCK + 3; t += 0.01) top = Math.max(top, spreadAt(t));
    expect(top).toBeGreaterThan(1);
    near(Math.round(spreadAt(LOCK + 4) * 1000) / 1000, 1);
  });
});

describe("the springs", () => {
  it("are those of the motion scheme of the toolkit, as the desktop's are", () => {
    expect(FOLLOW).toEqual(SPRINGS.slowSpatial);
    expect(NEAR).toEqual(SPRINGS.defaultSpatial);
    expect(SHOCK).toEqual(SPRINGS.slowSpatial);
    expect(POP).toEqual(SPRINGS.fastSpatial);
    expect(CROSS).toEqual(SPRINGS.slowSpatial);
    expect(REACH).toEqual(SPRINGS.slowSpatial);
    expect(GATHER).toEqual(SPRINGS.defaultSpatial);
    expect(MOON_SPRING).toEqual(SPRINGS.slowSpatial);
    expect(HOME).toEqual(SPRINGS.defaultSpatial);
    expect(FOLLOW).toEqual({ damping: 0.8, stiffness: 200 });
    expect(POP).toEqual({ damping: 0.6, stiffness: 800 });
  });

  it("go where they are told and rest on it to the number, whatever moved them there", () => {
    const sp = new OrbitSpring();
    let rests = false;
    let peak = 0;
    for (let i = 0; i < 600 && !rests; i++) {
      rests = sp.step(POP, 1, 0.016);
      peak = Math.max(peak, sp.x);
    }
    expect(rests).toBe(true);
    // A spring of the fast scheme goes past where it goes to, and comes back.
    expect(peak).toBeGreaterThan(1);
    expect(sp.x).toBe(1);
    expect(sp.v).toBe(0);
    expect(position(POP, 0.3)).toBeGreaterThan(0.5);
    sp.jump(0.25);
    expect([sp.x, sp.v]).toEqual([0.25, 0]);
    expect(sp.step(POP, 0.25, 0.016)).toBe(true);
  });
});

describe("the kinds of detail", () => {
  it("are nineteen, of the desktop's names, and each is drawn until it is left out", () => {
    expect([...KINDS]).toEqual([
      "nebula", "pointer", "clouds", "stars", "glints", "dust", "rings", "moons", "beads", "track", "satellites", "echoes", "traveller",
      "scope", "flare", "bloom", "halo", "corona", "seed",
    ]);
    for (const kind of KINDS) {
      expect(drawn(kind), kind).toBe(true);
      leaveOut(kind);
      try {
        expect(drawn(kind), kind).toBe(false);
        for (const other of KINDS) if (other !== kind) expect(drawn(other), `${other} with ${kind} left out`).toBe(true);
      } finally {
        leaveOut();
      }
      expect(drawn(kind), kind).toBe(true);
    }
  });
});
