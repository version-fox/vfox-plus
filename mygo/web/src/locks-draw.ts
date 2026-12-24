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

// The locks (mygo/ui/picture/locks.go): the picture of the migration of the installed versions to another folder, which a flight of
// canal locks tells: the old folder is the upper basin, the new one the lower, and the boats carry the versions down the chambers
// between them. While the task runs the work goes round and claims nothing of how far it has come; where it ends, the picture shows
// how: the boats dock and a flag is raised, a gate jams and a lamp warns, or a barrier is lowered over the first gate.
//
// The locks are a place in a landscape, drawn in layers from the far to the near (docs/en/dev/design-system.md#pictures): the sky,
// its hills and the bank with the house of the keeper (locks-world.ts), the walls of the chambers (locks-world.ts) with the water in
// front of them (locks-water.ts), the towers with the gates and their lamps (locks-gate.ts), the boats (locks-boat.ts) and the cycle
// that they go round (locks-cycle.ts), and the reeds and the birds. What moves by itself moves only while the picture is awake, by
// the clock of the picture: amplitude · energy · sin(2π · phase · hz + offset), which is nothing at rest. What answers a touch is on
// the springs of LockState (locks-scene.ts), and the pointer is where the canvas tells that it is.

import type { Painting } from "./activity-paint";
import { t } from "./i18n";
import { cycle, fleet, newCycle, newPose } from "./locks-cycle";
import { barrier, crates, culverts, gate, lamps, tower } from "./locks-gate";
import { moored, vessels } from "./locks-boat";
import { LK, LockScene, POSES, stateOf, type LockState } from "./locks-scene";
import { pool } from "./locks-water";
import { bank, birds, flags, ground, halo, hills, house, plaque, reeds, sky, wall, wisp } from "./locks-world";
import { alpha, mix } from "./color";
import { shorten } from "./dom";
import { SPRINGS } from "./spring";

/** Draws the locks. */
export function drawLocks(s: Painting): void {
  drawLocksWith(s, stateOf(s.p));
}

/** Draws the locks with what they remember: `state`, which a picture keeps between its frames. */
export function drawLocksWith(s: Painting, state: LockState): void {
  const l = new LockScene(s, state);
  prepare(l);
  sky(l);
  hills(l);
  bank(l);
  house(l);
  for (let i = 0; i < l.g.n + 2; i++) wall(l, i);
  for (let k = 0; k <= l.g.n; k++) tower(l, k);
  for (let i = 0; i < l.g.n + 2; i++) pool(l, i);
  culverts(l);
  for (let j = 0; j <= l.g.n; j++) gate(l, j);
  lamps(l);
  barrier(l);
  moored(l);
  vessels(l);
  crates(l);
  flags(l);
  plaque(l);
  birds(l);
  ground(l);
  reeds(l);
  wisp(l);
  halo(l);
  words(l);
}

/** Steps what the locks remember to this frame, and works out where everything stands. */
export function prepare(l: LockScene): void {
  const { f, st } = l;
  l.cyc = newCycle();
  l.poses = Array.from({ length: POSES }, newPose);
  st.begin(f.now, f.still, f.energy);
  story(l);
  l.touch();
  l.lights();
  fleet(l);
}

/**
 * Moves the springs of the story to the task that is shown, and works out how full each chamber is, how far each gate is lowered and
 * where the water stands. Where the task runs, the water and the gates are those of the cycle; where it does not, they are where it
 * left them: shut, and drained, but where a gate jammed.
 */
export function story(l: LockScene): void {
  const { s, f, st, g } = l;
  l.run = st.ease(LK.run, f.running ? 1 : 0, SPRINGS.defaultEffects);
  l.done = st.ease(LK.done, f.done ? 1 : 0, SPRINGS.defaultEffects);
  l.fail = st.ease(LK.fail, f.failed ? 1 : 0, SPRINGS.defaultEffects);
  l.halt = st.ease(LK.halt, f.cancelled ? 1 : 0, SPRINGS.defaultEffects);
  l.queue = st.ease(LK.queue, f.pipeline.queue.length > 0 ? 1 : 0, SPRINGS.defaultEffects);
  l.flag = st.ease(LK.flag, f.done ? 1 : 0, SPRINGS.defaultSpatial);
  l.sign = st.ease(LK.sign, 0, SPRINGS.fastSpatial);
  l.puff = st.ease(LK.house, 0, SPRINGS.defaultSpatial);
  let phase = s.spin;
  if (f.still) phase = 0;
  cycle(l, phase);
  for (let i = 1; i <= g.n; i++) {
    let target = l.run * l.cyc.fill[i];
    if (i === g.jam) target += (1 - l.run) * l.fail * 0.5;
    l.fill[i] = st.ease(LK.fill + i - 1, target, SPRINGS.defaultSpatial);
  }
  for (let j = 0; j <= g.n; j++) {
    let target = l.run * l.cyc.open[j];
    if (j === g.jam) target += (1 - l.run) * l.fail * 0.42;
    l.open[j] = st.ease(LK.open + j, target, SPRINGS.fastSpatial);
  }
  for (let k = 0; k < 2; k++) l.swell[k] = st.ease(LK.swell + k, 0, SPRINGS.defaultSpatial);
  // Where the task ended, the water sloshes as the gates settle.
  if (!st.rest && !st.fresh) {
    if (f.failed && !st.failed) {
      st.kick(LK.fill + g.jam - 1, 4);
      st.kick(LK.open + g.jam, 90);
    }
    if (f.done && !st.done) {
      st.kick(LK.swell + 1, 90);
      st.kick(LK.sign, 120);
      st.kick(LK.house, 80);
    }
  }
  st.failed = f.failed;
  st.done = f.done;
  l.levels();
}

