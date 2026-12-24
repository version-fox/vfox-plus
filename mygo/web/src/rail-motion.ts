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

// The motion of the rail and of the bar of navigation (docs/en/dev/design-system.md#the-motion-of-the-frame): the pill that
// goes from a destination to the next, and the rail that opens, with its labels sliding out on a spring. Each motion is a Web
// Animation whose keyframes are the springs themselves (spring-frames.ts): nothing here runs once a motion is over, and with
// less motion everything is in its place at once.

import { settleTime } from "./motion";
import { SPRINGS } from "./spring";
import {
  clamp01,
  type Edges,
  edgesOf,
  eased,
  flight,
  flightAt,
  flightFrames,
  flightTime,
  px,
  type Rect,
  rectOf,
  round,
  sameBox,
  springFrames,
  type Stretch,
  timeOf,
  within,
} from "./spring-frames";
import { lessMotion } from "./transition";

const SPATIAL = SPRINGS.defaultSpatial;
const QUICK = SPRINGS.fastSpatial;
const EFFECTS = SPRINGS.defaultEffects;

/** The springs of the pill that goes to another destination: its far edge on the quick spring and its near edge on the default one, so that it stretches on the way, and draws together as it arrives. */
export const STRETCH: Stretch = { lead: QUICK, follow: SPATIAL };
/** The springs of the pill that is carried to where the layout put it (the rail opens): all of it on the default spring, as the rail is. */
export const CARRIED: Stretch = { lead: SPATIAL, follow: SPATIAL };

/** How much the pill rises off the rail, as a shadow, while it is drawn out at the most: the pixels of the shadow, and how opaque it is. */
export const PILL_LIFT = 4;
export const PILL_SHADE = 0.2;

const now = (): number => (typeof performance !== "undefined" ? performance.now() : Date.now());

// ---------------------------------------------------------------------------------------------------------------------
// The pill

/** What plays on a pill: its animation, the flight that the animation is the keyframes of, and the time that it set off. */
interface Playing {
  animation: Animation;
  flight: ReturnType<typeof flight>;
  started: number;
}

/** The pill of a navigation: its element, the box that it is laid out in (the box of the pill of the destination that is open), and what it is doing. */
interface Slot {
  element: HTMLElement;
  box: Rect;
  page: string;
  playing: Playing | null;
}

const slots = new WeakMap<HTMLElement, Slot>();

const NO_SPEED: Edges = { left: 0, top: 0, right: 0, bottom: 0 };

/** Where the pill is drawn now, in the box of the navigation, and how fast it moves. */
function drawn(slot: Slot): { at: Edges; speed: Edges } {
  const play = slot.playing;
  return play ? flightAt(play.flight, (now() - play.started) / 1000) : { at: edgesOf(slot.box), speed: NO_SPEED };
}

function lay(element: HTMLElement, box: Rect): void {
  element.style.left = px(box.left);
  element.style.top = px(box.top);
  element.style.width = px(box.width);
  element.style.height = px(box.height);
}

/** The shadow that a pill that is drawn out has: it rises off the rail as it stretches, and lies on it again where it is at rest. */
function shadow(_box: Rect, stretched: number): Keyframe {
  return { boxShadow: `0 ${round(1 + PILL_LIFT * stretched, 3)}px ${round(2 + 2 * PILL_LIFT * stretched, 3)}px rgba(0,0,0,${round(PILL_SHADE * stretched, 4)})` };
}

/** Where the pill of a navigation was drawn, as the window has it, for `place` to go on from: the box and the speed of each edge, or none where there was no pill. */
export interface Captured {
  at: Edges;
  speed: Edges;
}

export function capture(nav: HTMLElement): Captured | null {
  const slot = slots.get(nav);
  if (!slot || slot.element.hidden) return null;
  const state = drawn(slot);
  const origin = nav.getBoundingClientRect();
  const shifted = (edges: Edges): Edges => ({ left: edges.left + origin.left, top: edges.top + origin.top, right: edges.right + origin.left, bottom: edges.bottom + origin.top });
  return { at: shifted(state.at), speed: state.speed };
}

/**
 * Puts the pill of the navigation under the destination that is open, and has it go there: the pill is the one element behind all
 * the destinations, which the style sheet draws as the background of the pill of the open one. It is laid out in the box of that pill,
 * and what moves it is an animation of its box, so that nothing but the pill is drawn again. For a destination that is another one
 * it goes on the springs of STRETCH; where the destination is the same and the layout moved it (the rail opened) on those of
 * CARRIED, from where `captured` says that it was drawn if the caller asked for that. A pill that is on its way and is sent
 * elsewhere goes on from where it is and at the speed that it has. With less motion, or `snap`, it is in its place at once.
 * Where there is no pill to put it under (the navigation is not shown) it is put away, and the pill of the destination draws itself.
 */
