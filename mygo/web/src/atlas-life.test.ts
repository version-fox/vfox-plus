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

// The small detail of the map (atlas-life.ts), which is that of the desktop's (mygo/ui/picture/atlas_life.go): the tables of its kernel and
// of its motion are the ones that atlas_life_kernel_test.go holds the desktop to, so that the two lay out the same land and move the same
// islands; and what it keeps between frames and draws is looked at through a canvas that records.

import { describe, expect, it } from "vitest";
import { exampleMap } from "./atlas-example";
import {
  apart,
  bubbles,
  cloud,
  clouds,
  CLOUD_AWAKE,
  CLOUD_FALLOFF,
  CLOUD_PUFFS,
  CLOUD_ROUND,
  CLOUD_SHADOWS,
  CROWD_FLIES,
  CROWD_SPECKS,
  events,
  FLIES,
  fadeOut,
  fireflies,
  groundAt,
  isDark,
  leanOf,
  lifeUnit,
  Life,
  LIFE_LEAN,
  LIFE_REACH,
  pointerLight,
  quarter,
  RING_SLOTS,
  RING_SPAN,
  roam,
  settle,
  SPECKS,
  texture,
  twinkle,
  wrap,
  type LifeFrame,
} from "./atlas-life";
import { atlasCamera, PITCH } from "./atlas-model";
import { untouched, type Touch } from "./atlas-touch";
import { pageResources, recordingPainter, sheetPalette } from "./canvas-recorder";
import { BLACK } from "./color";
import { stableHash } from "./dom";
import { Painter } from "./paint";
import type { MapNode, SceneMap } from "./scene";

const near = (got: number, want: number, within = 1e-6) => expect(Math.abs(got - want), `${got} is not ${want}`).toBeLessThanOrEqual(within);
const size = { w: 1000, h: 380 };

