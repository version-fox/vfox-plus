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

// The rhythm, the picture of the removal of a version (mygo/ui/picture/rhythm.go): a stage where a piece of music plays and ends. The piece
// is the removal, and it is played on a lane of glass in the middle of the stage, with the plugin conducting above its lights; the removals
// that ended stand to its left as short lanes, the newest nearest, and those that wait stand to its right, the next one nearest. Behind
// them a skyline of bars dances, a rig of lamps sweeps its beams across the width of the stage, curtains hang at its sides and speakers
// breathe at its ends.
//
// The picture is honest: it knows the plugin, the version, how the removal stands, the last line that vfox said and its error, and
// nothing of how far it has come. So while the removal runs it plays a steady groove, which does not pretend to a progress: the bars rise
// and fall, the pads light in a pattern, notes drift up and the baton beats. When it ends, the music ends, in a way that tells how it
// ended and is not the groove played backwards:
//
//   - it succeeded: a last chord, the bars sink one after another each on its own spring, the lamps go out from the sides in, the
//     curtains draw, the notes thin to one, and the lane is left empty with a rest mark in the glow of the lamp that stays;
//   - it failed: a sour note, the bars stick where they were and then slump with a few of them stuck high, the lane flickers in the colour
//     of the error and stays lit in it, and the conductor stops in the middle of a beat and lets the baton fall;
//   - it was cancelled: the music pauses, the bars and the beams hold in the air and then relax, and the lane is left grey with a pause mark;
//   - it waits: the lane holds its breath, and its light swells and fades slowly.
//
// The picture is awake on touch (docs/en/dev/design-system.md#awake-on-touch). What moves by itself, the bars, the lamps, the sway of the
// conductor and the curtains, moves by the phase of the clock and by as much as its energy lets it (rhythm-motion.ts), so that it lies at
// its middle at rest: a composition that depends on how the removal ended and on nothing that touched it. What ends by itself, the end of
// the piece, a note that rises, the sparks that a hit throws and the waves that the entrance of the picture, the pointer and a press send
// along the pads, follows the time of its own and is over within the tail of the clock (rhythm-memory.ts remembers where each began).

import type { Painting } from "./activity-paint";
import { air, sparks } from "./rhythm-air";
import { backdrop, curtains, floor, rig, speakers } from "./rhythm-backdrop";
import { Hall, LABEL_ROOM, STORY, type RhythmTexts } from "./rhythm-hall";
import { conduct, lanes } from "./rhythm-lanes";
import { memoryOf } from "./rhythm-memory";

export { ambientNotes, Hall, KINDS, leaveOut, stageGeometry } from "./rhythm-hall";

/**
 * How the removal that plays stands, in the words of the page: the words that every picture has for a failure and a cancel, and those of
 * `texts.status` for the rest (none where the page gives none: the picture writes no word of its own).
 */
function statusWord(texts: RhythmTexts, status: string | undefined): string {
  switch (status) {
    case "failed":
      return texts.status?.failed ?? texts.failed;
    case "cancelled":
      return texts.status?.cancelled ?? texts.cancelled;
    case "running":
      return texts.status?.running ?? "";
    case "succeeded":
      return texts.status?.done ?? "";
    case "queued":
      return texts.status?.queued ?? "";
  }
  return "";
}

/** What the piece is: the plugin and its version at the left and how it stands at the right, with the chip of those that wait, and what vfox said under the stage. */
export function header(h: Hall): void {
  const { f, st, cs, p, size } = h;
  const top = (LABEL_ROOM + 22) * f.text;
  const middle = top / 2 + 2;
  if (!st.has || !st.main) {
    h.chip(size.w - 12, middle);
    return;
  }
  const big = st.story === STORY.idle ? "" : statusWord(h.texts, st.main.status);
  let color = cs.onSurfaceVariant;
  if (st.story === STORY.run) color = cs.primary;
  else if (st.story === STORY.fail) color = cs.error;
  else if (st.story === STORY.done) color = cs.tertiary;
  h.say(big, size.w - 14, middle, 17, 800, color, 1, 8, size.w - 8);
  const bigWidth = big ? p.measure(big, 17 * f.text, 800).w : 0;
  const name = `${st.main.sdk} ${st.main.version}`;
  const nameWidth = p.measure(name, 12 * f.text, 700).w;
  // The chip of those that wait is right of the middle, or, where the name of the parcel needs the room, beside the status at the end.
  let at = size.w / 2 + Math.min(size.w * 0.18, 90);
  if (14 + nameWidth > h.beside(at)) at = size.w - 14 - bigWidth - 10;
  h.say(name, 14, middle, 12, 700, cs.onSurface, 0, 14, h.beside(at));
  let said = st.main.line ?? "";
  if (st.story === STORY.fail && st.main.error) said = st.main.error;
  if (said) h.mono(said, size.w / 2, size.h - (LABEL_ROOM * f.text) / 2 - 4, cs.onSurfaceVariant);
  h.chip(at, middle);
}

/** Draws the rhythm, back to front: the stage and its light, the lanes, the air in front of them, the conductor, the floor, the sparks and what the piece is. */
export function drawRhythm(s: Painting): void {
  const h = new Hall(s, memoryOf(s.p.ctx));
  backdrop(h);
  rig(h);
  curtains(h);
  speakers(h);
  lanes(h);
  // The motes and the notes pass behind the conductor, which they never cover, and the sparks fly in front of everything.
  air(h);
  conduct(h);
  floor(h);
  sparks(h);
  header(h);
}
