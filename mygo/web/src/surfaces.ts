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

// The surfaces of the page (docs/en/dev/design-system.md#surfaces): how a dialog, a sheet, a menu and a snack bar come and go, how
// a control answers a touch (the light under the pointer, the ripple, the breath of a button that the pointer is over) and how an
// avatar lives. They are those of the desktop (mygo/ui/kit: surfaces.go, overlay.go, press_life.go), on the same springs and with the
// same numbers, which a test of mygo/ui/kit reads from this file: the constants below stand one to a line.
//
// Nothing here runs at rest. What moves once, a surface that opens or closes, is a Web Animation whose keyframes are the spring itself,
// sampled at each frame of 60 Hz from the exact solution of spring.ts, so that the compositor draws it with no script. What breathes
// while a region is awake, a button that the pointer is over or an avatar, is driven by an AwakeLoop of awake.ts, which asks for a
// frame only while the clock of its region says that the region is awake: after the tail there is no timer, no frame and no style
// left on any element. The light under the pointer asks for no frame at all: a pointer that moves over a control writes two custom
// properties, which the style sheet draws the light at, and the element is there only while the pointer is. For a person who asks for
// less motion (lessMotion) nothing here plays: what changes is in its place at once.

import { Awake, AwakeLoop, browserHost, WEB_TAIL, type AwakeHost, type Pulse } from "./awake";
import { stableHash } from "./dom";
import { breath, breathPhase, enter, position, settleTime, STAGGER_MAX } from "./motion";
import { SPRINGS, step, type Spring } from "./spring";
import { lessMotion } from "./transition";

// The scale of its size that a dialog that no control opened grows from, about its centre, and the scale that a menu grows from, about
// the point where its box meets that of its anchor (pivot).
export const DIALOG_FROM = 0.8;
export const MENU_FROM = 0.6;
// How small, and how large, a dialog that grows from a control is shown at the least and at the most, as a ratio of its own size: it
// never starts larger than it ends, as it would from a control that is wider than it (a button that fills a column), and comes from the
// middle of such a control at its own size.
export const CONTAIN_FROM_LEAST = 0.1;
export const CONTAIN_FROM_MOST = 1;
// The springs that a dialog (its panel and its backdrop) and a menu fade on, in and out: effects springs, which do not overshoot and are
// quicker than the spring that moves the panel, so that it is whole while it is still on its way. The dialog fades on the slow effects
// spring (spring.ts: SPRINGS.slowEffects, 367 ms), so that one that begins to close is not a step paler in its first frame, and the menu,
// whose entries come in one after the other, on the default effects spring (SPRINGS.defaultEffects, 267 ms).
export const DIALOG_FADE_DAMPING = 1;
export const DIALOG_FADE_STIFFNESS = 800;
export const MENU_FADE_DAMPING = 1;
export const MENU_FADE_STIFFNESS = 1600;
// The thumb of a switch, in pixels: its height off, on and while it is pressed, and how much longer than high it is while pressed.
export const SWITCH_THUMB_OFF = 16;
export const SWITCH_THUMB_ON = 24;
export const SWITCH_THUMB_PRESSED = 28;
export const SWITCH_STRETCH = 8;
// The check in the thumb of a switch grows from SWITCH_CHECK_FROM of its size as the thumb arrives, and turns in from SWITCH_CHECK_TURN
// degrees (a quarter of a turn back), which theme.css draws.
export const SWITCH_CHECK_FROM = 0.4;
export const SWITCH_CHECK_TURN = -90;
// The outline of a field that has the focus is at most OUTLINE_OVERSHOOT of its width as it arrives, before it settles at its width.
export const OUTLINE_OVERSHOOT = 1.3;
// The shape of a loading indicator grows from LOADING_ENTRANCE of its size as the indicator comes, on the default spatial spring, which
// gives a little: what is new is not there at its full size in its first frame (theme.css).
export const LOADING_ENTRANCE = 0.4;
// How much of the breath of a shape (motion.ts, breath) a button that the pointer is over takes, and the opacity of a ripple.
export const HOVER_BREATH = 0.5;
export const RIPPLE_ALPHA = 0.12;
// The light under the pointer, which the desktop draws on every part that is pressed (kit: drawGlow): a soft round spot of the colour of
// the content that reaches GLOW_RADIUS pixels from the pointer, and is GLOW_STRENGTH times as opaque, at the pointer, as the state layer
// that it goes with (but never more than 0.3 of the colour: glowAlpha). theme.css draws the radius, which a test holds to this number.
export const GLOW_RADIUS = 120;
export const GLOW_STRENGTH = 1.2;
// How far below its place a snack bar starts, in pixels; how large its action grows as it pulses, once, how long after the bar has
// come it sets off, and how long it holds the larger size, in milliseconds.
export const SNACK_RISE = 64;
export const PULSE_SCALE = 1.12;
export const PULSE_DELAY = 200;
export const PULSE_HOLD = 120;
// How far a whole row swells as it pulses beside its icon (settings-motion.ts), as a ratio of its size, on the same spring and with the same hold:
// a row is as wide as the page, and the 12 per cent that an icon swells to would be tens of pixels on each side, over the rows round it. It is the
// number of kit.PulseRowScale (mygo/ui/kit/pulse.go).
export const PULSE_ROW_SCALE = 1.02;
// The ring of the keyboard: how wide it is and how far out of the control it lies, in pixels, which theme.css draws. It grows out of the
// control on the default spatial spring, with no overshoot, and shows as it grows: as the ring of the desktop does (kit: drawRing).
export const FOCUS_RING_WIDTH = 3;
export const FOCUS_RING_OFFSET = 2;
// The burst of full energy of the avatars of a page as they come, in milliseconds: shorter than that of a picture.
export const AVATAR_ENTRANCE = 600;

/** How long after a click a surface that opens is still opened by it, in milliseconds: a dialog that a timer opens grows from no control. */
const OPENER_LIFE = 250;

// ---------------------------------------------------------------------------------------------------------------------
// Springs, as keyframes

/** How long a frame of a display of 60 Hz is, in milliseconds: the keyframes of a spring are this far apart. */
const FRAME = 1000 / 60;

const round = (value: number, places: number): number => {
  const unit = 10 ** places;
  return Math.round(value * unit) / unit;
};
const px = (value: number): string => `${round(value, 3)}px`;
const clamp01 = (value: number): number => Math.min(Math.max(value, 0), 1);

/** The curve of a spring that is drawn from rest at 0 to 1: its position, and exactly 1 once it is at rest. */
function eased(spring: Spring, seconds: number): number {
  return seconds >= settleTime(spring) ? 1 : position(spring, seconds);
}

