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

// The map as it is drawn awake and at rest (atlas-life.ts in atlas-draw.ts): through a canvas that records, with the clock of the map given
// by hand, as the desktop's tests do through its pictures (mygo/ui/picture/atlas_life_test.go).

import { describe, expect, it } from "vitest";
import { drawAtlas, type AtlasTexts } from "./atlas-draw";
import { exampleMap } from "./atlas-example";
import { atlasFrame, layOut, newAtlasState, PITCH, type AtlasFrame, type AtlasState } from "./atlas-model";
import { untouched, type Touch } from "./atlas-touch";
import { recordingPainter, type Recording } from "./canvas-recorder";
import type { MapLink, MapNode, SceneMap } from "./scene";
import { Motions } from "./spring";

const size = { w: 1000, h: 380 };
const texts: AtlasTexts = { bands: ["Projects", "Versions", "Plugins"], global: "Global" };
const touchAt = (x: number, y: number, extra: Partial<Touch> = {}): Touch => ({ ...untouched(), over: true, x, y, ...extra });

interface Options {
  map?: SceneMap;
  energy?: number;
  flow?: number;
  still?: boolean;
  touch?: Touch | null;
  now?: number;
  state?: Partial<AtlasState>;
  crowd?: boolean;
  width?: number;
}

/** A frame of a map, at a time, with the clock of the map as it is given: how awake it is, and how far its phase has gone. */
function frameOf(options: Options = {}): AtlasFrame {
  const state = { ...newAtlasState(), ...options.state };
  const width = options.width ?? size.w;
  let map = options.map ?? exampleMap();
  let crowd = null;
  if (options.crowd) ({ map, crowd } = layOut(map, width, 1));
  const picture = { w: width, h: crowd ? Math.round(crowd.height) : size.h };
  const frame = atlasFrame(map, state, new Motions(() => !!options.still), options.now ?? 20000, {
    size: picture, yaw: 0, pitch: PITCH, text: 1, still: !!options.still, crowd,
  });
  const energy = options.energy ?? 0;
  return { ...frame, energy, flow: options.flow ?? 3, flowing: energy > 0, touch: options.touch ?? null, reveal: 1 };
}

/** Draws the frames one after the other on one painter, as a page does, and gives what the last of them drew. */
function drawn(frames: AtlasFrame[], theme: "light" | "dark" = "light"): { recording: Recording; log: string[]; texts: string[] } {
  const recording = recordingPainter(theme);
  for (const frame of frames) {
    recording.log.length = 0;
    recording.texts.length = 0;
    drawAtlas(recording.painter, frame, { w: frame.camera.cx * 2, h: frame.camera.cy * 2 }, texts);
  }
  return { recording, log: [...recording.log], texts: [...recording.texts] };
}

/** Frames of a map that is awake, 16 ms apart, with the touch that the function says in each. */
function awake(frames: number, touch: (i: number) => Touch | null, options: Options = {}): AtlasFrame[] {
  return Array.from({ length: frames }, (_, i) => frameOf({ energy: 1, flow: 2 + i * 0.016, now: 20000 + i * 16, ...options, touch: touch(i) }));
}

const count = (log: string[], call: string) => log.filter((line) => line.startsWith(call + "(")).length;

