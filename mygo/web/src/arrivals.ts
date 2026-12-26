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

// What comes into the connections of the settings (docs/en/dev/design-system.md#the-motion-of-the-frame): the code that the phone
// scans scales in, turning upright, and a sheen of light passes over it once it has landed; the group of the paired devices comes in
// as its rows do, one after the other; and the row of a device that has just paired is lit, and the light fades. Each is a Web
// Animation of springs, played once for what is new: a listener of the document hears a code load, and an observer of the pages
// sees a row or a group added, so that nothing runs while nothing comes.

import { enterResults } from "./palette-motion";
import { SPRINGS } from "./spring";
import { clamp01, eased, round, springFrames, timeOf } from "./spring-frames";
import { lessMotion } from "./transition";

/** How small and how turned the code is when it begins, as a share of its size and in degrees. */
export const QR_FROM = 0.6;
export const QR_TURN = -8;
/** How long after the code has landed the sheen sets off, in milliseconds, and how strong the sheen is at its brightest. */
export const SHEEN_AFTER = 160;
export const SHEEN_LIGHT = 0.55;
/** How bright the row of a device that has just paired is, at the start, as a share of the colour of a container. */
export const FLASH_FROM = 1;

const plays = (element: Element): boolean => typeof element.animate === "function" && !lessMotion();

/**
 * Has the code scale in: it grows from QR_FROM of its size to its size and turns upright, on the quick spring of space, which goes a
 * little past its size and settles, while it fades in on the quick one of effects. Then a band of light passes over it, from one
 * side to the other, on the slow spring of effects, and is gone. It plays nothing, and gives none, for a person who asks for less
 * motion.
 */
export function qrIn(qr: HTMLElement): Animation[] {
  if (!plays(qr)) return [];
  const spatial = SPRINGS.fastSpatial;
  const fade = SPRINGS.fastEffects;
  const duration = timeOf(spatial, fade);
  const landing = qr.animate(
    springFrames(duration, (seconds) => {
      const at = eased(spatial, seconds);
      return {
        transform: `rotate(${round(QR_TURN * (1 - at), 3)}deg) scale(${round(QR_FROM + (1 - QR_FROM) * at, 5)})`,
        opacity: round(clamp01(eased(fade, seconds)), 4),
      };
    }),
    { duration, fill: "backwards" },
  );
  const played = [landing];
  const sheen = qr.ownerDocument.createElement("span");
  sheen.className = "sheen";
  sheen.setAttribute("aria-hidden", "true");
  qr.append(sheen);
  const sweep = SPRINGS.slowEffects;
  const span = timeOf(sweep);
  const passing = sheen.animate(
    springFrames(span, (seconds) => {
      const at = eased(sweep, seconds);
      // The band is brightest in the middle of its way, and gone at either end.
      return { transform: `translateX(${round(-100 + 200 * at, 3)}%) skewX(-20deg)`, opacity: round(SHEEN_LIGHT * Math.sin(Math.PI * clamp01(at)), 4) };
    }),
    { duration: span, delay: SHEEN_AFTER, fill: "both" },
  );
  const gone = () => sheen.remove();
  passing.onfinish = gone;
  passing.oncancel = gone;
  played.push(passing);
  return played;
}

/** The part of a row that the light of a device that has just paired is on, and what it is made of. */
const FLASH = "flash";

/**
 * Has the row of a device that has just paired lit, as a container is, and the light fade out on the slow spring of effects: a layer
 * of the colour of a container lies over the row and loses its opacity. It plays nothing, and gives none, for a person who asks for
 * less motion.
 */
export function flashRow(row: HTMLElement): Animation | undefined {
  if (!plays(row)) return undefined;
  const layer = row.ownerDocument.createElement("span");
  layer.className = FLASH;
  layer.setAttribute("aria-hidden", "true");
  row.append(layer);
  const fade = SPRINGS.slowEffects;
  const duration = timeOf(fade);
  const animation = layer.animate(
    springFrames(duration, (seconds) => ({ opacity: round(FLASH_FROM * (1 - eased(fade, seconds)), 4) })),
    { duration, delay: 120, fill: "both" },
  );
  const gone = () => layer.remove();
  animation.onfinish = gone;
  animation.oncancel = gone;
  return animation;
}

/** Has the rows of a group that has come enter, one after the other, after the group has set off (see enterResults). */
export function enterGroup(group: HTMLElement): Animation[] {
  return enterResults(Array.from(group.querySelectorAll<HTMLElement>(":scope .list > *")), 60);
}

/** What the observer of the pages does for a node that was added: a group of devices enters, and the row of a device that came after the list was shown is lit. */
export function arrived(node: Node): void {
  const element = node as HTMLElement;
  if (element.nodeType !== 1 || typeof element.matches !== "function") return;
  if (element.matches("#devicesCard")) {
    // While a page comes, its elements enter by themselves (page-motion.ts).
    if (!element.ownerDocument.documentElement.dataset.motion) enterGroup(element);
    return;
  }
  if (element.matches(".nrow.arriving")) {
    const row = element.querySelector<HTMLElement>(".item.device");
    if (row) flashRow(row);
  }
}

/** Has the code that has loaded come in: a listener of the document, which hears the load of every image in its capture. */
export function loaded(event: Event): void {
  const image = event.target as HTMLElement | null;
  if (!image || typeof image.matches !== "function" || !image.matches(".qr img")) return;
  const qr = image.parentElement;
  if (qr) qrIn(qr);
}

/** Starts to hear what comes: a code that loads, and rows and groups that are added to the pages. Returns what stops it. */
export function watchArrivals(doc: Document): () => void {
  doc.addEventListener("load", loaded, true);
  let observer: MutationObserver | null = null;
  const pages = doc.getElementById("pages");
  if (pages && typeof MutationObserver === "function") {
    observer = new MutationObserver((records) => {
      for (const record of records) record.addedNodes.forEach(arrived);
    });
    observer.observe(pages, { childList: true, subtree: true });
  }
  return () => {
    doc.removeEventListener("load", loaded, true);
    observer?.disconnect();
  };
}
