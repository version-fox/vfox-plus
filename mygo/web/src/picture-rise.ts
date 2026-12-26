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

// The entrance of the picture of another family (docs/en/dev/design-system.md#the-pictures-of-the-functions): the picture of the
// overview is chosen by the family of the task that it shows, and as the work of another family comes the new picture rises into the
// place of the old one, on the default spatial spring, as picture.Activity does on the desktop and the phone (pictureRise). It does
// not fade: a fade of an element as large as a picture is a layer as large. With less motion it takes the place at once.

import { position, settleTime } from "./motion";
import { SPRINGS } from "./spring";
import { lessMotion } from "./transition";

/** How far below its place in pixels a picture sets off that takes the place of another one, as the views of what is in use do (VIEW_RISE). */
export const PICTURE_RISE = 24;

/** How long a frame of a display of 60 Hz is, in milliseconds: the keyframes of a spring are this far apart. */
const FRAME = 1000 / 60;

/** The keyframes of the rise, one at each frame of the spring up to the time that it takes to settle, and one at its end. */
export function riseKeyframes(): { frames: Keyframe[]; duration: number } {
  const spring = SPRINGS.defaultSpatial;
  const duration = settleTime(spring) * 1000;
  // How far the spring has come from 0 to 1 after that many milliseconds, and exactly 1 once it is at rest.
  const eased = (milliseconds: number): number => (milliseconds >= duration ? 1 : position(spring, milliseconds / 1000));
  const frames: Keyframe[] = [];
  for (let elapsed = 0; elapsed < duration; elapsed += FRAME) {
    frames.push({ transform: `translateY(${Math.round(PICTURE_RISE * (1 - eased(elapsed)) * 1000) / 1000}px)`, offset: elapsed / duration });
  }
  frames.push({ transform: "translateY(0px)", offset: 1 });
  return { frames, duration };
}

/** Has the picture rise into its place, and gives the animation; none where the person asks for less motion or the browser plays none. */
export function riseInto(element: HTMLElement): Animation | undefined {
  if (lessMotion() || typeof element.animate !== "function") return undefined;
  const { frames, duration } = riseKeyframes();
  return element.animate(frames, { duration });
}