/** The keyframes of a motion, one at each frame of 60 Hz up to `duration` milliseconds, and one at its end, which `at` gives from the time in seconds. */
function frames(duration: number, at: (seconds: number) => Keyframe): Keyframe[] {
  const keyframes: Keyframe[] = [];
  for (let t = 0; t < duration; t += FRAME) keyframes.push({ ...at(t / 1000), offset: t / duration });
  keyframes.push({ ...at(duration / 1000), offset: 1 });
  return keyframes;
}

/** Whether `seconds` is the end of a motion of `duration` milliseconds, to the error of a sum of frames. */
const ends = (seconds: number, duration: number): boolean => seconds >= duration / 1000 - 1e-9;

/**
 * Where a value that a spring pulls to `to` is `seconds` after it was let go at `from`, moving at `speed` (units a second): the
 * exact solution of the spring, so that a motion that takes over from one that is still under way keeps its place and its speed.
 */
export function glide(spring: Spring, from: number, to: number, speed: number, seconds: number): number {
  return seconds > 0 ? to + step(spring, from - to, speed, seconds)[0] : from;
}

/**
 * Like glide, and exactly `to` once the spring is at rest, which it is `settleTime` after it was let go (the toolkit's precision: a
 * thousandth of the way). What a spring that settles before the motion that it goes with is done, the fade of a panel that is still
 * growing, is whole from then on, and does not creep the last of a thousandth to the end of the motion.
 */
export function settled(spring: Spring, from: number, to: number, speed: number, seconds: number): number {
  return seconds >= settleTime(spring) ? to : glide(spring, from, to, speed, seconds);
}

// ---------------------------------------------------------------------------------------------------------------------
// The look of a surface that pops

/** The springs of a panel: the one that moves and scales it (a spatial spring, which gives a little) and the one that fades it (an effects spring, which does not). */
export interface Springs {
  move: Spring;
  fade: Spring;
}

/** The spring that moves a dialog and a menu: the default spatial one. */
const POP: Spring = SPRINGS.defaultSpatial;
/** The spring that a dialog fades on, with its backdrop, and the spring that a menu fades on (the numbers above). */
const DIALOG_FADE: Spring = { damping: DIALOG_FADE_DAMPING, stiffness: DIALOG_FADE_STIFFNESS };
const MENU_FADE: Spring = { damping: MENU_FADE_DAMPING, stiffness: MENU_FADE_STIFFNESS };
const DIALOG: Springs = { move: POP, fade: DIALOG_FADE };
const MENU: Springs = { move: POP, fade: MENU_FADE };

/** How long a panel takes to come or go, in milliseconds: until both of its springs are at rest, which the spatial one is the last to be. */
const timeOf = (springs: Springs): number => Math.max(settleTime(springs.move), settleTime(springs.fade)) * 1000;

/** How a panel looks: moved by x and y pixels, shown at `scale` of its size about its origin, and at `opacity`. */
export interface Look {
  x: number;
  y: number;
  scale: number;
  opacity: number;
}

const NO_SPEED: Look = { x: 0, y: 0, scale: 0, opacity: 0 };
/** The look of a panel that is in its place. */
export const IN_PLACE: Look = { x: 0, y: 0, scale: 1, opacity: 1 };

/** A box of the page, in pixels from its top left corner: what is known of a control and of a panel. */
export interface Box {
  left: number;
  top: number;
  width: number;
  height: number;
}

function boxOf(element: Element): Box {
  const box = element.getBoundingClientRect();
  return { left: box.left, top: box.top, width: box.width, height: box.height };
}

const sized = (box: Box): boolean => box.width > 0 && box.height > 0;

/**
 * The look that has a panel of the box `room` show at the size of the control of the box `from`, centred on it: the container
 * transform. The panel is moved, not squeezed to the shape of the control, which would squeeze what it holds: it is as large, in the
 * direction that the control is the more of, as the control is, between CONTAIN_FROM_LEAST and CONTAIN_FROM_MOST of its own size.
 */
export function containFrom(from: Box, room: Box): Look {
  return {
    x: from.left + from.width / 2 - (room.left + room.width / 2),
    y: from.top + from.height / 2 - (room.top + room.height / 2),
    scale: Math.min(Math.max(from.width / room.width, from.height / room.height, CONTAIN_FROM_LEAST), CONTAIN_FROM_MOST),
    opacity: 0,
  };
}

/**
 * The look of a panel `seconds` after it was let go at `from`, moving at `speed`, on its way to `to`: each of the four moves on
 * its spring on its own, from where it is and at the speed that it has: x, y and the scale on the spring that moves it, the
 * opacity on the one that fades it.
 */
export function lookAt(springs: Springs, from: Look, to: Look, speed: Look, seconds: number): Look {
  return {
    x: glide(springs.move, from.x, to.x, speed.x, seconds),
    y: glide(springs.move, from.y, to.y, speed.y, seconds),
    scale: glide(springs.move, from.scale, to.scale, speed.scale, seconds),
    opacity: settled(springs.fade, from.opacity, to.opacity, speed.opacity, seconds),
  };
}

/**
 * The keyframes of a panel that goes from `from` to `to` on `springs`, in `duration` milliseconds, where it comes to rest exactly. The
 * fade comes to rest before the move does, as it is the quicker, and is where it goes from then on.
 */
export function lookFrames(springs: Springs, from: Look, to: Look, speed: Look, duration: number): Keyframe[] {
  return frames(duration, (seconds) => {
    const look = ends(seconds, duration) ? to : lookAt(springs, from, to, speed, seconds);
    return {
      transform: `translate(${px(look.x)}, ${px(look.y)}) scale(${round(look.scale, 5)})`,
      opacity: round(clamp01(look.opacity), 4),
    };
  });
}

/** The keyframes of the backdrop that fades on `spring` from `from` to `to`, moving at `speed` (a second) where it is let go: an effects spring does it without overshoot. */
export function fadeFrames(spring: Spring, from: number, to: number, duration: number, speed = 0): Keyframe[] {
  return frames(duration, (seconds) => ({ opacity: round(clamp01(ends(seconds, duration) ? to : settled(spring, from, to, speed, seconds)), 4) }));
}

// ---------------------------------------------------------------------------------------------------------------------
// The control that opens a surface

/** The control that a surface grows from, and its box at the moment that it was pressed. */
export interface Opener {
  element: Element;
  box: Box;
}

let pressed: (Opener & { at: number }) | null = null;

const now = (): number => (typeof performance !== "undefined" ? performance.now() : Date.now());

/** The nearest of the elements that something at `target` is, which the selector asks for; none for what is not an element. */
function nearest(target: unknown, selector: string): HTMLElement | null {
  const element = target as Element | null;
  return element && typeof element.closest === "function" ? element.closest<HTMLElement>(selector) : null;
}

const PRESSABLE = "button, a[href], [role='button'], [role='menuitem'], [role='menuitemradio'], summary, [data-container], .item, .pcard";

