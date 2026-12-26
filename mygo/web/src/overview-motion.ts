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

// The overview that is awake (overview_motion.go of the desktop, on the same numbers): the page settles in part by part as it is
// shown, the view of what is in use gives way to the other on a spring, and the refresh button turns while it works and comes to
// rest upright. All of it is made of the primitives of motion.ts and awake.ts, on the springs of SPRINGS; none of it runs once it has
// settled: a motion is a Web Animation, and what is awake (calm.ts) asks for a frame only while it is touched.
//
//   - The entrance. What the page is made of in the pass that shows it, and what its data brings in the ARRIVAL_WINDOW (1.4 s, the
//     burst of the entrance of awake.ts) after its first part, so that slow data staggers as well, comes in one part after another,
//     numbered in the order that the parts are made in, which is the order of the page: the header 0, the title of the activity 1, its
//     picture 2, the title of what needs attention 3, then each notice and the button that lists them all; the first STAGGER_MAX of
//     them, STAGGER_STEP apart, each from STAGGER_RISE px below its place on the default spatial spring, and fading in on the default
//     effects spring. A part as large as a picture, or as a list, rises and does not fade: the fade of an element that large is a layer
//     that large. What comes later is no part of the arrival: a row grows in by its fold (rows.ts), and the rest is in its place at once.
//   - The view. The view that is chosen comes in over the one that goes, which fades out on the slow effects spring, while it fades in
//     on the same one and rises VIEW_RISE px on the default spatial spring. The view that the page is made with is in its place at once.

import { html, nothing } from "lit-html";
import { ENTRANCE_BURST } from "./awake";
import { calmState, wireCalm } from "./calm";
import { enter, position, settleTime, STAGGER_RISE, staggerDelay } from "./motion";
import { update } from "./render";
import { RowMemory } from "./row-memory";
import { rowClock } from "./rows";
import { SPRINGS, type Spring } from "./spring";
import { lessMotion } from "./transition";
import { turning } from "./icon-turn";

/**
 * How long after the first part of a page was made a part may still be made and come in with it, in milliseconds: the burst of the
 * entrance of a region that is awake (1.4 s), as `kit.Arrivals` of the desktop and the phone (mygo/ui/kit/arrivals.go) holds a part to
 * `kit.EntranceBurst` after the first one. What a page makes as it is shown, and what its data brings in that time (slow data, such
 * as that of a network, still staggers), takes its turn; a part that is made later is none of the arrival of the page. This is not the
 * window of the rows of a list of plugins, which the desktop has of its own (`pages.ArrivalWindow`, 200 ms, in
 * mygo/ui/pages/toolchain_motion.go).
 */
export const ARRIVAL_WINDOW = ENTRANCE_BURST;
/** How far below its place the view that is chosen sets off, in pixels (as the views that arrive do on the desktop and the phone: SwitchView). */
export const VIEW_RISE = 24;

/** How long a frame of a display of 60 Hz is, in milliseconds: the keyframes of a spring are this far apart. */
const FRAME = 1000 / 60;

/** The curve of a spring from 0 to 1, and exactly 1 once it is at rest. */
const eased = (spring: Spring, seconds: number): number => (seconds >= settleTime(spring) ? 1 : position(spring, seconds));

const px = (value: number): string => `${Math.round(value * 1000) / 1000}px`;

/** The keyframes of a motion, one at each frame up to `duration` milliseconds and one at its end, which `at` gives from the time in seconds. */
function frames(duration: number, at: (seconds: number) => Keyframe): Keyframe[] {
  const keyframes: Keyframe[] = [];
  for (let t = 0; t < duration; t += FRAME) keyframes.push({ ...at(t / 1000), offset: t / duration });
  keyframes.push({ ...at(duration / 1000), offset: 1 });
  return keyframes;
}

/**
 * Has the element rise into its place on its turn, as `enter` does and without its fade: STAGGER_RISE px below it, it sets off
 * `index` steps after the first and settles on the default spatial spring. It is for a part as large as a picture or a list, whose fade
 * would be a layer as large. Nothing plays, and none is given, for a part that takes no part (the ninth and the later) and for a
 * person who asks for less motion.
 */
export function rise(element: HTMLElement, index: number): Animation | undefined {
  const delay = staggerDelay(index);
  if (delay === undefined || lessMotion() || typeof element.animate !== "function") return undefined;
  const spatial = SPRINGS.defaultSpatial;
  const duration = settleTime(spatial) * 1000;
  // It holds where it starts while it waits for its turn.
  return element.animate(
    frames(duration, (seconds) => ({ transform: `translateY(${px(STAGGER_RISE * (1 - eased(spatial, seconds)))})` })),
    { duration, delay, fill: "backwards" },
  );
}

