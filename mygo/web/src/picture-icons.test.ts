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

// The pictures of the overview draw the icons of the interface filled, as the desktop's do (mygo/ui/picture/camera.go: `icon` draws
// kit.IconSVG(name, true)): a picture that names an outlined icon draws a thinner glyph than the desktop's, beside the filled ones of
// its neighbours. The set draws some symbols alike outlined and filled (add, check, close...): for those either name is the same
// drawing, and no picture is held to the filled one. icons.test.ts holds the sprite to the names, and the test of the gateway holds
// each symbol to its file; this holds the names of the pictures to the filled files of the set, which `vfxtool prepare --root mygo`
// cuts (mygo/assets/icons), and the loom to the desktop's loom.

import { existsSync, readdirSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { BLACK } from "./color";
import { icon } from "./loom-state";
import { itNeeding } from "./needing";
import type { Painter } from "./paint";

const here = new URL(".", import.meta.url);
const cut = new URL("../../assets/icons/", import.meta.url);

// The tests that read the icons of the set skip on a machine that has not cut them, and fail in CI, which cuts them before the tests (needing.ts).
const CUT = "the icons that `vfxtool prepare --root mygo` cuts (mygo/assets/icons)";

/** The sources that draw the pictures on a canvas: the others name their icons for the markup of the page, which draws them outlined. */
const PICTURES = /^(activity-paint|atlas|conveyor|locks|loom|orbit|rhythm)[a-z0-9-]*\.ts$/;
const sources = readdirSync(here).filter((name) => PICTURES.test(name));

/** The icons that the pictures name, with the sources that name them. */
const named = new Map<string, string[]>();
for (const source of sources) {
  for (const m of readFileSync(new URL(source, here), "utf8").matchAll(/#(i-[a-z0-9-]+)/g)) {
    named.set(m[1], [...new Set([...(named.get(m[1]) ?? []), source])]);
  }
}

/** The drawing of a file of the set: the box and the path of its one path. */
function drawing(file: string): string {
  const svg = readFileSync(new URL(file, cut), "utf8");
  return `${/viewBox="([^"]*)"/.exec(svg)?.[1]} ${/<path[^>]* d="([^"]*)"/.exec(svg)?.[1]}`;
}

/** Whether the set draws the icon alike outlined and filled. */
function alike(name: string): boolean {
  const symbol = name.slice("i-".length).replace(/-/g, "_");
  return drawing(`${symbol}.svg`) === drawing(`${symbol}-fill.svg`);
}

describe("the icons that the pictures draw", () => {
  it("are found in the sources of the pictures", () => {
    expect(sources.length).toBeGreaterThan(10);
    for (const name of ["i-extension-fill", "i-error-fill", "i-check-fill", "i-folder-open-fill"]) expect(named.has(name), name).toBe(true);
  });

  itNeeding(existsSync(cut), CUT)("are the filled ones of the set, or ones that the set draws alike outlined and filled", () => {
    const outlined = [...named]
      .filter(([name]) => !name.endsWith("-fill") && !alike(name))
      .map(([name, files]) => `${name} (${files.join(", ")}): the set draws it filled otherwise, as the desktop does`);
    expect(outlined).toEqual([]);
  });

  itNeeding(existsSync(cut), CUT)("are told from the ones that are the same outlined: the check knows an icon that differs from one that does not", () => {
    // The filled drawing of these is the outlined one: nothing to hold a picture to.
    for (const name of ["i-add", "i-update", "i-refresh", "i-check", "i-close"]) expect(alike(name), name).toBe(true);
    // And of these it is not.
    for (const name of ["i-extension", "i-extension-off", "i-folder", "i-folder-open", "i-drive-file-move", "i-error"]) expect(alike(name), name).toBe(false);
  });
});

describe("the icons of the loom", () => {
  const go = new URL("../../ui/picture/loom_cloth.go", import.meta.url);
  const table = new URL("../../../shared/icons.json", import.meta.url);
  const LOOM = "the desktop's loom (mygo/ui/picture/loom_cloth.go) and the table of the icons (shared/icons.json)";

  /** The meanings that the desktop's loom draws: those that it names, and those that the icon of what a task does to a plugin gives. */
  function meanings(): string[] {
    const code = readFileSync(go, "utf8");
    const gives = /func loomIcon\(op loomOp\) string \{([\s\S]*?)\n\}/.exec(code)?.[1] ?? "";
    return [...new Set([...code.matchAll(/\bicon\(p, "([A-Za-z]+)"/g), ...gives.matchAll(/return "([A-Za-z]+)"/g)].map((m) => m[1]))].sort();
  }

  itNeeding(existsSync(go) && existsSync(table), LOOM)("are those of the desktop's loom, each by the filled symbol of the set that the desktop draws", () => {
    const symbols: Record<string, string> = JSON.parse(readFileSync(table, "utf8")).icons;
    const wanted = meanings();
    // What the desktop's loom draws, as it is read here.
    for (const meaning of ["add", "error", "plugins", "refresh", "removePlugin", "update"]) expect(wanted, "the icons found in loom_cloth.go").toContain(meaning);
    const drawn: string[] = [];
    const painter = { icon: (name: string) => void drawn.push(name) } as unknown as Painter;
    for (const meaning of wanted) {
      drawn.length = 0;
      icon(painter, meaning, 0, 0, 16, BLACK);
      expect(drawn, `the web's loom draws ${meaning}`).toEqual(["#i-" + symbols[meaning].replace(/_/g, "-") + "-fill"]);
    }
  });
});
