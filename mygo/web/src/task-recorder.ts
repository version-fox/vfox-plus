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

// A 2D context for the tests of what is drawn of the tasks, which have no browser: it keeps what was filled and stroked, with the colour, the alpha, the
// shadow, and the box that it covers on the canvas, in the pixels of the canvas; it makes the radial gradients that the soft lights are, and it fails
// when a drawing gives it a number that is none. Only tests import it.

/** The box that something covers on the canvas, in its pixels. */
export interface Box {
  x0: number;
  y0: number;
  x1: number;
  y1: number;
}

/** A radial gradient, as the context made it. */
export interface Gradient {
  args: number[];
  stops: [number, string][];
  addColorStop(offset: number, color: string): void;
}

/** What was painted: a fill or a stroke of the path, or of the rectangle that a gradient lights. */
export interface Painted {
  op: "fill" | "stroke" | "rect";
  /** The style that was set, or the gradient. */
  style: string;
  gradient: Gradient | null;
  alpha: number;
  /** The width of the line, in the pixels of the page. */
  width: number;
  /** What the path covers: for a stroke, its width is not in it. */
  box: Box;
  shadow: { color: string; blur: number; dy: number } | null;
  /** How many points and curves the path has. */
  points: number;
  curves: number;
  /** The circle that the path is, where it is one. */
  circle: { x: number; y: number; r: number } | null;
  /** The transform at the time, as the context holds it: of the gradients that the rectangles fill. */
  matrix: number[];
  /** The vertices of the path, in the pixels of the canvas: x, y, one pair after the other. */
  path: number[];
}

const finite = (name: string, values: ArrayLike<number>): void => {
  for (let i = 0; i < values.length; i++) if (!Number.isFinite(values[i])) throw new Error(`${name} got ${Array.from(values).join(", ")}`);
};

export class RecordingContext {
  painted: Painted[] = [];
  /** How many calls were made, and how many gradients were made. */
  calls = 0;
  gradients: Gradient[] = [];
  clears = 0;

  fillStyle: string | Gradient = "#000";
  strokeStyle: string | Gradient = "#000";
  lineCap = "butt";
  lineJoin = "miter";
  shadowColor = "rgba(0,0,0,0)";
  private alphaValue = 1;
  private widthValue = 1;
  private blurValue = 0;
  private shadowDy = 0;
  private offsetX = 0;
  private matrix = [1, 0, 0, 1, 0, 0];
  private path: number[] = [];
  private curves = 0;
  private circle: { x: number; y: number; r: number } | null = null;
  private pending = 0;

  /** The size of the canvas that it paints on, in its pixels, which a surface that is fitted again changes. */
  constructor(
    public width: number,
    public height: number,
  ) {}

  get globalAlpha(): number {
    return this.alphaValue;
  }
  set globalAlpha(value: number) {
    finite("globalAlpha", [value]);
    this.alphaValue = value;
  }
  get lineWidth(): number {
    return this.widthValue;
  }
  set lineWidth(value: number) {
    finite("lineWidth", [value]);
    this.widthValue = value;
  }
  get shadowBlur(): number {
    return this.blurValue;
  }
  set shadowBlur(value: number) {
    finite("shadowBlur", [value]);
    this.blurValue = value;
  }
  get shadowOffsetY(): number {
    return this.shadowDy;
  }
  set shadowOffsetY(value: number) {
    finite("shadowOffsetY", [value]);
    this.shadowDy = value;
  }
  get shadowOffsetX(): number {
    return this.offsetX;
  }
  set shadowOffsetX(value: number) {
    finite("shadowOffsetX", [value]);
    this.offsetX = value;
  }

  setTransform(a: number, b: number, c: number, d: number, e: number, f: number): void {
    finite("setTransform", [a, b, c, d, e, f]);
    this.calls++;
    this.matrix = [a, b, c, d, e, f];
  }

  clearRect(x: number, y: number, w: number, h: number): void {
    finite("clearRect", [x, y, w, h]);
    this.calls++;
    this.clears++;
    this.painted = [];
  }

  beginPath(): void {
    this.calls++;
    this.path = [];
    this.curves = 0;
    this.circle = null;
    this.pending = 0;
  }

  closePath(): void {
    this.calls++;
  }

  private point(x: number, y: number): void {
    const [a, b, c, d, e, f] = this.matrix;
    this.path.push(a * x + c * y + e, b * x + d * y + f);
  }

  moveTo(x: number, y: number): void {
    finite("moveTo", [x, y]);
    this.calls++;
    this.point(x, y);
  }

  lineTo(x: number, y: number): void {
    finite("lineTo", [x, y]);
    this.calls++;
    this.point(x, y);
  }

  bezierCurveTo(x1: number, y1: number, x2: number, y2: number, x3: number, y3: number): void {
    finite("bezierCurveTo", [x1, y1, x2, y2, x3, y3]);
    this.calls++;
    this.curves++;
    this.point(x1, y1);
    this.point(x2, y2);
    this.point(x3, y3);
  }

  arcTo(x1: number, y1: number, x2: number, y2: number, r: number): void {
    finite("arcTo", [x1, y1, x2, y2, r]);
    this.calls++;
    this.point(x1, y1);
    this.point(x2, y2);
  }

