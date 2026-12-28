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

// The mark of what has nothing to do (calmMark of mygo/ui/overview_motion.go): the check beside the title of the section that lists
// what needs attention, where nothing does, and the badge of the page of the notices where there are none. It is the sunny shape of the
// shape library of Material 3 Expressive (the clip path `av-shape-2` of the page, which the avatars have), with an icon on it, and
// it is awake on touch (docs/en/dev/design-system.md#awake-on-touch): it breathes while the page that shows it has just come, while the
// pointer is over it or moves over it, while the keyboard or the wheel touches the page, and when what it stands for changes, across
// WEB_TAIL, and then rests, exactly as it was drawn, asking for no frame. A page that is hidden or a window that has lost the focus
// stops it at once, and for a person who asks for less motion it never moves. It adds no word: it is a picture, hidden from assistive
// technology, of what the text beside it says.

import { html } from "lit-html";
import { Awake, AwakeLoop, browserHost, ENTRANCE_DEFAULT, touches, WEB_TAIL, type AwakeHost, type Pulse, type Touch } from "./awake";
import { stableHash } from "./dom";
import { breath, breathPhase } from "./motion";
import { onTurn } from "./settings-motion";
import { lessMotion } from "./transition";
import { icon } from "./ui";

/** The sizes of the mark of a section and of the badge of a page, in pixels, and of the icons on them (the same as the desktop's). */
export const CALM_SIZE = 32;
export const CALM_ICON = 16;
export const BADGE_SIZE = 112;
export const BADGE_ICON = 48;

/**
 * The mark that stands for a section: a small sun with a check on it, which names itself by `name` (which the phase of its breath is taken
 * from) and says what it stands for by `state`, which is its tooltip, as that of the check of the desktop is.
 */
export function calmMark(name: string, symbol: string, state = "") {
  return html`<span class="calm" data-calm=${name} data-state=${state} title=${state} aria-hidden="true">${icon(symbol)}</span>`;
}

/**
 * The badge of a page that has nothing to list: a large sun with the icon of the page on it, above its title. It is the shape of an empty or
 * failed state (`stateBlock` of ui.ts) with the mark that breathes, and its parts come in on their turns as those of `stateBlock` do: the badge,
 * and the title after it.
 */
export function calmState(name: string, symbol: string, title: string) {
  return html`<div class="state">
    <span class="calm badge" data-calm=${name} data-state=${title} aria-hidden="true" ${onTurn(0)}>${icon(symbol)}</span>
    <h2 ${onTurn(1)}>${title}</h2>
  </div>`;
}

const round = (value: number, places: number): number => {
  const unit = 10 ** places;
  return Math.round(value * unit) / unit;
};

/** One mark, with the clock that says how awake it is. */
export class CalmMark {
  readonly clock = new Awake({ tail: WEB_TAIL, entrance: ENTRANCE_DEFAULT });
  readonly loop: AwakeLoop;
  /** How far ahead of the clock its breath is, in seconds, so that marks side by side are not in step. */
  readonly offset: number;
  private readonly stops: (() => void)[] = [];
  private signature: string;
  private running = false;

  constructor(
    readonly element: HTMLElement,
    host: AwakeHost = browserHost(lessMotion),
  ) {
    this.loop = new AwakeLoop(this.clock, (pulse) => this.paint(pulse), host);
    this.offset = breathPhase(stableHash(element.dataset.calm ?? ""));
    this.signature = element.dataset.state ?? "";
  }

  /** Whether the mark follows what touches it. */
  get started(): boolean {
    return this.running;
  }

  /** Whether the mark is on a page that is shown: a page that is left stays in the document, hidden, and what touches the window does not wake what is not seen. */
  private seen(): boolean {
    return this.element.isConnected && this.element.getClientRects().length > 0;
  }

