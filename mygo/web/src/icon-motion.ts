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

// The small turns of an icon that changes into another, such as the button of the rail that opens it: the new icon comes in turned
// and small, and settles upright on the quick spring of space (which goes a little past its end), while it fades in on the quick one
// of effects.

import { SPRINGS } from "./spring";
import { clamp01, eased, round, springFrames, timeOf } from "./spring-frames";
import { lessMotion } from "./transition";

/** How far the new icon is turned when it comes in, in degrees, and how small it is, as a share of its size. */
export const SPIN_FROM = 90;
export const SPIN_SCALE = 0.6;

/**
 * Has the icon, which now shows the new picture, come in: turned by `turn` degrees (SPIN_FROM; against the clock where `direction` is 1, with it
 * where it is -1) and at `scale` of its size (SPIN_SCALE), it turns upright and grows to its size. It plays nothing, and gives none, for an icon
 * that is not there and for a person who asks for less motion.
 */
export function spinIcon(icon: HTMLElement | null, direction: 1 | -1, turn = SPIN_FROM, scale = SPIN_SCALE): Animation | undefined {
  if (!icon || typeof icon.animate !== "function" || lessMotion()) return undefined;
  const spring = SPRINGS.fastSpatial;
  const fade = SPRINGS.fastEffects;
  const duration = timeOf(spring, fade);
  return icon.animate(
    springFrames(duration, (seconds) => {
      const at = eased(spring, seconds);
      return {
        transform: `rotate(${round(-turn * direction * (1 - at), 3)}deg) scale(${round(scale + (1 - scale) * at, 5)})`,
        opacity: round(clamp01(eased(fade, seconds)), 4),
      };
    }),
    { duration },
  );
}
