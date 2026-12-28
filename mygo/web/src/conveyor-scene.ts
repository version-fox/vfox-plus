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

// The scene of the conveyor that its parts draw in (mygo/ui/picture/conveyor.go and conveyor_parcel.go: prepare): the camera, the
// frame, the state that the conveyor keeps beside its clock and the numbers of the frame that the parts share. The parts are the
// room (conveyor-world.ts), the machines of the stations (conveyor-machines.ts), the parcel with its effects and signs
// (conveyor-parcel.ts) and the helper that watches it (conveyor-mascot.ts).

import { elapsed, SHAKE } from "./activity-model";
import type { Painting } from "./activity-paint";
import { alpha, BLACK, css, mix, shade, WHITE, type Color } from "./color";
import { binSlide, BELT_Y, BIN_Z, PARCEL, STATION_X, type ConveyorFrame, type Spread } from "./conveyor-model";
import { fract, impulse, roomFlicker, roomJolt, roomSwell, STAMP_HIT, STAMP_PERIOD, clamp } from "./conveyor-motion";
import { ease, put, stateOf, type ConveyorState, type Nums } from "./conveyor-state";
import { Gfx } from "./conveyor-gfx";
import type { Camera, Point } from "./camera";
import type { Rect } from "./paint";
import { SPRINGS } from "./spring";

/** A press of the pointer on the picture throws the parcel up, and the ring that it makes goes out and fades in `PRESS_TIME`. */
export const PRESS_HOP = 0.3;
export const PRESS_TIME = 0.9;

/** The floor of the world is at y = FLOOR_Y, and the wall behind the belt at z = WALL_Z. */
export const FLOOR_Y = -0.62;
export const WALL_Z = 2.5;

export class Scene extends Gfx {
  readonly f: ConveyorFrame;
  readonly st: ConveyorState;
  readonly n: Nums;
  /** The picture: its size, its texts and the colours and icons of its stages. */
  readonly size: { w: number; h: number };
  /** The rectangle of the picture, whose top left corner is the origin. */
  readonly r: Rect;
  /** The yaw of the camera as it is turned, and the one that it rests at. */
  readonly yaw: number;

  constructor(
    readonly s: Painting<ConveyorFrame>,
    cam: Camera,
    /** How the world is laid out for the width of the picture (conveyor-model.ts: spreadOf). */
    readonly lay: Spread,
  ) {
    super(s.p, cam, lay.yaw + s.f.yaw);
    this.f = s.f;
    this.size = s.size;
    this.r = { x: 0, y: 0, w: s.size.w, h: s.size.h };
    this.yaw = lay.yaw + s.f.yaw;
    this.st = stateOf(s.f.motions);
    this.n = this.st.n;
  }

  /** Where the pointer lives: the element of the picture, which the events of the pointer are told by. */
  watch(): void {
    this.st.watch(this.ctx.canvas?.parentElement);
  }

