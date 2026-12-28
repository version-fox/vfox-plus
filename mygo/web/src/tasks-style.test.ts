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

// The style sheet of the tasks and the dock (tasks.css), read as text: there is no browser here to draw it. Its sizes are those of the parts that the
// script draws (task-motion.ts), what folds and rises in it does so on the springs of the page, and the gateway's own test of the built page
// (TestThePageMovesOnItsSprings in mygo/gateway) is applied to it here, so that a sheet that breaks it fails where it is written.

import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { cssRules, declarations } from "./style-sheet";
import { WAVE_ROOM } from "./task-draw";
import { MARK_SIZE } from "./task-parts";
import { ROW_RISE, ROW_SCALE, STAGES_HEIGHT, STAGES_WIDTH, TASK_WAVE_WIDTH, WAVE_HEIGHT } from "./task-motion";

const source = readFileSync(new URL("./tasks.css", import.meta.url), "utf8");
const theme = readFileSync(new URL("./theme.css", import.meta.url), "utf8");
const rules = cssRules(source);
const of = (selector: string) => declarations(rules, selector);
const px = (value: string | undefined): number => Number.parseFloat(value ?? "NaN");

describe("the sheet of the tasks", () => {
  // The gateway's test of the built page, with its expressions: a transition or an animation takes its time and its curve from a spring.
  const timed = /(?:transition|animation):[^;}]*/g;
  const literalDuration = /(?:^|[\s,])\d*\.?\d+m?s\b/;

  it("moves on the springs of the page: no duration or curve of its own in a transition or an animation", () => {
    const declared = source.match(timed) ?? [];
    expect(declared.length).toBeGreaterThanOrEqual(4);
    for (const declaration of declared) {
      expect(declaration, `${declaration} has a duration of its own`).not.toMatch(literalDuration);
      expect(declaration, `${declaration} has a curve of its own`).not.toContain("cubic-bezier");
    }
    expect(source).not.toContain("cubic-bezier(");
    expect(source).not.toContain("infinite");
  });

  it("takes each spring that it names from those that the theme defines, a time with a curve", () => {
    const defined = new Set([...theme.matchAll(/(--sp-[a-z-]+):/g)].map((found) => found[1]));
    const used = [...source.matchAll(/var\((--sp-[a-z-]+)\)/g)].map((found) => found[1]);
    expect(used.length).toBeGreaterThan(0);
    for (const name of used) expect(defined.has(name), `${name} is not a spring of the theme`).toBe(true);
    // A time comes with its curve: what takes one of them takes the other.
    for (const declaration of source.match(timed) ?? []) {
      for (const part of declaration.split(",")) {
        const springs = [...part.matchAll(/var\((--sp-[a-z-]+)\)/g)].map((found) => found[1]);
        const times = springs.filter((name) => name.endsWith("-t"));
        const curves = springs.filter((name) => !name.endsWith("-t"));
        if (springs.length) expect([times.length, curves.length], part).toEqual([1, 1]);
        // And the one is the other's: the time of the default spatial spring goes with its curve.
        if (springs.length) expect(times[0], part).toBe(curves[0] + "-t");
      }
    }
  });

  it("has the parts the size that their drawings have", () => {
    expect(of("vfox-task-mark")).toMatchObject({ width: `${MARK_SIZE}px`, height: `${MARK_SIZE}px`, "pointer-events": "none" });
    expect(of("vfox-task-stages")).toMatchObject({ width: `${STAGES_WIDTH}px`, height: `${STAGES_HEIGHT}px`, "pointer-events": "none" });
    expect(of("vfox-task-wave")).toMatchObject({ height: `${WAVE_HEIGHT}px`, "pointer-events": "none" });
    // The wave of a task in a list is as long as the desktop's.
    expect(of(".taskrun")).toMatchObject({ width: `${TASK_WAVE_WIDTH}px`, "max-width": "100%" });
    // The canvas of a part is laid over its box with room around it, and takes no pointer.
    expect(declarations(rules, "vfox-task-mark>canvas")).toMatchObject({ position: "absolute", "pointer-events": "none" });
  });

  it("folds what shows how far a task has come on the spring that folds the lists, and gives its light room that its layout does not have", () => {
    const fold = of(".taskfold");
    expect(fold).toMatchObject({ display: "grid", "grid-template-rows": "0fr", visibility: "hidden" });
    expect(fold.transition).toContain("grid-template-rows var(--sp-default-spatial-t) var(--sp-default-spatial)");
    expect(of(".taskfold.open")).toMatchObject({ "grid-template-rows": "1fr", visibility: "visible" });
    // Folded it has no size at all, so that the parts in it are not in the window and draw nothing.
    expect(of(".taskfold>div")).toMatchObject({ "min-height": "0", overflow: "hidden", padding: "0", margin: "0" });
    // Open it has the room round it that the light needs, and gives the layout the room back.
    const open = of(".taskfold.open>div");
    const [vertical, horizontal] = open.padding.split(" ").map(px);
    expect(open.margin.split(" ").map(px)).toEqual([-vertical, -horizontal]);
    expect(horizontal).toBeLessThanOrEqual(WAVE_ROOM);
    expect(vertical).toBeGreaterThan(0);
    expect(of(".taskfold>div").transition).toContain("padding var(--sp-default-spatial-t) var(--sp-default-spatial)");
  });

  it("rises the row of a task that arrives after the list was shown, as far and as small as the desktop's, on the spring that grows it in", () => {
    expect(of(".tasklist .nrow.arriving .taskline").animation).toBe("taskRise var(--sp-default-spatial-t) var(--sp-default-spatial)");
    const keyframes = /@keyframes taskRise\{from\{transform:translateY\(([\d.]+)px\) scale\(([\d.]+)\)\}\}/.exec(source);
    expect(keyframes, "the keyframes of the rise").not.toBeNull();
    expect(Number(keyframes![1])).toBe(ROW_RISE);
    expect(Number(keyframes![2])).toBe(ROW_SCALE);
  });

  it("lies the progress in the dock under its title, after the mark, and takes no room of its own while it is folded away", () => {
    expect(of(".dock>.taskfold")).toMatchObject({ flex: "1 0 100%" });
    expect(of(".dock>.taskfold").transition).toContain("margin var(--sp-default-spatial-t) var(--sp-default-spatial)");
    expect(of(".dock>.taskfold.open")["margin-top"]).toBe("0");
    // The room that the mark and its gap take.
    expect(px(of(".dock .taskrun").margin.split(" ")[3])).toBe(MARK_SIZE + 12);
  });

  it("says the line of the dock whole to assistive technology in a text that is not seen, and lets the numbers that it shows be as wide as one another", () => {
    // Not seen, and not read by the census of the words either (opacity under a twentieth), and still there for assistive technology (not display, not visibility).
    expect(of(".dockspoken")).toMatchObject({ position: "absolute", width: "1px", height: "1px", overflow: "hidden", "clip-path": "inset(50%)", opacity: "0" });
    expect(of(".dockspoken")).not.toHaveProperty("display");
    expect(of(".dockspoken")).not.toHaveProperty("visibility");
    expect(of(".dockcount")).toMatchObject({ display: "inline-block", "font-variant-numeric": "tabular-nums" });
  });
});