// ---------------------------------------------------------------------------------------------------------------------
// The entrance

/** A part of a page: the elements that come in as one, and whether they rise (a picture, a list) and do not fade. */
export interface Part {
  elements: HTMLElement[];
  rises: boolean;
}

/**
 * What of the overview comes in, in the order that the page draws it, which is the order that the parts are numbered in (the desktop
 * numbers them as it builds them): the header of the page, the header of each section, the picture of the installations with the stages
 * in words under it, the tasks that run, each notice that needs attention and the button that lists them all, what is in use, and the
 * last tasks. The terminals are none: they are in their place at once.
 */
export const PARTS = [
  ".pagehead",
  ".group:not(#terminals) > .grouphead",
  // The picture of the installations, with the stages in words under it.
  "#activity",
  "#conveyorSteps",
  "#activityList",
  // The notices that need attention, one part each, and the button that lists all of them.
  "#attentionList > .nrow",
  "#findingsAll",
  // What is in use, as a map or as a list.
  ".views",
  ".mapwait",
  "#recentList",
].join(", ");

/** The parts that rise and do not fade. */
const RISING = ".views, .mapwait, #activity";
/** The part that comes in with the one before it. */
const COMPANION = "#conveyorSteps";

const has = (element: HTMLElement, name: string): boolean => element.classList?.contains(name) ?? false;

/** Whether a part is drawn, and on the screen: one that is not laid out, or is below the screen, takes no number of the page. */
function drawn(element: HTMLElement): boolean {
  if (typeof element.getBoundingClientRect !== "function") return true;
  const box = element.getBoundingClientRect();
  const height = typeof window !== "undefined" ? window.innerHeight : Infinity;
  return box.width > 0 && box.height > 0 && box.top < height;
}

/**
 * The parts of a page that is drawn, in the order of the page. A row that comes or goes by its fold is none: it moves by itself. A part
 * that is not drawn, or is below the screen, is none either.
 */
export function partsOf(root: ParentNode): Part[] {
  const parts: Part[] = [];
  for (const element of root.querySelectorAll<HTMLElement>(PARTS)) {
    if (has(element, "arriving") || has(element, "leaving") || !drawn(element)) continue;
    if (element.matches(COMPANION)) {
      parts[parts.length - 1]?.elements.push(element);
      continue;
    }
    parts.push({ elements: [element], rises: element.matches(RISING) });
  }
  return parts;
}

/** Whether an animation is the entrance of a part that the frame of the page played (page-motion.ts): from STAGGER_RISE px below, held while it waits. */
export function framed(animation: Animation): boolean {
  const effect = animation.effect as KeyframeEffect | null;
  if (!effect || typeof effect.getKeyframes !== "function" || typeof effect.getTiming !== "function") return false;
  if (effect.getTiming().fill !== "backwards") return false;
  const start = effect.getKeyframes()[0]?.transform;
  // The first keyframe is `translateY(12px)`, in whatever form the browser gives back what it was given.
  const rises = typeof start === "string" ? /^translateY\(\s*(-?\d+(?:\.\d+)?)px\s*\)$/.exec(start) : null;
  return rises !== null && Math.abs(Number(rises[1]) - STAGGER_RISE) < 0.01;
}

/** Whether the pages are moved as a whole by the style sheet (`enter-forward` and the like), which a browser with no view transitions does: their parts then stay as they are. */
function moved(root: HTMLElement): boolean {
  return /(^|\s)enter-/.test(root.parentElement?.className ?? "");
}

/** The parts of one page that come in together, numbered in the order that they are made in. */
export class Arrivals {
  private first = -Infinity;
  private made = 0;
  private entered = new WeakSet<Element>();
  private moves = true;

  constructor(private readonly clock: () => number = () => performance.now()) {}

  /** A page is shown: nothing of it has come yet. `moves` says whether it comes in by its parts (a page that shares an axis with the one before it has the frame move its elements). */
  begin(moves = true): void {
    this.first = -Infinity;
    this.made = 0;
    this.entered = new WeakSet();
    this.moves = moves;
  }

  /** How many parts were numbered, which the tests read. */
  get numbered(): number {
    return this.made;
  }

