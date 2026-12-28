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

// The plugins are awake when they are touched (docs/en/dev/design-system.md#awake-on-touch), as the desktop's and the phone's pages
// of them are (mygo/ui/pages/toolchain_motion.go, which holds these numbers too, and the tests of both keep them equal):
//
//   - the rows of a list of plugins, of the versions to download and the cards of the registry rise into place one after the other, the
//     first eight, as they are listed (`riseIn`), and the rows of a tab come in from the side that the tab is on (`slideIn`): from the
//     end for the options, which are after the versions, and from the start for the versions that they are before; the rows of the tab
//     that goes leave to the other side, each at the turn of the row that comes in its place (`slideOut`, which tab-motion.ts plays);
//   - the mark of a version that has become the global one is stamped on: it grows from half of its size on the quick spring of space,
//     which goes a little past it, while it fades in (`stamp`);
//   - the button that uses a version is filled across as it is pressed, and the row shows the work once the fill has crossed (`wipe`);
//   - the progress of an installation comes in from the end, and the check that it ends in is stamped on where it was.
//
// Nothing runs at rest. Each motion is a Web Animation whose keyframes are the spring itself (spring-frames.ts), which the compositor
// draws with no script, and one that ends is exactly where it goes: no timer, no frame is asked for. A person who asks for less motion
// sees everything in its place. What the style sheet moves of a page that comes (page-motion.ts) is left to it: these motions are for
// what comes while the page is shown.

import { noChange, nothing } from "lit-html";
import { Directive, directive, PartType, type ElementPart, type PartInfo } from "lit-html/directive.js";
import { enter, staggerDelay } from "./motion";
import { unitsOf } from "./page-motion";
import { SPRINGS } from "./spring";
import { clamp01, eased, px, round, springFrames, timeOf } from "./spring-frames";
import { lessMotion } from "./transition";

// ---------------------------------------------------------------------------------------------------------------------
// The numbers of the desktop (mygo/ui/pages/toolchain_motion.go), one per line: the Go tests read this file.

/** How far to the side of its place a row starts as a tab brings it, in pixels. */
export const SIDE_FROM = 24;
/** How large a mark that is stamped on is as it starts, as a share of its size. */
export const STAMP_FROM = 0.5;
/** How long after the work on a version ended the check that comes is stamped on, in milliseconds. */
export const CHECK_WINDOW = 5000;
/** The radius of the edge that leads the fill of a wipe, in pixels: half of the height of a button. */
export const WIPE_EDGE = 20;

// ---------------------------------------------------------------------------------------------------------------------
// The rows

/**
 * Has the rows of a tab come in from the `side` that the tab is on (1 for the end, -1 for the start, SIDE_FROM pixels from their
 * places), the first STAGGER_MAX of them, STAGGER_STEP apart, each on the default spring of space with its fade on the one of
 * effects. It plays nothing, and gives none, for a person who asks for less motion and for a row that takes no part.
 */
export function slideIn(rows: HTMLElement[], side: number): Animation[] {
  if (lessMotion() || side === 0) return [];
  const spatial = SPRINGS.defaultSpatial;
  const effects = SPRINGS.defaultEffects;
  const duration = timeOf(spatial, effects);
  const playing: Animation[] = [];
  rows.forEach((row, index) => {
    const delay = staggerDelay(index);
    if (delay === undefined || typeof row.animate !== "function") return;
    playing.push(
      row.animate(
        springFrames(duration, (seconds) => ({
          transform: `translateX(${px(side * SIDE_FROM * (1 - eased(spatial, seconds)))})`,
          opacity: round(clamp01(eased(effects, seconds)), 4),
        })),
        // It holds where it starts while it waits for its turn.
        { duration, delay, fill: "backwards" },
      ),
    );
  });
  return playing;
}

/**
 * Has the rows of a tab that goes leave as the rows of the tab that comes (`slideIn`) come: toward the side that the tab that goes is
 * from, which is the opposite of `side` (the side that the tab that comes is on), SIDE_FROM pixels from their places, the first
 * STAGGER_MAX of them, STAGGER_STEP apart, each on the default spring of space with its fade out on the one of effects. A row sets off
 * at the turn of the row that comes in its place, and stays where it is until then, so that the tab is handed over row by row and no
 * row is without one that takes its place. It plays nothing, and gives none, for a person who asks for less motion and for a row that
 * takes no part.
 */
export function slideOut(rows: HTMLElement[], side: number): Animation[] {
  if (lessMotion() || side === 0) return [];
  const spatial = SPRINGS.defaultSpatial;
  const effects = SPRINGS.defaultEffects;
  const duration = timeOf(spatial, effects);
  const playing: Animation[] = [];
  rows.forEach((row, index) => {
    const delay = staggerDelay(index);
    if (delay === undefined || typeof row.animate !== "function") return;
    playing.push(
      row.animate(
        springFrames(duration, (seconds) => ({
          transform: `translateX(${px(-side * SIDE_FROM * eased(spatial, seconds))})`,
          opacity: round(clamp01(1 - eased(effects, seconds)), 4),
        })),
        // It stays as it is while it waits for its turn, and stays gone once it has left, until its copy is taken away.
        { duration, delay, fill: "forwards" },
      ),
    );
  });
  return playing;
}

