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

// The drawing of the conveyor of the installations, the same as the desktop's (mygo/ui/picture/conveyor.go): a room with a belt,
// four stations, a shelf and a bin, a parcel with the version that installs, and a helper that watches it. The picture is awake on
// touch: it is drawn in full detail while it is touched, and at rest it is the same composition with nothing moving. The parts are
// in conveyor-world.ts (the room and the belt), conveyor-machines.ts (the stations), conveyor-shelf.ts (the queue, the bin and the
// shelf), conveyor-parcel.ts (the parcel, its signs and effects) and conveyor-mascot.ts (the helper).

import type { Painting } from "./activity-paint";
import { conveyorView, type ConveyorFrame } from "./conveyor-model";
import { gantryShadows, stations } from "./conveyor-machines";
import { mascot } from "./conveyor-mascot";
import { badges, cubes, effects, name, parcel, touchLight } from "./conveyor-parcel";
import { crates, tape } from "./conveyor-room";
import { Scene } from "./conveyor-scene";
import { bin, pinnedQueue, queue } from "./conveyor-shelf";
import { backdrop, belt, floorDetails } from "./conveyor-world";

/** Draws the conveyor. */
export function drawConveyor(s: Painting<ConveyorFrame>): void {
  const { cam, lay } = conveyorView(s.f, s.size);
  const scene = new Scene(s, cam, lay);
  // The events of the pointer over the picture tell it where the pointer is, which the helper looks at and what is near it leans to.
  scene.watch();
  scene.prepare();
  // A room that is jolted (a station jammed) moves as a whole: what is in it and the walls with it.
  cam.cx += scene.n.jolt.x;
  cam.cy += scene.n.jolt.y;
  backdrop(scene);
  floorDetails(scene);
  tape(scene);
  crates(scene);
  gantryShadows(scene);
  queue(scene);
  belt(scene);
  stations(scene);
  bin(scene, false);
  parcel(scene);
  bin(scene, true);
  cubes(scene);
  mascot(scene);
  effects(scene);
  name(scene);
  badges(scene);
  pinnedQueue(scene);
  touchLight(scene);
}

// The pieces of the confetti of a task are the same in every frame (see seeded), and are kept where the confetti is drawn.
export { confettiPieces } from "./conveyor-end";