  /** Has what touches the mark, and the page it is on, touch its clock, and has it come awake for its entrance. */
  start(): void {
    if (this.running) return;
    this.running = true;
    // The pointer touches the mark where it comes onto it and where it moves over it, and the mark rests after the tail though the pointer stays.
    this.stops.push(touches(this.element, this.loop, "poked"));
    // The keyboard and the wheel touch the page as a whole, wherever the pointer is.
    const doc = this.element.ownerDocument;
    const win = doc?.defaultView ?? null;
    const listen = (target: EventTarget | null, type: string, kind: Touch) => {
      if (!target || typeof target.addEventListener !== "function") return;
      const handler = () => {
        if (this.seen()) this.loop.poke(kind);
      };
      target.addEventListener(type, handler, { capture: true, passive: true });
      this.stops.push(() => target.removeEventListener(type, handler, { capture: true }));
    };
    listen(doc ?? null, "keydown", "key");
    listen(win, "scroll", "scroll");
    listen(win, "wheel", "scroll");
    this.loop.connect();
    this.loop.poke("entrance");
  }

  /** Takes every listener away, asks for no frame, and leaves the mark as it was drawn. */
  stop(): void {
    if (!this.running) return;
    this.running = false;
    for (const stop of this.stops.splice(0)) stop();
    this.loop.disconnect();
    this.rest();
  }

  /**
   * The page that the mark is on is shown again: the mark comes awake for the burst of its entrance, as it did when it was first drawn, and
   * rests after its tail. A page that is not seen is not shown, and a mark that is stopped has no clock to wake.
   */
  enter(): void {
    if (this.running && this.seen()) this.loop.poke("entrance");
  }

  /** What the mark stands for changed (`state` is what it says now): it wakes for it, and stays as it is where it is the same. */
  stir(state: string): void {
    if (state === this.signature) return;
    this.signature = state;
    if (this.running) this.loop.poke("state");
  }

  /** Puts the mark where it rests: as the page draws it, with no scale and no turn. */
  private rest(): void {
    const { style } = this.element;
    style.removeProperty("scale");
    style.removeProperty("rotate");
    (this.element.firstElementChild as HTMLElement | null)?.style.removeProperty("rotate");
  }

  private paint(pulse: Pulse): void {
    if (!(pulse.energy > 0)) {
      this.rest();
      return;
    }
    const look = breath(pulse.energy, pulse.phase + this.offset);
    const { style } = this.element;
    style.scale = String(round(look.scale, 5));
    style.rotate = `${round(look.turn, 5)}rad`;
    // The icon stays upright, as the letter of an avatar does where the shape under it turns.
    (this.element.firstElementChild as HTMLElement | null)?.style.setProperty("rotate", `${round(-look.turn, 5)}rad`);
  }
}

// The marks that the pages have drawn and that follow what touches them.
const marks = new Map<HTMLElement, CalmMark>();

/**
 * Makes the marks that a page has drawn awake, and takes away those that are gone: call it after the page is drawn. A mark is
 * started once, however many times the page is drawn again (lit-html keeps its node); one that the page no longer holds is stopped.
 * Where the page is shown again (`entering`: the first drawing of a visit), the marks that it kept come awake for their entrance as
 * the marks of a page that is made anew do on the desktop; where it is only drawn again they stay as they are.
 */
export function wireCalm(root: ParentNode, host?: AwakeHost, entering = false): CalmMark[] {
  const here = [...root.querySelectorAll<HTMLElement>(".calm")];
  for (const element of here) {
    let mark = marks.get(element);
    if (!mark) {
      mark = new CalmMark(element, host);
      marks.set(element, mark);
      mark.start();
    } else {
      mark.stir(element.dataset.state ?? "");
      if (entering) mark.enter();
    }
  }
  for (const [element, mark] of [...marks]) {
    if (!element.isConnected) {
      mark.stop();
      marks.delete(element);
    }
  }
  return here.map((element) => marks.get(element)!);
}

/** How many marks follow what touches them, which the tests count. */
export function markCount(): number {
  return marks.size;
}