/** Has the rows of a list that is listed rise into their places, one after the other (`enter` of motion.ts). */
export function riseIn(rows: HTMLElement[]): Animation[] {
  const playing: Animation[] = [];
  rows.forEach((row, index) => {
    const rising = enter(row, index);
    if (rising) playing.push(rising);
  });
  return playing;
}

/** What an element that has just been made brings in: its own children, rising (`rise`), or the rows of the tab that it is, from the `side` (`side`). */
export type Way = "rise" | "side" | "self";

/** Whether a page is coming: its elements come in by themselves (page-motion.ts), and are not to come twice. */
const pageComing = (host: HTMLElement): boolean => !!host.ownerDocument?.documentElement?.dataset?.motion;

/**
 * Plays what `host`, an element that was just made, brings in, once: its children rise, or its rows come from `side`, or it comes
 * from `side` itself, as the progress of an installation does. Nothing plays for a page that is coming, whose elements enter by
 * themselves, nor for a person who asks for less motion.
 */
export function arrive(host: HTMLElement, way: Way, side = 0): Animation[] {
  if (lessMotion() || pageComing(host)) return [];
  switch (way) {
    case "rise":
      return riseIn(Array.from(host.children) as HTMLElement[]);
    case "side":
      return slideIn(unitsOf(host), side);
    case "self":
      return slideIn([host], side);
  }
}

// Each element arrives once, whatever the number of times that the page is drawn.
const arrived = new WeakSet<object>();

/** Plays `arrive` for `host` if it has not played for it before. */
export function arriveOnce(host: HTMLElement, way: Way, side = 0): void {
  if (arrived.has(host)) return;
  arrived.add(host);
  // The rows are made after the element: what it holds is there once the page has drawn.
  queueMicrotask(() => void arrive(host, way, side));
}

class Arrives extends Directive {
  constructor(info: PartInfo) {
    super(info);
    if (info.type !== PartType.ELEMENT) throw new Error("arrives belongs on an element");
  }

  render(_way: Way, _side?: number): typeof nothing {
    return nothing;
  }

  override update(part: ElementPart, [way, side]: [Way, number?]): typeof noChange {
    arriveOnce(part.element as HTMLElement, way, side ?? 0);
    return noChange;
  }
}

/** On an element: what it brings in comes in, once, as the element is made (`arriveOnce`). */
export const arrives = directive(Arrives);

// ---------------------------------------------------------------------------------------------------------------------
// The stamp

/**
 * Has a mark that came be stamped on: it starts at STAMP_FROM of its size and transparent, and settles at its size on the quick
 * spring of space, which goes past it a little, while it fades in on the quick one of effects, which does not. It plays nothing, and
 * gives none, for a person who asks for less motion.
 */
export function stamp(mark: HTMLElement): Animation | undefined {
  if (lessMotion() || typeof mark.animate !== "function") return undefined;
  const spatial = SPRINGS.fastSpatial;
  const effects = SPRINGS.fastEffects;
  const duration = timeOf(spatial, effects);
  return mark.animate(
    springFrames(duration, (seconds) => ({
      transform: `scale(${round(STAMP_FROM + (1 - STAMP_FROM) * eased(spatial, seconds), 5)})`,
      opacity: round(clamp01(eased(effects, seconds)), 4),
    })),
    { duration, fill: "backwards" },
  );
}

// Each mark is stamped on once.
const stampedOn = new WeakSet<object>();

class Stamped extends Directive {
  constructor(info: PartInfo) {
    super(info);
    if (info.type !== PartType.ELEMENT) throw new Error("stamped belongs on an element");
  }

  render(_on: boolean): typeof nothing {
    return nothing;
  }

  override update(part: ElementPart, [on]: [boolean]): typeof noChange {
    const mark = part.element as HTMLElement;
    if (on && !stampedOn.has(mark)) {
      stampedOn.add(mark);
      queueMicrotask(() => void stamp(mark));
    }
    return noChange;
  }
}

/** On an element: it is stamped on, once, as it is made where `on` says that what it marks has just come to be. */
export const stamped = directive(Stamped);

// ---------------------------------------------------------------------------------------------------------------------
// What the pages remember to know what is new

const globals = new Map<string, string>();

/**
 * The version of the plugin `sdk` that has become its global one since the page last drew it, or "" for none. The first drawing of a
 * plugin is no change: its mark is in its place as the page comes.
 */
export function becameGlobal(sdk: string, current: string | undefined): string {
  const was = globals.get(sdk);
  globals.set(sdk, current ?? "");
  return was !== undefined && current && was !== current ? current : "";
}

/** How many plugins have a version that is remembered as their global one, to know which of their versions became it. */
export const globalsKept = (): number => globals.size;