/** The words of the status of a task, in the language of the page: the words of the tasks. */
function statusWord(status: string): string {
  switch (status) {
    case "queued":
      return t("statusQueued");
    case "running":
      return t("statusRunning");
    case "succeeded":
      return t("statusDone");
    case "failed":
      return t("statusFailed");
    case "cancelled":
      return t("statusCancelled");
  }
  return "";
}

/** Writes what the picture says: how the task stands, how many wait, the folder that the versions go to and, where it failed, what vfox said of it. */
export function words(l: LockScene): void {
  const { s, g } = l;
  const r = g.r;
  const y = r.y + g.top / 2 + 2;
  const end = s.queued(r.x + r.w - 12, y);
  status(l, r.x + 12, y, end);
  failure(l);
  s.burst({ x: (g.pier[g.n] + r.x + r.w) / 2, y: g.coping - 28 }, 120);
}

/** Draws the chip that says how the task stands, in the words of the tasks, with the icon of what became of it. */
export function status(l: LockScene, x: number, y: number, end: number): void {
  const { f, cs, p, g } = l;
  if (!f.parcel) return;
  const word = statusWord(f.parcel.status);
  if (word === "") return;
  let name = "#i-drive-file-move-fill";
  if (f.failed) name = "#i-error-fill";
  else if (f.done) name = "#i-check-fill";
  else if (f.cancelled) name = "#i-close";
  const background = mix(mix(mix(cs.primaryContainer, cs.tertiaryContainer, l.done), cs.errorContainer, l.fail), cs.surfaceContainerHighest, l.halt);
  const foreground = mix(mix(mix(cs.onPrimaryContainer, cs.onTertiaryContainer, l.done), cs.onErrorContainer, l.fail), cs.onSurfaceVariant, l.halt);
  const face = { size: 12 * f.text, weight: 700 };
  const { w, h } = p.measure(word, face.size, face.weight);
  const size = 16 * f.text;
  const box = { x, y: y - Math.max(h, 23 * f.text) / 2, w: 8 + size + 6 + w + 12, h: Math.max(h, 23 * f.text) };
  const room = Math.min(end, g.r.x + g.r.w - 12) - x;
  if (box.w > room && room > 0) box.w = room;
  p.fill(box, background, box.h / 2);
  p.icon(name, box.x + 8 + size / 2, y, size, foreground);
  p.text(word, box.x + 8 + size + 6, y - h / 2, face.size, face.weight, foreground);
}

/** Writes what vfox said of a task that failed, as short data in the ground under the water: the first line of it, in a pill, cut to fit. */
export function failure(l: LockScene): void {
  const { f, cs, p, g } = l;
  if (!f.failed || !f.parcel || !f.parcel.error || l.fail < 0.02) return;
  const line = f.parcel.error.split("\n")[0];
  // The face of the desktop's span is the regular weight of the mono family, which the web names.
  const face = { size: 11 * f.text, weight: 400 };
  const room = g.r.w - 56;
  let text = line;
  let { w, h } = p.measure(text, face.size, face.weight, p.res.mono);
  if (w > room) {
    text = shorten(line, Math.max(Math.trunc((Array.from(line).length * room) / w) - 1, 4));
    ({ w, h } = p.measure(text, face.size, face.weight, p.res.mono));
  }
  const height = Math.max(h + 8, 20 * f.text);
  const box = { x: g.r.x + (g.r.w - w - 20) / 2, y: g.floor + (g.soil - height) / 2 + 1, w: w + 20, h: height };
  p.fill(box, alpha(cs.errorContainer, l.fail), height / 2);
  p.text(text, box.x + 10, box.y + (height - h) / 2, face.size, face.weight, alpha(cs.onErrorContainer, l.fail), p.res.mono);
}
