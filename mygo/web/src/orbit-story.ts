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

// The story of the orbit (mygo/ui/picture/orbit_story.go): the version in use is switched (docs/en/dev/design-system.md#the-orbit). The
// middle of the sky is the seat of the version in use, and the ring round it is where the other versions go; the task is a bead, which
// carries the plugin that it acts on, and a use makes it take the seat while an unuse has it give the seat up. The seat is taken and given
// up by a trade: the bead crosses from the ring to the middle along one arc while what is in the middle steps out to the ring along the
// other. All of it is what the parcel says (its operation, plugin, version, scope and status) and nothing more: while the task runs the
// bead orbits and gathers itself, with nothing to say how far it has come, and when the task ends it crosses, or does not.

import type { ActivityFrame } from "./activity-model";
import { CROSS, GATHER, HOME, MOONS, OrbitSpring, REACH } from "./orbit-sky";
import type { Parcel } from "./scene";

/** Where the version in use is switched: nowhere that is known, for the user, or for one folder. */
export const SCOPE = { none: 0, global: 1, project: 2 } as const;

/** What a parcel that is no parcel says, where the picture has no task. */
const NOBODY: Parcel = { task: 0, environment: "", sdk: "", version: "", status: "queued" };

/**
 * Who is in the picture: the task that it is about, which is the one that runs or ended last, or else the first that waits, and the
 * tasks that wait besides it. A parcel of an operation that is no unuse is a use, which the picture is of.
 */
export interface Cast {
  /** `has` says that a task is what the picture shows; `waiting` that it has not begun (the first that waits is shown). */
  has: boolean;
  waiting: boolean;
  parcel: Parcel;
  /** The task gives the seat up, and else it takes it. */
  unuse: boolean;
  scope: number;
  /** How the task stands (a task that waits is none of them). */
  running: boolean;
  done: boolean;
  failed: boolean;
  cancelled: boolean;
  /** The bead is where the version in use is, in the middle, after the task as far as it has come: a use that succeeded, and an unuse that has not. */
  seated: boolean;
  /** The tasks of the family that wait besides the one that is shown, and those that ended before it. */
  others: readonly Parcel[];
  echoes: readonly Parcel[];
}

/** The cast of the picture of a frame. */
export function castOf(f: Pick<ActivityFrame, "parcel" | "pipeline">): Cast {
  const pipeline = f.pipeline;
  const c: Cast = {
    has: false,
    waiting: false,
    parcel: NOBODY,
    unuse: false,
    scope: SCOPE.none,
    running: false,
    done: false,
    failed: false,
    cancelled: false,
    seated: false,
    others: pipeline.queue,
    echoes: [],
  };
  if (f.parcel) {
    c.has = true;
    c.parcel = f.parcel;
    // The tasks that ended before the shown one: all that ended where one runs, and those after the first where that is the one that
    // ended last.
    c.echoes = pipeline.ended;
    if (!pipeline.current && c.echoes.length > 0) c.echoes = c.echoes.slice(1);
  } else if (pipeline.queue.length > 0) {
    c.has = true;
    c.waiting = true;
    c.parcel = pipeline.queue[0];
    c.others = pipeline.queue.slice(1);
  } else {
    return c;
  }
  c.unuse = c.parcel.operation === "unuse";
  if (c.parcel.scope === "global") c.scope = SCOPE.global;
  else if (c.parcel.scope === "project") c.scope = SCOPE.project;
  if (!c.waiting) {
    c.running = c.parcel.status === "running";
    c.done = c.parcel.status === "succeeded";
    c.failed = c.parcel.status === "failed";
    c.cancelled = c.parcel.status === "cancelled";
  }
  c.seated = c.done !== c.unuse;
  return c;
}

/** The speed that the bead goes round the ring at while its task runs, in radians for each second of the phase of the clock. */
export const SPEED = 1.1;

/** Puts an angle into (-π, π]. */
export function wrap(a: number): number {
  a = (a + Math.PI) % (2 * Math.PI);
  if (a <= 0) a += 2 * Math.PI;
  return a - Math.PI;
}

/**
 * What the bead of the task and the seat have done: where the trade of places has come, how far the bead has gathered itself and how far
 * round the ring it has gone, how far the scope has come in the sky, and the moons that the pointer and a version coming in set going.
 * Every one is on a spring, so that a task that changes while the picture moves is followed from where it was.
 */
