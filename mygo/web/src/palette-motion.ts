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

// The motion of the command palette (docs/en/dev/design-system.md#the-motion-of-the-frame): it grows from the search button that
// opened it, a container transform, and goes back into it; its results enter one after the other, and the words that the person
// typed are marked in them; and its height follows what it lists. Every motion is a Web Animation whose keyframes are springs
// (spring-frames.ts), so that nothing runs once it is over, and with less motion each is in place at once.

import { SPRINGS, type Spring } from "./spring";
import { clamp01, eased, px, round, springFrames, timeOf } from "./spring-frames";
import { settleTime, STAGGER_MAX, STAGGER_RISE, STAGGER_STEP } from "./motion";
import {
  type Box,
  containFrom,
  DIALOG_FADE_DAMPING,
  DIALOG_FADE_STIFFNESS,
  fadeFrames,
  IN_PLACE,
  type Look,
  lookAt,
  lookFrames,
  type Opener,
  type Springs,
} from "./surfaces";
import { lessMotion } from "./transition";

/** The spring that the palette fades on, with its backdrop: the one of a dialog. */
const FADE: Spring = { damping: DIALOG_FADE_DAMPING, stiffness: DIALOG_FADE_STIFFNESS };
/** The springs of the panel: it moves and scales on the default spatial one, which goes a little past its place, and fades on the slow one of effects. */
const PANEL: Springs = { move: SPRINGS.defaultSpatial, fade: FADE };
const STILL: Look = { x: 0, y: 0, scale: 0, opacity: 0 };

/** Where the palette comes from, and goes back to, where no control opened it (the keys did): a little above its place and a little smaller. */
export const FROM_KEYS: Look = { x: 0, y: -24, scale: 0.96, opacity: 0 };
/** How long after the panel sets off the first of its results does, in milliseconds, so that they come into a palette that has grown. */
export const RESULTS_AFTER = 90;

const boxOf = (element: Element): Box => {
  const box = element.getBoundingClientRect();
  return { left: box.left, top: box.top, width: box.width, height: box.height };
};
const sized = (box: Box): boolean => box.width > 0 && box.height > 0;

const panelOf = (scrim: Element): HTMLElement | null => scrim.querySelector<HTMLElement>(".palette");

/** Whether the panel can play: the browser animates, and the person does not ask for less motion. */
const plays = (element: Element): boolean => typeof element.animate === "function" && typeof element.getBoundingClientRect === "function" && !lessMotion();

/** What plays on the panel that comes, for the closing that takes over from it: whose it is, its look at the start, and when it set off. */
interface Coming {
  scrim: Element;
  from: Look;
  started: number;
}

let coming: Coming | null = null;

const now = (): number => (typeof performance !== "undefined" ? performance.now() : Date.now());

/** The look that the panel of `scrim` has now, where it is still on its way in, which a closing goes on from. An opening of another palette is not its. */
function drawnLook(scrim: Element): Look {
  const flight = coming;
  coming = null;
  if (!flight || flight.scrim !== scrim) return IN_PLACE;
  const seconds = (now() - flight.started) / 1000;
  return seconds >= timeOf(PANEL.move, PANEL.fade) / 1000 ? IN_PLACE : lookAt(PANEL, flight.from, IN_PLACE, STILL, seconds);
}

/**
 * Has the palette that is open grow from the control that opened it, which `opener` says, or come down from a little above its place
 * where no control did: a container transform. The panel moves and scales on the default spatial spring, which goes a little past
 * its place and settles, and fades on a quicker one of effects, so that it is whole while it is still growing. Call it once the panel
 * has its content, as the scrim gets `open`. The backdrop fades by itself (the style sheet). It plays nothing, and gives none, where
 * the panel is not drawn and for a person who asks for less motion.
 */
export function openPanel(scrim: HTMLElement, opener: Opener | null): Animation | undefined {
  const panel = panelOf(scrim);
  if (!panel || !plays(panel)) return undefined;
  const room = boxOf(panel);
  if (!sized(room)) return undefined;
  const from = opener && sized(opener.box) ? containFrom(opener.box, room) : FROM_KEYS;
  const duration = timeOf(PANEL.move, PANEL.fade);
  coming = { scrim, from, started: now() };
  return panel.animate(lookFrames(PANEL, from, IN_PLACE, STILL, duration), { duration, fill: "backwards" });
}

/**
 * Has the palette that is closed go back into the control that opened it, where it is now (and up and away where no control did), fading
 * out: a copy of it plays that, and goes when it is over, while the palette itself is gone at once, as the page needs it to. It goes on
 * from where the panel is where it was still coming. Call it before the scrim loses `open`; it gives false, and does nothing, where the
 * panel cannot play and the caller does what it did before.
 */