/**
 * Notes the control that a click was on, and where it was: the click comes before the handlers of the controls, which may close
 * what holds the control (a menu) before they open what it was pressed for. A row that opens a page by a button that covers it is
 * the row.
 */
function press(event: Event): void {
  let element = nearest(event.target, PRESSABLE) ?? (event.target as HTMLElement | null);
  if (element && typeof element.matches === "function" && element.matches(".rowopen")) element = nearest(element, ".item") ?? element;
  const box = element && typeof element.getBoundingClientRect === "function" ? boxOf(element) : null;
  pressed = element && box && sized(box) ? { element, box, at: now() } : null;
}

/** Forgets the click once the page has handled it, so that what opens later, by a timer or an answer, grows from no control. */
function release(): void {
  pressed = null;
}

/** The control that was just pressed, once: what a surface that opens in the handler of the click grows from. None for one that no click opened. */
export function takeOpener(): Opener | null {
  const found = pressed;
  pressed = null;
  return found && now() - found.at <= OPENER_LIFE ? found : null;
}

// ---------------------------------------------------------------------------------------------------------------------
// Dialogs, sheets and menus

/** What a panel that pops in is doing, for the closing that takes over from it. */
interface Flight {
  /** The look that it came from, which it goes back to where the control that it came from is gone. */
  from: Look;
  /** The control that it grew from, to go back into; none for one that no control opened. */
  opener: Element | null;
  /** Where it set its origin. */
  origin: string;
  springs: Springs;
  /** What plays while it comes: the panel and the backdrop, which a closing cancels and takes over from. */
  panel: Animation | null;
  backdrop: Animation | null;
}

const flights = new WeakMap<Element, Flight>();

/** How long the animation has played, in seconds, while it is under way; none for one that is not. */
function playedFor(animation: Animation | null): number | null {
  if (!animation || animation.playState !== "running") return null;
  const time = animation.currentTime;
  return typeof time === "number" ? time / 1000 : null;
}

/** Where a spring that was let go `seconds` ago from rest at 0, for 1, is, and how fast it moves; its speed is 0 where it has come to 1 or not yet gone. */
function underWay(spring: Spring, seconds: number): { at: number; speed: number } {
  const [x, v] = step(spring, -1, 0, seconds);
  const at = 1 + x;
  return { at, speed: at > 0 && at < 1 ? v : 0 };
}

/**
 * Where a panel that is coming is now, and how fast it moves: the closing takes over from it. Its place and size are where the spring
 * that moves it has them, its opacity is where the spring that fades it has it, and each goes on at the speed that it has.
 */
function takeover(flight: Flight | undefined): { look: Look; speed: Look } {
  const seconds = flight ? playedFor(flight.panel) : null;
  if (!flight || seconds === null) return { look: IN_PLACE, speed: NO_SPEED };
  const [x, v] = step(flight.springs.move, -1, 0, seconds);
  const u = 1 + x;
  const fade = underWay(flight.springs.fade, seconds);
  const lerp = (a: number, b: number) => a + (b - a) * u;
  const from = flight.from;
  const look: Look = { x: lerp(from.x, 0), y: lerp(from.y, 0), scale: lerp(from.scale, 1), opacity: clamp01(fade.at) };
  const speed: Look = { x: -from.x * v, y: -from.y * v, scale: (1 - from.scale) * v, opacity: fade.speed };
  return { look, speed };
}

/** The panel of a scrim: the dialog of the sheet and of the confirmation. */
const panelOf = (scrim: Element): HTMLElement | null => scrim.querySelector<HTMLElement>(".dialog");

/** Whether the surface can play: the browser animates, and the person does not ask for less motion. */
const plays = (element: Element): boolean => typeof element.animate === "function" && !lessMotion();

/**
 * Has the dialog that is open grow from the control that opened it, or from DIALOG_FROM of its size where no control did: a container
 * transform. Its panel moves on the default spatial spring (so it overshoots a little, and settles) and fades on the slow effects
 * spring, which does not and is the quicker: it is whole while it is still on its way. Its backdrop fades on the same one. Call it once
 * the panel has its content, as the scrim gets `open`. At the bottom of a window, as a sheet on a phone, it grows up from its foot,
 * which keeps to the edge of the screen. The desktop and the phone move the panel and open a clip window on it that follows the same
 * share (the toolkit would raster its text again at each size that a scaled panel passes); here the compositor scales a layer that is
 * made once, so the page scales it, about the same origin and with the same numbers.
 */
export function popIn(scrim: HTMLElement, opener: Opener | null): void {
  const panel = panelOf(scrim);
  if (!panel || !plays(panel)) return;
  const room = boxOf(panel);
  if (!sized(room)) return;
  flights.get(panel)?.panel?.cancel();
  const contained = opener !== null && sized(opener.box);
  const from: Look = contained ? containFrom(opener.box, room) : { x: 0, y: 0, scale: DIALOG_FROM, opacity: 0 };
  const origin = !contained && Math.abs(room.top + room.height - scrim.getBoundingClientRect().bottom) < 1 ? "50% 100%" : "50% 50%";
  const duration = timeOf(DIALOG);
  if (origin !== "50% 50%") panel.style.transformOrigin = origin;
  const animation = panel.animate(lookFrames(DIALOG, from, IN_PLACE, NO_SPEED, duration), { duration, fill: "backwards" });
  const forget = () => {
    panel.style.transformOrigin = "";
  };
  animation.onfinish = forget;
  animation.oncancel = forget;
  const fadeTime = settleTime(DIALOG_FADE) * 1000;
  const backdrop = scrim.animate(fadeFrames(DIALOG_FADE, 0, 1, fadeTime), { duration: fadeTime, fill: "backwards", pseudoElement: "::before" });
  flights.set(panel, { from, opener: contained ? opener.element : null, origin, springs: DIALOG, panel: animation, backdrop });
}

/**
 * What a surface that is closed leaves, in its place: a copy of the element, which takes no input and which assistive technology does not see
 * (the `leaving` class, the `inert` and `aria-hidden` attributes), and which comes after the element, so that the identifiers stay the
 * element's. What was typed is what the copy shows while it goes, and a ripple that was spreading, or the light of a pointer that was
 * over a control of it, is not in it. None where the element cannot be copied or the person asks for less motion.
 */
function copyOf(element: HTMLElement): HTMLElement | null {
  if (typeof element.cloneNode !== "function" || !element.isConnected || lessMotion()) return null;
  const copy = element.cloneNode(true) as HTMLElement;
  const typed = element.querySelectorAll<HTMLInputElement>("input, textarea, select");
  copy.querySelectorAll<HTMLInputElement>("input, textarea, select").forEach((field, at) => {
    if (field.type !== "file") field.value = typed[at]?.value ?? "";
  });
  copy.querySelectorAll(".ripple, .glow").forEach((ink) => ink.remove());
  copy.classList.add("leaving");
  copy.setAttribute("aria-hidden", "true");
  copy.inert = true;
  element.after(copy);
  return copy;
}

