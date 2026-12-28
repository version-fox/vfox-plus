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

import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { alpha, avatarColors, BLACK, css, mix, parseColor, readPalette, ROLES, shade, variableOf } from "./color";
import { avatarClass } from "./dom";

const sheet = readFileSync(new URL("./theme.css", import.meta.url), "utf8");

/** The custom properties of the block of a theme in the style sheet. */
function themeBlock(theme: "light" | "dark"): (property: string) => string {
  const block = new RegExp(`:root\\[data-theme=${theme}\\]\\s*\\{([^}]*)\\}`).exec(sheet)?.[1] ?? "";
  const values = new Map([...block.matchAll(/(--m3-[a-z0-9-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2]]));
  return (property) => values.get(property) ?? "";
}

describe("the colours of the pictures", () => {
  it("are roles that the style sheet has, in both themes", () => {
    for (const theme of ["light", "dark"] as const) {
      const value = themeBlock(theme);
      for (const role of ROLES) expect(parseColor(value(variableOf(role))), `${theme} ${variableOf(role)}`).not.toBeNull();
    }
    const light = readPalette(themeBlock("light"));
    expect(light.primary).not.toEqual(readPalette(themeBlock("dark")).primary);
    expect(variableOf("surfaceContainerLow")).toBe("--m3-surface-container-low");
  });

  it("are read, mixed, shaded and faded as the desktop does", () => {
    expect(parseColor(" #88521c")).toEqual({ r: 0x88, g: 0x52, b: 0x1c, a: 1 });
    expect(parseColor("#fff")).toEqual({ r: 255, g: 255, b: 255, a: 1 });
    expect(parseColor("red")).toBeNull();
    const a = { r: 0, g: 100, b: 200, a: 1 };
    const b = { r: 200, g: 101, b: 0, a: 0 };
    expect(mix(a, b, 0.5)).toEqual({ r: 100, g: 101, b: 100, a: 0.5 });
    expect(mix(a, b, 4)).toEqual(b);
    expect(shade(a, 0.5)).toEqual({ r: 0, g: 50, b: 100, a: 1 });
    expect(shade(a, -1)).toEqual({ r: 255, g: 255, b: 255, a: 1 });
    expect(alpha(alpha(a, 0.5), 0.5).a).toBe(0.25);
    expect(alpha(a, 7).a).toBe(1);
    expect(css(alpha(a, 1 / 3))).toBe("rgba(0,100,200,0.3333)");
  });

  // What Chrome 156 gives back of a colour that it knows (a property registered as a <color>, which theme-fade.ts does with every role at
  // the first change of the theme): `getPropertyValue` no longer says `#88521c`, it says `rgb(136, 82, 28)`, and the palette that was
  // read from it was black, in every picture and every part that draws on a canvas, until the page was loaded again.
  it("are read as the browser says them once it knows them for colours", () => {
    // The roles of the real style sheet, as the browser wrote them back: in the dark, in the light, and half way between.
    expect(parseColor("rgb(255, 183, 121)")).toEqual({ r: 255, g: 183, b: 121, a: 1 });
    expect(parseColor("rgb(25, 18, 12)")).toEqual({ r: 25, g: 18, b: 12, a: 1 });
    expect(parseColor("rgb(136, 82, 28)")).toEqual({ r: 0x88, g: 0x52, b: 0x1c, a: 1 });
    expect(parseColor("rgb(57, 57, 57)")).toEqual({ r: 57, g: 57, b: 57, a: 1 });
    // With an opacity: a hex colour of eight digits, and a colour that was mixed with the transparent.
    expect(parseColor("rgba(0, 0, 0, 0.32)")).toEqual({ r: 0, g: 0, b: 0, a: 0.32 });
    expect(parseColor("rgba(103, 80, 164, 0.5)")).toEqual({ r: 103, g: 80, b: 164, a: 0.5 });
    expect(parseColor("color(srgb 1 0 0 / 0.4)")).toEqual({ r: 255, g: 0, b: 0, a: 0.4 });
    // A mix of two colours, whose channels are fractions of 1 (127.5 is rounded up, as a hexadecimal colour of that half would be).
    expect(parseColor("color(srgb 0.5 0 0.5)")).toEqual({ r: 128, g: 0, b: 128, a: 1 });
    expect(parseColor("color(srgb 0.0235294 0.7 1)")).toEqual({ r: 6, g: 179, b: 255, a: 1 });
    expect(parseColor("color(srgb 1e-7 0.5 1)")).toEqual({ r: 0, g: 128, b: 255, a: 1 });
    // The other ways that CSS writes the same colours.
    expect(parseColor("rgb(103 80 164)")).toEqual({ r: 103, g: 80, b: 164, a: 1 });
    expect(parseColor("rgb(103 80 164 / 50%)")).toEqual({ r: 103, g: 80, b: 164, a: 0.5 });
    expect(parseColor("rgb(103 80 164 / 0.25)")).toEqual({ r: 103, g: 80, b: 164, a: 0.25 });
    expect(parseColor("rgba(103 80 164 / .5)")).toEqual({ r: 103, g: 80, b: 164, a: 0.5 });
    expect(parseColor("rgb(10% 20% 30%)")).toEqual({ r: 26, g: 51, b: 77, a: 1 });
    expect(parseColor("color(srgb 50% 0% 100%)")).toEqual({ r: 128, g: 0, b: 255, a: 1 });
    expect(parseColor("  RGB( 103 ,80 ,  164 )  ")).toEqual({ r: 103, g: 80, b: 164, a: 1 });
    // A colour that is on its way between two has fractions, which are rounded, and one that is out of the range is held in it.
    expect(parseColor("rgb(103.5, 80.4, 164.6)")).toEqual({ r: 104, g: 80, b: 165, a: 1 });
    expect(parseColor("rgb(300, -5, 255.4)")).toEqual({ r: 255, g: 0, b: 255, a: 1 });
    expect(parseColor("rgba(1, 2, 3, 7)")).toEqual({ r: 1, g: 2, b: 3, a: 1 });
    expect(parseColor("rgba(1, 2, 3, -1)")).toEqual({ r: 1, g: 2, b: 3, a: 0 });
  });

  it("are not read where they are written in what is no colour of the screen, or is no colour", () => {
    for (const text of [
      "",
      "red",
      "transparent",
      "rgb()",
      "rgb(1, 2)",
      "rgb(1, 2, 3, 4, 5)",
      "rgb(a, b, c)",
      "rgb(1 2 3 / 0.5 / 1)",
      "rgb(1 2 3 / x)",
      "rgb(1, 2, 3",
      "rgb 1 2 3",
      "color(srgb 1 0)",
      "color(srgb 0.5 0 0.5 0.5)",
      "color(display-p3 1 0 0)",
      "color(0.5 0 0.5)",
      "oklab(0.539974 0.0962086 -0.0928316)",
      "hsl(210 50% 40%)",
      "#12",
      "#12345",
    ]) {
      expect(parseColor(text), JSON.stringify(text)).toBeNull();
    }
  });

  it("that the style sheet writes are the same colours when the browser says them back", () => {
    for (const theme of ["light", "dark"] as const) {
      const value = themeBlock(theme);
      for (const role of ROLES) {
        const written = parseColor(value(variableOf(role)));
        expect(written, `${theme} ${role}`).not.toBeNull();
        const { r, g, b } = written!;
        expect(parseColor(`rgb(${r}, ${g}, ${b})`), `${theme} ${role} as rgb()`).toEqual(written);
        expect(parseColor(`rgb(${r} ${g} ${b} / 100%)`), `${theme} ${role} with a space`).toEqual(written);
        expect(parseColor(`color(srgb ${r / 255} ${g / 255} ${b / 255})`), `${theme} ${role} as color(srgb)`).toEqual(written);
      }
      // A palette that is read after the roles were made colours is the one that was read before, and no role is black for being unread.
      const known = (property: string) => {
        const c = parseColor(value(property));
        return c ? `rgb(${c.r}, ${c.g}, ${c.b})` : "";
      };
      const palette = readPalette(known);
      expect(palette).toEqual(readPalette(value));
      for (const role of ROLES) expect(palette[role], `${theme} ${role}`).not.toEqual({ ...BLACK });
    }
  });

  it("that cannot be read are black, as they always were", () => {
    const palette = readPalette(() => "color(display-p3 1 0 0)");
    for (const role of ROLES) expect(palette[role]).toEqual(BLACK);
  });

  it("of an avatar are those of the avatar of the page", () => {
    const cs = readPalette(themeBlock("light"));
    const pairs = { "av-p": cs.primaryFixedDim, "av-s": cs.secondary, "av-t": cs.tertiaryContainer };
    for (const name of ["java", "nodejs", "golang", "python", "ruby", "dart", "maven", "rust"]) {
      const tone = avatarClass(name).split(" ")[1] as keyof typeof pairs;
      expect(avatarColors(cs, name).background, name).toEqual(pairs[tone]);
    }
  });
});