  /**
   * Has the parts that are new come in on their turn, and gives what plays. A part is made once, whatever number of times the page is
   * drawn again (lit-html keeps its nodes). The first of them sets the time, and a part that is made after ARRIVAL_WINDOW milliseconds
   * of it, and one that comes after the STAGGER_MAX first, are in their places from the start.
   */
  play(parts: Part[]): Animation[] {
    const playing: Animation[] = [];
    for (const part of parts) {
      if (part.elements.every((element) => this.entered.has(element))) continue;
      for (const element of part.elements) this.entered.add(element);
      const now = this.clock();
      if (this.made === 0) this.first = now;
      const index = this.made++;
      if (!this.moves || now - this.first > ARRIVAL_WINDOW) continue;
      for (const element of part.elements) {
        const animation = part.rises ? rise(element, index) : enter(element, index);
        if (animation) playing.push(animation);
      }
    }
    return playing;
  }
}

const arrivals = new Arrivals();

/**
 * Has the page that was drawn come in, as the page that is shown (`first`) or as what a drawing added to it within the window of its
 * first part. `motion` is how the frame changes the page (`dataset.motion` of the document): the page that comes from another
 * destination, or the first one, comes in by its parts; one that shares an axis with the page before it (forward, back, the
 * details beside a list) is moved by the frame, element by element, and is left alone.
 */
export function arrive(root: HTMLElement, first: boolean, motion: string | undefined, own: Arrivals = arrivals): Animation[] {
  if (first) {
    const moves = (motion === undefined || motion === "destination") && !lessMotion() && !moved(root);
    own.begin(moves);
    // The frame brought the parts in as units of its own; the page does it by its own parts, in their own order.
    if (moves && typeof root.getAnimations === "function") for (const animation of root.getAnimations({ subtree: true })) if (framed(animation)) animation.cancel();
  }
  return own.play(partsOf(root));
}

// ---------------------------------------------------------------------------------------------------------------------
// The view of what is in use

/** The views of what is in use. */
export type Shown = "map" | "list";

/** The views as the page draws them: the one that is shown, and the one that is on its way out. */
export class ViewMemory {
  /** The view of the last drawing, and the view that leaves, and whether the way in and the way out have yet to be played. */
  shown: Shown | null = null;
  leaving: Shown | null = null;
  private pending = false;
  private episode = 0;

  /** The page shows another environment, or is shown: it is made with the view that it shows, which is in its place. */
  forget(): void {
    this.shown = null;
    this.leaving = null;
    this.pending = false;
    this.episode++;
  }

  /** The page is drawn showing `view`; the view that it showed before goes, unless motion is off, which changes it at once. */
  show(view: Shown, still: boolean): void {
    if (this.shown !== null && this.shown !== view && !still) {
      this.leaving = this.shown;
      this.pending = true;
      this.episode++;
    } else if (still) {
      this.leaving = null;
      this.pending = false;
    }
    // A view that comes back while the other is leaving is no longer one that leaves.
    if (this.leaving === view) this.leaving = null;
    this.shown = view;
  }

  /** Takes what is to be played, once: the way in of the view that was chosen and the way out of the one that goes. */
  take(): { now: Shown; out: Shown | null; episode: number } | null {
    if (!this.pending || this.shown === null) return null;
    this.pending = false;
    return { now: this.shown, out: this.leaving, episode: this.episode };
  }

  /** The view that goes has gone: it is not kept any more, unless another change came meanwhile. */
  done(episode: number): boolean {
    if (episode !== this.episode || this.leaving === null) return false;
    this.leaving = null;
    return true;
  }
}

const views = new ViewMemory();

// The page that is shown, as a visit: it begins as the frame has every list forget what it drew, which it does as the page changes or
// shows another environment (forgetRows of row-memory.ts); the first drawing after that is the page that is shown.
function visits(): () => boolean {
  const marker = new RowMemory<null>(rowClock);
  return () => {
    const first = !marker.drawing;
    marker.draw([{ key: "page", value: null }]);
    return first;
  };
}

const overviewVisit = visits();
const noticesVisit = visits();

/** Whether this drawing is the first of a visit of the page: the page has just been shown, and is made with the view that it shows. */
export function beginVisit(): boolean {
  const first = overviewVisit();
  if (first) views.forget();
  return first;
}

/** Whether this drawing of the page of the notices is the first of a visit of it, which wakes the badge of a page with none. */
export const beginNoticesVisit = noticesVisit;

/**
 * The views of what is in use, as a map or as a list: the one that is shown, and, for as long as it takes to fade, the one that was
 * shown before it, over it and out of the reach of the pointer and of assistive technology. Each view has a place of its own, so that
 * its element is kept and not made again where the other one comes.
 */
export function inUseViews(view: Shown, draw: (view: Shown) => unknown) {
  views.show(view, lessMotion());
  const place = (which: Shown) => {
    const leaving = views.leaving === which;
    if (views.shown !== which && !leaving) return nothing;
    return html`<div class=${leaving ? "viewslot leaving" : "viewslot"} data-slot=${which} ?inert=${leaving} aria-hidden=${leaving ? "true" : nothing}>${draw(which)}</div>`;
  };
  return html`<div class="views">${place("map")}${place("list")}</div>`;
}