  arc(x: number, y: number, r: number, from: number, to: number): void {
    finite("arc", [x, y, r, from, to]);
    this.calls++;
    const [a, , , , e, f] = this.matrix;
    if (Math.abs(to - from) >= 2 * Math.PI - 1e-9 && this.path.length === 0) this.circle = { x: a * x + e, y: this.matrix[3] * y + f, r: a * r };
    const steps = Math.max(2, Math.ceil(Math.abs(to - from) / (Math.PI / 12)));
    for (let i = 0; i <= steps; i++) this.point(x + r * Math.cos(from + ((to - from) * i) / steps), y + r * Math.sin(from + ((to - from) * i) / steps));
    this.pending++;
  }

  createRadialGradient(...args: number[]): Gradient {
    finite("createRadialGradient", args);
    this.calls++;
    const gradient: Gradient = {
      args,
      stops: [],
      addColorStop(offset: number, color: string) {
        finite("addColorStop", [offset]);
        this.stops.push([offset, color]);
      },
    };
    this.gradients.push(gradient);
    return gradient;
  }

  private cover(): Box {
    const box = { x0: Infinity, y0: Infinity, x1: -Infinity, y1: -Infinity };
    for (let i = 0; i < this.path.length; i += 2) {
      box.x0 = Math.min(box.x0, this.path[i]);
      box.x1 = Math.max(box.x1, this.path[i]);
      box.y0 = Math.min(box.y0, this.path[i + 1]);
      box.y1 = Math.max(box.y1, this.path[i + 1]);
    }
    return box;
  }

  private record(op: "fill" | "stroke", style: string | Gradient): void {
    this.calls++;
    const gradient = typeof style === "string" ? null : style;
    this.painted.push({
      op,
      style: typeof style === "string" ? style : "gradient",
      gradient,
      alpha: this.alphaValue,
      width: this.widthValue,
      box: this.cover(),
      shadow: this.blurValue > 0 || this.shadowDy !== 0 ? { color: this.shadowColor, blur: this.blurValue, dy: this.shadowDy } : null,
      points: this.path.length / 2,
      curves: this.curves,
      circle: this.circle,
      matrix: this.matrix.slice(),
      path: this.path.slice(),
    });
  }

  fill(): void {
    this.record("fill", this.fillStyle);
  }

  stroke(): void {
    this.record("stroke", this.strokeStyle);
  }

  fillRect(x: number, y: number, w: number, h: number): void {
    finite("fillRect", [x, y, w, h]);
    this.calls++;
    const [a, b, c, d, e, f] = this.matrix;
    const xs = [x, x + w].flatMap((px) => [y, y + h].map((py) => a * px + c * py + e));
    const ys = [x, x + w].flatMap((px) => [y, y + h].map((py) => b * px + d * py + f));
    const style = this.fillStyle;
    this.painted.push({
      op: "rect",
      style: typeof style === "string" ? style : "gradient",
      gradient: typeof style === "string" ? null : style,
      alpha: this.alphaValue,
      width: 0,
      box: { x0: Math.min(...xs), x1: Math.max(...xs), y0: Math.min(...ys), y1: Math.max(...ys) },
      shadow: null,
      points: 4,
      curves: 0,
      circle: null,
      matrix: this.matrix.slice(),
      path: [],
    });
  }

  /** The circle that a soft light lights, in the pixels of the canvas: where the transform that a rectangle was filled under puts the unit circle of its gradient. */
  static lit(painted: Painted): { x: number; y: number; r: number } {
    const [a, , , d, e, f] = painted.matrix;
    return { x: e, y: f, r: Math.max(Math.abs(a), Math.abs(d)) };
  }

  /**
   * How far what was painted since the canvas was cleared goes beyond the canvas, in its pixels; 0 where all of it that can be seen is within. Of a stroke the half of its
   * line is seen, of a soft light its whole circle, and of a shadow three deviations of its blur (which is twice the deviation) from the shape, lower by its offset. What is
   * fainter than a level of the display is not seen.
   */
  overflow(): number {
    let most = 0;
    for (const p of this.painted) {
      if (p.alpha < 1 / 255) continue;
      let x0 = p.box.x0;
      let y0 = p.box.y0;
      let x1 = p.box.x1;
      let y1 = p.box.y1;
      if (p.op === "rect") {
        const lit = RecordingContext.lit(p);
        x0 = lit.x - lit.r;
        x1 = lit.x + lit.r;
        y0 = lit.y - lit.r;
        y1 = lit.y + lit.r;
      } else if (p.op === "stroke") {
        // The line is as wide as the transform makes it, and the box of the path is in the pixels of the canvas already.
        const half = (p.width * Math.abs(p.matrix[0])) / 2;
        x0 -= half;
        y0 -= half;
        x1 += half;
        y1 += half;
      }
      if (p.shadow) {
        const reach = 1.5 * p.shadow.blur;
        x0 -= reach;
        x1 += reach;
        y0 -= Math.max(reach - p.shadow.dy, 0);
        y1 += reach + p.shadow.dy;
      }
      most = Math.max(most, -x0, -y0, x1 - this.width, y1 - this.height);
    }
    return Math.max(most, 0);
  }
}

/** The canvas of a context: the size of its pixels, which what is drawn is put on. */
export function canvasOf(width: number, height: number): { canvas: { width: number; height: number }; ctx: RecordingContext } {
  const ctx = new RecordingContext(width, height);
  return { canvas: { width, height }, ctx };
}

export const asContext = (ctx: RecordingContext): CanvasRenderingContext2D => ctx as unknown as CanvasRenderingContext2D;
