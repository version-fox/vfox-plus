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
import { Life, type LifeFrame } from "./atlas-life";
import { atlasCamera, PITCH } from "./atlas-model";
import type { MapNode } from "./scene";

// What the life of the map keeps of each node, which is what springs it has (atlas-life.ts: `Life.node`), is kept for the nodes that the
// map has: a node that the map has no more (a plugin that was removed, a project that went) is forgotten at the frame that finds it gone,
// where it would be kept as long as the page is open, and a map that changes all day grows by every node that it ever had.

const size = { w: 1000, h: 380 };
const node = (id: string, state = "ready"): MapNode => ({ id, layer: 2, kind: "plugin", state, x: 0, z: 0 }) as MapNode;

/** A frame of a map of the nodes, at `now`. */
function frameOf(ids: string[], now: number, extra: Partial<LifeFrame> = {}): LifeFrame {
  return {
    camera: atlasCamera(size, 0, PITCH),
    map: { nodes: ids.map((id) => node(id)), links: [] },
    now,
    energy: 1,
    phase: 3,
    reveal: 1,
    still: false,
    lit: "",
    lineage: new Set<string>(),
    fade: () => 0,
    crowded: false,
    touch: null,
    ...extra,
  };
}

/** The ids that the life of the map keeps a node for. */
const kept = (life: Life): string[] => [...(life as unknown as { nodes: Map<string, unknown> }).nodes.keys()].sort();

describe("the nodes that the life of the map keeps", () => {
  it("are those of the map, each made as it is first seen", () => {
    const life = new Life();
    life.begin(frameOf(["nodejs@22", "java@21", "~/shop"], 16));
    expect(kept(life)).toEqual(["java@21", "nodejs@22", "~/shop"]);
  });

  it("are forgotten once the map has not got them, and those that it has keep their springs", () => {
    const life = new Life();
    life.begin(frameOf(["nodejs@22", "java@21", "~/shop"], 16));
    const stays = life.node("nodejs@22");
    stays.pop.x = 0.8;
    life.begin(frameOf(["nodejs@22", "~/shop"], 32));
    expect(kept(life)).toEqual(["nodejs@22", "~/shop"]);
    // The node that stayed is the one that was kept, whose spring went on from where it was and was not made anew.
    expect(life.node("nodejs@22")).toBe(stays);
    expect(stays.pop.x).toBeGreaterThan(0);
    expect(stays.pop.x).toBeLessThan(0.8);
  });

  it("do not pile up in a map that changes by one node at a time, however long the page is open", () => {
    const life = new Life();
    let now = 0;
    for (let i = 0; i < 300; i++) {
      life.begin(frameOf([`plugin-${i}@1`, "stays@1"], (now += 16)));
      expect(kept(life).length, `frame ${i}`).toBeLessThanOrEqual(2);
    }
    expect(kept(life)).toEqual(["plugin-299@1", "stays@1"]);
  });

  it("are all dropped where the map is empty, and made again where it fills", () => {
    const life = new Life();
    life.begin(frameOf(["a", "b"], 16));
    life.begin(frameOf([], 32));
    expect(kept(life)).toEqual([]);
    life.begin(frameOf(["a"], 48));
    expect(kept(life)).toEqual(["a"]);
  });

  it("make no ring and no pop of a node that came back: it is a node that the map shows for the first time", () => {
    const life = new Life();
    life.begin(frameOf(["a", "b"], 16));
    life.begin(frameOf(["a"], 32));
    const rings = () => life.rings.filter((ring) => ring.live).length;
    const before = rings();
    life.begin(frameOf(["a", "b"], 48));
    expect(rings()).toBe(before);
    expect(life.node("b").pop.x).toBe(0);
    expect(life.node("b").state).toBe("ready");
  });

  it("keep the node of a state that changed, and ring it, as before", () => {
    const life = new Life();
    life.begin(frameOf(["a", "b"], 16));
    life.begin({ ...frameOf(["a", "b"], 32), map: { nodes: [node("a", "installing"), node("b")], links: [] } });
    expect(kept(life)).toEqual(["a", "b"]);
    expect(life.rings.some((ring) => ring.live)).toBe(true);
    expect(life.node("a").pop.x).toBeGreaterThan(0);
  });
});
