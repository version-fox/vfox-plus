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

import { afterEach, describe, expect, it } from "vitest";
import { CROWD_SIZE, toolVersion } from "./atlas-crowd";
import {
  ARRIVAL, atlasCamera, atlasFrame, CAPTION, CROWD_PILL_ABOVE, labelRunes, layOut, move, nameAt, NODE_SIZE, newAtlasState, nodeAt, PILL_PADDING,
  pillAt, PITCH, place, RUNE_WIDTH, streams,
} from "./atlas-model";
import { WEB_TAIL } from "./awake";
import { shorten } from "./dom";
import { setLang } from "./i18n";
import { CROWD_RESTING, CROWD_WIDEST, see } from "./river";
import { crowded, merged, missedBy, nodeSays, type MapLink, type MapNode, type SceneMap } from "./scene";
import { Motions } from "./spring";

afterEach(() => setLang("en"));

const node = (over: Partial<MapNode> & Pick<MapNode, "id" | "kind" | "layer">): MapNode => ({ state: "ready", x: 0, z: 0, ...over });
const version = (sdk: string, label: string, state: MapNode["state"] = "ready") =>
  node({ id: `v:${sdk}${label}`, kind: "version", layer: 1, sdk, label, state });
const plugin = (sdk: string, state: MapNode["state"] = "ready") => node({ id: "plugin:" + sdk, kind: "plugin", layer: 2, sdk, label: sdk, state });
const link = (from: string, to: string, state: MapLink["state"] = "ready"): MapLink => ({ from, to, state });

/** A map of `count` plugins with a version of each in use by the global versions, and of `projects` projects. */
function tools(count: number, projects = 0): SceneMap {
  const map: SceneMap = { nodes: [node({ id: "global", kind: "global", layer: 0 })], links: [] };
  for (let i = 0; i < projects; i++) map.nodes.push(node({ id: "project:" + i, kind: "project", layer: 0, label: "p" + i }));
  for (let i = 0; i < count; i++) {
    const name = "sdk" + String(i).padStart(2, "0");
    map.nodes.push(version(name, "1.0.0-a-long-flavor"), plugin(name));
    map.links.push(link("global", `v:${name}1.0.0-a-long-flavor`), link(`v:${name}1.0.0-a-long-flavor`, "plugin:" + name));
  }
  return map;
}