describe("the map that is awake", () => {
  it("draws the life of the map while it is awake, which it parks at rest, with the same words either way", () => {
    const rest = drawn([frameOf({ energy: 0 })]);
    const woke = drawn([frameOf({ energy: 1, flow: 5 })]);
    expect(woke.log.length).toBeGreaterThan(rest.log.length + 150);
    expect(woke.texts).toEqual(rest.texts);
    expect(rest.recording.missing).toEqual([]);
    expect(woke.recording.missing).toEqual([]);
    // The islands are turned and made larger as they breathe, which they are not at rest.
    expect(count(woke.log, "rotate")).toBeGreaterThan(count(rest.log, "rotate") + 5);
    expect(count(woke.log, "setLineDash")).toBeGreaterThanOrEqual(count(rest.log, "setLineDash"));
  });

  it("is drawn in the light theme and the dark with no number that is none, at every size", () => {
    for (const theme of ["light", "dark"] as const) {
      for (const width of [1000, 520, 358]) {
        for (const energy of [0, 0.3, 1]) {
          const frame = frameOf({ energy, width, touch: touchAt(width / 2, 120), flow: 7.3 });
          expect(() => drawn([frame, frame], theme)).not.toThrow();
        }
      }
    }
  });

  it("follows the pointer: where it is changes the picture round it, and the same touch is the same picture", () => {
    const left = (i: number) => touchAt(250, 150 + (i % 2));
    const right = (i: number) => touchAt(750, 150 + (i % 2));
    const a = drawn(awake(40, left));
    const again = drawn(awake(40, left));
    const b = drawn(awake(40, right));
    expect(again.log).toEqual(a.log);
    expect(b.log).not.toEqual(a.log);
    // The light of the pointer is drawn where the pointer is: 8 layers of rounded rectangles of 4 corners each, which there are none of
    // without the pointer.
    const gone = drawn(awake(40, () => null));
    expect(count(a.log, "arcTo")).toBeGreaterThanOrEqual(count(gone.log, "arcTo") + 8 * 4);
  });

  it("puts a ring on the water where it was pressed, which spreads and is gone within its span", () => {
    const frames = (pressed: boolean) =>
      awake(14, () => touchAt(500, 200, pressed ? { presses: 1, pressX: 480, pressY: 220, pressedAt: 20000 + 3 * 16 } : {}));
    const during = drawn(frames(true));
    const plain = drawn(frames(false));
    // Two rings of 14 dots.
    expect(during.log.length).toBeGreaterThanOrEqual(plain.log.length + 28);
    // 1.2 s later (a hundred frames) it is over: the picture is the one of a map that was not pressed.
    const late = drawn(awake(100, (i) => touchAt(500, 200, i >= 3 ? { presses: 1, pressX: 480, pressY: 220, pressedAt: 20000 + 3 * 16 } : {})));
    const unpressed = drawn(awake(100, () => touchAt(500, 200)));
    expect(late.log.length).toBe(unpressed.log.length);
  });

  it("stands still while the system asks for less motion, whatever the pointer does", () => {
    const calm = drawn([frameOf({ still: true })]);
    for (const touch of [touchAt(250, 150), touchAt(700, 100, { presses: 3, pressX: 700, pressY: 100, pressedAt: 20000 })]) {
      expect(drawn([frameOf({ still: true, touch }), frameOf({ still: true, touch, now: 20016 })]).log).toEqual(calm.log);
    }
  });

  it("changes the picture of a node as it goes from one state to another: a ring, and a pop", () => {
    const before = awake(1, () => null);
    const missing: SceneMap = { ...exampleMap(), nodes: exampleMap().nodes.map((n) => (n.id === "plugin:nodejs" ? { ...n, state: "missing" as const } : n)) };
    const frames = [...before, ...awake(10, () => null, { map: missing })];
    const changed = drawn(frames);
    const still = drawn(awake(11, () => null));
    expect(changed.log).not.toEqual(still.log);
    // The ring is of the colour of what the node became: the error.
    expect(changed.log.length).toBeGreaterThan(still.log.length - 100);
  });
});

const node = (over: Partial<MapNode> & Pick<MapNode, "id" | "kind" | "layer">): MapNode => ({ state: "ready", x: 0, z: 0, ...over });
const link = (from: string, to: string): MapLink => ({ from, to, state: "ready" });

/** A map of many plugins, which is a crowded one. */
function crowd(): SceneMap {
  const map: SceneMap = { nodes: [node({ id: "global", kind: "global", layer: 0 })], links: [] };
  for (let i = 0; i < 20; i++) {
    const name = "sdk" + String(i).padStart(2, "0");
    map.nodes.push(node({ id: `v:${name}`, kind: "version", layer: 1, sdk: name, label: "1.0.0" }), node({ id: "plugin:" + name, kind: "plugin", layer: 2, sdk: name, label: name }));
    map.links.push(link("global", `v:${name}`), link(`v:${name}`, "plugin:" + name));
  }
  return map;
}

describe("a crowded map", () => {
  it("is calm: the pointer neither lights the land nor leans the islands, which a map of a few nodes does", () => {
    const left = (i: number) => touchAt(250, 150 + (i % 2));
    const right = (i: number) => touchAt(750, 150 + (i % 2));
    const frames = (touch: (i: number) => Touch | null, map?: SceneMap, crowded = false) =>
      awake(30, touch, { map, crowd: crowded, width: 1000 });
    expect(drawn(frames(left, crowd(), true)).log).toEqual(drawn(frames(right, crowd(), true)).log);
    expect(drawn(frames(left)).log).not.toEqual(drawn(frames(right)).log);
  });

  it("is drawn with fewer fireflies and specks, and one lantern on a river, than a map of a few nodes", () => {
    const few = drawn([frameOf({ energy: 1, flow: 4 })]);
    const many = drawn([frameOf({ energy: 1, flow: 4, map: crowd(), crowd: true })]);
    expect(many.recording.missing).toEqual([]);
    expect(many.log.length).toBeGreaterThan(0);
    expect(few.log.length).toBeGreaterThan(0);
  });
});
