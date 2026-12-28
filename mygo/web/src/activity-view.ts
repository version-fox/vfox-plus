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

// The pictures that the overview draws of the work that the computer runs as tasks: a conveyor, an orbit, a loom, locks or a
// rhythm. Which of them it draws is not chosen by the person: the family of the task that it shows says it (family.ts,
// docs/en/dev/ui-spec.md#overview).

/** The pictures of the overview, in the order of the families that they show (scene.Families). */
export const ACTIVITY_MODES = [{ mode: "conveyor" }, { mode: "orbit" }, { mode: "loom" }, { mode: "locks" }, { mode: "rhythm" }] as const;

export type ActivityMode = (typeof ACTIVITY_MODES)[number]["mode"];

/** The mode of that name, or the conveyor where there is none. */
export function parseMode(name: unknown): ActivityMode {
  return ACTIVITY_MODES.find((entry) => entry.mode === name)?.mode ?? "conveyor";
}

// Where the versions before this one kept the choice of the picture of the installations, which nobody makes now.
const RETIRED = "vfox-plus-activity-view";

/** Removes what an older version kept in the browser of the choice of the picture of the installations (the choice is gone: the
 * family of the task that the overview shows says the picture), so that it is read by nobody and written again by nobody. */
export function forgetRetiredChoice(): void {
  try {
    localStorage.removeItem(RETIRED);
  } catch {
    /* private mode, or no storage */
  }
}