describe("the kernel of the life of the map", () => {
  it("lays the land out by series that are the same on every run and on the desktop", () => {
    expect([stableHash("atlas specks"), stableHash("atlas flies"), stableHash("atlas clouds")]).toEqual([3514363877, 1433489113, 3010752346]);
    const table: [number, number, number][] = [
      [12345, 0, 0.567123232], [12345, 1, 0.252592188], [12345, 2, 0.893978214], [12345, 3, 0.847504033], [12345, 4, 0.631985053], [12345, 5, 0.266530854],
      [4000000000, 0, 0.785181886], [4000000000, 1, 0.945797312], [4000000000, 7, 0.453820568], [4000000000, 100, 0.625920478],
    ];
    for (const [seed, i, want] of table) near(lifeUnit(seed, i), want, 1e-9);
    const bins = new Array(10).fill(0);
    for (let i = 0; i < 1000; i++) {
      const v = lifeUnit(stableHash("atlas specks"), i);
      expect(v).toBeGreaterThanOrEqual(0);
      expect(v).toBeLessThan(1);
      bins[Math.floor(v * 10)]++;
    }
    for (const n of bins) expect(n, `${bins}`).toBeGreaterThan(59);
    for (const n of bins) expect(n, `${bins}`).toBeLessThan(141);
  });

  it("flashes a glint quickly and rarely", () => {
    for (const [phase, rate, offset, want] of [[0, 0.4, 0, 0.125], [1.3, 0.4, 0.25, 6.1286449e-8], [2.5, 0.3, 0.7, 0.280379249], [7.9, 0.4, 0.1, 0.997043012]]) {
      near(twinkle(phase, rate, offset), want, 1e-8);
    }
    let bright = 0;
    let most = 0;
    for (let i = 0; i < 1000; i++) {
      const v = twinkle(i * 0.01, 0.4, 0.3);
      expect(v).toBeGreaterThanOrEqual(0);
      expect(v).toBeLessThanOrEqual(1);
      if (v > 0.5) bright++;
      most = Math.max(most, v);
    }
    expect(bright).toBeLessThanOrEqual(400);
    expect(most).toBeGreaterThanOrEqual(0.99);
  });

  it("spreads a ring on a spring and fades it on a curve, never at an even pace", () => {
    for (const [age, omega, want] of [[-1, 8, 0], [0, 8, 0], [0.1, 8, 0.191207865], [0.3, 8, 0.691558959], [0.9, 8, 0.993877996], [1.5, 5, 0.995298783]]) {
      near(settle(age, omega), want, 1e-8);
    }
    for (const [age, span, want] of [[-1, 0.9, 1], [0, 0.9, 1], [0.3, 0.9, 0.444444444], [0.6, 0.9, 0.111111111], [0.9, 0.9, 0], [2, 0.9, 0]]) {
      near(fadeOut(age, span), want, 1e-8);
    }
    const step = (i: number) => settle((i + 1) * 0.02, 8) - settle(i * 0.02, 8);
    let fastest = 0;
    let at = 0;
    for (let i = 0; i < 60; i++) {
      if (step(i) > fastest) [fastest, at] = [step(i), i];
      expect(settle(i * 0.02, 8)).toBeLessThanOrEqual(1);
    }
    // It starts slowly, speeds up and settles: the first and the last steps are each less than half of the fastest.
    expect(step(0)).toBeLessThan(fastest / 2);
    expect(step(59)).toBeLessThan(fastest / 2);
    expect(at).toBeGreaterThanOrEqual(3);
    expect(at).toBeLessThanOrEqual(20);
  });

  it("lets what roams drift within its range, and never stand still", () => {
    for (const [seed, phase, x, y] of [[0.37, 0, 0.789823876, 0.23094087], [0.37, 12.5, -0.380577115, -0.189615427], [0.9, 3.3, -0.0152187949, -0.146688984]]) {
      const at = roam(seed, phase);
      near(at.x, x, 1e-8);
      near(at.y, y, 1e-8);
    }
    for (const seed of [0, 0.2, 0.5, 0.77, 0.999]) {
      let travelled = 0;
      let last = roam(seed, 0);
      for (let i = 1; i <= 2000; i++) {
        const at = roam(seed, i * 0.1);
        expect(Math.abs(at.x)).toBeLessThanOrEqual(1);
        expect(Math.abs(at.y)).toBeLessThanOrEqual(1);
        travelled += Math.hypot(at.x - last.x, at.y - last.y);
        last = at;
      }
      expect(travelled).toBeGreaterThan(30);
    }
  });

  it("brings a cloud that leaves the land back at the other side", () => {
    for (const [v, half, want] of [[5.3, 4, -2.7], [-5.3, 4, 2.7], [0, 4, 0], [3.9, 4, 3.9], [12.1, 4, -3.9]]) near(wrap(v, half), want, 1e-9);
    for (let v = -30; v < 30; v += 0.37) {
      expect(wrap(v, 4.5)).toBeGreaterThanOrEqual(-4.5);
      expect(wrap(v, 4.5)).toBeLessThan(4.5);
    }
  });

  it("leans an island towards the pointer within its reach, the more the nearer it is", () => {
    for (const [dx, dy, x, y] of [[30, 40, 0.9566782, 1.275571], [100, 0, 0.5425605, 0], [0, 0, 0, 0], [200, 10, 0, 0], [-60, 80, -0.3255363, 0.4340484], [0, -10, 0, -2.834602]]) {
      const lean = leanOf(dx, dy);
      near(lean.x, x, 1e-5);
      near(lean.y, y, 1e-5);
    }
    let last = -1;
    for (let d = LIFE_REACH - 1; d > 1; d -= 7) {
      const lean = leanOf(d, 0);
      expect(lean.y).toBe(0);
      expect(lean.x).toBeGreaterThan(last);
      expect(lean.x).toBeLessThanOrEqual(LIFE_LEAN);
      last = lean.x;
    }
    expect(leanOf(LIFE_REACH, 0)).toEqual({ x: 0, y: 0 });
  });

  it("rounds a motion to a quarter of a pixel, halves away from nothing, as the desktop does", () => {
    for (const [v, want] of [[1.13, 1.25], [-0.38, -0.5], [0.125, 0.25], [-0.125, -0.25], [2.6, 2.5], [0, 0]]) expect(quarter(v)).toBe(want);
    for (let v = -5; v < 5; v += 0.013) {
      expect(Math.abs(quarter(v) - v)).toBeLessThanOrEqual(0.125 + 1e-9);
      expect(quarter(v) * 4).toBe(Math.round(quarter(v) * 4));
    }
  });

  it("measures how far a point is from a segment", () => {
    for (const [at, p, q, want] of [[{ x: 1, z: 1 }, { x: 0, z: 0 }, { x: 2, z: 0 }, 1], [{ x: -1, z: 0 }, { x: 0, z: 0 }, { x: 2, z: 0 }, 1], [{ x: 3, z: 4 }, { x: 0, z: 0 }, { x: 0, z: 0 }, 5], [{ x: 1, z: 0 }, { x: 0, z: 0 }, { x: 2, z: 0 }, 0]] as const) {
      near(apart(at, p, q), want, 1e-9);
    }
  });

  it("takes the ground that the view shows at a point of the picture for the point of the ground there", () => {
    for (const yaw of [0, 0.4, -1.1, 2.5]) {
      const camera = atlasCamera(size, yaw, PITCH);
      for (const [x, z] of [[0, 0], [1.5, -0.8], [-3, 1], [2.2, 2.4]]) {
        const at = camera.at(x, 0, z);
        const back = groundAt(camera, at.x, at.y);
        near(back.x, x, 1e-3);
        near(back.z, z, 1e-3);
      }
    }
  });

  it("tells a dark theme from a light one by its surface", () => {
    expect(isDark(sheetPalette("light"))).toBe(false);
    expect(isDark(sheetPalette("dark"))).toBe(true);
  });
});