export function place(nav: HTMLElement, options: { captured?: Captured | null; snap?: boolean } = {}): void {
  const pill = nav.querySelector<HTMLElement>('.dest[aria-current="page"] .pill');
  let slot = slots.get(nav);
  const box = pill ? within(pill, nav) : null;
  if (!pill || !box || box.width <= 0 || box.height <= 0) {
    if (slot) {
      slot.playing?.animation.cancel();
      slot.playing = null;
      slot.element.hidden = true;
      nav.classList.remove("indicated");
    }
    return;
  }
  const page = pill.closest<HTMLElement>(".dest")?.dataset.tab ?? "";
  if (!slot) {
    const element = nav.ownerDocument.createElement("span");
    element.className = "indicator";
    element.setAttribute("aria-hidden", "true");
    nav.prepend(element);
    lay(element, box);
    slot = { element, box, page, playing: null };
    slots.set(nav, slot);
    nav.classList.add("indicated");
    return;
  }
  if (!slot.element.isConnected) nav.prepend(slot.element);
  if (slot.element.hidden) {
    slot.element.hidden = false;
    nav.classList.add("indicated");
    lay(slot.element, box);
    slot.box = box;
    slot.page = page;
    return;
  }
  const changed = slot.page !== page;
  if (!changed && !options.captured && sameBox(slot.box, box)) return;
  // Where it is drawn now is where it goes on from.
  let start = drawn(slot);
  if (options.captured) {
    const origin = nav.getBoundingClientRect();
    const { at, speed } = options.captured;
    start = { at: { left: at.left - origin.left, top: at.top - origin.top, right: at.right - origin.left, bottom: at.bottom - origin.top }, speed };
  }
  slot.playing?.animation.cancel();
  slot.playing = null;
  lay(slot.element, box);
  slot.box = box;
  slot.page = page;
  if (options.snap || lessMotion() || typeof slot.element.animate !== "function") return;
  const to = edgesOf(box);
  const moves = (Object.keys(to) as (keyof Edges)[]).some((edge) => Math.abs(start.at[edge] - to[edge]) > 0.25 || Math.abs(start.speed[edge]) > 1);
  if (!moves) return;
  const path = flight(start.at, start.speed, to, changed ? STRETCH : CARRIED);
  const duration = flightTime(path);
  const animation = slot.element.animate(flightFrames(path, duration, shadow), { duration });
  const playing: Playing = { animation, flight: path, started: now() };
  slot.playing = playing;
  const over = () => {
    if (slot && slot.playing === playing) slot.playing = null;
  };
  animation.onfinish = over;
  animation.oncancel = over;
}

/** Whether the pill of the navigation is on its way. */
export function travelling(nav: HTMLElement): boolean {
  return slots.get(nav)?.playing != null;
}

/** Puts the pill of the navigation where the layout has it, with no motion: the window was resized, or the language changed. A pill that is on its way is left to arrive. */
export function snap(nav: HTMLElement): void {
  if (travelling(nav)) return;
  place(nav, { snap: true });
}

// ---------------------------------------------------------------------------------------------------------------------
// The rail that opens

/** The parts of the rail that have a place in both of its states, which glide from the one to the other: their boxes, before and after. */
export const GLIDING = ".brand .mark, #railToggle, #paletteRail, .envswitch .envtile, .envswitch .envtext, .dest .pill, .dest .lbl";
/** The parts that the expanded rail has and the collapsed one has not (a name beside the mark, the arrows of the switcher): they come in as it opens. */
export const ARRIVING = ".brand .wordmark, .envswitch .envmore";
/** How far a part that arrives comes from, in pixels, and how long after the rail sets off it does, in milliseconds. */
export const ARRIVE_FROM = 16;
export const ARRIVE_AFTER = 60;

/** The things of the rail that play, which the next change takes over from. */
const flights = new WeakMap<HTMLElement, Animation[]>();

const shown = (box: DOMRect): boolean => box.width > 0 && box.height > 0;

/**
 * Has the rail change (`change` toggles its `expanded` class) and glide to its new state, as the layout has it at once. The parts of
 * the rail go from where they were drawn to where they are: the label of a destination slides from under its pill to its side, and
 * becomes the larger of its two sizes, as it goes; the rail itself goes from its width to its new one. Everything is on the default
 * spatial spring, which goes a little past its end and settles, but one of the two ways that a part goes is on the quicker spring: a label that
 * comes out goes across first and then rises to the line of its pill, and one that goes in drops to its line first and then goes across. The parts that only the expanded rail has come in from the left,
 * on the spring of their own, and fade in on the one of effects. While it glides, what lies in the rail is laid out as in its new
 * state (`--rail-final` is the width of that), so that nothing drifts with the width that is moving. The pills of the navigation
 * go with it. A rail that is not shown, and a person who asks for less motion, get the change and no glide.
 */