/**
 * Takes the copy away once what plays on it is over, as the longest of them ends; with nothing to play it goes after `wait`
 * milliseconds, as the copies of transition.ts do.
 */
function retire(copy: HTMLElement, running: Animation[], wait: number): void {
  if (running.length === 0) {
    window.setTimeout(() => copy.remove(), wait);
    return;
  }
  let left = running.length;
  const done = () => {
    if (--left === 0) copy.remove();
  };
  for (const animation of running) {
    animation.onfinish = done;
    animation.oncancel = done;
  }
}

/**
 * Has the dialog that is closed go back into the control that opened it, where it is now (and into where it came from where the
 * control is gone), fading out: its copy plays it, from where the panel was and at the speed that it had where it was still coming,
 * and goes after the springs have settled. The panel moves on the default spatial spring and fades, with its backdrop, on the slow
 * effects spring, as it did coming. The element itself is gone at once, as the page needs it to: call it before the scrim loses `open`.
 */
export function popOut(scrim: HTMLElement): void {
  const panel = panelOf(scrim);
  const flight = panel ? flights.get(panel) : undefined;
  const copy = copyOf(scrim);
  if (!copy) return;
  const here = panelOf(copy);
  const settle = timeOf(DIALOG);
  if (!panel || !here || !plays(here)) {
    retire(copy, [], settle);
    return;
  }
  const { look, speed } = takeover(flight);
  // The backdrop goes on from where it is, and at the speed that it has, as the panel does.
  const fadeAt = playedFor(flight?.backdrop ?? null);
  const dimmed = fadeAt === null ? { at: 1, speed: 0 } : underWay(DIALOG_FADE, fadeAt);
  flight?.panel?.cancel();
  flight?.backdrop?.cancel();
  flights.delete(panel);
  // The panel that does not play any more is where the layout puts it, which says what it would go into the control as.
  let to: Look = { ...(flight?.from ?? { x: 0, y: 0, scale: DIALOG_FROM }), opacity: 0 };
  const opener = flight?.opener ?? null;
  if (opener && opener.isConnected) {
    const box = boxOf(opener);
    const room = boxOf(panel);
    if (sized(box) && sized(room)) to = containFrom(box, room);
  }
  if (flight && flight.origin !== "50% 50%") here.style.transformOrigin = flight.origin;
  const moving = here.animate(lookFrames(DIALOG, look, to, speed, settle), { duration: settle, fill: "forwards" });
  const fadeTime = settleTime(DIALOG_FADE) * 1000;
  const fading = copy.animate(fadeFrames(DIALOG_FADE, dimmed.at, 0, fadeTime, dimmed.speed), { duration: fadeTime, fill: "forwards", pseudoElement: "::before" });
  retire(copy, [moving, fading], settle);
}

/**
 * Where a menu of the box `menu` grows from, as a share of its own width and of its own height (0 to 1): the point where its box meets
 * that of its anchor, as the menu of Compose (DropdownMenu) does, and as the desktop does (kit: pivot). On each axis, the end of the
 * menu that faces the anchor where the anchor is wholly beyond the menu, the start of it where the anchor is wholly before it, and
 * where they overlap, the middle of the part that they have in common. Boxes are in pixels of the window.
 */
export function pivot(anchor: Box, menu: Box): { x: number; y: number } {
  const along = (a0: number, a1: number, r0: number, r1: number): number => {
    if (r1 <= r0) return 0;
    if (a0 >= r1) return 1;
    if (a1 <= r0) return 0;
    return ((Math.max(a0, r0) + Math.min(a1, r1)) / 2 - r0) / (r1 - r0);
  };
  return {
    x: along(anchor.left, anchor.left + anchor.width, menu.left, menu.left + menu.width),
    y: along(anchor.top, anchor.top + anchor.height, menu.top, menu.top + menu.height),
  };
}

/**
 * Has the menu that is open grow from the point where its box meets that of its anchor (pivot), from MENU_FROM of its size, on the
 * default spatial spring, as a dialog does, while it fades in on the default effects spring, which does not overshoot and is the
 * quicker; its entries come one after the other (motion.ts, enter), the first STAGGER_MAX of them, and each entry past the last of those
 * comes in with it, so that no entry shows before the one above it. Where there is no box of an anchor it grows from the top corner at
 * the start of the menu, or at the end of it where `alignEnd` says that the menu is aligned with its anchor. The desktop moves the panel
 * and opens a clip window on it, as the toolkit would otherwise raster its text again at each size that the panel passes; here the
 * compositor scales a layer that is made once, and the page scales it about the same point.
 */
export function unroll(menu: HTMLElement, anchor: Box | null, alignEnd: boolean): void {
  if (!plays(menu)) return;
  const box = boxOf(menu);
  const meets = anchor !== null && sized(box) ? pivot(anchor, box) : null;
  const origin = meets ? `${round(meets.x * 100, 3)}% ${round(meets.y * 100, 3)}%` : (alignEnd ? "right" : "left") + " top";
  const duration = timeOf(MENU);
  const from: Look = { x: 0, y: 0, scale: MENU_FROM, opacity: 0 };
  menu.style.transformOrigin = origin;
  flights.get(menu)?.panel?.cancel();
  const animation = menu.animate(lookFrames(MENU, from, IN_PLACE, NO_SPEED, duration), { duration, fill: "backwards" });
  const forget = () => {
    menu.style.transformOrigin = "";
  };
  animation.onfinish = forget;
  animation.oncancel = forget;
  flights.set(menu, { from, opener: null, origin, springs: MENU, panel: animation, backdrop: null });
  menu.querySelectorAll<HTMLElement>("button").forEach((item, index) => void enter(item, Math.min(index, STAGGER_MAX - 1)));
}

/** Has the menu that is closed shrink back into the point that it grew from, fading out on the default effects spring, on its copy, from where it was. */
export function roll(menu: HTMLElement): void {
  const flight = flights.get(menu);
  const copy = copyOf(menu);
  if (!copy) return;
  const settle = timeOf(MENU);
  if (!plays(copy)) {
    retire(copy, [], settle);
    return;
  }
  const { look, speed } = takeover(flight);
  flight?.panel?.cancel();
  flights.delete(menu);
  const to: Look = { ...(flight?.from ?? { x: 0, y: 0, scale: MENU_FROM }), opacity: 0 };
  copy.style.transformOrigin = flight?.origin ?? "left top";
  retire(copy, [copy.animate(lookFrames(MENU, look, to, speed, settle), { duration: settle, fill: "forwards" })], settle);
}

// ---------------------------------------------------------------------------------------------------------------------
// Snack bars

/** How long a snack bar takes to come, in milliseconds: until both of its springs are at rest. */
export function arrivalTime(): number {
  return Math.max(settleTime(SPRINGS.fastSpatial), settleTime(SPRINGS.fastEffects)) * 1000;
}