describe("a crowded map", () => {
  it("is one with more than 12 in a band, or 8 on a narrow picture", () => {
    expect([crowded(tools(8, 6), false), crowded(tools(8, 6), true)]).toEqual([false, false]);
    expect([crowded(tools(9), false), crowded(tools(9), true)]).toEqual([false, true]);
    expect([crowded(tools(13), false), crowded(tools(2, 12), false), crowded(tools(2, 8), true)]).toEqual([true, true, true]);
  });

  it("merges the versions into their plugins, the one that asks for attention first", () => {
    const installing = { ...version("go", "1.28", "installing"), progress: 0.5 };
    const map: SceneMap = {
      nodes: [
        node({ id: "global", kind: "global", layer: 0 }),
        node({ id: "project:a", kind: "project", layer: 0, state: "missing" }),
        version("go", "1.27"),
        installing,
        version("java", "25"),
        version("java", "21"),
        version("java", "8", "missing"),
        version("ruby", "3", "missing"),
        plugin("go"),
        plugin("java"),
        plugin("ruby", "missing"),
        plugin("zig"),
      ],
      links: [
        link("global", "v:go1.27"),
        link("global", "v:java21"),
        link("project:a", "v:java25"),
        link("project:a", "v:java8", "missing"),
        link("project:a", "v:ruby3", "missing"),
        link("v:go1.28", "plugin:go", "installing"),
      ],
    };
    const result = merged(map);
    const shown = new Map(result.nodes.map((n) => [n.id, n]));
    expect(result.nodes.some((n) => n.kind === "version")).toBe(false);
    expect(shown.get("plugin:go")).toMatchObject({ state: "installing", progress: 0.5, inUse: [{ version: "1.28" }, { version: "1.27" }] });
    expect(shown.get("plugin:java")!.inUse!.map((use) => use.version)).toEqual(["8", "21", "25"]);
    expect(shown.get("plugin:java")!.state).toBe("missing");
    expect(shown.get("plugin:ruby")).toMatchObject({ state: "missing", inUse: [{ version: "3", state: "missing" }] });
    expect(shown.get("plugin:zig")).toMatchObject({ state: "ready", inUse: [] });
    expect(result.links).toEqual([
      link("global", "plugin:go"),
      link("global", "plugin:java"),
      link("project:a", "plugin:java", "missing"),
      link("project:a", "plugin:ruby", "missing"),
    ]);
    expect(missedBy(map, shown.get("plugin:java")!)?.id).toBe("project:a");
    expect(nodeSays(shown.get("plugin:java")!)).toBe("java 8, not installed, and 2 more in use");
    expect(toolVersion(shown.get("plugin:java")!, 12, shorten)).toBe("8 +2");
    expect(toolVersion(shown.get("plugin:java")!, Number.MAX_SAFE_INTEGER, shorten)).toBe("8 ✕ · 21 · 25");
    expect(toolVersion(shown.get("plugin:zig")!, 12, shorten)).toBe("");
  });

  it("stands every node apart, grows taller with its rows, and is walked by the arrows", () => {
    for (const width of [360, 700, 1072]) {
      const raw = tools(20, 5);
      const { map, crowd } = layOut(raw, width, 1);
      expect(crowd).not.toBeNull();
      const size = { w: width, h: Math.round(crowd!.height) };
      const camera = atlasCamera(size, 0, PITCH, crowd);
      const view = { camera, text: 1, global: "Global" };
      for (const n of map.nodes) {
        const at = place(camera, n);
        expect(at.x).toBeGreaterThan(20);
        expect(at.x).toBeLessThan(width - 20);
        expect(at.y).toBeGreaterThan(0);
        expect(at.y).toBeLessThan(size.h);
        expect(nodeAt(map, view, at.x, at.y)).toBe(n.id);
      }
      const reached = new Set<string>();
      for (let row = 0; row < 8; row++) {
        let selected = "global";
        for (let i = 0; i < 8; i++) selected = move(map, selected, "up", crowd);
        for (let i = 0; i < row; i++) selected = move(map, selected, "down", crowd);
        for (let i = 0; i < 30; i++) selected = move(map, selected, "left", crowd);
        for (let i = 0; i < 30; i++) {
          reached.add(selected);
          selected = move(map, selected, "right", crowd);
        }
      }
      expect(reached.size).toBe(map.nodes.length);
    }
  });

  // A font with a tall line, as those of Chinese text, reaches further below its middle: the descenders of the names
  // show above the pills.
  it("starts the pill of a plugin below the line of its name, also in a font with a tall line", () => {
    for (const text of [1, 1.3, 2]) {
      for (const line of [1.17, 1.45].map((height) => height * CAPTION * text)) {
        const at = { x: 100, y: 100 };
        const name = nameAt(at, text).y + line / 2;
        const pill = pillAt(at, text).y - line / 2 - CROWD_PILL_ABOVE;
        expect(pill, `text ${text}, a line of ${line} px`).toBeGreaterThanOrEqual(name);
      }
    }
  });

  // The shapes, names and pills as the map measures their text, a line of which is 1.17 times its size high.
  it("keeps the nodes of a map apart, also narrow, with large text and many projects", () => {
    const met: string[] = [];
    for (const width of [328, 379, 668, 1068]) {
      for (const text of [1, 1.15, 1.3]) {
        for (const projects of [5, 30]) {
          const { map, crowd } = layOut(tools(20, projects), width, text);
          const camera = atlasCamera({ w: width, h: Math.round(crowd!.height) }, 0, PITCH, crowd);
          const runes = labelRunes(map, camera, text, "Global");
          const line = 1.17 * CAPTION * text;
          const boxes = map.nodes.flatMap((n) => {
            const at = place(camera, n);
            const box = (x: number, y: number, w: number, h: number) => ({ id: n.id, left: x - w / 2, right: x + w / 2, top: y - h / 2, bottom: y + h / 2 });
            const name = Array.from(shorten(n.kind === "global" ? "Global" : n.label!, runes.get(n.id)!)).length * RUNE_WIDTH * text + 8;
            if (n.kind !== "plugin") return [box(at.x, at.y, NODE_SIZE, NODE_SIZE), box(at.x, at.y + NODE_SIZE * 0.62 + 8 * text, name, line)];
            const pill = Array.from(toolVersion(n, runes.get(n.id)!, shorten)).length * RUNE_WIDTH * text + PILL_PADDING;
            const under = nameAt(at, text);
            const lower = pillAt(at, text);
            return [box(at.x, at.y, CROWD_SIZE, CROWD_SIZE), box(under.x, under.y, name, line), box(lower.x, lower.y, pill, line + 2 * CROWD_PILL_ABOVE)];
          });
          boxes.forEach((a, i) => {
            for (const b of boxes.slice(i + 1)) {
              const across = Math.min(a.right, b.right) - Math.max(a.left, b.left);
              const down = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
              if (a.id !== b.id && across > 1 && down > 1) met.push(`${width} px, text ${text}, ${projects} projects: ${a.id} meets ${b.id}`);
            }
          });
        }
      }
    }
    expect(met).toEqual([]);
  });

  it("says the versions whole in its pills, also narrow, where it has fewer columns", () => {
    const map = tools(20, 5);
    for (const n of map.nodes) if (n.kind === "version") n.label = "10.0.100";
    for (const width of [328, 379, 448, 668, 1068]) {
      const { map: shown, crowd } = layOut(map, width, 1);
      const runes = labelRunes(shown, atlasCamera({ w: width, h: Math.round(crowd!.height) }, 0, PITCH, crowd), 1, "Global");
      const cut = shown.nodes.filter((n) => n.kind === "plugin" && toolVersion(n, runes.get(n.id)!, shorten) !== toolVersion(n, 16, shorten));
      expect(cut.map((n) => n.id), `${width} px`).toEqual([]);
    }
  });

  it("is held awake while the pointer is over it, wherever it points, and goes on for the tail of the clock, as any map does", () => {
    const { map, crowd } = layOut(tools(20, 2), 1072, 1);
    const state = { ...newAtlasState(), selected: "global" };
    const size = { w: 1072, h: Math.round(crowd!.height) };
    const frame = (now: number) =>
      atlasFrame(map, state, new Motions(), now, { size, yaw: 0, pitch: PITCH, text: 1, still: false, crowd });
    expect(frame(0).flowing).toBe(true);
    // The entrance and the tail that follows it are over: it rests.
    expect(frame(ARRIVAL + WEB_TAIL + 2000).flowing).toBe(false);
    // The pointer that is over it holds it, on a node or on none, whole, however long: the light of the pointer and the lean of the
    // islands that it draws (a canvas is drawn by the graphics card) follow it, and its rivers that rest have no current until a node is lit.
    state.over = true;
    expect(frame(30040).flowing).toBe(true);
    expect(frame(34000).energy).toBeGreaterThan(0.99);
    state.hovered = "plugin:sdk00";
    expect(frame(34040).flowing).toBe(true);
    // It leaves: the water goes on for the tail, as that of any map, easing down, and rests at its end.
    Object.assign(state, { over: false, hovered: "" });
    expect(frame(34080).flowing).toBe(true);
    expect(frame(34400).flowing).toBe(true);
    const eased = frame(34400 + WEB_TAIL / 2);
    expect(eased.flowing).toBe(true);
    expect(eased.energy).toBeGreaterThan(0);
    expect(eased.energy).toBeLessThan(0.9);
    expect(frame(34400 + WEB_TAIL + 2000).flowing).toBe(false);
    // The keyboard lights a node, and the pointer over the map is then on what is lit.
    Object.assign(state, { over: true, focusVisible: true });
    expect(frame(50000).flowing).toBe(true);
  });

  it("wakes for the tail of the clock as a key, the wheel or a change of the map touch it, as any map does", () => {
    const { map, crowd } = layOut(tools(20, 2), 1072, 1);
    const state = { ...newAtlasState(), selected: "global" };
    const size = { w: 1072, h: Math.round(crowd!.height) };
    const frame = (now: number) =>
      atlasFrame(map, state, new Motions(), now, { size, yaw: 0, pitch: PITCH, text: 1, still: false, crowd });
    expect(frame(0).flowing).toBe(true);
    expect(frame(ARRIVAL + WEB_TAIL + 2000).flowing).toBe(false);
    // The poke that the element gives it (atlas.ts) holds the energy whole for a moment, and the tail is long.
    state.wake.poke("key", 30000);
    expect(frame(30040).flowing).toBe(true);
    expect(frame(30040).energy).toBeGreaterThan(0.5);
    expect(frame(30000 + WEB_TAIL / 2).flowing).toBe(true);
    expect(frame(30000 + WEB_TAIL + 2000).flowing).toBe(false);
  });

  it("rests its rivers as thin lines, and lets the others be a little wider, but far from the size of a node", () => {
    for (const width of [358, 700, 1072, 2400]) {
      const { map, crowd } = layOut(tools(20, 2), width, 1);
      const camera = atlasCamera({ w: width, h: Math.round(crowd!.height) }, 0, PITCH, crowd);
      const looks = new Map(map.nodes.map((n) => [n.id, { grow: 0, fade: 0 }]));
      const lit = { lit: "plugin:sdk00", lineage: new Set(["plugin:sdk00", "global"]) };
      for (const frame of [{ lit: "", lineage: new Set<string>() }, lit]) {
        const rivers = streams({ map, camera, ...frame, looks, reveal: 1 });
        for (const river of rivers) {
          const widest = Math.max(...see(river.channel, camera).steps.map((place) => 2 * place.half));
          const limit = river.quiet ? CROWD_RESTING : CROWD_WIDEST;
          expect(river.channel.widest).toBe(limit);
          expect(widest, `${width} px`).toBeLessThanOrEqual(limit);
          expect(widest, `${width} px`).toBeLessThan(CROWD_SIZE * 0.45);
        }
      }
    }
  });

  it("rests its rivers narrow and pale until what they join is lit", () => {
    const { map, crowd } = layOut(tools(20, 2), 1072, 1);
    const camera = atlasCamera({ w: 1072, h: Math.round(crowd!.height) }, 0, PITCH, crowd);
    const looks = new Map(map.nodes.map((n) => [n.id, { grow: 0, fade: 0 }]));
    const resting = streams({ map, camera, lit: "", lineage: new Set(), looks, reveal: 1 });
    expect(resting.every((stream) => stream.quiet)).toBe(true);
    const lit = streams({ map, camera, lit: "plugin:sdk00", lineage: new Set(["plugin:sdk00", "global"]), looks, reveal: 1 });
    expect(lit.filter((stream) => !stream.quiet).map((stream) => stream.link.to)).toEqual(["plugin:sdk00"]);
  });
});
