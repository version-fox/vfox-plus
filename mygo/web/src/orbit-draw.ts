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

// The orbit (mygo/ui/picture/orbit.go, whose numbers these are): the picture of the family of the use, which switches the version of a
// plugin that is in use. The middle of the sky is the seat of the version in use, and the ring round it is where the other versions go,
// each a bead that carries nothing. The task is the bead that carries its plugin (its shape, its colours, its initial) and, in the caption
// under the ring, its version: it waits on the ring, goes round it while the task runs with a route of light to the seat, and when the
// task ends it trades places with what is in the seat, along two arcs, or does not (orbit-story.ts). The scope of the task, where it acts,
// reads in the sky when the bead has taken the seat: a wide ring round the whole picture for the user, a frame and a folder tab round the
// seat for one folder, and where the task has not made it so, as a dashed ghost.
//
// It draws what the parcel says and nothing else: its operation, plugin, version, status and scope, the tasks that wait and those that
// ended. It claims no progress and no stage, which vfox does not report: while the task runs the bead only goes round and gathers, and
// the route only marches.
//
// It is lit still when it rests, and moves while it is awake: the stars twinkle and drift at three depths, the clouds of light and the
// rings of the sky drift, the moons go round their rings, the beads of the ring sway, the seat breathes, and the pointer is a mass that
// draws the light, the stars and the moons to it. What happens once has a spring of its own (the trade of places, the bloom of the whole
// sky as a version comes in, the shake of a failure, the shock of a press). Everything that moves by itself moves by the energy and the
// phase of the clock, so that the orbit at rest is the same whatever touched it (orbit-sky.ts).

import type { Painting } from "./activity-paint";
import { clouds, dustRings, nebula, skyRings, stars } from "./orbit-air";
import { beads, route, satellites, track } from "./orbit-ring";
import { bloom, bloomSky, pressShock, scope, seat } from "./orbit-seat";
import { isDark } from "./orbit-sky";
import { skyOf } from "./orbit-state";
import { castOf, sinceOf } from "./orbit-story";
import { CHIP_END, CHIP_Y, LABEL_ROOM, orbitRing, place, stepMoons, type View } from "./orbit-view";
import { parcelTitle } from "./family";
import { statusLabel } from "./task-text";

export { orbitRing, skyOf };

/** What the orbit says of the task under the ring: its title, in the words of the tasks, and how it stands. */
export function orbitCaption(parcel: Parameters<typeof parcelTitle>[0]): string {
  const title = parcelTitle(parcel);
  const word = statusLabel(parcel.status);
  if (word === "") return title;
  return title === "" ? word : title + " · " + word;
}

/** Draws the orbit. */
export function drawOrbit(s: Painting): void {
  const { f, p, size } = s;
  const cs = p.cs;
  const bottom = (LABEL_ROOM + 14) * f.text;
  const { center, radius } = orbitRing(s);
  const sky = skyOf(p.ctx);
  sky.begin(f.now, f.still, center, size);
  const cast = castOf(f);
  const e = f.energy;
  const v: View = {
    s,
    p,
    cs,
    sky,
    story: sky.story,
    cast,
    r: { x: 0, y: 0, w: size.w, h: size.h },
    c: center,
    radius,
    u: radius / 108,
    e,
    ph: s.spin,
    w: e * sky.near,
    q: { x: sky.fx, y: sky.fy },
    bottom,
    dark: isDark(cs.surfaceContainerLow),
    since: 0,
    travel: 0,
    bRing: { x: 0, y: 0 },
    aRing: { x: 0, y: 0 },
    bAt: { x: 0, y: 0 },
    aAt: { x: 0, y: 0 },
    bSize: 0,
    aSize: 0,
    shake: 0,
  };
  sky.moving = v.story.step(sky.dt, cast, f.still, s.spin, f.now);
  v.since = sinceOf(f.now, v.story.endedAt);
  place(v);
  if (stepMoons(v, f.still)) sky.moving = true;

  nebula(v);
  bloomSky(v);
  clouds(v, 0);
  stars(v);
  dustRings(v, false);
  skyRings(v, false);
  track(v, false);
  satellites(v, s, false);
  scope(v);
  beads(v);
  route(v);
  seat(v);
  dustRings(v, true);
  skyRings(v, true);
  track(v, true);
  satellites(v, s, true);
  clouds(v, 1);
  bloom(v);
  pressShock(v);
  s.queued(size.w - CHIP_END, CHIP_Y);
  if (cast.has) s.text(orbitCaption(cast.parcel), center.x, size.h - bottom / 2 - 4, 12, 600, cs.onSurface, 0.5);
}