export class OrbitStory {
  /** The story has followed a frame; `task`, `sdk` and `status` are what it followed, and `endedAt` when it saw the task end (null for an end that it was not there to see, whose motion is over). */
  seen = false;
  task = 0;
  sdk = "";
  status = "";
  endedAt: number | null = null;
  /** The plugin of the bead before the one of this task, and when another task took its place, which the colours and the swell of the middle go over. */
  from = "";
  changed: number | null = null;
  /**
   * The trade of places, from 0, the bead on the ring and the seat in the middle, to 1, the bead in the middle and the seat out on the
   * ring, and how far the scope has come into the sky, which follows it a little late; how far the bead has gathered itself, and how far
   * round the ring it has gone from its port, in radians.
   */
  travel = new OrbitSpring();
  scope = new OrbitSpring();
  gather = new OrbitSpring();
  off = new OrbitSpring();
  /** The phase of the clock at the last frame, which the bead goes round the ring by while the task runs. */
  phase = 0;
  /** How far each moon is from the place it rests at, in radians along its ring; and the end that they were sent off by. */
  moons: OrbitSpring[] = MOONS.map(() => new OrbitSpring());
  kicked: number | null = null;

  /**
   * Follows the frame at `now`: what the task says moves the springs of the story towards where it puts them, with the `dt` seconds that
   * the frame took, and the phase `ph` of the clock, `still` stopping all of it where motion is less. Says whether one of them has not
   * come to rest.
   */
  step(dt: number, c: Cast, still: boolean, ph: number, now: number): boolean {
    const target = (cast: Cast) => (cast.has && cast.seated ? 1 : 0);
    // Where the story starts, which a task that is new to the picture goes to at once: the trade is the other way round before the task
    // ends (a use has not made the bead take the seat, an unuse has it).
    const before = (cast: Cast) => (cast.has && cast.unuse ? 1 : 0);
    const arrive = (cast: Cast) => {
      this.travel.jump(before(cast));
      this.scope.jump(before(cast));
      this.gather.jump(0);
      this.off.jump(0);
    };
    const settle = (cast: Cast) => {
      this.travel.jump(target(cast));
      this.scope.jump(target(cast));
      this.gather.jump(cast.running ? 1 : 0);
      this.off.jump(0);
    };
    const status = c.has ? c.parcel.status : "";
    const ended = c.has && !c.waiting && !c.running;
    if (!this.seen) {
      // The first frame is the picture as it is: nothing that already happened is played again.
      this.seen = true;
      [this.task, this.sdk, this.status, this.phase] = [c.parcel.task, c.parcel.sdk, status, ph];
      settle(c);
      return false;
    }
    if (c.has && c.parcel.task !== this.task) {
      // Another task took the place of the one that the picture followed: it starts where its story starts, and a task that is already
      // over when it is first seen plays its end from there, as a task that ended in front of the picture does.
      [this.from, this.sdk, this.task, this.changed] = [this.sdk, c.parcel.sdk, c.parcel.task, now];
      this.status = status;
      this.endedAt = null;
      if (ended && !still) {
        arrive(c);
        this.endedAt = now;
      } else {
        settle(c);
      }
    } else if (c.has && status !== this.status) {
      if (ended && !still) this.endedAt = now;
      this.status = status;
    }
    if (still) {
      settle(c);
      this.phase = ph;
      return false;
    }
    let rests = true;
    rests = this.travel.step(CROSS, target(c), dt) && rests;
    rests = this.scope.step(REACH, target(c), dt) && rests;
    rests = this.gather.step(GATHER, c.running ? 1 : 0, dt) && rests;
    // The bead goes round the ring while the task runs, and goes home along it, on a spring, when it does not.
    if (c.running) {
      this.off.x = wrap(this.off.x + SPEED * (ph - this.phase));
      if (dt > 0) this.off.v = (SPEED * (ph - this.phase)) / dt;
      rests = false;
    } else {
      rests = this.off.step(HOME, 0, dt) && rests;
    }
    this.phase = ph;
    return !rests;
  }
}

/**
 * Where a moon is drawn to by the pointer: along its ring towards the angle of the pointer's mass, as far as it is near and the picture
 * awake (`weight`), at the most a half of 0.7 radians, and nowhere without it.
 */
export function moonTarget(angle: number, towards: number, weight: number): number {
  if (weight <= 0) return 0;
  return Math.min(Math.max(wrap(towards - angle), -0.7), 0.7) * 0.5 * Math.min(weight, 1);
}

/** How long ago the task ended, in seconds, and a long time where it did before the picture saw anything. */
export function sinceOf(now: number, at: number | null): number {
  return at === null ? 3600 : Math.max((now - at) / 1000, 0);
}
