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

// What the conveyor draws with, the same as the desktop's (mygo/ui/picture/conveyor_gfx.go): the soft solids of the camera, with the
// materials of the scene on them (a face fades from light to dark as paper, brushed metal and glaze do), and the soft shadows of
// what stands on the floor, which are nested shapes. A canvas has no mask to spare, so what the desktop does in pieces to spare
// its atlas is here a path, a gradient or a shadow, and means the same.

import { type Camera, hull, type Point } from "./camera";
import { alpha, BLACK, css, mix, shade, type Color, type Palette, WHITE } from "./color";
import type { Painter, Rect } from "./paint";
import type { Cubic } from "./shapes";

/** How much a face is a material: how much lighter its top is than its colour and how much darker its bottom is, from 0 to 1. */
export interface Gloss {
  up: number;
  down: number;
}

/** A box of the world with the material of its faces: the faces of a solid are flat, those of a slab fade. */
export interface Slab {
  x: number;
  y: number;
  z: number;
  w: number;
  h: number;
  d: number;
  color: Color;
  /** The radius of its corners, at a scale of 60. */
  radius: number;
  /** Shears the top along x, as what starts and stops leans. */
  lean?: number;
  /** Leaves the top out. */
  open?: boolean;
  /** Fades the faces that stand, and the face that lies. */
  front?: Gloss;
  top?: Gloss;
}

const NONE: Gloss = { up: 0, down: 0 };

/** Whether the colours of a palette are those of a dark theme: the surface is dark. */
export function isDark(cs: Palette): boolean {
  const { r, g, b } = cs.surface;
  return 0.299 * r + 0.587 * g + 0.114 * b < 128;
}

/** The point between two points, `t` of the way from `a` to `b`. */
export const between = (a: Point, b: Point, t: number): Point => ({ x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t });

/** The drawing of the conveyor: a camera that looks at its world, and what is drawn in it. */
export class Gfx {
  readonly ctx: CanvasRenderingContext2D;
  readonly cs: Palette;
  readonly dark: boolean;
  /** The sine and cosine of the yaw of the camera, as it is turned. */
  readonly sinY: number;
  readonly cosY: number;

  constructor(
    readonly p: Painter,
    readonly cam: Camera,
    yaw: number,
  ) {
    this.ctx = p.ctx;
    this.cs = p.cs;
    this.dark = isDark(p.cs);
    this.sinY = Math.sin(yaw);
    this.cosY = Math.cos(yaw);
  }

  at(x: number, y: number, z: number): Point {
    return this.cam.at(x, y, z);
  }

  /** The x of the world that is at `x` on the screen, in the plane `z`. */
  worldX(x: number, z: number): number {
    return ((x - this.cam.cx) / this.cam.scale - z * this.sinY) / this.cosY;
  }

  /**
   * The role primary-fixed, which the palette of the page does not read (color.ts has its dim and its on-colour): one tone lighter than
   * the dim one, which is a little over half of the way from it to white in the tonal palettes of Material 3.
   */
  get primaryFixed(): Color {
    return mix(this.cs.primaryFixedDim, WHITE, 0.52);
  }

  /** Fills the polygon of `pts`, its corners rounded by `r`. */
  poly(color: Color, r: number, pts: readonly Point[]): void {
    this.p.fillPolygon(color, r, ...pts);
  }

  /** Fills the polygon of `pts` with a colour that fades from the top of its bounds to the bottom of them. */
  polyFade(top: Color, bottom: Color, r: number, pts: readonly Point[]): void {
    if ((top.a <= 0 && bottom.a <= 0) || pts.length < 3) return;
    const ys = pts.map((q) => q.y);
    const low = Math.min(...ys);
    const high = Math.max(...ys);
    if (high - low < 0.01) {
      this.p.fillPolygon(mix(top, bottom, 0.5), r, ...pts);
      return;
    }
    const gradient = this.ctx.createLinearGradient(0, low, 0, high);
    gradient.addColorStop(0, css(top));
    gradient.addColorStop(1, css(bottom));
    this.p.roundedPolygonPath(pts, r);
    this.ctx.fillStyle = gradient;
    this.ctx.fill();
  }