/** The keyframes of a snack bar that comes: it rises from SNACK_RISE pixels below its place on the fast spatial spring (so it overshoots a little) as it fades in on the fast effects spring. */
export function arrival(): Keyframe[] {
  const spatial = SPRINGS.fastSpatial;
  const effects = SPRINGS.fastEffects;
  return frames(arrivalTime(), (seconds) => ({
    transform: `translateY(${px(SNACK_RISE * (1 - eased(spatial, seconds)))})`,
    opacity: round(eased(effects, seconds), 4),
  }));
}

/** The keyframes of a snack bar that goes: it sinks SNACK_RISE pixels as it fades out, both on the fast effects spring, which does not bounce. */
export function departure(): Keyframe[] {
  const effects = SPRINGS.fastEffects;
  return frames(settleTime(effects) * 1000, (seconds) => ({
    transform: `translateY(${px(SNACK_RISE * eased(effects, seconds))})`,
    opacity: round(1 - eased(effects, seconds), 4),
  }));
}

/** How long the pulse of an action takes, in milliseconds, from the moment that it sets off. */
export function pulseTime(): number {
  return PULSE_HOLD + settleTime(SPRINGS.fastSpatial) * 1000;
}

/**
 * The keyframes of the pulse of the action of a snack bar: from its size it grows to `to` (PULSE_SCALE; the icon of a row swells as far, and
 * the whole row, beside it, to PULSE_ROW_SCALE) on the fast spatial spring, and PULSE_HOLD later the spring is let go toward its size
 * again, from where it is and at the speed that it has, so that it does not stop and start but swings back, a little under it, and
 * settles. A single animation, which sets off PULSE_DELAY after the bar has come.
 */
export function pulsing(to = PULSE_SCALE): Keyframe[] {
  const spring = SPRINGS.fastSpatial;
  const hold = PULSE_HOLD / 1000;
  const duration = pulseTime();
  const [held, speed] = step(spring, 1 - to, 0, hold);
  return frames(duration, (seconds) => {
    if (ends(seconds, duration)) return { transform: "scale(1)" };
    const scale = seconds < hold ? to + step(spring, 1 - to, 0, seconds)[0] : 1 + step(spring, to + held - 1, speed, seconds - hold)[0];
    return { transform: `scale(${round(scale, 5)})` };
  });
}

/** Has the snack bar that was added come in; its action, if it has one, pulses once. Nothing plays where the browser does not animate or the person asks for less motion. */
export function arrive(bar: HTMLElement, action?: HTMLElement | null): void {
  if (!plays(bar)) return;
  bar.animate(arrival(), { duration: arrivalTime(), fill: "backwards" });
  if (action && typeof action.animate === "function") action.animate(pulsing(), { duration: pulseTime(), delay: PULSE_DELAY, fill: "backwards" });
}

/** Has the snack bar that was closed sink away on a copy of it, which goes once it has. */
export function depart(bar: HTMLElement): void {
  const copy = copyOf(bar);
  if (!copy) return;
  const duration = settleTime(SPRINGS.fastEffects) * 1000;
  retire(copy, plays(copy) ? [copy.animate(departure(), { duration, fill: "forwards" })] : [], duration);
}

// ---------------------------------------------------------------------------------------------------------------------
// Ripples

/** What a press spreads a ripple on: the controls of the page that are pressed, which the page draws in the shape of the control. */
const RIPPLED = ".btn, .iconbtn, .chip, .seg button, .connected button, .menu button, .dest, .paletteitem, .rowopen, .list button.item, .list a.item";

/** A ripple that spreads: its shell, which clips it to the control, the circle, and whether the press that made it is over. */
interface Ink {
  shell: HTMLElement;
  circle: HTMLElement;
  over: boolean;
}

const inks = new WeakMap<HTMLElement, Ink>();

/** The control that a press at `target` ripples, and the area of it that the ripple is clipped to (a destination of the navigation ripples on its pill). */
function rippleHost(target: unknown): HTMLElement | null {
  let host = nearest(target, RIPPLED);
  if (!host) return null;
  if (host.matches(".rowopen")) host = nearest(host, ".item") ?? host;
  if (host.matches(".dest")) host = host.querySelector<HTMLElement>(".pill") ?? host;
  return host.matches(":disabled, [aria-disabled='true']") ? null : host;
}

/**
 * Spreads a ripple on `host` from the point (x, y) of the window, or from its centre where none is given (a key): a circle of the
 * colour of the content of the control, RIPPLE_ALPHA of it, grows from the point to the farthest corner on the default spatial spring,
 * clipped by the shape of the control. One at a time on a control: the one before it goes.
 */
export function ripple(host: HTMLElement, x?: number, y?: number): void {
  if (lessMotion() || typeof host.getBoundingClientRect !== "function") return;
  inks.get(host)?.shell.remove();
  inks.delete(host);
  const box = host.getBoundingClientRect();
  if (!sized(box)) return;
  const cx = x === undefined ? box.width / 2 : x - box.left;
  const cy = y === undefined ? box.height / 2 : y - box.top;
  const radius = Math.hypot(Math.max(cx, box.width - cx), Math.max(cy, box.height - cy));
  const page = host.ownerDocument;
  const shell = page.createElement("span");
  const circle = page.createElement("span");
  shell.className = "ripple";
  shell.setAttribute("aria-hidden", "true");
  Object.assign(circle.style, { left: px(cx - radius), top: px(cy - radius), width: px(2 * radius), height: px(2 * radius), opacity: String(RIPPLE_ALPHA) });
  shell.appendChild(circle);
  host.appendChild(shell);
  inks.set(host, { shell, circle, over: false });
  if (typeof circle.animate !== "function") return;
  const duration = settleTime(SPRINGS.defaultSpatial) * 1000;
  circle.animate(
    frames(duration, (seconds) => ({ transform: `scale(${round(eased(SPRINGS.defaultSpatial, seconds), 5)})` })),
    { duration, fill: "both" },
  );
}

/**
 * Lets the ripple of the control go: from the moment that the press is let go it fades on the default effects spring, as the ripple of the
 * desktop does, while it goes on spreading on the spring that it spreads on, and it is taken away once it is gone.
 */
export function letGo(host: HTMLElement): void {
  const ink = inks.get(host);
  if (!ink || ink.over) return;
  ink.over = true;
  const remove = () => {
    ink.shell.remove();
    if (inks.get(host) === ink) inks.delete(host);
  };
  if (typeof ink.circle.animate !== "function") {
    remove();
    return;
  }
  const duration = settleTime(SPRINGS.defaultEffects) * 1000;
  const fade = ink.circle.animate(fadeFrames(SPRINGS.defaultEffects, RIPPLE_ALPHA, 0, duration), { duration, fill: "forwards" });
  fade.onfinish = remove;
  fade.oncancel = remove;
}

