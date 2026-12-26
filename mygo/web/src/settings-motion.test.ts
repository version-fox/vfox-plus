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

// The settings are awake on touch (settings-motion.ts, theme-fade.ts): a setting that changed pulses the icon of its row once, the
// links of the About group lift, the lines of the notes of a release and of the preview of a backup come in on their turns, and the
// colours of the page fade into those of a theme. The page has no browser here: elements keep the animations that they were asked
// to play, and a motion is read as the browser plays it, frame after frame. What each does is held to the numbers of the desktop
// (mygo/ui/settings_motion_test.go), and each is in its place at once for a person who asks for less motion.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError, confirmDlg, snack, type Release, type WebState } from "./api";
import { importSettings } from "./backup";
import { GITHUB_MIRROR, openGithubMirror, pulseChangedKeys, setConfig } from "./config";
import { loadInventory } from "./data";
import { allBound, bound, drawn } from "./fake-page";
import { setLang } from "./i18n";
import { LIFT_RISE, STAGGER_MAX, STAGGER_RISE, STAGGER_STEP } from "./motion";
import { FRAME, FakeDocument, FakeNode, node, numbersOf, played, walk } from "./motion-fake";
import { openSheet, type Sheet } from "./overlay";
import { openNotes } from "./release";
import { forgetRows } from "./row-memory";
import { forgetSettings, loadWeb, reconcileSettings, settingsChanged, settingsPage } from "./settings";
import { comeIn, onTurn, PULSE_ROW_SCALE as ROW_SCALE_OF_THE_SETTINGS, pulseRow, rowOf } from "./settings-motion";
import { SPRINGS, step } from "./spring";
import { state } from "./state";
import { cssRules } from "./style-sheet";
import { PULSE_HOLD, PULSE_ROW_SCALE, PULSE_SCALE, pulseTime } from "./surfaces";
import { chooseMotion, chooseTheme } from "./theme";
import { fadeColours } from "./theme-fade";

vi.mock("./overlay", () => ({ openMenu: vi.fn(), openSheet: vi.fn() }));
vi.mock("./api", async (original) => ({ ...(await original<typeof import("./api")>()), api: vi.fn(), confirmDlg: vi.fn(), showError: vi.fn(), snack: vi.fn(() => () => {}) }));
vi.mock("./data", () => ({ loadInventory: vi.fn(), loadProjects: vi.fn(), loadStorage: vi.fn(), refreshAll: vi.fn() }));
vi.mock("./session", () => ({ sessionEnded: vi.fn() }));
vi.mock("./page-language", () => ({ rememberLanguage: vi.fn() }));
vi.mock("lit-html", async (original) => ({ ...(await original<typeof import("lit-html")>()), render: vi.fn() }));
vi.mock("./theme", async (original) => ({ ...(await original<typeof import("./theme")>()), chooseTheme: vi.fn(), chooseMotion: vi.fn() }));
// The fade itself is held in theme-fade.test.ts; here the page is held to asking for it, and to the change that the fade makes.
vi.mock("./theme-fade", () => ({
  fadeColours: vi.fn((change: () => void, settled?: () => void) => {
    change();
    settled?.();
  }),
}));

let page: FakeDocument;
let less = false;

beforeEach(() => {
  forgetRows();
  forgetSettings();
  setLang("en");
  less = false;
  page = new FakeDocument();
  // What the pages look for by selector and by identifier, as the browser answers them.
  Object.assign(page, { querySelectorAll: (selector: string) => page.root.querySelectorAll(selector) });
  vi.stubGlobal("document", page);
  vi.stubGlobal("matchMedia", () => ({ matches: less }));
  vi.mocked(api).mockReset().mockResolvedValue({});
  vi.mocked(openSheet).mockReset();
  vi.mocked(snack).mockClear();
  vi.mocked(fadeColours).mockClear();
  vi.mocked(chooseTheme).mockClear();
  vi.mocked(chooseMotion).mockClear();
  state.web = null;
  state.devices = null;
  state.devicesUnsupported = false;
  state.pairing = null;
  state.inventory = null;
  state.langMode = "system";
});

afterEach(() => vi.unstubAllGlobals());

/** A row of a list of the settings, with its icon and a control in it, in the page. */
function aRow(id = "", classes = "item setting") {
  const list = node(page, "div", "list", {}, page.body);
  const row = node(page, "div", classes, {}, list);
  if (id) row.setAttribute("id", id);
  const icon = node(page, "span", "icon-tile", {}, row);
  const control = node(page, "button", "", {}, row);
  return { row, icon, control };
}

/** Pulses the row, which is an element of the fake page. */
const touch = (row: FakeNode | null | undefined) => pulseRow(row as unknown as Element | null | undefined);

/** The last of a list. */
const last = <T,>(list: T[]): T => list[list.length - 1];

/** The scale that an icon has frame after frame while its pulse plays. */
const scales = (animation: unknown) => walk(played(animation as Animation), "transform");

/**
 * How many times the icon of a row was asked to pulse. The whole row pulses beside its icon, as many times: where the icon pulses the row
 * does, and where it does not the row does not, which every page of the settings that pulses is held to by it.
 */
const pulsed = (made: { icon: FakeNode; row: FakeNode }): number => {
  expect(made.row.animations, "the whole row pulses beside its icon").toHaveLength(made.icon.animations.length);
  return made.icon.animations.length;
};

/** Has the pulse of the icon of a row end, as the browser has it when its time is over: the next change of the row plays one anew. */
const settle = (made: { icon: FakeNode }) => made.icon.animations.forEach((animation) => animation.finish());