  /**
   * Makes the numbers of the frame, which the parts of the conveyor share: what the clock says, where the pointer is and what it
   * did, and the pose of the parcel.
   */
  prepare(): void {
    const { f, st, r } = this;
    const motions = f.motions;
    const now = f.now;
    const e = f.still ? 0 : f.energy;
    const n = Object.assign(this.n, {
      e,
      ph: f.phase,
      shown: f.parcel !== null && f.gone <= 0.98,
      hit: -1,
      stamp: -1,
      beam: -1,
      tPress: 1e3,
      since: 1e3,
      tEnded: 1e3,
      hop: 0,
      age: f.age,
      flash: 0,
      dip: 0,
      jolt: { x: 0, y: 0 },
    });
    if (f.since !== null) n.since = Math.max((now - f.since) / 1000, 0);
    if (f.ended !== null) n.tEnded = Math.max((now - f.ended) / 1000, 0);
    // The pointer: how near it is, and where it looks. The gaze goes to the pointer on a spring of its own, and follows it where it
    // is not over the picture, so that it does not have to come from far when it is. With less motion the pointer moves nothing:
    // the picture is the composition of its stage, whatever touches it.
    const held = st.look.over && !f.still;
    const look = st.look;
    const target: Point = look.set ? { x: r.x + look.x, y: r.y + look.y } : { x: r.x + r.w / 2, y: r.y + r.h / 2 };
    n.attn = ease(motions, st, "cv.attn", held ? 1 : 0, SPRINGS.defaultEffects, now);
    n.pres = ease(motions, st, "cv.pres", held && look.set ? 1 : 0, SPRINGS.defaultEffects, now);
    if (n.pres < 0.002) {
      put(motions, st, "cv.gazeX", target.x, now);
      put(motions, st, "cv.gazeY", target.y, now);
    }
    n.gaze = {
      x: ease(motions, st, "cv.gazeX", target.x, SPRINGS.defaultSpatial, now),
      y: ease(motions, st, "cv.gazeY", target.y, SPRINGS.defaultSpatial, now),
    };
    if (look.pressedAt !== null && !f.still) n.tPress = Math.max((now - look.pressedAt) / 1000, 0);
    n.drive = st.gears.turn(now, n.e, f.still);
    // The pose of the parcel. Where it is, f.x, is where it is at the distances of the composition: the room that is wider has the
    // places further apart, and the parcel, which goes from one to the next, goes as much further.
    n.x = f.x * this.lay.k;
    if (f.failed && !f.still) {
      const shaken = elapsed(now, f.ended);
      if (shaken < SHAKE) n.x += Math.sin((shaken / 1000) * 48) * 0.07 * (1 - shaken / SHAKE);
    }
    n.slide = binSlide(f);
    n.y = BELT_Y - 0.06 - 0.81 * n.slide;
    n.z = BIN_Z * n.slide;
    let lean = clamp((STATION_X[Math.min(f.station, 3)] - f.x) * -0.06, -0.12, 0.12);
    if (f.failed || f.done) lean = 0;
    // A mass that trails the parcel on a bouncy spring: the parcel leans away from where it goes and wobbles as it comes to rest. It does
    // so at the distances of the composition, whatever they are stretched to: a parcel that goes further goes as fast.
    const lag = ease(motions, st, "cv.lag", f.x, SPRINGS.fastSpatial, now);
    const at = n.x / this.lay.k;
    const jelly = clamp((lag - at) * 0.55, -0.2, 0.2);
    const stretch = Math.min(Math.abs(lag - at) * 0.34, 0.14);
    n.lean = clamp(lean + jelly, -0.24, 0.24);
    n.w = PARCEL.w * (1 + stretch);
    n.d = PARCEL.d * (1 - 0.3 * stretch);
    let sy = (1 - 0.84 * f.gone) * (1 - 0.6 * stretch);
    if (f.station === 2 && f.running) {
      const u = fract(n.ph / STAMP_PERIOD);
      n.stamp = u;
      if (u >= STAMP_HIT) n.hit = (u - STAMP_HIT) * STAMP_PERIOD;
      if (u < 0.4) n.beam = u / 0.4;
      if (n.e <= 0) {
        n.stamp = -1;
        n.hit = -1;
        n.beam = -1;
      }
    }
    // The press of the stamp squeezes it, and it springs back, a little taller, before it settles.
    if (n.hit >= 0) {
      const k = impulse(SPRINGS.defaultSpatial, n.hit);
      sy *= 1 - 0.16 * k;
      n.w *= 1 + 0.06 * k;
    }
    // A press of the pointer throws it up, and it squashes as it lands.
    if (n.tPress < 3) {
      const k = impulse(SPRINGS.fastSpatial, n.tPress);
      n.hop = PRESS_HOP * Math.max(k, 0);
      sy *= 1 + 0.1 * Math.min(k, 0);
    }
    n.h = PARCEL.h * sy;
    n.y += n.hop;
    n.cheer = f.tile;
    n.sad = f.errored;
    // The end of an installation changes the light of the room and shakes it, as far as the picture is awake: the light swells where a
    // version landed, and its lamps go out three times where one failed, as the room is jolted.
    if (!f.still && f.ended !== null) {
      if (f.done) {
        n.flash = roomSwell(n.tEnded - 0.04);
      } else if (f.failed) {
        n.dip = roomFlicker(n.tEnded);
        const [jx, jy] = roomJolt(n.tEnded);
        const amp = 6 + 4 * this.wide();
        n.jolt = { x: jx * amp, y: jy * amp };
      }
    }
  }