// ---------------------------------------------------------------------------------------------------------------------
// The light under the pointer

/** The opacity of the state layer of a control that the pointer is over (8 %, which theme.css mixes in), and of one that it presses (10 %: the layers of Material 3, which the toolkit draws). */
const LAYER_HOVER = 0.08;
const LAYER_PRESSED = 0.1;
/** The most that the light is at the pointer, as a share of the colour of the content. */
const GLOW_MOST = 0.3;

/** How much of the colour of the content the light is at the pointer, where the state layer under it has the opacity `layer` (kit: drawGlow): GLOW_STRENGTH times that, and no more than GLOW_MOST. */
export function glowAlpha(layer: number): number {
  return Math.min(GLOW_STRENGTH * layer, GLOW_MOST);
}

/** The light under the pointer of a control: its element, which the pointer moves; where its fade goes, where the fade set off from and how fast it was going; and the fade. */
interface Light {
  glow: HTMLElement;
  /** The opacity that it fades to: its alpha at the pointer, or 0 where the pointer has gone. */
  to: number;
  from: number;
  /** In opacity a second. */
  speed: number;
  fade: Animation | null;
  /** What the two properties that carry the pointer were set to last, so that a move that changes neither writes nothing. */
  x: string;
  y: string;
}

const lights = new Map<HTMLElement, Light>();

/** The query that says whether the colours are forced, made once for a window, as its answer is read at each move of a pointer over a control. */
let forced: { window: Window; query: MediaQueryList } | null = null;

/** Whether the person forces the colours of the page, which a decoration like the light is left out for. */
function forcing(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") return false;
  if (forced?.window !== window) forced = { window, query: window.matchMedia("(forced-colors: active)") };
  return forced.query.matches;
}

/**
 * The control that the light of a pointer at `target` is on: the one that a press there ripples, or else the row of a list whose cover is
 * a child of it. The avatar of a row, which the page draws above the cover, is a part of the row that is no control: the pointer over it
 * is over the row still (which takes the shape that it has under a pointer), and the light goes on across it instead of going out and in.
 */
function lightHost(target: unknown): HTMLElement | null {
  const host = rippleHost(target);
  if (host) return host;
  const row = nearest(target, ".item");
  const cover = row && Array.from(row.children).find((child) => child.matches(".rowopen"));
  return cover ? rippleHost(cover) : null;
}

/** Takes the light of the control away at once, and with it what plays on it. */
function putOut(host: HTMLElement, light: Light): void {
  const fade = light.fade;
  light.fade = null;
  fade?.cancel();
  light.glow.remove();
  if (lights.get(host) === light) lights.delete(host);
}

/**
 * Has the light of the control fade to the opacity `to` (0 to go out) on the fast effects spring, which the state layer under it fades on,
 * from where it is and at the speed that it has: a light that goes from the hover to the press, or back, or out and in again, does
 * not jump. The opacity that the page gives it is the one that it fades to, so that nothing steps where the fade ends, and a light
 * that has faded out is taken away.
 */
function fadeLight(host: HTMLElement, light: Light, to: number): void {
  if (light.to === to) return;
  const spring = SPRINGS.fastEffects;
  const seconds = playedFor(light.fade);
  const [moved, speed] = seconds === null ? [0, 0] : step(spring, light.from - light.to, light.speed, seconds);
  const at = light.to + moved;
  if (to === 0 && at < 0.001) {
    putOut(host, light);
    return;
  }
  const before = light.fade;
  light.fade = null;
  before?.cancel();
  light.from = at;
  light.speed = speed;
  light.to = to;
  light.glow.style.opacity = String(to);
  if (typeof light.glow.animate !== "function") {
    if (to === 0) putOut(host, light);
    return;
  }
  const duration = settleTime(spring) * 1000;
  const fade = light.glow.animate(fadeFrames(spring, at, to, duration, speed), { duration });
  light.fade = fade;
  const over = () => {
    if (light.fade !== fade) return;
    light.fade = null;
    if (to === 0) putOut(host, light);
  };
  fade.onfinish = over;
  fade.oncancel = over;
}

/**
 * Has the pointer, at (x, y) of the window, light the control. The light is made as the pointer first comes over the control, in
 * the control, and drawn by the style sheet from the two properties `--lx` and `--ly` that say where the pointer is in the box of the
 * control (kept in it where the pointer is not, as over the label of a destination under its pill): a move writes those two and nothing
 * else, and nothing asks for a frame. It fades in to the alpha of the state layer under the pointer, or to that of the press.
 */
function shine(host: HTMLElement, x: number, y: number, pressed: boolean): void {
  let light = lights.get(host);
  if (light && !host.contains(light.glow)) {
    // The page drew the control again, and its light is no longer in it.
    putOut(host, light);
    light = undefined;
  }
  if (!light) {
    const glow = host.ownerDocument.createElement("span");
    glow.className = "glow";
    glow.setAttribute("aria-hidden", "true");
    glow.style.opacity = "0";
    host.appendChild(glow);
    light = { glow, to: 0, from: 0, speed: 0, fade: null, x: "", y: "" };
    lights.set(host, light);
  }
  const box = host.getBoundingClientRect();
  const left = px(Math.min(Math.max(x - box.left, 0), box.width));
  const top = px(Math.min(Math.max(y - box.top, 0), box.height));
  if (left !== light.x) {
    light.x = left;
    light.glow.style.setProperty("--lx", left);
  }
  if (top !== light.y) {
    light.y = top;
    light.glow.style.setProperty("--ly", top);
  }
  fadeLight(host, light, round(glowAlpha(pressed ? LAYER_PRESSED : LAYER_HOVER), 4));
}

/** Has the light of the control fade out, as the pointer has left it. */
function dim(host: HTMLElement): void {
  const light = lights.get(host);
  if (light) fadeLight(host, light, 0);
}

/** Has every light but that of `keep` fade out, as the pointer is not over them; one of a control that is gone is taken away. */
function dimLights(keep: HTMLElement | null): void {
  for (const [host, light] of [...lights]) {
    if (host === keep) continue;
    if (host.isConnected) fadeLight(host, light, 0);
    else putOut(host, light);
  }
}

/** Takes every light away at once: the person asks for less motion, or the page is taken apart. */
function putOutLights(): void {
  for (const [host, light] of [...lights]) putOut(host, light);
}

// ---------------------------------------------------------------------------------------------------------------------
// The breath of what the pointer is over, and of the avatars

/** What breathes while the pointer is over it, or the keyboard is on it: the buttons and the chips. */
const BREATHING = ".btn, .iconbtn, .chip, .seg button";

/**
 * The clock of the controls that breathe, driven as one: a clock for each control that was touched, so that a control that the pointer
 * left goes on breathing as its own tail ends while the one that it is over is at full energy, and awake as long as any control is.
 */