/** The callbacks of the `ref`s of a template, in the order of the page, with what repeat() draws. */
type Ref = (element: Element | undefined) => void;
function refsOf(part: unknown): Ref[] {
  if (Array.isArray(part)) return part.flatMap(refsOf);
  if (!part || typeof part !== "object") return [];
  const { values = [], _$litDirective$: directive } = part as { values?: unknown[]; _$litDirective$?: unknown };
  if (!directive) return values.flatMap(refsOf);
  const [first, second, draw] = values;
  if (typeof draw === "function") return (first as unknown[]).flatMap((item, index) => refsOf(draw(item, index)));
  if (values.length === 1 && typeof first === "function") return [first as Ref];
  return refsOf(values.length === 2 ? [second] : values);
}

/** What each `ref` of the template does to a new element of the page: the element, and the animations that it was asked to play. */
function placed(part: unknown): FakeNode[] {
  return refsOf(part).map((ref) => {
    const element = node(page, "div");
    ref(element as unknown as Element);
    return element;
  });
}

// ---------------------------------------------------------------------------------------------------------------------
// The pulse of a row

describe("the pulse of the row of a setting that changed", () => {
  it("swells the icon to PULSE_SCALE and has it go back, once, in one animation that is over in pulseTime", () => {
    const { row, icon } = aRow();
    const pulse = played(touch(row));
    expect(icon.animations).toEqual([pulse]);
    expect(pulse.options).toEqual({ duration: pulseTime() });
    const walked = scales(pulse);
    expect(walked[0]).toBeCloseTo(1, 3);
    const peak = Math.max(...walked);
    // The fast spatial spring goes a little past the scale that it is asked for, as the pulse of the action of a snack bar does.
    expect(peak).toBeGreaterThan(PULSE_SCALE - 0.02);
    expect(peak).toBeLessThan(PULSE_SCALE + 0.06);
    // It is larger than it was in one stretch only: it swells once.
    let stretches = 0;
    walked.forEach((scale, at) => {
      if (scale > 1.05 && !(walked[at - 1] > 1.05)) stretches++;
    });
    expect(stretches).toBe(1);
    expect(numbersOf(last(pulse.keyframes), "transform")).toEqual([1]);
    expect(walked.length * FRAME).toBeGreaterThan(pulseTime());
    // It does not stop and start: it moves from one frame to the next by no more than a spring that swells by 12 % does.
    for (let i = 1; i < walked.length; i++) expect(Math.abs(walked[i] - walked[i - 1])).toBeLessThan(0.06);
  });

  it("takes the control that was touched for the row, and the icon for the row where the icon is what it is given", () => {
    const { row, icon, control } = aRow();
    expect(rowOf(control as unknown as Element)).toBe(row);
    expect(played(pulseRow(rowOf(control as unknown as Element)))).toBe(icon.animations[0]);
    const other = aRow();
    pulseRow(other.icon as unknown as Element);
    expect(other.icon.animations).toHaveLength(1);
  });

  it("is left to finish where the row changes again while it pulses, and plays anew once it has", () => {
    const { row, icon } = aRow();
    const first = played(touch(row));
    expect(touch(row)).toBeUndefined();
    expect(icon.animations).toHaveLength(1);
    first.finish();
    expect(played(touch(row))).toBe(icon.animations[1]);
  });

  it("plays nothing for a person who asks for less motion, for a row that is not on the page, for one without an icon, and for none", () => {
    const { row, icon } = aRow();
    less = true;
    expect(touch(row)).toBeUndefined();
    less = false;
    row.detached = true;
    expect(touch(row)).toBeUndefined();
    row.detached = false;
    const bare = node(page, "div", "item", {}, page.body);
    expect(touch(bare)).toBeUndefined();
    expect(touch(null)).toBeUndefined();
    expect(touch(undefined)).toBeUndefined();
    expect(icon.animations).toEqual([]);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The pulse of the whole row, beside its icon

describe("the pulse of the whole row, beside its icon", () => {
  /** The scale that the row has, frame after frame, as it pulses: the animation of the row, which is not the one that the call gives (the icon's). */
  const swellOf = (row: FakeNode) => walk(row.animations[0], "transform");
  /** The same for the icon of the row. */
  const iconSwellOf = (icon: FakeNode) => walk(icon.animations[0], "transform");

  it("is far less than the pulse of the icon, and is the number of the desktop (kit.PulseRowScale), whichever file of the web interface it is read in", () => {
    expect(PULSE_ROW_SCALE).toBe(1.02);
    expect(ROW_SCALE_OF_THE_SETTINGS).toBe(PULSE_ROW_SCALE);
    expect(PULSE_ROW_SCALE).toBeGreaterThan(1);
    expect(PULSE_ROW_SCALE - 1).toBeLessThan((PULSE_SCALE - 1) / 4);
  });

  it("swells the row as the icon swells, once, in one animation of its own that is over in pulseTime, and not the row alone", () => {
    const { row, icon } = aRow();
    const pulse = played(touch(row));
    expect(row.animations, "the row is swelled").toHaveLength(1);
    expect(icon.animations).toEqual([pulse]);
    const swell = row.animations[0];
    expect(swell).not.toBe(pulse);
    expect(swell.options).toEqual({ duration: pulseTime() });
    const walked = swellOf(row);
    expect(walked[0]).toBeCloseTo(1, 3);
    expect(numbersOf(last(swell.keyframes), "transform")).toEqual([1]);
    expect(walked.length * FRAME).toBeGreaterThan(pulseTime());
  });

  it("swells to PULSE_ROW_SCALE, and not to the scale of the icon, which swells as far as it did", () => {
    const { row, icon } = aRow();
    touch(row);
    const peak = Math.max(...swellOf(row));
    // The fast spatial spring goes a little past the scale that it is asked for, as that of the icon does.
    expect(peak).toBeGreaterThan(PULSE_ROW_SCALE - 0.004);
    expect(peak).toBeLessThan(PULSE_ROW_SCALE + 0.01);
    // A row that swelled to the scale of the icon would be 12 per cent wider, tens of pixels on each side.
    expect(peak).toBeLessThan(1 + (PULSE_SCALE - 1) / 4);
    const iconPeak = Math.max(...iconSwellOf(icon));
    expect(iconPeak).toBeGreaterThan(PULSE_SCALE - 0.02);
    expect(iconPeak - 1).toBeGreaterThan((peak - 1) * 4);
  });

  it("goes back once, on the spring and with the hold of the icon: its curve is that of the icon, frame after frame, at the height of its own", () => {
    const { row, icon } = aRow();
    touch(row);
    const walked = swellOf(row);
    const iconWalked = iconSwellOf(icon);
    expect(walked).toHaveLength(iconWalked.length);
    walked.forEach((scale, at) => {
      expect((scale - 1) / (PULSE_ROW_SCALE - 1)).toBeCloseTo((iconWalked[at] - 1) / (PULSE_SCALE - 1), 2);
    });
    // It is larger than it was in one stretch only, and it settles at its size.
    const bigger = 1 + (PULSE_ROW_SCALE - 1) / 2;
    let stretches = 0;
    walked.forEach((scale, at) => {
      if (scale > bigger && !(walked[at - 1] > bigger)) stretches++;
    });
    expect(stretches).toBe(1);
    expect(last(walked)).toBe(1);
    // The spring that swells it is the fast spatial one, which a calculation of its own, frame by frame, gives back: toward PULSE_ROW_SCALE for PULSE_HOLD,
    // and then, from the place and at the speed that it has reached, toward its size, which is why it does not stop and start.
    const spring = SPRINGS.fastSpatial;
    const hold = PULSE_HOLD / 1000;
    const [held, speed] = step(spring, 1 - PULSE_ROW_SCALE, 0, hold);
    let after = 0;
    walked.forEach((scale, index) => {
      const seconds = (index * FRAME) / 1000;
      if (seconds >= pulseTime() / 1000 - 1e-6) return;
      const expected = seconds < hold ? PULSE_ROW_SCALE + step(spring, 1 - PULSE_ROW_SCALE, 0, seconds)[0] : 1 + step(spring, PULSE_ROW_SCALE + held - 1, speed, seconds - hold)[0];
      if (seconds >= hold) after++;
      expect(scale, `${Math.round(seconds * 1000)} ms`).toBeCloseTo(expected, 4);
    });
    // There are frames after the hold, which it is let go at: the swing back is held to the spring as well.
    expect(after).toBeGreaterThan(10);
  });

  it("moves nothing but its transform, which is a scale: no other property is animated, so that the rows round it do not move, and nothing is laid out again", () => {
    const { row } = aRow();
    touch(row);
    for (const frame of row.animations[0].keyframes) {
      expect(Object.keys(frame).filter((name) => name !== "offset")).toEqual(["transform"]);
      expect(String(frame.transform)).toMatch(/^scale\(-?[0-9.]+\)$/);
    }
  });

  it("adds nothing to the row but that animation: no style, class, attribute, listener or child, which would make a layer or a transition of its own", () => {
    const { row } = aRow("pulsed");
    const before = JSON.stringify([[...row.classes], [...row.attributes], Object.entries(row.style).filter(([, value]) => typeof value === "string"), row.children.length, row.listenerCount()]);
    touch(row);
    expect(JSON.stringify([[...row.classes], [...row.attributes], Object.entries(row.style).filter(([, value]) => typeof value === "string"), row.children.length, row.listenerCount()])).toBe(before);
    expect(row.animations).toHaveLength(1);
  });

  it("is left to finish, as the pulse of the icon is, where the row changes again while it pulses, and plays anew with the icon once it has", () => {
    const { row, icon } = aRow();
    const first = played(touch(row));
    expect(touch(row)).toBeUndefined();
    expect(row.animations).toHaveLength(1);
    expect(icon.animations).toHaveLength(1);
    first.finish();
    touch(row);
    expect(row.animations).toHaveLength(2);
    expect(icon.animations).toHaveLength(2);
  });

  it("swells the row that holds the icon where the icon is what the pulse is given", () => {
    const { row, icon } = aRow();
    pulseRow(icon as unknown as Element);
    expect(icon.animations).toHaveLength(1);
    expect(row.animations).toHaveLength(1);
    // The row that holds a control is the row, as the page finds it.
    const other = aRow();
    pulseRow(rowOf(other.control as unknown as Element));
    expect(other.row.animations).toHaveLength(1);
  });

  it("does not move for a person who asks for less motion, for a row that is not on the page, for a row without an icon, and for none", () => {
    const { row, icon } = aRow();
    less = true;
    expect(touch(row)).toBeUndefined();
    expect(row.animations, "the row moves for a person who asks for less").toEqual([]);
    expect(icon.animations).toEqual([]);
    less = false;
    row.detached = true;
    expect(touch(row)).toBeUndefined();
    expect(row.animations).toEqual([]);
    row.detached = false;
    const bare = node(page, "div", "item", {}, page.body);
    expect(touch(bare)).toBeUndefined();
    expect(bare.animations).toEqual([]);
    expect(touch(null)).toBeUndefined();
    expect(touch(undefined)).toBeUndefined();
  });

  it("has a style sheet that gives the rows of the settings nothing that makes a layer and no transition of their transform, which would fight the swell", () => {
    const rows = cssRules().filter((rule) => rule.selectors.some((selector) => selector === ".list .item" || selector.startsWith(".list .item.setting") || selector.startsWith(".item.setting")));
    expect(rows.length).toBeGreaterThan(0);
    const layers = new Set(["will-change", "contain", "isolation", "filter", "backdrop-filter", "perspective", "mix-blend-mode", "backface-visibility", "transform", "translate", "scale", "rotate", "animation"]);
    for (const rule of rows) {
      for (const [property, value] of rule.declarations) {
        expect(layers.has(property), `${rule.selectors.join(", ")} declares ${property}: ${value}`).toBe(false);
        if (property === "transition") expect(value, `${rule.selectors.join(", ")}: transition: ${value}`).not.toMatch(/\b(transform|scale|all)\b/);
      }
    }
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The lines that come in on their turns

describe("an item that comes in on its turn", () => {
  it("is set off STAGGER_STEP after the one before it, from STAGGER_RISE px below and transparent, as every group of the web interface is", () => {
    const firsts: number[] = [];
    for (let index = 0; index < STAGGER_MAX; index++) {
      const item = node(page, "div");
      const entrance = played(comeIn(item as unknown as Element, index));
      expect(entrance.options.delay).toBe(index * STAGGER_STEP);
      expect(entrance.options.fill).toBe("backwards");
      firsts.push(numbersOf(entrance.keyframes[0], "transform")[0]);
      expect(numbersOf(entrance.keyframes[0], "opacity")).toEqual([0]);
      expect(numbersOf(last(entrance.keyframes), "opacity")).toEqual([1]);
    }
    expect(firsts).toEqual(Array(STAGGER_MAX).fill(STAGGER_RISE));
  });

  it("is in its place from the start where it comes after the eighth, and for a person who asks for less motion", () => {
    expect(comeIn(node(page, "div") as unknown as Element, STAGGER_MAX)).toBeUndefined();
    expect(comeIn(node(page, "div") as unknown as Element, -1)).toBeUndefined();
    less = true;
    const item = node(page, "div");
    expect(comeIn(item as unknown as Element, 0)).toBeUndefined();
    expect(item.animations).toEqual([]);
    expect(comeIn(null, 0)).toBeUndefined();
  });

  it("comes in once, however many times the template that makes it draws it again", () => {
    const item = node(page, "div");
    const ref = refsOf(onTurn(3))[0];
    ref(item as unknown as Element);
    ref(item as unknown as Element);
    refsOf(onTurn(3))[0](item as unknown as Element);
    ref(undefined);
    expect(item.animations).toHaveLength(1);
    expect(item.animations[0].options.delay).toBe(3 * STAGGER_STEP);
  });
});

/** The notes of a release of ten lines with a blank one between two paragraphs, of which the last says that there is more. */
const release = (): Release => ({
  current: "1.0.0",
  version: "9.9.9",
  newer: true,
  page: "https://github.com/version-fox/vfox-plus/releases/tag/v9.9.9",
  truncated: true,
  notes: ["## What is new", "- Springs on every page", "- Rows that pulse", "- Backups that can be undone", "", "## Fixes", "- The proxy field", "- Dark mode in the tray", "- Hosts of SSH", "- The notes of a release"],
});

const sheetOpened = () => vi.mocked(openSheet).mock.lastCall![0] as Sheet;

describe("the notes of a release", () => {
  it("come in as the sheet opens, a line after another: the first eight, STAGGER_STEP apart, and the blank line between paragraphs and the note that there is more take no turn", () => {
    openNotes(release());
    const body = sheetOpened().body(() => {});
    const shown = drawn(body);
    expect(shown).toContain("noteline");
    expect(shown).toContain("The page of the release has the rest.");
    const lines = placed(body);
    // Nine lines of text; the blank one and the note that there is more are none of them.
    expect(lines).toHaveLength(9);
    expect(lines.map((line) => line.animations[0]?.options.delay)).toEqual([0, 1, 2, 3, 4, 5, 6, 7, undefined].map((turn) => (turn === undefined ? undefined : turn * STAGGER_STEP)));
    for (const line of lines.slice(0, STAGGER_MAX)) {
      expect(numbersOf(line.animations[0].keyframes[0], "transform")).toEqual([STAGGER_RISE]);
    }
    expect(lines[STAGGER_MAX].animations).toEqual([]);
  });

  it("are in their places at once for a person who asks for less motion", () => {
    less = true;
    openNotes(release());
    for (const line of placed(sheetOpened().body(() => {}))) expect(line.animations).toEqual([]);
  });

  it("stay where they are when the sheet is drawn again, as it is for each change of the page", () => {
    openNotes(release());
    const lines = placed(sheetOpened().body(() => {}));
    const again = refsOf(sheetOpened().body(() => {}));
    again.forEach((ref, at) => ref(lines[at] as unknown as Element));
    for (const line of lines.slice(0, STAGGER_MAX)) expect(line.animations).toHaveLength(1);
  });
});

describe("the preview of a backup", () => {
  const differences = Array.from({ length: 10 }, (_, at) => ({ field: "setting" + at, was: "a", now: "b" }));
  const file = (text: string) => ({ text: async () => text }) as File;

  it("has the lines of what would change come in as the sheet opens, in turn, the first eight", async () => {
    vi.mocked(api).mockResolvedValue({ differences, applied: false });
    await importSettings(file("{}"), () => {});
    const lines = placed(sheetOpened().body(() => {}));
    expect(lines).toHaveLength(differences.length);
    expect(lines.map((line) => line.animations[0]?.options.delay)).toEqual(
      differences.map((_, at) => (at < STAGGER_MAX ? at * STAGGER_STEP : undefined)),
    );
    for (const line of lines.slice(0, STAGGER_MAX)) expect(numbersOf(line.animations[0].keyframes[0], "transform")).toEqual([STAGGER_RISE]);
  });

  it("has none where there is nothing to change, and says so", async () => {
    vi.mocked(api).mockResolvedValue({ differences: [], applied: false });
    await importSettings(file("{}"), () => {});
    const body = sheetOpened().body(() => {});
    expect(drawn(body)).toContain("Nothing changes.");
    expect(refsOf(body)).toEqual([]);
  });

  it("is in its place at once for a person who asks for less motion", async () => {
    less = true;
    vi.mocked(api).mockResolvedValue({ differences, applied: false });
    await importSettings(file("{}"), () => {});
    for (const line of placed(sheetOpened().body(() => {}))) expect(line.animations).toEqual([]);
  });

  it("has the bar that takes it back come in with the action that pulses, which the snack bar does itself", async () => {
    vi.mocked(api).mockResolvedValue({ differences, applied: false });
    await importSettings(file("{}"), () => {});
    vi.mocked(api).mockResolvedValue({ differences: [], applied: true });
    await (allBound(sheetOpened().body(() => {}), 'id="backupApply"', "@click=")[0] as () => Promise<void>)();
    // The bar is the one of surfaces.ts (it comes in on the fast spatial spring, and its action pulses: tested there): the page asks
    // for it with the action that takes the import back.
    expect(vi.mocked(snack).mock.lastCall!.slice(0, 2)).toEqual(["Settings imported.", "Undo"]);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// The settings page

/** The handlers of the choices of the segments, in the order of the page: the theme, the animation, the language of the application, the language of the page. */
const choices = () => allBound(settingsPage(), "data-l=", "@click=") as ((event?: unknown) => void)[];
const [THEME, MOTION, LANGUAGE, PAGE_LANGUAGE] = [0, 3, 6, 9];

describe("the links of the About group", () => {
  it("lift while the pointer is over them or the keyboard has them: the three that open a place, and the release row, which clips, does not", () => {
    const links = refsOf(settingsPage());
    expect(links).toHaveLength(3);
    for (const ref of links) {
      const link = node(page, "a", "item setting");
      ref(link as unknown as Element);
      // A listener for the pointer coming and going and one for the keyboard, and the layer of the shadow that fades in.
      expect(link.listenerCount()).toBe(4);
      expect(link.children).toHaveLength(1);
      link.dispatch("pointerenter", { pointerType: "mouse" });
      expect(link.playing.length).toBeGreaterThan(0);
      const rise = link.animations.find((one) => one.keyframes.some((frame) => String(frame.transform ?? "").includes("translateY")))!;
      const risen = walk(rise, "transform");
      expect(Math.min(...risen)).toBeLessThan(-LIFT_RISE + 0.01);
      expect(last(risen)).toBe(-LIFT_RISE);
    }
  });
});

describe("a choice of the settings", () => {
  it("of the animation that changes pulses the icon of its row, and one that is made again does not", () => {
    const changed = aRow();
    choices()[MOTION + 1]({ currentTarget: changed.control });
    expect(pulsed(changed)).toBe(1);
    expect(chooseMotion).toHaveBeenCalledWith("full");
    // The page follows the system until a choice is made: choosing that again changes nothing.
    const again = aRow();
    choices()[MOTION]({ currentTarget: again.control });
    expect(pulsed(again)).toBe(0);
  });

  it("of the language of the page that changes pulses the icon of its row, and one that is made again does not", () => {
    const changed = aRow();
    choices()[PAGE_LANGUAGE + 2]({ currentTarget: changed.control });
    expect(pulsed(changed)).toBe(1);
    // The language that was chosen is the one that is chosen now: pressing it again changes nothing.
    const again = aRow();
    choices()[PAGE_LANGUAGE + 2]({ currentTarget: again.control });
    expect(pulsed(again)).toBe(0);
  });

  it("of the language of the application pulses the icon of its row as it is chosen, before the computer has answered", () => {
    const made = aRow();
    choices()[LANGUAGE + 1]({ currentTarget: made.control });
    expect(pulsed(made)).toBe(1);
    expect(api).toHaveBeenCalledWith("/api/settings", { method: "PUT", body: JSON.stringify({ language: "english" }) });
  });

  it("of the theme is made by fading the colours of the page, and pulses the icon of its row", () => {
    const made = aRow();
    choices()[THEME + 2]({ currentTarget: made.control });
    expect(fadeColours).toHaveBeenCalledTimes(1);
    // The change of the colours, and once they have faded, the same again, which tells what draws on a canvas.
    expect(vi.mocked(chooseTheme).mock.calls).toEqual([["dark"], ["dark"]]);
    expect(pulsed(made)).toBe(1);
  });

  it("of the theme that is chosen again changes nothing that is seen, and pulses nothing", () => {
    const made = aRow();
    choices()[THEME]({ currentTarget: made.control });
    expect(pulsed(made)).toBe(0);
  });

  it("pulses nothing where the person asks for less motion, and the choice is taken at once", () => {
    less = true;
    const made = aRow();
    choices()[THEME + 2]({ currentTarget: made.control });
    choices()[MOTION + 2]({ currentTarget: made.control });
    expect(pulsed(made)).toBe(0);
    expect(made.row.animations).toEqual([]);
    expect(chooseMotion).toHaveBeenCalledWith("reduced");
    expect(chooseTheme).toHaveBeenCalledWith("dark");
  });
});

describe("the switches of the connections", () => {
  const web = { remote: true, port: 8369, error: "", listening: true, addresses: ["192.168.1.20"], publicAddress: "", fingerprint: "C1:32:60", lightweight: false };
  const switches = () => allBound(settingsPage(), 'role="switch"', "@click=") as ((event?: unknown) => Promise<void>)[];

  beforeEach(() => {
    state.web = { ...web };
    vi.mocked(api).mockImplementation(async (path: string, init?: RequestInit) => (path === "/api/web" && init?.method === "PUT" ? { ...state.web, ...JSON.parse(String(init.body)) } : {}));
  });

  it("pulse the icon of the lightweight mode as the switch is turned, which the page shows at once", async () => {
    const made = aRow();
    const turned = switches()[1]({ currentTarget: made.control });
    // The pulse is the first thing that the turn does, before the computer has answered.
    expect(pulsed(made)).toBe(1);
    await turned;
    expect(state.web?.lightweight).toBe(true);
    expect(pulsed(made)).toBe(1);
  });

  it("pulse nothing where no row is given, as a handler that is called with no event is", async () => {
    await switches()[1]();
    expect(state.web?.lightweight).toBe(true);
  });
});

describe("a setting that the computer changes", () => {
  const computer = { vfoxExecutable: "/usr/bin/vfox", extraEnvironment: { FOO: "bar" } as Record<string, string>, language: "system" };
  let vfox: ReturnType<typeof aRow>;
  let variables: ReturnType<typeof aRow>;

  const read = async () => {
    vi.mocked(api).mockImplementation(async (path: string) => (path === "/api/settings" ? { ...computer } : {}));
    settingsChanged();
    reconcileSettings();
    await vi.waitFor(() => expect(api).toHaveBeenCalledWith("/api/settings"));
    await new Promise((resolve) => setTimeout(resolve, 0));
  };

  beforeEach(() => {
    vfox = aRow("vfoxRow");
    variables = aRow("envRow");
  });

  it("pulses its row once it is read again and is not what it was, and not when it is read for the first time or is what it was", async () => {
    await read();
    expect([pulsed(vfox), pulsed(variables)]).toEqual([0, 0]);
    await read();
    expect([pulsed(vfox), pulsed(variables)]).toEqual([0, 0]);
    computer.vfoxExecutable = "/opt/vfox/vfox";
    await read();
    expect(pulsed(vfox)).toBe(1);
    expect(pulsed(variables)).toBe(0);
    computer.extraEnvironment = { OTHER: "1" };
    await read();
    expect(pulsed(variables)).toBe(1);
    expect(pulsed(vfox)).toBe(1);
  });

  it("pulses nothing where the person asks for less motion", async () => {
    await read();
    less = true;
    computer.vfoxExecutable = "/somewhere/else/vfox";
    await read();
    expect(pulsed(vfox)).toBe(0);
    expect(vfox.row.animations).toEqual([]);
  });
});

describe("a key of the configuration of vfox", () => {
  const entry = { Key: "proxy.enable", Value: "false" };
  let keyRow: ReturnType<typeof aRow>;

  beforeEach(() => {
    entry.Value = "false";
    state.inventory = { config: { value: [entry] } } as unknown as typeof state.inventory;
    keyRow = aRow();
    keyRow.row.setAttribute("data-config", entry.Key);
    keyRow.row.dataset.config = entry.Key;
    // vfox says what it has once the page asks again, which is what was written.
    vi.mocked(api).mockImplementation(async (_path: string, init?: RequestInit) => {
      if (init?.method === "PUT") entry.Value = JSON.parse(String(init.body)).value;
      if (init?.method === "DELETE") entry.Value = "false";
      return {};
    });
  });

  it("that is set pulses the icon of its row as the page shows the value, once", async () => {
    const taken = setConfig(entry.Key, "true");
    expect(pulsed(keyRow)).toBe(1);
    await taken;
    expect(pulsed(keyRow)).toBe(1);
  });

  it("that is set to the value that it has does not pulse", async () => {
    await setConfig(entry.Key, "false");
    expect(pulsed(keyRow)).toBe(0);
  });

  it("that is taken back to its default pulses once vfox says what its default is, if that is not what it was", async () => {
    entry.Value = "true";
    const reset = setConfig(entry.Key, null);
    // Nothing is shown before vfox answers: the value of a default is not known.
    expect(pulsed(keyRow)).toBe(0);
    await reset;
    expect(pulsed(keyRow)).toBe(1);
  });

  it("pulses nothing where the person asks for less motion", async () => {
    less = true;
    await setConfig(entry.Key, "true");
    expect(pulsed(keyRow)).toBe(0);
    expect(keyRow.row.animations).toEqual([]);
    expect(entry.Value).toBe("true");
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// A key of the configuration that changes where the page did not change it

// The page learns of a change that a terminal, the application or another device made as it reads the inventory (main.ts hands
// pulseChangedKeys to onInventory, which these tests do by hand where they read), and a key that the page changes itself shows the new value at once.
describe("a key of the configuration of vfox that changes on the computer", () => {
  const key = { Key: "legacyVersionFile.enable", Value: "false" };
  const folder = { Key: "storage.sdkPath", Value: "" };
  let keyRow: ReturnType<typeof aRow>;
  let folderRow: ReturnType<typeof aRow>;

  const rowFor = (entry: { Key: string }) => {
    const made = aRow();
    made.row.setAttribute("data-config", entry.Key);
    made.row.dataset.config = entry.Key;
    return made;
  };
  /** The inventory that the page reads: what vfox says of the keys that it is given. */
  const inventoryOf = (...entries: { Key: string; Value: string }[]) => {
    state.inventory = { config: { value: entries.map((entry) => ({ ...entry })) } } as unknown as typeof state.inventory;
  };
  const says = (entry: { Key: string; Value: string }, value: string) => {
    entry.Value = value;
    inventoryOf(key, folder);
    pulseChangedKeys();
  };

  beforeEach(() => {
    key.Value = "false";
    folder.Value = "";
    inventoryOf(key, folder);
    keyRow = rowFor(key);
    folderRow = rowFor(folder);
    vi.mocked(loadInventory).mockReset();
    vi.mocked(confirmDlg).mockReset().mockResolvedValue(true);
  });

  it("pulses its row once the inventory says that it changed, and not again as the inventory is read as it was", () => {
    // What the page was drawn with: the rows are made with it.
    pulseChangedKeys();
    expect([pulsed(keyRow), pulsed(folderRow)]).toEqual([0, 0]);
    says(key, "true");
    expect([pulsed(keyRow), pulsed(folderRow)]).toEqual([1, 0]);
    // The pulse has ended, so that a pulse that was wrongly asked for now would play: none is asked for.
    settle(keyRow);
    pulseChangedKeys();
    says(key, "true");
    expect([pulsed(keyRow), pulsed(folderRow)]).toEqual([1, 0]);
    says(key, "false");
    expect(pulsed(keyRow)).toBe(2);
  });

  it("is no change of its row where it is looked at for the first time: not for the page that is drawn, nor for a key that comes with an inventory", () => {
    key.Value = "true";
    inventoryOf(key);
    pulseChangedKeys();
    expect(pulsed(keyRow)).toBe(0);
    // The key that vfox did not list before it lists now.
    inventoryOf(key, { ...folder, Value: "/data/sdks" });
    pulseChangedKeys();
    expect(pulsed(folderRow)).toBe(0);
    // The key that vfox stopped listing, and lists again with another value, is made again with it.
    inventoryOf(key);
    pulseChangedKeys();
    inventoryOf(key, { ...folder, Value: "/other" });
    pulseChangedKeys();
    expect(pulsed(folderRow)).toBe(0);
  });

  it("is no change where the configuration is not read: the rows are not drawn with a value, and what comes is the first that they show", () => {
    pulseChangedKeys();
    state.inventory = { config: { value: null, loading: true } } as unknown as typeof state.inventory;
    pulseChangedKeys();
    state.inventory = null;
    pulseChangedKeys();
    says(key, "true");
    expect(pulsed(keyRow)).toBe(1);
    state.inventory = { config: { value: null, loading: true } } as unknown as typeof state.inventory;
    pulseChangedKeys();
    settle(keyRow);
    inventoryOf(key, folder);
    pulseChangedKeys();
    expect([pulsed(keyRow), pulsed(folderRow)]).toEqual([1, 0]);
  });

  it("is no change of the keys of another environment, which the settings forget as they show it", () => {
    pulseChangedKeys();
    forgetSettings();
    says(key, "true");
    expect(pulsed(keyRow)).toBe(0);
    // Where the environment changes without the settings forgetting, what was seen of the one before is not what the next one is held to.
    state.environment = "devcontainer";
    says(key, "false");
    expect(pulsed(keyRow)).toBe(0);
    says(key, "true");
    expect(pulsed(keyRow)).toBe(1);
    state.environment = "";
  });

  it("pulses the row of the folder of the versions as its setting changes, and not for the folder that vfox says once the row is made", () => {
    pulseChangedKeys();
    // vfox says where it puts the versions where nothing is set, once the row is drawn: the setting is what it was.
    state.storage = { ...state.storage, value: { path: "/home/u/.vfox/sdks" }, stale: false };
    pulseChangedKeys();
    expect(pulsed(folderRow)).toBe(0);
    // The versions are moved, as a task of the computer does, and the setting is the folder that they were moved to.
    says(folder, "/data/sdks");
    state.storage = { ...state.storage, value: { path: "/data/sdks" } };
    pulseChangedKeys();
    expect([pulsed(folderRow), pulsed(keyRow)]).toEqual([1, 0]);
  });

  it("pulses nothing where the person asks for less motion, and not later for what changed then", () => {
    pulseChangedKeys();
    less = true;
    says(key, "true");
    expect(pulsed(keyRow)).toBe(0);
    expect(keyRow.row.animations).toEqual([]);
    less = false;
    pulseChangedKeys();
    expect(pulsed(keyRow)).toBe(0);
  });

  it("pulses nothing for a row that is not drawn, such as where another page is shown, and the page that comes is made with the value", () => {
    pulseChangedKeys();
    keyRow.row.detached = true;
    says(key, "true");
    expect(pulsed(keyRow)).toBe(0);
    keyRow.row.detached = false;
    pulseChangedKeys();
    expect(pulsed(keyRow)).toBe(0);
  });

  // The inventory that says the value that the page asked for is read after the page showed it: the row pulsed then, and does not again.
  it("that the page sets pulses once as it shows the value, however late the inventory that says it is read", async () => {
    vi.mocked(loadInventory).mockImplementation(async () => {
      // vfox answered after the pulse had ended, and the inventory is read as the page reads it.
      settle(keyRow);
      inventoryOf({ ...key, Value: "true" }, folder);
      pulseChangedKeys();
      return null;
    });
    await setConfig(key.Key, "true");
    expect(pulsed(keyRow)).toBe(1);
  });

  it("that vfox refuses goes back to the value that it had, which its row pulses with, and a message says why", async () => {
    vi.mocked(api).mockRejectedValue(new ApiError("vfox said no", 400));
    const asked = setConfig(key.Key, "true");
    expect(pulsed(keyRow)).toBe(1);
    settle(keyRow);
    await expect(asked).resolves.toBe(false);
    expect(pulsed(keyRow)).toBe(2);
  });

  it("is saved as the mirror of GitHub once, and the row pulses as the inventory says the mirror, and not as it is read again", async () => {
    const mirror = { Key: "github.baseUrl", Value: "" };
    inventoryOf(mirror);
    const mirrorRow = rowFor(mirror);
    pulseChangedKeys();
    vi.mocked(api).mockImplementation(async (_path: string, init?: RequestInit) => {
      if (init?.method === "PUT") mirror.Value = JSON.parse(String(init.body)).value;
      return {};
    });
    vi.mocked(loadInventory).mockImplementation(async () => {
      settle(mirrorRow);
      inventoryOf(mirror);
      pulseChangedKeys();
      return null;
    });
    openGithubMirror("");
    const dialog = vi.mocked(openSheet).mock.lastCall![0] as Sheet;
    const body = dialog.body(() => {});
    (bound(body, 'id="githubIn"', "@input=") as (event: unknown) => void)({ target: { value: GITHUB_MIRROR } });
    await (bound(dialog.body(() => {}), "<form", "@submit=") as (event: unknown) => Promise<void>)({ preventDefault: () => {} });
    expect(api).toHaveBeenCalledWith("/api/config", { method: "PUT", body: JSON.stringify({ key: "github.baseUrl", value: GITHUB_MIRROR }) });
    expect(pulsed(mirrorRow)).toBe(1);
    settle(mirrorRow);
    pulseChangedKeys();
    expect(pulsed(mirrorRow)).toBe(1);
  });
});

// ---------------------------------------------------------------------------------------------------------------------
// How other devices connect, as the computer or another device changes it

describe("a setting of how other devices connect that the computer changes", () => {
  const web: WebState = { remote: true, port: 8369, error: "", listening: true, addresses: ["192.168.1.20"], publicAddress: "", fingerprint: "C1:32:60", lightweight: false };
  let devices: ReturnType<typeof aRow>;
  let port: ReturnType<typeof aRow>;
  let light: ReturnType<typeof aRow>;

  /** The page reads what the computer says of the connections, as it does as the application says that they changed. */
  const readWeb = async (says: WebState) => {
    vi.mocked(api).mockImplementation(async (path: string) => (path === "/api/web" ? { ...says } : {}));
    loadWeb();
    await vi.waitFor(() => expect(state.web).toEqual(says));
    await new Promise((resolve) => setTimeout(resolve, 0));
  };
  const rowWith = (id: string) => {
    const made = aRow();
    made.control.setAttribute("id", id);
    return made;
  };
  const counts = () => [pulsed(devices), pulsed(port), pulsed(light)];

  beforeEach(() => {
    devices = rowWith("webRemote");
    port = rowWith("webPort");
    light = rowWith("webLight");
  });

  it("pulses its row once it is read again and is not what it was, and not when it is read for the first time or is what it was", async () => {
    await readWeb(web);
    expect(counts()).toEqual([0, 0, 0]);
    await readWeb({ ...web });
    expect(counts()).toEqual([0, 0, 0]);
    await readWeb({ ...web, lightweight: true });
    expect(counts()).toEqual([0, 0, 1]);
    for (const made of [devices, port, light]) settle(made);
    await readWeb({ ...web, lightweight: true, port: 9000 });
    expect(counts()).toEqual([0, 1, 1]);
    for (const made of [devices, port, light]) settle(made);
    await readWeb({ ...web, lightweight: true, port: 9000, listening: false, error: "address in use", addresses: [] });
    expect(counts()).toEqual([0, 1, 1]);
    await readWeb({ ...web, lightweight: false, port: 9000 });
    expect(counts()).toEqual([0, 1, 2]);
  });

  it("pulses the switch of the other devices as they are turned on or off on the computer, and the port that goes with them does not", async () => {
    await readWeb(web);
    // The port goes with the other devices, and is made and taken away with them: it is no change of its own.
    await readWeb({ ...web, remote: false, port: 7000 });
    expect(counts()).toEqual([1, 0, 0]);
    settle(devices);
    await readWeb({ ...web, remote: true, port: 7001 });
    expect(counts()).toEqual([2, 0, 0]);
  });

  it("pulses nothing where the person asks for less motion", async () => {
    await readWeb(web);
    less = true;
    await readWeb({ ...web, lightweight: true, remote: false });
    expect(counts()).toEqual([0, 0, 0]);
    expect(light.row.animations).toEqual([]);
  });

  it("pulses nothing where the page has no such row, such as where another page is shown", async () => {
    for (const made of [devices, port, light]) made.row.detached = true;
    await readWeb(web);
    await readWeb({ ...web, lightweight: true, remote: false });
    expect(counts()).toEqual([0, 0, 0]);
  });

  it("does not pulse again, once the person turned the switch, as the computer says what it was turned to", async () => {
    state.web = { ...web };
    // The computer takes the change, and says what it holds when it is asked.
    vi.mocked(api).mockImplementation(async (path: string, init?: RequestInit) =>
      path === "/api/web" && init?.method === "PUT" ? { ...state.web, ...JSON.parse(String(init.body)) } : {},
    );
    await (allBound(settingsPage(), 'role="switch"', "@click=")[1] as (event?: unknown) => Promise<void>)({ currentTarget: light.control });
    expect(state.web?.lightweight).toBe(true);
    expect(pulsed(light)).toBe(1);
    settle(light);
    await readWeb({ ...web, lightweight: true });
    expect(pulsed(light)).toBe(1);
  });
});