  /** The parallelogram that has a corner at `a`, a side to `b` and a side to `d`. */
  static quad(a: Point, b: Point, d: Point): Point[] {
    return [a, b, { x: b.x + d.x - a.x, y: b.y + d.y - a.y }, d];
  }

  /** Fills the face of a solid whose corners are `a`, `b` and `d`, and `c`, which follows from them. */
  face(color: Color, r: number, a: Point, b: Point, d: Point): void {
    this.p.fillPolygon(color, r, ...Gfx.quad(a, b, d));
  }

  /** `face` in a colour that fades from the side ad of the face to the side bc, which is top to bottom where the face stands. */
  faceFade(top: Color, bottom: Color, r: number, a: Point, b: Point, d: Point): void {
    if (top.a <= 0 && bottom.a <= 0) return;
    // A face that is narrow takes no gradient: it shows none.
    if (Math.hypot(d.x - a.x, d.y - a.y) < 14) {
      this.face(mix(top, bottom, 0.5), r, a, b, d);
      return;
    }
    const gradient = this.ctx.createLinearGradient(a.x, a.y, d.x, d.y);
    gradient.addColorStop(0, css(top));
    gradient.addColorStop(1, css(bottom));
    this.p.roundedPolygonPath(Gfx.quad(a, b, d), r);
    this.ctx.fillStyle = gradient;
    this.ctx.fill();
  }

  /** A straight line of width `w` from `a` to `b`, with round ends. */
  line(a: Point, b: Point, w: number, color: Color): void {
    if (color.a <= 0 || (a.x === b.x && a.y === b.y)) return;
    this.p.bar(a, b, w, color);
  }

  /** A line of width `w` from `a` to `b` with square ends. */
  bar(a: Point, b: Point, w: number, color: Color): void {
    if (color.a <= 0 || (a.x === b.x && a.y === b.y)) return;
    const ctx = this.ctx;
    ctx.save();
    ctx.beginPath();
    ctx.moveTo(a.x, a.y);
    ctx.lineTo(b.x, b.y);
    ctx.strokeStyle = css(color);
    ctx.lineWidth = w;
    ctx.lineCap = "butt";
    ctx.stroke();
    ctx.restore();
  }

  /** The polyline of `pts` in width `w`, with joints that are round. */
  stroke(pts: readonly Point[], w: number, color: Color): void {
    if (color.a <= 0 || pts.length < 2) return;
    const ctx = this.ctx;
    ctx.save();
    ctx.beginPath();
    ctx.moveTo(pts[0].x, pts[0].y);
    for (let i = 1; i < pts.length; i++) ctx.lineTo(pts[i].x, pts[i].y);
    ctx.strokeStyle = css(color);
    ctx.lineWidth = w;
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
    ctx.stroke();
    ctx.restore();
  }

  /** Fills the rectangle `box` turned by `angle` radians about its middle, its corners rounded by `radius`. */
  rotFill(box: Rect, angle: number, radius: number, color: Color): void {
    if (color.a <= 0 || box.w <= 0 || box.h <= 0) return;
    const ctx = this.ctx;
    ctx.save();
    ctx.translate(box.x + box.w / 2, box.y + box.h / 2);
    ctx.rotate(angle);
    this.p.fill({ x: -box.w / 2, y: -box.h / 2, w: box.w, h: box.h }, color, radius);
    ctx.restore();
  }

  /** The parallelogram that has a corner at `o` and the sides `u` and `v` from there, its corners rounded by `r`. */
  parallelogram(color: Color, r: number, o: Point, u: Point, v: Point): void {
    this.face(color, r, o, { x: o.x + u.x, y: o.y + u.y }, { x: o.x + v.x, y: o.y + v.y });
  }

  /** A box of the world, softly. */
  box(b: Slab): void {
    this.slab(b);
  }