export function glideRail(rail: HTMLElement, change: () => void): void {
  const navs = [...rail.querySelectorAll<HTMLElement>("nav")];
  const live = typeof rail.animate === "function" && !lessMotion() && shown(rail.getBoundingClientRect());
  if (!live) {
    change();
    for (const nav of navs) snap(nav);
    return;
  }
  const parts = [...rail.querySelectorAll<HTMLElement>(GLIDING)];
  const arriving = [...rail.querySelectorAll<HTMLElement>(ARRIVING)];
  // Where they are drawn is where they glide from; a change that is on its way is over.
  const first = new Map(parts.map((part) => [part, part.getBoundingClientRect()]));
  const before = rail.getBoundingClientRect().width;
  const held = navs.map((nav) => capture(nav));
  const present = new Set(arriving.filter((part) => shown(part.getBoundingClientRect())));
  for (const animation of flights.get(rail) ?? []) animation.cancel();
  flights.delete(rail);
  rail.classList.add("gliding");
  rail.style.removeProperty("--rail-final");
  change();
  const after = rail.getBoundingClientRect().width;
  rail.style.setProperty("--rail-final", px(after));
  // Everything is measured where the layout has it before anything plays, which moves what it plays on.
  const last = new Map(parts.map((part) => [part, part.getBoundingClientRect()]));
  const comes = arriving.filter((part) => !present.has(part) && shown(part.getBoundingClientRect()));
  // The pills of the destinations go with it, from where they were drawn.
  navs.forEach((nav, at) => place(nav, { captured: held[at] }));
  const duration = Math.max(settleTime(SPATIAL), settleTime(QUICK), settleTime(EFFECTS)) * 1000;
  const playing: Animation[] = [];
  const finish = () => {
    if (flights.get(rail) !== playing) return;
    flights.delete(rail);
    rail.classList.remove("gliding");
    rail.style.removeProperty("--rail-final");
  };
  const play = (animation: Animation) => {
    playing.push(animation);
    animation.onfinish = () => {
      playing.splice(playing.indexOf(animation), 1);
      if (playing.length === 0) finish();
    };
  };
  // The rail itself, from the width that it was drawn at.
  if (Math.abs(before - after) > 0.5) {
    play(
      rail.animate(
        springFrames(duration, (seconds) => ({ width: px(before + (after - before) * eased(SPATIAL, seconds)) })),
        { duration },
      ),
    );
  }
  // What was in the rail and is in it still. A part that opens goes across first and then rises to its line; one that closes drops to its line
  // and then goes across: it passes under the one that it leaves, and not through it.
  const opening = rail.classList.contains("expanded");
  const across = opening ? QUICK : SPATIAL;
  const along = opening ? SPATIAL : QUICK;
  for (const part of parts) {
    const from = first.get(part);
    const to = last.get(part);
    if (!from || !to || !shown(from) || !shown(to)) continue;
    const scale = part.matches(".lbl") ? from.width / to.width : 1;
    const dx = from.left - to.left;
    const dy = from.top - to.top;
    if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5 && Math.abs(scale - 1) < 0.005) continue;
    play(
      part.animate(
        springFrames(duration, (seconds) => {
          const sideways = 1 - eased(across, seconds);
          const vertically = 1 - eased(along, seconds);
          const size = 1 + (scale - 1) * (1 - eased(SPATIAL, seconds));
          return { transform: `translate(${px(dx * sideways)}, ${px(dy * vertically)}) scale(${round(size, 5)})`, transformOrigin: "0 0" };
        }),
        // On top of the lift that the pointer gives a button of the rail, which is its transform.
        { duration, composite: "add" },
      ),
    );
  }
  // What only the open rail has comes in from the left, after the rail has set off.
  for (const part of comes) {
    const spent = timeOf(SPATIAL, EFFECTS);
    play(
      part.animate(
        springFrames(spent, (seconds) => ({
          transform: `translateX(${px(-ARRIVE_FROM * (1 - eased(SPATIAL, seconds)))})`,
          opacity: round(clamp01(eased(EFFECTS, seconds)), 4),
        })),
        { duration: spent, delay: ARRIVE_AFTER, fill: "backwards" },
      ),
    );
  }
  if (playing.length === 0) {
    rail.classList.remove("gliding");
    rail.style.removeProperty("--rail-final");
    return;
  }
  flights.set(rail, playing);
}

/** The animations that play on the rail now, which a test reads. */
export function gliding(rail: HTMLElement): readonly Animation[] {
  return flights.get(rail) ?? [];
}

/** The box of a pill, for a test: the box that the navigation has laid it out in. */
export function boxOf(nav: HTMLElement): Rect | null {
  const slot = slots.get(nav);
  return slot ? { ...slot.box } : null;
}

/** The edges of the pill as it is drawn now, for a test. */
export function drawnBox(nav: HTMLElement): Rect | null {
  const slot = slots.get(nav);
  return slot ? rectOf(drawn(slot).at) : null;
}
