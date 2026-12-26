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

// What an orbit remembers between its frames (orbitSky of mygo/ui/picture/orbit_sky.go): where the pointer is and what it did, which the
// events of the canvas tell, the springs that follow it, and the story of the task (orbit-story.ts).

import type { Point } from "./camera";
import { FOLLOW, NEAR } from "./orbit-sky";
import { OrbitStory } from "./orbit-story";
import { step, type Spring } from "./spring";

export class OrbitSky {
  /** Where the pointer was last over the picture, in pixels from its top left corner, and whether it ever was. */
  x = 0;
  y = 0;
  set = false;
  over = false;
  down = false;
  /** Where the pointer's mass is, which follows the pointer on a spring, and how near the pointer is to the picture. */
  fx = 0;
  fy = 0;
  vx = 0;
  vy = 0;
  near = 0;
  nearV = 0;
  /** The time of the last frame, in milliseconds, and the seconds that the frame took, as the springs take them. */
  last: number | null = null;
  dt = 0;
  /** Whether the last frame saw the picture pressed, and when and where a press began; null before the first press. */
  pressed = false;
  pressedAt: number | null = null;
  pressX = 0;
  pressY = 0;
  /** What the bead of the task and the seat have done. */
  story = new OrbitStory();
  /** Whether a spring of the story or of the moons did not rest in the last frame. */
  moving = false;

  /**
   * Steps the sky to a frame at `now`: the mass of the pointer follows the pointer, how near it is follows whether it is over the
   * picture, and a press that begins is noted with where it was. Where nothing moves the mass is at the pointer, and what is near is as
   * near as it should be, at once.
   */
  begin(now: number, still: boolean, c: Point, size: { w: number; h: number }): void {
    this.dt = this.last === null ? 0 : Math.min(Math.max((now - this.last) / 1000, 0), 0.05);
    this.last = now;
    const tx = this.set ? Math.min(Math.max(this.x, 0), size.w) : c.x;
    const ty = this.set ? Math.min(Math.max(this.y, 0), size.h) : c.y;
    const target = this.over || this.down ? 1 : 0;
    if (still || this.dt === 0) {
      [this.fx, this.fy, this.vx, this.vy] = [tx, ty, 0, 0];
      [this.near, this.nearV] = [still ? 0 : target, 0];
    } else {
      [this.fx, this.vx] = follow(FOLLOW, this.fx, this.vx, tx, this.dt);
      [this.fy, this.vy] = follow(FOLLOW, this.fy, this.vy, ty, this.dt);
      [this.near, this.nearV] = follow(NEAR, this.near, this.nearV, target, this.dt);
    }
    if (this.down && !this.pressed && !still) [this.pressedAt, this.pressX, this.pressY] = [now, tx, ty];
    this.pressed = this.down;
    this.moving = false;
  }

  /** Has the events of a canvas tell the sky where the pointer is; nothing where there is no canvas, as in a test. */
  watch(canvas: unknown): void {
    const target = canvas as Partial<HTMLCanvasElement> | undefined;
    if (!target || typeof target.addEventListener !== "function" || typeof target.getBoundingClientRect !== "function") return;
    const at = (event: PointerEvent) => {
      const box = target.getBoundingClientRect!();
      [this.x, this.y, this.set] = [event.clientX - box.left, event.clientY - box.top, true];
    };
    target.addEventListener("pointermove", (event) => {
      at(event);
      this.over = true;
    });
    target.addEventListener("pointerenter", (event) => {
      at(event);
      this.over = true;
    });
    target.addEventListener("pointerleave", () => {
      this.over = false;
      this.down = false;
    });
    target.addEventListener("pointerdown", (event) => {
      at(event);
      [this.over, this.down] = [true, true];
    });
    for (const end of ["pointerup", "pointercancel"]) target.addEventListener(end, () => (this.down = false));
  }
}

/** A value that follows `target` on `spring` for `dt` seconds: [value, velocity], at rest on the target as the toolkit's are. */
function follow(spring: Spring, x: number, v: number, target: number, dt: number): [number, number] {
  const [dx, vel] = step(spring, x - target, v, dt);
  return Math.abs(dx) < 0.001 && Math.abs(vel) < 0.01 ? [target, 0] : [target + dx, vel];
}

const skies = new WeakMap<object, OrbitSky>();

/** The sky of the orbit that is drawn on a context: made at the first frame, and let go of with it. */
export function skyOf(ctx: object): OrbitSky {
  let sky = skies.get(ctx);
  if (!sky) {
    sky = new OrbitSky();
    sky.watch((ctx as { canvas?: unknown }).canvas);
    skies.set(ctx, sky);
  }
  return sky;
}