export class Crowd extends Awake {
  readonly clocks = new Map<HTMLElement, Awake>();

  constructor() {
    super({ tail: WEB_TAIL, entrance: -1 });
  }

  clockOf(host: HTMLElement, at: number): Awake {
    let clock = this.clocks.get(host);
    if (!clock) {
      clock = new Awake({ tail: WEB_TAIL, entrance: -1 });
      if (this.paused) clock.pause(true, at);
      this.clocks.set(host, clock);
    }
    return clock;
  }

  override advance(at: number, still = false): Pulse {
    let awake = false;
    let touched = false;
    for (const clock of this.clocks.values()) {
      const pulse = clock.advance(at, still);
      awake ||= pulse.awake;
      touched ||= pulse.touched;
    }
    return { energy: 0, phase: 0, age: 0, awake, touched };
  }

  override awake(at: number): boolean {
    for (const clock of this.clocks.values()) if (clock.awake(at)) return true;
    return false;
  }

  override pause(on: boolean, at: number): void {
    super.pause(on, at);
    for (const clock of this.clocks.values()) clock.pause(on, at);
  }
}

const phases = new WeakMap<HTMLElement, number>();

/** How far ahead of the clock an element is, in seconds, from a number of its own, so that those that breathe at once are not in step. */
function phaseOf(element: HTMLElement): number {
  let phase = phases.get(element);
  if (phase === undefined) {
    phase = breathPhase(stableHash(element.className + (element.textContent ?? "")));
    phases.set(element, phase);
  }
  return phase;
}

/** What the page gives the drivers: the host of the clocks (the page, its frames and its visibility), which a test replaces. */
export interface Options {
  host?: AwakeHost;
}

/**
 * What lives on the page: the controls that breathe while they are touched, and the avatars that breathe while their page is awake.
 * The loops are made as they are first touched, so that a page that nothing touches has none, and each asks for a frame only while
 * its clock says that something moves.
 */
export class Life {
  readonly controls = new Crowd();
  readonly avatars = new Set<HTMLElement>();
  readonly avatarClock = new Awake({ tail: WEB_TAIL, entrance: AVATAR_ENTRANCE });
  /** The avatar that the pointer is over. */
  hovered: HTMLElement | null = null;
  private host: AwakeHost;
  private controlLoop: AwakeLoop | null = null;
  private avatarLoop: AwakeLoop | null = null;

  constructor(options: Options = {}) {
    this.host = options.host ?? browserHost(lessMotion);
  }

  /** How many frames the loops asked of the screen and painted, which the tests count: for the controls, and for the avatars. */
  get frames(): { controls: number; avatars: number } {
    return { controls: this.controlLoop?.frames ?? 0, avatars: this.avatarLoop?.frames ?? 0 };
  }

  /** Whether a frame is asked for and not yet painted, by either of the loops. */
  get scheduled(): boolean {
    return (this.controlLoop?.scheduled ?? false) || (this.avatarLoop?.scheduled ?? false);
  }

  /** Touches a control that breathes: the pointer is over it (`on`) or leaves it, or the keyboard touched it (`on` none). */
  touch(host: HTMLElement, kind: "pointer" | "key", on: boolean | null): void {
    if (lessMotion()) return;
    this.controlLoop ??= this.start(this.controls, (_pulse, at) => this.paintControls(at));
    const at = this.host.now();
    const clock = this.controls.clockOf(host, at);
    if (on === null) clock.poke(kind, at);
    else clock.hold(kind, on, at);
    this.controlLoop.wake();
  }

  /** Touches the avatars of the page: they came (`entrance`), the pointer is over one or leaves it, or the page was touched. */
  stir(kind: "entrance" | "pointer" | "key" | "scroll", on: boolean | null = null): void {
    this.avatarLoop ??= this.start(this.avatarClock, (pulse) => this.paintAvatars(pulse));
    if (on === null) this.avatarLoop.poke(kind);
    else this.avatarLoop.hold(kind, on);
  }

  private start(clock: Awake, paint: (pulse: Pulse, at: number) => void): AwakeLoop {
    const loop = new AwakeLoop(clock, paint, this.host);
    loop.connect();
    return loop;
  }

  /** Stops what follows the page. */
  stop(): void {
    this.controlLoop?.disconnect();
    this.avatarLoop?.disconnect();
  }

  private paintControls(at: number): void {
    for (const [host, clock] of [...this.controls.clocks]) {
      // A control that the pointer is no longer over, and was not told so (it went away or hid as the page drew again), lets go.
      if (clock.held("pointer") && (!host.isConnected || !host.matches(":hover"))) clock.hold("pointer", false, at);
      const energy = clock.energy(at);
      if (energy > 0) host.style.scale = String(round(1 + HOVER_BREATH * (breath(energy, clock.phase(at) + phaseOf(host)).scale - 1), 5));
      else host.style.removeProperty("scale");
      if (!host.isConnected || (energy === 0 && !clock.awake(at))) this.controls.clocks.delete(host);
    }
  }

  private paintAvatars(pulse: Pulse): void {
    const hovered = this.hovered;
    if (hovered && (!hovered.isConnected || !hovered.matches(":hover"))) {
      this.hovered = null;
      this.avatarClock.hold("pointer", false, this.host.now());
    }
    for (const avatar of [...this.avatars]) {
      if (!avatar.isConnected) {
        this.avatars.delete(avatar);
        continue;
      }
      const letter = avatar.firstElementChild as HTMLElement | null;
      if (pulse.energy <= 0) {
        clearAvatar(avatar);
        continue;
      }
      const look = breath(pulse.energy, pulse.phase + phaseOf(avatar));
      avatar.style.scale = String(round(look.scale, 5));
      avatar.style.rotate = `${round(look.turn, 5)}rad`;
      // The letter stays upright, as it does where the shape spins under the pointer.
      letter?.style.setProperty("rotate", `${round(-look.turn, 5)}rad`);
    }
  }
}

function clearAvatar(avatar: HTMLElement): void {
  avatar.style.removeProperty("scale");
  avatar.style.removeProperty("rotate");
  (avatar.firstElementChild as HTMLElement | null)?.style.removeProperty("rotate");
}

// ---------------------------------------------------------------------------------------------------------------------
// The page

/** What `install` returns: what lives on the page, and what takes it away. */
export interface Installed {
  life: Life;
  uninstall: () => void;
}

/** The fields that say nothing in their place: the text fields whose label floats (theme.css) need a placeholder to tell that they are empty. */
const BLANK = ".field>input:not([placeholder])";

/** Whether a control takes the breath: not one that is unavailable. */
const breathes = (host: HTMLElement | null): host is HTMLElement => host !== null && !host.matches(":disabled, [aria-disabled='true']");

/**
 * Installs what the page does of its own accord, on the document: it notes the control that opens a surface, spreads the ripples of
 * the controls, and has the controls and the avatars breathe while they are touched. Everything is a listener of the document or an
 * observer, so that nothing runs while nothing happens. Returns what it made, and what takes it away.
 */