  /** How wide the picture is, from 0 at the width of a phone to 1 at that of a desktop window: what the larger things of the room (the confetti, the shake) grow with. */
  wide(): number {
    return clamp((this.r.w - 360) / 920, 0, 1);
  }

  /** The colour of the light of the room, which takes the mood of what happens in it: the green of a version that landed, the red of one that failed. */
  warm(): Color {
    const { f } = this;
    let c = mix(this.primaryFixed, WHITE, 0.25);
    c = mix(c, this.cs.tertiary, f.tile * 0.4);
    return mix(c, this.cs.error, f.errored * 0.4);
  }

  /** Where the wall meets the floor, under the middle of the belt. */
  horizon(): number {
    return this.cam.at(0.1, FLOOR_Y, WALL_Z).y;
  }

  /**
   * How far what is `k` units behind the belt has moved as the view turned from where it rests, and as the pointer leaned the view
   * towards itself.
   */
  parallax(k: number): number {
    const { n, r } = this;
    const turn = (this.sinY - Math.sin(this.lay.yaw)) * k * this.cam.scale;
    const lean = (-(n.gaze.x - (r.x + r.w / 2)) / r.w) * 14 * n.pres * k;
    return turn + lean;
  }

  /** Drives the point `at` away from the pointer, as far as the pointer is near and the picture is touched by it: by up to `push` where it is on it, within `reach` of it. */
  repel(at: Point, reach: number, push: number): Point {
    const { n } = this;
    if (n.pres < 0.001) return at;
    const dx = at.x - n.gaze.x;
    const dy = at.y - n.gaze.y;
    const d = Math.hypot(dx, dy);
    if (d >= reach || d < 0.001) return at;
    let k = 1 - d / reach;
    k *= (k * push * n.pres) / d;
    return { x: at.x + dx * k, y: at.y + dy * k };
  }

  /**
   * Fills `r` below `level` from its top, with a wave of the amplitude along its surface and a light edge on it, and a deeper
   * colour at the bottom.
   */
  liquid(r: Rect, level: number, amplitude: number, color: Color): void {
    const { ctx, n } = this;
    const light = mix(color, WHITE, 0.35);
    const deep = shade(color, 0.16);
    const surface = (u: number) => r.y + level + Math.sin(u * 0.09 + n.ph * 6) * amplitude;
    ctx.save();
    ctx.beginPath();
    ctx.moveTo(r.x, r.y + r.h);
    for (let u = 0; u < r.w + 2; u += 2) ctx.lineTo(r.x + Math.min(u, r.w), surface(Math.min(u, r.w)));
    ctx.lineTo(r.x + r.w, r.y + r.h);
    ctx.closePath();
    const gradient = ctx.createLinearGradient(0, r.y + level - amplitude, 0, r.y + r.h);
    gradient.addColorStop(0, css(color));
    gradient.addColorStop(1, css(mix(color, deep, 0.7)));
    ctx.fillStyle = gradient;
    ctx.fill();
    // The light edge on the surface of the wave.
    ctx.beginPath();
    for (let u = 0; u <= r.w; u += 2) {
      const x = r.x + u;
      if (u === 0) ctx.moveTo(x, surface(u));
      else ctx.lineTo(x, surface(u));
    }
    ctx.strokeStyle = css(alpha(light, 0.85));
    ctx.lineWidth = 2;
    ctx.lineJoin = "round";
    ctx.stroke();
    ctx.restore();
  }
}

export { BLACK, WHITE };