  /**
   * A box of the world, as `Painter.solid` draws it, with the material of its faces: its outline, and the faces that the viewer
   * sees, each in a shade of its colour, which fades where the slab has a gloss.
   */
  slab(b: Slab): void {
    const cam = this.cam;
    const xs = [b.x - b.w / 2, b.x + b.w / 2];
    const ys = [b.y, b.y + b.h];
    const zs = [b.z - b.d / 2, b.z + b.d / 2];
    const lean = b.lean ?? 0;
    const q = (i: number, j: number, k: number) => cam.at(xs[i] + (j === 1 ? lean : 0), ys[j], zs[k]);
    const all: Point[] = [];
    for (const i of [0, 1]) for (const j of [0, 1]) for (const k of [0, 1]) all.push(q(i, j, k));
    const radius = (b.radius * cam.scale) / 60;
    const front = b.front ?? NONE;
    const top = b.top ?? NONE;
    // A box that is thin shows little of its faces: its outline in the colour of its front, and the light on its top.
    if (Math.min(b.h, b.d, b.w) * cam.scale < 12) {
      this.p.fillPolygon(shade(b.color, 0.06), radius, ...hull(all));
      if (cam.sees(0, 1, 0) && !b.open) this.face(shade(b.color, -0.16 - top.up), radius * 0.7, q(0, 1, 1), q(1, 1, 1), q(0, 1, 0));
      return;
    }
    this.p.fillPolygon(shade(b.color, 0.2), radius, ...hull(all));
    const faces: [number, number, number, Point, Point, Point, number][] = [
      [0, 0, -1, q(0, 1, 0), q(1, 1, 0), q(0, 0, 0), 0],
      [0, 0, 1, q(1, 1, 1), q(0, 1, 1), q(1, 0, 1), 0],
      [-1, 0, 0, q(0, 1, 1), q(0, 1, 0), q(0, 0, 1), 0.14],
      [1, 0, 0, q(1, 1, 0), q(1, 1, 1), q(1, 0, 0), 0.14],
      [0, 1, 0, q(0, 1, 1), q(1, 1, 1), q(0, 1, 0), -0.22],
    ];
    for (const [nx, ny, nz, a, c, d, k] of faces) {
      if ((ny === 1 && b.open) || !cam.sees(nx, ny, nz)) continue;
      const look = ny === 1 ? top : front;
      const base = shade(b.color, k);
      if (look.up === 0 && look.down === 0) this.face(base, radius * 0.7, a, c, d);
      else this.faceFade(shade(base, -look.up), shade(base, look.down), radius * 0.7, a, c, d);
    }
  }

  /**
   * A box that stands upright, such as a post or a leg, in three fills: its outline as a rounded rectangle, a line of light along its
   * left and a shade over the side that the view shows. It is `slab` for a box whose faces are too narrow to show more.
   */
  column(b: Slab): void {
    const cam = this.cam;
    const xs = [b.x - b.w / 2, b.x + b.w / 2];
    const zs = [b.z - b.d / 2, b.z + b.d / 2];
    let left = Infinity;
    let right = -Infinity;
    let bottom = -Infinity;
    let top = Infinity;
    for (const x of xs) {
      for (const z of zs) {
        const low = cam.at(x, b.y, z);
        const high = cam.at(x, b.y + b.h, z);
        left = Math.min(left, low.x);
        right = Math.max(right, low.x);
        bottom = Math.max(bottom, low.y);
        top = Math.min(top, high.y);
      }
    }
    const r = { x: left, y: top, w: right - left, h: bottom - top };
    const radius = Math.min((b.radius * cam.scale) / 60, r.w / 2);
    this.p.fill(r, b.color, radius);
    const front = b.front ?? NONE;
    if (front.up === 0 && front.down === 0) return;
    // The side that the view shows, which is the left or the right face, takes the shade.
    const frontLeft = cam.at(xs[0], b.y, zs[0]).x;
    const frontRight = cam.at(xs[1], b.y, zs[0]).x;
    const inset = radius * 0.6;
    if (frontRight - frontLeft < r.w) {
      // The front face is narrower than the box: the rest is the side.
      const side = this.sinY < 0 ? { x: left, y: top + inset, w: frontLeft - left, h: r.h - 2 * inset } : { x: frontRight, y: top + inset, w: right - frontRight, h: r.h - 2 * inset };
      this.p.fill(side, alpha(BLACK, 0.2 * front.down * 2), 0);
    }
    this.p.fill({ x: frontLeft + 1, y: top + inset, w: Math.min(1.6, r.w / 4), h: r.h - 2 * inset }, alpha(WHITE, 0.5 * front.up * 2), 0);
  }