export function leavePanel(scrim: HTMLElement, opener: Element | null): boolean {
  const panel = panelOf(scrim);
  if (!panel || !plays(panel) || typeof scrim.cloneNode !== "function" || !scrim.isConnected) return false;
  const room = boxOf(panel);
  if (!sized(room)) return false;
  const from = drawnLook(scrim);
  const copy = scrim.cloneNode(true) as HTMLElement;
  const typed = scrim.querySelectorAll<HTMLInputElement>("input, textarea, select");
  copy.querySelectorAll<HTMLInputElement>("input, textarea, select").forEach((field, at) => {
    field.value = typed[at]?.value ?? "";
  });
  copy.classList.add("leaving", "flying");
  copy.setAttribute("aria-hidden", "true");
  copy.inert = true;
  scrim.after(copy);
  const here = panelOf(copy);
  if (!here) {
    copy.remove();
    return false;
  }
  let to: Look = { ...FROM_KEYS, opacity: 0 };
  if (opener && opener.isConnected) {
    const box = boxOf(opener);
    if (sized(box)) to = containFrom(box, room);
  }
  const duration = timeOf(PANEL.move, PANEL.fade);
  const moving = here.animate(lookFrames(PANEL, from, to, STILL, duration), { duration, fill: "forwards" });
  const fadeTime = settleTime(FADE) * 1000;
  const fading = copy.animate(fadeFrames(FADE, 1, 0, fadeTime), { duration: fadeTime, fill: "forwards", pseudoElement: "::before" });
  let left = 2;
  const done = () => {
    if (--left === 0) copy.remove();
  };
  for (const animation of [moving, fading]) {
    animation.onfinish = done;
    animation.oncancel = done;
  }
  return true;
}

/**
 * Has the results that are new come in, each STAGGER_STEP after the one before it, rising STAGGER_RISE pixels into its place on the default
 * spring of space while it fades in on the one of effects: the first STAGGER_MAX of them, `after` milliseconds after now. What was
 * there stays still. It plays nothing, and gives none, for an element that cannot or for a person who asks for less motion.
 */
export function enterResults(fresh: HTMLElement[], after = 0): Animation[] {
  if (lessMotion()) return [];
  const spatial = SPRINGS.defaultSpatial;
  const effects = SPRINGS.defaultEffects;
  const duration = timeOf(spatial, effects);
  const playing: Animation[] = [];
  fresh.slice(0, STAGGER_MAX).forEach((element, index) => {
    if (typeof element.animate !== "function") return;
    playing.push(
      element.animate(
        springFrames(duration, (seconds) => ({
          transform: `translateY(${px(STAGGER_RISE * (1 - eased(spatial, seconds)))})`,
          opacity: round(clamp01(eased(effects, seconds)), 4),
        })),
        // It holds where it starts while it waits for its turn.
        { duration, delay: after + index * STAGGER_STEP, fill: "backwards" },
      ),
    );
  });
  return playing;
}

/** What plays on the panel to change its height, which the next change takes over from. */
const sizing = new WeakMap<Element, Animation>();

/** The height that the panel is drawn at now, in pixels: where a change of its height goes on from. */
export function heightOf(panel: Element): number {
  return typeof panel.getBoundingClientRect === "function" ? panel.getBoundingClientRect().height : 0;
}

/**
 * Has the panel, whose content changed, go from the height `from` that it was drawn at to the one that the content gives it, on the default
 * spring of space, instead of jumping: the palette follows what it lists. Call it after the change is drawn. A change that is on its way
 * is taken over from where it is drawn. Nothing plays where the height is the same, and for a person who asks for less motion.
 */
export function followHeight(panel: HTMLElement, from: number): Animation | undefined {
  sizing.get(panel)?.cancel();
  sizing.delete(panel);
  if (!plays(panel) || from <= 0) return undefined;
  const to = heightOf(panel);
  if (Math.abs(from - to) < 1) return undefined;
  const spatial = SPRINGS.defaultSpatial;
  const duration = timeOf(spatial);
  const animation = panel.animate(
    springFrames(duration, (seconds) => ({ height: px(from + (to - from) * eased(spatial, seconds)) })),
    { duration },
  );
  sizing.set(panel, animation);
  animation.onfinish = () => {
    if (sizing.get(panel) === animation) sizing.delete(panel);
  };
  return animation;
}

// ---------------------------------------------------------------------------------------------------------------------
// The words that match

const isWordChar = (char: string): boolean => /[\p{L}\p{N}]/u.test(char);

/**
 * The parts of `label` that the words of `query` are in, as [start, end) pairs in the order of the label, none of them overlapping: for
 * each word of the query the first place that starts a word of the label, and else the first place that holds it, whatever the case.
 * The words are told apart by white space and by `@`, as the palette tells a name from its version.
 */
export function highlightRanges(label: string, query: string): [number, number][] {
  const words = query.toLowerCase().split(/[\s@]+/).filter(Boolean);
  const lower = label.toLowerCase();
  const found: [number, number][] = [];
  for (const word of words) {
    let first = -1;
    let at = -1;
    for (let from = 0; (from = lower.indexOf(word, from)) >= 0; from++) {
      if (first < 0) first = from;
      if (from === 0 || !isWordChar(lower[from - 1])) {
        at = from;
        break;
      }
    }
    const start = at >= 0 ? at : first;
    if (start >= 0) found.push([start, start + word.length]);
  }
  found.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const merged: [number, number][] = [];
  for (const range of found) {
    const last = merged[merged.length - 1];
    if (last && range[0] <= last[1]) last[1] = Math.max(last[1], range[1]);
    else merged.push([range[0], range[1]]);
  }
  return merged;
}

/** The pieces of `label` cut at the ranges: the text that is not marked and the text that is, in turn, beginning with the text that is not (empty where the label starts with a mark). */
export function pieces(label: string, ranges: [number, number][]): string[] {
  const parts: string[] = [];
  let from = 0;
  for (const [start, end] of ranges) {
    parts.push(label.slice(from, start), label.slice(start, end));
    from = end;
  }
  parts.push(label.slice(from));
  return parts;
}
