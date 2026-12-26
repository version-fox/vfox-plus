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

// The motion of the settings (docs/en/dev/design-system.md#settings-in-motion): a setting that changed pulses the icon of its row
// once, and the whole row beside it, a little; the links of the About group lift, and the lines of the notes of a release and of the
// preview of a backup come in on their turns. The desktop (mygo/ui/settings_motion.go) and the phone (mygo/phone/screens/settings_motion.go) do
// the same on the same numbers. Each is a Web Animation of the springs of motion.ts and surfaces.ts, played once for what is new or has
// changed, so that nothing runs while nothing is touched: no timer, no frame and no observer. A person who asks for less motion gets
// none of it, and what changes is in its place at once.

import { ref } from "lit-html/directives/ref.js";
import { enter, lift } from "./motion";
import { PULSE_ROW_SCALE, pulseTime, pulsing } from "./surfaces";
import { lessMotion } from "./transition";

// How far the whole row swells is one of the numbers of the pulse, which surfaces.ts keeps beside PULSE_SCALE (the one of the icon), and which
// mygo/ui/kit/surfaces_web_test.go reads there: it is given here for the code that is about the settings.
export { PULSE_ROW_SCALE };

/** The pulse that plays on the icon of a row, so that a second change while it plays leaves it to finish. */
const pulses = new WeakMap<Element, Animation>();

/** The icon that leads a row: the row itself where it is the icon. */
const iconOf = (row: Element): HTMLElement | null =>
  row.matches(".icon-tile") ? (row as HTMLElement) : row.querySelector<HTMLElement>(".icon-tile");

/** The whole of the row that an icon leads: the row that was given, or the one that holds the icon where the icon is what was given. */
const wholeOf = (row: Element): HTMLElement | null => (row.matches(".icon-tile") ? row.closest<HTMLElement>(".item") : (row as HTMLElement));

/**
 * Has the icon of a row swell and go back (surfaces.ts: the pulse of the action of a snack bar), once, and the whole row beside it: the
 * row of a setting that changed. The icon swells to PULSE_SCALE and the row to PULSE_ROW_SCALE, which is far less, since a row is as wide
 * as the page; both on the fast spatial spring, with the same hold, and both are done together. The swell of the row is one animation of
 * its transform and nothing else: it makes no layer and no transition of its own, and what is laid out does not change, so that the rows
 * round it do not move. Call it as the change is taken, with the row, or the control in the row, that was touched. It plays nothing, and
 * gives none, for a row that is not on the page, for one that has no icon, for an icon that is pulsing already (it is left to finish, and
 * the row with it), and for a person who asks for less motion. It gives the animation of the icon.
 */
export function pulseRow(row: Element | null | undefined): Animation | undefined {
  if (!row || !row.isConnected || lessMotion()) return undefined;
  const icon = iconOf(row);
  if (!icon || typeof icon.animate !== "function") return undefined;
  if (pulses.get(icon)?.playState === "running") return undefined;
  const whole = wholeOf(row);
  if (whole && typeof whole.animate === "function") whole.animate(pulsing(PULSE_ROW_SCALE), { duration: pulseTime() });
  const animation = icon.animate(pulsing(), { duration: pulseTime() });
  pulses.set(icon, animation);
  return animation;
}

/** The row of a setting that is a row of the list that it is in, from the control that holds it. */
export const rowOf = (control: Element | null | undefined): HTMLElement | null => control?.closest<HTMLElement>(".item") ?? null;

/** The elements that have come in already: one comes in once, however many times the page that holds it is drawn. */
const arrived = new WeakSet<Element>();

/**
 * Has the element, the item with the index among those of a group, come in on its turn (motion.ts: `enter`), once. The first
 * STAGGER_MAX of a group take part, STAGGER_STEP apart; the others are in their places from the start.
 */
export function comeIn(element: Element | null | undefined, index: number): Animation | undefined {
  if (!element || arrived.has(element) || typeof element.animate !== "function") return undefined;
  arrived.add(element);
  return enter(element as HTMLElement, index);
}

/**
 * The `ref` that has the element that it is put on come in on its turn, once the template that makes it has drawn it. lit-html
 * calls a new `ref` for the elements that it keeps, each time that it draws again: they come in the first time only.
 */
export const onTurn = (index: number) => ref((element) => void comeIn(element, index));

/** The `ref` that lifts the element that it is put on while the pointer is over it or the keyboard has it (motion.ts: `lift`). */
export const lifting = () => ref((element) => void (element && lift(element as HTMLElement)));