export function install(doc: Document, options: Options = {}): Installed {
  const life = new Life(options);
  const win = doc.defaultView ?? (typeof window !== "undefined" ? window : null);
  const stops: (() => void)[] = [];
  const listen = (target: EventTarget | null, type: string, listener: EventListener, capture = false) => {
    if (!target || typeof target.addEventListener !== "function") return;
    target.addEventListener(type, listener, { capture, passive: true });
    stops.push(() => target.removeEventListener(type, listener, { capture }));
  };

  // The control that opens a surface.
  listen(doc, "click", press, true);
  listen(win, "click", release);

  // Ripples: a press begins one where the pointer is, a key from the centre; they end as the press does.
  let held: HTMLElement | null = null;
  const let_go = () => {
    if (held) letGo(held);
    held = null;
  };
  const begin = (host: HTMLElement | null, x?: number, y?: number) => {
    if (!host) return;
    let_go();
    ripple(host, x, y);
    held = host;
  };
  listen(doc, "pointerdown", (event) => {
    const down = event as PointerEvent;
    if (down.button === 0 && down.isPrimary !== false) begin(rippleHost(down.target), down.clientX, down.clientY);
  }, true);
  for (const type of ["pointerup", "pointercancel", "keyup"]) listen(doc, type, let_go, true);
  listen(doc, "keydown", (event) => {
    const key = event as KeyboardEvent;
    if (!key.repeat && (key.key === "Enter" || key.key === " ")) begin(rippleHost(key.target));
    const breather = nearest(key.target, BREATHING);
    if (breathes(breather)) life.touch(breather, "key", null);
  }, true);

  // The light under the pointer: a mouse or a pen over a control that ripples (or over the avatar of a row) lights it where the pointer
  // is, a little more where it presses (the press that the ripple above holds), and it goes out as the pointer leaves. A touch has the ripple, and a person who
  // asks for less motion or forces the colours has no light. A move writes two properties and asks for no frame.
  const shone = (event: Event) => {
    const at = event as PointerEvent;
    if (at.pointerType === "touch") return;
    const host = lightHost(at.target);
    // Over what is no control, with no light to put out, there is nothing to do: that is what most moves are.
    if (!host && lights.size === 0) return;
    if (lessMotion() || forcing()) {
      putOutLights();
      return;
    }
    dimLights(host);
    if (host) shine(host, at.clientX, at.clientY, host === held);
  };
  for (const type of ["pointerover", "pointermove", "pointerdown", "pointerup"]) listen(doc, type, shone);
  listen(doc, "pointercancel", () => dimLights(null));
  listen(doc, "pointerout", (event) => {
    const out = event as PointerEvent;
    const host = lightHost(out.target);
    // The pointer that goes from a control into another part of the same one (the label under the pill of a destination, the avatar of a
    // row) has not left it.
    if (host && lightHost(out.relatedTarget) !== host) dim(host);
  });

  // The breath of the controls: the pointer is over one, or the keyboard has come to it.
  listen(doc, "pointerover", (event) => {
    const over = event as PointerEvent;
    if (over.pointerType === "touch") return;
    const host = nearest(over.target, BREATHING);
    if (breathes(host) && !host.contains(over.relatedTarget as Node | null)) life.touch(host, "pointer", true);
    // The avatars breathe while the pointer is over one.
    const avatar = nearest(over.target, ".avatar");
    if (avatar && !avatar.contains(over.relatedTarget as Node | null)) {
      life.avatars.add(avatar);
      life.hovered = avatar;
      life.stir("pointer", true);
    }
  });
  listen(doc, "pointerout", (event) => {
    const out = event as PointerEvent;
    const host = nearest(out.target, BREATHING);
    if (host && !host.contains(out.relatedTarget as Node | null) && life.controls.clocks.has(host)) life.touch(host, "pointer", false);
    const avatar = nearest(out.target, ".avatar");
    if (avatar && avatar === life.hovered && !avatar.contains(out.relatedTarget as Node | null)) {
      life.hovered = null;
      life.stir("pointer", false);
    }
  });
  listen(doc, "focusin", (event) => {
    const host = nearest(event.target, BREATHING);
    if (breathes(host) && host.matches(":focus-visible")) life.touch(host, "key", null);
  });
  // The page is touched, which wakes the avatars that are on it.
  for (const [type, kind] of [["wheel", "scroll"], ["scroll", "scroll"], ["keydown", "key"]] as const) {
    listen(win, type, () => void (life.avatars.size > 0 && life.stir(kind)), true);
  }

  // The avatars come and go with the pages: an observer of what is added finds them, and another of what is on the screen keeps those
  // that breathe to those that are seen. A page that is shown, with its avatars, is an entrance.
  const view = win as (Window & typeof globalThis) | null;
  const appear = (avatar: HTMLElement) => {
    if (life.avatars.has(avatar)) return;
    life.avatars.add(avatar);
    life.stir("entrance");
  };
  const watcher =
    typeof view?.IntersectionObserver === "function"
      ? new view.IntersectionObserver((entries) => {
          for (const entry of entries) {
            const avatar = entry.target as HTMLElement;
            if (entry.isIntersecting) appear(avatar);
            else {
              life.avatars.delete(avatar);
              clearAvatar(avatar);
            }
          }
        })
      : null;
  const find = (root: Element) => {
    const found = root.matches(".avatar") ? [root as HTMLElement] : [];
    for (const avatar of [...found, ...root.querySelectorAll<HTMLElement>(".avatar")]) {
      if (watcher) watcher.observe(avatar);
      else appear(avatar);
    }
    // A field that has no placeholder is given one of a space, so that the style sheet can tell that it is empty: its label floats.
    for (const input of [...(root.matches(BLANK) ? [root] : []), ...root.querySelectorAll(BLANK)]) input.setAttribute("placeholder", " ");
  };
  const mutations =
    typeof view?.MutationObserver === "function"
      ? new view.MutationObserver((records) => {
          for (const record of records) for (const node of record.addedNodes) if (node.nodeType === 1) find(node as Element);
        })
      : null;
  const start = () => {
    if (!doc.body) return;
    find(doc.body);
    mutations?.observe(doc.body, { childList: true, subtree: true });
  };
  if (doc.readyState === "loading") listen(doc, "DOMContentLoaded", start);
  else start();

  return {
    life,
    uninstall: () => {
      for (const stop of stops.splice(0)) stop();
      mutations?.disconnect();
      watcher?.disconnect();
      life.stop();
      putOutLights();
    },
  };
}

// The page installs it as it starts: the surfaces of its dialogs and the touches of its controls are the page's own. A test has no page.
if (typeof document !== "undefined" && typeof window !== "undefined" && typeof document.addEventListener === "function") install(document);