/** The frame of the life of a map, of the example map unless another is given, awake as the energy says. */
function frameOf(options: Partial<LifeFrame> & { map?: SceneMap; crowded?: boolean } = {}): LifeFrame {
  const map = options.map ?? exampleMap();
  return {
    camera: atlasCamera(size, 0, PITCH),
    map,
    now: 0,
    energy: 1,
    phase: 3,
    reveal: 1,
    still: false,
    lit: "",
    lineage: new Set<string>(),
    fade: () => 0,
    crowded: false,
    touch: null,
    ...options,
  };
}

const touchAt = (x: number, y: number, extra: Partial<Touch> = {}): Touch => ({ ...untouched(), over: true, x, y, ...extra });

describe("the motion of the small detail", () => {
  const node = (id: string): MapNode => ({ id, layer: 2, kind: "plugin", state: "ready", x: 0, z: 0 });

  it("is the one that the table of the desktop says", () => {
    const life = new Life();
    for (const [e, phase, want] of [[1, 3.7, [0.2353125, 0.34767, 0.1793978, 0.003978078]], [0.5, 10, [0.1707174, 0.07653334, 0.0001726613, 0.06573963]]] as const) {
      life.e = e;
      life.phase = phase;
      want.forEach((value, i) => near(life.glimmer(i), value, 1e-6));
    }
    for (const [e, phase, x, want] of [[1, 2.2, 100, 0.8690706], [0.5, 7.1, 37, 1.051366]]) {
      life.e = e;
      life.phase = phase;
      near(life.beat({ x, y: 0 }), want, 1e-6);
    }
    for (const [e, phase, x, y, wx, wy] of [[0.8, 1.9, 100, 100, -0.1454187, 0.2370919], [1, 0.3, 12.5, 40, 0.6343936, 0.2807021]]) {
      life.e = e;
      life.phase = phase;
      const shiver = life.shiver({ x, y });
      near(shiver.x, wx, 1e-6);
      near(shiver.y, wy, 1e-6);
    }
    for (const [e, phase, id, want] of [[1, 4, "plugin:java", 1.00543517], [0.6, 9.2, "global", 1.00559275]] as const) {
      life.e = e;
      life.phase = phase;
      near(life.swell(node(id)), want, 1e-7);
    }
    for (const [e, phase, id, lx, ly, pop, k, breathes, want] of [
      [1, 2.5, "plugin:java", 1.2, -0.8, 0.3, 1, true, { k: 1.106008, turn: -1.670346, dx: 1.25, dy: 0.5 }],
      [0.4, 7.7, "global", 0, 0, 0, 1.18, true, { k: 1.183308, turn: 0.2565647, dx: 0, dy: 0.5 }],
      [1, 1.1, "project:/x", 2.9, 3.3, 0, 1, false, { k: 1, turn: 0, dx: 3, dy: 3 }],
    ] as const) {
      const one = new Life();
      one.e = e;
      one.phase = phase;
      const state = one.node(id);
      state.lean[0].x = lx;
      state.lean[1].x = ly;
      state.pop.x = pop;
      const pose = one.poseOf(false, node(id), { x: 10, y: 10 }, k, breathes);
      near(pose.k, want.k, 1e-5);
      near(pose.turn, want.turn, 1e-5);
      expect([pose.dx, pose.dy]).toEqual([want.dx, want.dy]);
    }
  });

  it("is still at rest and while the system asks for less motion, and bounded while it is awake", () => {
    const life = new Life();
    life.e = 0;
    life.phase = 12.3;
    expect([life.glimmer(0), life.glimmer(3)]).toEqual([0, 0]);
    expect([life.swell(node("x")), life.beat({ x: 3, y: 4 })]).toEqual([1, 1]);
    expect(life.shiver({ x: 3, y: 4 })).toEqual({ x: 0, y: 0 });
    const at = { x: 10, y: 10 };
    expect(life.poseOf(false, node("x"), at, 1, true)).toEqual({ k: 1, turn: 0, dx: 0, dy: 0 });
    life.e = 1;
    life.node("x").lean[0].x = 3;
    expect(life.poseOf(true, node("x"), at, 1.2, true)).toEqual({ k: 1.2, turn: 0, dx: 0, dy: 0 });
    const seen = { dy: new Set<number>(), k: new Set<number>(), turn: new Set<number>() };
    for (let i = 0; i < 400; i++) {
      life.phase = i * 0.07;
      life.node("plugin:java").lean[0].x = LIFE_LEAN;
      life.node("plugin:java").lean[1].x = -LIFE_LEAN;
      const pose = life.poseOf(false, node("plugin:java"), at, 1, true);
      expect(pose.dx).toBe(quarter(LIFE_LEAN));
      expect(pose.dy * 4).toBe(Math.round(pose.dy * 4));
      expect(pose.k).toBeGreaterThan(0.9);
      expect(pose.k).toBeLessThan(1.15);
      expect(Math.abs(pose.turn)).toBeLessThan(12);
      seen.dy.add(pose.dy);
      seen.k.add(pose.k);
      seen.turn.add(pose.turn);
      for (let k = 0; k < 4; k++) expect(life.glimmer(k)).toBeLessThanOrEqual(0.35 + 1e-9);
      expect(Math.abs(life.shiver({ x: 100, y: 100 }).x)).toBeLessThanOrEqual(0.8 + 1e-9);
    }
    expect([seen.dy.size, seen.k.size, seen.turn.size].map((n) => n > 5)).toEqual([true, true, true]);
    // A project is a square of its own: it is not made larger or turned by a breath.
    const project = life.poseOf(false, { ...node("project:/x"), kind: "project" }, at, 1, false);
    expect([project.k, project.turn]).toEqual([1, 0]);
  });

  it("lays the pebbles, the tufts and the fireflies out once, and keeps them off the nodes and the rivers", () => {
    const life = new Life();
    const f = frameOf();
    life.lay(f);
    expect(life.specks.length).toBeGreaterThan((SPECKS * 3) / 4);
    expect(life.specks.length).toBeLessThanOrEqual(SPECKS);
    expect(life.flies).toHaveLength(FLIES);
    const feet = new Map(f.map.nodes.map((n) => [n.id, f.camera.foot(n)]));
    for (const s of life.specks) {
      expect(Math.abs(s.at.x)).toBeLessThanOrEqual(f.camera.halfWidth);
      for (const foot of feet.values()) expect(Math.hypot(foot.x - s.at.x, (foot.z - s.at.z) * 1.6)).toBeGreaterThanOrEqual(0.55);
      for (const link of f.map.links) {
        const p = feet.get(link.to);
        const q = feet.get(link.from);
        if (p && q) expect(apart(s.at, p, q)).toBeGreaterThanOrEqual(0.2);
      }
    }
    const tufts = life.specks.filter((s) => s.tuft).length;
    expect(tufts).toBeGreaterThan(0);
    expect(tufts).toBeLessThan(life.specks.length);
    // The same nodes lay the same land; it is laid once.
    const first = life.specks.map((s) => ({ ...s }));
    life.lay(f);
    expect(life.specks).toEqual(first);
    const another = new Life();
    another.lay(frameOf());
    expect(another.specks).toEqual(first);
    // Other nodes lay another one, and a crowded map lays a land of its own.
    const more: SceneMap = { nodes: Array.from({ length: 14 }, (_, i) => ({ id: "plugin:" + String.fromCharCode(97 + i), layer: (i % 3) as 0, kind: "plugin" as const, state: "ready" as const, x: i / 7 - 1, z: (i % 2) - 0.5 })), links: [] };
    life.lay(frameOf({ map: more }));
    expect(life.specks).not.toEqual(first);
    const crowd = new Life();
    crowd.lay(frameOf({ crowded: true }));
    expect(crowd.flies).toHaveLength(CROWD_FLIES);
    expect(crowd.specks.length).toBeLessThanOrEqual(CROWD_SPECKS);
  });

  it("leans an island, lights the land and gathers the fireflies as the pointer comes, and lets them go as it leaves", () => {
    const life = new Life();
    const f = frameOf();
    let now = 0;
    const run = (frames: number, touch: Touch | null) => {
      for (let i = 0; i < frames; i++) {
        now += 16;
        life.begin({ ...f, now, touch });
        // The island is drawn where it stands, so that the pointer leans it from there.
        for (const n of f.map.nodes) life.poseOf(false, n, f.camera.at(f.camera.foot(n).x, 0, f.camera.foot(n).z), 1, true);
      }
    };
    run(5, null);
    const java = f.map.nodes.find((n) => n.id === "plugin:java")!;
    const where = life.node(java.id).body;
    expect(life.lightValue).toBe(0);
    // The pointer a little to the right of an island leans it that way, and lights the land.
    run(60, touchAt(where.x + 40, where.y));
    expect(life.node(java.id).lean[0].x).toBeGreaterThan(1);
    expect(Math.abs(life.node(java.id).lean[1].x)).toBeLessThan(0.5);
    expect(life.lightValue).toBeGreaterThan(0.9);
    expect(life.touched).toBe(true);
    expect(Math.max(...life.flies.map((fly) => fly.follow.x))).toBeGreaterThan(0.1);
    // It leaves: all of it goes back to rest within the tail of the map (3 s of frames is more than the springs need), and nothing moves.
    run(200, touchAt(where.x + 40, where.y, { over: false }));
    expect(life.node(java.id).lean[0].x).toBe(0);
    expect(life.lightValue).toBe(0);
    expect(life.flies.every((fly) => fly.follow.x === 0)).toBe(true);
    expect(life.moving).toBe(false);
  });

  it("makes the rivers of the lineage of what is lit glow on a spring, and hurries their lanterns as they do", () => {
    const life = new Life();
    const f = frameOf();
    const lineage = new Set(["plugin:java", "version:java@21.0.9+10-tem", "global"]);
    const inside = f.map.links.map((l) => lineage.has(l.from) && lineage.has(l.to));
    expect(inside.some(Boolean)).toBe(true);
    expect(inside.some((lit) => !lit)).toBe(true);
    let now = 0;
    const run = (frames: number, lit: string) => {
      for (let i = 0; i < frames; i++) life.begin({ ...f, now: (now += 16), lit, lineage: lit ? lineage : new Set(), touch: null });
    };
    run(3, "");
    expect(f.map.links.map((_, i) => life.link(i).glow.x)).toEqual(f.map.links.map(() => 0));
    run(8, "plugin:java");
    // It glows more and more, and not all at once: a spring, with a little overshoot at most.
    const early = f.map.links.map((_, i) => life.link(i).glow.x);
    early.forEach((glow, i) => expect(glow > 0 && glow < 1, `${i}: ${glow}`).toBe(inside[i]));
    run(120, "plugin:java");
    f.map.links.forEach((_, i) => expect(life.link(i).glow.x).toBeCloseTo(inside[i] ? 1 : 0, 2));
    // The lanterns of a river that glows are hurried; those of the rest are not.
    f.map.links.forEach((_, i) => expect(life.link(i).boost > 0, `${i}`).toBe(inside[i]));
    const hurried = f.map.links.map((_, i) => life.link(i).boost);
    run(30, "");
    f.map.links.forEach((_, i) => expect(life.link(i).boost).toBeGreaterThanOrEqual(hurried[i]));
    run(200, "");
    f.map.links.forEach((_, i) => expect(life.link(i).glow.x).toBe(0));
    expect(life.moving).toBe(false);
    // What it was hurried by it keeps: the lanterns do not go back.
    f.map.links.forEach((_, i) => expect(life.link(i).boost).toBeGreaterThanOrEqual(hurried[i]));
  });

  it("sends a ring out from a press and from a state that changed, and the ring ends", () => {
    const life = new Life();
    const f = frameOf();
    life.begin({ ...f, now: 100, touch: touchAt(500, 200) });
    expect(life.rings.filter((r) => r.live)).toHaveLength(0);
    // A press: once for each press, wherever the pointer goes on.
    const pressed = touchAt(500, 200, { presses: 1, pressX: 480, pressY: 210, pressedAt: 120 });
    life.begin({ ...f, now: 130, touch: pressed });
    life.begin({ ...f, now: 146, touch: pressed });
    const live = life.rings.filter((r) => r.live);
    expect(live).toHaveLength(1);
    expect(live[0].state).toBe("ready");
    near(live[0].born, 120, 0);
    // A node whose state changes pops from the larger size and sends a ring of its state's colour.
    const changed: LifeFrame["map"] = { ...f.map, nodes: f.map.nodes.map((n) => (n.id === "plugin:java" ? { ...n, state: "missing" as const } : n)) };
    life.begin({ ...f, now: 162, touch: null, map: changed });
    const missing = life.rings.filter((r) => r.live && r.state === "missing");
    expect(missing).toHaveLength(1);
    expect(life.node("plugin:java").pop.x).toBeGreaterThan(0.5);
    expect(life.moving).toBe(true);
    // The rings are drawn while they last, and not once their span is over.
    const recording = recordingPainter();
    const camera = f.camera;
    events(recording.painter, life, camera, recording.painter.cs, 200);
    const during = recording.calls();
    expect(during).toBeGreaterThan(20);
    const after = recordingPainter();
    events(after.painter, life, camera, after.painter.cs, 130 + RING_SPAN * 1000 + 10);
    expect(life.rings.filter((r) => r.live && r.state === "ready")).toHaveLength(0);
    // Past RING_SLOTS rings, the oldest are replaced and no more are kept.
    for (let i = 0; i < RING_SLOTS + 3; i++) life.send({ x: i, z: 0 }, "ready", 1000 + i);
    expect(life.rings.filter((r) => r.live)).toHaveLength(RING_SLOTS);
    expect(Math.min(...life.rings.map((r) => r.at.x))).toBe(3);
  });

  it("changes nothing while the system asks for less motion: no ring, no lean, no light", () => {
    const life = new Life();
    const f = frameOf({ still: true, energy: 0 });
    life.begin({ ...f, now: 0, touch: null });
    life.begin({ ...f, now: 16, touch: touchAt(400, 150, { presses: 1, pressX: 400, pressY: 150, pressedAt: 10 }) });
    const changed: LifeFrame["map"] = { ...f.map, nodes: f.map.nodes.map((n) => (n.id === "plugin:java" ? { ...n, state: "missing" as const } : n)) };
    life.begin({ ...f, now: 32, touch: touchAt(400, 150), map: changed });
    expect(life.rings.filter((r) => r.live)).toHaveLength(0);
    expect(life.lightValue).toBe(0);
    expect(life.touched).toBe(false);
    expect(life.moving).toBe(false);
    expect(life.node("plugin:java").pop.x).toBe(0);
  });

  it("gives the clouds, the fireflies and the light of the pointer to a map that is awake, and none at rest", () => {
    const life = new Life();
    const f = frameOf();
    life.begin({ ...f, now: 0, touch: touchAt(500, 200) });
    for (let i = 1; i < 60; i++) life.begin({ ...f, now: i * 16, touch: touchAt(500, 200) });
    const draws = (e: number, reveal = 1) => {
      life.e = e;
      const recording = recordingPainter();
      const { painter } = recording;
      const frame = frameOf({ energy: e, reveal });
      return {
        clouds: (clouds(painter, life, f.camera, painter.cs, reveal), recording.calls()),
        flies: (() => {
          const r = recordingPainter();
          fireflies(r.painter, life, frame, r.painter.cs);
          return r.calls();
        })(),
        light: (() => {
          const r = recordingPainter();
          pointerLight(r.painter, life, f.camera, r.painter.cs);
          return r.calls();
        })(),
      };
    };
    const awake = draws(1);
    // A disc of a cloud is a gradient, a path and a fill: more than a call for each of the discs of a cloud that is in view.
    expect(awake.clouds).toBeGreaterThan(3 * CLOUD_PUFFS.length);
    expect(awake.flies).toBeGreaterThanOrEqual(FLIES * 3);
    expect(awake.light).toBeGreaterThan(7);
    const rest = draws(0);
    expect(rest.clouds).toBe(0);
    expect(rest.flies).toBe(0);
    // They fade with the energy: a map that is half awake has the clouds, and one at a quarter of what they ask for has them as faint.
    expect(draws(CLOUD_AWAKE).clouds).toBeGreaterThan(3 * CLOUD_PUFFS.length);
    expect(draws(0.1, 1).clouds).toBeGreaterThan(0);
    // They are not there as the map is made.
    expect(draws(1, 0.2).clouds).toBe(0);
    expect(draws(1, 0.2).flies).toBe(0);
  });

  it("draws a cloud as a chain of soft discs that fall off to nothing at their edge, along its longer side", () => {
    const gradients: { args: number[]; stops: [number, string][] }[] = [];
    const arcs: number[][] = [];
    const ctx = new Proxy({} as Record<string | symbol, unknown>, {
      get(target, property) {
        if (property in target) return target[property];
        if (property === "createRadialGradient") {
          return (...args: number[]) => {
            const gradient = { args, stops: [] as [number, string][], addColorStop: (at: number, color: string) => void gradient.stops.push([at, color]) };
            gradients.push(gradient);
            return gradient;
          };
        }
        if (property === "arc") return (...args: number[]) => void arcs.push(args);
        return () => undefined;
      },
      set(target, property, value) {
        target[property] = value;
        return true;
      },
    });
    const painter = new Painter(ctx as unknown as CanvasRenderingContext2D, sheetPalette("light"), pageResources(), 2);
    const alphaOf = (color: string) => Number(/rgba\(\d+,\d+,\d+,([0-9.]+)\)/.exec(color)?.[1]);
    for (const [hx, hy] of [
      [120, 30],
      [24, 70],
      // A view that is nearly level with the land: the cloud is as thin as the discs of its chain let it be.
      [150, 17],
    ]) {
      gradients.length = 0;
      arcs.length = 0;
      cloud(painter, { x: 200, y: 100 }, hx, hy, BLACK, 0.075);
      // A disc for each row of the table, with the gradient and the circle that it fills the same.
      expect(gradients).toHaveLength(CLOUD_PUFFS.length);
      expect(arcs).toHaveLength(CLOUD_PUFFS.length);
      const upright = hy > hx;
      const long = upright ? hy : hx;
      const short = Math.max(upright ? hx : hy, CLOUD_ROUND * long);
      CLOUD_PUFFS.forEach((puff, i) => {
        const x = upright ? 200 + puff.y * short : 200 + puff.x * long;
        const y = upright ? 100 + puff.x * long : 100 + puff.y * short;
        const r = puff.r * short;
        near(gradients[i].args[0], x);
        near(gradients[i].args[1], y);
        near(gradients[i].args[2], 0);
        near(gradients[i].args[5], r);
        expect(arcs[i].slice(0, 3).map((v) => Math.round(v * 1e6) / 1e6)).toEqual([x, y, r].map((v) => Math.round(v * 1e6) / 1e6));
        // The strength of the disc falls from 0.075 in its middle to nothing at its edge, as the table says.
        expect(gradients[i].stops.map(([at]) => at)).toEqual(CLOUD_FALLOFF.map((f) => f.at));
        gradients[i].stops.forEach(([, color], k) => near(alphaOf(color), 0.075 * CLOUD_FALLOFF[k].strength, 1e-4));
        expect(alphaOf(gradients[i].stops[gradients[i].stops.length - 1][1])).toBe(0);
      });
      // The chain lies along the longer side: its discs are spread over more of the length than of the breadth.
      const xs = arcs.map((a) => a[0]);
      const ys = arcs.map((a) => a[1]);
      const spread = (v: number[]) => Math.max(...v) - Math.min(...v);
      expect(upright ? spread(ys) > spread(xs) : spread(xs) > spread(ys)).toBe(true);
    }
    // A cloud with no breadth to show draws nothing.
    gradients.length = 0;
    cloud(painter, { x: 0, y: 0 }, 0.4, 0.4, BLACK, 0.075);
    expect(gradients).toHaveLength(0);
  });

  it("has one patch of light after its shadows, and none of them is drawn as a stair of layers", () => {
    expect(CLOUD_SHADOWS).toBe(2);
    // The discs overlap, so that the shade of a cloud has no gap in it: the neighbours of the chain are nearer than the radius of the larger.
    for (let i = 1; i < CLOUD_PUFFS.length; i++) {
      const a = CLOUD_PUFFS[i - 1];
      const b = CLOUD_PUFFS[i];
      const apartBy = Math.hypot(b.x - a.x, b.y - a.y);
      expect(apartBy, `the discs ${i - 1} and ${i}`).toBeLessThan(Math.max(a.r, b.r));
    }
    // The falloff is the smooth step: it starts at 1, ends at 0, and does not rise.
    expect(CLOUD_FALLOFF[0]).toEqual({ at: 0, strength: 1 });
    expect(CLOUD_FALLOFF[CLOUD_FALLOFF.length - 1]).toEqual({ at: 1, strength: 0 });
    CLOUD_FALLOFF.forEach((f, i) => {
      if (i > 0) expect(f.strength).toBeLessThan(CLOUD_FALLOFF[i - 1].strength);
      const t = f.at;
      near(f.strength, 1 - t * t * (3 - 2 * t), 0.002);
    });
  });

  it("draws the pebbles and the tufts of the land at rest, the tufts upright, and swaying only while it is awake", () => {
    const life = new Life();
    const f = frameOf({ energy: 0 });
    life.begin({ ...f, now: 0, touch: null });
    const palette = sheetPalette("light");
    const draw = (e: number, phase: number) => {
      life.e = e;
      life.phase = phase;
      const recording = recordingPainter();
      texture(recording.painter, life, f.camera, palette, { r: 250, g: 240, b: 230, a: 1 });
      return recording.log.join("\n");
    };
    expect(draw(0, 0).length).toBeGreaterThan(0);
    expect(draw(0, 0)).toBe(draw(0, 25));
    expect(draw(1, 0)).not.toBe(draw(1, 1.7));
  });

  it("raises bubbles from the pool of a node that installs, and from no other", () => {
    const life = new Life();
    life.e = 1;
    life.phase = 2;
    const f = frameOf();
    const count = (n: MapNode) => {
      const recording = recordingPainter();
      bubbles(recording.painter, life, f.camera, recording.painter.cs, n);
      return recording.calls();
    };
    const java = f.map.nodes.find((n) => n.id === "plugin:java")!;
    expect(count({ ...java, state: "installing" })).toBeGreaterThan(3);
    expect(count({ ...java, state: "ready" })).toBe(0);
    expect(count({ ...f.map.nodes[0], kind: "project", state: "installing" })).toBe(0);
  });
});