/** The opacity that an element is drawn with now, which an animation that is playing on it gives; 1 where there is no way to tell. */
function opacityOf(element: HTMLElement): number {
  const value = typeof globalThis.getComputedStyle === "function" ? parseFloat(globalThis.getComputedStyle(element).opacity) : NaN;
  return Number.isFinite(value) ? Math.min(Math.max(value, 0), 1) : 1;
}

// The fade of the view that goes, which holds it at nothing (it is kept where it ends) until the page takes it away.
const fades = new WeakMap<HTMLElement, Animation>();

/** Plays the way in of the view that was chosen and the way out of the one that goes, as the page draws them: the first on the slow effects spring and the default spatial one, the second on the slow effects one. */
export function playViews(root: ParentNode): Animation[] {
  const next = views.take();
  if (!next || lessMotion()) return [];
  const slot = (which: Shown) => root.querySelector<HTMLElement>(`.views > [data-slot="${which}"]`);
  const playing: Animation[] = [];
  const effects = SPRINGS.slowEffects;
  const spatial = SPRINGS.defaultSpatial;
  const incoming = slot(next.now);
  if (incoming && typeof incoming.animate === "function") {
    // A view that is new comes in from nothing; one that comes back while it goes comes in from where its fade has got to.
    const going = fades.get(incoming);
    const from = going ? opacityOf(incoming) : 0;
    going?.cancel();
    fades.delete(incoming);
    const duration = Math.max(settleTime(effects), settleTime(spatial)) * 1000;
    playing.push(
      incoming.animate(
        frames(duration, (seconds) => ({
          opacity: Math.round((from + (1 - from) * eased(effects, seconds)) * 10000) / 10000,
          transform: `translateY(${px(VIEW_RISE * (1 - eased(spatial, seconds)))})`,
        })),
        { duration },
      ),
    );
  }
  const outgoing = next.out ? slot(next.out) : null;
  if (outgoing && typeof outgoing.animate === "function") {
    const from = opacityOf(outgoing);
    const duration = settleTime(effects) * 1000;
    // It stays where it is drawn until it has gone, and is taken out by the page then.
    const fade = outgoing.animate(
      frames(duration, (seconds) => ({ opacity: Math.round(from * (1 - eased(effects, seconds)) * 10000) / 10000 })),
      { duration, fill: "forwards" },
    );
    fades.set(outgoing, fade);
    fade.onfinish = () => {
      if (fades.get(outgoing) === fade) fades.delete(outgoing);
      if (views.done(next.episode)) update();
    };
    playing.push(fade);
  } else if (next.out && views.done(next.episode)) {
    update();
  }
  return playing;
}

// ---------------------------------------------------------------------------------------------------------------------
// The page

/** What the overview that is drawn needs of the page: whether it was just shown, and whether the work of the refresh button runs. */
export interface Drawn {
  first: boolean;
  spinning: boolean;
  /** How the frame changes the page, where it is not the document that says (`dataset.motion` of the document, which a view transition sets). */
  motion?: string;
}

/** How the frame is changing the page now. */
const motionNow = (): string | undefined => (typeof document === "undefined" ? undefined : document.documentElement?.dataset?.motion);

/** The element that the page of this name is drawn in, where there is a page. */
function pageRoot(id: string): HTMLElement | null {
  return typeof document === "undefined" || typeof document.getElementById !== "function" ? null : document.getElementById(id);
}

/** Has the overview come alive once it is drawn: its parts come in, the refresh icon turns or comes to rest, the views fade, and its marks follow what touches them. */
export function afterOverview(drawn: Drawn, root: HTMLElement | null = pageRoot("page-overview")): void {
  if (!root) return;
  arrive(root, drawn.first, "motion" in drawn ? drawn.motion : motionNow());
  const refresh = root.querySelector<HTMLElement>("#overviewRefresh .ic");
  if (refresh) turning(refresh, drawn.spinning);
  playViews(root);
  // The marks come awake for the entrance of the page where it is shown, and only follow what touches them where it is drawn again.
  wireCalm(root, undefined, drawn.first);
}

/** Has the page of the notices come alive once it is drawn: the badge of a page with none follows what touches it, and wakes as the page is shown. */
export function afterNotices(root: HTMLElement | null = pageRoot("page-notices"), first = false): void {
  if (root) wireCalm(root, undefined, first);
}

/** The badge of the page of the notices where there are none, with the mark that breathes. */
export const emptyNotices = (title: string) => calmState("notices-empty", "notifications", title);