  /** The rectangle of the screen around an ellipse of the floor of the world, `rx` by `rz` units, centred at (x, y, z). */
  ground(x: number, y: number, z: number, rx: number, rz: number): Rect {
    const at = this.cam.at(x, y, z);
    const ex = Math.hypot(rx * this.cosY, rz * this.sinY) * this.cam.scale;
    const ey = Math.hypot(rx * this.sinY, rz * this.cosY) * this.cam.sinP * this.cam.scale;
    return { x: at.x - ex, y: at.y - ey, w: 2 * ex, h: 2 * ey };
  }

  /** A shadow on a light room is darker than on a dark one, which hides it. */
  private deepen(color: Color): Color {
    return color.r === 0 && color.g === 0 && color.b === 0 && !this.dark ? alpha(color, 1.5) : color;
  }

  /**
   * Fills `r` with a pill that fades out towards its edge, in layers of the colour, each smaller than the one before and none
   * blurred: a soft shadow. `grow` is how far the outermost layer goes beyond `r`.
   */
  soft(r: Rect, color: Color, grow: number, layers: number): void {
    if (color.a <= 0 || r.w <= 0 || r.h <= 0) return;
    const col = this.deepen(color);
    // Each layer is `each` times as opaque as the colour already is (the desktop's `Alpha` multiplies), which is what makes a shadow
    // lighter than the colour that it is asked for: the same on the three clients.
    const each = 1 - Math.pow(1 - col.a, 1 / layers);
    for (let i = 0; i < layers; i++) {
      const k = grow * (1 - i / layers);
      const box = { x: r.x - k, y: r.y - k * 0.6, w: r.w + 2 * k, h: r.h + 1.2 * k };
      this.p.fill(box, alpha(col, each), Math.min(box.w, box.h) / 2);
    }
  }

  /**
   * The shadow of a rounded rectangle, painted outside of it only (as a box-shadow of a page is), blurred by `blur` and spread by
   * `spread`, and half as strong at the edge as it is in the middle of a large shape: the inside takes that half in a fill, so that
   * the two meet.
   */
  halo(r: Rect, radius: number, blur: number, spread: number, color: Color, inside: number): void {
    if (color.a <= 0 || r.w <= 0 || r.h <= 0) return;
    const ctx = this.ctx;
    ctx.save();
    // Outside of the rectangle only: a clip of the page with the rectangle cut out of it, as one path with two outlines.
    const big = 1e5;
    const k = Math.max(0, Math.min(radius, r.w / 2, r.h / 2));
    ctx.beginPath();
    ctx.rect(-big, -big, 2 * big, 2 * big);
    ctx.moveTo(r.x + k, r.y);
    ctx.arcTo(r.x + r.w, r.y, r.x + r.w, r.y + r.h, k);
    ctx.arcTo(r.x + r.w, r.y + r.h, r.x, r.y + r.h, k);
    ctx.arcTo(r.x, r.y + r.h, r.x, r.y, k);
    ctx.arcTo(r.x, r.y, r.x + r.w, r.y, k);
    ctx.closePath();
    ctx.clip("evenodd");
    this.p.shadow({ x: r.x - spread, y: r.y - spread, w: r.w + 2 * spread, h: r.h + 2 * spread }, radius + spread, 0, 0, blur, color);
    ctx.restore();
    this.p.fill(r, alpha(color, inside), radius);
  }

  /** Lays a soft shadow of the colour under the rectangle: one that the canvas blurs, for those that are large. */
  shadow(r: Rect, color: Color, blur: number): void {
    if (color.a <= 0 || r.w <= 0 || r.h <= 0) return;
    this.halo(r, Math.min(r.w, r.h) / 2, blur, 0, this.deepen(color), 0.5);
  }