/**
 * Forgets which version was the global one of each plugin that is not among `installed`, the plugins that the list of the installed ones
 * has: a plugin that is not there any more has no version to have become global, and one that comes again comes as new, with a first
 * drawing that is no change, as that of any plugin is, and not as what became of a version of the one that was. What the pages remember is
 * then at most the plugins that are installed, whatever the person looked at. A version that is gone from a plugin that is still there is
 * not forgotten: the next drawing has to say that another has become global in its place.
 */
export function keepGlobals(installed: Iterable<string>): void {
  const names = new Set(installed);
  for (const sdk of globals.keys()) if (!names.has(sdk)) globals.delete(sdk);
}

const worked = new Map<string, number>();

/** Says that work on the version `key` (`plugin@version`) is shown at `now`: its row has a progress. The work that ended before CHECK_WINDOW is forgotten. */
export function noteWork(key: string, now = performance.now()): void {
  for (const [kept, at] of worked) if (now - at >= CHECK_WINDOW) worked.delete(kept);
  worked.set(key, now);
}

/**
 * Whether the work on the version `key` ended not longer than CHECK_WINDOW ago: the check that its row has comes where the progress was. Work
 * that ended longer ago is not kept: it is not recent for any time that comes.
 */
export function workedRecently(key: string, now = performance.now()): boolean {
  const at = worked.get(key);
  if (at === undefined) return false;
  if (now - at < CHECK_WINDOW) return true;
  worked.delete(key);
  return false;
}

/** How many versions have work that the check of their rows still waits for: those noted, and not yet read after the window. */
export const workKept = (): number => worked.size;

/** Forgets what the pages knew of what was new, as the environment changes: what they hold then is no change. */
export function forgetToolchain(): void {
  globals.clear();
  worked.clear();
  holding.clear();
}

// ---------------------------------------------------------------------------------------------------------------------
// The wipe

// Which buttons are being filled: the row that they are in goes on showing them until the fill has crossed.
const filling = new Set<string>();

// The version that was the global one of a plugin as its button was pressed, for as long as the fill crosses.
const holding = new Map<string, string>();

/** Whether the button of the version `key` is being filled, and its row shows it still. */
export const isFilling = (key: string): boolean => filling.has(key);

/**
 * The version that was the global one of the plugin `sdk` ("" for none) as a button of it was pressed, while its fill crosses; none
 * (`undefined`) where no fill does. The page that shows the plugin goes on showing that version as the global one for as long: the
 * version that the button makes global is its row's, and its mark is stamped on once the fill is gone.
 */
export const heldGlobal = (sdk: string): string | undefined => holding.get(sdk);

/**
 * Fills the button that `host` holds across, from its start to its end, as it is pressed: a pill of the colour of what the press makes
 * lies over it and is shown by a clip that opens on the default spring of effects, which does not overshoot (a clip that went past the
 * button would show nothing more), with the mark that `populate` makes in it. The fill is the last that the button shows: `done` is
 * called once it has crossed, and the fill is gone. It plays nothing, and gives none, for a person who asks for less motion.
 */
export function wipe(host: HTMLElement, populate: (fill: HTMLElement) => void, done: () => void): Animation | undefined {
  if (lessMotion() || typeof host.animate !== "function") return undefined;
  const fill = host.ownerDocument.createElement("span");
  fill.className = "wipefill";
  fill.setAttribute("aria-hidden", "true");
  const style = fill.style;
  style.position = "absolute";
  style.inset = "0";
  style.display = "inline-flex";
  style.alignItems = "center";
  style.justifyContent = "center";
  style.borderRadius = "999px";
  style.pointerEvents = "none";
  style.background = "var(--m3-primary)";
  style.color = "var(--m3-on-primary)";
  populate(fill);
  const before = host.style.position;
  host.style.position = "relative";
  host.append(fill);
  const effects = SPRINGS.defaultEffects;
  const duration = timeOf(effects);
  const crossing = fill.animate(
    springFrames(duration, (seconds) => ({
      clipPath: `inset(0px ${round(100 * (1 - clamp01(eased(effects, seconds))), 3)}% 0px 0px round ${WIPE_EDGE}px)`,
    })),
    { duration, fill: "both" },
  );
  const over = () => {
    fill.remove();
    host.style.position = before;
    done();
  };
  crossing.onfinish = over;
  crossing.oncancel = over;
  return crossing;
}

/**
 * Presses the button of the version `key` (`plugin@version`) that `host` holds: the wipe fills it, and the row goes on showing it
 * (`isFilling`) until the fill has crossed, when `redraw` has the row show the work. `was` is the version that the plugin has as its
 * global one now ("" for none): it is shown as that until then (`heldGlobal`). Where nothing plays, the row shows the work at once.
 */
export function holdUse(key: string, host: HTMLElement | null, populate: (fill: HTMLElement) => void, redraw: () => void, was?: string): void {
  if (!host) return;
  const sdk = key.slice(0, Math.max(key.indexOf("@"), 0) || key.length);
  filling.add(key);
  if (was !== undefined) holding.set(sdk, was);
  const release = () => {
    filling.delete(key);
    holding.delete(sdk);
  };
  const crossing = wipe(host, populate, () => {
    release();
    redraw();
  });
  if (!crossing) release();
}