  /** A disc of radius `r` at `at`. */
  dot(at: Point, r: number, color: Color): void {
    if (color.a <= 0 || r <= 0) return;
    this.p.fill({ x: at.x - r, y: at.y - r, w: 2 * r, h: 2 * r }, color, r);
  }

  /** Lights the air around `at` with a halo of the colour, `radius` wide: a shadow without an offset around a point. */
  glow(at: Point, radius: number, color: Color): void {
    if (color.a <= 0 || radius <= 0) return;
    const k = radius * 0.18;
    this.halo({ x: at.x - k, y: at.y - k, w: 2 * k, h: 2 * k }, k, radius * 0.8, radius * 0.12, color, 0.6);
  }

  /** A shape of the library of Material 3, `size` wide and centred at `at`, turned by `rotation` radians. */
  shape(cubics: readonly Cubic[], at: Point, size: number, rotation: number, color: Color): void {
    this.p.shape(cubics, at.x, at.y, size, rotation, color);
  }

  /** `shape` scaled by `sx` across and `sy` down before it is turned, and in a colour that fades from top to bottom of it. */
  shapeXf(cubics: readonly Cubic[], at: Point, size: number, rotation: number, sx: number, sy: number, top: Color, bottom: Color): void {
    if ((top.a <= 0 && bottom.a <= 0) || size <= 0 || !cubics.length) return;
    const ctx = this.ctx;
    ctx.save();
    ctx.translate(at.x, at.y);
    ctx.rotate(rotation);
    ctx.scale(sx, sy);
    const point = (u: number, v: number): [number, number] => [(u - 0.5) * size, (v - 0.5) * size];
    ctx.beginPath();
    ctx.moveTo(...point(cubics[0][0], cubics[0][1]));
    for (const c of cubics) ctx.bezierCurveTo(...point(c[2], c[3]), ...point(c[4], c[5]), ...point(c[6], c[7]));
    ctx.closePath();
    if (css(top) === css(bottom)) {
      ctx.fillStyle = css(top);
    } else {
      const gradient = ctx.createLinearGradient(0, -size / 2, 0, size / 2);
      gradient.addColorStop(0, css(top));
      gradient.addColorStop(1, css(bottom));
      ctx.fillStyle = gradient;
    }
    ctx.fill();
    ctx.restore();
  }

  /** Fills `r` with a colour that goes from `top` at its top edge to `bottom` at its bottom edge. */
  vband(r: Rect, top: Color, bottom: Color): void {
    if (r.w <= 0 || r.h <= 0) return;
    const gradient = this.ctx.createLinearGradient(0, r.y, 0, r.y + r.h);
    gradient.addColorStop(0, css(top));
    gradient.addColorStop(1, css(bottom));
    this.ctx.fillStyle = gradient;
    this.ctx.fillRect(r.x, r.y, r.w, r.h);
  }

  /** A rectangle filled with a gradient at `angle` degrees (180 is from the top down), as the desktop's FillGradient does. */
  gradient(r: Rect, from: Color, to: Color, angle: number, radius: number): void {
    if (r.w <= 0 || r.h <= 0) return;
    const rad = (angle * Math.PI) / 180;
    // The direction of the gradient: 180 degrees points down, and 90 to the right.
    const dx = Math.sin(rad);
    const dy = -Math.cos(rad);
    const half = (Math.abs(r.w * dx) + Math.abs(r.h * dy)) / 2;
    const cx = r.x + r.w / 2;
    const cy = r.y + r.h / 2;
    const gradient = this.ctx.createLinearGradient(cx - dx * half, cy - dy * half, cx + dx * half, cy + dy * half);
    gradient.addColorStop(0, css(from));
    gradient.addColorStop(1, css(to));
    this.p.rectPath(r, radius);
    this.ctx.fillStyle = gradient;
    this.ctx.fill();
  }
}

export { BLACK, WHITE };
